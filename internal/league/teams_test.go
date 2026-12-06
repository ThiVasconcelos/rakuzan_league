package league_test

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// The season's first stage starts Monday 2026-12-07 in São Paulo.
var (
	beforeStart = time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC)
	afterStart  = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
)

func TestValidName(t *testing.T) {
	tests := []struct {
		in, want string // want empty: rejected
	}{
		{"Pitbull", "Pitbull"},
		{"  Cenoura Milanesa ", "Cenoura Milanesa"},
		{"Bulhões", "Bulhões"},
		{"ナルト", "ナルト"},
		{"x", "x"},
		{"", ""},
		{"   ", ""},
		{"tab\tinside", ""},
		{"line\nbreak", ""},
		{"\xff\xfe", ""},
		{strings.Repeat("a", 25), ""},
	}
	for _, tt := range tests {
		got, ok := league.ValidName(tt.in, 1, 24)
		if ok != (tt.want != "") || got != tt.want {
			t.Errorf("ValidName(%q) = %q, %v; want %q", tt.in, got, ok, tt.want)
		}
	}
}

func TestTeamInputValidate(t *testing.T) {
	tests := []struct {
		name    string
		in      league.TeamInput
		want    league.TeamInput
		wantErr error
	}{
		{name: "as given", in: league.TeamInput{Tag: "NOVA", Name: "Nova", Color: "#1fa97a"},
			want: league.TeamInput{Tag: "NOVA", Name: "Nova", Color: "#1fa97a"}},
		{name: "normalized", in: league.TeamInput{Tag: " nv2 ", Name: "  Nova Era ", Color: " #1FA97A "},
			want: league.TeamInput{Tag: "NV2", Name: "Nova Era", Color: "#1fa97a"}},
		{name: "two characters", in: league.TeamInput{Tag: "NV", Name: "Nv", Color: "#1fa97a"},
			want: league.TeamInput{Tag: "NV", Name: "Nv", Color: "#1fa97a"}},
		{name: "five characters", in: league.TeamInput{Tag: "NOVAS", Name: "Novas", Color: "#1fa97a"},
			want: league.TeamInput{Tag: "NOVAS", Name: "Novas", Color: "#1fa97a"}},
		{name: "digits", in: league.TeamInput{Tag: "2026", Name: "Vinte e seis", Color: "#e0b400"},
			want: league.TeamInput{Tag: "2026", Name: "Vinte e seis", Color: "#e0b400"}},
		{name: "accented name", in: league.TeamInput{Tag: "GEN", Name: "Geralmente é Noob", Color: "#1fa97a"},
			want: league.TeamInput{Tag: "GEN", Name: "Geralmente é Noob", Color: "#1fa97a"}},
		{name: "tag too short", in: league.TeamInput{Tag: "N", Name: "Nova", Color: "#1fa97a"}, wantErr: league.ErrInvalidTag},
		{name: "tag too long", in: league.TeamInput{Tag: "NOVAXX", Name: "Nova", Color: "#1fa97a"}, wantErr: league.ErrInvalidTag},
		{name: "tag with a space", in: league.TeamInput{Tag: "NO VA", Name: "Nova", Color: "#1fa97a"}, wantErr: league.ErrInvalidTag},
		{name: "tag with an accent", in: league.TeamInput{Tag: "NOVÁ", Name: "Nova", Color: "#1fa97a"}, wantErr: league.ErrInvalidTag},
		{name: "tag with a symbol", in: league.TeamInput{Tag: "NO-V", Name: "Nova", Color: "#1fa97a"}, wantErr: league.ErrInvalidTag},
		{name: "name too short", in: league.TeamInput{Tag: "NOVA", Name: " N ", Color: "#1fa97a"}, wantErr: league.ErrInvalidTeamName},
		{name: "name too long", in: league.TeamInput{Tag: "NOVA", Name: strings.Repeat("n", 33), Color: "#1fa97a"}, wantErr: league.ErrInvalidTeamName},
		{name: "color unreadable", in: league.TeamInput{Tag: "NOVA", Name: "Nova", Color: "#777777"}, wantErr: league.ErrInvalidColor},
		{name: "color lost on the page", in: league.TeamInput{Tag: "NOVA", Name: "Nova", Color: "#111111"}, wantErr: league.ErrInvalidColor},
		{name: "color malformed", in: league.TeamInput{Tag: "NOVA", Name: "Nova", Color: "1fa97a"}, wantErr: league.ErrInvalidColor},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.in.Validate()
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Errorf("Validate() = %+v, %v; want %+v, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

// freeAgent puts a new player on the season's free agent board with status.
func freeAgent(t *testing.T, conn *sql.DB, nickname, status string) int64 {
	t.Helper()
	var id int64
	if err := conn.QueryRow(`INSERT INTO players (nickname) VALUES (?) RETURNING id`, nickname).Scan(&id); err != nil {
		t.Fatal(err)
	}
	run(t, conn, `INSERT INTO free_agents (season_id, player_id, status, created_at) VALUES (1, ?, ?, '')`, id, status)
	return id
}

// audits counts the season's audit entries of action.
func audits(t *testing.T, conn *sql.DB, action string) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action = ?`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateTeam(t *testing.T) {
	nova := league.TeamInput{Tag: "NOVA", Name: "Nova", Color: "#1fa97a"}
	tests := []struct {
		name       string
		in         league.TeamInput
		freeAgents []string // nicknames put on the board first, status approved unless "pending:"
		picks      string   // their positions, comma-separated; default top, jungle, …
		now        time.Time
		wantErr    error
	}{
		{name: "before the season, with free agents", in: nova, freeAgents: []string{"Zed", "Yone"}, now: beforeStart},
		{name: "once the season started", in: nova, now: afterStart, wantErr: league.ErrSeasonStarted},
		{name: "tag taken, in another case", in: league.TeamInput{Tag: "jdg", Name: "Já Deu", Color: "#1fa97a"},
			now: beforeStart, wantErr: league.ErrTagTaken},
		{name: "invalid color", in: league.TeamInput{Tag: "NOVA", Name: "Nova", Color: "#777777"},
			now: beforeStart, wantErr: league.ErrInvalidColor},
		{name: "a pending free agent", in: nova, freeAgents: []string{"pending:Zed"}, now: beforeStart,
			wantErr: league.ErrNotFreeAgent},
		{name: "two free agents on top", in: nova, freeAgents: []string{"Zed", "Yone"}, picks: "top,top", now: beforeStart,
			wantErr: league.ErrDuplicatePosition},
		{name: "an unknown position", in: nova, freeAgents: []string{"Zed"}, picks: "coach", now: beforeStart,
			wantErr: league.ErrInvalidPosition},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			presidents(t, conn)
			var (
				players []int64
				picks   []league.FreeAgentPick
			)
			for i, nickname := range tt.freeAgents {
				status := "approved"
				if rest, ok := strings.CutPrefix(nickname, "pending:"); ok {
					nickname, status = rest, "pending"
				}
				id := freeAgent(t, conn, nickname, status)
				position := league.Positions[i]
				if tt.picks != "" {
					position = league.Position(strings.Split(tt.picks, ",")[i])
				}
				players = append(players, id)
				picks = append(picks, league.FreeAgentPick{PlayerID: id, Position: position})
			}
			id, err := league.CreateTeam(t.Context(), conn, 1, tt.in, picks, 7, tt.now)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("CreateTeam() = %v, want %v", err, tt.wantErr)
			}
			season, err := league.LoadCurrentSeason(t.Context(), conn)
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantErr != nil {
				if len(season.Teams) != 6 || audits(t, conn, "team.create") != 0 {
					t.Errorf("a refused creation left %d teams and %d audit entries", len(season.Teams), audits(t, conn, "team.create"))
				}
				return
			}
			i := slices.IndexFunc(season.Teams, func(team league.Team) bool { return team.ID == id })
			if i < 0 {
				t.Fatalf("team %d not in the season", id)
			}
			team := season.Teams[i]
			if team.Tag != "NOVA" || team.Name != "Nova" || team.Color != "#1fa97a" || team.Withdrawn {
				t.Errorf("team = %+v", team)
			}
			var got []int64
			for _, r := range team.Roster {
				got = append(got, r.PlayerID)
				if want := picks[slices.Index(players, r.PlayerID)].Position; r.Position != want {
					t.Errorf("player %d's position = %q, want %q", r.PlayerID, r.Position, want)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, players) {
				t.Errorf("roster = %v, want %v", got, players)
			}
			var signed int
			if err := conn.QueryRow(`SELECT COUNT(*) FROM free_agents WHERE status = 'signed'`).Scan(&signed); err != nil {
				t.Fatal(err)
			}
			if signed != len(players) {
				t.Errorf("%d free agents signed, want %d", signed, len(players))
			}
			if n := audits(t, conn, "team.create"); n != 1 {
				t.Errorf("%d team.create audit entries, want 1", n)
			}
			if n := audits(t, conn, "roster.add"); n != len(players) {
				t.Errorf("%d roster.add audit entries, want %d", n, len(players))
			}
		})
	}
}

func TestUpdateTeam(t *testing.T) {
	tests := []struct {
		name    string
		team    int64
		in      league.TeamInput
		now     time.Time
		setup   func(t *testing.T, conn *sql.DB)
		wantErr error
	}{
		{name: "name and color during the season", team: kono, in: league.TeamInput{Tag: "KONO", Name: "Kono Dio Da", Color: "#e0b400"}, now: afterStart},
		{name: "tag before the season", team: kono, in: league.TeamInput{Tag: "KND", Name: "Kono", Color: "#1fa97a"}, now: beforeStart},
		{name: "tag during the season", team: kono, in: league.TeamInput{Tag: "KND", Name: "Kono", Color: "#1fa97a"}, now: afterStart,
			wantErr: league.ErrSeasonStarted},
		{name: "tag of another team", team: kono, in: league.TeamInput{Tag: "jdg", Name: "Kono", Color: "#1fa97a"}, now: beforeStart,
			wantErr: league.ErrTagTaken},
		{name: "unknown team", team: 99, in: league.TeamInput{Tag: "KONO", Name: "Kono", Color: "#1fa97a"}, now: beforeStart,
			wantErr: league.ErrTeamNotFound},
		{name: "withdrawn team", team: kono, in: league.TeamInput{Tag: "KONO", Name: "Kono", Color: "#1fa97a"}, now: afterStart,
			setup: func(t *testing.T, conn *sql.DB) {
				run(t, conn, `UPDATE teams SET withdrawn_at = '' WHERE id = ?`, kono)
			},
			wantErr: league.ErrTeamWithdrawn},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			presidents(t, conn)
			if tt.setup != nil {
				tt.setup(t, conn)
			}
			err := league.UpdateTeam(t.Context(), conn, 1, tt.team, tt.in, tt.now)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdateTeam() = %v, want %v", err, tt.wantErr)
			}
			var tag, name, color string
			if err := conn.QueryRow(`SELECT tag, name, color FROM teams WHERE id = ?`, kono).Scan(&tag, &name, &color); err != nil {
				t.Fatal(err)
			}
			want := league.TeamInput{Tag: "KONO", Name: "Kono", Color: "#1fa97a"}
			if tt.wantErr == nil {
				want = tt.in
			}
			if got := (league.TeamInput{Tag: tag, Name: name, Color: color}); got != want {
				t.Errorf("KONO = %+v, want %+v", got, want)
			}
			if n := audits(t, conn, "team.edit"); (n == 1) != (tt.wantErr == nil) {
				t.Errorf("%d team.edit audit entries", n)
			}
		})
	}
}

// roster returns a team's roster, by player id.
func roster(t *testing.T, conn *sql.DB, team int64) []int64 {
	t.Helper()
	rows, err := conn.Query(`SELECT player_id FROM roster_entries WHERE team_id = ? ORDER BY player_id`, team)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

// dispose gives every player the same disposition.
func dispose(d league.Disposition, players []int64) map[int64]league.Disposition {
	out := map[int64]league.Disposition{}
	for _, p := range players {
		out[p] = d
	}
	return out
}

func TestRemoveTeam(t *testing.T) {
	// KONO plays series 2 (round 1, against MKOI), 4 (round 2, against JDG),
	// 8 (round 3), 12 (round 4) and 13 (round 5).
	tests := []struct {
		name         string
		setup        func(t *testing.T, conn *sql.DB)
		team         int64
		dispositions func(players []int64) map[int64]league.Disposition
		want         league.Removal
		wantErr      error
	}{
		{
			name: "no result yet: the team and its series go",
			team: kono,
			dispositions: func(players []int64) map[int64]league.Disposition {
				d := dispose(league.DispositionRemove, players)
				d[players[0]] = league.DispositionFreeAgent
				return d
			},
			want: league.Removal{Series: 5},
		},
		{
			name: "a result: the team withdraws, its other series are walkovers",
			setup: func(t *testing.T, conn *sql.DB) {
				run(t, conn, `UPDATE series SET score_a = 1, score_b = 2 WHERE id = 2`)
				// A signing KONO's president proposed waits for an admin.
				run(t, conn, `INSERT INTO signings (season_id, player_id, team_id, user_id, status, created_at) VALUES (1, ?, ?, 1, 'pending', '')`,
					freeAgent(t, conn, "Zed", "approved"), kono)
			},
			team: kono,
			dispositions: func(players []int64) map[int64]league.Disposition {
				return dispose(league.DispositionFreeAgent, players)
			},
			want: league.Removal{Withdrawn: true, Series: 4},
		},
		{
			name: "tavern bets on a series: a withdrawal too",
			setup: func(t *testing.T, conn *sql.DB) {
				run(t, conn, `INSERT INTO ledger (player_id, season_id, series_id, kind, amount, created_at)
					VALUES ((SELECT id FROM players WHERE nickname = 'Sato'), 1, 4, 'stake', -10, '')`)
			},
			team:         kono,
			dispositions: func(players []int64) map[int64]league.Disposition { return dispose(league.DispositionRemove, players) },
			want:         league.Removal{Withdrawn: true, Series: 5},
		},
		{
			name: "a player without a disposition",
			team: kono,
			dispositions: func(players []int64) map[int64]league.Disposition {
				return dispose(league.DispositionRemove, players[1:])
			},
			wantErr: league.ErrInvalidDisposition,
		},
		{
			name: "an unknown disposition",
			team: kono,
			dispositions: func(players []int64) map[int64]league.Disposition {
				d := dispose(league.DispositionRemove, players)
				d[players[0]] = "bench"
				return d
			},
			wantErr: league.ErrInvalidDisposition,
		},
		{
			name: "a player of another team",
			team: kono,
			dispositions: func(players []int64) map[int64]league.Disposition {
				return dispose(league.DispositionRemove, append(players[1:], 1))
			},
			wantErr: league.ErrInvalidDisposition,
		},
		{
			name:         "unknown team",
			team:         99,
			dispositions: func([]int64) map[int64]league.Disposition { return nil },
			wantErr:      league.ErrTeamNotFound,
		},
		{
			name: "already withdrawn",
			setup: func(t *testing.T, conn *sql.DB) {
				run(t, conn, `UPDATE teams SET withdrawn_at = '' WHERE id = ?`, kono)
			},
			team:         kono,
			dispositions: func(players []int64) map[int64]league.Disposition { return dispose(league.DispositionRemove, players) },
			wantErr:      league.ErrTeamWithdrawn,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			presidents(t, conn)
			if tt.setup != nil {
				tt.setup(t, conn)
			}
			players := roster(t, conn, kono)
			dispositions := tt.dispositions(players)
			got, err := league.RemoveTeam(t.Context(), conn, 1, tt.team, dispositions, afterStart)
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Fatalf("RemoveTeam() = %+v, %v; want %+v, %v", got, err, tt.want, tt.wantErr)
			}
			season, err := league.LoadCurrentSeason(t.Context(), conn)
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantErr != nil {
				if n := audits(t, conn, "roster.remove") + audits(t, conn, "roster.release"); n != 0 {
					t.Errorf("a refused removal audited %d player changes", n)
				}
				if got := roster(t, conn, kono); !slices.Equal(got, players) {
					t.Errorf("KONO's roster = %v after a refusal, want %v", got, players)
				}
				return
			}
			if left := roster(t, conn, kono); len(left) != 0 {
				t.Errorf("KONO still has players %v", left)
			}
			var pending int
			if err := conn.QueryRow(`SELECT COUNT(*) FROM signings WHERE team_id = ? AND status = 'pending'`, kono).Scan(&pending); err != nil {
				t.Fatal(err)
			}
			if pending != 0 {
				t.Errorf("%d signings still pending for KONO", pending)
			}
			for player, d := range dispositions {
				var status sql.NullString
				if err := conn.QueryRow(`SELECT status FROM free_agents WHERE season_id = 1 AND player_id = ?`, player).Scan(&status); err != nil && !errors.Is(err, sql.ErrNoRows) {
					t.Fatal(err)
				}
				if onBoard := status.Valid && status.String == "approved"; onBoard != (d == league.DispositionFreeAgent) {
					t.Errorf("player %d: on the board = %v after %q", player, onBoard, d)
				}
			}
			i := slices.IndexFunc(season.Teams, func(team league.Team) bool { return team.ID == kono })
			closed, total := league.RegularSeasonProgress(season.Stages)
			if !tt.want.Withdrawn {
				if i >= 0 {
					t.Error("KONO is still in the season")
				}
				if total != 10 || closed != 0 {
					t.Errorf("%d of %d regular season series left, want 0 of 10", closed, total)
				}
				// Round 1 holds JDG × MDP and GEN × ACC: MKOI has the bye.
				if n := len(season.Stages[0].Series); n != 2 {
					t.Errorf("round 1 has %d series, want 2", n)
				}
				if n := audits(t, conn, "series.remove"); n != 5 {
					t.Errorf("%d series.remove audit entries, want 5", n)
				}
				if n := audits(t, conn, "team.remove"); n != 1 {
					t.Errorf("%d team.remove audit entries, want 1", n)
				}
				return
			}
			if i < 0 || !season.Teams[i].Withdrawn {
				t.Fatal("KONO is not a withdrawn team of the season")
			}
			if _, err := league.SeasonTeam(t.Context(), conn, kono); !errors.Is(err, league.ErrTeamWithdrawn) {
				t.Errorf("SeasonTeam(KONO) = %v, want ErrTeamWithdrawn: no roster write takes a withdrawn team", err)
			}
			if total != 15 || closed != 5 {
				t.Errorf("%d of %d regular season series closed, want 5 of 15", closed, total)
			}
			standings := league.Standings(season.Teams, season.Stages)
			for _, st := range season.Stages {
				for _, s := range st.Series {
					if s.TeamA != kono && s.TeamB != kono {
						continue
					}
					switch {
					case s.ID == 2 && tt.setup != nil && !s.Result.Walkover: // the played result stands
					case s.Result == nil || !s.Result.Walkover || s.Winner() == kono || s.Winner() == 0:
						t.Errorf("series %d = %+v, want a walkover win for the opponent", s.ID, s.Result)
					}
				}
			}
			last := standings[len(standings)-1]
			if last.TeamID != kono || !last.Withdrawn || last.Qualification() != league.Withdrawn || last.Lost < 4 {
				t.Errorf("KONO's standing = %+v, want last, withdrawn, with its losses", last)
			}
			if n := audits(t, conn, "series.result"); n != tt.want.Series {
				t.Errorf("%d series.result audit entries, want %d", n, tt.want.Series)
			}
			if n := audits(t, conn, "team.withdraw"); n != 1 {
				t.Errorf("%d team.withdraw audit entries, want 1", n)
			}
			// The opponents stay in the pairing of a round KONO's walkover
			// is in: round 1 keeps MKOI × KONO and takes JDG × ACC, GEN × MDP.
			repaired := []league.Pairing{{SeriesID: 1, TeamA: jdg, TeamB: acc}, {SeriesID: 2, TeamA: mkoi, TeamB: kono},
				{SeriesID: 3, TeamA: gen, TeamB: mdp}}
			if err := league.SetPairings(t.Context(), conn, 1, round1, repaired, true, afterStart); err != nil {
				t.Errorf("re-pairing round 1 around the walkover = %v", err)
			}
			if err := league.SetPairings(t.Context(), conn, 1, round1, repaired[:1], true, afterStart); !errors.Is(err, league.ErrInvalidPairings) {
				t.Errorf("round 1 without MKOI × KONO = %v, want ErrInvalidPairings", err)
			}
		})
	}
}

// TestRemoveTeamPlayoffs removes a team once the regular season is closed:
// the bracket says which playoff series are its, and a side still undecided
// gets no walkover.
func TestRemoveTeamPlayoffs(t *testing.T) {
	tests := []struct {
		name          string
		semifinalDone bool   // the 2nd beat the 3rd 3-1 first
		team          string // the rank removed
		wantSeries    int
		semi, final   [2]string // the sides after, by rank before the removal; "" for none
		walkover      string    // the series written as the team's walkover: "semifinal", "final" or ""
	}{
		{"the 1st after the semifinal: the final is the winner's walkover", true, "1st", 1,
			[2]string{"2nd", "3rd"}, [2]string{"1st", "2nd"}, "final"},
		{"the semifinal winner before the final: the final is the 1st's walkover", true, "2nd", 1,
			[2]string{"2nd", "3rd"}, [2]string{"1st", "2nd"}, "final"},
		{"the 2nd before the semifinal: the semifinal is the 3rd's walkover", false, "2nd", 1,
			[2]string{"2nd", "3rd"}, [2]string{"1st", "3rd"}, "semifinal"},
		{"the 1st before the semifinal: the bracket moves down", false, "1st", 0,
			[2]string{"3rd", "4th"}, [2]string{"2nd", ""}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			presidents(t, conn)
			closeRegularSeason(t, conn)
			ctx := t.Context()
			season, err := league.LoadCurrentSeason(ctx, conn)
			if err != nil {
				t.Fatal(err)
			}
			rank := map[string]int64{}
			for i, s := range league.Standings(season.Teams, season.Stages) {
				rank[[]string{"1st", "2nd", "3rd", "4th", "5th", "6th"}[i]] = s.TeamID
			}
			if tt.semifinalDone {
				if err := league.RecordResult(ctx, conn, semifinal, 3, 1); err != nil {
					t.Fatal(err)
				}
			}
			team := rank[tt.team]
			got, err := league.RemoveTeam(ctx, conn, 1, team, dispose(league.DispositionRemove, roster(t, conn, team)), afterStart)
			if want := (league.Removal{Withdrawn: true, Series: tt.wantSeries}); err != nil || got != want {
				t.Fatalf("RemoveTeam(%s) = %+v, %v; want %+v", tt.team, got, err, want)
			}
			if season, err = league.LoadCurrentSeason(ctx, conn); err != nil {
				t.Fatal(err)
			}
			league.ResolveBracket(season.Stages, league.Standings(season.Teams, season.Stages))
			stages := season.Stages
			for _, c := range []struct {
				name string
				s    league.Series
				want [2]string
			}{
				{"semifinal", stages[len(stages)-2].Series[0], tt.semi},
				{"final", stages[len(stages)-1].Series[0], tt.final},
			} {
				if c.s.TeamA != rank[c.want[0]] || c.s.TeamB != rank[c.want[1]] {
					t.Errorf("%s = %d × %d, want %q × %q (%d × %d)", c.name, c.s.TeamA, c.s.TeamB,
						c.want[0], c.want[1], rank[c.want[0]], rank[c.want[1]])
				}
				if c.name == tt.walkover {
					if c.s.Result == nil || !c.s.Result.Walkover || c.s.Winner() == team || c.s.Winner() == 0 {
						t.Errorf("%s = %+v, want the opponent's walkover", c.name, c.s.Result)
					}
				} else if played := c.name == "semifinal" && tt.semifinalDone; (c.s.Result != nil) != played {
					t.Errorf("%s has a result: %v, want %v", c.name, c.s.Result != nil, played)
				}
			}
		})
	}
}
