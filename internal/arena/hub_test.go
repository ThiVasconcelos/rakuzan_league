package arena

import (
	"context"
	"encoding/json"
	"log/slog"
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
	refuse error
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

func (f *fakeMoney) Settle(_ context.Context, entrants []bets.Entrant, winner int64, _, _ time.Time) (int64, error) {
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
	koba := h.Connect(Seat{ID: 1, Nickname: "Koba", Champion: "Garen"})
	leo := h.Connect(Seat{ID: 2, Nickname: "Leo", Champion: "Teemo"})
	fan := h.Connect(Seat{})
	for _, c := range []*Client{koba, leo, fan} {
		read(t, c, "lobby", time.Second) // the lobby each got on connecting
	}

	if err := h.Queue(fan, 2, false); err != ErrNotParticipant {
		t.Errorf("a watcher queues: %v, want %v", err, ErrNotParticipant)
	}
	if err := h.Queue(koba, 3, false); err != ErrBadSize {
		t.Errorf("queue of 3: %v, want %v", err, ErrBadSize)
	}
	if err := h.Queue(koba, 2, true); err != nil { // Koba with Kleptomancy
		t.Fatal(err)
	}
	if err := h.Queue(koba, 2, true); err != ErrInMatch {
		t.Errorf("queue twice: %v, want %v", err, ErrInMatch)
	}
	lobby := read(t, leo, "lobby", time.Second)
	if q := lobby["queues"].([]any)[0].(map[string]any); len(q["waiting"].([]any)) != 1 {
		t.Errorf("Leo's lobby shows %v waiting, want Koba alone", q["waiting"])
	}
	if err := h.Queue(leo, 2, false); err != nil {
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

	// Koba throws at Leo across the arena: spawns (-7,0) and (7,0).
	h.Handle(koba, ClientMsg{Type: "input", Aim: [2]float64{1, 0}, Throw: true})
	end := read(t, leo, "end", 5*time.Second)
	if end["winner"].(float64) != 1 || end["won"].(float64) != 50 {
		t.Errorf("end = %v, want Koba with 50", end)
	}
	read(t, fan, "end", time.Second)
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
	if err := h.Queue(koba, 2, false); err != nil {
		t.Errorf("queue after the match: %v", err)
	}
}

// A refused charge (someone broke) starts nothing and tells both.
func TestHubBroke(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	money := &fakeMoney{refuse: ErrFull} // any error: the code travels
	h := NewHub(ctx, money, rules, 10, slog.New(slog.DiscardHandler))
	a := h.Connect(Seat{ID: 1, Nickname: "A"})
	b := h.Connect(Seat{ID: 2, Nickname: "B"})
	_ = h.Queue(a, 2, true)
	_ = h.Queue(b, 2, true)
	if m := read(t, a, "error", time.Second); m["code"] != "arena_full" {
		t.Errorf("error = %v", m)
	}
	if h.Rooms() != 0 {
		t.Errorf("a room started although the charge was refused")
	}
	if err := h.Queue(a, 2, false); err != nil {
		t.Errorf("A cannot queue again: %v", err)
	}
}

// The house is full at maxRooms.
func TestHubFull(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewHub(ctx, &fakeMoney{}, rules, 1, slog.New(slog.DiscardHandler))
	a, b := h.Connect(Seat{ID: 1}), h.Connect(Seat{ID: 2})
	_ = h.Queue(a, 2, false)
	_ = h.Queue(b, 2, false)
	read(t, a, "start", time.Second)
	c := h.Connect(Seat{ID: 3})
	if err := h.Queue(c, 2, false); err != ErrFull {
		t.Errorf("third player with one room: %v, want %v", err, ErrFull)
	}
}

// A dropped player is eliminated after the grace; the other wins.
func TestHubDisconnect(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	money := &fakeMoney{}
	h := NewHub(ctx, money, rules, 10, slog.New(slog.DiscardHandler))
	a, b := h.Connect(Seat{ID: 1}), h.Connect(Seat{ID: 2})
	_ = h.Queue(a, 2, false)
	_ = h.Queue(b, 2, false)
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
