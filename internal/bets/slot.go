package bets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
)

// The slot machine — "o jogo do Regarzinho" (docs/tavern.md, Slot
// machine; the user, 2026-12-06: "um algoritmo viciante e divertido").
// The server draws the outcome from a weighted table, then renders reels
// that show it: the reels never decide. Losing spins are staged as near
// misses part of the time, a dry streak forces a win (the pity timer), the
// first spin of a day is free, and a progressive jackpot grows with every
// spin. Nothing here is money.

// Symbol is one face on a reel.
type Symbol string

const (
	SymbolVelkoz Symbol = "velkoz" // money face: the jackpot
	SymbolGragas Symbol = "gragas" // 100
	SymbolKaisa  Symbol = "kaisa"  // golden: 25
	SymbolBall   Symbol = "ball"   // the basketball: the spin back
	SymbolTeemo  Symbol = "teemo"  // -10
	SymbolKaisaX Symbol = "kaisax" // plain Kai'Sa: -10
	SymbolGaren  Symbol = "garen"  // Demacia's tax
	SymbolSivir  Symbol = "sivir"  // -35
)

// reelOrder is how the symbols sit around a reel: a near miss shows the
// symbol one notch off the matching pair.
var reelOrder = []Symbol{SymbolVelkoz, SymbolTeemo, SymbolGragas, SymbolBall, SymbolKaisa, SymbolSivir, SymbolKaisaX, SymbolGaren}

// Prize is what a spin paid (Outcome is the bets' word).
type Prize string

const (
	PrizeJackpot Prize = "jackpot" // three Vel'Koz: the pool
	PrizeBig     Prize = "big"     // three Gragas: Big
	PrizeMid     Prize = "mid"     // three golden Kai'Sa: Mid
	PrizeRefund  Prize = "refund"  // three balls: the spin back
	PrizeLose    Prize = "lose"    // three Teemo or three plain Kai'Sa: -Lose
	PrizeTax     Prize = "tax"     // three Garen: -TaxPercent of the balance
	PrizeSivir   Prize = "sivir"   // three Sivir: -Sivir
	PrizeNone    Prize = "none"    // nothing
)

// SlotRules are the machine's numbers (docs/tavern.md, Slot machine).
type SlotRules struct {
	Spin        int64 `json:"spin"`        // Krakens per spin
	JackpotSeed int64 `json:"jackpotSeed"` // the pool's floor, where it starts over
	JackpotFeed int64 `json:"jackpotFeed"` // what every spin adds to the pool
	// JackpotLossShare percent of what the machine takes (the spin's cost,
	// the penalties) goes to the pool; the rest vanishes.
	JackpotLossShare int64 `json:"jackpotLossShare"`
	// JackpotDaily is what the house adds for every full day since the
	// last hit (the first spin, before any): the pool grows even untouched.
	JackpotDaily int64 `json:"jackpotDaily"`
	Big          int64 `json:"big"`
	Mid          int64 `json:"mid"`
	Lose         int64 `json:"lose"`
	TaxPercent   int64 `json:"taxPercent"` // Garen: of the balance, at least 1
	Sivir        int64 `json:"sivir"`
	Pity         int   `json:"pity"` // dry spins before a forced Mid
	// Chances per spin, in tenths of a percent (sum ≤ 1000; the rest is
	// nothing): jackpot, big, mid, refund, lose, tax, sivir.
	Chances [7]int `json:"chances"`
	// NearMissPercent of the losing spins show two matching symbols.
	NearMissPercent int `json:"nearMissPercent"`
	// MinInterval between two spins of a player.
	MinInterval time.Duration `json:"-"`
}

func DefaultSlotRules() SlotRules {
	return SlotRules{
		Spin: 5, JackpotSeed: 500, JackpotFeed: 1, JackpotLossShare: 50, JackpotDaily: 100,
		Big: 100, Mid: 25, Lose: 10, TaxPercent: 5, Sivir: 35,
		Pity:            30,
		Chances:         [7]int{1, 15, 100, 180, 100, 20, 30},
		NearMissPercent: 40,
		MinInterval:     time.Second,
	}
}

var (
	ErrSlowDown = errors.New("bets: spinning too fast")
)

// Spin is one spin's result, as the machine shows it.
type Spin struct {
	Reels    [3]Symbol `json:"reels"`
	Prize    Prize     `json:"prize"`
	Delta    int64     `json:"delta"`    // the balance's change, the spin's cost included
	Credit   int64     `json:"credit"`   // what the outcome paid (0) or took (negative), before the cost
	Free     bool      `json:"free"`     // the day's free spin
	NearMiss bool      `json:"nearMiss"` // a losing spin staged as two of a kind
	Jackpot  int64     `json:"jackpot"`  // the pool after this spin
	Balance  int64     `json:"balance"`
	At       time.Time `json:"at"`
}

