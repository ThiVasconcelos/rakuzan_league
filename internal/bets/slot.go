package bets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
)

// The slot machine — "o jogo do Rengarzinho" (docs/tavern.md, Slot
// machine; the user, 2026-12-06: "um algoritmo viciante e divertido",
// "dopamina pura"). The server draws the outcome from a weighted table,
// then renders reels that show it: the reels never decide. The player puts
// one to three coins in (wins scale, penalties do not), three of a kind
// pays, a pair pays a share (or takes a little), a dry streak forces a win
// (the pity timer), the first spin of a day is free, three Rengar give
// free spins, and a progressive jackpot grows with every spin, with what
// the machine takes and with the days. Nothing here is money.

// Symbol is one face on a reel.
type Symbol string

const (
	SymbolVelkoz Symbol = "velkoz" // money face: the jackpot
	SymbolGragas Symbol = "gragas" // Big
	SymbolKaisa  Symbol = "kaisa"  // golden: Mid
	SymbolRengar Symbol = "rengar" // free spins
	SymbolBall   Symbol = "ball"   // the basketball: the spin back
	SymbolTeemo  Symbol = "teemo"  // -Lose
	SymbolKaisaX Symbol = "kaisax" // plain Kai'Sa: -Lose
	SymbolGaren  Symbol = "garen"  // Demacia's tax
	SymbolGarenG Symbol = "gareng" // golden Garen: the heavy tax
	SymbolSivir  Symbol = "sivir"  // -Sivir
)

// reelOrder is how the symbols sit around a reel: a near miss shows the
// symbol one notch off the matching pair.
var reelOrder = []Symbol{SymbolVelkoz, SymbolTeemo, SymbolGragas, SymbolRengar, SymbolBall, SymbolKaisa, SymbolSivir, SymbolKaisaX, SymbolGaren, SymbolGarenG}

// Prize is what a spin paid (Outcome is the bets' word). A pair is
// "pair-<symbol>", the symbol shown twice.
type Prize string

const (
	PrizeJackpot Prize = "jackpot" // three Vel'Koz: the pool
	PrizeBig     Prize = "big"     // three Gragas: Big × coins
	PrizeMid     Prize = "mid"     // three golden Kai'Sa: Mid × coins
	PrizeRefund  Prize = "refund"  // three balls: the spin back
	PrizeRengar  Prize = "rengar"  // three Rengar: BonusSpins free spins
	PrizeLose    Prize = "lose"    // three Teemo or three plain Kai'Sa: -Lose
	PrizeTax     Prize = "tax"     // three Garen: -TaxPercent of the balance
	PrizeTaxGold Prize = "taxgold" // three golden Garen: -TaxGoldPercent of the balance (the user, 2026-12-06)
	PrizeSivir   Prize = "sivir"   // three Sivir: -Sivir
	PrizeNone    Prize = "none"    // nothing
	prizePair    Prize = "pair-"   // prefix: two of a kind
)

// PairOf is the symbol a pair prize doubled, or "" for any other prize.
func PairOf(p Prize) Symbol {
	if s, ok := strings.CutPrefix(string(p), string(prizePair)); ok {
		return Symbol(s)
	}
	return ""
}

