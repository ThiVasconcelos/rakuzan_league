package bets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Lucky tickets (docs/tavern.md, Lucky tickets): once an admin opens the
// sale, Krakens buy tickets with a lucky number; whoever played the
// championship gets one for free and picks its number (the user,
// 2026-12-06). The draws happen off the app: it shows tickets and numbers,
// never a prize.

// TicketRules are the sale's numbers.
type TicketRules struct {
	Price int64 `json:"price"` // Krakens per ticket
	// Numbers are drawn in [NumberFrom, NumberTo], unique in the season.
	NumberFrom int `json:"numberFrom"`
	NumberTo   int `json:"numberTo"`
	MaxPerBuy  int `json:"maxPerBuy"` // tickets per purchase
}

func DefaultTicketRules() TicketRules {
	return TicketRules{Price: 100, NumberFrom: 1000, NumberTo: 9999, MaxPerBuy: 20}
}

var (
	ErrSaleClosed     = errors.New("bets: the ticket sale is closed")
	ErrBadTicketCount = errors.New("bets: ticket count out of range")
	ErrNumbersOut     = errors.New("bets: no lucky numbers left")
	ErrNoFreeTicket   = errors.New("bets: no free ticket to pick")
	ErrBadNumber      = errors.New("bets: lucky number out of range")
	ErrNumberTaken    = errors.New("bets: lucky number taken")
)

// Ticket is one lucky number.
type Ticket struct {
	Number     int       `json:"number"`
	Guaranteed bool      `json:"guaranteed"` // the free one, for playing the championship
	At         time.Time `json:"at"`
}

// Tickets is the sale as a participant sees it.
type Tickets struct {
	SaleOpen bool `json:"saleOpen"`
	// FreeToPick: the player played the championship, the sale has opened
	// at least once, and their free ticket's number is still theirs to choose.
	FreeToPick bool     `json:"freeToPick"`
	Mine       []Ticket `json:"mine"`    // the player's, oldest first
	Sold       int      `json:"sold"`    // every ticket in the season
	Holders    int      `json:"holders"` // players holding at least one
}

// Holder is a ticket with its holder, for the admin's list.
type Holder struct {
	Number     int    `json:"number"`
	PlayerID   int64  `json:"playerId"`
	Nickname   string `json:"nickname"`
	Guaranteed bool   `json:"guaranteed"`
}

// SaleOpen reports the sale's state this season, the season brought up to
// now (the caller's clock, as every engine call: the real one in a test
// settled weeks that had not come).
func (e *Engine) SaleOpen(ctx context.Context, now time.Time) (bool, error) {
	var open bool
	err := e.run(ctx, now, func(o *op) error {
		var err error
		open, err = o.saleOpen()
		return err
	})
	return open, err
}

// SetSale opens or closes the sale; closing it keeps every ticket. It
// returns how many participants who played the championship still have
// their free ticket's number to pick.
func (e *Engine) SetSale(ctx context.Context, open bool, now time.Time) (pending int, err error) {
	err = e.run(ctx, now, func(o *op) error {
		if _, err := o.tx.ExecContext(o.ctx, `
			INSERT INTO tavern_ticket_sales (season_id, open, updated_at) VALUES (?1, ?2, ?3)
			ON CONFLICT (season_id) DO UPDATE SET open = ?2, updated_at = ?3`, o.season.ID, b2i(open), o.at); err != nil {
			return fmt.Errorf("set ticket sale: %w", err)
		}
		for _, p := range o.players {
			free, err := o.freeToPick(p.id)
			if err != nil {
				return err
			}
			if free {
				pending++
			}
		}
		return nil
	})
	return pending, err
}