// SlotState is the machine as the table shows it.
type SlotState struct {
	Jackpot       int64  `json:"jackpot"`
	FreeSpinReady bool   `json:"freeSpinReady"` // no spin today yet
	Spins         int    `json:"spins"`         // the player's this season
	Net           int64  `json:"net"`           // what the machine gave the player this season, costs included
	Last          []Spin `json:"last"`          // the latest spins, newest first
}

// prizes in the order of SlotRules.Chances.
var prizes = [7]Prize{PrizeJackpot, PrizeBig, PrizeMid, PrizeRefund, PrizeLose, PrizeTax, PrizeSivir}

// symbolOf is the symbol that shows three times for an outcome; lose
// picks Teemo or plain Kai'Sa.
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
	case PrizeLose:
		if r.IntN(2) == 0 {
			return SymbolTeemo
		}
		return SymbolKaisaX
	case PrizeTax:
		return SymbolGaren
	case PrizeSivir:
		return SymbolSivir
	}
	return ""
}

// draw picks an outcome from the chances; forced makes it at least Mid.
func (sr SlotRules) draw(r *rand.Rand, forced bool) Prize {
	roll := r.IntN(1000)
	acc := 0
	for i, c := range sr.Chances {
		acc += c
		if roll < acc {
			o := prizes[i]
			if forced && o != PrizeJackpot && o != PrizeBig {
				return PrizeMid
			}
			return o
		}
	}
	if forced {
		return PrizeMid
	}
	return PrizeNone
}

// render shows the outcome on the reels: three of a kind for a hit; for
// nothing, a near miss (two of a kind and one notch off, biased toward
// the big symbols) part of the time, else three faces with no pair.
func (sr SlotRules) render(o Prize, r *rand.Rand) (reels [3]Symbol, nearMiss bool) {
	if o != PrizeNone {
		s := symbolOf(o, r)
		return [3]Symbol{s, s, s}, false
	}
	if r.IntN(100) < sr.NearMissPercent {
		// The pair: the jackpot or the big win half the time, so the
		// near miss stings where it counts.
		var pair Symbol
		switch r.IntN(4) {
		case 0:
			pair = SymbolVelkoz
		case 1:
			pair = SymbolGragas
		default:
			pair = reelOrder[r.IntN(len(reelOrder))]
		}
		i := indexOf(pair)
		off := reelOrder[(i+1+r.IntN(2)*(len(reelOrder)-2))%len(reelOrder)] // one notch before or after
		slot := r.IntN(3)
		for k := range reels {
			reels[k] = pair
		}
		reels[slot] = off
		return reels, true
	}
	// No pair at all: three different symbols.
	perm := r.Perm(len(reelOrder))
	return [3]Symbol{reelOrder[perm[0]], reelOrder[perm[1]], reelOrder[perm[2]]}, false
}

func indexOf(s Symbol) int {
	for i, x := range reelOrder {
		if x == s {
			return i
		}
	}
	return 0
}

// SpinSlot pulls the lever for the player: the day's first spin is free,
// a broke player may only take that one, and spins are at least
// MinInterval apart. The outcome is drawn, the reels rendered to show it,
// the ledger moved and the spin recorded, all in one transaction.
func (e *Engine) SpinSlot(ctx context.Context, playerID int64, now time.Time) (Spin, error) {
	var out Spin
	err := e.run(ctx, now, func(o *op) error {
		if _, ok := o.participant(playerID); !ok {
			return ErrNotParticipant
		}
		sr := o.rules.Slot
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
		free, err := o.freeSpinReady(playerID)
		if err != nil {
			return err
		}
		balance, err := o.balance(playerID)
		if err != nil {
			return err
		}
		if !free && balance < sr.Spin {
			return ErrBroke
		}
		dry, err := o.dryStreak(playerID)
		if err != nil {
			return err
		}
		r := e.rand()
		prize := sr.draw(r, dry >= sr.Pity)
		reels, nearMiss := sr.render(prize, r)
		rows, days, err := o.jackpotParts()
		if err != nil {
			return err
		}
		// The cost, then the outcome.
		cost := int64(0)
		if !free {
			cost = sr.Spin
			if _, err := o.add(entry{player: playerID, kind: KindSlotSpin, amount: -cost}); err != nil {
				return err
			}
		}
		after := balance - cost
		var credit int64
		switch prize {
		case PrizeBig:
			credit = sr.Big
		case PrizeMid:
			credit = sr.Mid
		case PrizeRefund:
			credit = sr.Spin
		case PrizeLose:
			credit = -min(sr.Lose, max(after, 0))
		case PrizeTax:
			credit = -min(max(after*sr.TaxPercent/100, 1), max(after, 0))
		case PrizeSivir:
			credit = -min(sr.Sivir, max(after, 0))
		}
		// The pool's feed: every spin's, and a share of what the machine took.
		feed := sr.JackpotFeed + (cost-min(credit, 0))*sr.JackpotLossShare/100
		if _, err := o.add(entry{kind: KindJackpot, amount: feed}); err != nil {
			return err
		}
		rows += feed
		if prize == PrizeJackpot {
			// The pool is the seed, the jackpot rows and the days' growth: the
			// hit pays all of it and empties the rows; its row is the anchor
			// the days count from. The seed and the growth are the house's,
			// created, never taken from anyone.
			credit = sr.JackpotSeed + rows + days*sr.JackpotDaily
			if _, err := o.add(entry{kind: KindJackpot, amount: -rows}); err != nil {
				return err
			}
			rows, days = 0, 0
		}
		pool := sr.JackpotSeed + rows + days*sr.JackpotDaily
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
			INSERT INTO slot_spins (player_id, season_id, reels, outcome, delta, free, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, playerID, o.season.ID, string(raw), prize, delta, b2i(free), o.at); err != nil {
			return fmt.Errorf("record spin: %w", err)
		}
		out = Spin{Reels: reels, Prize: prize, Delta: delta, Credit: credit, Free: free, NearMiss: nearMiss,
			Jackpot: pool, Balance: after + credit, At: now}
		return nil
	})
	return out, err
}

