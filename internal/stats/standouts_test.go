package stats

import (
	"fmt"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Three teams, two played series: every position has three players with
// counting lines, so every line is scored. In series 1's game, A's top has
// the best line of the winners and B's jungle the best of the losers; game
// 2 is beyond the 1–0 score, so its lines feed no mean but still get a
// standout; series 3 has no result, so its lines feed no mean.
func TestStandouts(t *testing.T) {
	conn := openDB(t)
	for _, q := range []string{
		`INSERT INTO seasons (id, slug, name, timezone) VALUES (1, 's', 'Season', 'America/Sao_Paulo')`,
		`INSERT INTO teams (id, season_id, tag, name, color) VALUES (1, 1, 'AAA', 'Alpha', '#b8892f'), (2, 1, 'BBB', 'Bravo', '#2e6afe'), (3, 1, 'CCC', 'Charlie', '#2e6afe')`,
		`INSERT INTO stages (id, season_id, kind, number, best_of, starts_on) VALUES (1, 1, 'round', 1, 3, '2026-12-07')`,
		`INSERT INTO series (id, stage_id, team_a_id, team_b_id, score_a, score_b) VALUES (1, 1, 1, 2, 1, 0), (2, 1, 1, 3, 1, 0), (3, 1, 2, 3, NULL, NULL)`,
		`INSERT INTO series_games (id, series_id, number, blue_team_id, winner_team_id, duration, played_at)
			VALUES (1, 1, 1, 1, 1, 1800, '2026-12-12T21:40:00Z'), (2, 1, 2, 2, 2, 1800, '2026-12-12T22:40:00Z'),
				(3, 2, 1, 1, 1, 1800, '2026-12-13T21:40:00Z'), (4, 3, 1, 2, 3, 1800, '2026-12-14T21:40:00Z')`,
	} {
		exec(t, conn, q)
	}
	lanes := []string{"top", "jungle", "mid", "bot", "support"}
	for team := int64(1); team <= 3; team++ {
		for i, lane := range lanes {
			id := (team-1)*5 + int64(i) + 1
			exec(t, conn, `INSERT INTO players (id, nickname) VALUES (?, ?)`, id, fmt.Sprintf("P%d", id))
			exec(t, conn, `INSERT INTO roster_entries (team_id, player_id, position) VALUES (?, ?, ?)`, team, id, lane)
		}
	}
	// A plain line: 5/5/5, 200 CS, 10000 gold, 15000 damage, 20 vision, 50% KP, 20% share.
	line := func(game int64, team int64, lane int, kills, deaths, assists, cs, gold, damage, vision int, kp, share float64) {
		exec(t, conn, `INSERT INTO series_game_players (game_id, player_id, team_id, position, champion_id, kills, deaths, assists,
				cs, gold, damage, vision_score, kill_participation, damage_share)
			VALUES (?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			game, (team-1)*5+int64(lane)+1, team, lanes[lane], kills, deaths, assists, cs, gold, damage, vision, kp, share)
	}
	for _, g := range []struct{ game, a, b int64 }{{1, 1, 2}, {2, 1, 2}, {3, 1, 3}, {4, 2, 3}} {
		for lane := range lanes {
			line(g.game, g.a, lane, 5, 5, 5, 200, 10000, 15000, 20, 0.5, 0.2)
			line(g.game, g.b, lane, 5, 5, 5, 200, 10000, 15000, 20, 0.5, 0.2)
		}
	}
	// Game 1: A's top (player 1) 10/0/10 with everything up; B's jungle
	// (player 7) 8/2/12 with 60% KP, the best of the losers.
	exec(t, conn, `UPDATE series_game_players SET kills = 10, deaths = 0, assists = 10, cs = 300, gold = 15000, vision_score = 40,
		kill_participation = 0.8, damage_share = 0.35 WHERE game_id = 1 AND player_id = 1`)
	exec(t, conn, `UPDATE series_game_players SET kills = 8, deaths = 2, assists = 12, kill_participation = 0.6 WHERE game_id = 1 AND player_id = 7`)

	got, err := BuildStandouts(t.Context(), conn, 1)
	if err != nil {
		t.Fatal(err)
	}
	g1 := got[1]
	if g1.Win == nil || g1.Win.PlayerID != 1 || g1.Loss == nil || g1.Loss.PlayerID != 7 {
		t.Fatalf("game 1 standouts = %+v / %+v, want players 1 and 7", g1.Win, g1.Loss)
	}
	if g1.Win.Score <= 1.5 || g1.Win.Score > 3 || g1.Loss.Score <= 1 || g1.Loss.Score >= g1.Win.Score {
		t.Errorf("scores win %v loss %v, want the winner well above 1.5 and the loser between 1 and it", g1.Win.Score, g1.Loss.Score)
	}
	// Game 2: every line plain, so each side's standout sits at the mean
	// (a little under at top and jungle, which game 1's big lines lifted).
	g2 := got[2]
	if g2.Win == nil || g2.Loss == nil || g2.Win.Score < 0.9 || g2.Win.Score > 1 || g2.Loss.Score < 0.9 || g2.Loss.Score > 1 {
		t.Errorf("game 2 standouts = %+v / %+v, want scores near 1", g2.Win, g2.Loss)
	}
	// Fewer than three players at a position: no score there. Drop team C's
	// top from its counting game: tops then have two players.
	exec(t, conn, `DELETE FROM series_game_players WHERE game_id = 3 AND player_id = 11`)
	got, err = BuildStandouts(t.Context(), conn, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got[1].Win == nil || got[1].Win.PlayerID == 1 {
		t.Errorf("with two tops only, game 1's winner standout = %+v, want another line than the unscored top", got[1].Win)
	}
	// A series without games: nothing, not an error.
	if got, err := BuildStandouts(t.Context(), conn, 3); err != nil || len(got) != 1 {
		t.Errorf("series 3 = %v, %v, want its one game", got, err)
	}
}

func TestLineScore(t *testing.T) {
	m := positionMeans{players: 3, killParticipation: 0.5, damageShare: 0.2, csPerMin: 6, goldPerMin: 400, visionPerMin: 1, deathsPerMin: 0.1}
	kp, share := 0.5, 0.2
	plain := lineScore(gameLine(3, 180, 12000, 30, &kp, &share), 1800, m) // 3 deaths in 30 min: the mean's 0.1
	if plain != 1 {
		t.Errorf("a line at the means scores %v, want 1", plain)
	}
	// Zero deaths: the deaths ratio is capped, so the score stays sane.
	zero := lineScore(gameLine(0, 180, 12000, 30, &kp, &share), 1800, m)
	if zero <= plain || zero > 1.5 {
		t.Errorf("a 0-death line scores %v, want a little above %v, never past the cap", zero, plain)
	}
	// Unknown shares are left out, not counted as 0.
	noShares := lineScore(gameLine(3, 180, 12000, 30, nil, nil), 1800, m)
	if noShares != 1 {
		t.Errorf("without shares the line scores %v, want 1", noShares)
	}
}

func gameLine(deaths, cs, gold, vision int, kp, share *float64) (l league.GameLine) {
	l.Deaths, l.CS, l.Gold, l.VisionScore, l.KillParticipation, l.DamageShare = deaths, cs, gold, vision, kp, share
	return l
}