// SlotRules are the machine's numbers (docs/tavern.md, Slot machine).
type SlotRules struct {
	Spin        int64 `json:"spin"`        // Krakens per coin
	MaxCoins    int   `json:"maxCoins"`    // coins a spin may play
	JackpotSeed int64 `json:"jackpotSeed"` // every week's pot starts here
	JackpotFeed int64 `json:"jackpotFeed"` // what every spin adds to the week's pot
	// JackpotLossShare percent of what the machine takes (the spin's cost,
	// the penalties) goes to the week's pot (the user, 2026-12-06: all of it).
	JackpotLossShare int64 `json:"jackpotLossShare"`
	// JackpotDaily is what the house adds to the week's pot for every full
	// day it ran (since Monday, or since a hit): it grows even untouched.
	JackpotDaily int64 `json:"jackpotDaily"`
	Big          int64 `json:"big"` // per coin
	Mid          int64 `json:"mid"` // per coin
	Lose         int64 `json:"lose"`
	TaxPercent   int64 `json:"taxPercent"` // Garen: of the balance, at least 1
	TaxGold      int64 `json:"taxGold"`    // golden Garen: of the balance, at least 1
	Sivir        int64 `json:"sivir"`
	BonusSpins   int   `json:"bonusSpins"` // Rengar's free spins
	Pity         int   `json:"pity"`       // dry spins before a forced Mid
	// Chances per spin, in tenths of a percent (sum ≤ 1000; the rest is
	// nothing or a pair): jackpot, big, mid, refund, rengar, lose, tax,
	// sivir, taxgold. The jackpot's chance is per coin: three coins, three
	// times it.
	Chances [9]int `json:"chances"`
	// PairPercent of the spins that paid no three of a kind show a pair.
	PairPercent int `json:"pairPercent"`
	// PairWeights pick the pair's symbol: velkoz, gragas, kaisa, rengar,
	// ball, then the five negatives together (one of them at random).
	PairWeights [6]int `json:"pairWeights"`
	// The coin tiers (the user, 2026-12-06): one coin, only three of a
	// kind pays. Two coins: the prizes are PrizeTimes, the penalties
	// PenaltyTimes, a good three of a kind BoostPercent likelier and a bad
	// one BadBoostPercent likelier. MaxCoins: the plain roulette (one
	// coin's odds and amounts), but a pair already counts: a good pair pays
	// PairShare percent of what three would, a bad pair takes
	// PairPenaltyTimes the penalty; two Vel'Koz pay PairVelkozPercent of
	// the week's pot (at least PairVelkozMin), two Rengar one free spin, two
	// balls nothing.
	PrizeTimes        int64 `json:"prizeTimes"`
	PenaltyTimes      int64 `json:"penaltyTimes"`
	BoostPercent      int   `json:"boostPercent"`
	BadBoostPercent   int   `json:"badBoostPercent"`
	PairShare         int64 `json:"pairShare"`
	PairPenaltyTimes  int64 `json:"pairPenaltyTimes"`
	PairVelkozPercent int64 `json:"pairVelkozPercent"`
	PairVelkozMin     int64 `json:"pairVelkozMin"`
	// MinInterval between two spins of a player.
	MinInterval time.Duration `json:"-"`
}

func DefaultSlotRules() SlotRules {
	return SlotRules{
		Spin: 5, MaxCoins: 3,
		JackpotSeed: 500, JackpotFeed: 1, JackpotLossShare: 100, JackpotDaily: 100,
		Big: 100, Mid: 25, Lose: 10, TaxPercent: 5, TaxGold: 10, Sivir: 35,
		BonusSpins:  3,
		Pity:        30,
		Chances:     [9]int{2, 20, 100, 180, 20, 40, 10, 15, 3},
		PairPercent: 40, PairWeights: [6]int{10, 15, 20, 10, 10, 35},
		PrizeTimes: 2, PenaltyTimes: 3, BoostPercent: 25, BadBoostPercent: 50, PairShare: 50, PairPenaltyTimes: 2, PairVelkozPercent: 10, PairVelkozMin: 10,
		MinInterval: time.Second,
	}
}

var (
	ErrSlowDown = errors.New("bets: spinning too fast")
	ErrBadCoins = errors.New("bets: coins out of range")
)

// Spin is one spin's result, as the machine shows it.
type Spin struct {
	Reels     [3]Symbol `json:"reels"`
	Prize     Prize     `json:"prize"`
	Coins     int       `json:"coins"`
	Cost      int64     `json:"cost"`      // what the spin took from the balance (0 when free)
	Delta     int64     `json:"delta"`     // the balance's change, the cost included
	Credit    int64     `json:"credit"`    // what the prize paid (positive) or took (negative), before the cost
	Free      bool      `json:"free"`      // the day's free spin
	Bonus     bool      `json:"bonus"`     // one of Rengar's free spins
	BonusLeft int       `json:"bonusLeft"` // Rengar's spins still to play after this one
	Jackpot   int64     `json:"jackpot"`   // this week's pot after the spin
	Balance   int64     `json:"balance"`
	At        time.Time `json:"at"`
}

// Jackpot is a closed week's pot waiting in the queue: the next hit takes
// the oldest.
type Jackpot struct {
	Week   time.Time `json:"week"` // the week's Monday 00:00
	Amount int64     `json:"amount"`
}

