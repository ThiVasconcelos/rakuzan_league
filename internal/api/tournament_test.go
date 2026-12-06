package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
	"github.com/ThiVasconcelos/rakuzan_league/internal/tournament"
)

const testGames = "/api/admin/test-games"

// tournamentRiot is Riot's stub for the API: ids 1 and 2, codes
// BR-STUB-1, BR-STUB-2…, no game and no lobby event; matches as gamesRiot.
type tournamentRiot struct {
	gamesRiot
	codes int
}

func (f *tournamentRiot) AccountByRiotID(context.Context, string, string) (riot.Account, error) {
	return riot.Account{}, riot.ErrNotFound
}

func (f *tournamentRiot) RegisterProvider(context.Context, string, string) (int64, error) {
	return 1, nil
}

func (f *tournamentRiot) RegisterTournament(context.Context, int64, string) (int64, error) {
	return 2, nil
}

func (f *tournamentRiot) CreateCodes(context.Context, int64, int, riot.CodeParams) ([]string, error) {
	f.codes++
	return []string{fmt.Sprintf("BR-STUB-%d", f.codes)}, nil
}

func (f *tournamentRiot) GamesByCode(context.Context, string) ([]riot.TournamentGame, error) {
	return nil, riot.ErrStubGames
}

func (f *tournamentRiot) LobbyEvents(context.Context, string) ([]riot.LobbyEvent, error) {
	return []riot.LobbyEvent{}, nil
}

// stubTournament turns codes on in stub mode, with the ranked fixture of
// internal/tournament (BR1_3300000001) and the same game on ARAM
// (BR1_3300000002).
func (h *accountsHarness) stubTournament() {
	h.t.Helper()
	raw, err := os.ReadFile("../tournament/testdata/ranked_match.json")
	if err != nil {
		h.t.Fatal(err)
	}
	aram := strings.Replace(string(raw), `"mapId": 11`, `"mapId": 12`, 1)
	f := &tournamentRiot{gamesRiot: gamesRiot{matches: map[string]json.RawMessage{
		"BR1_3300000001": raw, "BR1_3300000002": json.RawMessage(aram)}}}
	log := slog.New(slog.DiscardHandler)
	h.s.tournament = tournament.New(h.db, log, f, ingest.New(h.db, f, log, time.Time{}), riot.TournamentStub,
		"http://localhost:5173")
}

func TestTournamentAccess(t *testing.T) {
	h := newAdminHarness(t)
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/api/admin/tournament", ""},
		{http.MethodPost, jdgVsMDP + "/games/1/code", ""},
		{http.MethodGet, testGames, ""},
		{http.MethodPost, testGames, `{"name": "x", "sides": [[], []]}`},
		{http.MethodGet, testGames + "/1", ""},
		{http.MethodDelete, testGames + "/1", ""},
		{http.MethodPut, testGames + "/1/match", `{"matchId": "BR1_1"}`},
		{http.MethodPost, testGames + "/1/code", ""},
	}
	for _, rt := range routes {
		for _, tt := range []struct {
			name    string
			session *http.Cookie
			status  int
			code    string
		}{
			{"signed out", nil, http.StatusUnauthorized, codeUnauthorized},
			{"not an admin", h.other, http.StatusForbidden, codeForbidden},
		} {
			if status, body := h.send(rt.method, rt.path, rt.body, tt.session); status != tt.status || body["error"] != tt.code {
				t.Errorf("%s %s %s: %d %v, want %d %s", tt.name, rt.method, rt.path, status, body, tt.status, tt.code)
			}
		}
		if rt.method == http.MethodGet {
			continue
		}
		// A write from another site, or not declared JSON, is refused first.
		for _, tt := range []struct {
			site, contentType string
			status            int
		}{
			{"cross-site", "application/json", http.StatusForbidden},
			{"same-origin", "text/plain", http.StatusUnsupportedMediaType},
		} {
			req := httptest.NewRequest(rt.method, rt.path, strings.NewReader(rt.body))
			req.Header.Set("Content-Type", tt.contentType)
			req.Header.Set("Sec-Fetch-Site", tt.site)
			if resp := h.do(req, h.nelly); resp.StatusCode != tt.status {
				t.Errorf("%s %s %s %s: %d, want %d", tt.site, tt.contentType, rt.method, rt.path, resp.StatusCode, tt.status)
			}
		}
	}
	if n := h.count(`SELECT (SELECT COUNT(*) FROM test_games) + (SELECT COUNT(*) FROM tournament_codes)`); n != 0 {
		t.Errorf("%d rows written by refused requests", n)
	}
}

