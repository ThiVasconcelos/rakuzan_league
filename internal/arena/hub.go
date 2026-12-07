package arena

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
)

// The hub (docs/arena.md, Rooms and queues): every connected client, the
// queues by size, the rooms that run, and the money through the tavern's
// engine. Rooms run their own goroutines; the hub is the one lock.

// Bank is what the hub needs from the tavern (bets.Engine implements it).
type Bank interface {
	Charge(ctx context.Context, entrants []bets.Entrant, now time.Time) error
	Settle(ctx context.Context, entrants []bets.Entrant, winner int64, kills map[int64]int, startedAt, now time.Time) (int64, error)
}

// Errors the hub answers with, by code over the socket.
var (
	ErrFull           = errors.New("arena: every room is busy")
	ErrInMatch        = errors.New("arena: already in a match or a queue")
	ErrNotParticipant = errors.New("arena: watching only")
	ErrBadSize        = errors.New("arena: no such queue")
	ErrNoRoom         = errors.New("arena: no such room")
)

// Sizes of the queues on offer (milestone 1: two).
var Sizes = []int{2}

const (
	// DisconnectGrace is how long a player who dropped stays in the match
	// before being eliminated.
	DisconnectGrace = 5 * time.Second
	sendBuffer      = 64
)

// Client is one socket: a seat when a player is linked, a watcher otherwise.
type Client struct {
	Seat
	hub    *Hub
	send   chan []byte
	room   *Room
	queued int
	gone   bool
	fastMu sync.Mutex
	fast   FastSender // the match's lane when open (docs/arena.md, Architecture)
}

// FastSender carries a state frame on an unreliable lane (a WebRTC data
// channel); false: not sent, the socket carries it.
type FastSender interface {
	SendFast(raw []byte) bool
}

// SetFast gives the client its fast lane, or takes it away (nil).
func (c *Client) SetFast(f FastSender) {
	c.fastMu.Lock()
	c.fast = f
	c.fastMu.Unlock()
}

// Send queues a message for the socket; a client that cannot keep up
// loses frames rather than stalling the room. A state frame takes the
// fast lane when the client has one.
func (c *Client) Send(v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	if _, ok := v.(StateMsg); ok {
		c.fastMu.Lock()
		fast := c.fast
		c.fastMu.Unlock()
		if fast != nil && fast.SendFast(raw) {
			return
		}
	}
	select {
	case c.send <- raw:
	default:
	}
}

// Out is the channel the socket writer drains.
func (c *Client) Out() <-chan []byte { return c.send }

// Hub holds the lobby.
type Hub struct {
	mu       sync.Mutex
	bank     Bank
	money    Money
	maxRooms int
	log      *slog.Logger
	now      func() time.Time
	clients  map[*Client]struct{}
	queues   map[int][]*Client
	rooms    map[int]*Room
	nextRoom int
	// PickMap chooses a match's map; the lobby draws one at random, tests
	// pin one.
	PickMap func() *Map
	ctx     context.Context
}

// NewHub makes the lobby; ctx stops every room when it ends.
func NewHub(ctx context.Context, bank Bank, rules bets.ArenaRules, maxRooms int, log *slog.Logger) *Hub {
	money := Money{Prize: rules.Prize, KleptoStake: rules.KleptoStake, KleptoPrize: rules.KleptoPrize, RengarStake: rules.RengarStake, RengarKill: rules.RengarKill}
	h := &Hub{bank: bank, money: money, maxRooms: maxRooms, log: log, now: time.Now,
		clients: map[*Client]struct{}{}, queues: map[int][]*Client{}, rooms: map[int]*Room{}, ctx: ctx,
		PickMap: func() *Map { return &Maps[rand.IntN(len(Maps))] }}
	go h.ticker()
	return h
}

// Connect seats a socket: seat.ID 0 means a watcher (no linked player).
func (h *Hub) Connect(seat Seat) *Client {
	c := &Client{Seat: seat, hub: h, send: make(chan []byte, sendBuffer)}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	h.sendLobby(c)
	return c
}

// Disconnect drops the socket: out of its queue at once, out of its room
// after the grace.
func (h *Hub) Disconnect(c *Client) {
	h.mu.Lock()
	delete(h.clients, c)
	c.gone = true
	h.dequeueLocked(c)
	room := c.room
	h.mu.Unlock()
	if room != nil {
		room.leave(c)
	}
	h.broadcastLobby()
}

