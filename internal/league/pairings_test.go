package league_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// The seeded rounds' stage ids, and teams beyond those admin_test.go names.
const (
	round1, round2, round3 int64 = 1, 2, 3
	semifinalStage         int64 = 6
	mkoi, acc, kono        int64 = 2, 4, 5
)

// Round 1 is JDG × MDP (series 1), MKOI × KONO (2), GEN × ACC (3); round 2
// JDG × KONO (4), MDP × ACC (5), MKOI × GEN (6); round 3 holds MDP × MKOI
// (9). In a single round robin every matchup is in some round, so any
// change of one round alone repeats one.
var swapped = []league.Pairing{
	{SeriesID: 1, TeamA: jdg, TeamB: kono}, {SeriesID: 2, TeamA: mkoi, TeamB: mdp}, {SeriesID: 3, TeamA: gen, TeamB: acc}}

// round1With is round 1 as seeded, with p replacing the series of its id.
func round1With(p ...league.Pairing) []league.Pairing {
	out := []league.Pairing{{SeriesID: 1, TeamA: jdg, TeamB: mdp}, {SeriesID: 2, TeamA: mkoi, TeamB: kono},
		{SeriesID: 3, TeamA: gen, TeamB: acc}}
	for _, q := range p {
		out[q.SeriesID-1] = q
	}
	return out
}

var pairingsAt = time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC)

// roundSides reads a stage's series as stored, in id order.
func roundSides(t *testing.T, conn *sql.DB, stage int64) []league.Pairing {
	t.Helper()
	rows, err := conn.Query(`SELECT id, team_a_id, team_b_id FROM series WHERE stage_id = ? ORDER BY id`, stage)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []league.Pairing
	for rows.Next() {
		var p league.Pairing
		if err := rows.Scan(&p.SeriesID, &p.TeamA, &p.TeamB); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func TestSetPairings(t *testing.T) {
	result := func(series int64) func(t *testing.T, conn *sql.DB) {
		return func(t *testing.T, conn *sql.DB) {
			run(t, conn, `UPDATE series SET score_a = 2, score_b = 0 WHERE id = ?`, series)
		}
	}
	tests := []struct {
		name    string
		setup   func(t *testing.T, conn *sql.DB)
		stage   int64 // default round 1
		round   []league.Pairing
		confirm bool
		wantErr error
		want    []league.Pairing // round 1 after; default as seeded
	}{
		{name: "swap confirmed", round: swapped, confirm: true, want: swapped},
		{name: "repeat without a confirm", round: swapped, wantErr: league.ErrRepeatedMatchup},
		{name: "team twice", confirm: true, wantErr: league.ErrInvalidPairings,
			round: round1With(league.Pairing{SeriesID: 1, TeamA: jdg, TeamB: kono})}, // KONO also in series 2
		{name: "team against itself", confirm: true, wantErr: league.ErrInvalidPairings,
			round: round1With(league.Pairing{SeriesID: 1, TeamA: jdg, TeamB: jdg})},
		{name: "unknown team", confirm: true, wantErr: league.ErrInvalidPairings,
			round: round1With(league.Pairing{SeriesID: 1, TeamA: jdg, TeamB: 99})},
		{name: "series of another round", confirm: true, wantErr: league.ErrInvalidPairings,
			round: []league.Pairing{{SeriesID: 4, TeamA: jdg, TeamB: kono}, swapped[1], swapped[2]}},
		{name: "series given twice", confirm: true, wantErr: league.ErrInvalidPairings,
			round: []league.Pairing{{SeriesID: 2, TeamA: jdg, TeamB: kono}, swapped[1], swapped[2]}},
		{name: "a series short", confirm: true, wantErr: league.ErrInvalidPairings, round: swapped[:2]},
		{name: "changed series has a result", round: swapped, confirm: true, wantErr: league.ErrHasResult,
			setup: result(2)},
		{name: "unchanged series has a result", round: swapped, confirm: true, setup: result(3), want: swapped},
		{name: "same teams in the other order change nothing",
			round: round1With(league.Pairing{SeriesID: 1, TeamA: mdp, TeamB: jdg})},
		{name: "playoff stage", stage: semifinalStage, wantErr: league.ErrNotARound,
			round: []league.Pairing{{SeriesID: 16, TeamA: jdg, TeamB: mdp}}},
		{name: "unknown stage", stage: 99, round: swapped, wantErr: league.ErrStageNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			presidents(t, conn)
			if tt.setup != nil {
				tt.setup(t, conn)
			}
			stage := round1
			if tt.stage != 0 {
				stage = tt.stage
			}
			err := league.SetPairings(t.Context(), conn, 1, stage, tt.round, tt.confirm, pairingsAt)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("SetPairings() = %v, want %v", err, tt.wantErr)
			}
			want := tt.want
			if want == nil {
				want = round1With()
			}
			if got := roundSides(t, conn, round1); !slices.Equal(got, want) {
				t.Errorf("round 1 = %v, want %v", got, want)
			}
		})
	}
}

