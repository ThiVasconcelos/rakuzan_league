package arena

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
)

// fakeMoney records the hub's two calls to the tavern.
type fakeMoney struct {
	mu      sync.Mutex
	charged [][]bets.Entrant
	paid    []struct {
		winner int64
		klepto bool
	}
	refuse  error
	balance int64 // what Balance reports; 0 means 500
}

func (f *fakeMoney) Charge(_ context.Context, entrants []bets.Entrant, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse != nil {
		return f.refuse
	}
	f.charged = append(f.charged, entrants)
	return nil
}

func (f *fakeMoney) ArenaRanking(context.Context) ([]bets.ArenaRank, error) {
	return []bets.ArenaRank{}, nil
}
func (f *fakeMoney) Balance(context.Context, int64) (int64, error) {
	if f.balance != 0 {
		return f.balance, nil
	}
	return 500, nil
}

func (f *fakeMoney) Settle(_ context.Context, entrants []bets.Entrant, winner int64, _ map[int64]int, _, _ time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	klepto := false
	for _, en := range entrants {
		if en.Player == winner {
			klepto = en.Klepto
		}
	}
	f.paid = append(f.paid, struct {
		winner int64
		klepto bool
	}{winner, klepto})
	if winner == 0 {
		return 0, nil
	}
	if klepto {
		return 50, nil
	}
	return 10, nil
}

var rules = bets.ArenaRules{Prize: 10, KleptoStake: 25, KleptoPrize: 50}

// read drains a client's messages until one of the type arrives, or gives up.
func read(t *testing.T, c *Client, want string, timeout time.Duration) map[string]any {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case raw := <-c.Out():
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatal(err)
			}
			if m["type"] == want {
				return m
			}
		case <-deadline:
			t.Fatalf("no %q message within %s", want, timeout)
		}
	}
}

