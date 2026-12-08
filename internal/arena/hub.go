package arena

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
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
	ArenaRanking(ctx context.Context) ([]bets.ArenaRank, error)
	Balance(ctx context.Context, player int64) (int64, error)
}

// Errors the hub answers with, by code over the socket.
var (
	ErrFull           = errors.New("arena: every room is busy")
	ErrInMatch        = errors.New("arena: already in a match or a queue")
	ErrElsewhere      = errors.New("arena: the player is in a match on another device")
	ErrNotParticipant = errors.New("arena: watching only")
	ErrBadSize        = errors.New("arena: no such queue")
	ErrNoRoom         = errors.New("arena: no such room")
)

// Sizes of the queues on offer (milestone 2: two, three and four), and
// AnyQueue, "the first that fills": a waiter there joins whichever sized
// queue fills first.
var Sizes = []int{2, 3, 4}

const AnyQueue = -1

const (
	// DisconnectGrace is how long a player who dropped stays in the match
	// before being eliminated.
	DisconnectGrace = 5 * time.Second
	sendBuffer      = 64
)

// Client is one socket: a seat when a player is linked, a watcher otherwise.
type Client struct {
	Seat
	hub          *Hub
	send         chan []byte
	room         *Room
	queued       int       // the size waited in, AnyQueue, or 0
	found        *proposal // the match found, waiting for every accept
	queuedBefore int       // the queue a found match took the client from
	gone         bool
	done         chan struct{} // closed when the hub kicks the client (a twin took the seat)
	kickOnce     sync.Once
	// Balance is the player's Krakens, read when they connect and after
	// each match they played (docs/arena.md, milestone 2).
	Balance int64
	fastMu  sync.Mutex
	fast    FastSender // the match's lane when open (docs/arena.md, Architecture)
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
	open     *Room // the temple, room 0, always running
	nextRoom int
	any      []*Client        // waiting for the first queue that fills
	ranking  []bets.ArenaRank // the season's, refreshed after each match
	// AcceptTime is the ready check (docs/arena.md, Rooms and queues; the
	// user, 2026-12-07: "todos têm que aceitar, até 10 s; quem recusar
	// sai da fila e o resto continua"); 0 starts matches at once (tests).
	AcceptTime time.Duration
	// PickMap chooses a match's map by the party's size: the two small
	// ones at random for a pair, the docks for three and four; tests pin
	// one.
	PickMap func(size int) *Map
	ctx     context.Context
}

// NewHub makes the lobby; ctx stops every room when it ends.
func NewHub(ctx context.Context, bank Bank, rules bets.ArenaRules, maxRooms int, log *slog.Logger) *Hub {
	money := Money{Prize: rules.Prize, KleptoStake: rules.KleptoStake, KleptoPrize: rules.KleptoPrize, RengarStake: rules.RengarStake, RengarKill: rules.RengarKill}
	h := &Hub{bank: bank, money: money, maxRooms: maxRooms, log: log, now: time.Now, ranking: []bets.ArenaRank{},
		clients: map[*Client]struct{}{}, queues: map[int][]*Client{}, rooms: map[int]*Room{}, ctx: ctx, AcceptTime: AcceptTime,
		PickMap: func(size int) *Map {
			pool := PairMaps
			if size >= 3 {
				pool = GroupMaps
			}
			return &Maps[pool[rand.IntN(len(pool))]]
		}}
	// The temple is always there (the user, 2026-12-07: "ela fica lá
	// sempre"): room 0, outside the ARENA_ROOMS count.
	h.open = newOpen(h, 0)
	h.rooms[0] = h.open
	go h.open.run(ctx)
	go h.ticker()
	h.refreshRanking()
	return h
}