// SlotState is the machine as the table shows it.
type SlotState struct {
	Jackpot       int64     `json:"jackpot"`       // this week's pot
	Queue         []Jackpot `json:"queue"`         // closed weeks' pots unclaimed, oldest first
	FreeSpinReady bool      `json:"freeSpinReady"` // no spin today yet
	BonusLeft     int       `json:"bonusLeft"`     // Rengar's spins to play
	BonusCoins    int       `json:"bonusCoins"`    // at the coins of the spin that won them
	Spins         int       `json:"spins"`         // the player's this season
	Net           int64     `json:"net"`           // what the machine gave the player this season, costs included
	Last          []Spin    `json:"last"`          // the latest spins, newest first
}

// bad says a three of a kind takes rather than pays.
func (p Prize) bad() bool {
	return p == PrizeLose || p == PrizeTax || p == PrizeSivir || p == PrizeTaxGold
}

// prizes in the order of SlotRules.Chances.
var prizes = [9]Prize{PrizeJackpot, PrizeBig, PrizeMid, PrizeRefund, PrizeRengar, PrizeLose, PrizeTax, PrizeSivir, PrizeTaxGold}

// pairSymbols in the order of SlotRules.PairWeights; the last slot is any
// negative symbol.
var pairSymbols = [6]Symbol{SymbolVelkoz, SymbolGragas, SymbolKaisa, SymbolRengar, SymbolBall, ""}
var negatives = [5]Symbol{SymbolTeemo, SymbolKaisaX, SymbolGaren, SymbolSivir, SymbolGarenG}

// symbolOf is the symbol that shows three times for a prize; lose picks
// Teemo or plain Kai'Sa.
func symbolOf(o Prize, r *rand.Rand) Symbol {
	switch o {
	case PrizeJackpot:
		return SymbolVelkoz
	case PrizeBig:
		return SymbolGragas
	case PrizeMid:
		return SymbolKaisa
	case PrizeRefund:
		return SymbolBall
	case PrizeRengar:
		return SymbolRengar
	case PrizeLose:
		if r.IntN(2) == 0 {
			return SymbolTeemo
		}
		return SymbolKaisaX
	case PrizeTax:
		return SymbolGaren
	case PrizeTaxGold:
		return SymbolGarenG
	case PrizeSivir:
		return SymbolSivir
	}
	return ""
}

// draw picks a prize from the chances: two coins or more make a good three
// of a kind BoostPercent likelier and a bad one BadBoostPercent likelier,
// and the jackpot's chance is per coin, all taken from the rest's share;
// forced makes it at least Mid. What pays no three of a kind is a pair
// PairPercent of the time, else nothing.
func (sr SlotRules) draw(r *rand.Rand, coins int, forced bool) Prize {
	roll := r.IntN(1000)
	acc := 0
	for i, c := range sr.Chances {
		if i == 0 {
			c *= coins
		} else if coins == 2 && prizes[i].bad() {
			c = c * (100 + sr.BadBoostPercent) / 100
		} else if coins == 2 {
			c = c * (100 + sr.BoostPercent) / 100
		}
		acc += c
		if roll < acc {
			o := prizes[i]
			if forced && o != PrizeJackpot && o != PrizeBig && o != PrizeRengar {
				return PrizeMid
			}
			return o
		}
	}
	if forced {
		return PrizeMid
	}
	if r.IntN(100) < sr.PairPercent {
		total := 0
		for _, w := range sr.PairWeights {
			total += w
		}
		pick, acc := r.IntN(total), 0
		for i, w := range sr.PairWeights {
			acc += w
			if pick < acc {
				s := pairSymbols[i]
				if s == "" {
					s = negatives[r.IntN(len(negatives))]
				}
				return prizePair + Prize(s)
			}
		}
	}
	return PrizeNone
}

// render shows the prize on the reels: three of a kind for a hit; a pair
// with the third face one notch off (the near miss); else three faces
// with no pair.
func (sr SlotRules) render(o Prize, r *rand.Rand) (reels [3]Symbol) {
	if pair := PairOf(o); pair != "" {
		i := indexOf(pair)
		off := reelOrder[(i+1+r.IntN(2)*(len(reelOrder)-2))%len(reelOrder)] // one notch before or after
		slot := r.IntN(3)
		for k := range reels {
			reels[k] = pair
		}
		reels[slot] = off
		return reels
	}
	if o != PrizeNone {
		s := symbolOf(o, r)
		return [3]Symbol{s, s, s}
	}
	perm := r.Perm(len(reelOrder))
	return [3]Symbol{reelOrder[perm[0]], reelOrder[perm[1]], reelOrder[perm[2]]}
}