// Two players queue: the entries are charged, the room starts, the first
// throw kills, the winner is paid the pot; a watcher sees it all.
func TestHubMatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	money := &fakeMoney{}
	h := NewHub(ctx, money, rules, 10, slog.New(slog.DiscardHandler))
	h.AcceptTime = 0                               // no ready check here: matches start at once
	h.PickMap = func(int) *Map { return &Maps[0] } // the alley: a straight shot between the spawns
	koba := h.Connect(Seat{ID: 1, Nickname: "Koba", Champion: "Garen"})
	leo := h.Connect(Seat{ID: 2, Nickname: "Leo", Champion: "Teemo"})
	fan := h.Connect(Seat{})
	for _, c := range []*Client{koba, leo, fan} {
		read(t, c, "lobby", time.Second) // the lobby each got on connecting
	}

	if err := h.Queue(fan, 2, false, false); err != ErrNotParticipant {
		t.Errorf("a watcher queues: %v, want %v", err, ErrNotParticipant)
	}
	if err := h.Queue(koba, 5, false, false); err != ErrBadSize {
		t.Errorf("queue of 3: %v, want %v", err, ErrBadSize)
	}
	if err := h.Queue(koba, 2, true, false); err != nil { // Koba with Kleptomancy
		t.Fatal(err)
	}
	if err := h.Queue(koba, 2, true, false); err != ErrInMatch {
		t.Errorf("queue twice: %v, want %v", err, ErrInMatch)
	}
	lobby := read(t, leo, "lobby", time.Second)
	if q := lobby["queues"].([]any)[0].(map[string]any); len(q["waiting"].([]any)) != 1 {
		t.Errorf("Leo's lobby shows %v waiting, want Koba alone", q["waiting"])
	}
	if err := h.Queue(leo, 2, false, false); err != nil {
		t.Fatal(err)
	}
	start := read(t, koba, "start", time.Second)
	room := int(start["room"].(float64))
	if len(money.charged) != 1 || !money.charged[0][0].Klepto || money.charged[0][1].Klepto {
		t.Errorf("charged %v; want Koba with Kleptomancy, Leo without", money.charged)
	}
	if seats := start["players"].([]any); seats[0].(map[string]any)["klepto"] != true {
		t.Errorf("start seats = %v, want Koba's Kleptomancy shown", seats)
	}
	if err := h.Watch(fan, room); err != nil {
		t.Fatal(err)
	}
	if s := read(t, fan, "start", time.Second); s["watching"] != true {
		t.Errorf("the fan's start = %v, want watching", s)
	}
	read(t, fan, "state", time.Second)

	// Koba charges a full throw at Leo across the arena: spawns (-7,0)
	// and (7,0); a tap would not reach.
	h.Handle(koba, ClientMsg{Type: "input", Aim: [2]float64{1, 0}, Charge: true})
	time.Sleep(time.Duration(ChargeTime*1.5*1000) * time.Millisecond)
	h.Handle(koba, ClientMsg{Type: "input", Aim: [2]float64{1, 0}, Throw: true})
	// The fan's queue is drained meanwhile: the flight across the alley
	// is longer than its buffer of frames.
	fanEnd := make(chan bool, 1)
	go func() {
		deadline := time.After(5 * time.Second)
		for {
			select {
			case raw := <-fan.Out():
				var m map[string]any
				if json.Unmarshal(raw, &m) == nil && m["type"] == "end" {
					fanEnd <- true
					return
				}
			case <-deadline:
				fanEnd <- false
				return
			}
		}
	}()
	end := read(t, leo, "end", 5*time.Second)
	if end["winner"].(float64) != 1 || end["won"].(float64) != 50 {
		t.Errorf("end = %v, want Koba with 50", end)
	}
	if !<-fanEnd {
		t.Errorf("the fan never got the end")
	}
	time.Sleep(50 * time.Millisecond)
	money.mu.Lock()
	paid := money.paid
	money.mu.Unlock()
	if len(paid) != 1 || paid[0].winner != 1 || !paid[0].klepto {
		t.Errorf("paid %v, want Koba with Kleptomancy", paid)
	}
	if h.Rooms() != 0 {
		t.Errorf("rooms still running: %d", h.Rooms())
	}
	// Everyone is free again: Koba may queue.
	if err := h.Queue(koba, 2, false, false); err != nil {
		t.Errorf("queue after the match: %v", err)
	}
}

// A refused charge (someone broke) starts nothing and tells both.
func TestHubBroke(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	money := &fakeMoney{refuse: ErrFull} // any error: the code travels
	h := NewHub(ctx, money, rules, 10, slog.New(slog.DiscardHandler))
	h.AcceptTime = 0
	a := h.Connect(Seat{ID: 1, Nickname: "A"})
	b := h.Connect(Seat{ID: 2, Nickname: "B"})
	_ = h.Queue(a, 2, true, false)
	_ = h.Queue(b, 2, true, false)
	if m := read(t, a, "error", time.Second); m["code"] != "arena_full" {
		t.Errorf("error = %v", m)
	}
	if h.Rooms() != 0 {
		t.Errorf("a room started although the charge was refused")
	}
	if err := h.Queue(a, 2, false, false); err != nil {
		t.Errorf("A cannot queue again: %v", err)
	}
}

// The house is full at maxRooms.
func TestHubFull(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewHub(ctx, &fakeMoney{}, rules, 1, slog.New(slog.DiscardHandler))
	h.AcceptTime = 0
	a, b := h.Connect(Seat{ID: 1}), h.Connect(Seat{ID: 2})
	_ = h.Queue(a, 2, false, false)
	_ = h.Queue(b, 2, false, false)
	read(t, a, "start", time.Second)
	c := h.Connect(Seat{ID: 3})
	if err := h.Queue(c, 2, false, false); err != ErrFull {
		t.Errorf("third player with one room: %v, want %v", err, ErrFull)
	}
}