// JoinOpen seats the client in the temple (docs/arena.md, The Wuju
// Temple): from the lobby, a watch or a training; never from a match.
// The queue stays, as in training.
func (h *Hub) JoinOpen(c *Client) error {
	if c.ID == 0 {
		return ErrNotParticipant
	}
	if err := h.claim(c); err != nil {
		return err
	}
	h.mu.Lock()
	var training *Room
	switch {
	case c.room == nil:
	case c.room == h.open && !h.open.isWatcher(c):
		h.mu.Unlock()
		return nil
	case c.room.isWatcher(c):
		c.room.unwatch(c)
	case c.room.training:
		training = c.room
	default:
		h.mu.Unlock()
		return ErrInMatch
	}
	c.room = h.open
	h.mu.Unlock()
	if training != nil {
		training.stop()
	}
	if err := h.open.join(c); err != nil {
		h.mu.Lock()
		c.room = nil
		h.mu.Unlock()
		return err
	}
	h.broadcastLobby()
	return nil
}

// refreshRanking reads the season's ranking again (a failure keeps the
// last one).
func (h *Hub) refreshRanking() {
	board, err := h.bank.ArenaRanking(h.ctx)
	if err != nil {
		h.log.Warn("arena ranking", "err", err)
		return
	}
	h.mu.Lock()
	h.ranking = board
	h.mu.Unlock()
}

// refreshBalance reads a player's Krakens again.
func (h *Hub) refreshBalance(c *Client) {
	if c.ID <= 0 {
		return
	}
	balance, err := h.bank.Balance(h.ctx, c.ID)
	if err != nil {
		h.log.Warn("arena balance", "player", c.ID, "err", err)
		return
	}
	h.mu.Lock()
	c.Balance = balance
	h.mu.Unlock()
}

// Connect seats a socket: seat.ID 0 means a watcher (no linked player).
func (h *Hub) Connect(seat Seat) *Client {
	c := &Client{Seat: seat, hub: h, send: make(chan []byte, sendBuffer), done: make(chan struct{})}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	h.refreshBalance(c)
	h.sendLobby(c)
	return c
}

// Done closes when the hub kicked the client: the socket should close.
func (c *Client) Done() <-chan struct{} { return c.done }

func (c *Client) kick() { c.kickOnce.Do(func() { close(c.done) }) }

// claim makes c the player's one seat before a queue or a training
// (the user, 2026-12-07: "um player não pode dar fila em diferentes
// dispositivos/navegadores"): another socket of the same player playing
// a running match refuses c (ErrElsewhere); any other is told
// `replaced`, dropped and closed.
func (h *Hub) claim(c *Client) error {
	h.mu.Lock()
	if c.gone { // kicked already: its socket is closing
		h.mu.Unlock()
		return ErrElsewhere
	}
	var twins []*Client
	for o := range h.clients {
		if o == c || o.ID != c.ID {
			continue
		}
		if o.room != nil && !o.room.training && !o.room.open && !o.room.isWatcher(o) {
			h.mu.Unlock()
			return ErrElsewhere
		}
		twins = append(twins, o)
	}
	h.mu.Unlock()
	for _, o := range twins {
		o.Send(ErrorMsg{Type: "error", Code: "replaced"})
		h.Disconnect(o)
		o.kick()
	}
	return nil
}

