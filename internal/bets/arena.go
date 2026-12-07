package bets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Gnar Fu's money (docs/arena.md, Rooms and queues; the user, 2026-12-06):
// the queue is free and the winner gets Prize from the house; a player may
// enter with Kleptomancy instead — KleptoStake taken when the match
// starts, KleptoPrize if they win, nothing back if they lose, the stake
// back on a draw. The arena (internal/arena) calls Charge when a match
// starts and Settle when it ends, each one transaction.

var ErrArenaPlayers = errors.New("bets: an arena match needs two players or more")

// Entrant is a player in a match and how they entered: with Kleptomancy
// (a stake for a bigger prize), with Rengar's passive (a stake for a
// bounty per kill), both, or free.
type Entrant struct {
	Player int64
	Klepto bool
	Rengar bool
}

// stake is what the entrant pays as the match starts.
func (r ArenaRules) stake(en Entrant) int64 {
	var s int64
	if en.Klepto {
		s += r.KleptoStake
	}
	if en.Rengar {
		s += r.RengarStake
	}
	return s
}

// Charge takes the Kleptomancy stakes as the match starts: all or none
// (ErrBroke, or ErrNotParticipant for a stranger — the arena checked when
// they queued, so this is the race's backstop).
func (e *Engine) Charge(ctx context.Context, entrants []Entrant, now time.Time) error {
	if len(entrants) < 2 {
		return ErrArenaPlayers
	}
	return e.run(ctx, now, func(o *op) error {
		for _, en := range entrants {
			if _, ok := o.participant(en.Player); !ok {
				return ErrNotParticipant
			}
			stake := o.rules.Arena.stake(en)
			if stake == 0 {
				continue
			}
			balance, err := o.balance(en.Player)
			if err != nil {
				return err
			}
			if balance < stake {
				return ErrBroke
			}
		}
		for _, en := range entrants {
			if stake := o.rules.Arena.stake(en); stake > 0 {
				if _, err := o.add(entry{player: en.Player, kind: KindArenaEntry, amount: -stake}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// Settle ends a match: the winner gets Prize, or KleptoPrize with
// Kleptomancy; a draw (winner 0) gives the Kleptomancy stakes back.
// Rengar's passive pays RengarKill per kill (kills by player) to whoever
// entered with it, won or lost; its stake is never refunded. It returns
// what the winner got (the bounty included) and records the match.
func (e *Engine) Settle(ctx context.Context, entrants []Entrant, winner int64, kills map[int64]int, startedAt, now time.Time) (int64, error) {
	if len(entrants) < 2 {
		return 0, ErrArenaPlayers
	}
	var won int64
	err := e.run(ctx, now, func(o *op) error {
		ar := o.rules.Arena
		for _, en := range entrants {
			var got int64
			switch {
			case winner == 0 && en.Klepto:
				got = ar.KleptoStake // the stake back
			case en.Player == winner:
				got = ar.Prize
				if en.Klepto {
					got = ar.KleptoPrize
				}
			}
			if en.Rengar {
				got += ar.RengarKill * int64(kills[en.Player])
			}
			if en.Player == winner {
				won = got
			}
			if got > 0 {
				if _, err := o.add(entry{player: en.Player, kind: KindArenaPot, amount: got}); err != nil {
					return err
				}
			}
		}
		ids := make([]int64, len(entrants))
		for i, en := range entrants {
			ids[i] = en.Player
		}
		raw, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		var winnerID any
		if winner != 0 {
			winnerID = winner
		}
		if _, err := o.tx.ExecContext(o.ctx, `
			INSERT INTO arena_matches (season_id, players, winner_id, pot, started_at, ended_at) VALUES (?, ?, ?, ?, ?, ?)`,
			o.season.ID, string(raw), winnerID, won, stamp(startedAt), o.at); err != nil {
			return fmt.Errorf("record arena match: %w", err)
		}
		return nil
	})
	return won, err
}