// A dropped player is eliminated after the grace; the other wins.
func TestHubDisconnect(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	money := &fakeMoney{}
	h := NewHub(ctx, money, rules, 10, slog.New(slog.DiscardHandler))
	h.AcceptTime = 0
	a, b := h.Connect(Seat{ID: 1}), h.Connect(Seat{ID: 2})
	_ = h.Queue(a, 2, false, false)
	_ = h.Queue(b, 2, false, false)
	read(t, a, "start", time.Second)
	// The clock jumps past the grace once b is gone.
	base := time.Now()
	h.now = func() time.Time { return base }
	h.Disconnect(b)
	h.now = func() time.Time { return base.Add(DisconnectGrace + time.Second) }
	end := read(t, a, "end", 3*time.Second)
	if end["winner"].(float64) != 1 {
		t.Errorf("end = %v, want A", end)
	}
}

// Training: a room for one with the dummy, no money; the queue is open
// from it, and a filled queue pulls the player out into the real match.
func TestHubTraining(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	money := &fakeMoney{}
	h := NewHub(ctx, money, rules, 10, slog.New(slog.DiscardHandler))
	h.AcceptTime = 0
	a, b := h.Connect(Seat{ID: 1, Nickname: "A"}), h.Connect(Seat{ID: 2, Nickname: "B"})
	fan := h.Connect(Seat{})
	if err := h.Train(fan); err != ErrNotParticipant {
		t.Errorf("a watcher trains: %v, want %v", err, ErrNotParticipant)
	}
	if err := h.Train(a); err != nil {
		t.Fatal(err)
	}
	start := read(t, a, "start", time.Second)
	if start["training"] != true || len(start["players"].([]any)) != 2 {
		t.Errorf("training start = %v", start)
	}
	room := int(start["room"].(float64))
	if err := h.Watch(fan, room); err != ErrNoRoom {
		t.Errorf("watching a training room: %v, want %v", err, ErrNoRoom)
	}
	// Kill the dummy (it strolls: aim at where it is, throw whenever the
	// boomerang is back in hand): it comes back.
	// The dummy's loop passes behind the pillars for most of its first
	// 9 s; the clean shot comes late, and the respawn takes 2 s more.
	deadline := time.After(20 * time.Second)
	killed, back := false, false
	held := 0 // ticks the throw has charged
	thrown := false
	var lastX, lastY float64
	for !back {
		select {
		case raw := <-a.Out():
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			if players, ok := m["players"].([]any); ok && len(players) == 2 {
				me, dummy := players[0].(map[string]any), players[1].(map[string]any)
				dx, dy := dummy["x"].(float64), dummy["y"].(float64)
				// Lead the target: where it will be when the boomerang arrives.
				vx, vy := (dx-lastX)*30, (dy-lastY)*30
				lastX, lastY = dx, dy
				flight := math.Hypot(dx-me["x"].(float64), dy-me["y"].(float64)) / BoomSpeed
				aim := [2]float64{dx + vx*flight - me["x"].(float64), dy + vy*flight - me["y"].(float64)}
				// Charge a full throw (the dummy spawns 14 m away), then
				// release once the dummy will keep its heading for the whole
				// flight (it turns every 4 s); empty-handed, the button would
				// only recall, so the press goes out once.
				if me["holding"] == true {
					held++
				} else {
					held = 0
				}
				steady := 4-math.Mod(m["t"].(float64), 4) > flight+0.3
				// The alley's trash cans block a throw too (trash.go).
				var cans []Pillar
				if cs, _ := m["cans"].([]any); cs != nil {
					for _, c := range cs {
						cm := c.(map[string]any)
						cans = append(cans, Pillar{cm["x"].(float64), cm["y"].(float64), CanRadius * 2, CanRadius * 2})
					}
				}
				clear := lineClear(me["x"].(float64), me["y"].(float64), aim, cans)
				throw := held >= 25 && steady && clear && !thrown
				if throw {
					thrown = true
				}
				recall := false
				if me["holding"] != true {
					thrown = false
					// A fallen boomerang (a pillar in the way): hold the recall
					// until it is back in hand (a pull let go stops it).
					if booms, _ := m["boomerangs"].([]any); len(booms) == 1 {
						bm := booms[0].(map[string]any)
						recall = bm["stopped"] == true || bm["returning"] == true
					}
				}
				h.Handle(a, ClientMsg{Type: "input", Aim: aim, Charge: held > 0 && !throw, Throw: throw, Recall: recall})
			}
			if evs, ok := m["events"].([]any); ok {
				for _, e := range evs {
					kind := e.(map[string]any)["kind"]
					if kind == "kill" {
						killed = true
					}
					if kind == "respawn" && killed {
						back = true
					}
				}
			}
		case <-deadline:
			t.Fatalf("no kill and respawn in training (killed %v)", killed)
		}
	}
	// Queue from training; B fills it: the training ends, the match starts.
	if err := h.Queue(a, 2, false, false); err != nil {
		t.Fatalf("queue from training: %v", err)
	}
	if err := h.Queue(b, 2, false, false); err != nil {
		t.Fatal(err)
	}
	s2 := read(t, a, "start", 2*time.Second)
	if s2["training"] == true || int(s2["room"].(float64)) == room {
		t.Errorf("after the queue filled: start = %v, want a real room", s2)
	}
	if len(money.charged) != 1 {
		t.Errorf("charged %v, want once for the real match", money.charged)
	}
	time.Sleep(100 * time.Millisecond)
	money.mu.Lock()
	paid := len(money.paid)
	money.mu.Unlock()
	if paid != 0 {
		t.Errorf("the training room settled money: %d", paid)
	}
	if h.Rooms() != 1 {
		t.Errorf("rooms = %d, want the real one alone", h.Rooms())
	}
}

