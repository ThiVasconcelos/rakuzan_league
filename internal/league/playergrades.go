package league

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// A provisional Nota Rakuzan an admin sets (docs/league_rules.md, Card
// images and grades): the card shows it as the Nota only while the player
// has no championship game this season; the first game replaces it with
// the computed one (cards.Overall). 0–99 (the user, 2026-12-07: "de 0 a
// 99"), wider than the computed Nota's 55–99: migration 0029.

const (
	GradeMin = 0
	GradeMax = 99
)

var ErrInvalidGrade = errors.New("league: a provisional grade is 0 to 99")

// SetPlayerGrade sets or replaces the player's provisional grade.
func SetPlayerGrade(ctx context.Context, db *sql.DB, playerID int64, grade int, setBy int64, now time.Time) error {
	if grade < GradeMin || grade > GradeMax {
		return ErrInvalidGrade
	}
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM players WHERE id = ?)`, playerID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrPlayerNotFound
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO player_grades (player_id, grade, set_by, set_at) VALUES (?1, ?2, ?3, ?4)
		ON CONFLICT (player_id) DO UPDATE SET grade = ?2, set_by = ?3, set_at = ?4`,
		playerID, grade, setBy, now.UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("set grade of player %d: %w", playerID, err)
	}
	return nil
}

// RemovePlayerGrade drops the player's provisional grade; a player
// without one is left as it is.
func RemovePlayerGrade(ctx context.Context, db *sql.DB, playerID int64) error {
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM players WHERE id = ?)`, playerID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrPlayerNotFound
	}
	_, err := db.ExecContext(ctx, `DELETE FROM player_grades WHERE player_id = ?`, playerID)
	return err
}

// PlayerGrades reads every provisional grade, by player.
func PlayerGrades(ctx context.Context, db *sql.DB) (map[int64]int, error) {
	rows, err := db.QueryContext(ctx, `SELECT player_id, grade FROM player_grades`)
	if err != nil {
		return nil, fmt.Errorf("load provisional grades: %w", err)
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var (
			id    int64
			grade int
		)
		if err := rows.Scan(&id, &grade); err != nil {
			return nil, err
		}
		out[id] = grade
	}
	return out, rows.Err()
}
