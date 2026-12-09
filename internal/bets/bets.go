// Package bets is the tavern's rules engine: the betting satire where
// players stake Golden Krakens on every series. Spec: docs/tavern.md.
//
// Krakens live in an append-only ledger; a balance is a sum of rows. Every
// write takes the current instant and runs in one transaction, after
// bringing the season up to that instant (see Sync).
package bets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Kind is what a ledger row records.
type Kind string

const (
	KindGrant         Kind = "grant"          // starting balance, once per season
	KindStake         Kind = "stake"          // a bet placed or changed
	KindPayout        Kind = "payout"         // stake plus share; for the pot, a series' leftover
	KindRefund        Kind = "refund"         // bet after the close, on a team that left the series, or against one's own
	KindFine          Kind = "fine"           // Sivir: the player's loss and the pot's gain
	KindPotPayout     Kind = "pot_payout"     // the pot shared by the final's winners
	KindLoan          Kind = "loan"           // Vel'Koz lends
	KindLoanRepayment Kind = "loan_repayment" // Vel'Koz takes it back from a payout
	KindAlms          Kind = "alms"           // Samira, every few days while poor
	KindSlotSpin      Kind = "slot_spin"      // the slot machine's cost
	KindSlotWin       Kind = "slot_win"       // what a spin paid
	KindSlotLoss      Kind = "slot_loss"      // what a spin took (Garen's tax, Sivir)
	KindJackpot       Kind = "jackpot"        // the pool: fed by every spin, emptied by a hit; never the alley pot
	KindTicket        Kind = "ticket"         // lucky tickets bought (the cost)
	KindArenaEntry    Kind = "arena_entry"    // Gnar Fu: a Kleptomancy stake (docs/arena.md)
	KindArenaPot      Kind = "arena_pot"      // Gnar Fu: the winner's prize, or a stake back on a draw
	KindTrade         Kind = "trade"          // Krakens in a president's trade: held, paid or given back (accounts.OfferTrade)
)

var (
	ErrNotParticipant = errors.New("bets: not a participant")
	ErrUnknownSeries  = errors.New("bets: unknown series")
	ErrWindowClosed   = errors.New("bets: window closed")
	ErrSidesUndecided = errors.New("bets: sides undecided")
	ErrNotASide       = errors.New("bets: team does not play the series")
	ErrOwnTeam        = errors.New("bets: must bet on own team")
	ErrBroke          = errors.New("bets: broke")
	ErrStakeTooLow    = errors.New("bets: stake below the minimum")
	ErrStakeTooHigh   = errors.New("bets: stake above the balance")
	ErrNotBroke       = errors.New("bets: not broke")
	ErrNoStage        = errors.New("bets: no stage has started")
	ErrAlmsTaken      = errors.New("bets: alms taken too recently")
	ErrLoanLimit      = errors.New("bets: no loans left this season")
)

// Scalar subqueries over a player (?1) in a season (?2).
const (
	balanceSQL = `(SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id = ?1 AND season_id = ?2)`
	debtSQL    = `((SELECT COALESCE(SUM(owed), 0) FROM loans WHERE player_id = ?1 AND season_id = ?2) +
		(SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id = ?1 AND season_id = ?2 AND kind = 'loan_repayment'))`
	loansSQL = `(SELECT COUNT(*) FROM loans WHERE player_id = ?1 AND season_id = ?2)`
	potSQL   = `SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id IS NULL AND kind <> 'jackpot'`
)

type Engine struct {
	db    *sql.DB
	rules Rules
	rand  func() *rand.Rand // the slot machine's dice; tests seed it
	// Strength, when set, gives each team's strength by id for the odds
	// (cards.TeamStrengths); nil: every series is even. Cached a while.
	Strength func(ctx context.Context) (map[int64]float64, error)
	strength strengthCache
}

func New(db *sql.DB, rules Rules) *Engine {
	return &Engine{db: db, rules: rules, rand: func() *rand.Rand { return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())) }}
}

// Seed makes the slot machine's dice deterministic, for tests.
func (e *Engine) Seed(seed uint64) {
	var n uint64
	e.rand = func() *rand.Rand {
		n++
		return rand.New(rand.NewPCG(seed, n))
	}
}