// lineClear: no pillar on the straight line from (x, y) along aim.
func lineClear(x, y float64, aim [2]float64, extra []Pillar) bool {
	l := math.Hypot(aim[0], aim[1])
	for d := 0.0; d <= l; d += 0.2 {
		px, py := x+aim[0]/l*d, y+aim[1]/l*d
		for _, p := range append(append([]Pillar{}, Pillars...), extra...) {
			if math.Abs(px-p.X) < p.W/2+BoomRadius+0.1 && math.Abs(py-p.Y) < p.H/2+BoomRadius+0.1 {
				return false
			}
		}
	}
	return true
}

// TestHubQueues: a queue of three fills with three; "the first that
// fills" joins whichever sized queue completes first — two waiting for
// any make a match of two.
func TestHubQueues(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewHub(ctx, &fakeMoney{}, rules, 10, slog.New(slog.DiscardHandler))
	h.AcceptTime = 0
	h.PickMap = func(int) *Map { return &Maps[0] }
	a, b, c := h.Connect(Seat{ID: 1, Nickname: "A"}), h.Connect(Seat{ID: 2, Nickname: "B"}), h.Connect(Seat{ID: 3, Nickname: "C"})
	for _, cl := range []*Client{a, b} {
		if err := h.Queue(cl, 3, false, false); err != nil {
			t.Fatal(err)
		}
	}
	lobby := read(t, c, "lobby", time.Second)
	if lobby["balance"] != 500.0 {
		t.Errorf("lobby balance = %v, want 500", lobby["balance"])
	}
	if err := h.Queue(c, AnyQueue, false, false); err != nil { // the third seat of the three
		t.Fatal(err)
	}
	start := read(t, a, "start", time.Second)
	if players := start["players"].([]any); len(players) != 3 {
		t.Fatalf("a queue of three started with %d", len(players))
	}
	d, e := h.Connect(Seat{ID: 4, Nickname: "D"}), h.Connect(Seat{ID: 5, Nickname: "E"})
	_ = h.Queue(d, AnyQueue, false, false)
	_ = h.Queue(e, AnyQueue, false, false)
	if start := read(t, d, "start", time.Second); len(start["players"].([]any)) != 2 {
		t.Errorf("two waiting for any should make a match of two: %v", start["players"])
	}
	f := h.Connect(Seat{ID: 6, Nickname: "F"})
	_ = h.Queue(f, AnyQueue, false, false)
	h.Handle(f, ClientMsg{Type: "leave"})
	h.mu.Lock()
	left := len(h.any)
	h.mu.Unlock()
	if left != 0 || f.queued != 0 {
		t.Errorf("leaving the any queue: %d waiting, queued %d", left, f.queued)
	}
}

