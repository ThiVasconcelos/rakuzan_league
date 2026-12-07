package bets

import (
	"context"
	"math"
	"sync"
	"time"
)

// House odds (docs/tavern.md, Bets; the user, 2026-12-07: "se todo mundo
// apostar em 1, ninguém ganha nada, então precisamos pensar em algo"):
// each side of a series has fixed odds the house pays, so backing the
// favourite with everyone else still pays. The odds come from the teams'
// strength — the mean Nota Rakuzan of their rosters (cards; championship
// data when there is some, the ranked-derived card until then) — with a
// margin for the house, nudged a little by how many back each side, and
// locked on the bet when it is placed. Nothing on the bet screen compares
// players: only the two numbers.

// OddsRules are the odds' tunables.
type OddsRules struct {
	// Scale: strength points that make one side ten times as likely
	// (Elo-like on the 0–99 grade): with 30, a 10-point edge is ~68%
	// (20 until 2026-12-07: ~76%, too steep for an amateur league).
	Scale float64 `json:"scale"`
	// MarginPercent is the house's cut on the fair odds.
	MarginPercent int64 `json:"marginPercent"`
	// CrowdPercent is how much the crowd moves a side: at 30, a side
	// backed by everyone pays 15% less and one backed by nobody 15% more.
	CrowdPercent int64 `json:"crowdPercent"`
	// Min and Max bound the odds, in hundredths.
	Min int64 `json:"min"`
	Max int64 `json:"max"`
}

func DefaultOddsRules() OddsRules {
	return OddsRules{Scale: 30, MarginPercent: 5, CrowdPercent: 30, Min: 115, Max: 600}
}

// Odds of a series' two sides, team A then team B, in hundredths.
type Odds [2]int64

// Odds computes a series' odds from the sides' strengths (nil: unknown,
// taken as equal) and how many back each side so far.
func (r OddsRules) Odds(strengthA, strengthB *float64, bettorsA, bettorsB int) Odds {
	chanceA := 0.5
	if strengthA != nil && strengthB != nil {
		chanceA = 1 / (1 + math.Pow(10, (*strengthB-*strengthA)/r.Scale))
	}
	return Odds{r.side(chanceA, bettorsA, bettorsB), r.side(1-chanceA, bettorsB, bettorsA)}
}

// side is one side's odds: the fair price less the margin, moved by the
// crowd's share, bounded and rounded to hundredths.
func (r OddsRules) side(chance float64, backers, others int) int64 {
	fair := (1 - float64(r.MarginPercent)/100) / chance
	share := 0.5
	if backers+others > 0 {
		share = float64(backers) / float64(backers+others)
	}
	crowd := 1 - float64(r.CrowdPercent)/100*(share-0.5)
	odds := int64(math.Round(fair * crowd * 100))
	return min(max(odds, r.Min), r.Max)
}

// pays is what a stake at odds returns, the stake included, floored.
func pays(stake, odds int64) int64 { return stake * odds / 100 }

// strengthTTL is how long the teams' strengths are kept before asking
// again (the cards cost a few queries per player).
const strengthTTL = 5 * time.Minute

// strengthCache keeps the teams' strengths for a while; a stale copy
// answers while the next one is computed, so the table never waits twice.
type strengthCache struct {
	mu   sync.Mutex
	at   time.Time
	data map[int64]float64
	busy bool
}

// strengths is the teams' strengths by team id, or nil without a source.
func (e *Engine) strengths(ctx context.Context) map[int64]float64 {
	if e.Strength == nil {
		return nil
	}
	c := &e.strength
	c.mu.Lock()
	fresh := c.data != nil && time.Since(c.at) < strengthTTL
	if fresh || c.busy {
		data := c.data
		c.mu.Unlock()
		return data
	}
	if c.data != nil {
		// Stale: answer with it and refresh behind.
		c.busy = true
		data := c.data
		c.mu.Unlock()
		go e.refreshStrengths(context.WithoutCancel(ctx))
		return data
	}
	c.busy = true
	c.mu.Unlock()
	e.refreshStrengths(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.data
}

func (e *Engine) refreshStrengths(ctx context.Context) {
	data, err := e.Strength(ctx)
	c := &e.strength
	c.mu.Lock()
	defer c.mu.Unlock()
	c.busy = false
	if err != nil {
		return // the stale copy, or nothing, stands
	}
	c.data, c.at = data, time.Now()
}