func indexOf(s Symbol) int {
	for i, x := range reelOrder {
		if x == s {
			return i
		}
	}
	return 0
}

// SpinSlot pulls the lever for the player with coins in (1..MaxCoins).
// Rengar's bonus spins play first, free, at the coins that won them; then
// the day's free spin (one coin); then a paid one, which needs the
// Krakens. Spins are at least MinInterval apart. The prize is drawn, the
// reels rendered to show it, the ledger moved and the spin recorded, all
// in one transaction.
func (e *Engine) SpinSlot(ctx context.Context, playerID int64, coins int, now time.Time) (Spin, error) {
	var out Spin
	err := e.run(ctx, now, func(o *op) error {
		if _, ok := o.participant(playerID); !ok {
			return ErrNotParticipant
		}
		sr := o.rules.Slot
		if coins < 1 || coins > sr.MaxCoins {
			return ErrBadCoins
		}
		var lastAt sql.NullString
		if err := o.tx.QueryRowContext(o.ctx, `SELECT MAX(created_at) FROM slot_spins WHERE player_id = ? AND season_id = ?`,
			playerID, o.season.ID).Scan(&lastAt); err != nil {
			return err
		}
		if lastAt.Valid {
			last, err := time.Parse(time.RFC3339, lastAt.String)
			if err == nil && now.Sub(last) < sr.MinInterval {
				return ErrSlowDown
			}
		}
		bonusLeft, bonusCoins, err := o.bonusSpins(playerID)
		if err != nil {
			return err
		}
		bonus := bonusLeft > 0
		free := false
		if bonus {
			coins = bonusCoins
		} else if free, err = o.freeSpinReady(playerID); err != nil {
			return err
		} else if free {
			coins = 1
		}
		balance, err := o.balance(playerID)
		if err != nil {
			return err
		}
		cost := int64(0)
		if !bonus && !free {
			cost = sr.Spin * int64(coins)
			if balance < cost {
				return ErrBroke
			}
		}
		dry, err := o.dryStreak(playerID)
		if err != nil {
			return err
		}
		r := e.rand()
		prize := sr.draw(r, coins, dry >= sr.Pity)
		reels := sr.render(prize, r)
		pool, err := o.weekPot(o.weekStart(), false)
		if err != nil {
			return err
		}
		if cost > 0 {
			if _, err := o.add(entry{player: playerID, kind: KindSlotSpin, amount: -cost}); err != nil {
				return err
			}
		}
		after := balance - cost
		// From two coins on, the prizes and the penalties are multiplied.
		prizeTimes, penaltyTimes := int64(1), int64(1)
		if coins == 2 {
			prizeTimes, penaltyTimes = sr.PrizeTimes, sr.PenaltyTimes
		}
		take := func(amount int64) int64 { return -min(amount, max(after, 0)) }
		tax := func(percent int64) int64 { return max(after*percent/100, 1) }
		var credit int64
		switch prize {
		case PrizeBig:
			credit = sr.Big * prizeTimes
		case PrizeMid:
			credit = sr.Mid * prizeTimes
		case PrizeRefund:
			credit = cost // the spin back: nothing on a free one (the user, 2026-12-06)
		case PrizeRengar:
			bonusLeft += sr.BonusSpins
		case PrizeLose:
			credit = take(sr.Lose * penaltyTimes)
		case PrizeTax:
			credit = take(tax(sr.TaxPercent * penaltyTimes))
		case PrizeTaxGold:
			credit = take(tax(sr.TaxGold * penaltyTimes))
		case PrizeSivir:
			credit = take(sr.Sivir * penaltyTimes)
		default:
			// A pair counts at MaxCoins only; below, it is the near miss. A
			// good pair pays its share of three, a bad one PairPenaltyTimes
			// the penalty (the user, 2026-12-06: "2 matches já valem").
			// Two Rengar give a spin at any coins (the user, 2026-12-06);
			// the other pairs count at MaxCoins only.
			if PairOf(prize) == SymbolRengar {
				bonusLeft++
				break
			}
			if coins < sr.MaxCoins {
				break
			}
			switch PairOf(prize) {
			case SymbolVelkoz:
				credit = max(pool*sr.PairVelkozPercent/100, sr.PairVelkozMin)
			case SymbolGragas:
				credit = max(sr.Big*prizeTimes*sr.PairShare/100, 1)
			case SymbolKaisa:
				credit = max(sr.Mid*prizeTimes*sr.PairShare/100, 1)
			case SymbolTeemo, SymbolKaisaX:
				credit = take(sr.Lose * sr.PairPenaltyTimes)
			case SymbolGaren:
				credit = take(tax(sr.TaxPercent * sr.PairPenaltyTimes))
			case SymbolGarenG:
				credit = take(tax(sr.TaxGold * sr.PairPenaltyTimes))
			case SymbolSivir:
				credit = take(sr.Sivir * sr.PairPenaltyTimes)
			}
		}
		// The week's pot takes every spin's feed and a share of what the
		// machine took.
		feed := sr.JackpotFeed + (cost-min(credit, 0))*sr.JackpotLossShare/100
		if _, err := o.add(entry{kind: KindJackpot, amount: feed}); err != nil {
			return err
		}
		pool += feed
		if prize == PrizeJackpot {
			// The oldest closed week's pot still in the queue (the user,
			// 2026-12-06: "jackpot da semana"); with none queued, the seed
			// alone, and the running week's pot goes on growing until it
			// closes (a hit never takes it: "jackpot foi full" was a bug).
			// The seed and the daily growth are the house's, created, never
			// taken from anyone; the payout row returns the pot's feeds.
			week, amount, err := o.nextJackpot()
			if err != nil {
				return err
			}
			credit = amount
			label := "" // a seed-only payout belongs to no week
			if !week.IsZero() {
				label = stamp(week)
				if _, err := o.add(entry{kind: KindJackpot, amount: -min(amount, o.feedsOf(week))}); err != nil {
					return err
				}
			}
			if _, err := o.tx.ExecContext(o.ctx, `INSERT INTO slot_jackpots (season_id, player_id, week, amount, paid_at) VALUES (?, ?, ?, ?, ?)`,
				o.season.ID, playerID, label, amount, o.at); err != nil {
				return fmt.Errorf("record jackpot: %w", err)
			}
		}
		if credit > 0 {
			if _, err := o.add(entry{player: playerID, kind: KindSlotWin, amount: credit}); err != nil {
				return err
			}
		} else if credit < 0 {
			if _, err := o.add(entry{player: playerID, kind: KindSlotLoss, amount: credit}); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(reels)
		if err != nil {
			return err
		}
		delta := credit - cost
		if _, err := o.tx.ExecContext(o.ctx, `
			INSERT INTO slot_spins (player_id, season_id, reels, outcome, delta, free, coins, bonus, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, playerID, o.season.ID, string(raw), prize, delta, b2i(free), coins, b2i(bonus), o.at); err != nil {
			return fmt.Errorf("record spin: %w", err)
		}
		if bonus {
			bonusLeft--
		}
		out = Spin{Reels: reels, Prize: prize, Coins: coins, Cost: cost, Delta: delta, Credit: credit, Free: free,
			Bonus: bonus, BonusLeft: bonusLeft, Jackpot: pool, Balance: after + credit, At: now}
		return nil
	})
	return out, err
}

// weekOf is the Monday 00:00 of t's week in the season's time zone.
func (o *op) weekOf(t time.Time) time.Time {
	t = t.In(o.season.Location)
	back := (int(t.Weekday()) + 6) % 7 // days since Monday
	return time.Date(t.Year(), t.Month(), t.Day()-back, 0, 0, 0, 0, o.season.Location)
}

// weekPot is a week's pot as it stands: the seed, the feeds since the
// week began or since its last hit, and the daily growth over the days it
// ran (to now, or to the week's end once closed). closed says the week is
// over: the pot the queue holds.
func (o *op) weekPot(week string, closed bool) (int64, error) {
	start, err := time.Parse(time.RFC3339, week)
	if err != nil {
		return 0, fmt.Errorf("week %q: %w", week, err)
	}
	end := start.AddDate(0, 0, 7)
	var last sql.NullString
	if err := o.tx.QueryRowContext(o.ctx, `SELECT MAX(paid_at) FROM slot_jackpots WHERE season_id = ? AND week = ? AND paid_at < ?`,
		o.season.ID, week, stamp(end)).Scan(&last); err != nil {
		return 0, err
	}
	since, cmp := week, ">="
	if last.Valid && last.String >= week {
		since, cmp = last.String, ">"
	}
	feeds, err := o.scalar(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE kind = 'jackpot' AND amount > 0 AND season_id = ?
		AND created_at `+cmp+` ? AND created_at < ?`, o.season.ID, since, stamp(end))
	if err != nil {
		return 0, err
	}
	from, _ := time.Parse(time.RFC3339, since)
	until := o.now
	if closed || until.After(end) {
		until = end
	}
	days := int64(0)
	if d := until.Sub(from); d > 0 {
		days = int64(d / (24 * time.Hour))
	}
	return o.rules.Slot.JackpotSeed + feeds + days*o.rules.Slot.JackpotDaily, nil
}

// feedsOf is what a week's pot holds in ledger feeds (what a payout row
// can return); the seed and growth were never in the ledger.
func (o *op) feedsOf(week time.Time) int64 {
	pot, err := o.weekPot(stamp(week), !week.AddDate(0, 0, 7).After(o.now))
	if err != nil {
		return 0
	}
	return max(pot-o.rules.Slot.JackpotSeed, 0)
}

// queue lists the closed weeks' pots nobody claimed yet, oldest first:
// from the machine's first week to last week.
func (o *op) queue() ([]Jackpot, error) {
	var first sql.NullString
	if err := o.tx.QueryRowContext(o.ctx, `SELECT MIN(created_at) FROM slot_spins WHERE season_id = ?`, o.season.ID).Scan(&first); err != nil {
		return nil, err
	}
	out := []Jackpot{}
	if !first.Valid {
		return out, nil
	}
	at, err := time.Parse(time.RFC3339, first.String)
	if err != nil {
		return nil, err
	}
	for week := o.weekOf(at); !week.AddDate(0, 0, 7).After(o.now); week = week.AddDate(0, 0, 7) {
		paid, err := o.scalar(`SELECT COUNT(*) FROM slot_jackpots WHERE season_id = ? AND week = ? AND paid_at >= ?`,
			o.season.ID, stamp(week), stamp(week.AddDate(0, 0, 7)))
		if err != nil {
			return nil, err
		}
		if paid > 0 {
			continue
		}
		amount, err := o.weekPot(stamp(week), true)
		if err != nil {
			return nil, err
		}
		out = append(out, Jackpot{Week: week, Amount: amount})
	}
	return out, nil
}

// nextJackpot is what a hit pays now: the oldest queued pot and its week,
// else the seed alone (no week).
func (o *op) nextJackpot() (time.Time, int64, error) {
	queue, err := o.queue()
	if err != nil {
		return time.Time{}, 0, err
	}
	if len(queue) > 0 {
		return queue[0].Week, queue[0].Amount, nil
	}
	return time.Time{}, o.rules.Slot.JackpotSeed, nil
}

// dayStart is the start of now's day in the season's time zone, as stored.
func (o *op) dayStart() string {
	t := o.now.In(o.season.Location)
	return stamp(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, o.season.Location))
}

// weekStart is the start of now's week (Monday 00:00) in the season's time
// zone, as stored: Samira's alms come once a week.
func (o *op) weekStart() string { return stamp(o.weekOf(o.now)) }

// freeSpinReady reports that the player spun nothing yet today.
func (o *op) freeSpinReady(player int64) (bool, error) {
	n, err := o.scalar(`SELECT COUNT(*) FROM slot_spins WHERE player_id = ?1 AND season_id = ?2 AND created_at >= ?3`,
		player, o.season.ID, o.dayStart())
	return n == 0, err
}

// bonusSpins is how many of Rengar's free spins the player still has
// (three Rengar gave BonusSpins, a pair at MaxCoins one; each bonus spin
// used one), and the coins they play at: the latest Rengar spin's.
func (o *op) bonusSpins(player int64) (left, coins int, err error) {
	var three, pairs, used, last int64
	if err := o.tx.QueryRowContext(o.ctx, `
		SELECT COUNT(*) FILTER (WHERE outcome = 'rengar'), COUNT(*) FILTER (WHERE outcome = 'pair-rengar'),
		       COUNT(*) FILTER (WHERE bonus = 1),
		       COALESCE((SELECT coins FROM slot_spins WHERE player_id = ?1 AND season_id = ?2
		                 AND outcome IN ('rengar', 'pair-rengar') ORDER BY id DESC LIMIT 1), 1)
		FROM slot_spins WHERE player_id = ?1 AND season_id = ?2`, player, o.season.ID).Scan(&three, &pairs, &used, &last); err != nil {
		return 0, 0, err
	}
	return max(int(three)*o.rules.Slot.BonusSpins+int(pairs)-int(used), 0), int(last), nil
}

// dryStreak counts the player's spins since their last paying one.
func (o *op) dryStreak(player int64) (int, error) {
	n, err := o.scalar(`
		SELECT COUNT(*) FROM slot_spins WHERE player_id = ?1 AND season_id = ?2
		AND id > COALESCE((SELECT MAX(id) FROM slot_spins WHERE player_id = ?1 AND season_id = ?2
		                   AND (outcome IN ('jackpot', 'big', 'mid', 'refund', 'rengar')
		                        OR outcome = 'pair-rengar'
		                        OR (coins = ?3 AND outcome IN ('pair-velkoz', 'pair-gragas', 'pair-kaisa')))), 0)`,
		player, o.season.ID, o.rules.Slot.MaxCoins)
	return int(n), err
}

// slotState is the machine for the table.
func (o *op) slotState(player int64) (SlotState, error) {
	st := SlotState{Last: []Spin{}}
	var err error
	if st.Jackpot, err = o.weekPot(o.weekStart(), false); err != nil {
		return st, err
	}
	if st.Queue, err = o.queue(); err != nil {
		return st, err
	}
	if st.FreeSpinReady, err = o.freeSpinReady(player); err != nil {
		return st, err
	}
	if st.BonusLeft, st.BonusCoins, err = o.bonusSpins(player); err != nil {
		return st, err
	}
	if err := o.tx.QueryRowContext(o.ctx, `
		SELECT COUNT(*), COALESCE(SUM(delta), 0) FROM slot_spins WHERE player_id = ? AND season_id = ?`,
		player, o.season.ID).Scan(&st.Spins, &st.Net); err != nil {
		return st, err
	}
	rows, err := o.tx.QueryContext(o.ctx, `
		SELECT reels, outcome, delta, free, coins, bonus, created_at FROM slot_spins
		WHERE player_id = ? AND season_id = ? ORDER BY id DESC LIMIT 10`, player, o.season.ID)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			s           Spin
			raw         string
			at          string
			free, bonus int
		)
		if err := rows.Scan(&raw, &s.Prize, &s.Delta, &free, &s.Coins, &bonus, &at); err != nil {
			return st, err
		}
		if err := json.Unmarshal([]byte(raw), &s.Reels); err != nil {
			return st, err
		}
		s.Free, s.Bonus = free == 1, bonus == 1
		if s.At, err = time.Parse(time.RFC3339, at); err != nil {
			return st, err
		}
		st.Last = append(st.Last, s)
	}
	return st, rows.Err()
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ResetBalances sets every participant's balance to amount (the user,
// 2026-12-06: "reseta todo mundo para 500 krakens" when the slot machine's
// rules settled): an adjusting row per player — a refund up, a fine down —
// so the ledger stays append-only. Open stakes are left as they are. It
// returns how many players moved.
func (e *Engine) ResetBalances(ctx context.Context, amount int64, now time.Time) (int, error) {
	moved := 0
	err := e.run(ctx, now, func(o *op) error {
		rows, err := o.tx.QueryContext(o.ctx, `SELECT DISTINCT player_id FROM ledger WHERE season_id = ? AND kind = 'grant'`, o.season.ID)
		if err != nil {
			return err
		}
		var players []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			players = append(players, id)
		}
		rows.Close()
		for _, id := range players {
			balance, err := o.balance(id)
			if err != nil {
				return err
			}
			delta := amount - balance
			kind := KindRefund
			if delta < 0 {
				kind = KindFine
			}
			if _, err := o.add(entry{player: id, kind: kind, amount: delta}); err != nil {
				return err
			}
			if delta != 0 {
				moved++
			}
		}
		return nil
	})
	return moved, err
}