// TestHubAccept: a found match waits for every yes; one no (or silence
// past the clock) drops that player from the queue and sends the others
// back to the front of it; every yes starts the match.
func TestHubAccept(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewHub(ctx, &fakeMoney{}, rules, 10, slog.New(slog.DiscardHandler))
	h.AcceptTime = 150 * time.Millisecond
	h.PickMap = func(int) *Map { return &Maps[0] }
	a, b := h.Connect(Seat{ID: 1, Nickname: "A"}), h.Connect(Seat{ID: 2, Nickname: "B"})
	_ = h.Queue(a, 2, false, false)
	_ = h.Queue(b, 2, false, false)
	found := read(t, a, "found", time.Second)
	if found["size"] != 2.0 || found["accepted"] != 0.0 {
		t.Fatalf("found = %v", found)
	}
	h.Handle(a, ClientMsg{Type: "accept"})
	// B stays silent: out; A is back in the queue.
	if e := read(t, b, "error", time.Second); e["code"] != "declined" {
		t.Errorf("B's error = %v, want declined", e)
	}
	lobby := read(t, a, "lobby", time.Second)
	for lobby["queued"] != 2.0 || lobby["found"] != nil {
		lobby = read(t, a, "lobby", time.Second)
	}
	if b.queued != 0 || a.queued != 2 {
		t.Errorf("after the clock: a queued %d (want 2), b queued %d (want 0)", a.queued, b.queued)
	}
	// C joins: found again; a no from C drops C alone.
	c := h.Connect(Seat{ID: 3, Nickname: "C"})
	_ = h.Queue(c, 2, false, false)
	read(t, c, "found", time.Second)
	h.Handle(c, ClientMsg{Type: "leave"})
	if e := read(t, c, "error", time.Second); e["code"] != "declined" {
		t.Errorf("C's error = %v, want declined", e)
	}
	if a.queued != 2 || c.queued != 0 {
		t.Errorf("after C's no: a queued %d, c queued %d", a.queued, c.queued)
	}
	// D joins and both say yes: the match starts.
	d := h.Connect(Seat{ID: 4, Nickname: "D"})
	_ = h.Queue(d, 2, false, false)
	read(t, d, "found", time.Second)
	h.Handle(a, ClientMsg{Type: "accept"})
	h.Handle(d, ClientMsg{Type: "accept"})
	if s := read(t, a, "start", time.Second); len(s["players"].([]any)) != 2 {
		t.Errorf("start = %v", s)
	}
}

