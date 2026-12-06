package stats

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// Partners show only between two players who both chose it, counting the
// ranked games they played on the same team.
func TestTogether(t *testing.T) {
	conn := openDB(t)
	for _, q := range []string{
		`INSERT INTO seasons (id, slug, name, timezone) VALUES (1, 's', 'Season', 'America/Sao_Paulo')`,
		`INSERT INTO teams (id, season_id, tag, name, color) VALUES (1, 1, 'AAA', 'Alpha', '#b8892f')`,
		`INSERT INTO players (id, nickname, puuid, shares_teammates) VALUES (1, 'Me', 'p-0', 1), (2, 'Friend', 'p-1', 1),
			(3, 'Quiet', 'p-2', 0), (4, 'Rival', 'p-5', 1), (5, 'No Account', NULL, 1)`,
		`INSERT INTO roster_entries (team_id, player_id, position) VALUES (1, 2, 'jungle')`,
	} {
		exec(t, conn, q)
	}
	start := time.Date(2026, 11, 30, 22, 0, 0, 0, time.UTC)
	// p-0 and p-1 are on team 100, p-5 on team 200 (the fixture's sides).
	won := map[string]map[string]any{"p-0": {"win": true}, "p-1": {"win": true}}
	lost := map[string]map[string]any{"p-0": {"win": false}, "p-1": {"win": false}}
	storeMatch(t, conn, "BR1_1", 420, start, matchFixture(t, won), "p-0", "p-1", "p-2", "p-5")
	storeMatch(t, conn, "BR1_2", 440, start.Add(time.Hour), matchFixture(t, lost), "p-0", "p-1", "p-5")
	storeMatch(t, conn, "BR1_3", 400, start.Add(2*time.Hour), matchFixture(t, won), "p-0", "p-1") // a normal game: not ranked
	storeMatch(t, conn, "BR1_4", 420, start.Add(3*time.Hour), matchFixture(t, won), "p-0", "p-5")

	got, err := BuildTogether(t.Context(), conn, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Shown || len(got.Players) != 1 {
		t.Fatalf("together = %+v, want shown with one partner (Friend; Quiet did not choose it, Rival was on the other side)", got)
	}
	p := got.Players[0]
	if p.ID != 2 || p.Slug != "friend" || p.Games != 2 || p.Wins != 1 || p.Team == nil || p.Team.Tag != "AAA" {
		t.Errorf("partner = %+v, want Friend with 2 games, 1 win, on AAA", p)
	}
	// Not chosen: nothing, not even the flag's partners.
	if got, err := BuildTogether(t.Context(), conn, 3); err != nil || got.Shown || len(got.Players) != 0 {
		t.Errorf("Quiet = %+v, %v", got, err)
	}
	// Chosen, no Riot account: shown, nobody.
	if got, err := BuildTogether(t.Context(), conn, 5); err != nil || !got.Shown || len(got.Players) != 0 {
		t.Errorf("No Account = %+v, %v", got, err)
	}
	if _, err := BuildTogether(t.Context(), conn, 99); err == nil {
		t.Error("an unknown player: want an error")
	}
}

// Ranked lane matchups: the lane opponents of the view's games at the role,
// from 5 games each, most games first, then by name.
func TestBuildMatchups(t *testing.T) {
	conn := openDB(t)
	for _, q := range []string{
		`INSERT INTO seasons (id, slug, name, timezone) VALUES (1, 's', 'Season', 'America/Sao_Paulo')`,
		`INSERT INTO teams (id, season_id, tag, name, color) VALUES (1, 1, 'AAA', 'Alpha', '#b8892f')`,
		`INSERT INTO players (id, nickname, puuid) VALUES (1, 'Mid A', 'p-1')`,
		`INSERT INTO roster_entries (team_id, player_id, position) VALUES (1, 1, 'mid')`,
	} {
		exec(t, conn, q)
	}
	start := time.Date(2026, 3, 1, 22, 0, 0, 0, time.UTC)
	// 16 mid games: 9 against Zed (6 won), 5 against Syndra (1 won), 2 against Ahri (under 5).
	opponents := []int{238, 238, 238, 238, 238, 238, 238, 238, 238, 134, 134, 134, 134, 134, 103, 103}
	for i, opp := range opponents {
		id := fmt.Sprintf("BR1_%d", i)
		storeMatch(t, conn, id, 420, start.Add(time.Duration(i)*time.Hour), []byte(`not json`), "p-1")
		win := 0
		if (opp == 238 && i < 6) || (opp == 134 && i == 9) {
			win = 1
		}
		exec(t, conn, `INSERT INTO card_games (puuid, match_id, version, queue_id, usable, position, champion_id,
				champion_name, win, time_played, kills, deaths, assists, cs, penta_kills, kill_participation,
				cs_per_min, damage_share, cs_at_10, takedowns_per_min)
			VALUES ('p-1', ?, 1, 420, 1, 'mid', 103, 'Ahri', ?, 1800, 5, 2, 7, 240, 0, 0.5, 8, 0.24, 78, 0.4)`, id, win)
		exec(t, conn, `INSERT INTO card_game_details (puuid, match_id, version, stats) VALUES ('p-1', ?, ?, ?)`,
			id, detailsVersion, fmt.Sprintf(`{"opponentChampionId": %d}`, opp))
	}
	got, err := BuildMatchups(t.Context(), conn, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Position == nil || *got.Position != "mid" || got.Games != 16 || got.MinGames != 5 || len(got.Matchups) != 2 {
		t.Fatalf("matchups = %+v", got)
	}
	if z := got.Matchups[0]; z.Champion.Name != "Zed" || z.Games != 9 || z.Wins != 6 {
		t.Errorf("first = %+v, want Zed 9 games 6 wins", z)
	}
	if s := got.Matchups[1]; s.Champion.Name != "Syndra" || s.Games != 5 || s.Wins != 1 {
		t.Errorf("second = %+v, want Syndra 5 games 1 win", s)
	}
	// A role the view does not offer.
	if _, err := BuildMatchups(t.Context(), conn, 1, "top"); !errors.Is(err, ErrTooFewRoleGames) {
		t.Errorf("at top: %v, want ErrTooFewRoleGames", err)
	}
}
