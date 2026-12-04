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
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Kind is what a ledger row records.
type Kind string

const (
	KindGrant         Kind = "grant"          // starting balance, once per season
	KindStake         Kind = "stake"          // a bet placed or changed
	KindPayout        Kind = "payout"         // stake plus share; for the pot, a series' leftover
	KindRefund        Kind = "refund"         // a bet on a team that no longer plays the series
	KindFine          Kind = "fine"           // Sivir: the player's loss and the pot's gain
	KindPotPayout     Kind = "pot_payout"     // the pot shared by the final's winners
	KindLoan          Kind = "loan"           // Vel'Koz lends
	KindLoanRepayment Kind = "loan_repayment" // Vel'Koz takes it back from a payout
	KindAlms          Kind = "alms"           // Samira, once per stage while broke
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
	ErrAlmsTaken      = errors.New("bets: alms already taken this stage")
	ErrLoanLimit      = errors.New("bets: no loans left this season")
)

// Scalar subqueries over a player (?1) in a season (?2).
const (
	balanceSQL = `(SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id = ?1 AND season_id = ?2)`
	debtSQL    = `((SELECT COALESCE(SUM(owed), 0) FROM loans WHERE player_id = ?1 AND season_id = ?2) +
		(SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id = ?1 AND season_id = ?2 AND kind = 'loan_repayment'))`
	loansSQL = `(SELECT COUNT(*) FROM loans WHERE player_id = ?1 AND season_id = ?2)`
	potSQL   = `SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id IS NULL`
)

type Engine struct {
	db    *sql.DB
	rules Rules
}

func New(db *sql.DB, rules Rules) *Engine { return &Engine{db: db, rules: rules} }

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
		for _, own := range p.teams {
			if (own == s.TeamA || own == s.TeamB) && own != teamID {
				return ErrOwnTeam
			}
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
		available := balance + old
		minimum := max(old, o.rules.MinimumStake(available))
		switch {
		case minimum == 0:
			return ErrBroke
		case stake < minimum:
			return ErrStakeTooLow
		case stake > available:
			return ErrStakeTooHigh
		}

		if _, err := o.tx.ExecContext(o.ctx,
			`INSERT INTO bets (player_id, series_id, team_id, stake, placed_at) VALUES (?, ?, ?, ?, ?)`,
			playerID, seriesID, teamID, stake, o.at); err != nil {
			return fmt.Errorf("place bet: %w", err)
		}
		_, err = o.add(entry{player: playerID, series: seriesID, kind: KindStake, amount: old - stake})
		return err
	})
}