// PickFree gives the player their free ticket with the number they chose
// (the user, 2026-12-06: "a galera pode escolher seu primeiro número").
func (e *Engine) PickFree(ctx context.Context, playerID int64, number int, now time.Time) (Ticket, error) {
	var ticket Ticket
	err := e.run(ctx, now, func(o *op) error {
		if _, ok := o.participant(playerID); !ok {
			return ErrNotParticipant
		}
		tr := o.rules.Ticket
		if number < tr.NumberFrom || number > tr.NumberTo {
			return ErrBadNumber
		}
		free, err := o.freeToPick(playerID)
		if err != nil {
			return err
		}
		if !free {
			return ErrNoFreeTicket
		}
		res, err := o.tx.ExecContext(o.ctx, `
			INSERT OR IGNORE INTO tavern_tickets (season_id, player_id, number, guaranteed, created_at) VALUES (?, ?, ?, 1, ?)`,
			o.season.ID, playerID, number, o.at)
		if err != nil {
			return fmt.Errorf("pick free ticket: %w", err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrNumberTaken
		}
		ticket = Ticket{Number: number, Guaranteed: true, At: o.now}
		return nil
	})
	return ticket, err
}

// freeToPick: the sale has opened at least once this season, the player
// played a championship game, and holds no free ticket yet.
func (o *op) freeToPick(player int64) (bool, error) {
	var free bool
	err := o.tx.QueryRowContext(o.ctx, `
		SELECT EXISTS (SELECT 1 FROM tavern_ticket_sales WHERE season_id = ?1)
		   AND EXISTS (SELECT 1 FROM series_game_players sgp
		               JOIN series_games g ON g.id = sgp.game_id
		               JOIN series se ON se.id = g.series_id
		               JOIN stages st ON st.id = se.stage_id
		               WHERE st.season_id = ?1 AND sgp.player_id = ?2)
		   AND NOT EXISTS (SELECT 1 FROM tavern_tickets WHERE season_id = ?1 AND player_id = ?2 AND guaranteed = 1)`,
		o.season.ID, player).Scan(&free)
	return free, err
}

// BuyTickets buys count tickets for the player at Price each: the sale
// must be open and the balance enough (ErrBroke otherwise).
func (e *Engine) BuyTickets(ctx context.Context, playerID int64, count int, now time.Time) ([]Ticket, error) {
	var bought []Ticket
	err := e.run(ctx, now, func(o *op) error {
		if _, ok := o.participant(playerID); !ok {
			return ErrNotParticipant
		}
		tr := o.rules.Ticket
		if count < 1 || count > tr.MaxPerBuy {
			return ErrBadTicketCount
		}
		open, err := o.saleOpen()
		if err != nil {
			return err
		}
		if !open {
			return ErrSaleClosed
		}
		balance, err := o.balance(playerID)
		if err != nil {
			return err
		}
		cost := tr.Price * int64(count)
		if balance < cost {
			return ErrBroke
		}
		if _, err := o.add(entry{player: playerID, kind: KindTicket, amount: -cost}); err != nil {
			return err
		}
		for i := 0; i < count; i++ {
			t, err := e.issue(o, playerID, false)
			if err != nil {
				return err
			}
			bought = append(bought, t)
		}
		return nil
	})
	return bought, err
}

// issue records a ticket with a lucky number no one holds this season.
func (e *Engine) issue(o *op, playerID int64, guaranteed bool) (Ticket, error) {
	tr := o.rules.Ticket
	r := e.rand()
	span := tr.NumberTo - tr.NumberFrom + 1
	for try := 0; try < 200; try++ {
		number := tr.NumberFrom + r.IntN(span)
		res, err := o.tx.ExecContext(o.ctx, `
			INSERT OR IGNORE INTO tavern_tickets (season_id, player_id, number, guaranteed, created_at) VALUES (?, ?, ?, ?, ?)`,
			o.season.ID, playerID, number, b2i(guaranteed), o.at)
		if err != nil {
			return Ticket{}, fmt.Errorf("issue ticket: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 1 {
			return Ticket{Number: number, Guaranteed: guaranteed, At: o.now}, nil
		}
	}
	return Ticket{}, ErrNumbersOut
}

func (o *op) saleOpen() (bool, error) {
	var open sql.NullBool
	err := o.tx.QueryRowContext(o.ctx, `SELECT open FROM tavern_ticket_sales WHERE season_id = ?`, o.season.ID).Scan(&open)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return open.Valid && open.Bool, err
}

// tickets is the sale for the table.
func (o *op) tickets(player int64) (Tickets, error) {
	t := Tickets{Mine: []Ticket{}}
	var err error
	if t.SaleOpen, err = o.saleOpen(); err != nil {
		return t, err
	}
	if t.FreeToPick, err = o.freeToPick(player); err != nil {
		return t, err
	}
	if err := o.tx.QueryRowContext(o.ctx, `SELECT COUNT(*), COUNT(DISTINCT player_id) FROM tavern_tickets WHERE season_id = ?`,
		o.season.ID).Scan(&t.Sold, &t.Holders); err != nil {
		return t, err
	}
	rows, err := o.tx.QueryContext(o.ctx, `SELECT number, guaranteed, created_at FROM tavern_tickets WHERE season_id = ? AND player_id = ? ORDER BY id`,
		o.season.ID, player)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			tk         Ticket
			guaranteed int
			at         string
		)
		if err := rows.Scan(&tk.Number, &guaranteed, &at); err != nil {
			return t, err
		}
		tk.Guaranteed = guaranteed == 1
		if tk.At, err = time.Parse(time.RFC3339, at); err != nil {
			return t, err
		}
		t.Mine = append(t.Mine, tk)
	}
	return t, rows.Err()
}

// Holders lists every ticket of the season with its holder, by number:
// what the admin reads out for the draw.
func (e *Engine) Holders(ctx context.Context, now time.Time) ([]Holder, error) {
	out := []Holder{}
	err := e.run(ctx, now, func(o *op) error {
		rows, err := o.tx.QueryContext(o.ctx, `
			SELECT t.number, t.player_id, p.nickname, t.guaranteed FROM tavern_tickets t JOIN players p ON p.id = t.player_id
			WHERE t.season_id = ? ORDER BY t.number`, o.season.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h Holder
			var guaranteed int
			if err := rows.Scan(&h.Number, &h.PlayerID, &h.Nickname, &guaranteed); err != nil {
				return err
			}
			h.Guaranteed = guaranteed == 1
			out = append(out, h)
		}
		return rows.Err()
	})
	return out, err
}