// Disconnect drops the socket: out of its queue at once, out of its room
// after the grace.
func (h *Hub) Disconnect(c *Client) {
	h.mu.Lock()
	delete(h.clients, c)
	c.gone = true
	h.dequeueLocked(c)
	room := c.room
	found := c.found
	h.mu.Unlock()
	if found != nil {
		h.resolve(found, c)
	}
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
		room := c.room
		h.mu.Unlock()
		if room != nil && room.training { // a new icon mid-training (the user, 2026-12-07)
			room.setChampion(c)
		}
		h.broadcastLobby()
	case "dummy":
		h.mu.Lock()
		room := c.room
		h.mu.Unlock()
		if room != nil && room.training && m.Dummy != nil {
			room.setDummy(*m.Dummy)
		}
	case "queue":
		if err := h.Queue(c, m.Size, m.Klepto, m.Rengar); err != nil {
			c.Send(ErrorMsg{Type: "error", Code: codeOf(err)})
		}
	case "accept":
		h.Accept(c)
	case "leave":
		h.mu.Lock()
		found := c.found
		h.mu.Unlock()
		if found != nil {
			h.resolve(found, c) // a no: out of the queue, the others back in it
			return
		}
		// Closing the training room or the watch keeps the queue (the
		// user, 2026-12-07: "sair do treino não sai da fila"); a leave
		// from the lobby itself is the queue's.
		h.mu.Lock()
		var training *Room
		var temple bool
		if c.room != nil && c.room.isWatcher(c) {
			c.room.unwatch(c)
			c.room = nil
		} else if c.room != nil && c.room.open {
			temple = true
			c.room = nil
		} else if c.room != nil && c.room.training {
			training = c.room
		} else {
			h.dequeueLocked(c)
		}
		h.mu.Unlock()
		if training != nil {
			training.stop()
		}
		if temple {
			h.open.drop(c)
			h.broadcastLobby()
		}
		h.broadcastLobby()
	case "train":
		if err := h.Train(c); err != nil {
			c.Send(ErrorMsg{Type: "error", Code: codeOf(err)})
		}
	case "open":
		if err := h.JoinOpen(c); err != nil {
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
			room.input(c.ID, m.Seq, Input{MoveX: m.Move[0], MoveY: m.Move[1], AimX: m.Aim[0], AimY: m.Aim[1], Throw: m.Throw, Recall: m.Recall, Dash: m.Dash, Slash: m.Slash, Special: m.Special})
		}
	}
}

