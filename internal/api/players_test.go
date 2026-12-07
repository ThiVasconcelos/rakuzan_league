package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
)

func TestPlayers(t *testing.T) {
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	handler := New(conn, slog.New(slog.DiscardHandler), auth.Config{}, nil, time.Time{}, nil, nil, nil, nil)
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

	var noSeason map[string]string
	get("/api/players", http.StatusNotFound, &noSeason)
	if noSeason["error"] != codeSeasonNotFound {
		t.Errorf("no season: %v", noSeason)
	}

	// BBB beat AAA, so BBB leads the standings and the list; CCC, with no
	// game and only a pending player, ranks above AAA on game difference.
	for _, q := range []string{
		`INSERT INTO seasons (id, slug, name, timezone) VALUES (1, 's', 'Season', 'America/Sao_Paulo')`,
		`INSERT INTO teams (id, season_id, tag, name, color) VALUES (1, 1, 'AAA', 'Alpha', '#b8892f'),
			(2, 1, 'BBB', 'Bravo', '#2e6afe'), (3, 1, 'CCC', 'Charlie', '#2e6afe')`,
		`INSERT INTO stages (id, season_id, kind, number, best_of, starts_on) VALUES (1, 1, 'round', 1, 3, '2026-12-07')`,
		`INSERT INTO series (stage_id, team_a_id, team_b_id, score_a, score_b) VALUES (1, 1, 2, 0, 2)`,
		`INSERT INTO users (id, discord_id, name, created_at, last_login_at) VALUES (1, '1', 'u', '', '')`,
		`INSERT INTO players (id, nickname, riot_game_name, riot_tag_line, user_id) VALUES (1, 'Bulhões', 'bu', 'BR1', NULL),
			(2, 'Cenoura Milanesa', NULL, NULL, NULL), (3, 'Free Agent', NULL, NULL, 1), (4, 'Pending', NULL, NULL, NULL),
			(5, 'Reserva', NULL, NULL, NULL)`,
		`INSERT INTO roster_entries (team_id, player_id, position, is_president) VALUES (1, 1, 'top', 1), (2, 2, 'mid', 0),
			(2, 5, 'substitute', 0)`,
		`INSERT INTO roster_entries (team_id, player_id, position, status) VALUES (3, 4, 'jungle', 'pending')`,
		`INSERT INTO free_agents (season_id, player_id, status, created_at) VALUES (1, 3, 'approved', ''),
			(1, 4, 'pending', '')`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}

	var list struct {
		Teams   []map[string]any
		Players []map[string]any
	}
	get("/api/players", http.StatusOK, &list)
	var tags []any
	for _, team := range list.Teams {
		tags = append(tags, team["tag"])
	}
	if !reflect.DeepEqual(tags, []any{"BBB", "CCC", "AAA"}) {
		t.Errorf("team tags %v, want [BBB CCC AAA]", tags)
	}
	var ids []float64
	for _, p := range list.Players {
		ids = append(ids, p["id"].(float64))
	}
	if !reflect.DeepEqual(ids, []float64{2, 5, 1, 3}) {
		t.Fatalf("player ids %v, want [2 5 1 3]", ids)
	}
	if sub := list.Players[1]; sub["substitute"] != true || sub["position"] != nil {
		t.Errorf("substitute = %v", sub)
	}
	bulhoes := list.Players[2]
	for key, want := range map[string]any{
		"slug": "bulhoes", "nickname": "Bulhões", "riotId": "bu#BR1", "president": true, "freeAgent": false,
		"substitute": false, "linked": false, "status": "no_riot_account", "position": "top", "queue": nil, "rank": nil,
		"mainChampion": nil,
		// The Nota Rakuzan waits for championship games.
		"overall": map[string]any{"value": nil, "status": "no_games", "position": nil, "games": 0.0, "peers": 0.0},
	} {
		if got := bulhoes[key]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	wantTeam := map[string]any{"id": 1.0, "tag": "AAA", "name": "Alpha", "color": "#b8892f", "textColor": "#0c0c0e"}
	if !reflect.DeepEqual(bulhoes["team"], wantTeam) || !reflect.DeepEqual(list.Teams[2], wantTeam) {
		t.Errorf("team = %v and %v, want %v", bulhoes["team"], list.Teams[2], wantTeam)
	}
	if fa := list.Players[3]; fa["team"] != nil || fa["freeAgent"] != true || fa["slug"] != "free-agent" || fa["linked"] != true {
		t.Errorf("free agent = %v", fa)
	}
	// The role the Funções tab groups by: the roster lane before any
	// championship game; none for a free agent or a substitute without a
	// Riot account.
	noRole := map[string]any{"position": nil, "source": nil, "games": 0.0, "wins": 0.0, "share": nil, "champion": nil, "also": nil}
	for i, want := range []map[string]any{
		{"position": "mid", "source": "roster", "games": 0.0, "wins": 0.0, "share": nil, "champion": nil, "also": nil},
		noRole,
		{"position": "top", "source": "roster", "games": 0.0, "wins": 0.0, "share": nil, "champion": nil, "also": nil},
		noRole,
	} {
		if got := list.Players[i]["role"]; !reflect.DeepEqual(got, want) {
			t.Errorf("player %v role = %v, want %v", list.Players[i]["id"], got, want)
		}
	}

	var profile map[string]any
	get("/api/players/3", http.StatusOK, &profile)
	card, _ := profile["card"].(map[string]any)
	if profile["slug"] != "free-agent" || profile["freeAgent"] != true || profile["substitute"] != false ||
		profile["minGames"] != 15.0 || card["status"] != "no_riot_account" {
		t.Errorf("profile = %v", profile)
	}
	var sub map[string]any
	if get("/api/players/5", http.StatusOK, &sub); sub["substitute"] != true || sub["freeAgent"] != false {
		t.Errorf("substitute profile = %v", sub)
	}
	if ranks, _ := profile["ranks"].(map[string]any); ranks["solo"] != nil || profile["firstGame"] != nil {
		t.Errorf("profile extras = %v", profile)
	}
	// The champion list is the champion table (/champions), not the profile.
	if _, has := profile["champions"]; has {
		t.Errorf("profile still carries champions: %v", profile["champions"])
	}

	for path, want := range map[string]struct {
		status int
		code   string
	}{
		"/api/players/4":        {http.StatusNotFound, codePlayerNotFound}, // pending
		"/api/players/4/card":   {http.StatusNotFound, codePlayerNotFound}, // the card alone, too
		"/api/players/99":       {http.StatusNotFound, codePlayerNotFound},
		"/api/players/99/card":  {http.StatusNotFound, codePlayerNotFound},
		"/api/players/abc":      {http.StatusBadRequest, codeInvalidPlayerID},
		"/api/players/0":        {http.StatusBadRequest, codeInvalidPlayerID},
		"/api/players/abc/card": {http.StatusBadRequest, codeInvalidPlayerID},
	} {
		var body map[string]string
		get(path, want.status, &body)
		if body["error"] != want.code {
			t.Errorf("GET %s: error %q, want %q", path, body["error"], want.code)
		}
	}
}