func TestTournamentCallback(t *testing.T) {
	h := newAdminHarness(t)
	h.stubTournament()
	if status, _ := h.send(http.MethodPost, jdgVsMDP+"/games/1/code", "", h.nelly); status != http.StatusCreated {
		t.Fatalf("code not created: %d", status)
	}
	callback := func(contentType, body string) int {
		// Riot calls it: no session, no fetch metadata, any content type.
		req := httptest.NewRequest(http.MethodPost, tournament.CallbackPath, strings.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		return h.do(req).StatusCode
	}
	riotBody := `{"startTime": 1797112800000, "shortCode": "%s", "metaData": "{\"series\":1,\"game\":1}",
		"gameId": 3310192592, "gameName": "x", "gameType": "Practice", "gameMap": 11, "gameMode": "CLASSIC", "region": "BR1"}`
	for _, tt := range []struct {
		name, contentType, body string
		status                  int
	}{
		{"unknown code", "application/json", fmt.Sprintf(riotBody, "BR-NOPE"), http.StatusOK},
		{"known code", "application/json", fmt.Sprintf(riotBody, "BR-STUB-1"), http.StatusOK},
		{"replayed, as text", "text/plain", fmt.Sprintf(riotBody, "BR-STUB-1"), http.StatusOK},
		// Junk is answered 200 too, so Riot never retries it, and changes nothing.
		{"not JSON", "application/json", `shortCode=BR-NOPE`, http.StatusOK},
		{"empty", "", "", http.StatusOK},
		{"a code that is not a string", "application/json", `{"shortCode": 5}`, http.StatusOK},
		{"an empty code", "application/json", `{"shortCode": ""}`, http.StatusOK},
		{"over 16 KiB", "application/json", `{"shortCode": "` + strings.Repeat("x", 17<<10) + `"}`, http.StatusOK},
	} {
		if status := callback(tt.contentType, tt.body); status != tt.status {
			t.Errorf("%s: %d, want %d", tt.name, status, tt.status)
		}
	}
	if n := h.count(`SELECT COUNT(*) FROM tournament_codes WHERE code = 'BR-STUB-1' AND callback_at IS NOT NULL`); n != 1 {
		t.Error("the known code's callback opened no watch")
	}
	if n := h.count(`SELECT COUNT(*) FROM tournament_code_games`); n != 0 {
		t.Error("a callback attached a match from its own word")
	}
	if resp := h.do(httptest.NewRequest(http.MethodGet, tournament.CallbackPath, nil)); resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET callback = %d, want 405", resp.StatusCode)
	}
}

