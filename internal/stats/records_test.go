package stats

import (
	"testing"
	"time"
)

// A player's ranked records come from their usable ranked games with
// details, the latest game winning a tie; pentakills add up. The league's
// come from the championship lines that count.
func TestRecords(t *testing.T) {
	conn := openDB(t)
	for _, q := range []string{
		`INSERT INTO seasons (id, slug, name, timezone) VALUES (1, 's', 'Season', 'America/Sao_Paulo')`,
		`INSERT INTO teams (id, season_id, tag, name, color) VALUES (1, 1, 'AAA', 'Alpha', '#b8892f'), (2, 1, 'BBB', 'Bravo', '#2e6afe')`,
		`INSERT INTO stages (id, season_id, kind, number, best_of, starts_on) VALUES (1, 1, 'round', 1, 3, '2026-12-07')`,
		`INSERT INTO series (id, stage_id, team_a_id, team_b_id, score_a, score_b) VALUES (1, 1, 1, 2, 2, 0), (2, 1, 1, 2, NULL, NULL)`,
		`INSERT INTO players (id, nickname, puuid) VALUES (1, 'Mid A', 'p-1'), (2, 'Mid B', NULL), (3, 'No Account', NULL)`,
		`INSERT INTO roster_entries (team_id, player_id, position) VALUES (1, 1, 'mid'), (2, 2, 'mid'), (1, 3, 'top')`,
		`INSERT INTO series_games (id, series_id, number, match_id, blue_team_id, winner_team_id, duration, played_at)
			VALUES (1, 1, 1, NULL, 1, 1, 1800, '2026-12-12T21:40:00Z'),
				(2, 1, 2, NULL, 2, 1, 2400, '2026-12-12T22:40:00Z'),
				(3, 1, 3, NULL, 1, 2, 1200, '2026-12-12T23:40:00Z'),
				(4, 2, 1, NULL, 1, 1, 1800, '2026-12-13T21:40:00Z')`,
		// Game 3 is beyond the 2–0 score and series 2 has no result: neither counts.
		`INSERT INTO series_game_players (game_id, player_id, team_id, position, champion_id, kills, deaths, assists,
				cs, gold, damage, vision_score, kill_participation, damage_share)
			VALUES (1, 1, 1, 'mid', 103, 5, 2, 9, 240, 13002, 24311, 31, 0.52, 0.241),
				(1, 2, 2, 'mid', 1, 1, 5, 3, 180, 9000, 12000, 40, 0.4, 0.15),
				(2, 1, 1, 'mid', 103, 5, 2, 20, 300, 16000, 30000, 35, 0.5, 0.3),
				(2, 2, 2, 'mid', 1, 2, 5, 3, 200, 9000, 12000, 20, 0.4, 0.15),
				(3, 1, 1, 'mid', 103, 20, 0, 0, 400, 20000, 50000, 90, 0.9, 0.9),
				(3, 2, 2, 'mid', 1, 0, 9, 0, 100, 5000, 5000, 5, 0.1, 0.1),
				(4, 1, 1, 'mid', 103, 30, 0, 0, 400, 20000, 50000, 90, 0.9, 0.9),
				(4, 2, 2, 'mid', 1, 0, 9, 0, 100, 5000, 5000, 5, 0.1, 0.1)`,
	} {
		exec(t, conn, q)
	}
	start := time.Date(2026, 3, 1, 22, 0, 0, 0, time.UTC)
	for i, g := range []struct {
		kills, assists, cs, penta int
		stats                     string
	}{
		{5, 7, 240, 0, `{"damage": 20000, "gold": 12000, "visionScore": 30}`},
		{9, 7, 300, 1, `{"damage": 18000, "gold": 14000, "visionScore": 25}`},
		{9, 2, 100, 1, `{"damage": 25000, "gold": 9000}`}, // ties kills: the later game holds it
		{1, 1, 50, 0, ``}, // no details yet: kills and CS count, the rest waits
	} {
		id := "BR1_" + string(rune('1'+i))
		storeMatch(t, conn, id, 420, start.Add(time.Duration(i)*time.Hour), []byte(`not json`), "p-1")
		exec(t, conn, `INSERT INTO card_games (puuid, match_id, version, queue_id, usable, position, champion_id,
				champion_name, win, time_played, kills, deaths, assists, cs, penta_kills, kill_participation,
				cs_per_min, damage_share, cs_at_10, takedowns_per_min)
			VALUES ('p-1', ?, 1, 420, 1, 'mid', 103, 'Ahri', 1, 1800, ?, 2, ?, ?, ?, 0.5, 8, 0.24, 78, 0.4)`,
			id, g.kills, g.assists, g.cs, g.penta)
		if g.stats != "" {
			exec(t, conn, `INSERT INTO card_game_details (puuid, match_id, version, stats) VALUES ('p-1', ?, ?, ?)`, id, detailsVersion, g.stats)
		}
	}
	// A flex game, usable, with the best vision; an unusable game is skipped.
	storeMatch(t, conn, "BR1_9", 440, start.Add(10*time.Hour), []byte(`not json`), "p-1")
	cardGame(t, conn, "p-1", "BR1_9", 440, top, 0.5)
	exec(t, conn, `INSERT INTO card_game_details (puuid, match_id, version, stats) VALUES ('p-1', 'BR1_9', ?, '{"visionScore": 99}')`, detailsVersion)
	storeMatch(t, conn, "BR1_8", 420, start.Add(11*time.Hour), []byte(`not json`), "p-1")
	cardGame(t, conn, "p-1", "BR1_8", 420, nil, 0)

	got, err := BuildPlayerRecords(t.Context(), conn, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Games != 5 || got.Since != "2026-03-01T22:00:00Z" {
		t.Errorf("games %d since %q, want 5 since 2026-03-01T22:00:00Z", got.Games, got.Since)
	}
	want := map[string]struct {
		value float64
		match string
	}{
		RecordKills:      {9, "BR1_3"},
		RecordAssists:    {7, "BR1_9"}, // 7 in three games: the latest, the flex one, holds it
		RecordDamage:     {25000, "BR1_3"},
		RecordGold:       {14000, "BR1_2"},
		RecordCSPerMin:   {10, "BR1_2"},
		RecordVision:     {99, "BR1_9"},
		RecordPentakills: {2, "BR1_3"},
	}
	if len(got.Records) != len(want) {
		t.Fatalf("%d records, want %d: %+v", len(got.Records), len(want), got.Records)
	}
	for i, r := range got.Records {
		w := want[r.Key]
		if r.Value != w.value || r.Game.MatchID != w.match || RecordKeys[i] != r.Key {
			t.Errorf("%s = %v in %s, want %v in %s (order %d)", r.Key, r.Value, r.Game.MatchID, w.value, w.match, i)
		}
	}
	if got.Records[5].Game.Queue != "flex" || got.Records[5].Game.Champion.Name != "Wukong" {
		t.Errorf("vision record game = %+v, want the flex game on Wukong", got.Records[5].Game)
	}

	// No Riot account: nothing, not an error.
	if got, err := BuildPlayerRecords(t.Context(), conn, 3); err != nil || got.Games != 0 || len(got.Records) != 0 {
		t.Errorf("no account = %+v, %v", got, err)
	}

	league, err := BuildLeagueRecords(t.Context(), conn)
	if err != nil {
		t.Fatal(err)
	}
	wantLeague := map[string]struct {
		value float64
		game  int
		who   int64
	}{
		RecordKills:    {5, 2, 1}, // 5 in games 1 and 2: the later holds it
		RecordAssists:  {20, 2, 1},
		RecordDamage:   {30000, 2, 1},
		RecordGold:     {16000, 2, 1},
		RecordCSPerMin: {8, 1, 1},
		RecordVision:   {40, 1, 2},
	}
	if len(league.Records) != len(wantLeague) {
		t.Fatalf("%d league records, want %d: %+v", len(league.Records), len(wantLeague), league.Records)
	}
	for _, r := range league.Records {
		w := wantLeague[r.Key]
		if r.Value != w.value || r.Series.Game != w.game || r.Player.ID != w.who || r.Series.ID != 1 {
			t.Errorf("league %s = %v by %d in game %d, want %v by %d in game %d", r.Key, r.Value, r.Player.ID, r.Series.Game, w.value, w.who, w.game)
		}
	}
	vision := league.Records[5]
	if vision.Player.Slug != "mid-b" || vision.Team.Tag != "BBB" || vision.Series.Opponent.Tag != "AAA" ||
		vision.Champion.Name != "Annie" || vision.Position != "mid" || vision.Team.TextColor == "" {
		t.Errorf("vision record = %+v", vision)
	}
}

// Championship stats: every counting line by lane (per game and per minute
// over the lane's minutes), and the champion meta most games first, then by
// name — never by win rate.
func TestChampionshipStats(t *testing.T) {
	conn := openDB(t)
	for _, q := range []string{
		`INSERT INTO seasons (id, slug, name, timezone) VALUES (1, 's', 'Season', 'America/Sao_Paulo')`,
		`INSERT INTO teams (id, season_id, tag, name, color) VALUES (1, 1, 'AAA', 'Alpha', '#b8892f'), (2, 1, 'BBB', 'Bravo', '#2e6afe')`,
		`INSERT INTO stages (id, season_id, kind, number, best_of, starts_on) VALUES (1, 1, 'round', 1, 3, '2026-12-07')`,
		`INSERT INTO series (id, stage_id, team_a_id, team_b_id, score_a, score_b) VALUES (1, 1, 1, 2, 2, 0), (2, 1, 1, 2, NULL, NULL)`,
		`INSERT INTO players (id, nickname) VALUES (1, 'Mid A'), (2, 'Mid B'), (3, 'Top A'), (4, 'Top B')`,
		`INSERT INTO series_games (id, series_id, number, match_id, blue_team_id, winner_team_id, duration, played_at)
			VALUES (1, 1, 1, NULL, 1, 1, 1800, '2026-12-12T21:40:00Z'),
				(2, 1, 2, NULL, 2, 2, 3600, '2026-12-12T22:40:00Z'),
				(3, 1, 3, NULL, 1, 2, 1200, '2026-12-12T23:40:00Z'),
				(4, 2, 1, NULL, 1, 1, 1800, '2026-12-13T21:40:00Z')`,
		// Game 3 is beyond the 2–0 score and series 2 has no result: neither counts.
		`INSERT INTO series_game_players (game_id, player_id, team_id, position, champion_id, kills, deaths, assists,
				cs, gold, damage, vision_score, kill_participation, damage_share)
			VALUES (1, 1, 1, 'mid', 103, 4, 2, 6, 240, 12000, 18000, 30, 0.5, 0.2),
				(1, 2, 2, 'mid', 238, 2, 4, 2, 210, 9000, 12000, 20, NULL, 0.15),
				(1, 3, 1, 'top', 266, 1, 1, 3, 200, 10000, 15000, 15, 0.25, 0.2),
				(2, 1, 1, 'mid', 238, 6, 2, 6, 420, 24000, 36000, 60, 0.7, 0.3),
				(2, 2, 2, 'mid', 103, 2, 4, 2, 300, 18000, 24000, 40, 0.4, 0.15),
				(2, 4, 2, 'top', 266, 1, 1, 3, 200, 10000, 15000, 15, 0.25, 0.2),
				(3, 1, 1, 'mid', 103, 20, 0, 0, 400, 20000, 50000, 90, 0.9, 0.9),
				(4, 1, 1, 'mid', 103, 30, 0, 0, 400, 20000, 50000, 90, 0.9, 0.9)`,
	} {
		exec(t, conn, q)
	}
	got, err := BuildChampionshipStats(t.Context(), conn)
	if err != nil {
		t.Fatal(err)
	}
	if got.Games != 2 || len(got.ByRole) != 5 || got.ByRole[0].Position != "top" || got.ByRole[1].Position != "jungle" {
		t.Fatalf("games = %d, roles = %+v", got.Games, got.ByRole)
	}
	mid := got.ByRole[2]
	// Four mid lines over 30 + 60 + 30 + 60 minutes: 1170 CS / 180 min.
	if mid.Lines != 4 || mid.Players != 2 || mid.Kills != 3.5 || mid.Deaths != 3 || mid.Assists != 4 ||
		mid.CSPerMin != 6.5 || mid.GoldPerMin != 350 || mid.VisionPerMin != round(150.0/180, 2) ||
		mid.KillParticipation == nil || *mid.KillParticipation != round((0.5+0.7+0.4)/3, 3) {
		t.Errorf("mid = %+v (kp %v)", mid, mid.KillParticipation)
	}
	if j := got.ByRole[1]; j.Lines != 0 || j.KillParticipation != nil {
		t.Errorf("jungle (no line) = %+v", j)
	}
	// Every champion has two games: by name.
	names := []string{}
	for _, c := range got.Champions {
		names = append(names, c.Champion.Name)
	}
	if len(got.Champions) != 3 || names[0] != "Aatrox" || names[1] != "Ahri" || names[2] != "Zed" {
		t.Fatalf("champions = %v", names)
	}
	ahri := got.Champions[1]
	if ahri.Games != 2 || ahri.Wins != 2 || ahri.Players != 2 || len(ahri.Positions) != 1 || ahri.Positions[0] != (PositionGames{"mid", 2}) {
		t.Errorf("Ahri = %+v", ahri)
	}
}