// TestHubQueueStays: a waiting player may watch a match or train and close
// either without leaving the queue; the match found pulls them out of the
// seat they are in.
func TestHubQueueStays(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewHub(ctx, &fakeMoney{}, rules, 10, slog.New(slog.DiscardHandler))
	h.AcceptTime = 0
	h.PickMap = func(int) *Map { return &Maps[0] }
	a, b := h.Connect(Seat{ID: 1, Nickname: "A"}), h.Connect(Seat{ID: 2, Nickname: "B"})
	_ = h.Queue(a, 2, false, false)
	_ = h.Queue(b, 2, false, false)
	start := read(t, a, "start", time.Second)
	id := int(start["room"].(float64))
	read(t, b, "start", time.Second)
	c := h.Connect(Seat{ID: 3, Nickname: "C"})
	_ = h.Queue(c, 3, false, false)
	if err := h.Watch(c, id); err != nil {
		t.Fatal(err)
	}
	if c.queued != 3 {
		t.Errorf("watching: queued %d, want 3", c.queued)
	}
	h.Handle(c, ClientMsg{Type: "leave"})
	if c.queued != 3 || c.room != nil {
		t.Errorf("after the watch: queued %d (want 3), room %v (want none)", c.queued, c.room != nil)
	}
	if err := h.Train(c); err != nil {
		t.Fatal(err)
	}
	h.Handle(c, ClientMsg{Type: "leave"})
	read(t, c, "end", time.Second) // the training room's goodbye clears the seat
	h.mu.Lock()
	queued, seated := c.queued, c.room != nil
	h.mu.Unlock()
	if queued != 3 || seated {
		t.Errorf("after training: queued %d (want 3), room %v (want none)", queued, seated)
	}
	h.Handle(c, ClientMsg{Type: "leave"})
	if c.queued != 0 {
		t.Errorf("after the lobby's leave: queued %d, want 0", c.queued)
	}
	// Watching when the queue fills: the watcher's seat goes, the match starts.
	_ = h.Queue(c, 2, false, false)
	_ = h.Watch(c, id)
	d := h.Connect(Seat{ID: 4, Nickname: "D"})
	_ = h.Queue(d, 2, false, false)
	s := read(t, c, "start", time.Second) // the watched room's own start first
	for s["watching"] == true {
		s = read(t, c, "start", time.Second)
	}
	if s["room"] == float64(id) || len(s["players"].([]any)) != 2 {
		t.Errorf("start = %v", s)
	}
	h.mu.Lock()
	watching := h.rooms[id].isWatcher(c)
	h.mu.Unlock()
	if watching {
		t.Error("C still watches the first room")
	}
}

// TestHubOneSeat: the same player on two sockets. A queue from the second
// drops the first (told `replaced`); while the first plays a running
// match, the second is refused (`elsewhere`).
func TestHubOneSeat(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewHub(ctx, &fakeMoney{}, rules, 10, slog.New(slog.DiscardHandler))
	h.AcceptTime = 0
	h.PickMap = func(int) *Map { return &Maps[0] }
	phone := h.Connect(Seat{ID: 1, Nickname: "A"})
	_ = h.Queue(phone, 3, false, false)
	desk := h.Connect(Seat{ID: 1, Nickname: "A"}) // connected after: an idle twin is left alone until it queues
	if err := h.Queue(desk, 2, false, false); err != nil {
		t.Fatal(err)
	}
	if e := read(t, phone, "error", time.Second); e["code"] != "replaced" {
		t.Errorf("the phone's error = %v, want replaced", e)
	}
	select {
	case <-phone.Done():
	default:
		t.Error("the phone should be kicked")
	}
	if phone.queued != 0 || desk.queued != 2 {
		t.Errorf("queued: phone %d (want 0), desk %d (want 2)", phone.queued, desk.queued)
	}
	// The desk plays; a new phone socket cannot queue nor train.
	b := h.Connect(Seat{ID: 2, Nickname: "B"})
	_ = h.Queue(b, 2, false, false)
	read(t, desk, "start", time.Second)
	phone2 := h.Connect(Seat{ID: 1, Nickname: "A"})
	if err := h.Queue(phone2, 2, false, false); !errors.Is(err, ErrElsewhere) {
		t.Errorf("queue while playing elsewhere = %v, want ErrElsewhere", err)
	}
	if err := h.Train(phone2); !errors.Is(err, ErrElsewhere) {
		t.Errorf("train while playing elsewhere = %v, want ErrElsewhere", err)
	}
}