func TestTournamentOff(t *testing.T) {
	h := newAdminHarness(t)
	status, body := h.send(http.MethodGet, "/api/admin/tournament", "", h.nelly)
	if want := map[string]any{"mode": "off", "providerId": nil, "tournamentId": nil, "testTournamentId": nil,
		"codes": []any{}}; status != http.StatusOK || !jsonEqual(body, want) {
		t.Errorf("GET tournament = %d %v", status, body)
	}
	for _, tt := range []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"series code", http.MethodPost, jdgVsMDP + "/games/1/code", "", http.StatusConflict, "tournament_off"},
		{"bad test game", http.MethodPost, testGames, `{"name": "", "sides": [[], []]}`, http.StatusBadRequest, "invalid_test_game"},
		{"unknown field", http.MethodPost, testGames, `{"name": "x", "teams": []}`, http.StatusBadRequest, codeInvalidBody},
		{"bad test game id", http.MethodGet, testGames + "/x", "", http.StatusBadRequest, codeInvalidTestGameID},
		{"unknown test game", http.MethodGet, testGames + "/9", "", http.StatusNotFound, "test_game_not_found"},
		{"unknown test game delete", http.MethodDelete, testGames + "/9", "", http.StatusNotFound, "test_game_not_found"},
	} {
		if status, body := h.send(tt.method, tt.path, tt.body, h.nelly); status != tt.status || body["error"] != tt.code {
			t.Errorf("%s: %d %v, want %d %s", tt.name, status, body, tt.status, tt.code)
		}
	}

	// Test games work without Riot; a match needs the key, a code the mode.
	pitbull := h.playerID("Pitbull")
	status, body = h.send(http.MethodPost, testGames,
		fmt.Sprintf(`{"name": "Teste", "sides": [[{"playerId": %d}], [{"riotId": "Nova#BR1"}]]}`, pitbull), h.nelly)
	if status != http.StatusCreated {
		t.Fatalf("create = %d %v", status, body)
	}
	id := int64(body["id"].(float64))
	want := map[string]any{"id": float64(id), "name": "Teste", "createdAt": body["createdAt"],
		"createdBy": map[string]any{"id": float64(1), "name": "Nelly"},
		"sides": []any{
			[]any{map[string]any{"playerId": float64(pitbull), "nickname": "Pitbull", "riotId": body["sides"].([]any)[0].([]any)[0].(map[string]any)["riotId"], "linked": true}},
			[]any{map[string]any{"playerId": nil, "nickname": nil, "riotId": "Nova#BR1", "linked": false}},
		},
		"code": nil, "match": nil, "lines": []any{}, "lobbyEvents": nil}
	if !jsonEqual(body, want) {
		t.Errorf("created = %v\nwant      %v", body, want)
	}
	path := fmt.Sprintf("%s/%d", testGames, id)
	if status, body := h.send(http.MethodPut, path+"/match", `{"matchId": "BR1_3300000001"}`, h.nelly); status != http.StatusServiceUnavailable ||
		body["error"] != "riot_unavailable" {
		t.Errorf("match without Riot = %d %v", status, body)
	}
	if status, body := h.send(http.MethodPost, path+"/code", "", h.nelly); status != http.StatusConflict || body["error"] != "tournament_off" {
		t.Errorf("code off = %d %v", status, body)
	}
	if status, body := h.send(http.MethodGet, testGames, "", h.nelly); status != http.StatusOK || len(body["testGames"].([]any)) != 1 {
		t.Errorf("list = %d %v", status, body)
	}
	if status, _ := h.send(http.MethodDelete, path, "", h.nelly); status != http.StatusNoContent {
		t.Errorf("delete = %d", status)
	}
	if n := h.count(`SELECT COUNT(*) FROM audit_log WHERE action IN ('test_game.create', 'test_game.delete')`); n != 2 {
		t.Errorf("%d audit entries, want the create and the delete", n)
	}
}

