package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/accounts"
	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// accountsRiot is a fake Riot for the account flows: nova#br1 plays on BR,
// gringo#na1 on NA, and every account shows profile icon icon.
type accountsRiot struct{ icon int }

func (f *accountsRiot) AccountByRiotID(_ context.Context, gameName, tagLine string) (riot.Account, error) {
	switch strings.ToLower(gameName + "#" + tagLine) {
	case "nova#br1":
		return riot.Account{PUUID: "p-nova", GameName: "Nova", TagLine: "BR1"}, nil
	case "gringo#na1":
		return riot.Account{PUUID: "p-gringo", GameName: "gringo", TagLine: "NA1"}, nil
	}
	return riot.Account{}, riot.ErrNotFound
}

func (f *accountsRiot) Region(_ context.Context, puuid string) (string, error) {
	if puuid == "p-gringo" {
		return "na1", nil
	}
	return riot.Platform, nil
}

func (f *accountsRiot) Summoner(context.Context, string) (riot.Summoner, error) {
	return riot.Summoner{ProfileIconID: f.icon}, nil
}

// accountsHarness is the API over the seeded 2026/27 season, Pitbull linked
// to his Riot account, with nelly and other signed in; admins are Discord
// IDs with the admin role.
type accountsHarness struct {
	*authHarness
	riot         *accountsRiot
	nelly, other *http.Cookie
}

func newAccountsHarness(t *testing.T, riotOn bool, admins ...string) *accountsHarness {
	h := &accountsHarness{authHarness: newAuthHarness(t, "http://localhost:5173", admins...), riot: &accountsRiot{icon: 4012}}
	seed, err := league.ReadSeedFile("../../seed/season-2026-27.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(t.Context(), h.db, false); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`UPDATE players SET puuid = 'p-pitbull' WHERE nickname = 'Pitbull'`); err != nil {
		t.Fatal(err)
	}
	if riotOn {
		h.s.accounts = accounts.New(h.db, h.riot)
	}
	// The tavern tests were written against a 300 starting balance (the
	// league plays with 1,000 since 2026-12-06).
	rules := bets.DefaultRules()
	rules.StartingBalance = 300
	h.s.bets = bets.New(h.db, rules)
	h.nelly = h.signIn()
	h.discord.user = map[string]any{"id": otherID, "username": "other", "global_name": "Other", "avatar": nil}
	h.other = h.signIn()
	return h
}

// send makes a same-origin JSON request and decodes the JSON answer, if any.
func (h *accountsHarness) send(method, path, body string, session *http.Cookie) (int, map[string]any) {
	h.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	var cookies []*http.Cookie
	if session != nil {
		cookies = append(cookies, session)
	}
	resp := h.do(req, cookies...)
	var out map[string]any
	if resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			h.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return resp.StatusCode, out
}

func (h *accountsHarness) playerID(nickname string) int64 {
	h.t.Helper()
	var id int64
	if err := h.db.QueryRow(`SELECT id FROM players WHERE nickname = ?`, nickname).Scan(&id); err != nil {
		h.t.Fatal(err)
	}
	return id
}

