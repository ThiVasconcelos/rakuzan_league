package stats

import (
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
