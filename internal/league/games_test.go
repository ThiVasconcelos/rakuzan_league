package league_test

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

var gameNow = time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)

// rosterOf returns a team's approved players, by id.
func rosterOf(t *testing.T, conn *sql.DB, team int64) []int64 {
	t.Helper()
	rows, err := conn.QueryContext(t.Context(),
		`SELECT player_id FROM roster_entries WHERE team_id = ? AND status = 'approved' ORDER BY player_id`, team)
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

// played is the seeded season with JDG vs MDP won 2–1 by JDG.
func played(t *testing.T) *sql.DB {
	t.Helper()
	conn := seeded(t)
	if err := league.RecordResult(t.Context(), conn, jdgMDP, 2, 1); err != nil {
		t.Fatal(err)
	}
	return conn
}

// scoreboard is a valid typed JDG vs MDP game won by winner: each side's
// first five players top to support, every one 2/3/4 with 200 CS, 10000
// gold, 15000 damage and 20 vision, except JDG's top on 4/1/6.
func scoreboard(t *testing.T, conn *sql.DB, winner int64) league.Scoreboard {
	sb := league.Scoreboard{BlueTeamID: jdg, WinnerTeamID: winner, Duration: 1800}
	lanes := []league.Position{"top", "jungle", "mid", "bot", "support"}
	for side, team := range []int64{jdg, mdp} {
		for i, id := range rosterOf(t, conn, team)[:5] {
			l := league.GameLine{PlayerID: id, TeamID: team, Position: lanes[i], ChampionID: 1 + i + 5*side,
				Kills: 2, Deaths: 3, Assists: 4, CS: 200, Gold: 10000, Damage: 15000, VisionScore: 20}
			if side == 0 && i == 0 {
				l.Kills, l.Deaths, l.Assists = 4, 1, 6
			}
			sb.Lines = append(sb.Lines, l)
		}
	}
	return sb
}

func TestSaveScoreboard(t *testing.T) {
	conn := played(t)
	g, err := league.SaveScoreboard(t.Context(), conn, jdgMDP, 1, scoreboard(t, conn, jdg), gameNow)
	if err != nil {
		t.Fatal(err)
	}
	if g.Number != 1 || g.MatchID != "" || g.BlueTeamID != jdg || g.WinnerTeamID != jdg || g.Duration != 1800 ||
		g.PlayedAt != "2026-12-13T22:00:00Z" || len(g.Lines) != 10 {
		t.Fatalf("game = %+v", g)
	}
	// Blue side first, by lane; shares from the team's totals: JDG has 12
	// kills and 75000 damage.
	top := g.Lines[0]
	if top.TeamID != jdg || top.Position != "top" || top.Nickname == "" ||
		math.Abs(*top.KillParticipation-10.0/12) > 1e-9 || math.Abs(*top.DamageShare-0.2) > 1e-9 {
		t.Errorf("top line = %+v", top)
	}
	if g.Lines[5].TeamID != mdp || g.Lines[5].Position != "top" {
		t.Errorf("red side starts with %+v", g.Lines[5])
	}
	// The same number again replaces it.
	again := scoreboard(t, conn, mdp)
	again.PlayedAt = time.Date(2026, 12, 12, 23, 0, 0, 0, time.UTC)
	if _, err := league.SaveScoreboard(t.Context(), conn, jdgMDP, 1, again, gameNow); err != nil {
		t.Fatal(err)
	}
	games, err := league.Games(t.Context(), conn, jdgMDP)
	if err != nil || len(games) != 1 || games[0].WinnerTeamID != mdp || games[0].PlayedAt != "2026-12-12T23:00:00Z" {
		t.Errorf("games = %+v, %v", games, err)
	}
	// A player with a line cannot be deleted.
	if _, err := conn.Exec(`DELETE FROM players WHERE id = ?`, top.PlayerID); err == nil {
		t.Error("deleted a player with a game line")
	}
	if err := league.DeleteGame(t.Context(), conn, jdgMDP, 1); err != nil {
		t.Fatal(err)
	}
	if err := league.DeleteGame(t.Context(), conn, jdgMDP, 1); !errors.Is(err, league.ErrGameNotFound) {
		t.Errorf("second delete: %v", err)
	}
}

func TestSaveScoreboardRefuses(t *testing.T) {
	other := func(t *testing.T, conn *sql.DB) int64 { return rosterOf(t, conn, gen)[0] }
	tests := []struct {
		name   string
		series int64
		number int
		setup  func(t *testing.T, conn *sql.DB)
		edit   func(t *testing.T, conn *sql.DB, sb *league.Scoreboard)
		want   error
	}{
		{"unknown series", 999, 1, nil, nil, league.ErrSeriesNotFound},
		{"game 0", jdgMDP, 0, nil, nil, league.ErrInvalidGameNumber},
		{"beyond the best-of", jdgMDP, 4, nil, nil, league.ErrInvalidGameNumber},
		{"beyond the games played", jdgMDP, 3, func(t *testing.T, conn *sql.DB) {
			if err := league.RecordResult(t.Context(), conn, jdgMDP, 2, 0); err != nil {
				t.Fatal(err)
			}
		}, nil, league.ErrGameOutOfRange},
		{"no result", jdgMDP, 1, func(t *testing.T, conn *sql.DB) {
			if err := league.ClearResult(t.Context(), conn, jdgMDP); err != nil {
				t.Fatal(err)
			}
		}, nil, league.ErrSeriesNotPlayed},
		{"a walkover", jdgMDP, 1, func(t *testing.T, conn *sql.DB) {
			if err := league.RecordWalkover(t.Context(), conn, jdgMDP, mdp); err != nil {
				t.Fatal(err)
			}
		}, nil, league.ErrSeriesNotPlayed},
		{"nine lines", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.Lines = sb.Lines[:9] }, league.ErrInvalidScoreboard},
		{"a lane twice", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.Lines[1].Position = "top" }, league.ErrInvalidScoreboard},
		{"a substitute is no lane", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.Lines[1].Position = "substitute" }, league.ErrInvalidScoreboard},
		{"a player twice", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.Lines[1].PlayerID = sb.Lines[0].PlayerID }, league.ErrInvalidScoreboard},
		{"a champion twice", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.Lines[7].ChampionID = sb.Lines[0].ChampionID }, league.ErrInvalidScoreboard},
		{"no champion", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.Lines[3].ChampionID = 0 }, league.ErrInvalidScoreboard},
		{"a negative count", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.Lines[2].Gold = -1 }, league.ErrInvalidScoreboard},
		{"more takedowns than team kills", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.Lines[1].Assists = 20 }, league.ErrInvalidScoreboard},
		{"under 10 minutes", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.Duration = 599 }, league.ErrInvalidScoreboard},
		{"over 90 minutes", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.Duration = 5401 }, league.ErrInvalidScoreboard},
		{"blue side not in the series", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.BlueTeamID = gen }, league.ErrInvalidScoreboard},
		{"winner not in the series", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.WinnerTeamID = gen }, league.ErrInvalidScoreboard},
		{"a line for another team", jdgMDP, 1, nil, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.Lines[0].TeamID = gen }, league.ErrInvalidScoreboard},
		{"a player off the team's roster", jdgMDP, 1, nil, func(t *testing.T, conn *sql.DB, sb *league.Scoreboard) {
			sb.Lines[0].PlayerID = other(t, conn)
		}, league.ErrPlayerNotOnRoster},
		{"more game wins than the series score", jdgMDP, 2, func(t *testing.T, conn *sql.DB) {
			if _, err := league.SaveScoreboard(t.Context(), conn, jdgMDP, 1, scoreboard(t, conn, mdp), gameNow); err != nil {
				t.Fatal(err)
			}
		}, func(_ *testing.T, _ *sql.DB, sb *league.Scoreboard) { sb.WinnerTeamID = mdp }, league.ErrWinnerMismatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := played(t)
			if tt.setup != nil {
				tt.setup(t, conn)
			}
			sb := scoreboard(t, conn, jdg)
			if tt.edit != nil {
				tt.edit(t, conn, &sb)
			}
			before := countGames(t, conn)
			if _, err := league.SaveScoreboard(t.Context(), conn, tt.series, tt.number, sb, gameNow); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if after := countGames(t, conn); after != before {
				t.Errorf("%d games written by a refused save", after-before)
			}
		})
	}
}

