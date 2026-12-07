package bets

import (
	"context"
	"errors"
	"time"
)

// An admin's hand on a balance (docs/tavern.md, Engine; the user,
// 2026-12-06: "o admin pode dar Krakens… e remover, punição por mau
// comportamento"): one adjusting row, a refund up or a fine down, on a
// participant who has their grant. The audit log keeps the reason.

var ErrBadAmount = errors.New("bets: an adjustment is a non-zero amount")

// Adjust moves the player's balance by amount (positive gives, negative
// takes; a take never goes below zero). It returns the balance after.
func (e *Engine) Adjust(ctx context.Context, playerID int64, amount int64, now time.Time) (int64, error) {
	if amount == 0 {
		return 0, ErrBadAmount
	}
	var after int64
	err := e.run(ctx, now, func(o *op) error {
		if _, ok := o.participant(playerID); !ok {
			return ErrNotParticipant
		}
		balance, err := o.balance(playerID)
		if err != nil {
			return err
		}
		delta := amount
		kind := KindRefund
		if delta < 0 {
			kind = KindFine
			delta = -min(-delta, balance)
		}
		if delta != 0 {
			if _, err := o.add(entry{player: playerID, kind: kind, amount: delta}); err != nil {
				return err
			}
		}
		after = balance + delta
		return nil
	})
	return after, err
}
