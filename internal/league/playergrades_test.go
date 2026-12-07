package league_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// TestSetPlayerGrade: a provisional grade runs 0–99 (the user,
// 2026-12-07; migration 0029 widened the column's CHECK), and the last
// one set stands.
func TestSetPlayerGrade(t *testing.T) {
	conn := seeded(t)
	var player int64
	if err := conn.QueryRowContext(t.Context(), `SELECT id FROM players ORDER BY id LIMIT 1`).Scan(&player); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.December, 7, 12, 0, 0, 0, time.UTC)
	res, err := conn.ExecContext(t.Context(), `INSERT INTO users (discord_id, name, created_at, last_login_at) VALUES ('1', 'Admin', ?1, ?1)`, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	admin, _ := res.LastInsertId()
	for _, tc := range []struct {
		grade int
		want  error
	}{
		{0, nil},
		{30, nil},
		{54, nil},
		{99, nil},
		{-1, league.ErrInvalidGrade},
		{100, league.ErrInvalidGrade},
	} {
		if err := league.SetPlayerGrade(t.Context(), conn, player, tc.grade, admin, now); !errors.Is(err, tc.want) {
			t.Errorf("grade %d: %v, want %v", tc.grade, err, tc.want)
		}
	}
	var stored int
	if err := conn.QueryRowContext(t.Context(), `SELECT grade FROM player_grades WHERE player_id = ?`, player).Scan(&stored); err != nil || stored != 99 {
		t.Errorf("stored grade %d (%v), want 99", stored, err)
	}
}
