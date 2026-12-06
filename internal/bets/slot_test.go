package bets_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
)

// TestSlot spins the machine a few thousand times with seeded dice and
// checks the algorithm's promises (docs/tavern.md, Slot machine): the
// reels show the prize drawn, prizes land near their chances, near misses
// dress up part of the losing spins, no dry streak outlives the pity
// timer, the jackpot pool grows a Kraken per spin and empties on a hit,
// Garen's tax is a share of the balance, and the first spin of a day is
// free. Then the pace and the broke rules, and conservation.
func TestSlot(t *testing.T) {
	f := newFixture(t)
	f.e.Seed(7)
	koba := f.player("Koba")
	rules := bets.DefaultSlotRules()
	// A fat wallet (alms count as money in for conservation), so the losses never stop the run.
	f.exec(`INSERT INTO ledger (player_id, season_id, kind, amount, created_at) VALUES (?, 1, 'alms', 100000, '2026-11-30T12:00:00Z')`, koba)
	const spins = 1500
	start := at(2026, time.December, 8, 12)
	counts := map[bets.Prize]int{}
	nearMisses, dry, longestDry, free, jackpots := 0, 0, 0, 0, 0
	pool := rules.JackpotSeed // the run lasts under a day: no daily growth
	for i := 0; i < spins; i++ {
		now := start.Add(time.Duration(i) * 2 * time.Second)
		s, err := f.e.SpinSlot(t.Context(), koba, now)
		if err != nil {
			t.Fatalf("spin %d: %v", i, err)
		}
		counts[s.Prize]++
		if s.Free {
			free++
		}
		three := s.Reels[0] == s.Reels[1] && s.Reels[1] == s.Reels[2]
		if three != (s.Prize != bets.PrizeNone) {
			t.Fatalf("spin %d: reels %v show %s", i, s.Reels, s.Prize)
		}
		if s.NearMiss {
			nearMisses++
			pair := s.Reels[0] == s.Reels[1] || s.Reels[1] == s.Reels[2] || s.Reels[0] == s.Reels[2]
			if s.Prize != bets.PrizeNone || !pair {
				t.Fatalf("spin %d: near miss %v on %s", i, s.Reels, s.Prize)
			}
		}
		after := s.Balance - s.Credit // the balance once the spin was paid for
		cost := rules.Spin
		if s.Free {
			cost = 0
		}
		if s.Delta != s.Credit-cost {
			t.Fatalf("spin %d: delta %d, credit %d, cost %d", i, s.Delta, s.Credit, cost)
		}
		pool += rules.JackpotFeed + (cost-min(s.Credit, 0))*rules.JackpotLossShare/100
		switch s.Prize {
		case bets.PrizeJackpot:
			jackpots++
			if s.Credit != pool {
				t.Fatalf("spin %d: jackpot paid %d, pool was %d", i, s.Credit, pool)
			}
			pool = rules.JackpotSeed
		case bets.PrizeBig:
			if s.Credit != rules.Big {
				t.Fatalf("spin %d: big paid %d", i, s.Credit)
			}
		case bets.PrizeMid:
			if s.Credit != rules.Mid {
				t.Fatalf("spin %d: mid paid %d", i, s.Credit)
			}
		case bets.PrizeRefund:
			if s.Credit != rules.Spin {
				t.Fatalf("spin %d: refund paid %d", i, s.Credit)
			}
		case bets.PrizeLose:
			if s.Credit != -rules.Lose {
				t.Fatalf("spin %d: lose took %d", i, s.Credit)
			}
		case bets.PrizeTax:
			if want := -max(after*rules.TaxPercent/100, 1); s.Credit != want {
				t.Fatalf("spin %d: tax took %d of %d, want %d", i, s.Credit, after, want)
			}
		case bets.PrizeSivir:
			if s.Credit != -rules.Sivir {
				t.Fatalf("spin %d: sivir took %d", i, s.Credit)
			}
		case bets.PrizeNone:
			if s.Credit != 0 {
				t.Fatalf("spin %d: nothing paid %d", i, s.Credit)
			}
		}
		if s.Jackpot != pool {
			t.Fatalf("spin %d: pool shown %d, want %d", i, s.Jackpot, pool)
		}
		if s.Credit > 0 {
			dry = 0
		} else {
			dry++
			longestDry = max(longestDry, dry)
		}
	}
	// The run spans 1500 × 2 s ≈ 50 min: one day, one free spin.
	if free != 1 {
		t.Errorf("free spins = %d, want 1", free)
	}
	if longestDry > rules.Pity {
		t.Errorf("longest dry streak = %d, want <= %d (the pity timer)", longestDry, rules.Pity)
	}
	// Chances within a few points of the table (the pity timer adds Mids).
	for i, p := range []bets.Prize{bets.PrizeJackpot, bets.PrizeBig, bets.PrizeMid, bets.PrizeRefund, bets.PrizeLose, bets.PrizeTax, bets.PrizeSivir} {
		want := float64(rules.Chances[i]) / 1000
		got := float64(counts[p]) / spins
		if got < want*0.5-0.005 || got > want*1.5+0.02 {
			t.Errorf("%s landed %.3f of spins, table says %.3f", p, got, want)
		}
	}
	if none := counts[bets.PrizeNone]; nearMisses < none*25/100 || nearMisses > none*55/100 {
		t.Errorf("near misses = %d of %d losing spins, want about %d%%", nearMisses, none, rules.NearMissPercent)
	}
	if got := f.scalar(`SELECT COUNT(*) FROM slot_spins`); got != spins {
		t.Errorf("slot_spins = %d, want %d", got, spins)
	}
	if got := f.scalar(`SELECT COUNT(*) FROM ledger WHERE kind = 'jackpot' AND amount < 0`); int(got) != jackpots {
		t.Errorf("jackpot hits in the ledger = %d, spins said %d", got, jackpots)
	}
	table, err := f.e.Table(t.Context(), koba, start.Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if table.Slot.Jackpot != pool || table.Slot.FreeSpinReady || table.Slot.Spins != spins || len(table.Slot.Last) != 10 ||
		table.Slot.Net != f.scalar(`SELECT SUM(delta) FROM slot_spins`) {
		t.Errorf("slot state = %+v, want pool %d, no free spin, %d spins, 10 last", table.Slot, pool, spins)
	}
	// The next day the free spin is back, and the pool has grown. Days
	// count from the last hit, or the first spin before any.
	if table, err = f.e.Table(t.Context(), koba, at(2026, time.December, 9, 1)); err != nil || !table.Slot.FreeSpinReady {
		t.Errorf("next morning: free spin ready = %v, %v; want true", table.Slot.FreeSpinReady, err)
	}
	anchor := start
	if jackpots > 0 {
		anchor = f.time(`SELECT MAX(created_at) FROM ledger WHERE kind = 'jackpot' AND amount < 0`)
	}
	later := anchor.Add(3*24*time.Hour + time.Hour)
	if table, err = f.e.Table(t.Context(), koba, later); err != nil || table.Slot.Jackpot != pool+3*rules.JackpotDaily {
		t.Errorf("three days later: jackpot = %d, %v; want %d", table.Slot.Jackpot, err, pool+3*rules.JackpotDaily)
	}
	f.checkConservation()
}

// time reads a stored stamp.
func (f *fixture) time(query string) time.Time {
	f.t.Helper()
	var s string
	if err := f.db.QueryRowContext(f.t.Context(), query).Scan(&s); err != nil {
		f.t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		f.t.Fatal(err)
	}
	return at
}

func TestSlotPaceAndBroke(t *testing.T) {
	f := newFixture(t)
	f.e.Seed(3)
	koba, leo := f.player("Koba"), f.player("Leo")
	now := at(2026, time.December, 8, 12)
	if _, err := f.e.SpinSlot(t.Context(), 0, now); !errors.Is(err, bets.ErrNotParticipant) {
		t.Errorf("nobody spins: %v, want %v", err, bets.ErrNotParticipant)
	}
	first, err := f.e.SpinSlot(t.Context(), koba, now)
	if err != nil || !first.Free || first.Delta != first.Credit {
		t.Fatalf("first spin of the day = %+v, %v; want free", first, err)
	}
	if _, err := f.e.SpinSlot(t.Context(), koba, now.Add(500*time.Millisecond)); !errors.Is(err, bets.ErrSlowDown) {
		t.Errorf("half a second later: %v, want %v", err, bets.ErrSlowDown)
	}
	second, err := f.e.SpinSlot(t.Context(), koba, now.Add(time.Second))
	if err != nil || second.Free {
		t.Fatalf("a second later = %+v, %v; want a paid spin", second, err)
	}
	if got := f.wallet("Koba").Balance; got != second.Balance || got != 300+first.Credit-5+second.Credit {
		t.Errorf("balance = %d, spin said %d, want %d", got, second.Balance, 300+first.Credit-5+second.Credit)
	}
	// Leo goes all in; broke, he still gets the day's free spin and nothing more.
	f.bet("Leo", f.series("JDG", "MDP"), "JDG", 300, now)
	spin, err := f.e.SpinSlot(t.Context(), leo, now)
	if err != nil || !spin.Free {
		t.Fatalf("broke Leo's free spin = %+v, %v", spin, err)
	}
	if spin.Balance < 5 {
		if _, err := f.e.SpinSlot(t.Context(), leo, now.Add(2*time.Second)); !errors.Is(err, bets.ErrBroke) {
			t.Errorf("broke Leo spins again: %v, want %v", err, bets.ErrBroke)
		}
	}
	// Slot rows never count as the alley pot.
	if pot := f.scalar(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id IS NULL AND kind <> 'jackpot'`); pot != 0 {
		t.Errorf("alley pot = %d, want 0", pot)
	}
	f.checkConservation()
}
