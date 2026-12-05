package league_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// The seeded season's ids: teams in seed order (JDG, MKOI, GEN, ACC, KONO,
// MDP), series in calendar order.
const (
	jdg, gen, mdp int64 = 1, 3, 6
	jdgMDP        int64 = 1  // round 1's first series
	semifinal     int64 = 16 // after the 15 round series
	final         int64 = 17
)

var brt = func() *time.Location {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic(err)
	}
	return loc
}()

// seeded opens a fresh database with the 2026/27 season.
func seeded(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	seed, err := league.ReadSeedFile(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(t.Context(), conn, false); err != nil {
		t.Fatal(err)
	}
	return conn
}

func run(t *testing.T, conn *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := conn.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

// series reads a series row: its sides and result, -1 for NULL.
func series(t *testing.T, conn *sql.DB, id int64) (a, b int64, scoreA, scoreB int, walkover bool, scheduled string) {
	t.Helper()
	var sched sql.NullString
	if err := conn.QueryRowContext(t.Context(), `
		SELECT COALESCE(team_a_id, -1), COALESCE(team_b_id, -1), COALESCE(score_a, -1), COALESCE(score_b, -1),
		       walkover, scheduled_at
		FROM series WHERE id = ?`, id).Scan(&a, &b, &scoreA, &scoreB, &walkover, &sched); err != nil {
		t.Fatal(err)
	}
	return a, b, scoreA, scoreB, walkover, sched.String
}

func TestRecordResult(t *testing.T) {
	tests := []struct {
		name           string
		series         int64
		scoreA, scoreB int
		wantErr        error
	}{
		{"BO3 sweep", jdgMDP, 2, 0, nil},
		{"BO3 in three", jdgMDP, 2, 1, nil},
		{"BO3 won by B", jdgMDP, 1, 2, nil},
		{"BO3 swept by B", jdgMDP, 0, 2, nil},
		{"BO5 in five", semifinal, 3, 2, league.ErrSidesUndecided}, // valid score, sides not decided yet
		{"too many wins", jdgMDP, 3, 0, league.ErrInvalidScore},
		{"no winner", jdgMDP, 1, 1, league.ErrInvalidScore},
		{"both win", jdgMDP, 2, 2, league.ErrInvalidScore},
		{"unfinished", jdgMDP, 1, 0, league.ErrInvalidScore},
		{"negative", jdgMDP, 2, -1, league.ErrInvalidScore},
		{"nothing played", jdgMDP, 0, 0, league.ErrInvalidScore},
		{"unknown series", 99, 2, 0, league.ErrSeriesNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			err := league.RecordResult(t.Context(), conn, tt.series, tt.scoreA, tt.scoreB)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("RecordResult() = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			_, _, a, b, walkover, _ := series(t, conn, tt.series)
			if a != tt.scoreA || b != tt.scoreB || walkover {
				t.Errorf("stored %d-%d walkover %v, want %d-%d", a, b, walkover, tt.scoreA, tt.scoreB)
			}
		})
	}
}

func TestRecordWalkover(t *testing.T) {
	tests := []struct {
		name           string
		forfeit        int64
		scoreA, scoreB int
		wantErr        error
	}{
		{"A forfeits", jdg, 0, 2, nil},
		{"B forfeits", mdp, 2, 0, nil},
		{"team not in the series", gen, 0, 0, league.ErrNotInSeries},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			err := league.RecordWalkover(t.Context(), conn, jdgMDP, tt.forfeit)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("RecordWalkover() = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			_, _, a, b, walkover, _ := series(t, conn, jdgMDP)
			if a != tt.scoreA || b != tt.scoreB || !walkover {
				t.Errorf("stored %d-%d walkover %v, want %d-%d walkover", a, b, walkover, tt.scoreA, tt.scoreB)
			}
		})
	}
}

func TestSetSchedule(t *testing.T) {
	tests := []struct {
		name    string
		at      time.Time
		wantErr error
	}{
		{"weeknight", time.Date(2026, 12, 9, 21, 0, 0, 0, brt), nil},
		{"Monday's first minute", time.Date(2026, 12, 7, 0, 0, 0, 0, brt), nil},
		{"Sunday's last minute", time.Date(2026, 12, 13, 23, 59, 0, 0, brt), nil},
		{"the week before", time.Date(2026, 12, 6, 23, 59, 0, 0, brt), league.ErrOutsideWeek},
		{"the next Monday", time.Date(2026, 12, 14, 0, 0, 0, 0, brt), league.ErrOutsideWeek},
		{"cleared", time.Time{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			run(t, conn, `UPDATE series SET scheduled_at = '2026-12-08T23:00:00Z' WHERE id = ?`, jdgMDP)
			err := league.SetSchedule(t.Context(), conn, jdgMDP, tt.at)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("SetSchedule() = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			want := ""
			if !tt.at.IsZero() {
				want = tt.at.UTC().Format(time.RFC3339)
			}
			if _, _, _, _, _, got := series(t, conn, jdgMDP); got != want {
				t.Errorf("scheduled_at = %q, want %q", got, want)
			}
		})
	}
}

func TestRecordDoubleWalkover(t *testing.T) {
	tests := []struct {
		name    string
		series  int64
		closed  bool // the regular season, so the semifinal has sides
		wantErr error
	}{
		{"round series", jdgMDP, false, nil},
		{"semifinal: a playoff needs a winner", semifinal, true, league.ErrNeedsWinner},
		{"unknown series", 999, false, league.ErrSeriesNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			if tt.closed {
				closeRegularSeason(t, conn)
			}
			if err := league.RecordDoubleWalkover(t.Context(), conn, tt.series); !errors.Is(err, tt.wantErr) {
				t.Fatalf("RecordDoubleWalkover() = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if _, _, a, b, walkover, _ := series(t, conn, tt.series); a != 0 || b != 0 || !walkover {
				t.Errorf("stored %d-%d walkover %v, want a 0-0 walkover", a, b, walkover)
			}
		})
	}
}

// closeRegularSeason gives every round series a 2-0 for team A, so the
// bracket resolves.
func closeRegularSeason(t *testing.T, conn *sql.DB) {
	t.Helper()
	run(t, conn, `UPDATE series SET score_a = 2, score_b = 0
		WHERE stage_id IN (SELECT id FROM stages WHERE kind = 'round')`)
}

func TestPlayoffResultLocksSides(t *testing.T) {
	conn := seeded(t)
	ctx := t.Context()
	closeRegularSeason(t, conn)
	standings := func() []league.Standing {
		s, err := league.LoadCurrentSeason(ctx, conn)
		if err != nil {
			t.Fatal(err)
		}
		return league.Standings(s.Teams, s.Stages)
	}
	first, second, third := standings()[0].TeamID, standings()[1].TeamID, standings()[2].TeamID
	if err := league.RecordResult(ctx, conn, semifinal, 3, 1); err != nil {
		t.Fatal(err)
	}
	if a, b, _, _, _, _ := series(t, conn, semifinal); a != second || b != third {
		t.Fatalf("semifinal sides = %d, %d; want the 2nd and 3rd, %d and %d", a, b, second, third)
	}

	// A late correction reorders the table: the semifinal keeps its teams.
	run(t, conn, `UPDATE series SET score_a = 0, score_b = 2 WHERE stage_id IN (SELECT id FROM stages WHERE kind = 'round')`)
	if s := standings(); s[0].TeamID == first || s[1].TeamID == second && s[2].TeamID == third {
		t.Fatal("the correction did not move the 1st, 2nd and 3rd")
	}
	s, err := league.LoadCurrentSeason(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	league.ResolveBracket(s.Stages, league.Standings(s.Teams, s.Stages))
	if got := s.Stages[5].Series[0]; got.TeamA != second || got.TeamB != third || got.Winner() != second {
		t.Errorf("semifinal after the correction = %+v, want %d beating %d", got, second, third)
	}

	// The bracket stands: the final keeps the 1st it had, not the new one.
	if a, b, _, _, _, _ := series(t, conn, final); a != first || b != -1 {
		t.Errorf("final sides = %d, %d; want the 1st when the semifinal was played, %d, and the semifinal's winner to come", a, b, first)
	}

	// Clearing the result releases the sides to the bracket again, the
	// final's too: no playoff result is left.
	if err := league.ClearResult(ctx, conn, semifinal); err != nil {
		t.Fatal(err)
	}
	if a, b, scoreA, _, _, _ := series(t, conn, semifinal); a != -1 || b != -1 || scoreA != -1 {
		t.Errorf("semifinal after clearing = %d, %d, score %d; want no sides, no result", a, b, scoreA)
	}
	if a, _, _, _, _, _ := series(t, conn, final); a != -1 {
		t.Errorf("final side A after clearing the semifinal = %d, want none", a)
	}
	// A round series keeps its teams when cleared.
	if err := league.ClearResult(ctx, conn, jdgMDP); err != nil {
		t.Fatal(err)
	}
	if a, b, scoreA, _, _, _ := series(t, conn, jdgMDP); a != jdg || b != mdp || scoreA != -1 {
		t.Errorf("round series after clearing = %d, %d, score %d; want JDG, MDP, no result", a, b, scoreA)
	}
}

// TestPlayoffCorrections corrects and removes playoff results: the final's
// 1st stays the one locked by the first playoff result, and its other side
// is the semifinal's current winner until the final has its own result.
func TestPlayoffCorrections(t *testing.T) {
	type ranks struct{ first, second, third int64 }
	type step func(ctx context.Context, conn *sql.DB, r ranks) error
	result := func(id int64, scoreA, scoreB int) step {
		return func(ctx context.Context, conn *sql.DB, _ ranks) error {
			return league.RecordResult(ctx, conn, id, scoreA, scoreB)
		}
	}
	clearResult := func(id int64) step {
		return func(ctx context.Context, conn *sql.DB, _ ranks) error { return league.ClearResult(ctx, conn, id) }
	}
	// secondForfeits gives the semifinal to the 3rd by walkover.
	secondForfeits := func(ctx context.Context, conn *sql.DB, r ranks) error {
		return league.RecordWalkover(ctx, conn, semifinal, r.second)
	}
	// secondTopsTable is a late regular season correction: the 2nd wins
	// every series and is the new 1st.
	secondTopsTable := func(ctx context.Context, conn *sql.DB, r ranks) error {
		_, err := conn.ExecContext(ctx, `
			UPDATE series SET score_a = CASE WHEN team_a_id = ?1 THEN 2 ELSE 0 END,
				score_b = CASE WHEN team_a_id = ?1 THEN 0 ELSE 2 END
			WHERE ?1 IN (team_a_id, team_b_id) AND stage_id IN (SELECT id FROM stages WHERE kind = 'round')`, r.second)
		return err
	}
	tests := []struct {
		name               string
		steps              []step
		storedB, resolvedB string // the final's side B: "2nd", "3rd", or "" for none stored
	}{
		{"semifinal corrected to the other team", []step{result(semifinal, 3, 0), result(semifinal, 1, 3)}, "", "3rd"},
		{"semifinal corrected to a walkover", []step{result(semifinal, 3, 0), secondForfeits}, "", "3rd"},
		{
			"semifinal corrected after the final: the final keeps its teams",
			[]step{result(semifinal, 3, 0), result(final, 3, 0), result(semifinal, 1, 3)}, "2nd", "2nd",
		},
		{
			"final cleared, then the semifinal corrected",
			[]step{result(semifinal, 3, 0), result(final, 3, 0), clearResult(final), result(semifinal, 1, 3)}, "", "3rd",
		},
		{
			"final cleared after a late correction, then recorded again",
			[]step{result(semifinal, 3, 1), result(final, 3, 0), secondTopsTable, clearResult(final), result(final, 3, 2)},
			"2nd", "2nd",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			ctx := t.Context()
			closeRegularSeason(t, conn)
			s, err := league.LoadCurrentSeason(ctx, conn)
			if err != nil {
				t.Fatal(err)
			}
			table := league.Standings(s.Teams, s.Stages)
			r := ranks{table[0].TeamID, table[1].TeamID, table[2].TeamID}
			for i, step := range tt.steps {
				if err := step(ctx, conn, r); err != nil {
					t.Fatalf("step %d: %v", i+1, err)
				}
			}
			team := map[string]int64{"": -1, "2nd": r.second, "3rd": r.third}
			if a, b, _, _, _, _ := series(t, conn, final); a != r.first || b != team[tt.storedB] {
				t.Errorf("final stored sides = %d, %d; want %d, %d", a, b, r.first, team[tt.storedB])
			}
			if s, err = league.LoadCurrentSeason(ctx, conn); err != nil {
				t.Fatal(err)
			}
			league.ResolveBracket(s.Stages, league.Standings(s.Teams, s.Stages))
			if got := s.Stages[len(s.Stages)-1].Series[0]; got.TeamA != r.first || got.TeamB != team[tt.resolvedB] {
				t.Errorf("final resolved sides = %d, %d; want %d, %d", got.TeamA, got.TeamB, r.first, team[tt.resolvedB])
			}
		})
	}
}

// presidents links users 1 and 2 to JDG's and MDP's presidents, and user 3
// to a JDG player who is not president.
func presidents(t *testing.T, conn *sql.DB) {
	t.Helper()
	run(t, conn, `INSERT INTO users (id, discord_id, name, created_at, last_login_at) VALUES
		(1, '1', 'Sato', '', ''), (2, '2', 'Kyppe', '', ''), (3, '3', 'Gala', '', '')`)
	for user, nickname := range map[int64]string{1: "Sato", 2: "Kyppe", 3: "Gala"} {
		run(t, conn, `UPDATE players SET user_id = ? WHERE nickname = ?`, user, nickname)
	}
	run(t, conn, `UPDATE roster_entries SET is_president = 1
		WHERE player_id IN (SELECT id FROM players WHERE nickname IN ('Sato', 'Kyppe'))`)
}

func TestPresidentTeam(t *testing.T) {
	conn := seeded(t)
	presidents(t, conn)
	tests := []struct {
		user    int64
		want    int64
		wantErr error
	}{
		{1, jdg, nil},
		{2, mdp, nil},
		{3, 0, league.ErrNotPresident}, // on a team, not its president
		{4, 0, league.ErrNotPresident}, // no player
	}
	for _, tt := range tests {
		got, err := league.PresidentTeam(t.Context(), conn, tt.user)
		if got != tt.want || !errors.Is(err, tt.wantErr) {
			t.Errorf("PresidentTeam(%d) = %d, %v; want %d, %v", tt.user, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestConfirm(t *testing.T) {
	at := time.Date(2026, 12, 9, 21, 0, 0, 0, brt)
	other := at.Add(time.Hour)
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	type step struct {
		user, team     int64
		kind           league.ConfirmKind
		at             time.Time
		scoreA, scoreB int
		official       bool
		wantErr        error
	}
	tests := []struct {
		name          string
		steps         []step
		wantScheduled string // after the steps
		wantScore     int    // A's stored score, -1: none
		wantOpen      int    // confirmations left
	}{
		{
			name: "both agree on a time",
			steps: []step{
				{user: 1, team: jdg, kind: league.ConfirmSchedule, at: at},
				{user: 2, team: mdp, kind: league.ConfirmSchedule, at: at, official: true},
			},
			wantScheduled: at.UTC().Format(time.RFC3339), wantScore: -1,
		},
		{
			name: "times differ: an admin decides",
			steps: []step{
				{user: 1, team: jdg, kind: league.ConfirmSchedule, at: at},
				{user: 2, team: mdp, kind: league.ConfirmSchedule, at: other},
			},
			wantScore: -1, wantOpen: 2,
		},
		{
			name: "a president changes their word to match",
			steps: []step{
				{user: 1, team: jdg, kind: league.ConfirmSchedule, at: other},
				{user: 2, team: mdp, kind: league.ConfirmSchedule, at: at},
				{user: 1, team: jdg, kind: league.ConfirmSchedule, at: at, official: true},
			},
			wantScheduled: at.UTC().Format(time.RFC3339), wantScore: -1,
		},
		{
			name: "both agree on the result",
			steps: []step{
				{user: 2, team: mdp, kind: league.ConfirmResult, scoreA: 2, scoreB: 1},
				{user: 1, team: jdg, kind: league.ConfirmResult, scoreA: 2, scoreB: 1, official: true},
				{user: 1, team: jdg, kind: league.ConfirmResult, scoreA: 2, scoreB: 0, wantErr: league.ErrResultRecorded},
			},
			wantScore: 2,
		},
		{
			name: "one president's word waits",
			steps: []step{
				{user: 1, team: jdg, kind: league.ConfirmResult, scoreA: 0, scoreB: 2},
			},
			wantScore: -1, wantOpen: 1,
		},
		{
			name: "refusals",
			steps: []step{
				{user: 1, team: jdg, kind: league.ConfirmResult, scoreA: 1, scoreB: 1, wantErr: league.ErrInvalidScore},
				{user: 1, team: jdg, kind: league.ConfirmSchedule, at: at.AddDate(0, 0, 7), wantErr: league.ErrOutsideWeek},
				{user: 3, team: gen, kind: league.ConfirmSchedule, at: at, wantErr: league.ErrNotInSeries},
			},
			wantScore: -1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			presidents(t, conn)
			for i, s := range tt.steps {
				official, err := league.Confirm(t.Context(), conn, s.user, s.team, jdgMDP, s.kind, s.at, s.scoreA, s.scoreB, now)
				if official != s.official || !errors.Is(err, s.wantErr) {
					t.Fatalf("step %d: Confirm() = %v, %v; want %v, %v", i, official, err, s.official, s.wantErr)
				}
			}
			_, _, scoreA, _, _, scheduled := series(t, conn, jdgMDP)
			if scheduled != tt.wantScheduled || scoreA != tt.wantScore {
				t.Errorf("series scheduled %q, score A %d; want %q, %d", scheduled, scoreA, tt.wantScheduled, tt.wantScore)
			}
			open, err := league.Confirmations(t.Context(), conn)
			if err != nil {
				t.Fatal(err)
			}
			if len(open) != tt.wantOpen {
				t.Errorf("%d confirmations open, want %d: %+v", len(open), tt.wantOpen, open)
			}
			mine, err := league.TeamConfirmations(t.Context(), conn, mdp)
			if err != nil {
				t.Fatal(err)
			}
			if len(mine) != len(open) {
				t.Errorf("MDP sees %d confirmations on its series, want all %d", len(mine), len(open))
			}
		})
	}
}

// TestTeamConfirmationsPlayoff: an unplayed playoff series stores no sides,
// yet each side sees the other's word on it.
func TestTeamConfirmationsPlayoff(t *testing.T) {
	conn := seeded(t)
	presidents(t, conn)
	ctx := t.Context()
	closeRegularSeason(t, conn)
	s, err := league.LoadCurrentSeason(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	league.ResolveBracket(s.Stages, league.Standings(s.Teams, s.Stages))
	var semi league.Series
	var week time.Time
	for _, st := range s.Stages {
		for _, se := range st.Series {
			if se.ID == semifinal {
				semi, week = se, st.StartsOn
			}
		}
	}
	if semi.TeamA == 0 || semi.TeamB == 0 {
		t.Fatalf("semifinal sides undecided: %+v", semi)
	}
	at := week.AddDate(0, 0, 2).Add(21 * time.Hour) // Wednesday 21:00
	now := week.Add(12 * time.Hour)
	if _, err := league.Confirm(ctx, conn, 1, semi.TeamA, semifinal, league.ConfirmSchedule, at, 0, 0, now); err != nil {
		t.Fatal(err)
	}
	for _, team := range s.Teams {
		got, err := league.TeamConfirmations(ctx, conn, team.ID)
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		if team.ID == semi.TeamA || team.ID == semi.TeamB {
			want = 1
		}
		if len(got) != want {
			t.Errorf("team %d sees %d confirmations, want %d: %+v", team.ID, len(got), want, got)
		}
	}
}

// TestAdminClearsConfirmations: a decision settles the presidents' words —
// the admin's time those on the time, any result all of them.
func TestAdminClearsConfirmations(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	at := time.Date(2026, 12, 9, 21, 0, 0, 0, brt)
	type word struct {
		user, team     int64
		kind           league.ConfirmKind
		at             time.Time
		scoreA, scoreB int
	}
	timeDispute := []word{{1, jdg, league.ConfirmSchedule, at, 0, 0}, {2, mdp, league.ConfirmSchedule, at.Add(time.Hour), 0, 0}}
	resultDispute := []word{{1, jdg, league.ConfirmResult, time.Time{}, 2, 1}, {2, mdp, league.ConfirmResult, time.Time{}, 1, 2}}
	tests := []struct {
		name   string
		words  []word
		decide func(ctx context.Context, conn *sql.DB) error
		want   []league.ConfirmKind // the kinds left, in order
	}{
		{
			name:   "the admin's time",
			words:  append(timeDispute, resultDispute...),
			decide: func(ctx context.Context, conn *sql.DB) error { return league.SetSchedule(ctx, conn, jdgMDP, at) },
			want:   []league.ConfirmKind{league.ConfirmResult, league.ConfirmResult},
		},
		{
			name:   "the admin's result",
			words:  append(timeDispute, resultDispute...),
			decide: func(ctx context.Context, conn *sql.DB) error { return league.RecordResult(ctx, conn, jdgMDP, 2, 1) },
		},
		{
			name:   "a walkover",
			words:  timeDispute,
			decide: func(ctx context.Context, conn *sql.DB) error { return league.RecordWalkover(ctx, conn, jdgMDP, mdp) },
		},
		{
			name:  "the presidents' result",
			words: timeDispute,
			decide: func(ctx context.Context, conn *sql.DB) error {
				for _, team := range []int64{jdg, mdp} {
					if _, err := league.Confirm(ctx, conn, 1, team, jdgMDP, league.ConfirmResult, time.Time{}, 2, 0, now); err != nil {
						return err
					}
				}
				return nil
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			presidents(t, conn)
			ctx := t.Context()
			for _, w := range tt.words {
				if _, err := league.Confirm(ctx, conn, w.user, w.team, jdgMDP, w.kind, w.at, w.scoreA, w.scoreB, now); err != nil {
					t.Fatal(err)
				}
			}
			if err := tt.decide(ctx, conn); err != nil {
				t.Fatal(err)
			}
			open, err := league.Confirmations(ctx, conn)
			if err != nil {
				t.Fatal(err)
			}
			var kinds []league.ConfirmKind
			for _, c := range open {
				kinds = append(kinds, c.Kind)
			}
			if !slices.Equal(kinds, tt.want) {
				t.Errorf("confirmations left: %+v, want kinds %v", open, tt.want)
			}
		})
	}
}

func TestCompetitionRunning(t *testing.T) {
	conn := seeded(t)
	s, err := league.LoadCurrentSeason(t.Context(), conn)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"before the first Monday", time.Date(2026, 12, 6, 23, 59, 0, 0, brt), false},
		{"the first Monday", time.Date(2026, 12, 7, 0, 0, 0, 0, brt), true},
		{"during the break", time.Date(2026, 12, 25, 12, 0, 0, 0, brt), true},
		{"the final's Sunday", time.Date(2027, 2, 7, 23, 59, 0, 0, brt), true},
		{"after the final's week", time.Date(2027, 2, 8, 0, 0, 0, 0, brt), false},
	}
	for _, tt := range tests {
		if got := s.CompetitionRunning(tt.now); got != tt.want {
			t.Errorf("%s: CompetitionRunning() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestAuditLog(t *testing.T) {
	conn := seeded(t)
	presidents(t, conn)
	ctx := t.Context()
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	if err := league.Audit(ctx, conn, 1, "series.result", "series:1", map[string]int{"scoreA": 2}, at); err != nil {
		t.Fatal(err)
	}
	if err := league.Audit(ctx, conn, 2, "series.clear", "series:1", nil, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	entries, err := league.AuditLog(ctx, conn, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Action != "series.clear" || entries[1].User.Name != "Sato" {
		t.Fatalf("AuditLog() = %+v, want the clear by Kyppe, then the result by Sato", entries)
	}
	var detail map[string]int
	if err := json.Unmarshal(entries[1].Detail, &detail); err != nil || detail["scoreA"] != 2 {
		t.Errorf("detail = %s, want the score written", entries[1].Detail)
	}
	if entries[1].CreatedAt != "2026-12-08T12:00:00Z" {
		t.Errorf("createdAt = %s", entries[1].CreatedAt)
	}
}
