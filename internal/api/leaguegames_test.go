package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

const jdgVsMDPGames = jdgVsMDP + "/games"

// gamesRiot serves match details by ID; any other Riot call is a test bug.
type gamesRiot struct {
	ingest.Riot
	matches map[string]json.RawMessage
}

func (f *gamesRiot) Match(_ context.Context, id string) (json.RawMessage, error) {
	if raw, ok := f.matches[id]; ok {
		return raw, nil
	}
	return nil, riot.ErrNotFound
}

func (f *gamesRiot) Timeline(context.Context, string) (json.RawMessage, error) {
	return nil, riot.ErrNotFound
}

// rosterIDs returns a seeded team's approved players.
func (h *accountsHarness) rosterIDs(team string) []int64 {
	h.t.Helper()
	rows, err := h.db.Query(`SELECT player_id FROM roster_entries WHERE team_id = ? AND status = 'approved' ORDER BY player_id`, team)
	if err != nil {
		h.t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		out = append(out, id)
	}
	return out
}

// scoreboardJSON is a typed JDG vs MDP game won by JDG, champion keys 1 to
// 10 (Annie, Olaf, Galio, Twisted Fate, Xin Zhao, Urgot, LeBlanc,
// Vladimir, Fiddlesticks, Kayle).
func (h *accountsHarness) scoreboardJSON(champion int) string {
	var players []string
	lanes := []string{"top", "jungle", "mid", "bot", "support"}
	for side, team := range []string{jdgID, mdpID} {
		for i, id := range h.rosterIDs(team)[:5] {
			key := 1 + i + 5*side
			if key == 1 {
				key = champion
			}
			players = append(players, fmt.Sprintf(`{"playerId": %d, "teamId": %s, "position": %q, "championId": %d,
				"kills": 2, "deaths": 3, "assists": 4, "cs": 200, "gold": 10000, "damage": 15000, "visionScore": 20}`,
				id, team, lanes[i], key))
		}
	}
	return fmt.Sprintf(`{"blueTeamId": %s, "winnerTeamId": %s, "duration": 1800, "playedAt": null, "players": [%s]}`,
		jdgID, jdgID, strings.Join(players, ","))
}

func TestAdminGamesAccess(t *testing.T) {
	h := newAdminHarness(t)
	if status, _ := h.send(http.MethodPut, jdgVsMDP+"/result", `{"scoreA": 2, "scoreB": 1}`, h.nelly); status != http.StatusNoContent {
		t.Fatal("result not recorded")
	}
	if status, body := h.send(http.MethodPut, jdgVsMDPGames+"/1/scoreboard", h.scoreboardJSON(1), h.nelly); status != http.StatusOK {
		t.Fatalf("game 1 = %d %v", status, body)
	}
	// Every game write, each refused below without touching game 1.
	writes := []struct{ method, path, body string }{
		{http.MethodPut, jdgVsMDPGames + "/2/scoreboard", h.scoreboardJSON(1)},
		{http.MethodPut, jdgVsMDPGames + "/1/match", `{"matchId": "BR1_77"}`},
		{http.MethodDelete, jdgVsMDPGames + "/1", ""},
	}
	for _, tt := range []struct {
		name    string
		session *http.Cookie
		status  int
		code    string
	}{
		{"signed out", nil, http.StatusUnauthorized, codeUnauthorized},
		{"not an admin", h.other, http.StatusForbidden, codeForbidden},
		{"admin", h.nelly, http.StatusOK, ""},
	} {
		for _, path := range []string{jdgVsMDPGames, "/api/admin/champions"} {
			status, body := h.send(http.MethodGet, path, "", tt.session)
			if status != tt.status || tt.code != "" && body["error"] != tt.code {
				t.Errorf("%s: GET %s = %d %v, want %d %s", tt.name, path, status, body, tt.status, tt.code)
			}
		}
		if tt.code == "" {
			continue
		}
		for _, w := range writes {
			if status, body := h.send(w.method, w.path, w.body, tt.session); status != tt.status || body["error"] != tt.code {
				t.Errorf("%s: %s %s = %d %v, want %d %s", tt.name, w.method, w.path, status, body, tt.status, tt.code)
			}
		}
	}
	// A write from another site, or not as JSON, is refused before anything else.
	for _, tt := range []struct{ site, contentType string }{{"cross-site", "application/json"}, {"same-origin", "text/plain"}} {
		for _, w := range writes {
			req := httptest.NewRequest(w.method, w.path, strings.NewReader(w.body))
			req.Header.Set("Content-Type", tt.contentType)
			req.Header.Set("Sec-Fetch-Site", tt.site)
			if resp := h.do(req, h.nelly); resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnsupportedMediaType {
				t.Errorf("%s %s: %s %s = %d", tt.site, tt.contentType, w.method, w.path, resp.StatusCode)
			}
		}
	}
	if n := h.count(`SELECT COUNT(*) FROM series_games WHERE number = 1 AND match_id IS NULL`); n != 1 ||
		h.count(`SELECT COUNT(*) FROM series_games`) != 1 {
		t.Error("refused requests changed the games")
	}
	if n := h.count(`SELECT COUNT(*) FROM audit_log WHERE action LIKE 'series.game.%'`); n != 1 {
		t.Errorf("%d game audit entries, want the one write that went through", n)
	}
}