// TestHubTemple: the temple is always there; players come and go (the
// others learn the seats), anyone may watch, a tenth seat fills it, a
// queue from it works and the match found pulls the player out.
func TestHubTemple(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewHub(ctx, &fakeMoney{}, rules, 10, slog.New(slog.DiscardHandler))
	h.AcceptTime = 0
	h.PickMap = func(int) *Map { return &Maps[0] }
	a := h.Connect(Seat{ID: 1, Nickname: "A"})
	lobby := read(t, a, "lobby", time.Second)
	if rooms := lobby["rooms"].([]any); len(rooms) != 1 || rooms[0].(map[string]any)["open"] != true {
		t.Fatalf("the lobby should list the temple: %v", lobby["rooms"])
	}
	if err := h.JoinOpen(a); err != nil {
		t.Fatal(err)
	}
	if s := read(t, a, "start", time.Second); s["open"] != true || s["map"] != "Templo Wuju" || len(s["players"].([]any)) != 1 {
		t.Errorf("start = %v", s)
	}
	b := h.Connect(Seat{ID: 2, Nickname: "B"})
	_ = h.JoinOpen(b)
	if m := read(t, a, "seats", time.Second); len(m["players"].([]any)) != 2 {
		t.Errorf("A's seats = %v, want two", m)
	}
	w := h.Connect(Seat{})
	if err := h.Watch(w, 0); err != nil {
		t.Fatalf("watch the temple: %v", err)
	}
	read(t, w, "state", time.Second)
	// A leaves: B and the watcher learn it; A is free to train.
	h.Handle(a, ClientMsg{Type: "leave"})
	if m := read(t, b, "seats", time.Second); len(m["players"].([]any)) != 1 {
		t.Errorf("B's seats after A left = %v", m)
	}
	if a.room != nil {
		t.Error("A should be out of the temple")
	}
	// Ten in: the eleventh is refused.
	for id := int64(3); id <= 11; id++ {
		c := h.Connect(Seat{ID: id})
		if err := h.JoinOpen(c); err != nil {
			t.Fatalf("player %d: %v", id, err)
		}
	}
	if err := h.JoinOpen(h.Connect(Seat{ID: 12})); !errors.Is(err, ErrFull) {
		t.Errorf("the eleventh = %v, want ErrFull", err)
	}
	if h.Rooms() != 0 {
		t.Errorf("rooms = %d, want none but the temple", h.Rooms())
	}
	// B queues from the temple; the match found pulls B out of it.
	if err := h.Queue(b, 2, false, false); err != nil {
		t.Fatal(err)
	}
	c := h.Connect(Seat{ID: 20, Nickname: "C"})
	_ = h.Queue(c, 2, false, false)
	s := read(t, b, "start", time.Second)
	for s["open"] == true {
		s = read(t, b, "start", time.Second)
	}
	h.mu.Lock()
	n := len(h.open.players)
	h.mu.Unlock()
	if n != 9 {
		t.Errorf("the temple holds %d, want 9 after B left for the match", n)
	}
}

// TestTrainingMap: the trainee picks the training ground's map; the room
// starts over on it with both in it, and an unknown name changes nothing.
func TestTrainingMap(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewHub(ctx, &fakeMoney{}, rules, 10, slog.New(slog.DiscardHandler))
	c := h.Connect(Seat{ID: 1, Nickname: "A"})
	if err := h.Train(c); err != nil {
		t.Fatal(err)
	}
	read(t, c, "start", time.Second)
	h.Handle(c, ClientMsg{Type: "dummy", Dummy: &DummyOpts{Map: "Forja do Ornn"}})
	s := read(t, c, "start", time.Second)
	if s["map"] != "Forja do Ornn" || len(s["players"].([]any)) != 2 || len(s["maps"].([]any)) != len(Maps)-1 {
		t.Errorf("start after the pick = map %v, players %v, maps %v", s["map"], s["players"], s["maps"])
	}
	h.Handle(c, ClientMsg{Type: "dummy", Dummy: &DummyOpts{Map: "Nowhere"}})
	h.mu.Lock()
	name := c.room.sim.Map.Name
	h.mu.Unlock()
	if name != "Forja do Ornn" {
		t.Errorf("an unknown map moved the training to %s", name)
	}
}