// TestSetPairingsRepeats names each repeated matchup and the round holding
// it, so the admin can change that round too.
func TestSetPairingsRepeats(t *testing.T) {
	conn := seeded(t)
	err := league.SetPairings(t.Context(), conn, 1, round1, swapped, false, pairingsAt)
	var re *league.RepeatError
	if !errors.As(err, &re) {
		t.Fatalf("SetPairings() = %v, want a *RepeatError", err)
	}
	want := []league.Repeat{
		{SeriesID: 1, TeamA: jdg, TeamB: kono, StageID: round2, Round: 2, HeldBy: 4},
		{SeriesID: 2, TeamA: mkoi, TeamB: mdp, StageID: round3, Round: 3, HeldBy: 9},
	}
	if !slices.Equal(re.Repeats, want) {
		t.Errorf("repeats = %+v, want %+v", re.Repeats, want)
	}
}

// TestSwapRounds swaps rounds 1 and 2: the first change repeats round 2's
// matchups and needs the confirm; the second, round 1's old matchups, then
// repeats nothing.
func TestSwapRounds(t *testing.T) {
	conn := seeded(t)
	presidents(t, conn)
	ctx := t.Context()
	toRound1 := []league.Pairing{
		{SeriesID: 1, TeamA: jdg, TeamB: kono}, {SeriesID: 2, TeamA: mdp, TeamB: acc}, {SeriesID: 3, TeamA: mkoi, TeamB: gen}}
	toRound2 := []league.Pairing{
		{SeriesID: 4, TeamA: jdg, TeamB: mdp}, {SeriesID: 5, TeamA: mkoi, TeamB: kono}, {SeriesID: 6, TeamA: gen, TeamB: acc}}
	if err := league.SetPairings(ctx, conn, 1, round1, toRound1, false, pairingsAt); !errors.Is(err, league.ErrRepeatedMatchup) {
		t.Fatalf("round 1 without a confirm = %v, want ErrRepeatedMatchup", err)
	}
	if err := league.SetPairings(ctx, conn, 1, round1, toRound1, true, pairingsAt); err != nil {
		t.Fatalf("round 1 confirmed = %v", err)
	}
	if err := league.SetPairings(ctx, conn, 1, round2, toRound2, false, pairingsAt); err != nil {
		t.Fatalf("round 2 = %v, want no repeat left", err)
	}
	if got := roundSides(t, conn, round1); !slices.Equal(got, toRound1) {
		t.Errorf("round 1 = %v, want %v", got, toRound1)
	}
	if got := roundSides(t, conn, round2); !slices.Equal(got, toRound2) {
		t.Errorf("round 2 = %v, want %v", got, toRound2)
	}
}