// Sync brings the current season up to now: grants the starting balance to
// new participants, marks the series taking bets as open, closes the
// windows that are over (Sivir fines whoever did not bet, if the series was
// open) and settles every closed series by its current result, re-settling
// corrected ones. Every write runs it first; a scheduler calls it so windows
// open and close on time. Repeating it changes nothing.
func (e *Engine) Sync(ctx context.Context, now time.Time) error {
	return e.run(ctx, now, nil)
}

// PlaceBet places the player's bet on a series, or changes it while the
// window is open. A bet can move to the other side or be raised, never
// lowered: alms, loans and fines count a stake as spent. The minimum stake
// is taken on the balance before the bet; for a change, it is at least the
// stake already placed.
func (e *Engine) PlaceBet(ctx context.Context, playerID, seriesID, teamID, stake int64, now time.Time) error {
	return e.run(ctx, now, func(o *op) error {
		p, ok := o.participant(playerID)
		if !ok {
			return ErrNotParticipant
		}
		st, s, ok := o.series(seriesID)
		if !ok {
			return ErrUnknownSeries
		}
		if err := o.takesBets(st, s); err != nil {
			return err
		}
		if teamID != s.TeamA && teamID != s.TeamB {
			return ErrNotASide
		}
		if p.against(s.TeamA, s.TeamB, teamID) {
			return ErrOwnTeam
		}

		var old int64
		err := o.tx.QueryRowContext(o.ctx,
			`SELECT stake FROM bets WHERE player_id = ? AND series_id = ? ORDER BY id DESC LIMIT 1`,
			playerID, seriesID).Scan(&old)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		balance, err := o.balance(playerID)
		if err != nil {
			return err
		}
		minimum, maximum := o.rules.stakeRange(balance, old)
		switch {
		case minimum == 0:
			return ErrBroke
		case stake < minimum:
			return ErrStakeTooLow
		case stake > maximum:
			return ErrStakeTooHigh
		}

		// The odds are locked now, from the strengths and the crowd so
		// far (the player's own earlier bet left out).
		odds, err := o.odds(s, playerID)
		if err != nil {
			return err
		}
		side := 0
		if teamID == s.TeamB {
			side = 1
		}
		if _, err := o.tx.ExecContext(o.ctx,
			`INSERT INTO bets (player_id, series_id, team_id, stake, odds, placed_at) VALUES (?, ?, ?, ?, ?, ?)`,
			playerID, seriesID, teamID, stake, odds[side], o.at); err != nil {
			return fmt.Errorf("place bet: %w", err)
		}
		_, err = o.add(entry{player: playerID, series: seriesID, kind: KindStake, amount: old - stake})
		return err
	})
}

// TakeAlms gives a poor player (under AlmsBelow) Samira's alms, at most
// once every AlmsEveryDays (the user, 2026-12-07), once the first stage
// has started.
func (e *Engine) TakeAlms(ctx context.Context, playerID int64, now time.Time) error {
	return e.run(ctx, now, func(o *op) error {
		if o.startedStage() == 0 {
			return ErrNoStage
		}
		if err := o.poor(playerID); err != nil {
			return err
		}
		taken, err := o.almsTaken(playerID)
		if err != nil {
			return err
		}
		if taken {
			return ErrAlmsTaken
		}
		_, err = o.add(entry{player: playerID, kind: KindAlms, amount: o.rules.AlmsAmount})
		return err
	})
}

// TakeLoan lends a broke player Vel'Koz's money; the debt is repaid from
// the player's next payouts before anything else is credited.
func (e *Engine) TakeLoan(ctx context.Context, playerID int64, now time.Time) error {
	return e.run(ctx, now, func(o *op) error {
		if err := o.broke(playerID); err != nil {
			return err
		}
		loans, err := o.scalar("SELECT "+loansSQL, playerID, o.season.ID)
		if err != nil {
			return err
		}
		if loans >= int64(o.rules.LoansPerSeason) {
			return ErrLoanLimit
		}
		if _, err := o.tx.ExecContext(o.ctx,
			`INSERT INTO loans (player_id, season_id, owed, created_at) VALUES (?, ?, ?, ?)`,
			playerID, o.season.ID, o.rules.LoanRepayment, o.at); err != nil {
			return fmt.Errorf("insert loan: %w", err)
		}
		_, err = o.add(entry{player: playerID, kind: KindLoan, amount: o.rules.LoanAmount})
		return err
	})
}

