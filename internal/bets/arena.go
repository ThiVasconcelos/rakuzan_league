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

// Entrant is a player in a match and how they entered.
type Entrant struct {
	Player int64
	Klepto bool
}

// Charge takes the Kleptomancy stakes as the match starts: all or none
// (ErrBroke, or ErrNotParticipant for a stranger — the arena checked when
// they queued, so this is the race's backstop).
func (e *Engine) Charge(ctx context.Context, entrants []Entrant, now time.Time) error {
	if len(entrants) < 2 {
		return ErrArenaPlayers
	}
	return e.run(ctx, now, func(o *op) error {
		stake := o.rules.Arena.KleptoStake
		for _, en := range entrants {
			if _, ok := o.participant(en.Player); !ok {
				return ErrNotParticipant
			}
			if !en.Klepto {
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
			if !en.Klepto {
				continue
			}
			if _, err := o.add(entry{player: en.Player, kind: KindArenaEntry, amount: -stake}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Settle ends a match: the winner gets Prize, or KleptoPrize with
// Kleptomancy; a draw (winner 0) gives every stake back. It returns what
// the winner got and records the match.
func (e *Engine) Settle(ctx context.Context, entrants []Entrant, winner int64, startedAt, now time.Time) (int64, error) {
	if len(entrants) < 2 {
		return 0, ErrArenaPlayers
	}
	var won int64
	err := e.run(ctx, now, func(o *op) error {
		ar := o.rules.Arena
		for _, en := range entrants {
			switch {
			case winner == 0 && en.Klepto:
				if _, err := o.add(entry{player: en.Player, kind: KindArenaPot, amount: ar.KleptoStake}); err != nil {
					return err
				}
			case en.Player == winner:
				won = ar.Prize
				if en.Klepto {
					won = ar.KleptoPrize
				}
				if _, err := o.add(entry{player: en.Player, kind: KindArenaPot, amount: won}); err != nil {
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
