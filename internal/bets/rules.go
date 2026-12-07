package bets

import (
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Rules holds every tunable value of the tavern. docs/tavern.md marks most
// of them as proposed.
type Rules struct {
	StartingBalance int64 `json:"startingBalance"` // granted once per season
	MinStakePercent int64 `json:"minStakePercent"` // of the balance, rounded up
	MinStake        int64 `json:"minStake"`        // floor of the minimum stake
	// Samira's alms (the user, 2026-12-07: "todo mundo abaixo de 100
	// Krakens ganha 25 a cada 3 dias"): AlmsAmount to whoever has less
	// than AlmsBelow, at most once every AlmsEveryDays.
	AlmsAmount    int64 `json:"almsAmount"`
	AlmsBelow     int64 `json:"almsBelow"`
	AlmsEveryDays int   `json:"almsEveryDays"`
	// ArenaCTABelow: under this many Krakens the tavern sends the player
	// to work in the arena (the user, 2026-12-07: "um CTA diferente para
	// quem tá com menos de 50").
	ArenaCTABelow  int64       `json:"arenaCtaBelow"`
	LoanAmount     int64       `json:"loanAmount"`    // what Vel'Koz lends
	LoanRepayment  int64       `json:"loanRepayment"` // what Vel'Koz takes back from the next payouts
	LoansPerSeason int         `json:"loansPerSeason"`
	Slot           SlotRules   `json:"slot"`   // the slot machine
	Ticket         TicketRules `json:"ticket"` // the lucky tickets
	Arena          ArenaRules  `json:"arena"`  // Gnar Fu
	Odds           OddsRules   `json:"odds"`   // the house's odds on the series
}

// ArenaRules are the arena's money (docs/arena.md): the queue is free.
type ArenaRules struct {
	Prize       int64 `json:"prize"`       // to the winner, from the house
	KleptoStake int64 `json:"kleptoStake"` // Kleptomancy: staked when the match starts
	KleptoPrize int64 `json:"kleptoPrize"` // Kleptomancy: to the winner instead of Prize
	// Rengar's passive (the user, 2026-12-07: "aposta 10 de gold, cada kill
	// paga 15 e vc pode ir de Cleptomancia tb"): a stake at the start, a
	// bounty per kill, never refunded; it stacks with Kleptomancy.
	RengarStake int64 `json:"rengarStake"`
	RengarKill  int64 `json:"rengarKill"`
}

func DefaultRules() Rules {
	return Rules{
		StartingBalance: 500,
		MinStakePercent: 10,
		MinStake:        10,
		AlmsAmount:      25,
		AlmsBelow:       100,
		AlmsEveryDays:   3,
		ArenaCTABelow:   50,
		LoanAmount:      50,
		LoanRepayment:   75,
		LoansPerSeason:  1,
		Slot:            DefaultSlotRules(),
		Ticket:          DefaultTicketRules(),
		Arena:           ArenaRules{Prize: 10, KleptoStake: 25, KleptoPrize: 50, RengarStake: 10, RengarKill: 15},
		Odds:            DefaultOddsRules(),
	}
}

// MinimumStake is the least a player holding balance may stake:
// max(MinStake, MinStakePercent% of the balance rounded up), capped at the
// balance. Zero means the player is broke and cannot bet.
func (r Rules) MinimumStake(balance int64) int64 {
	if balance <= 0 {
		return 0
	}
	percent := (balance*r.MinStakePercent + 99) / 100
	return min(balance, max(r.MinStake, percent))
}

// stakeRange is what a player holding balance, with old already staked on
// a series, may stake on it now. A bet is raised or moved, never lowered,
// and its minimum is taken on the balance before the bet: at least
// MinimumStake(balance + old), and never below old. A zero minimum means
// the player is broke and has no bet to change.
func (r Rules) stakeRange(balance, old int64) (minimum, maximum int64) {
	maximum = balance + old
	return max(old, r.MinimumStake(maximum)), maximum
}

// Window is when bets on s are taken: from the stage's Monday 00:00 until
// the agreed time, or until the stage's Saturday 00:00 when none was agreed.
func Window(st league.Stage, s league.Series) (opens, closes time.Time) {
	if s.ScheduledAt.IsZero() {
		return st.StartsOn, st.WeekendStarts()
	}
	return st.StartsOn, s.ScheduledAt
}

// split shares pool among stakes in proportion, flooring each share; rest is
// what the flooring left over. Without stakes the whole pool is left over.
func split(pool int64, stakes []int64) (shares []int64, rest int64) {
	var total int64
	for _, s := range stakes {
		total += s
	}
	shares = make([]int64, len(stakes))
	rest = pool
	if total == 0 {
		return shares, rest
	}
	for i, s := range stakes {
		shares[i] = pool * s / total
		rest -= shares[i]
	}
	return shares, rest
}