func TestClaimByIconCheck(t *testing.T) {
	h := newAccountsHarness(t, true)
	pitbull := h.playerID("Pitbull")

	status, claim := h.send(http.MethodPost, "/api/claims", `{"playerId": `+itoa(pitbull)+`}`, h.nelly)
	if status != http.StatusCreated || claim["status"] != "pending" || claim["iconCheck"] != true {
		t.Fatalf("POST /api/claims = %d %v", status, claim)
	}
	if team, _ := claim["team"].(map[string]any); team["tag"] != "GEN" {
		t.Errorf("claim team = %v, want GEN", claim["team"])
	}
	claimPath := "/api/claims/" + itoa(int64(claim["id"].(float64)))

	status, challenge := h.send(http.MethodPost, claimPath+"/icon", "", h.nelly)
	if status != http.StatusOK || challenge["iconId"] == nil || challenge["expiresAt"] == nil {
		t.Fatalf("POST icon = %d %v", status, challenge)
	}
	if status, body := h.send(http.MethodPost, claimPath+"/verify", "", h.nelly); status != http.StatusConflict || body["error"] != "icon_mismatch" {
		t.Errorf("verify before the icon change = %d %v, want 409 icon_mismatch", status, body)
	}
	if status, body := h.send(http.MethodPost, claimPath+"/verify", "", h.other); status != http.StatusNotFound || body["error"] != "claim_not_found" {
		t.Errorf("verify by another user = %d %v, want 404 claim_not_found", status, body)
	}

	h.riot.icon = int(challenge["iconId"].(float64))
	status, claim = h.send(http.MethodPost, claimPath+"/verify", "", h.nelly)
	if status != http.StatusOK || claim["status"] != "approved" || claim["method"] != "icon" {
		t.Fatalf("verify = %d %v, want 200 approved by icon", status, claim)
	}

	_, me := h.me(h.nelly)
	want := map[string]any{"id": float64(pitbull), "nickname": "Pitbull", "riotId": "pitbull#cat", "slug": "pitbull"}
	if !jsonEqual(me["player"], want) {
		t.Errorf("GET /api/me player = %v, want %v", me["player"], want)
	}
	if _, me := h.me(h.other); me["player"] != nil {
		t.Errorf("other's player = %v, want null", me["player"])
	}
	status, requests := h.send(http.MethodGet, "/api/me/requests", "", h.nelly)
	claims, _ := requests["claims"].([]any)
	if status != http.StatusOK || len(claims) != 1 || claims[0].(map[string]any)["status"] != "approved" {
		t.Errorf("GET /api/me/requests = %d %v", status, requests)
	}
}

func TestCancelClaim(t *testing.T) {
	h := newAccountsHarness(t, true)
	_, claim := h.send(http.MethodPost, "/api/claims", `{"playerId": `+itoa(h.playerID("Koba"))+`}`, h.nelly)
	path := "/api/claims/" + itoa(int64(claim["id"].(float64)))
	if status, body := h.send(http.MethodDelete, path, "", h.other); status != http.StatusNotFound {
		t.Errorf("DELETE by another user = %d %v, want 404", status, body)
	}
	if status, body := h.send(http.MethodDelete, path, "", h.nelly); status != http.StatusNoContent {
		t.Errorf("DELETE = %d %v, want 204", status, body)
	}
	if status, body := h.send(http.MethodDelete, path, "", h.nelly); status != http.StatusConflict || body["error"] != "not_pending" {
		t.Errorf("DELETE again = %d %v, want 409 not_pending", status, body)
	}
}

func TestFreeAgentBoard(t *testing.T) {
	h := newAccountsHarness(t, true)
	status, fa := h.send(http.MethodPost, "/api/free-agents", `{"nickname": "Nova", "riotId": "nova#br1"}`, h.nelly)
	player, _ := fa["player"].(map[string]any)
	if status != http.StatusCreated || fa["status"] != "pending" || player["riotId"] != "Nova#BR1" {
		t.Fatalf("POST /api/free-agents = %d %v", status, fa)
	}
	if board := h.board(); len(board) != 0 {
		t.Errorf("board before approval = %v, want empty: pending registrations never show", board)
	}

	if err := h.s.accounts.ApproveFreeAgent(t.Context(), int64(player["id"].(float64))); err != nil {
		t.Fatal(err)
	}
	if board := h.board(); len(board) != 1 || board[0] != "Nova" {
		t.Errorf("board = %v, want Nova", board)
	}
	if _, me := h.me(h.nelly); me["player"] == nil {
		t.Error("approval did not link the user")
	}
}

