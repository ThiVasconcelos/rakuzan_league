package league_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// TestSeasonTx changes the league between loading the season and starting
// the transaction: a change the season depends on loads it again, so fn
// never runs on a stale season; anything else does not.
func TestSeasonTx(t *testing.T) {
	tests := []struct {
		name   string
		change string // run once, between the first load and its transaction
		reload bool
	}{
		{"result recorded", `UPDATE series SET score_a = 2, score_b = 1 WHERE id = 1`, true},
		{"agreed time set", `UPDATE series SET scheduled_at = '2026-12-09T23:00:00Z' WHERE id = 1`, true},
		{"playoff side set", `UPDATE series SET team_a_id = 1 WHERE id = 16`, true},
		{"team added", `INSERT INTO teams (season_id, tag, name, color) VALUES (1, 'NEW', 'New', '#ffffff')`, true},
		{"season created", `INSERT INTO seasons (slug, name, timezone) VALUES ('next', 'Next', 'UTC')`, true},
		{"roster changed", `UPDATE roster_entries SET position = NULL WHERE player_id = 1`, false},
		{"team renamed", `UPDATE teams SET name = 'Renamed' WHERE id = 1`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			loads := 0
			league.OnSeasonLoaded(t, func() {
				if loads++; loads == 1 {
					run(t, conn, tt.change)
				}
			})
			var (
				calls int
				seen  league.Season
			)
			err := league.SeasonTx(t.Context(), conn, func(tx *sql.Tx, season league.Season) error {
				calls++
				seen = season
				_, err := tx.ExecContext(t.Context(), `UPDATE seasons SET name = 'Written' WHERE id = ?`, season.ID)
				return err
			})
			if err != nil {
				t.Fatalf("SeasonTx = %v", err)
			}
			if want := map[bool]int{true: 2, false: 1}[tt.reload]; loads != want || calls != 1 {
				t.Errorf("loaded %d times, fn ran %d times; want %d loads, 1 run", loads, calls, want)
			}
			fresh, err := league.LoadCurrentSeason(t.Context(), conn)
			if err != nil {
				t.Fatal(err)
			}
			if tt.reload && !sameLeague(seen, fresh) {
				t.Errorf("fn saw a stale season")
			}
			var name string
			if err := conn.QueryRow(`SELECT name FROM seasons WHERE id = ?`, seen.ID).Scan(&name); err != nil || name != "Written" {
				t.Errorf("season %d name = %q (%v), want fn's write committed", seen.ID, name, err)
			}
		})
	}
}

// sameLeague says whether a and b have the same teams, sides, agreed times
// and results.
func sameLeague(a, b league.Season) bool {
	if a.ID != b.ID || len(a.Teams) != len(b.Teams) || len(a.Stages) != len(b.Stages) {
		return false
	}
	for i, st := range a.Stages {
		for j, s := range st.Series {
			o := b.Stages[i].Series[j]
			if s.TeamA != o.TeamA || s.TeamB != o.TeamB || !s.ScheduledAt.Equal(o.ScheduledAt) ||
				(s.Result == nil) != (o.Result == nil) || s.Result != nil && *s.Result != *o.Result {
				return false
			}
		}
	}
	return true
}

func TestSeasonTxFailures(t *testing.T) {
	failed := errors.New("fn failed")
	tests := []struct {
		name   string
		seed   bool
		change bool // the league changes before every attempt's transaction
		fail   error
		want   error
		calls  int
	}{
		{name: "no season", want: league.ErrNoSeason},
		{name: "fn fails", seed: true, fail: failed, want: failed, calls: 1},
		{name: "keeps changing", seed: true, change: true, want: league.ErrSeasonChanged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var conn *sql.DB
			if tt.seed {
				conn = seeded(t)
			} else {
				var err error
				if conn, err = db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db")); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { conn.Close() })
			}
			score := 0
			league.OnSeasonLoaded(t, func() {
				if tt.change {
					score = 2 - score // 2-0, then 0-2, then 2-0
					run(t, conn, `UPDATE series SET score_a = ?, score_b = 2 - ? WHERE id = 1`, score, score)
				}
			})
			calls := 0
			err := league.SeasonTx(t.Context(), conn, func(tx *sql.Tx, season league.Season) error {
				calls++
				if _, err := tx.ExecContext(t.Context(), `UPDATE seasons SET name = 'Written'`); err != nil {
					return err
				}
				return tt.fail
			})
			if !errors.Is(err, tt.want) || calls != tt.calls {
				t.Errorf("SeasonTx = %v after %d runs of fn, want %v after %d", err, calls, tt.want, tt.calls)
			}
			var written int
			if err := conn.QueryRow(`SELECT COUNT(*) FROM seasons WHERE name = 'Written'`).Scan(&written); err != nil || written != 0 {
				t.Errorf("%d seasons written (%v), want the failed transaction rolled back", written, err)
			}
		})
	}
}