// TestHubTrainAcceptMoves: training while queued, the match is found and
// accepted; in the real match the player's inputs move them (the user,
// 2026-12-07: "fico no treino enquanto dou queue, quando aceito nasço
// travado"). The messages' order is logged for the client's sake.
func TestHubTrainAcceptMoves(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewHub(ctx, &fakeMoney{}, rules, 10, slog.New(slog.DiscardHandler))
	h.AcceptTime = 2 * time.Second
	h.PickMap = func(int) *Map { return &Maps[0] }
	a, b := h.Connect(Seat{ID: 1, Nickname: "A"}), h.Connect(Seat{ID: 2, Nickname: "B"})
	if err := h.Train(a); err != nil {
		t.Fatal(err)
	}
	read(t, a, "start", time.Second)
	_ = h.Queue(a, 2, false, false)
	_ = h.Queue(b, 2, false, false)
	read(t, a, "found", time.Second)
	h.Handle(a, ClientMsg{Type: "accept"})
	h.Handle(b, ClientMsg{Type: "accept"})
	// Everything A gets from here, in order, until the real start.
	var order []string
	var start map[string]any
	deadline := time.After(2 * time.Second)
	for start == nil {
		select {
		case raw := <-a.Out():
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			kind, _ := m["type"].(string)
			if kind != "state" {
				order = append(order, fmt.Sprintf("%s(training=%v room=%v)", kind, m["training"], m["room"]))
			}
			if kind == "start" && m["training"] != true {
				start = m
			}
		case <-deadline:
			t.Fatalf("no real start; got %v", order)
		}
	}
	// What follows the start: a training "end" after it would send the
	// page back to the lobby, leaving the player stuck.
	after := time.After(300 * time.Millisecond)
	for done := false; !done; {
		select {
		case raw := <-a.Out():
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			if kind, _ := m["type"].(string); kind != "state" {
				order = append(order, fmt.Sprintf("%s(training=%v room=%v)", kind, m["training"], m["room"]))
			}
		case <-after:
			done = true
		}
	}
	for _, o := range order[1:] {
		if strings.HasPrefix(o, "end(") {
			t.Errorf("an end reached A after the real start: %v", order)
		}
	}
	h.mu.Lock()
	room := a.room
	h.mu.Unlock()
	if room == nil || room.training {
		t.Fatalf("A's room after the start: %v", room)
	}
	room.mu.Lock()
	x0 := room.sim.player(1).X
	room.mu.Unlock()
	for i := 1; i <= 30; i++ {
		h.Handle(a, ClientMsg{Type: "input", Seq: 100000 + i, Move: [2]float64{0, 1}})
		time.Sleep(time.Second / 30)
	}
	room.mu.Lock()
	p := room.sim.player(1)
	moved := p.Y != 0 || p.X != x0
	y := p.Y
	room.mu.Unlock()
	if !moved {
		t.Errorf("A does not move in the real match: y %.2f", y)
	}
}

// TestHubQueueShort: a queue with stakes the balance cannot cover is
// refused up front; free, the same player queues.
func TestHubQueueShort(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewHub(ctx, &fakeMoney{balance: 20}, rules, 10, slog.New(slog.DiscardHandler)) // under Kleptomancy's 25
	a := h.Connect(Seat{ID: 1, Nickname: "A"})
	if err := h.Queue(a, 2, true, false); !errors.Is(err, bets.ErrBroke) {
		t.Errorf("Kleptomancy on 20 = %v, want ErrBroke", err)
	}
	if err := h.Queue(a, 2, false, false); err != nil {
		t.Errorf("free = %v", err)
	}
}