// Notification is a ledger row the player has not seen yet.
type Notification struct {
	Kind     Kind      `json:"kind"`
	Amount   int64     `json:"amount"` // signed, as in the ledger: a fine is negative
	SeriesID int64     `json:"seriesId,omitempty"`
	At       time.Time `json:"at"`
}

// Notifications returns the player's unseen notifications this season,
// oldest first, and marks them seen.
func (e *Engine) Notifications(ctx context.Context, playerID int64, now time.Time) ([]Notification, error) {
	var out []Notification
	err := e.run(ctx, now, func(o *op) (err error) {
		out, err = o.notifications(playerID)
		return err
	})
	return out, err
}

// Wallet is a player's standing in the current season.
type Wallet struct {
	Balance   int64 `json:"balance"`
	Debt      int64 `json:"debt"`  // owed to Vel'Koz
	Broke     bool  `json:"broke"` // nothing left: off to the arena
	LoansLeft int   `json:"loansLeft"`
}

// Wallet reads the player's wallet as stored; Sync first to bring it up to now.
func (e *Engine) Wallet(ctx context.Context, playerID int64) (Wallet, error) {
	season, err := league.CurrentSeasonID(ctx, e.db)
	if err != nil {
		return Wallet{}, err
	}
	return e.rules.wallet(ctx, e.db, playerID, season)
}

// Bet is a player's bet on a series, as it stands.
type Bet struct {
	SeriesID int64   `json:"seriesId"`
	TeamID   int64   `json:"teamId"`
	Stake    int64   `json:"stake"`
	Odds     int64   `json:"odds"` // locked when placed, in hundredths (190 = 1.90×)
	Outcome  Outcome `json:"outcome"`
	// Returned is what settling paid back: the stake and winnings, refunds
	// and a share of the pot, before Vel'Koz takes his part.
	Returned int64 `json:"returned"`
}

// Outcome is how settling went for a bet, which counts as it stood when the
// window closed.
type Outcome string

const (
	OutcomePending Outcome = "pending" // not settled
	OutcomeWon     Outcome = "won"     // it backed the winner
	// OutcomeLost: it backed the loser, and what it was raised by after the
	// close came back; or both teams lost (a double walkover, never settled).
	OutcomeLost Outcome = "lost"
	// OutcomeRefunded: all of it came back — placed only after the close, on
	// a team that no longer plays the series, or against the player's own
	// team, which a pairings change brought into it.
	OutcomeRefunded Outcome = "refunded"
)

// Bets lists the player's bets in the current season, in calendar order.
func (e *Engine) Bets(ctx context.Context, playerID int64) ([]Bet, error) {
	season, err := league.CurrentSeasonID(ctx, e.db)
	if err != nil {
		return nil, err
	}
	return playerBets(ctx, e.db, playerID, season)
}

// Rich is a row of the alley's rich: the balance leaderboard.
type Rich struct {
	PlayerID int64  `json:"playerId"`
	Nickname string `json:"nickname"`
	Balance  int64  `json:"balance"`
	Tickets  int    `json:"tickets"` // lucky tickets held (the free one included)
	Total    int64  `json:"total"`   // balance + tickets × the ticket price: the rank
}

// Leaderboard ranks the current season's players by total — balance plus
// the lucky tickets held at the ticket price (the user, 2026-12-07: "1
// bilhete é equivalente a 100 krakens") — richest first, ties by nickname.
func (e *Engine) Leaderboard(ctx context.Context) ([]Rich, error) {
	season, err := league.CurrentSeasonID(ctx, e.db)
	if err != nil {
		return nil, err
	}
	return leaderboard(ctx, e.db, season, e.rules.Ticket.Price)
}

