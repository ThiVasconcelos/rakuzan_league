package bets_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
)

// TestArenaMoney: the queue is free and the winner gets 10; Kleptomancy
// stakes 25 for 50, loses the 25, and gets it back on a draw; the stakes
// are all or none; conservation holds.
func TestArenaMoney(t *testing.T) {
	f := newFixture(t)
	koba, leo := f.player("Koba"), f.player("Leo")
	now := at(2026, time.December, 8, 12)
	free := []bets.Entrant{{Player: koba}, {Player: leo}}
	if err := f.e.Charge(t.Context(), free[:1], now); !errors.Is(err, bets.ErrArenaPlayers) {
		t.Errorf("one player: %v, want %v", err, bets.ErrArenaPlayers)
	}
	if err := f.e.Charge(t.Context(), []bets.Entrant{{Player: koba}, {Player: 0}}, now); !errors.Is(err, bets.ErrNotParticipant) {
		t.Errorf("a stranger: %v, want %v", err, bets.ErrNotParticipant)
	}
	// Free: nothing leaves, the winner gets 10.
	if err := f.e.Charge(t.Context(), free, now); err != nil {
		t.Fatal(err)
	}
	if got := f.wallet("Koba").Balance; got != 300 {
		t.Errorf("Koba charged for a free queue: %d", got)
	}
	if won, err := f.e.Settle(t.Context(), free, koba, now, now.Add(time.Minute)); err != nil || won != 10 {
		t.Fatalf("free win: %d, %v; want 10", won, err)
	}
	if got := f.wallet("Koba").Balance; got != 310 {
		t.Errorf("Koba after the free win: %d, want 310", got)
	}
	// Kleptomancy: Koba stakes 25, Leo plays free. Koba wins 50.
	mixed := []bets.Entrant{{Player: koba, Klepto: true}, {Player: leo}}
	if err := f.e.Charge(t.Context(), mixed, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := f.wallet("Koba").Balance; got != 285 {
		t.Errorf("Koba after staking: %d, want 285", got)
	}
	if won, err := f.e.Settle(t.Context(), mixed, koba, now, now.Add(3*time.Minute)); err != nil || won != 50 {
		t.Fatalf("klepto win: %d, %v; want 50", won, err)
	}
	if got := f.wallet("Koba").Balance; got != 335 {
		t.Errorf("Koba after the klepto win: %d, want 335", got)
	}
	// Koba stakes and loses: the 25 are gone; Leo gets the free 10.
	_ = f.e.Charge(t.Context(), mixed, now.Add(4*time.Minute))
	if won, err := f.e.Settle(t.Context(), mixed, leo, now, now.Add(5*time.Minute)); err != nil || won != 10 {
		t.Fatalf("Leo's free win: %d, %v; want 10", won, err)
	}
	if k, l := f.wallet("Koba").Balance, f.wallet("Leo").Balance; k != 310 || l != 310 {
		t.Errorf("after Koba's loss: Koba %d, Leo %d; want 310, 310", k, l)
	}
	// A draw gives the stake back.
	_ = f.e.Charge(t.Context(), mixed, now.Add(6*time.Minute))
	if won, err := f.e.Settle(t.Context(), mixed, 0, now, now.Add(7*time.Minute)); err != nil || won != 0 {
		t.Fatalf("draw: %d, %v; want 0", won, err)
	}
	if got := f.wallet("Koba").Balance; got != 310 {
		t.Errorf("Koba after a draw: %d, want 310", got)
	}
	// Leo all in: a klepto entry is refused for everyone.
	f.bet("Leo", f.series("JDG", "MDP"), "JDG", 310, now)
	both := []bets.Entrant{{Player: koba, Klepto: true}, {Player: leo, Klepto: true}}
	if err := f.e.Charge(t.Context(), both, now.Add(8*time.Minute)); !errors.Is(err, bets.ErrBroke) {
		t.Errorf("Leo broke: %v, want %v", err, bets.ErrBroke)
	}
	if got := f.wallet("Koba").Balance; got != 310 {
		t.Errorf("Koba charged although the match never started: %d", got)
	}
	if n := f.scalar(`SELECT COUNT(*) FROM arena_matches`); n != 4 {
		t.Errorf("matches recorded = %d, want 4", n)
	}
	f.checkConservation()
}