// board returns the nicknames on the public free agent board, signed out:
// the free agents of the players list.
func (h *accountsHarness) board() []string {
	h.t.Helper()
	resp := h.get("/api/players")
	var view struct {
		Players []struct {
			Nickname  string `json:"nickname"`
			FreeAgent bool   `json:"freeAgent"`
		} `json:"players"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&view); err != nil || resp.StatusCode != http.StatusOK {
		h.t.Fatalf("GET /api/players = %d, %v", resp.StatusCode, err)
	}
	var board []string
	for _, p := range view.Players {
		if p.FreeAgent {
			board = append(board, p.Nickname)
		}
	}
	return board
}

func TestTeamApplication(t *testing.T) {
	h := newAccountsHarness(t, true)
	body := `{"tag": "nova", "name": "Nova Esports", "color": "#2e6afe", "players": [
		{"nickname": "Ana", "riotId": "Ana#BR1", "position": "top"},
		{"nickname": "Bia", "riotId": "Bia#BR1", "position": "jungle"},
		{"nickname": "Cris", "riotId": "Cris#BR1", "position": "mid"},
		{"nickname": "Duda", "riotId": "Duda#BR1", "position": "bot"},
		{"nickname": "Edu", "riotId": "Edu#BR1", "position": "support"}]}`
	status, app := h.send(http.MethodPost, "/api/team-applications", body, h.nelly)
	if status != http.StatusCreated || app["tag"] != "NOVA" || app["status"] != "pending" {
		t.Fatalf("POST /api/team-applications = %d %v", status, app)
	}
	status, requests := h.send(http.MethodGet, "/api/me/requests", "", h.nelly)
	apps, _ := requests["teamApplications"].([]any)
	if status != http.StatusOK || len(apps) != 1 || requests["freeAgent"] != nil {
		t.Errorf("GET /api/me/requests = %d %v", status, requests)
	}
	if status, body := h.send(http.MethodPost, "/api/team-applications", body, h.nelly); status != http.StatusConflict || body["error"] != "application_pending" {
		t.Errorf("second application = %d %v, want 409 application_pending", status, body)
	}
}

func TestAccountErrors(t *testing.T) {
	roster := func(riotID string) string {
		return `{"tag": "NOVA", "name": "Nova", "color": "#2e6afe", "players": [
			{"nickname": "Ana", "riotId": "Ana#BR1", "position": "top"},
			{"nickname": "Bia", "riotId": "` + riotID + `", "position": "jungle"},
			{"nickname": "Cris", "riotId": "Cris#BR1", "position": "mid"},
			{"nickname": "Duda", "riotId": "Duda#BR1", "position": "bot"},
			{"nickname": "Edu", "riotId": "Edu#BR1", "position": "support"}]}`
	}
	tests := []struct {
		name               string
		riotOff, signedOut bool
		method, path, body string
		wantStatus         int
		wantCode           string
		wantPlayer         any // the "player" index; nil: absent
	}{
		{name: "claim signed out", signedOut: true, method: http.MethodPost, path: "/api/claims", body: `{"playerId": 1}`,
			wantStatus: http.StatusUnauthorized, wantCode: "unauthorized"},
		{name: "requests signed out", signedOut: true, method: http.MethodGet, path: "/api/me/requests",
			wantStatus: http.StatusUnauthorized, wantCode: "unauthorized"},
		{name: "claim unknown player", method: http.MethodPost, path: "/api/claims", body: `{"playerId": 9999}`,
			wantStatus: http.StatusNotFound, wantCode: "player_not_found"},
		{name: "claim not JSON", method: http.MethodPost, path: "/api/claims", body: `playerId=1`,
			wantStatus: http.StatusBadRequest, wantCode: "invalid_body"},
		{name: "claim unknown field", method: http.MethodPost, path: "/api/claims", body: `{"player": 1}`,
			wantStatus: http.StatusBadRequest, wantCode: "invalid_body"},
		{name: "cancel bad id", method: http.MethodDelete, path: "/api/claims/abc",
			wantStatus: http.StatusBadRequest, wantCode: "invalid_claim_id"},
		{name: "cancel unknown claim", method: http.MethodDelete, path: "/api/claims/99",
			wantStatus: http.StatusNotFound, wantCode: "claim_not_found"},
		{name: "icon for unknown claim", method: http.MethodPost, path: "/api/claims/99/icon",
			wantStatus: http.StatusNotFound, wantCode: "claim_not_found"},
		{name: "free agent bad Riot ID", method: http.MethodPost, path: "/api/free-agents", body: `{"nickname": "Nova", "riotId": "nova"}`,
			wantStatus: http.StatusBadRequest, wantCode: "invalid_riot_id"},
		{name: "free agent unknown Riot ID", method: http.MethodPost, path: "/api/free-agents", body: `{"nickname": "Ghost", "riotId": "ghost#br1"}`,
			wantStatus: http.StatusUnprocessableEntity, wantCode: "riot_id_not_found"},
		{name: "free agent not on BR", method: http.MethodPost, path: "/api/free-agents", body: `{"nickname": "Gringo", "riotId": "gringo#na1"}`,
			wantStatus: http.StatusUnprocessableEntity, wantCode: "riot_account_not_br"},
		{name: "free agent nickname taken", method: http.MethodPost, path: "/api/free-agents", body: `{"nickname": "KOBA", "riotId": "nova#br1"}`,
			wantStatus: http.StatusConflict, wantCode: "nickname_taken"},
		{name: "team color unreadable", method: http.MethodPost, path: "/api/team-applications",
			body:       strings.Replace(roster("Bia#BR1"), "#2e6afe", "#777777", 1),
			wantStatus: http.StatusBadRequest, wantCode: "invalid_color"},
		{name: "team tag of a team", method: http.MethodPost, path: "/api/team-applications",
			body:       strings.Replace(roster("Bia#BR1"), "NOVA", "GEN", 1),
			wantStatus: http.StatusConflict, wantCode: "tag_taken"},
		{name: "team player with a bad Riot ID", method: http.MethodPost, path: "/api/team-applications", body: roster("Bia"),
			wantStatus: http.StatusBadRequest, wantCode: "invalid_riot_id", wantPlayer: float64(1)},
		{name: "team player on a team", method: http.MethodPost, path: "/api/team-applications", body: roster("pitbull#cat"),
			wantStatus: http.StatusConflict, wantCode: "player_rostered", wantPlayer: float64(1)},
		{name: "icon check without Riot", riotOff: true, method: http.MethodPost, path: "/api/claims/1/icon",
			wantStatus: http.StatusServiceUnavailable, wantCode: "riot_unavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newAccountsHarness(t, !tt.riotOff)
			if tt.riotOff { // claim 1: nelly's on Pitbull
				if status, body := h.send(http.MethodPost, "/api/claims", `{"playerId": `+itoa(h.playerID("Pitbull"))+`}`, h.nelly); status != http.StatusCreated {
					t.Fatalf("POST /api/claims = %d %v", status, body)
				}
			}
			session := h.nelly
			if tt.signedOut {
				session = nil
			}
			status, body := h.send(tt.method, tt.path, tt.body, session)
			if status != tt.wantStatus || body["error"] != tt.wantCode || body["player"] != tt.wantPlayer {
				t.Errorf("%s %s = %d %v, want %d %s player %v", tt.method, tt.path, status, body, tt.wantStatus, tt.wantCode, tt.wantPlayer)
			}
		})
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// TestUnlinkPlayer: only an admin unlinks, from the same site with a JSON
// body; the user can then claim again, and the audit log names who unlinked
// whom.
func TestUnlinkPlayer(t *testing.T) {
	h := newAdminHarness(t) // nelly is the admin; other gets linked to Koba
	koba := h.playerID("Koba")
	_, claim := h.send(http.MethodPost, "/api/claims", `{"playerId": `+itoa(koba)+`}`, h.other)
	approve := "/api/admin/claims/" + itoa(int64(claim["id"].(float64))) + "/approve"
	if status, body := h.send(http.MethodPost, approve, "", h.nelly); status != http.StatusNoContent {
		t.Fatalf("POST %s = %d %v", approve, status, body)
	}
	path := "/api/admin/players/" + itoa(koba) + "/link"

	// Refused before anything else: another site, or no JSON body.
	for _, tt := range []struct {
		name, site, contentType string
		status                  int
		code                    string
	}{
		{"from another site", "cross-site", "application/json", http.StatusForbidden, codeCrossOrigin},
		{"without a body type", "same-origin", "", http.StatusUnsupportedMediaType, codeJSONRequired},
		{"as a form", "same-origin", "application/x-www-form-urlencoded", http.StatusUnsupportedMediaType, codeJSONRequired},
	} {
		req := httptest.NewRequest(http.MethodDelete, path, nil)
		req.Header.Set("Sec-Fetch-Site", tt.site)
		if tt.contentType != "" {
			req.Header.Set("Content-Type", tt.contentType)
		}
		resp := h.do(req, h.nelly)
		var body map[string]any
		json.NewDecoder(resp.Body).Decode(&body)
		if resp.StatusCode != tt.status || body["error"] != tt.code {
			t.Errorf("%s: DELETE = %d %v, want %d %s", tt.name, resp.StatusCode, body, tt.status, tt.code)
		}
	}

	tests := []struct {
		name    string
		path    string
		session *http.Cookie
		status  int
		code    string
		linked  bool // other is still linked to Koba afterwards
	}{
		{"signed out", path, nil, http.StatusUnauthorized, codeUnauthorized, true},
		{"not an admin, the linked user included", path, h.other, http.StatusForbidden, codeForbidden, true},
		{"bad player id", "/api/admin/players/x/link", h.nelly, http.StatusBadRequest, codeInvalidPlayerID, true},
		{"unknown player", "/api/admin/players/9999/link", h.nelly, http.StatusNotFound, codePlayerNotFound, true},
		{"admin unlinks", path, h.nelly, http.StatusNoContent, "", false},
		{"unlinked twice", path, h.nelly, http.StatusConflict, "not_linked", false},
	}
	for _, tt := range tests {
		status, body := h.send(http.MethodDelete, tt.path, "", tt.session)
		if status != tt.status || tt.code != "" && body["error"] != tt.code {
			t.Errorf("%s: DELETE %s = %d %v, want %d %s", tt.name, tt.path, status, body, tt.status, tt.code)
		}
		if _, me := h.me(h.other); (me["player"] != nil) != tt.linked {
			t.Errorf("%s: other's player = %v, want linked %v", tt.name, me["player"], tt.linked)
		}
	}

	_, audit := h.send(http.MethodGet, "/api/admin/audit", "", h.nelly)
	entries, _ := audit["entries"].([]any)
	var unlinks []map[string]any
	for _, e := range entries {
		if e := e.(map[string]any); e["action"] == "player.unlink" {
			unlinks = append(unlinks, e)
		}
	}
	want := map[string]any{"name": "Other", "player": float64(koba), "nickname": "Koba"}
	if len(unlinks) != 1 || unlinks[0]["subject"] != "user:2" || !jsonEqual(unlinks[0]["detail"], want) ||
		unlinks[0]["user"].(map[string]any)["name"] != "Nelly" {
		t.Errorf("audited unlinks = %v, want Nelly unlinking Other from Koba", unlinks)
	}

	// Free again: other claims Koba back like anyone would.
	if status, body := h.send(http.MethodPost, "/api/claims", `{"playerId": `+itoa(koba)+`}`, h.other); status != http.StatusCreated {
		t.Errorf("claim after the unlink = %d %v, want 201", status, body)
	}
}

// A linked user chooses whether to show who they queue with; the choice
// shows on /api/me and drives the public together route.
func TestPlayerSettings(t *testing.T) {
	h := newAccountsHarness(t, false)
	if status, body := h.send(http.MethodPut, "/api/me/settings", `{"sharesTeammates": true}`, h.nelly); status != http.StatusConflict || body["error"] != "not_linked" {
		t.Errorf("unlinked: %d %v, want 409 not_linked", status, body)
	}
	if status, _ := h.send(http.MethodPut, "/api/me/settings", `{"sharesTeammates": true}`, nil); status != http.StatusUnauthorized {
		t.Errorf("signed out: %d, want 401", status)
	}
	var pitbull int64
	if err := h.db.QueryRow(`SELECT id FROM players WHERE nickname = 'Pitbull'`).Scan(&pitbull); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`UPDATE players SET user_id = (SELECT MIN(id) FROM users) WHERE id = ?`, pitbull); err != nil {
		t.Fatal(err)
	}
	_, me := h.send(http.MethodGet, "/api/me", "", h.nelly)
	if me["settings"].(map[string]any)["sharesTeammates"] != false {
		t.Errorf("me before = %v", me["settings"])
	}
	path := "/api/players/" + itoa(pitbull) + "/together"
	if _, together := h.send(http.MethodGet, path, "", nil); together["shown"] != false {
		t.Errorf("together before = %v", together)
	}
	if status, _ := h.send(http.MethodPut, "/api/me/settings", `{"sharesTeammates": true}`, h.nelly); status != http.StatusNoContent {
		t.Fatalf("set = %d", status)
	}
	if _, me = h.send(http.MethodGet, "/api/me", "", h.nelly); me["settings"].(map[string]any)["sharesTeammates"] != true {
		t.Errorf("me after = %v", me["settings"])
	}
	if _, together := h.send(http.MethodGet, path, "", nil); together["shown"] != true || len(together["players"].([]any)) != 0 {
		t.Errorf("together after = %v, want shown with nobody yet", together)
	}
	if status, body := h.send(http.MethodPut, "/api/me/settings", `{"other": 1}`, h.nelly); status != http.StatusBadRequest || body["error"] != codeInvalidBody {
		t.Errorf("unknown field: %d %v", status, body)
	}
}

// TestLinkPlayer: an admin links a user to a player with no claim; the audit
// log names who linked whom.
func TestLinkPlayer(t *testing.T) {
	h := newAdminHarness(t)
	koba := h.playerID("Koba")
	path := "/api/admin/players/" + itoa(koba) + "/link"
	if status, body := h.send(http.MethodPut, path, `{"userId": 2}`, h.other); status != http.StatusForbidden {
		t.Fatalf("as a user: PUT %s = %d %v", path, status, body)
	}
	if status, body := h.send(http.MethodPut, path, `{"userId": 99}`, h.nelly); status != http.StatusNotFound || body["error"] != "user_not_found" {
		t.Fatalf("unknown user: PUT %s = %d %v", path, status, body)
	}
	if status, body := h.send(http.MethodPut, path, `{"userId": 2}`, h.nelly); status != http.StatusNoContent {
		t.Fatalf("PUT %s = %d %v", path, status, body)
	}
	if status, body := h.send(http.MethodPut, path, `{"userId": 2}`, h.nelly); status != http.StatusConflict || body["error"] != "player_linked" {
		t.Fatalf("again: PUT %s = %d %v", path, status, body)
	}
	_, me := h.send(http.MethodGet, "/api/me", "", h.other)
	if p, _ := me["player"].(map[string]any); p == nil || p["nickname"] != "Koba" {
		t.Errorf("other's player = %v, want Koba", me["player"])
	}
	_, log := h.send(http.MethodGet, "/api/admin/audit", "", h.nelly)
	entries, _ := log["entries"].([]any)
	if len(entries) == 0 {
		t.Fatalf("audit = %v", log)
	}
	first := entries[0].(map[string]any)
	if first["action"] != "player.link" || first["subject"] != "user:2" {
		t.Errorf("first audit entry = %v", first)
	}
}
