package arena

import (
	"context"
	"sync"
	"time"
)

// Room is one match: its players, its watchers, the simulation, and the
// goroutine that steps it at 30 Hz and sends every tick to everyone.
type Room struct {
	id       int
	hub      *Hub
	players  []*Client
	started  time.Time
	training bool // one player and the dummy; no money, no end
	stopped  chan struct{}

	mu       sync.Mutex
	sim      *Sim
	inputs   map[int64]Input
	seqs     map[int64]int // the newest input seen per player: an older one arriving late is dropped
	watchers map[*Client]struct{}
	dropped  map[int64]time.Time // when a player's socket went, for the grace
}

func newRoom(h *Hub, id int, players []*Client, m *Map) *Room {
	ids := make([]int64, len(players))
	for i, p := range players {
		ids[i] = p.ID
	}
	sim := NewOn(m, ids)
	for _, p := range players {
		sim.SetChampion(p.ID, p.Champion)
	}
	return &Room{id: id, hub: h, players: players, started: h.now(), sim: sim, stopped: make(chan struct{}),
		inputs: map[int64]Input{}, seqs: map[int64]int{}, watchers: map[*Client]struct{}{}, dropped: map[int64]time.Time{}}
}

// newTraining is a room for one player and the dummy (docs/arena.md,
// Training).
func newTraining(h *Hub, id int, player *Client) *Room {
	r := newRoom(h, id, []*Client{player}, &Maps[0]) // the training ground: the first map
	r.sim = New([]int64{player.ID, DummyID})
	r.sim.SetChampion(player.ID, player.Champion)
	r.sim.Training = true
	r.training = true
	return r
}

// stop ends a training room from outside (the player left, or their
// real match starts). Idempotent.
func (r *Room) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case <-r.stopped:
	default:
		close(r.stopped)
	}
}

func (r *Room) seats() []Seat {
	out := make([]Seat, 0, len(r.players)+1)
	for _, p := range r.players {
		out = append(out, p.Seat)
	}
	if r.training {
		out = append(out, Seat{ID: DummyID, Champion: "Teemo"}) // the dummy: the client names it
	}
	return out
}

func (r *Room) startMsg(watching bool) StartMsg {
	m := r.sim.Map
	return StartMsg{Type: "start", Room: r.id, Players: r.seats(), Watching: watching, Training: r.training,
		Map: m.Name, Width: m.Width, Height: m.Height, Pillars: m.Pillars, Holes: m.Holes, Bridges: m.Bridges()}
}

// info is the lobby's view (called under the hub's lock; the sim's clock
// is read under the room's).
func (r *Room) info() RoomInfo {
	r.mu.Lock()
	left := MatchTime - r.sim.Time
	if r.sim.Phase == PhaseSudden {
		left = MatchTime + SuddenTime - r.sim.Time
	}
	phase := r.sim.Phase
	r.mu.Unlock()
	if left < 0 {
		left = 0
	}
	return RoomInfo{ID: r.id, Map: r.sim.Map.Name, Players: r.seats(), Left: int(left), Phase: phase}
}

// kills is each player's count at the end, for the bounties.
func (r *Room) kills() map[int64]int {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[int64]int{}
	for _, p := range r.sim.Players {
		out[p.ID] = p.Kills
	}
	return out
}

// input records a player's message. seq orders them: the fast lane
// (docs/arena.md, Architecture) may deliver out of order, and a stale
// one would undo a newer press; 0 (no seq) always counts.
func (r *Room) input(player int64, seq int, in Input) {
	r.mu.Lock()
	if seq != 0 {
		if seq <= r.seqs[player] {
			r.mu.Unlock()
			return
		}
		r.seqs[player] = seq
	}
	prev := r.inputs[player]
	in.Throw = in.Throw || prev.Throw
	in.Special = in.Special || prev.Special
	in.Dash = in.Dash || prev.Dash
	in.Slash = in.Slash || prev.Slash
	r.inputs[player] = in
	r.mu.Unlock()
}

func (r *Room) watch(c *Client) {
	r.mu.Lock()
	r.watchers[c] = struct{}{}
	r.mu.Unlock()
	c.Send(r.startMsg(true))
}

func (r *Room) unwatch(c *Client) {
	r.mu.Lock()
	delete(r.watchers, c)
	r.mu.Unlock()
}

func (r *Room) isWatcher(c *Client) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.watchers[c]
	return ok
}

// leave: a watcher is forgotten; a player gets the grace, then dies.
func (r *Room) leave(c *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.watchers[c]; ok {
		delete(r.watchers, c)
		return
	}
	r.dropped[c.ID] = r.hub.now()
}

// run is the room's life: the countdown, the ticks, the end.
func (r *Room) run(ctx context.Context) {
	for _, p := range r.players {
		p.Send(r.startMsg(false))
	}
	ticker := time.NewTicker(time.Second / 30) // Tick
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			r.finish(0, true)
			return
		case <-r.stopped:
			r.finish(0, true)
			return
		case <-ticker.C:
		}
		r.mu.Lock()
		now := r.hub.now()
		if r.training {
			r.sim.SetInput(DummyID, r.sim.DummyInput())
		}
		for id, at := range r.dropped {
			if now.Sub(at) >= DisconnectGrace {
				r.sim.Kill(id)
				delete(r.dropped, id)
			}
		}
		for id, in := range r.inputs {
			r.sim.SetInput(id, in)
			r.inputs[id] = Input{MoveX: in.MoveX, MoveY: in.MoveY, AimX: in.AimX, AimY: in.AimY, Charge: in.Charge, Recall: in.Recall} // levels stay, presses are spent
		}
		r.sim.Step()
		state := Snapshot(r.sim)
		over := r.sim.Phase == PhaseOver
		winner, draw := r.sim.Winner, r.sim.Draw
		watchers := make([]*Client, 0, len(r.watchers))
		for w := range r.watchers {
			watchers = append(watchers, w)
		}
		r.mu.Unlock()
		for _, p := range r.players {
			p.Send(state)
		}
		for _, w := range watchers {
			w.Send(state)
		}
		if over {
			r.finish(winner, draw)
			return
		}
	}
}

func (r *Room) finish(winner int64, draw bool) {
	r.hub.ended(r, winner, draw)
}