// jackpot is the pool now: the seed, the jackpot rows (feeds and hits) and
// the house's growth for every full day since the last hit — before any,
// since the machine's first spin; nothing before that.
func (o *op) jackpot() (int64, error) {
	rows, days, err := o.jackpotParts()
	return o.rules.Slot.JackpotSeed + rows + days*o.rules.Slot.JackpotDaily, err
}

func (o *op) jackpotParts() (rows, days int64, err error) {
	if rows, err = o.scalar(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE kind = 'jackpot'`); err != nil {
		return 0, 0, err
	}
	var anchor sql.NullString
	if err := o.tx.QueryRowContext(o.ctx, `
		SELECT COALESCE(
			(SELECT MAX(created_at) FROM ledger WHERE kind = 'jackpot' AND amount < 0),
			(SELECT MIN(created_at) FROM ledger WHERE kind = 'jackpot'))`).Scan(&anchor); err != nil {
		return 0, 0, err
	}
	if anchor.Valid {
		since, err := time.Parse(time.RFC3339, anchor.String)
		if err != nil {
			return 0, 0, fmt.Errorf("jackpot anchor: %w", err)
		}
		if d := o.now.Sub(since); d > 0 {
			days = int64(d / (24 * time.Hour))
		}
	}
	return rows, days, nil
}

// dayStart is the start of now's day in the season's time zone, as stored.
func (o *op) dayStart() string {
	t := o.now.In(o.season.Location)
	return stamp(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, o.season.Location))
}

// weekStart is the start of now's week (Monday 00:00) in the season's time
// zone, as stored: Samira's alms come once a week.
func (o *op) weekStart() string {
	t := o.now.In(o.season.Location)
	back := (int(t.Weekday()) + 6) % 7 // days since Monday
	return stamp(time.Date(t.Year(), t.Month(), t.Day()-back, 0, 0, 0, 0, o.season.Location))
}

// freeSpinReady reports that the player spun nothing yet today.
func (o *op) freeSpinReady(player int64) (bool, error) {
	n, err := o.scalar(`SELECT COUNT(*) FROM slot_spins WHERE player_id = ?1 AND season_id = ?2 AND created_at >= ?3`,
		player, o.season.ID, o.dayStart())
	return n == 0, err
}

// dryStreak counts the player's spins since their last paying one.
func (o *op) dryStreak(player int64) (int, error) {
	n, err := o.scalar(`
		SELECT COUNT(*) FROM slot_spins WHERE player_id = ?1 AND season_id = ?2
		AND id > COALESCE((SELECT MAX(id) FROM slot_spins WHERE player_id = ?1 AND season_id = ?2
		                   AND outcome IN ('jackpot', 'big', 'mid', 'refund')), 0)`, player, o.season.ID)
	return int(n), err
}

// slotState is the machine for the table.
func (o *op) slotState(player int64) (SlotState, error) {
	st := SlotState{Last: []Spin{}}
	var err error
	if st.Jackpot, err = o.jackpot(); err != nil {
		return st, err
	}
	if st.FreeSpinReady, err = o.freeSpinReady(player); err != nil {
		return st, err
	}
	if err := o.tx.QueryRowContext(o.ctx, `
		SELECT COUNT(*), COALESCE(SUM(delta), 0) FROM slot_spins WHERE player_id = ? AND season_id = ?`,
		player, o.season.ID).Scan(&st.Spins, &st.Net); err != nil {
		return st, err
	}
	rows, err := o.tx.QueryContext(o.ctx, `
		SELECT reels, outcome, delta, free, created_at FROM slot_spins
		WHERE player_id = ? AND season_id = ? ORDER BY id DESC LIMIT 10`, player, o.season.ID)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			s    Spin
			raw  string
			at   string
			free int
		)
		if err := rows.Scan(&raw, &s.Prize, &s.Delta, &free, &at); err != nil {
			return st, err
		}
		if err := json.Unmarshal([]byte(raw), &s.Reels); err != nil {
			return st, err
		}
		s.Free = free == 1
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