// Pot is the alley pot: what fines and unclaimed pools put in, minus what
// finals paid out. Nobody winning a final carries it to the next season.
func (e *Engine) Pot(ctx context.Context) (int64, error) {
	var pot int64
	err := e.db.QueryRowContext(ctx, potSQL).Scan(&pot)
	return pot, err
}

// querier is the database or a transaction.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (r Rules) wallet(ctx context.Context, q querier, player, season int64) (Wallet, error) {
	var (
		w     Wallet
		loans int
	)
	if err := q.QueryRowContext(ctx, "SELECT "+balanceSQL+", "+debtSQL+", "+loansSQL,
		player, season).Scan(&w.Balance, &w.Debt, &loans); err != nil {
		return Wallet{}, fmt.Errorf("load wallet: %w", err)
	}
	w.Broke = w.Balance <= 0
	w.LoansLeft = max(0, r.LoansPerSeason-loans)
	return w, nil
}

func playerBets(ctx context.Context, q querier, player, season int64) ([]Bet, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT b.series_id, b.team_id, b.stake, b.odds, COALESCE(bs.settled_at IS NOT NULL, 0),
			COALESCE(se.walkover AND se.score_a = se.score_b, 0), -- a double walkover: never settled, lost
			(SELECT COALESCE(SUM(amount), 0) FROM ledger
			 WHERE player_id = ?1 AND series_id = b.series_id AND kind IN (?3, ?5)),
			(SELECT COALESCE(SUM(amount), 0) FROM ledger
			 WHERE player_id = ?1 AND series_id = b.series_id AND kind = ?4)
		FROM bets b JOIN series se ON se.id = b.series_id JOIN stages st ON st.id = se.stage_id
			LEFT JOIN bet_series bs ON bs.series_id = b.series_id
		WHERE b.player_id = ?1 AND st.season_id = ?2
			AND b.id = (SELECT MAX(id) FROM bets WHERE player_id = ?1 AND series_id = b.series_id)
		ORDER BY st.starts_on, b.series_id`, player, season, KindPayout, KindRefund, KindPotPayout)
	if err != nil {
		return nil, fmt.Errorf("load bets: %w", err)
	}
	defer rows.Close()
	out := []Bet{}
	for rows.Next() {
		var (
			b                       Bet
			settled, doubleWalkover bool
			won, refunded           int64
		)
		if err := rows.Scan(&b.SeriesID, &b.TeamID, &b.Stake, &b.Odds, &settled, &doubleWalkover, &won, &refunded); err != nil {
			return nil, err
		}
		b.Returned = won + refunded
		// Only a winning bet is paid, so a payout means it won. Refunds
		// cover what was bet after the close, or the whole bet on a team
		// that left the series or against the player's own: they reach the
		// stake only when none of it counted.
		switch {
		case doubleWalkover:
			b.Outcome = OutcomeLost
		case !settled:
			b.Outcome = OutcomePending
		case won > 0:
			b.Outcome = OutcomeWon
		case refunded >= b.Stake:
			b.Outcome = OutcomeRefunded
		default:
			b.Outcome = OutcomeLost
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func leaderboard(ctx context.Context, q querier, season int64, ticketPrice int64) ([]Rich, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT p.id, p.nickname, SUM(l.amount) AS balance,
			(SELECT COUNT(*) FROM tavern_tickets t WHERE t.season_id = l.season_id AND t.player_id = p.id) AS tickets
		FROM ledger l JOIN players p ON p.id = l.player_id
		WHERE l.season_id = ?
		GROUP BY p.id
		ORDER BY balance + tickets * ? DESC, p.nickname`, season, ticketPrice)
	if err != nil {
		return nil, fmt.Errorf("load leaderboard: %w", err)
	}
	defer rows.Close()
	out := []Rich{}
	for rows.Next() {
		var r Rich
		if err := rows.Scan(&r.PlayerID, &r.Nickname, &r.Balance, &r.Tickets); err != nil {
			return nil, err
		}
		r.Total = r.Balance + int64(r.Tickets)*ticketPrice
		out = append(out, r)
	}
	return out, rows.Err()
}