// TestSetPairingsClears: a changed series loses its agreed time, its
// presidents' words, its championship games and its tournament codes, and
// each change is audited; an unchanged series keeps all of it.
func TestSetPairingsClears(t *testing.T) {
	conn := seeded(t)
	presidents(t, conn)
	ctx := t.Context()
	wednesday := time.Date(2026, 12, 9, 21, 0, 0, 0, brt)
	for _, id := range []int64{1, 3} {
		if err := league.SetSchedule(ctx, conn, id, wednesday); err != nil {
			t.Fatal(err)
		}
	}
	// JDG's president gives a time on series 1; GEN × ACC gets a word too.
	if _, err := league.Confirm(ctx, conn, 1, jdg, jdgMDP, league.ConfirmSchedule, wednesday.Add(time.Hour), 0, 0, pairingsAt); err != nil {
		t.Fatal(err)
	}
	run(t, conn, `INSERT INTO series_confirmations (series_id, team_id, kind, scheduled_at, user_id, created_at)
		VALUES (3, ?, 'schedule', '2026-12-10T00:00:00Z', 3, '')`, gen)
	// A game left on series 1 after its result was removed.
	run(t, conn, `INSERT INTO series_games (series_id, number, blue_team_id, winner_team_id, duration, played_at)
		VALUES (1, 1, ?, ?, 1800, '2026-12-09T23:00:00Z')`, jdg, jdg)
	// Tournament codes for game 1 of series 1, its lobby open to JDG and MDP
	// only, and of series 3.
	run(t, conn, `INSERT INTO tournament_codes (code, mode, tournament_id, series_id, game_number, created_by, created_at)
		VALUES ('BR-1', 'stub', 1, 1, 1, 1, ''), ('BR-3', 'stub', 1, 3, 1, 1, '')`)

	if err := league.SetPairings(ctx, conn, 1, round1, swapped, true, pairingsAt); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		series int64
		time   string
		words  int
	}{{1, "", 0}, {2, "", 0}, {3, "2026-12-10T00:00:00Z", 1}} {
		if _, _, _, _, _, scheduled := series(t, conn, tt.series); scheduled != tt.time {
			t.Errorf("series %d agreed time = %q, want %q", tt.series, scheduled, tt.time)
		}
		var words int
		if err := conn.QueryRow(`SELECT COUNT(*) FROM series_confirmations WHERE series_id = ?`, tt.series).Scan(&words); err != nil {
			t.Fatal(err)
		}
		if words != tt.words {
			t.Errorf("series %d has %d presidents' words, want %d", tt.series, words, tt.words)
		}
	}
	var games int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM series_games`).Scan(&games); err != nil || games != 0 {
		t.Errorf("%d championship games left (%v), want none", games, err)
	}
	var codes string
	if err := conn.QueryRow(`SELECT GROUP_CONCAT(code) FROM tournament_codes`).Scan(&codes); err != nil || codes != "BR-3" {
		t.Errorf("tournament codes left = %q (%v), want series 3's only", codes, err)
	}

	got := pairingsAudit(t, conn)
	want := []audited{
		{"series.pairings", "series:2", map[string]int64{"teamA": mkoi, "teamB": mdp, "previousA": mkoi, "previousB": kono}},
		{"series.pairings", "series:1", map[string]int64{"teamA": jdg, "teamB": kono, "previousA": jdg, "previousB": mdp}},
	}
	if !slices.EqualFunc(got, want, audited.equal) {
		t.Errorf("audit = %v, want %v", got, want)
	}
}

// audited is an audit entry of a pairings change.
type audited struct {
	action, subject string
	detail          map[string]int64
}

func (a audited) equal(b audited) bool {
	return a.action == b.action && a.subject == b.subject && maps.Equal(a.detail, b.detail)
}

// pairingsAudit returns the audit log, newest first.
func pairingsAudit(t *testing.T, conn *sql.DB) []audited {
	t.Helper()
	entries, err := league.AuditLog(t.Context(), conn, 50)
	if err != nil {
		t.Fatal(err)
	}
	var out []audited
	for _, e := range entries {
		a := audited{action: e.Action, subject: e.Subject}
		if err := json.Unmarshal(e.Detail, &a.detail); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

// TestRoundSize: a round has ⌊teams ÷ 2⌋ series. With an odd number of
// teams one has a bye; a team joining before the season starts takes a new
// series, and a series too many goes — unless it has a result or tavern
// bets.
func TestRoundSize(t *testing.T) {
	const newTeam int64 = 7
	// withoutMDP leaves the season with five teams: MDP and its series go,
	// as removing a team before any result does; JDG has a bye in round 1.
	withoutMDP := func(t *testing.T, conn *sql.DB) {
		run(t, conn, `DELETE FROM series WHERE ? IN (team_a_id, team_b_id)`, mdp)
		run(t, conn, `DELETE FROM teams WHERE id = ?`, mdp)
	}
	// extraSeries puts a fourth series in round 1, JDG × GEN, after the
	// season's 17.
	extraSeries := func(t *testing.T, conn *sql.DB) {
		run(t, conn, `INSERT INTO series (id, stage_id, team_a_id, team_b_id) VALUES (18, 1, ?, ?)`, jdg, gen)
	}
	tests := []struct {
		name    string
		setup   []func(t *testing.T, conn *sql.DB)
		round   []league.Pairing
		wantErr error
		want    []league.Pairing // round 1 after
		audit   []audited
	}{
		{
			name:  "a bye moves",
			setup: []func(*testing.T, *sql.DB){withoutMDP},
			round: []league.Pairing{{SeriesID: 2, TeamA: mkoi, TeamB: jdg}, {SeriesID: 3, TeamA: gen, TeamB: acc}},
			want:  []league.Pairing{{SeriesID: 2, TeamA: mkoi, TeamB: jdg}, {SeriesID: 3, TeamA: gen, TeamB: acc}},
			audit: []audited{{"series.pairings", "series:2",
				map[string]int64{"teamA": mkoi, "teamB": jdg, "previousA": mkoi, "previousB": kono}}},
		},
		{
			name:  "a series too many with five teams",
			setup: []func(*testing.T, *sql.DB){withoutMDP},
			round: []league.Pairing{{SeriesID: 2, TeamA: mkoi, TeamB: kono}, {SeriesID: 3, TeamA: gen, TeamB: acc},
				{TeamA: jdg, TeamB: newTeam}},
			wantErr: league.ErrInvalidPairings,
		},
		{
			name: "a sixth team joins: a new series",
			setup: []func(*testing.T, *sql.DB){withoutMDP, func(t *testing.T, conn *sql.DB) {
				run(t, conn, `INSERT INTO teams (id, season_id, tag, name, color) VALUES (?, 1, 'NEW', 'Newcomers', '#123456')`, newTeam)
			}},
			round: []league.Pairing{{SeriesID: 2, TeamA: mkoi, TeamB: kono}, {SeriesID: 3, TeamA: gen, TeamB: acc},
				{TeamA: jdg, TeamB: newTeam}},
			want: []league.Pairing{{SeriesID: 2, TeamA: mkoi, TeamB: kono}, {SeriesID: 3, TeamA: gen, TeamB: acc},
				{SeriesID: 18, TeamA: jdg, TeamB: newTeam}},
			audit: []audited{{"series.add", "series:18", map[string]int64{"teamA": jdg, "teamB": newTeam}}},
		},
		{
			name:  "a series too many goes",
			setup: []func(*testing.T, *sql.DB){extraSeries},
			round: round1With(),
			want:  round1With(),
			audit: []audited{{"series.remove", "series:18", map[string]int64{"teamA": jdg, "teamB": gen}}},
		},
		{
			name: "a series with a result stays",
			setup: []func(*testing.T, *sql.DB){extraSeries, func(t *testing.T, conn *sql.DB) {
				run(t, conn, `UPDATE series SET score_a = 2, score_b = 1 WHERE id = 18`)
			}},
			round:   round1With(),
			wantErr: league.ErrHasResult,
		},
		{
			name: "a series with tavern bets stays",
			setup: []func(*testing.T, *sql.DB){extraSeries, func(t *testing.T, conn *sql.DB) {
				run(t, conn, `INSERT INTO ledger (player_id, season_id, series_id, kind, amount, created_at)
					VALUES (1, 1, 18, 'stake', -30, '2026-12-08T12:00:00Z')`)
			}},
			round:   round1With(),
			wantErr: league.ErrHasBets,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			presidents(t, conn)
			for _, setup := range tt.setup {
				setup(t, conn)
			}
			before := roundSides(t, conn, round1)
			err := league.SetPairings(t.Context(), conn, 1, round1, tt.round, true, pairingsAt)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("SetPairings() = %v, want %v", err, tt.wantErr)
			}
			want := tt.want
			if err != nil {
				want = before
			}
			if got := roundSides(t, conn, round1); !slices.Equal(got, want) {
				t.Errorf("round 1 = %v, want %v", got, want)
			}
			if got := pairingsAudit(t, conn); !slices.EqualFunc(got, tt.audit, audited.equal) {
				t.Errorf("audit = %v, want %v", got, tt.audit)
			}
		})
	}
}
