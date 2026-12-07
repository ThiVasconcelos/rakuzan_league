package bets_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
)

// TestSlot spins the machine a couple thousand times with seeded dice and
// checks the algorithm's promises (docs/tavern.md, Slot machine): the
// reels show the prize drawn, prizes land near their chances, pairs pay
// their share, Rengar's free spins play first and cost nothing, no dry
// streak outlives the pity timer, the jackpot pool grows with every spin
// and with what the machine takes and empties on a hit, Garen's tax is a
// share of the balance, wins scale with the coins, and the first spin of
// a day is free. Then conservation.
func TestSlot(t *testing.T) {
	f := newFixture(t)
	f.e.Seed(7)
	koba := f.player("Koba")
	rules := bets.DefaultSlotRules()
	// A fat wallet (alms count as money in for conservation), so the losses never stop the run.
	f.exec(`INSERT INTO ledger (player_id, season_id, kind, amount, created_at) VALUES (?, 1, 'alms', 100000, '2026-11-30T12:00:00Z')`, koba)
	const spins = 1500
	const coins = 3
	start := at(2026, time.December, 8, 12)
	counts := map[bets.Prize]int{}
	pairs, dry, longestDry, free, jackpots, bonusLeft := 0, 0, 0, 0, 0, 0
	// Tuesday noon: the week's pot has grown a day since Monday 00:00; the
	// run lasts under a day more.
	pool := rules.JackpotSeed + rules.JackpotDaily
	times := rules.MaxTimes // MAX: prizes and penalties doubled
	for i := 0; i < spins; i++ {
		now := start.Add(time.Duration(i) * 2 * time.Second)
		// The taxes eat a fat wallet fast at MAX: top it up (as alms) so
		// the run never stops; conservation counts alms as money in.
		if f.wallet("Koba").Balance < 5000 {
			f.exec(`INSERT INTO ledger (player_id, season_id, kind, amount, created_at) VALUES (?, 1, 'alms', 100000, ?)`, koba, now.Add(-time.Second).UTC().Format(time.RFC3339))
		}
		s, err := f.e.SpinSlot(t.Context(), koba, coins, now)
		if err != nil {
			t.Fatalf("spin %d: %v", i, err)
		}
		counts[s.Prize]++
		if s.Free {
			free++
		}
		if s.Bonus != (bonusLeft > 0) {
			t.Fatalf("spin %d: bonus %v with %d bonus spins left", i, s.Bonus, bonusLeft)
		}
		if s.Bonus {
			bonusLeft--
		}
		wantCoins := coins
		if s.Free {
			wantCoins = 1
		}
		if s.Coins != wantCoins {
			t.Fatalf("spin %d: coins %d, want %d", i, s.Coins, wantCoins)
		}
		var cost int64
		if !s.Free && !s.Bonus {
			cost = rules.Spin * int64(s.Coins)
		}
		if s.Cost != cost || s.Delta != s.Credit-cost {
			t.Fatalf("spin %d: cost %d, delta %d, credit %d; want cost %d", i, s.Cost, s.Delta, s.Credit, cost)
		}
		three := s.Reels[0] == s.Reels[1] && s.Reels[1] == s.Reels[2]
		pair := bets.PairOf(s.Prize)
		if three != (s.Prize != bets.PrizeNone && pair == "") {
			t.Fatalf("spin %d: reels %v show %s", i, s.Reels, s.Prize)
		}
		if pair != "" {
			pairs++
			n := 0
			for _, r := range s.Reels {
				if r == pair {
					n++
				}
			}
			if n != 2 {
				t.Fatalf("spin %d: pair of %s on %v", i, pair, s.Reels)
			}
		}
		after := s.Balance - s.Credit // the balance once the spin was paid for
		shown := pool                 // the pool as the machine showed it before this spin
		pool += rules.JackpotFeed + (cost-min(s.Credit, 0))*rules.JackpotLossShare/100
		switch s.Prize {
		case bets.PrizeJackpot:
			// No closed week waits: the hit pays the seed alone, and this
			// week's pot goes on.
			jackpots++
			if s.Credit != rules.JackpotSeed {
				t.Fatalf("spin %d: jackpot paid %d, want the seed %d", i, s.Credit, rules.JackpotSeed)
			}
		case bets.PrizeBig:
			if s.Credit != rules.Big*times {
				t.Fatalf("spin %d: big paid %d at %d coins", i, s.Credit, s.Coins)
			}
		case bets.PrizeMid:
			if s.Credit != rules.Mid*times {
				t.Fatalf("spin %d: mid paid %d at %d coins", i, s.Credit, s.Coins)
			}
		case bets.PrizeRefund:
			if s.Credit != cost {
				t.Fatalf("spin %d: refund paid %d, the spin cost %d", i, s.Credit, cost)
			}
		case bets.PrizeRengar:
			bonusLeft += rules.BonusSpins
			if s.Credit != 0 || s.BonusLeft != bonusLeft {
				t.Fatalf("spin %d: rengar paid %d, bonus left %d, want %d", i, s.Credit, s.BonusLeft, bonusLeft)
			}
		case bets.PrizeSmall:
			if s.Credit != rules.Small*times {
				t.Fatalf("spin %d: small paid %d at %d coins", i, s.Credit, s.Coins)
			}
		case bets.PrizeTax:
			if want := -max(after*rules.TaxPercent*times/100, 1); s.Credit != want {
				t.Fatalf("spin %d: tax took %d of %d, want %d", i, s.Credit, after, want)
			}
		case bets.PrizeTaxGold:
			if want := -max(after*rules.TaxGold*times/100, 1); s.Credit != want {
				t.Fatalf("spin %d: golden tax took %d of %d, want %d", i, s.Credit, after, want)
			}
		case bets.PrizeSivir:
			if s.Credit != -rules.Sivir*times {
				t.Fatalf("spin %d: sivir took %d at %d coins", i, s.Credit, s.Coins)
			}
		case bets.PrizeNone:
			if s.Credit != 0 {
				t.Fatalf("spin %d: nothing paid %d", i, s.Credit)
			}
		default:
			// Pairs count at three coins (the free spin plays one: nothing).
			var want int64
			switch {
			case pair == bets.SymbolRengar: // a spin at any coins
				bonusLeft++
			case s.Coins < rules.MaxCoins && pair == bets.SymbolKaisa:
				want = rules.Mid * rules.PairThirdPercent / 100
			case s.Coins < rules.MaxCoins:
			case pair == bets.SymbolVelkoz:
				want = min(max(shown*rules.PairVelkozPercent/100, rules.PairVelkozMin), rules.PairVelkozMax)
			case pair == bets.SymbolGragas:
				want = rules.Big * times * rules.PairShare / 100
			case pair == bets.SymbolKaisa:
				want = rules.Mid * times * rules.PairShare / 100
			case pair == bets.SymbolTeemo || pair == bets.SymbolKaisaX:
				want = rules.Small * times * rules.PairShare / 100
			case pair == bets.SymbolBall:
			case pair == bets.SymbolGaren:
				want = -max(after*rules.TaxPercent*rules.PairPenaltyTimes/100, 1)
			case pair == bets.SymbolGarenG:
				want = -max(after*rules.TaxGold*rules.PairPenaltyTimes/100, 1)
			case pair == bets.SymbolSivir:
				want = -rules.Sivir * rules.PairPenaltyTimes
			default:
				t.Fatalf("spin %d: pair of %s", i, pair)
			}
			if s.Credit != want || s.BonusLeft != bonusLeft {
				t.Fatalf("spin %d: pair of %s paid %d, bonus left %d; want %d, %d", i, pair, s.Credit, s.BonusLeft, want, bonusLeft)
			}
		}
		if s.Jackpot != pool {
			t.Fatalf("spin %d: pool shown %d, want %d", i, s.Jackpot, pool)
		}
		if s.Credit > 0 || s.Prize == bets.PrizeRengar || pair == bets.SymbolRengar {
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
	// Chances within a few points of the table (the pity timer adds Mids):
	// the same roulette at every tier.
	for i, p := range []bets.Prize{bets.PrizeJackpot, bets.PrizeBig, bets.PrizeMid, bets.PrizeRefund, bets.PrizeRengar, bets.PrizeSmall, bets.PrizeTax, bets.PrizeSivir, bets.PrizeTaxGold} {
		want := float64(rules.Chances[i]) / 1000
		got := float64(counts[p]) / spins
		if got < want*0.5-0.005 || got > want*1.5+0.02 {
			t.Errorf("%s landed %.3f of spins, table says %.3f", p, got, want)
		}
	}
	if rest := counts[bets.PrizeNone] + pairs; pairs < rest*25/100 || pairs > rest*55/100 {
		t.Errorf("pairs = %d of %d spins without three of a kind, want about %d%%", pairs, rest, rules.PairPercent)
	}
	if got := f.scalar(`SELECT COUNT(*) FROM slot_spins`); got != spins {
		t.Errorf("slot_spins = %d, want %d", got, spins)
	}
	if got := f.scalar(`SELECT COUNT(*) FROM slot_jackpots`); int(got) != jackpots {
		t.Errorf("jackpot hits recorded = %d, spins said %d", got, jackpots)
	}
	table, err := f.e.Table(t.Context(), koba, start.Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if table.Slot.Jackpot != pool || table.Slot.FreeSpinReady || table.Slot.Spins != spins || len(table.Slot.Last) != 10 ||
		table.Slot.BonusLeft != bonusLeft || table.Slot.Net != f.scalar(`SELECT SUM(delta) FROM slot_spins`) {
		t.Errorf("slot state = %+v, want pool %d, no free spin, %d spins, 10 last, %d bonus", table.Slot, pool, spins, bonusLeft)
	}
	// The next day the free spin is back, and the week's pot has grown a
	// day. Days count from Monday, or from the week's last hit.
	if table, err = f.e.Table(t.Context(), koba, at(2026, time.December, 9, 13)); err != nil || !table.Slot.FreeSpinReady ||
		table.Slot.Jackpot != pool+rules.JackpotDaily {
		t.Errorf("next day: free spin ready = %v, jackpot %d, %v; want true, %d", table.Slot.FreeSpinReady, table.Slot.Jackpot, err, pool+rules.JackpotDaily)
	}
	// Three weeks on, nobody hit again: the queue holds this week's closed
	// pot and the two empty weeks after it (the seed and seven days' growth
	// each); the running week has its own. This week's closed pot is the
	// Tuesday pot plus six more days (with a hit, the pot since it plus
	// the six days to Monday).
	closed := pool + 6*rules.JackpotDaily
	idle := rules.JackpotSeed + 7*rules.JackpotDaily
	table, err = f.e.Table(t.Context(), koba, at(2026, time.December, 29, 12)) // Tuesday, week 4
	if err != nil || len(table.Slot.Queue) != 3 || table.Slot.Queue[0].Amount != closed || table.Slot.Queue[1].Amount != idle ||
		table.Slot.Queue[2].Amount != idle || !table.Slot.Queue[0].Week.Equal(at(2026, time.December, 7, 0)) ||
		table.Slot.Jackpot != rules.JackpotSeed+rules.JackpotDaily {
		t.Errorf("week 4: queue = %+v, jackpot %d, %v; want [%d %d %d] from Dec 7 and %d", table.Slot.Queue, table.Slot.Jackpot, err,
			closed, idle, idle, rules.JackpotSeed+rules.JackpotDaily)
	}
	f.checkConservation()
}

// TestSlotQueue pays queued weeks oldest first: a hit in week 3 takes week
// 1's pot, the next week 2's, the next the running week's.
func TestSlotQueue(t *testing.T) {
	f := newFixture(t)
	koba := f.player("Koba")
	rules := bets.DefaultSlotRules()
	f.exec(`INSERT INTO ledger (player_id, season_id, kind, amount, created_at) VALUES (?, 1, 'alms', 100000, '2026-11-30T12:00:00Z')`, koba)
	// A spin in week 1 starts the machine; the dice are seeded so that the
	// week 3 spins hit (seed found by search below).
	f.e.Seed(1)
	first, err := f.e.SpinSlot(t.Context(), koba, 1, at(2026, time.December, 8, 12)) // the day's free spin
	if err != nil {
		t.Fatal(err)
	}
	week3 := at(2026, time.December, 22, 12)
	var hits []bets.Spin
	for i := 0; len(hits) < 3 && i < 20000; i++ {
		if i%50 == 0 { // the taxes take a fifth of the pile at MAX: top it up often
			f.exec(`INSERT INTO ledger (player_id, season_id, kind, amount, created_at) VALUES (?, 1, 'alms', 100000, ?)`, koba, week3.Add(time.Duration(i)*time.Second-time.Second).UTC().Format(time.RFC3339))
		}
		s, err := f.e.SpinSlot(t.Context(), koba, 3, week3.Add(time.Duration(i)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		if s.Prize == bets.PrizeJackpot {
			hits = append(hits, s)
		}
	}
	if len(hits) < 3 {
		t.Fatalf("only %d hits in 20000 spins", len(hits))
	}
	idle := rules.JackpotSeed + 7*rules.JackpotDaily
	// Week 1's pot: an idle week plus the one spin's feed.
	week1 := idle + rules.JackpotFeed + (first.Cost-min(first.Credit, 0))*rules.JackpotLossShare/100
	if hits[0].Credit != week1 || hits[1].Credit != idle {
		t.Errorf("hits paid %d then %d, want week 1's %d then week 2's %d", hits[0].Credit, hits[1].Credit, week1, idle)
	}
	if hits[2].Credit != rules.JackpotSeed || hits[2].Jackpot <= rules.JackpotSeed+rules.JackpotDaily {
		t.Errorf("third hit paid %d and left %d, want the seed alone and the running week's pot untouched", hits[2].Credit, hits[2].Jackpot)
	}
	table, err := f.e.Table(t.Context(), koba, week3.Add(6*time.Hour))
	if err != nil || len(table.Slot.Queue) != 0 {
		t.Errorf("queue after the hits = %+v, %v; want empty", table.Slot.Queue, err)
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
	if _, err := f.e.SpinSlot(t.Context(), 0, 1, now); !errors.Is(err, bets.ErrNotParticipant) {
		t.Errorf("nobody spins: %v, want %v", err, bets.ErrNotParticipant)
	}
	for _, coins := range []int{0, 2, 4} {
		if _, err := f.e.SpinSlot(t.Context(), koba, coins, now); !errors.Is(err, bets.ErrBadCoins) {
			t.Errorf("%d coins: %v, want %v", coins, err, bets.ErrBadCoins)
		}
	}
	first, err := f.e.SpinSlot(t.Context(), koba, 3, now)
	if err != nil || !first.Free || first.Coins != 1 || first.Cost != 0 {
		t.Fatalf("first spin of the day = %+v, %v; want free, one coin", first, err)
	}
	if _, err := f.e.SpinSlot(t.Context(), koba, 1, now.Add(500*time.Millisecond)); !errors.Is(err, bets.ErrSlowDown) {
		t.Errorf("half a second later: %v, want %v", err, bets.ErrSlowDown)
	}
	second, err := f.e.SpinSlot(t.Context(), koba, 3, now.Add(time.Second))
	if err != nil || second.Free || (second.Bonus != (first.BonusLeft > 0)) {
		t.Fatalf("a second later = %+v, %v; want a paid spin (or Rengar's)", second, err)
	}
	if !second.Bonus && second.Cost != 15 {
		t.Errorf("three coins cost %d, want 15", second.Cost)
	}
	if got := f.wallet("Koba").Balance; got != second.Balance || got != 300+first.Credit-second.Cost+second.Credit {
		t.Errorf("balance = %d, spin said %d, want %d", got, second.Balance, 300+first.Credit-second.Cost+second.Credit)
	}
	// Leo goes all in; broke, he still gets the day's free spin and nothing more.
	f.bet("Leo", f.series("JDG", "MDP"), "JDG", 300, now)
	spin, err := f.e.SpinSlot(t.Context(), leo, 3, now)
	if err != nil || !spin.Free {
		t.Fatalf("broke Leo's free spin = %+v, %v", spin, err)
	}
	if spin.Balance < 5 && spin.BonusLeft == 0 {
		if _, err := f.e.SpinSlot(t.Context(), leo, 1, now.Add(2*time.Second)); !errors.Is(err, bets.ErrBroke) {
			t.Errorf("broke Leo spins again: %v, want %v", err, bets.ErrBroke)
		}
	}
	// Slot rows never count as the alley pot.
	if pot := f.scalar(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id IS NULL AND kind <> 'jackpot'`); pot != 0 {
		t.Errorf("alley pot = %d, want 0", pot)
	}
	f.checkConservation()
}

// TestResetBalances moves every participant to the amount with one
// adjusting row each: the one deliberate break of conservation (the house
// creates or burns the difference), so the check is on the rows.
func TestResetBalances(t *testing.T) {
	f := newFixture(t)
	f.e.Seed(5)
	koba := f.player("Koba")
	now := at(2026, time.December, 8, 12)
	f.bet("Koba", f.series("JDG", "MDP"), "JDG", 100, now) // 200 left, 100 at stake
	if _, err := f.e.SpinSlot(t.Context(), koba, 3, now); err != nil {
		t.Fatal(err)
	}
	moved, err := f.e.ResetBalances(t.Context(), 500, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	players := int(f.scalar(`SELECT COUNT(DISTINCT player_id) FROM ledger WHERE kind = 'grant'`))
	if moved != players {
		t.Errorf("moved %d players, want all %d", moved, players)
	}
	for _, nick := range []string{"Koba", "Leo", "Brandao"} {
		if got := f.wallet(nick).Balance; got != 500 {
			t.Errorf("%s: balance %d, want 500", nick, got)
		}
	}
	// Koba had 200 (100 at stake, the spin's cost and prize aside): one
	// refund row brings him to 500; the others get +200 each; no pot row.
	if rows := f.scalar(`SELECT COUNT(*) FROM ledger WHERE kind IN ('refund', 'fine') AND series_id IS NULL AND player_id IS NOT NULL`); int(rows) != players {
		t.Errorf("adjusting rows = %d, want %d", rows, players)
	}
	if pot := f.scalar(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id IS NULL AND kind <> 'jackpot'`); pot != 0 {
		t.Errorf("the reset touched the pot: %d", pot)
	}
}