// Handle acts on a client's message.
func (h *Hub) Handle(c *Client, m ClientMsg) {
	switch m.Type {
	case "hello":
		h.mu.Lock()
		c.Champion = m.Champion
		h.mu.Unlock()
		h.broadcastLobby()
	case "queue":
		if err := h.Queue(c, m.Size, m.Klepto, m.Rengar); err != nil {
			c.Send(ErrorMsg{Type: "error", Code: codeOf(err)})
		}
	case "leave":
		h.mu.Lock()
		h.dequeueLocked(c)
		var training *Room
		if c.room != nil && c.room.isWatcher(c) {
			c.room.unwatch(c)
			c.room = nil
		} else if c.room != nil && c.room.training {
			training = c.room
		}
		h.mu.Unlock()
		if training != nil {
			training.stop()
		}
		h.broadcastLobby()
	case "train":
		if err := h.Train(c); err != nil {
			c.Send(ErrorMsg{Type: "error", Code: codeOf(err)})
		}
	case "watch":
		if err := h.Watch(c, m.Room); err != nil {
			c.Send(ErrorMsg{Type: "error", Code: codeOf(err)})
		}
	case "input":
		h.mu.Lock()
		room := c.room
		h.mu.Unlock()
		if room != nil {
			room.input(c.ID, m.Seq, Input{MoveX: m.Move[0], MoveY: m.Move[1], AimX: m.Aim[0], AimY: m.Aim[1], Throw: m.Throw, Charge: m.Charge, Recall: m.Recall, Dash: m.Dash, Slash: m.Slash})
		}
	}
}

func codeOf(err error) string {
	switch {
	case errors.Is(err, ErrFull):
		return "arena_full"
	case errors.Is(err, ErrInMatch):
		return "in_match"
	case errors.Is(err, ErrNotParticipant):
		return "not_participant"
	case errors.Is(err, ErrBadSize):
		return "invalid_queue"
	case errors.Is(err, ErrNoRoom):
		return "room_not_found"
	case errors.Is(err, bets.ErrBroke):
		return "broke"
	case errors.Is(err, bets.ErrNotParticipant):
		return "not_participant"
	}
	return "internal"
}

// Queue puts the client in the queue of that size, with Kleptomancy
// and/or Rengar's passive or free; a full queue starts a match (the
// stakes are taken then).
func (h *Hub) Queue(c *Client, size int, klepto, rengar bool) error {
	if c.ID == 0 {
		return ErrNotParticipant
	}
	ok := false
	for _, s := range Sizes {
		if s == size {
			ok = true
		}
	}
	if !ok {
		return ErrBadSize
	}
	h.mu.Lock()
	// Training does not count as a match: one may queue from it.
	if c.room != nil && !c.room.isWatcher(c) && !c.room.training || c.queued != 0 {
		h.mu.Unlock()
		return ErrInMatch
	}
	if len(h.rooms) >= h.maxRooms {
		h.mu.Unlock()
		return ErrFull
	}
	if c.room != nil && c.room.isWatcher(c) { // watching: stop
		c.room.unwatch(c)
		c.room = nil
	}
	c.queued = size
	c.Klepto = klepto
	c.Rengar = rengar
	h.queues[size] = append(h.queues[size], c)
	var party []*Client
	if len(h.queues[size]) >= size {
		party = h.queues[size][:size]
		h.queues[size] = append([]*Client(nil), h.queues[size][size:]...)
		for _, p := range party {
			p.queued = 0
		}
	}
	h.mu.Unlock()
	if party != nil {
		h.start(party)
	}
	h.broadcastLobby()
	return nil
}

// Train opens a training room for the client alone (docs/arena.md,
// Training): no stake, no prize, the dummy as company.
func (h *Hub) Train(c *Client) error {
	if c.ID == 0 {
		return ErrNotParticipant
	}
	h.mu.Lock()
	if c.room != nil && !c.room.isWatcher(c) {
		h.mu.Unlock()
		return ErrInMatch
	}
	if len(h.rooms) >= h.maxRooms {
		h.mu.Unlock()
		return ErrFull
	}
	if c.room != nil {
		c.room.unwatch(c)
	}
	h.nextRoom++
	room := newTraining(h, h.nextRoom, c)
	h.rooms[room.id] = room
	c.room = room
	h.mu.Unlock()
	go room.run(h.ctx)
	h.broadcastLobby()
	return nil
}