func TestAdminScoreboard(t *testing.T) {
	h := newAdminHarness(t)
	if status, body := h.send(http.MethodPut, jdgVsMDP+"/result", `{"scoreA": 2, "scoreB": 1}`, h.nelly); status != http.StatusNoContent {
		t.Fatalf("result = %d %v", status, body)
	}
	for _, tt := range []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"bad series id", http.MethodGet, "/api/admin/series/x/games", "", http.StatusBadRequest, codeInvalidSeriesID},
		{"unknown series", http.MethodGet, "/api/admin/series/999/games", "", http.StatusNotFound, "series_not_found"},
		{"bad game number", http.MethodPut, jdgVsMDPGames + "/x/scoreboard", h.scoreboardJSON(1), http.StatusBadRequest, codeInvalidGameNumber},
		{"game 0", http.MethodPut, jdgVsMDPGames + "/0/scoreboard", h.scoreboardJSON(1), http.StatusBadRequest, codeInvalidGameNumber},
		{"beyond the best-of", http.MethodPut, jdgVsMDPGames + "/4/scoreboard", h.scoreboardJSON(1), http.StatusBadRequest, codeInvalidGameNumber},
		{"unknown champion", http.MethodPut, jdgVsMDPGames + "/1/scoreboard", h.scoreboardJSON(99999), http.StatusBadRequest, "invalid_scoreboard"},
		{"unknown field", http.MethodPut, jdgVsMDPGames + "/1/scoreboard", `{"winner": 1}`, http.StatusBadRequest, codeInvalidBody},
		{"a series without a result", http.MethodPut, mkoiVsKONO + "/games/1/scoreboard", h.scoreboardJSON(1), http.StatusConflict, "series_not_played"},
		{"delete a missing game", http.MethodDelete, jdgVsMDPGames + "/2", "", http.StatusNotFound, "game_not_found"},
	} {
		status, body := h.send(tt.method, tt.path, tt.body, h.nelly)
		if status != tt.status || body["error"] != tt.code {
			t.Errorf("%s: %d %v, want %d %s", tt.name, status, body, tt.status, tt.code)
		}
	}

	status, game := h.send(http.MethodPut, jdgVsMDPGames+"/1/scoreboard", h.scoreboardJSON(1), h.nelly)
	if status != http.StatusOK {
		t.Fatalf("scoreboard = %d %v", status, game)
	}
	players := game["players"].([]any)
	top := players[0].(map[string]any)
	if game["source"] != "manual" || game["matchId"] != nil || len(players) != 10 ||
		top["champion"].(map[string]any)["name"] != "Annie" || top["killParticipation"] != 60.0 || top["damageShare"] != 20.0 {
		t.Errorf("game = %v", game)
	}
	_, list := h.send(http.MethodGet, jdgVsMDPGames, "", h.nelly)
	if games := list["games"].([]any); len(games) != 1 || games[0].(map[string]any)["number"] != 1.0 {
		t.Errorf("games = %v", list)
	}
	// The same games, public, for the game page; the season counts them.
	// Standouts: withheld while the series' MVP poll is open (the result
	// opened it), then none — one game's players at each position give no
	// league means.
	status, public := h.send(http.MethodGet, "/api/series/1/games", "", nil)
	if status != http.StatusOK || len(public["games"].([]any)) != 1 || public["standoutsHidden"] != "poll_open" ||
		public["games"].([]any)[0].(map[string]any)["standouts"] != nil {
		t.Errorf("public games with the poll open = %d standoutsHidden %v", status, public["standoutsHidden"])
	}
	if _, err := h.db.Exec(`UPDATE mvp_polls SET closes_at = '2000-01-01T00:00:00Z' WHERE series_id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, public = h.send(http.MethodGet, "/api/series/1/games", "", nil); public["standoutsHidden"] != nil ||
		public["games"].([]any)[0].(map[string]any)["standouts"] != nil {
		t.Errorf("with the poll closed: standoutsHidden = %v, want null and no standout", public["standoutsHidden"])
	}
	if status, body := h.send(http.MethodGet, "/api/series/999/games", "", nil); status != http.StatusNotFound || body["error"] != "series_not_found" {
		t.Errorf("public unknown series = %d %v", status, body)
	}
	_, season := h.send(http.MethodGet, "/api/season", "", nil)
	counts := map[float64]float64{}
	for _, st := range season["stages"].([]any) {
		for _, se := range st.(map[string]any)["series"].([]any) {
			counts[se.(map[string]any)["id"].(float64)] = se.(map[string]any)["games"].(float64)
		}
	}
	if counts[1] != 1 || counts[2] != 0 {
		t.Errorf("season game counts = %v, want series 1 with 1", counts)
	}
	if status, _ := h.send(http.MethodDelete, jdgVsMDPGames+"/1", "", h.nelly); status != http.StatusNoContent {
		t.Errorf("delete = %d", status)
	}
	for _, action := range []string{"series.game.scoreboard", "series.game.delete"} {
		if n := h.count(`SELECT COUNT(*) FROM audit_log WHERE action = ? AND subject = 'series:1'`, action); n != 1 {
			t.Errorf("%d %s entries", n, action)
		}
	}

	_, champs := h.send(http.MethodGet, "/api/admin/champions", "", h.nelly)
	first := champs["champions"].([]any)[0].(map[string]any)
	if first["key"] != 266.0 || first["id"] != "Aatrox" || first["name"] != "Aatrox" {
		t.Errorf("first champion = %v", first)
	}
}

func TestAdminAttachMatch(t *testing.T) {
	h := newAdminHarness(t)
	if status, _ := h.send(http.MethodPut, jdgVsMDP+"/result", `{"scoreA": 2, "scoreB": 0}`, h.nelly); status != http.StatusNoContent {
		t.Fatal("result not recorded")
	}
	// Without the Riot API.
	status, body := h.send(http.MethodPut, jdgVsMDPGames+"/1/match", `{"matchId": "BR1_77"}`, h.nelly)
	if status != http.StatusServiceUnavailable || body["error"] != "riot_unavailable" {
		t.Errorf("no Riot: %d %v", status, body)
	}

	// A match of JDG against GEN, not MDP.
	if _, err := h.db.Exec(`UPDATE players SET puuid = 'p' || id`); err != nil {
		t.Fatal(err)
	}
	var participants []string
	for side, team := range []string{jdgID, genID} {
		for i, id := range h.rosterIDs(team)[:5] {
			participants = append(participants, fmt.Sprintf(`{"puuid": "p%d", "teamId": %d, "teamPosition": %q,
				"championId": %d, "win": %v, "timePlayed": 1900, "kills": 1, "deaths": 1, "assists": 1}`,
				id, 100*(side+1), []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "UTILITY"}[i], 1+i+5*side, side == 0))
		}
	}
	fake := &gamesRiot{matches: map[string]json.RawMessage{"BR1_77": json.RawMessage(fmt.Sprintf(
		`{"info": {"queueId": 0, "mapId": 11, "gameDuration": 1900, "gameStartTimestamp": %d,
		"endOfGameResult": "GameComplete", "participants": [%s]}}`,
		time.Date(2026, 12, 12, 22, 0, 0, 0, time.UTC).UnixMilli(), strings.Join(participants, ",")))}}
	h.s.ingest = ingest.New(h.db, fake, slog.New(slog.DiscardHandler), time.Now())
	for _, tt := range []struct {
		name, body string
		status     int
		code       string
	}{
		{"bad match ID", `{"matchId": "NA1_77"}`, http.StatusBadRequest, "invalid_match_id"},
		{"a plain custom game", `{"matchId": "BR1_78"}`, http.StatusNotFound, "match_not_found"},
		{"not between the two teams", `{"matchId": "br1_77"}`, http.StatusConflict, "roster_mismatch"},
	} {
		status, body := h.send(http.MethodPut, jdgVsMDPGames+"/1/match", tt.body, h.nelly)
		if status != tt.status || body["error"] != tt.code {
			t.Errorf("%s: %d %v, want %d %s", tt.name, status, body, tt.status, tt.code)
		}
	}
	if n := h.count(`SELECT COUNT(*) FROM series_games`); n != 0 {
		t.Errorf("%d games written by refused attaches", n)
	}
}

// A game file (the client's match export) previews, then stores a game;
// an unknown Riot ID is a problem that stores nothing.
func TestAdminGameFile(t *testing.T) {
	h := newAdminHarness(t)
	if status, _ := h.send(http.MethodPut, jdgVsMDP+"/result", `{"scoreA": 2, "scoreB": 1}`, h.nelly); status != http.StatusNoContent {
		t.Fatal("result not recorded")
	}
	ids := map[string]string{}
	for _, team := range []string{jdgID, mdpID} {
		for _, id := range h.rosterIDs(team)[:5] {
			name := fmt.Sprintf("Player %d", id)
			if _, err := h.db.Exec(`UPDATE players SET riot_game_name = ?, riot_tag_line = 'tag', puuid = NULL WHERE id = ?`, name, id); err != nil {
				t.Fatal(err)
			}
			ids[team] += fmt.Sprintf(`,%d:%s`, id, name)
		}
	}
	file := func(stranger bool) string {
		var parts, who []string
		n := 0
		lanes := []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "BOTTOM"}
		roles := []string{"SOLO", "NONE", "SOLO", "DUO_CARRY", "DUO_SUPPORT"}
		for side, team := range []string{jdgID, mdpID} {
			for i, id := range h.rosterIDs(team)[:5] {
				n++
				name := fmt.Sprintf("Player %d", id)
				if stranger && n == 7 {
					name = "Stranger"
				}
				parts = append(parts, fmt.Sprintf(`{"participantId": %d, "teamId": %d, "championId": %d, "stats": {"win": %t, "kills": 2, "deaths": 3,
					"assists": 4, "totalMinionsKilled": 180, "neutralMinionsKilled": 20, "goldEarned": 10000, "totalDamageDealtToChampions": 15000,
					"visionScore": 20}, "timeline": {"lane": %q, "role": %q}}`, n, 100+100*side, n, side == 0, lanes[i], roles[i]))
				who = append(who, fmt.Sprintf(`{"participantId": %d, "player": {"puuid": "", "gameName": %q, "tagLine": "tag"}}`, n, name))
			}
		}
		return fmt.Sprintf(`{"gameId": 7001, "gameDuration": 1935, "gameCreation": 1797112800000, "gameType": "CUSTOM_GAME",
			"participants": [%s], "participantIdentities": [%s]}`, strings.Join(parts, ","), strings.Join(who, ","))
	}
	path := jdgVsMDPGames + "/1/file"
	status, body := h.send(http.MethodPost, path+"?preview=1", file(false), h.nelly)
	if status != http.StatusOK || body["saved"] != false || len(body["problems"].([]any)) != 0 ||
		len(body["game"].(map[string]any)["players"].([]any)) != 10 || h.count(`SELECT COUNT(*) FROM series_games`) != 0 {
		t.Fatalf("preview = %d %v", status, body)
	}
	status, body = h.send(http.MethodPost, path, file(true), h.nelly)
	if status != http.StatusConflict || body["error"] != "game_file_mismatch" || len(body["problems"].([]any)) != 1 ||
		body["problems"].([]any)[0].(map[string]any)["riotId"] != "Stranger#tag" || h.count(`SELECT COUNT(*) FROM series_games`) != 0 {
		t.Errorf("stranger = %d %v", status, body)
	}
	status, body = h.send(http.MethodPost, path, file(false), h.nelly)
	if status != http.StatusOK || body["saved"] != true || h.count(`SELECT COUNT(*) FROM series_games WHERE number = 1 AND match_id IS NULL`) != 1 {
		t.Fatalf("save = %d %v", status, body)
	}
	if n := h.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'series.game.file' AND subject = 'series:1'`); n != 1 {
		t.Errorf("%d audit entries, want 1", n)
	}
	for _, tt := range []struct {
		name, body string
		status     int
		code       string
	}{
		{"not a file", `{"hello": 1}`, http.StatusBadRequest, "invalid_game_file"},
		{"not json", `nope`, http.StatusBadRequest, "invalid_game_file"},
		{"beyond the best-of", file(false), http.StatusBadRequest, codeInvalidGameNumber},
	} {
		p := path
		if tt.name == "beyond the best-of" {
			p = jdgVsMDPGames + "/4/file"
		}
		if status, body := h.send(http.MethodPost, p, tt.body, h.nelly); status != tt.status || body["error"] != tt.code {
			t.Errorf("%s: %d %v, want %d %s", tt.name, status, body, tt.status, tt.code)
		}
	}
	if status, _ := h.send(http.MethodPost, path, file(false), h.other); status != http.StatusForbidden {
		t.Errorf("not an admin: %d, want 403", status)
	}
}