func TestTournamentStub(t *testing.T) {
	h := newAdminHarness(t)
	h.stubTournament()
	for _, tt := range []struct {
		name, path string
		status     int
		code       string
	}{
		{"game 4 of a best of 3", jdgVsMDP + "/games/4/code", http.StatusBadRequest, codeInvalidGameNumber},
		{"unknown series", "/api/admin/series/999/games/1/code", http.StatusNotFound, "series_not_found"},
		{"playoff sides undecided", semifinalSeries + "/games/1/code", http.StatusConflict, "sides_undecided"},
	} {
		if status, body := h.send(http.MethodPost, tt.path, "", h.nelly); status != tt.status || body["error"] != tt.code {
			t.Errorf("%s: %d %v, want %d %s", tt.name, status, body, tt.status, tt.code)
		}
	}
	status, body := h.send(http.MethodPost, jdgVsMDP+"/games/2/code", "", h.nelly)
	if status != http.StatusCreated {
		t.Fatalf("code = %d %v", status, body)
	}
	code := body["code"].(map[string]any)
	if code["code"] != "BR-STUB-1" || code["mode"] != "stub" || code["seriesId"] != float64(1) || code["game"] != float64(2) ||
		!jsonEqual(code["games"], []any{}) || code["superseded"] != false {
		t.Errorf("code = %v", code)
	}
	// Only Pitbull has a linked account in the harness: everyone else on
	// both rosters is listed.
	unlinked := h.count(`SELECT COUNT(*) FROM roster_entries r JOIN players p ON p.id = r.player_id
		WHERE r.team_id IN (?, ?) AND r.status = 'approved' AND p.puuid IS NULL`, jdgID, mdpID)
	if missing := body["missing"].([]any); unlinked == 0 || len(missing) != unlinked {
		t.Errorf("%d missing, want %d", len(missing), unlinked)
	}
	// A game the code played, as a real one records it.
	if _, err := h.db.Exec(`INSERT INTO tournament_code_games (code, match_id, played_at, complete, winner_team_id)
		VALUES ('BR-STUB-1', 'BR1_77', '2026-12-12T21:00:00Z', 1, ?)`, jdgID); err != nil {
		t.Fatal(err)
	}
	status, body = h.send(http.MethodGet, "/api/admin/tournament", "", h.nelly)
	if status != http.StatusOK || body["mode"] != "stub" || body["providerId"] != float64(1) || body["tournamentId"] != float64(2) ||
		body["testTournamentId"] != nil || len(body["codes"].([]any)) != 1 {
		t.Errorf("GET tournament = %d %v", status, body)
	} else if games := body["codes"].([]any)[0].(map[string]any)["games"]; !jsonEqual(games, []any{map[string]any{
		"matchId": "BR1_77", "playedAt": "2026-12-12T21:00:00Z", "complete": true, "winnerTeamId": float64(1),
		"attachedAt": nil, "game": nil}}) {
		t.Errorf("code games = %v", games)
	}
	if n := h.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'tournament.code' AND subject = 'series:1'`); n != 1 {
		t.Errorf("%d audit entries for the code", n)
	}

	// A test game reads a ranked match as a championship game would: the
	// lines of league players (Pitbull played blue top), not of strangers.
	pitbull := h.playerID("Pitbull")
	if _, err := h.db.Exec(`UPDATE players SET puuid = 'fixture-puuid-01' WHERE id = ?`, pitbull); err != nil {
		t.Fatal(err)
	}
	_, body = h.send(http.MethodPost, testGames, `{"name": "Ranked", "sides": [[], []]}`, h.nelly)
	path := fmt.Sprintf("%s/%v", testGames, body["id"])
	for _, tt := range []struct {
		name, matchID string
		status        int
		code          string
	}{
		{"bad match ID", "NA1_1", http.StatusBadRequest, "invalid_match_id"},
		{"unknown match", "BR1_9", http.StatusNotFound, "match_not_found"},
		{"ARAM", "BR1_3300000002", http.StatusConflict, "match_not_rift"},
	} {
		if status, body := h.send(http.MethodPut, path+"/match", fmt.Sprintf(`{"matchId": %q}`, tt.matchID), h.nelly); status != tt.status ||
			body["error"] != tt.code {
			t.Errorf("%s: %d %v, want %d %s", tt.name, status, body, tt.status, tt.code)
		}
	}
	status, body = h.send(http.MethodPut, path+"/match", `{"matchId": "3300000001"}`, h.nelly)
	if status != http.StatusOK {
		t.Fatalf("match = %d %v", status, body)
	}
	if want := map[string]any{"matchId": "BR1_3300000001", "queueId": float64(420), "duration": float64(1845),
		"winner": "blue", "playedAt": "2026-12-04T22:00:00Z", "attachedAt": body["match"].(map[string]any)["attachedAt"]}; !jsonEqual(body["match"], want) {
		t.Errorf("match = %v", body["match"])
	}
	lines := body["lines"].([]any)
	top := lines[0].(map[string]any)
	if want := map[string]any{"playerId": float64(pitbull), "nickname": "Pitbull", "riotId": nil, "side": "blue", "win": true, "position": "top",
		"champion": top["champion"], "kills": float64(3), "deaths": float64(2), "assists": float64(6), "cs": float64(218),
		"gold": float64(12000), "damage": float64(18000), "visionScore": float64(20),
		"killParticipation": 40.9, "damageShare": 20.9}; len(lines) != 1 || !jsonEqual(top, want) {
		t.Errorf("%d lines, top = %v", len(lines), top)
	}
	if champion := top["champion"].(map[string]any); champion["id"] != "Aatrox" {
		t.Errorf("champion = %v", champion)
	}

	status, body = h.send(http.MethodPost, path+"/code", "", h.nelly)
	if status != http.StatusCreated || body["code"].(map[string]any)["testGameId"] == nil {
		t.Fatalf("test code = %d %v", status, body)
	}
	status, body = h.send(http.MethodGet, path, "", h.nelly)
	if status != http.StatusOK || body["code"].(map[string]any)["code"] != "BR-STUB-2" || !jsonEqual(body["lobbyEvents"], []any{}) {
		t.Errorf("test game = %d %v", status, body)
	}
	if n := h.count(`SELECT COUNT(*) FROM audit_log WHERE action IN ('test_game.match', 'test_game.code')`); n != 2 {
		t.Errorf("%d audit entries, want the match and the code", n)
	}
}