// A result corrected to fewer games leaves the games beyond it stored but
// uncounted: the games it still counts can be retyped to match it.
func TestSaveScoreboardAfterCorrection(t *testing.T) {
	conn := played(t) // 2–1 JDG
	for number, winner := range map[int]int64{1: jdg, 2: mdp, 3: jdg} {
		if _, err := league.SaveScoreboard(t.Context(), conn, jdgMDP, number, scoreboard(t, conn, winner), gameNow); err != nil {
			t.Fatalf("game %d: %v", number, err)
		}
	}
	if err := league.RecordResult(t.Context(), conn, jdgMDP, 2, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := league.SaveScoreboard(t.Context(), conn, jdgMDP, 2, scoreboard(t, conn, mdp), gameNow); !errors.Is(err, league.ErrWinnerMismatch) {
		t.Errorf("game 2 to MDP at 2–0: %v", err)
	}
	if _, err := league.SaveScoreboard(t.Context(), conn, jdgMDP, 2, scoreboard(t, conn, jdg), gameNow); err != nil {
		t.Errorf("game 2 to JDG at 2–0, game 3 stored beyond it: %v", err)
	}
	games, err := league.Games(t.Context(), conn, jdgMDP)
	if err != nil || len(games) != 3 || games[1].WinnerTeamID != jdg {
		t.Fatalf("%d games, game 2 not JDG's, err %v", len(games), err)
	}
	if err := league.DeleteGame(t.Context(), conn, jdgMDP, 3); err != nil {
		t.Errorf("delete the ignored game: %v", err)
	}
}

func countGames(t *testing.T, conn *sql.DB) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM series_games`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// match is a Riot match of JDG (blue) against MDP: every roster player of
// each side linked as p<id>, with no teamPosition.
func match(t *testing.T, conn *sql.DB, id string, blueWon bool) league.MatchGame {
	t.Helper()
	run(t, conn, `UPDATE players SET puuid = 'p' || id`)
	m := league.MatchGame{MatchID: id, Duration: 1900, PlayedAt: gameNow, BlueWon: blueWon}
	for side, team := range []int64{jdg, mdp} {
		for i, player := range rosterOf(t, conn, team)[:5] {
			m.Lines = append(m.Lines, league.MatchLine{Blue: side == 0, GameLine: league.GameLine{
				PUUID: fmt.Sprintf("p%d", player), Position: []league.Position{"top", "jungle", "mid", "bot", "support"}[i],
				ChampionID: 1 + i + 5*side, Kills: 2, Deaths: 2, Assists: 2, CS: 150, Gold: 9000, Damage: 12000, VisionScore: 15}})
		}
	}
	return m
}

func TestAttachMatch(t *testing.T) {
	stored := 0
	store := func(*sql.Tx) error { stored++; return nil }
	tests := []struct {
		name string
		edit func(t *testing.T, conn *sql.DB, m *league.MatchGame)
		want error
	}{
		{"both rosters", nil, nil},
		{"no position: the roster lane", func(t *testing.T, conn *sql.DB, m *league.MatchGame) {
			run(t, conn, `UPDATE roster_entries SET position = 'top' WHERE player_id = ?`, rosterOf(t, conn, jdg)[0])
			m.Lines[0].Position = ""
		}, nil},
		{"an account off both rosters", func(t *testing.T, conn *sql.DB, m *league.MatchGame) {
			m.Lines[0].PUUID = fmt.Sprintf("p%d", rosterOf(t, conn, gen)[0])
		}, league.ErrRosterMismatch},
		{"a side mixing both teams", func(_ *testing.T, _ *sql.DB, m *league.MatchGame) {
			m.Lines[0].Blue, m.Lines[5].Blue = false, true
		}, league.ErrRosterMismatch},
		{"a lane twice on a team", func(_ *testing.T, _ *sql.DB, m *league.MatchGame) { m.Lines[1].Position = "top" }, league.ErrRosterMismatch},
		{"nine players", func(_ *testing.T, _ *sql.DB, m *league.MatchGame) { m.Lines = m.Lines[:9] }, league.ErrRosterMismatch},
		{"the match is on another game", func(t *testing.T, conn *sql.DB, m *league.MatchGame) {
			if _, err := league.AttachMatch(t.Context(), conn, jdgMDP, 2, *m, store); err != nil {
				t.Fatal(err)
			}
		}, league.ErrMatchAttached},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := played(t)
			if _, err := league.SaveScoreboard(t.Context(), conn, jdgMDP, 1, scoreboard(t, conn, jdg), gameNow); err != nil {
				t.Fatal(err)
			}
			m := match(t, conn, "BR1_77", true)
			if tt.edit != nil {
				tt.edit(t, conn, &m)
			}
			g, err := league.AttachMatch(t.Context(), conn, jdgMDP, 1, m, store)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if err != nil {
				return
			}
			// It replaced the typed game, with the accounts on the lines.
			if g.MatchID != "BR1_77" || g.BlueTeamID != jdg || g.WinnerTeamID != jdg || len(g.Lines) != 10 ||
				g.Lines[0].PUUID == "" || g.Lines[0].Position != "top" || g.Lines[0].KillParticipation == nil {
				t.Errorf("game = %+v", g)
			}
			if n := countGames(t, conn); n != 1 {
				t.Errorf("%d games", n)
			}
		})
	}
	if stored == 0 {
		t.Error("the match was never stored")
	}
	// A failing store writes nothing.
	conn := played(t)
	failed := errors.New("disk full")
	if _, err := league.AttachMatch(t.Context(), conn, jdgMDP, 1, match(t, conn, "BR1_78", false),
		func(*sql.Tx) error { return failed }); !errors.Is(err, failed) || countGames(t, conn) != 0 {
		t.Errorf("err = %v, %d games", err, countGames(t, conn))
	}
}
