package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
)

func TestPlayerDetailsAndGames(t *testing.T) {
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	handler := New(conn, slog.New(slog.DiscardHandler), auth.Config{}, nil, time.Time{}, nil, nil, nil, nil)
	// Player 1 (mid, AAA) and player 2 (mid, BBB) typed one championship game;
	// player 3 is linked to a Riot account with no stored game.
	for _, q := range []string{
		`INSERT INTO seasons (id, slug, name, timezone) VALUES (1, 's', 'Season', 'America/Sao_Paulo')`,
		`INSERT INTO teams (id, season_id, tag, name, color) VALUES (1, 1, 'AAA', 'Alpha', '#b8892f'), (2, 1, 'BBB', 'Bravo', '#2e6afe')`,
		`INSERT INTO stages (id, season_id, kind, number, best_of, starts_on) VALUES (1, 1, 'round', 1, 3, '2026-12-07')`,
		`INSERT INTO series (id, stage_id, team_a_id, team_b_id, score_a, score_b) VALUES (1, 1, 1, 2, 1, 0)`,
		`INSERT INTO players (id, nickname, puuid) VALUES (1, 'Mid A', NULL), (2, 'Mid B', NULL), (3, 'Linked', 'p-3'),
			(4, 'Pending', NULL)`,
		`INSERT INTO roster_entries (team_id, player_id, position) VALUES (1, 1, 'mid'), (2, 2, 'mid'), (1, 3, 'top')`,
		`INSERT INTO roster_entries (team_id, player_id, position, status) VALUES (2, 4, 'top', 'pending')`,
		`INSERT INTO series_games (id, series_id, number, match_id, blue_team_id, winner_team_id, duration, played_at)
			VALUES (1, 1, 1, NULL, 1, 1, 1800, '2026-12-12T21:40:00Z')`,
		`INSERT INTO series_game_players (game_id, player_id, team_id, position, champion_id, kills, deaths, assists,
				cs, gold, damage, vision_score, kill_participation, damage_share)
			VALUES (1, 1, 1, 'mid', 103, 5, 2, 9, 240, 13002, 24311, 31, 0.52, 0.241),
				(1, 2, 2, 'mid', 1, 1, 5, 3, 180, 9000, 12000, 20, 0.4, 0.15)`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	get := func(path string, wantStatus int, body any) {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != wantStatus {
			t.Fatalf("GET %s: status %d, want %d: %s", path, rec.Code, wantStatus, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), body); err != nil {
			t.Fatal(err)
		}
	}

	errorCases := []struct {
		path   string
		status int
		code   string
	}{
		{"/api/players/x/details", http.StatusBadRequest, codeInvalidPlayerID},
		{"/api/players/x/records", http.StatusBadRequest, codeInvalidPlayerID},
		{"/api/players/4/records", http.StatusNotFound, codePlayerNotFound},
		{"/api/players/4/details", http.StatusNotFound, codePlayerNotFound}, // pending
		{"/api/players/99/games", http.StatusNotFound, codePlayerNotFound},
		{"/api/players/1/details?view=tavern", http.StatusBadRequest, codeInvalidView},
		{"/api/players/1/games?view=Ranked", http.StatusBadRequest, codeInvalidView},
		{"/api/players/1/games?limit=0", http.StatusBadRequest, codeInvalidLimit},
		{"/api/players/1/games?limit=21", http.StatusBadRequest, codeInvalidLimit},
		{"/api/players/1/games?limit=ten", http.StatusBadRequest, codeInvalidLimit},
		{"/api/players/1/games?offset=-1", http.StatusBadRequest, codeInvalidOffset},
		{"/api/players/1/games?offset=x", http.StatusBadRequest, codeInvalidOffset},
		// The champion filter: a champion the view does not offer. Ranked
		// needs 10 games at one position (internal/stats TestChampionFilter);
		// no Riot account or no ranked game offers none.
		{"/api/players/1/details?champion=Ahri", http.StatusBadRequest, codeTooFewChampionGames},
		{"/api/players/3/details?view=ranked&champion=Ahri", http.StatusBadRequest, codeTooFewChampionGames},
		{"/api/players/1/details?view=league&champion=Annie", http.StatusBadRequest, codeTooFewChampionGames}, // player 2's
		{"/api/players/1/details?view=league&champion=NoSuchChampion", http.StatusBadRequest, codeTooFewChampionGames},
		{"/api/players/1/games?champion=Ahri", http.StatusBadRequest, codeTooFewChampionGames},
		{"/api/players/1/games?view=league&champion=Annie", http.StatusBadRequest, codeTooFewChampionGames},
		// Roles (docs/players.md, Per-role views): a lane, offered by the
		// view — championship any game there (player 1 played mid only).
		{"/api/players/1/details?position=substitute", http.StatusBadRequest, codeInvalidPosition},
		{"/api/players/1/games?position=MID", http.StatusBadRequest, codeInvalidPosition},
		{"/api/players/1/champions?position=adc", http.StatusBadRequest, codeInvalidPosition},
		{"/api/players/1/card?position=middle", http.StatusBadRequest, codeInvalidPosition},
		{"/api/players/1?position=jg", http.StatusBadRequest, codeInvalidPosition},
		{"/api/players/1/champions?view=tavern", http.StatusBadRequest, codeInvalidView},
		{"/api/players/x/champions", http.StatusBadRequest, codeInvalidPlayerID},
		{"/api/players/1/details?view=league&position=top", http.StatusBadRequest, codeTooFewRoleGames},
		{"/api/players/1/games?view=league&position=top", http.StatusBadRequest, codeTooFewRoleGames},
		{"/api/players/1/champions?view=league&position=top", http.StatusBadRequest, codeTooFewRoleGames},
		{"/api/players/1/details?view=league&position=mid&champion=Annie", http.StatusBadRequest, codeTooFewChampionGames},
	}
	for _, tt := range errorCases {
		var body map[string]string
		get(tt.path, tt.status, &body)
		if body["error"] != tt.code {
			t.Errorf("GET %s: error %q, want %q", tt.path, body["error"], tt.code)
		}
	}

	type details struct {
		View, Status string
		Queue        *string
		Position     *string
		Champion     *struct{ ID, Name string }
		Games        int
		Benchmark    string
		Champions    []struct {
			ID, Name, Position string
			Games              int
		}
		MinChampionGames int
		Groups           []struct {
			Key   string
			Stats []struct {
				Key, Agg, Unit string
				Value          float64
				Games          int
				Reference      *float64
				Axis           *string
			}
		}
		Timeline *json.RawMessage
	}
	var d details
	get("/api/players/1/details", http.StatusOK, &d)
	if d.View != "ranked" || d.Status != "no_riot_account" || len(d.Groups) != 0 || d.Benchmark == "" {
		t.Errorf("ranked details without a Riot account = %+v", d)
	}
	get("/api/players/1/details?view=league", http.StatusOK, &d)
	if d.Status != "ok" || d.Games != 1 || d.Position == nil || *d.Position != "mid" || d.Queue != nil || d.Timeline != nil {
		t.Errorf("league details = %+v", d)
	}
	stats := map[string]float64{}
	for _, g := range d.Groups {
		for _, s := range g.Stats {
			stats[s.Key] = s.Value
			if s.Reference != nil {
				t.Errorf("%s has a reference with 2 players at mid, want none until 3", s.Key)
			}
		}
	}
	want := map[string]float64{"kills": 5, "kda": 7, "killParticipation": 52, "csPerMin": 8, "goldPerMin": 433.4,
		"damageShare": 24.1, "visionScore": 31}
	for key, w := range want {
		if stats[key] != w {
			t.Errorf("league %s = %v, want %v", key, stats[key], w)
		}
	}
	if _, ok := stats["soloKills"]; ok {
		t.Error("a typed scoreboard shows a stat it does not hold")
	}
	if d.Champion != nil || len(d.Champions) != 1 || d.Champions[0].ID != "Ahri" || d.Champions[0].Games != 1 ||
		d.Champions[0].Position != "mid" || d.MinChampionGames != 1 {
		t.Errorf("league champion filter = %+v %+v (min %d), want every champion offered, none applied",
			d.Champion, d.Champions, d.MinChampionGames)
	}
	// Championship: one game is enough for the filter.
	get("/api/players/1/details?view=league&champion=Ahri", http.StatusOK, &d)
	if d.Status != "ok" || d.Games != 1 || d.Champion == nil || d.Champion.Name != "Ahri" || len(d.Champions) != 1 {
		t.Errorf("league details on Ahri = %+v", d)
	}
	get("/api/players/3/details", http.StatusOK, &d)
	if d.Status != "no_games" || d.Queue == nil || d.Champions == nil || len(d.Champions) != 0 || d.MinChampionGames != 10 {
		t.Errorf("ranked details of a linked player without games = %+v", d)
	}

	var list struct {
		View  string
		Games []map[string]any
	}
	get("/api/players/1/games?view=league&limit=1", http.StatusOK, &list)
	if list.View != "league" || len(list.Games) != 1 {
		t.Fatalf("league games = %+v", list)
	}
	g := list.Games[0]
	series := g["series"].(map[string]any)
	if g["source"] != "manual" || g["matchId"] != nil || g["win"] != true || g["killParticipation"] != 52.0 ||
		series["game"] != 1.0 || series["opponent"].(map[string]any)["tag"] != "BBB" ||
		g["champion"].(map[string]any)["id"] != "Ahri" || g["timeline"] != nil {
		t.Errorf("league game = %v", g)
	}
	get("/api/players/1/games?view=league&champion=Ahri", http.StatusOK, &list)
	if len(list.Games) != 1 || list.Games[0]["champion"].(map[string]any)["id"] != "Ahri" {
		t.Errorf("league games on Ahri = %+v", list)
	}
	get("/api/players/1/games", http.StatusOK, &list)
	if list.View != "ranked" || list.Games == nil || len(list.Games) != 0 {
		t.Errorf("ranked games without a Riot account = %+v, want an empty list", list)
	}

	// At a role.
	get("/api/players/1/details?view=league&position=mid", http.StatusOK, &d)
	if d.Status != "ok" || d.Games != 1 || *d.Position != "mid" || len(d.Champions) != 1 {
		t.Errorf("league details at mid = %+v", d)
	}
	var roles struct {
		Roles []struct {
			Position    string
			Games, Wins int
		}
	}
	get("/api/players/1/details?view=league", http.StatusOK, &roles)
	if len(roles.Roles) != 5 || roles.Roles[2].Position != "mid" || roles.Roles[2].Games != 1 || roles.Roles[2].Wins != 1 {
		t.Errorf("league roles = %+v, want 5 lanes, mid with 1 game won", roles.Roles)
	}
	get("/api/players/1/games?view=league&position=mid", http.StatusOK, &list)
	if len(list.Games) != 1 {
		t.Errorf("league games at mid = %+v", list)
	}
	// No Riot account: the ranked view's status, whatever the role.
	get("/api/players/1/details?view=ranked&position=top", http.StatusOK, &d)
	if d.Status != "no_riot_account" {
		t.Errorf("ranked details at top without a Riot account = %+v", d)
	}
	var table struct {
		View, Status     string
		Position         *string
		Games            int
		MinChampionGames int
		Champions        []struct {
			ID, Name          string
			Games, Wins       int
			KDA               *float64
			CSPerMin          *float64
			KillParticipation *float64
			LaningLead        *float64
		}
	}
	get("/api/players/1/champions?view=league", http.StatusOK, &table)
	if table.View != "league" || table.Status != "ok" || deref(table.Position) != "mid" || table.Games != 1 ||
		table.MinChampionGames != 1 || len(table.Champions) != 1 {
		t.Fatalf("league champion table = %+v", table)
	}
	if c := table.Champions[0]; c.ID != "Ahri" || c.Games != 1 || c.Wins != 1 || *c.KDA != 7 || *c.CSPerMin != 8 ||
		*c.KillParticipation != 52 || c.LaningLead != nil {
		t.Errorf("Ahri's row = %+v", c)
	}
	get("/api/players/3/champions", http.StatusOK, &table)
	if table.Status != "no_games" || table.MinChampionGames != 10 || table.Champions == nil || len(table.Champions) != 0 {
		t.Errorf("ranked champion table of a linked player without games = %+v", table)
	}
	// The card never refuses a role: it answers what each view holds there.
	var card struct {
		Axes struct {
			League *struct {
				Position *string
				Games    int
			}
		}
		Overall struct {
			Position *string
			Status   string
		}
		Roles     map[string][]json.RawMessage
		Headlines map[string][]struct{ Key string }
		Form      *json.RawMessage
	}
	get("/api/players/1/card?position=top", http.StatusOK, &card)
	if card.Axes.League == nil || deref(card.Axes.League.Position) != "top" || card.Axes.League.Games != 0 ||
		deref(card.Overall.Position) != "top" || card.Overall.Status != "few_games" ||
		len(card.Roles["ranked"]) != 5 || len(card.Roles["league"]) != 5 ||
		card.Headlines["ranked"] == nil || len(card.Headlines["league"]) != 0 || card.Form != nil {
		t.Errorf("card at top = %+v", card)
	}
	get("/api/players/1/card", http.StatusOK, &card)
	if len(card.Headlines["league"]) != 4 || card.Headlines["league"][0].Key != "damageShare" {
		t.Errorf("league headlines at mid = %+v", card.Headlines)
	}
	var profile struct{ Card json.RawMessage }
	get("/api/players/1?position=mid", http.StatusOK, &profile)
	if !strings.Contains(string(profile.Card), `"headlines":{"ranked":[],"league":[{"key":"damageShare"`) {
		t.Errorf("profile card at mid = %s", profile.Card)
	}
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}