// start takes the stakes and opens the party's room; a refusal (someone
// broke) sends everyone the code and leaves them out of the queue. A
// member still training is pulled out of it first.
func (h *Hub) start(party []*Client) {
	h.mu.Lock()
	var trainings []*Room
	for _, p := range party {
		if p.room != nil && p.room.training {
			trainings = append(trainings, p.room)
			p.room = nil
		}
	}
	h.mu.Unlock()
	for _, t := range trainings {
		t.stop()
	}
	if err := h.bank.Charge(h.ctx, entrants(party), h.now()); err != nil {
		h.log.Warn("arena stakes refused", "err", err)
		for _, p := range party {
			p.Send(ErrorMsg{Type: "error", Code: codeOf(err)})
		}
		return
	}
	h.mu.Lock()
	h.nextRoom++
	room := newRoom(h, h.nextRoom, party, h.PickMap())
	h.rooms[room.id] = room
	for _, p := range party {
		p.room = room
	}
	h.mu.Unlock()
	go room.run(h.ctx)
}

// Watch seats the client as a spectator of a running room.
func (h *Hub) Watch(c *Client, id int) error {
	h.mu.Lock()
	room, ok := h.rooms[id]
	if !ok || room.training {
		h.mu.Unlock()
		return ErrNoRoom
	}
	if c.room != nil && !c.room.isWatcher(c) {
		h.mu.Unlock()
		return ErrInMatch
	}
	h.dequeueLocked(c)
	if c.room != nil {
		c.room.unwatch(c)
	}
	c.room = room
	h.mu.Unlock()
	room.watch(c)
	h.broadcastLobby()
	return nil
}

func (h *Hub) dequeueLocked(c *Client) {
	if c.queued == 0 {
		return
	}
	q := h.queues[c.queued]
	for i, other := range q {
		if other == c {
			h.queues[c.queued] = append(q[:i:i], q[i+1:]...)
			break
		}
	}
	c.queued = 0
}

func entrants(party []*Client) []bets.Entrant {
	out := make([]bets.Entrant, len(party))
	for i, p := range party {
		out[i] = bets.Entrant{Player: p.ID, Klepto: p.Klepto, Rengar: p.Rengar}
	}
	return out
}

// ended closes a room: its players are free again, the winner is paid
// (a training room pays nothing).
func (h *Hub) ended(room *Room, winner int64, draw bool) {
	var won int64
	if !room.training {
		var err error
		if won, err = h.bank.Settle(h.ctx, entrants(room.players), winner, room.kills(), room.started, h.now()); err != nil {
			h.log.Error("arena prize not paid", "room", room.id, "winner", winner, "err", err)
		}
	}
	h.mu.Lock()
	delete(h.rooms, room.id)
	for _, p := range room.players {
		if p.room == room {
			p.room = nil
		}
	}
	for w := range room.watchers {
		if w.room == room {
			w.room = nil
		}
	}
	h.mu.Unlock()
	end := EndMsg{Type: "end", Room: room.id, Winner: winner, Won: won, Draw: draw, Training: room.training}
	for _, p := range room.players {
		p.Send(end)
	}
	for w := range room.watchers {
		w.Send(end)
	}
	h.broadcastLobby()
}

// Lobby is the lobby as the client sees it.
func (h *Hub) lobbyLocked(c *Client) LobbyMsg {
	m := LobbyMsg{Type: "lobby", Rooms: []RoomInfo{}, Queues: []QueueInfo{}, Money: h.money, Queued: c.queued}
	if c.ID != 0 {
		seat := c.Seat
		m.Me = &seat
	}
	for _, size := range Sizes {
		q := QueueInfo{Size: size, Waiting: []Seat{}}
		for _, w := range h.queues[size] {
			q.Waiting = append(q.Waiting, w.Seat)
		}
		m.Queues = append(m.Queues, q)
	}
	for _, room := range h.rooms {
		if room.training {
			continue // nobody watches a training room
		}
		m.Rooms = append(m.Rooms, room.info())
	}
	return m
}

func (h *Hub) sendLobby(c *Client) {
	h.mu.Lock()
	m := h.lobbyLocked(c)
	h.mu.Unlock()
	c.Send(m)
}

// broadcastLobby refreshes everyone not playing.
func (h *Hub) broadcastLobby() {
	h.mu.Lock()
	var out []func()
	for c := range h.clients {
		if c.room != nil && !c.room.isWatcher(c) {
			continue
		}
		m := h.lobbyLocked(c)
		out = append(out, func() { c.Send(m) })
	}
	h.mu.Unlock()
	for _, f := range out {
		f()
	}
}

// ticker refreshes the lobby's clocks once a second while rooms run.
func (h *Hub) ticker() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-t.C:
			h.mu.Lock()
			busy := len(h.rooms) > 0
			h.mu.Unlock()
			if busy {
				h.broadcastLobby()
			}
		}
	}
}

// Rooms counts the rooms running, for the health of the thing.
func (h *Hub) Rooms() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms)
}
