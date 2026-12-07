package bets

import (
	"context"
	"time"
)

// Table is what a participant sees at Garen's table: GET /api/tavern.
type Table struct {
	PlayerID int64  `json:"playerId"` // whose table: the screen finds their row among the rich
	Wallet   Wallet `json:"wallet"`
	// AlmsReady: Samira would give alms now — under AlmsBelow, a stage started, and
	// none taken this week yet.
	AlmsReady bool         `json:"almsReady"`
	Slot      SlotState    `json:"slot"`    // the slot machine
	Tickets   Tickets      `json:"tickets"` // the lucky tickets
	Series    []OpenSeries `json:"series"`  // taking bets now, in calendar order
	// NextOpens is when the next window opens, while none is open; null
	// when no series is left to bet on.
	NextOpens     *time.Time     `json:"nextOpens"`
	Bets          []Bet          `json:"bets"`          // the player's this season, in calendar order
	Notifications []Notification `json:"notifications"` // this season's unseen until now, oldest first
	Leaderboard   []Rich         `json:"leaderboard"`
	Pot           int64          `json:"pot"`
	Rules         Rules          `json:"rules"`
}

// OpenSeries is a series taking bets, as a participant sees it.
type OpenSeries struct {
	SeriesID int64     `json:"seriesId"`
	ClosesAt time.Time `json:"closesAt"`
	Sides    [2]Side   `json:"sides"` // team A, then team B
	MyBet    *Bet      `json:"myBet"` // null: none yet
	// OwnTeam is the player's team in the series, the only side they may
	// back; omitted when they play neither.
	OwnTeam int64 `json:"ownTeam,omitempty"`
	// MinStake..MaxStake is what the player may stake now: a change never
	// goes below the stake placed. A zero minimum means broke, no bet.
	MinStake int64 `json:"minStake"`
	MaxStake int64 `json:"maxStake"`
}

// Side is one team's pool on a series, and the odds the viewer would get
// on it now (hundredths; locked on the bet when placed).
type Side struct {
	TeamID  int64 `json:"teamId"`
	Pool    int64 `json:"pool"` // every stake on this team
	Bettors int   `json:"bettors"`
	Odds    int64 `json:"odds"`
}

// Table syncs, then returns the player's view of the tavern and marks
// their notifications seen. Only participants sit at the table.
func (e *Engine) Table(ctx context.Context, playerID int64, now time.Time) (Table, error) {
	t := Table{PlayerID: playerID, Rules: e.rules}
	err := e.run(ctx, now, func(o *op) error {
		p, ok := o.participant(playerID)
		if !ok {
			return ErrNotParticipant
		}
		var err error
		if t.Wallet, err = o.rules.wallet(o.ctx, o.tx, playerID, o.season.ID); err != nil {
			return err
		}
		if stage := o.startedStage(); t.Wallet.Balance < o.rules.AlmsBelow && stage != 0 {
			taken, err := o.almsTaken(playerID)
			if err != nil {
				return err
			}
			t.AlmsReady = !taken
		}
		if t.Slot, err = o.slotState(playerID); err != nil {
			return err
		}
		if t.Tickets, err = o.tickets(playerID); err != nil {
			return err
		}
		if t.Series, t.NextOpens, err = o.openSeries(p, t.Wallet.Balance); err != nil {
			return err
		}
		if t.Bets, err = playerBets(o.ctx, o.tx, playerID, o.season.ID); err != nil {
			return err
		}
		if t.Notifications, err = o.notifications(playerID); err != nil {
			return err
		}
		if t.Leaderboard, err = leaderboard(o.ctx, o.tx, o.season.ID, o.rules.Ticket.Price); err != nil {
			return err
		}
		t.Pot, err = o.scalar(potSQL)
		return err
	})
	return t, err
}

// openSeries lists the series taking bets now with p's view of each, and,
// when none is, the next instant a window opens.
func (o *op) openSeries(p participant, balance int64) ([]OpenSeries, *time.Time, error) {
	out := []OpenSeries{}
	var next *time.Time
	for _, st := range o.season.Stages {
		for _, s := range st.Series {
			opens, closes := Window(st, s)
			if o.takesBets(st, s) != nil {
				if s.Result == nil && o.now.Before(opens) && (next == nil || opens.Before(*next)) {
					next = &opens
				}
				continue
			}
			placed, err := o.bets(s.ID, stamp(closes))
			if err != nil {
				return nil, nil, err
			}
			v := OpenSeries{SeriesID: s.ID, ClosesAt: closes.UTC(), Sides: [2]Side{{TeamID: s.TeamA}, {TeamID: s.TeamB}}}
			odds, err := o.odds(s, p.id)
			if err != nil {
				return nil, nil, err
			}
			v.Sides[0].Odds, v.Sides[1].Odds = odds[0], odds[1]
			for _, b := range placed {
				if b.player == p.id {
					v.MyBet = &Bet{SeriesID: s.ID, TeamID: b.team, Stake: b.stake, Odds: b.odds, Outcome: OutcomePending}
				}
				for i := range v.Sides {
					if v.Sides[i].TeamID == b.team {
						v.Sides[i].Pool += b.stake
						v.Sides[i].Bettors++
					}
				}
			}
			for _, own := range p.teams {
				if own == s.TeamA || own == s.TeamB {
					v.OwnTeam = own
				}
			}
			var old int64
			if v.MyBet != nil {
				old = v.MyBet.Stake
			}
			v.MinStake, v.MaxStake = o.rules.stakeRange(balance, old)
			out = append(out, v)
		}
	}
	if len(out) > 0 || next == nil {
		return out, nil, nil
	}
	utc := next.UTC()
	return out, &utc, nil
}