// TakeAlms gives a broke player Samira's alms, once per stage. The stage is
// the latest one that started, so a break counts as the stage before it.
func (e *Engine) TakeAlms(ctx context.Context, playerID int64, now time.Time) error {
	return e.run(ctx, now, func(o *op) error {
		var stage int64
		for _, st := range o.season.Stages {
			if !now.Before(st.StartsOn) {
				stage = st.ID
			}
		}
		if stage == 0 {
			return ErrNoStage
		}
		if err := o.broke(playerID); err != nil {
			return err
		}
		var taken bool
		if err := o.tx.QueryRowContext(o.ctx,
			`SELECT EXISTS (SELECT 1 FROM ledger WHERE player_id = ? AND stage_id = ? AND kind = ?)`,
			playerID, stage, KindAlms).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return ErrAlmsTaken
		}
		_, err := o.add(entry{player: playerID, stage: stage, kind: KindAlms, amount: o.rules.AlmsPerRound})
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
	Kind     Kind
	Amount   int64 // signed, as in the ledger: a fine is negative
	SeriesID int64
	At       time.Time
}

// Notifications returns the player's unseen notifications, oldest first,
// and marks them seen.
func (e *Engine) Notifications(ctx context.Context, playerID int64, now time.Time) ([]Notification, error) {
	var out []Notification
	err := e.run(ctx, now, func(o *op) error {
		rows, err := o.tx.QueryContext(o.ctx, `
			SELECT l.kind, l.amount, COALESCE(l.series_id, 0), l.created_at
			FROM notifications n JOIN ledger l ON l.id = n.ledger_id
			WHERE l.player_id = ? AND n.seen_at IS NULL
			ORDER BY l.id`, playerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var (
				n  Notification
				at string
			)
			if err := rows.Scan(&n.Kind, &n.Amount, &n.SeriesID, &at); err != nil {
				return err
			}
			if n.At, err = time.Parse(time.RFC3339, at); err != nil {
				return err
			}
			out = append(out, n)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		_, err = o.tx.ExecContext(o.ctx, `
			UPDATE notifications SET seen_at = ?
			WHERE seen_at IS NULL AND ledger_id IN (SELECT id FROM ledger WHERE player_id = ?)`, o.at, playerID)
		return err
	})
	return out, err
}

// Wallet is a player's standing in the current season.
type Wallet struct {
	Balance   int64
	Debt      int64 // owed to Vel'Koz
	LoansLeft int
}

// Wallet reads the player's wallet as stored; Sync first to bring it up to now.
func (e *Engine) Wallet(ctx context.Context, playerID int64) (Wallet, error) {
	season, err := league.CurrentSeasonID(ctx, e.db)
	if err != nil {
		return Wallet{}, err
	}
	var (
		w     Wallet
		loans int
	)
	if err := e.db.QueryRowContext(ctx, "SELECT "+balanceSQL+", "+debtSQL+", "+loansSQL,
		playerID, season).Scan(&w.Balance, &w.Debt, &loans); err != nil {
		return Wallet{}, fmt.Errorf("load wallet: %w", err)
	}
	w.LoansLeft = max(0, e.rules.LoansPerSeason-loans)
	return w, nil
}

type Bet struct {
	SeriesID int64
	TeamID   int64
	Stake    int64
}

// Bets lists the player's bets in the current season, in calendar order.
func (e *Engine) Bets(ctx context.Context, playerID int64) ([]Bet, error) {
	season, err := league.CurrentSeasonID(ctx, e.db)
	if err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, `
		SELECT b.series_id, b.team_id, b.stake
		FROM bets b JOIN series se ON se.id = b.series_id JOIN stages st ON st.id = se.stage_id
		WHERE b.player_id = ?1 AND st.season_id = ?2
			AND b.id = (SELECT MAX(id) FROM bets WHERE player_id = ?1 AND series_id = b.series_id)
		ORDER BY st.starts_on, b.series_id`, playerID, season)
	if err != nil {
		return nil, fmt.Errorf("load bets: %w", err)
	}
	defer rows.Close()
	var out []Bet
	for rows.Next() {
		var b Bet
		if err := rows.Scan(&b.SeriesID, &b.TeamID, &b.Stake); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Rich is a row of the alley's rich: the balance leaderboard.
type Rich struct {
	PlayerID int64
	Nickname string
	Balance  int64
}

// Leaderboard ranks the current season's players by balance, richest
// first, ties by nickname.
func (e *Engine) Leaderboard(ctx context.Context) ([]Rich, error) {
	season, err := league.CurrentSeasonID(ctx, e.db)
	if err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx, `
		SELECT p.id, p.nickname, SUM(l.amount) AS balance
		FROM ledger l JOIN players p ON p.id = l.player_id
		WHERE l.season_id = ?
		GROUP BY p.id
		ORDER BY balance DESC, p.nickname`, season)
	if err != nil {
		return nil, fmt.Errorf("load leaderboard: %w", err)
	}
	defer rows.Close()
	var out []Rich
	for rows.Next() {
		var r Rich
		if err := rows.Scan(&r.PlayerID, &r.Nickname, &r.Balance); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Pot is the alley pot: what fines and unclaimed pools put in, minus what
// finals paid out. Nobody winning a final carries it to the next season.
func (e *Engine) Pot(ctx context.Context) (int64, error) {
	var pot int64
	err := e.db.QueryRowContext(ctx, potSQL).Scan(&pot)
	return pot, err
}