func codeOf(err error) string {
	switch {
	case errors.Is(err, ErrFull):
		return "arena_full"
	case errors.Is(err, ErrInMatch):
		return "in_match"
	case errors.Is(err, ErrElsewhere):
		return "elsewhere"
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

// Queue puts the client in the queue of that size — or, with AnyQueue,
// in wait for the first that fills — with Kleptomancy and/or Rengar's
// passive or free; a full queue starts a match (the stakes are taken
// then).
func (h *Hub) Queue(c *Client, size int, klepto, rengar bool) error {
	if c.ID == 0 {
		return ErrNotParticipant
	}
	ok := size == AnyQueue
	for _, s := range Sizes {
		if s == size {
			ok = true
		}
	}
	if !ok {
		return ErrBadSize
	}
	// The stakes must be there before the queue (the user, 2026-12-07: "não
	// deixa iniciar fila se não tiver Krakens para Cleptomancia ou Rengar
	// juntos"); short, the match's start refused everyone in the party.
	need := int64(0)
	if klepto {
		need += h.money.KleptoStake
	}
	if rengar {
		need += h.money.RengarStake
	}
	if need > 0 {
		h.refreshBalance(c)
		h.mu.Lock()
		short := c.Balance < need
		h.mu.Unlock()
		if short {
			return bets.ErrBroke
		}
	}
	if err := h.claim(c); err != nil {
		return err
	}
	h.mu.Lock()
	// Training does not count as a match: one may queue from it.
	if c.room != nil && !c.room.isWatcher(c) && !c.room.training && !c.room.open || c.queued != 0 {
		h.mu.Unlock()
		return ErrInMatch
	}
	if len(h.rooms)-1 >= h.maxRooms { // minus the temple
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
	if size == AnyQueue {
		h.any = append(h.any, c)
	} else {
		h.queues[size] = append(h.queues[size], c)
	}
	party := h.fillLocked()
	h.mu.Unlock()
	if party != nil {
		h.propose(party)
	}
	h.broadcastLobby()
	return nil
}

// AcceptTime is how long a found match waits for every accept.
const AcceptTime = 10 * time.Second

// proposal is a match found, waiting for its players to accept.
type proposal struct {
	party    []*Client
	sizes    map[*Client]int // the queue each came from, to go back to
	accepted map[*Client]bool
	deadline time.Time
	timer    *time.Timer
	done     bool
}

// propose puts a found match to its players: a `found` message each, and
// the clock; without a ready check (AcceptTime 0) it starts at once.
func (h *Hub) propose(party []*Client) {
	if h.AcceptTime <= 0 {
		h.start(party)
		return
	}
	h.mu.Lock()
	p := &proposal{party: party, sizes: map[*Client]int{}, accepted: map[*Client]bool{}, deadline: h.now().Add(h.AcceptTime)}
	for _, c := range party {
		p.sizes[c] = c.queuedBefore
		c.found = p
	}
	p.timer = time.AfterFunc(h.AcceptTime, func() { h.resolve(p, nil) })
	msg := h.foundLocked(p)
	h.mu.Unlock()
	for _, c := range party {
		c.Send(msg)
	}
}

// foundLocked is the proposal as its players see it.
func (h *Hub) foundLocked(p *proposal) FoundMsg {
	m := FoundMsg{Type: "found", Size: len(p.party), Players: []Seat{}, Accepted: len(p.accepted), Seconds: math.Max(0, p.deadline.Sub(h.now()).Seconds())}
	for _, c := range p.party {
		m.Players = append(m.Players, c.Seat)
	}
	return m
}

// Accept marks a player's yes; with every yes in, the match starts.
func (h *Hub) Accept(c *Client) {
	h.mu.Lock()
	p := c.found
	if p == nil || p.done {
		h.mu.Unlock()
		return
	}
	p.accepted[c] = true
	all := len(p.accepted) == len(p.party)
	if all {
		p.done = true
		p.timer.Stop()
		for _, m := range p.party {
			m.found = nil
		}
	}
	h.mu.Unlock()
	if all {
		h.start(p.party)
	}
	h.broadcastLobby()
}

// resolve ends a proposal that did not get every yes: the ones who said
// no (decliner, or whoever stayed silent past the clock) leave the queue
// with a `declined` error; the others go back to the front of the queue
// they came from, and the queues are tried again.
func (h *Hub) resolve(p *proposal, decliner *Client) {
	h.mu.Lock()
	if p.done {
		h.mu.Unlock()
		return
	}
	p.done = true
	p.timer.Stop()
	var out, back []*Client
	for _, c := range p.party {
		c.found = nil
		if c == decliner || (decliner == nil && !p.accepted[c]) || c.gone {
			out = append(out, c)
			c.queued = 0
			continue
		}
		back = append(back, c)
		size := p.sizes[c]
		c.queued = size
		if size == AnyQueue {
			h.any = append([]*Client{c}, h.any...)
		} else {
			h.queues[size] = append([]*Client{c}, h.queues[size]...)
		}
	}
	party := h.fillLocked()
	h.mu.Unlock()
	for _, c := range out {
		if !c.gone {
			c.Send(ErrorMsg{Type: "error", Code: "declined"})
		}
	}
	if party != nil {
		h.propose(party)
	}
	h.broadcastLobby()
}

// fillLocked starts the first queue that fills, the smallest first: its
// own waiters, then those waiting for any, oldest first. Returns the
// party, or nil.
func (h *Hub) fillLocked() []*Client {
	for _, size := range Sizes {
		own := h.queues[size]
		if len(own)+len(h.any) < size {
			continue
		}
		var party []*Client
		if len(own) >= size {
			party = own[:size]
			h.queues[size] = append([]*Client(nil), own[size:]...)
		} else {
			take := size - len(own)
			party = append(append([]*Client(nil), own...), h.any[:take]...)
			h.queues[size] = nil
			h.any = append([]*Client(nil), h.any[take:]...)
		}
		for _, p := range party {
			p.queuedBefore = p.queued
			p.queued = 0
		}
		return party
	}
	return nil
}

// Train opens a training room for the client alone (docs/arena.md,
// Training): no stake, no prize, the dummy as company.
func (h *Hub) Train(c *Client) error {
	if c.ID == 0 {
		return ErrNotParticipant
	}
	if err := h.claim(c); err != nil {
		return err
	}
	h.mu.Lock()
	if c.room != nil && !c.room.isWatcher(c) {
		h.mu.Unlock()
		return ErrInMatch
	}
	if len(h.rooms)-1 >= h.maxRooms { // minus the temple
		h.mu.Unlock()
		return ErrFull
	}
	if c.room != nil && c.room.isWatcher(c) {
		c.room.unwatch(c)
	} else if c.room != nil && c.room.open {
		h.mu.Unlock()
		h.open.drop(c)
		h.mu.Lock()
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
// member still training or watching is pulled out of it first.
func (h *Hub) start(party []*Client) {
	h.mu.Lock()
	var trainings []*Room
	var temple []*Client
	for _, p := range party {
		if p.room != nil && p.room.training {
			trainings = append(trainings, p.room)
			p.room = nil
		} else if p.room != nil && p.room.open && !p.room.isWatcher(p) {
			temple = append(temple, p)
			p.room = nil
		} else if p.room != nil && p.room.isWatcher(p) {
			p.room.unwatch(p)
			p.room = nil
		}
	}
	h.mu.Unlock()
	for _, t := range trainings {
		t.stop()
	}
	for _, p := range temple {
		h.open.drop(p)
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
	room := newRoom(h, h.nextRoom, party, h.PickMap(len(party)))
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
	if c.room != nil {
		c.room.unwatch(c)
	}
	c.room = room // the queue stays: a waiting player may watch
	h.mu.Unlock()
	room.watch(c)
	h.broadcastLobby()
	return nil
}

func (h *Hub) dequeueLocked(c *Client) {
	if c.queued == 0 {
		return
	}
	if c.queued == AnyQueue {
		for i, other := range h.any {
			if other == c {
				h.any = append(h.any[:i:i], h.any[i+1:]...)
				break
			}
		}
		c.queued = 0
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
	paid := !room.training && !room.open // the temple, like training, has no money
	if paid {
		var err error
		party, loot := entrants(room.players), room.loot()
		for i := range party {
			party[i].Loot = loot[party[i].Player] // the treasure, paid with the rest
		}
		if won, err = h.bank.Settle(h.ctx, party, winner, room.kills(), room.started, h.now()); err != nil {
			h.log.Error("arena prize not paid", "room", room.id, "winner", winner, "err", err)
		}
	}
	if paid {
		h.refreshRanking()
		for _, p := range room.players {
			h.refreshBalance(p)
		}
	}
	// The end goes only to those still in this room: one who moved on (a
	// training stopped by their real match) must not hear it after the
	// match's start (the user, 2026-12-07: "fico no treino enquanto dou
	// queue, quando aceito nasço travado").
	h.mu.Lock()
	delete(h.rooms, room.id)
	var told []*Client
	for _, p := range room.players {
		if p.room == room || p.room == nil {
			told = append(told, p)
		}
		if p.room == room {
			p.room = nil
		}
	}
	for w := range room.watchers {
		if w.room == room {
			w.room = nil
			told = append(told, w)
		}
	}
	h.mu.Unlock()
	end := EndMsg{Type: "end", Room: room.id, Winner: winner, Won: won, Draw: draw, Training: room.training}
	for _, c := range told {
		c.Send(end)
	}
	h.broadcastLobby()
}

// Lobby is the lobby as the client sees it.
func (h *Hub) lobbyLocked(c *Client) LobbyMsg {
	m := LobbyMsg{Type: "lobby", Rooms: []RoomInfo{}, Queues: []QueueInfo{}, Money: h.money, Queued: c.queued, Ranking: h.ranking, Heroes: Heroes}
	if c.ID != 0 {
		seat := c.Seat
		m.Me = &seat
		balance := c.Balance
		m.Balance = &balance
	}
	if c.found != nil && !c.found.done {
		found := h.foundLocked(c.found)
		m.Found = &found
	}
	for _, size := range Sizes {
		q := QueueInfo{Size: size, Waiting: []Seat{}}
		for _, w := range h.queues[size] {
			q.Waiting = append(q.Waiting, w.Seat)
		}
		m.Queues = append(m.Queues, q)
	}
	anyQ := QueueInfo{Size: AnyQueue, Waiting: []Seat{}}
	for _, w := range h.any {
		anyQ.Waiting = append(anyQ.Waiting, w.Seat)
	}
	m.Queues = append(m.Queues, anyQ)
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
// Rooms counts the matches and trainings running, the temple aside.
func (h *Hub) Rooms() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms) - 1
}
