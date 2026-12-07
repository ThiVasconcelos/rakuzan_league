package bets_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
)

// TestAdjust: an admin gives and takes Krakens; a take stops at zero; a
// stranger and a zero amount are refused.
func TestAdjust(t *testing.T) {
	f := newFixture(t)
	koba := f.player("Koba")
	now := at(2026, time.December, 8, 12)
	if _, err := f.e.Adjust(t.Context(), koba, 0, now); !errors.Is(err, bets.ErrBadAmount) {
		t.Errorf("zero: %v, want %v", err, bets.ErrBadAmount)
	}
	if _, err := f.e.Adjust(t.Context(), 0, 10, now); !errors.Is(err, bets.ErrNotParticipant) {
		t.Errorf("a stranger: %v, want %v", err, bets.ErrNotParticipant)
	}
	if after, err := f.e.Adjust(t.Context(), koba, 150, now); err != nil || after != 450 {
		t.Fatalf("give 150: %d, %v; want 450", after, err)
	}
	if after, err := f.e.Adjust(t.Context(), koba, -1000, now.Add(time.Minute)); err != nil || after != 0 {
		t.Fatalf("take 1000 of 450: %d, %v; want 0", after, err)
	}
	if got := f.wallet("Koba"); got.Balance != 0 || !got.Broke {
		t.Errorf("wallet after the take = %+v, want broke at 0", got)
	}
	if n := f.scalar(`SELECT COUNT(*) FROM ledger WHERE player_id = ? AND kind IN ('refund', 'fine') AND series_id IS NULL`, koba); n != 2 {
		t.Errorf("adjusting rows = %d, want 2", n)
	}
}
