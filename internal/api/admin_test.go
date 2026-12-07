package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// Collection on approval runs in the background: the approval that calls
// Collect never waits on Riot (docs/riot_data.md, Collection). An unknown
// player makes Refresh answer ErrNotCollected before any Riot call.
func TestCollectOnApprovalNeverBlocks(t *testing.T) {
	h := newAdminHarness(t)
	h.s.ingest = ingest.New(h.db, riot.New("test-key"), h.s.log, time.Time{})
	h.s.accounts.Collect = h.s.collect
	start := time.Now()
	h.s.accounts.Collect(999999)
	if d := time.Since(start); d > 100*time.Millisecond {
		t.Errorf("Collect took %v, must not wait on the refresh", d)
	}
}

// The seeded season's ids: teams in seed order, series in calendar order.
const (
	jdgID, genID, mdpID   = "1", "3", "6"
	jdgVsMDP, mkoiVsKONO  = "/api/admin/series/1", "/api/admin/series/2"
	semifinalSeries       = "/api/admin/series/16"
	presidentJDGvsMDP     = "/api/president/series/1"
	presidentMKOIvsKONO   = "/api/president/series/2"
	weeknight, nextMonday = `"2026-12-09T23:00:00Z"`, `"2026-12-14T03:00:00Z"`
)

// newAdminHarness is the accounts harness with nelly as the admin.
func newAdminHarness(t *testing.T) *accountsHarness {
	return newAccountsHarness(t, false, nellyID)
}

// count returns a single COUNT(*) query's result.
func (h *accountsHarness) count(query string, args ...any) int {
	h.t.Helper()
	var n int
	if err := h.db.QueryRow(query, args...).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

// firstSeries returns round 1's first series as GET /api/season shows it.
func (h *accountsHarness) firstSeries() map[string]any {
	h.t.Helper()
	_, season := h.send(http.MethodGet, "/api/season", "", nil)
	stages := season["stages"].([]any)
	return stages[0].(map[string]any)["series"].([]any)[0].(map[string]any)
}

func TestAdminAccess(t *testing.T) {
	h := newAdminHarness(t)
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
		status, body := h.send(http.MethodGet, "/api/admin/queue", "", tt.session)
		if status != tt.status || tt.code != "" && body["error"] != tt.code {
			t.Errorf("%s: GET /api/admin/queue = %d %v, want %d %s", tt.name, status, body, tt.status, tt.code)
		}
	}
	// A write from another site is refused before anything else.
	req := httptest.NewRequest(http.MethodPut, jdgVsMDP+"/result", strings.NewReader(`{"scoreA": 2, "scoreB": 0}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if resp := h.do(req, h.nelly); resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site write = %d, want 403", resp.StatusCode)
	}
	if n := h.count(`SELECT COUNT(*) FROM series WHERE score_a IS NOT NULL`); n != 0 {
		t.Errorf("%d results recorded by refused requests", n)
	}
}

func TestAdminSeries(t *testing.T) {
	h := newAdminHarness(t)
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{"agreed time", http.MethodPut, jdgVsMDP + "/schedule", `{"scheduledAt": ` + weeknight + `}`, http.StatusNoContent, ""},
		{"time outside the week", http.MethodPut, jdgVsMDP + "/schedule", `{"scheduledAt": ` + nextMonday + `}`, http.StatusBadRequest, "outside_week"},
		{"bad series id", http.MethodPut, "/api/admin/series/x/schedule", `{"scheduledAt": null}`, http.StatusBadRequest, codeInvalidSeriesID},
		{"unknown series", http.MethodPut, "/api/admin/series/99/schedule", `{"scheduledAt": null}`, http.StatusNotFound, "series_not_found"},
		{"malformed body", http.MethodPut, jdgVsMDP + "/result", `{"scoreA": "two"}`, http.StatusBadRequest, codeInvalidBody},
		{"draw", http.MethodPut, jdgVsMDP + "/result", `{"scoreA": 1, "scoreB": 1}`, http.StatusBadRequest, "invalid_score"},
		{"score missing", http.MethodPut, jdgVsMDP + "/result", `{"scoreA": 2}`, http.StatusBadRequest, "invalid_score"},
		{"forfeit by a team not playing", http.MethodPut, jdgVsMDP + "/result", `{"forfeit": ` + genID + `}`, http.StatusBadRequest, "not_in_series"},
		{"playoff sides undecided", http.MethodPut, semifinalSeries + "/result", `{"scoreA": 3, "scoreB": 0}`, http.StatusConflict, "sides_undecided"},
		{"result", http.MethodPut, jdgVsMDP + "/result", `{"scoreA": 2, "scoreB": 1}`, http.StatusNoContent, ""},
		{"walkover", http.MethodPut, mkoiVsKONO + "/result", `{"forfeit": 5}`, http.StatusNoContent, ""},
		{"double walkover in the playoffs", http.MethodPut, semifinalSeries + "/result", `{"doubleWalkover": true}`, http.StatusConflict, "needs_winner"},
		{"double walkover", http.MethodPut, "/api/admin/series/4/result", `{"doubleWalkover": true}`, http.StatusNoContent, ""},
	}
	for _, tt := range tests {
		status, body := h.send(tt.method, tt.path, tt.body, h.nelly)
		if status != tt.status || tt.code != "" && body["error"] != tt.code {
			t.Errorf("%s: %s %s = %d %v, want %d %s", tt.name, tt.method, tt.path, status, body, tt.status, tt.code)
		}
	}

	s := h.firstSeries()
	if s["status"] != "finished" || s["scoreA"] != 2.0 || s["scheduledAt"] != "2026-12-09T23:00:00Z" {
		t.Errorf("series after the admin's writes = %v", s)
	}
	if n := h.count(`SELECT COUNT(*) FROM series WHERE id = 2 AND walkover = 1 AND score_a = 2 AND score_b = 0`); n != 1 {
		t.Error("KONO's walkover is not 2-0 for MKOI")
	}
	if n := h.count(`SELECT COUNT(*) FROM series WHERE id = 4 AND walkover = 1 AND score_a = 0 AND score_b = 0`); n != 1 {
		t.Error("round 2's first series is not a double walkover")
	}
	// The result opened its MVP poll at once; the walkover opened none.
	if n := h.count(`SELECT COUNT(*) FROM mvp_polls WHERE voided_at IS NULL`); n != 1 {
		t.Errorf("%d MVP polls open, want the result's", n)
	}

	if status, _ := h.send(http.MethodDelete, jdgVsMDP+"/result", "", h.nelly); status != http.StatusNoContent {
		t.Fatalf("DELETE result = %d", status)
	}
	if s := h.firstSeries(); s["scoreA"] != nil {
		t.Errorf("series after clearing = %v", s)
	}
	if status, _ := h.send(http.MethodPut, jdgVsMDP+"/schedule", `{"scheduledAt": null}`, h.nelly); status != http.StatusNoContent {
		t.Fatalf("clearing the time = %d", status)
	}

	// Every accepted write is in the audit log, newest first.
	_, audit := h.send(http.MethodGet, "/api/admin/audit", "", h.nelly)
	entries := audit["entries"].([]any)
	var actions []string
	for _, e := range entries {
		actions = append(actions, e.(map[string]any)["action"].(string))
	}
	want := []string{"series.schedule", "series.clear", "series.result", "series.result", "series.result", "series.schedule"}
	if strings.Join(actions, " ") != strings.Join(want, " ") {
		t.Errorf("audit actions = %v, want %v", actions, want)
	}
	first := entries[len(entries)-1].(map[string]any)
	if first["subject"] != "series:1" || first["user"].(map[string]any)["name"] != "Nelly" {
		t.Errorf("first audit entry = %v", first)
	}
}

func TestAdminRosters(t *testing.T) {
	h := newAdminHarness(t)
	status, p := h.send(http.MethodPost, "/api/admin/teams/"+genID+"/players",
		`{"nickname": "Newcomer", "riotId": "Newcomer#NEW", "position": "substitute"}`, h.nelly)
	if status != http.StatusCreated || p["status"] != "approved" || p["slug"] != "newcomer" || p["position"] != "substitute" {
		t.Fatalf("POST players = %d %v", status, p)
	}
	newcomer := itoa(int64(p["id"].(float64)))
	koba, pitbull := itoa(h.playerID("Koba")), itoa(h.playerID("Pitbull"))

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{"same player twice", http.MethodPost, "/api/admin/teams/" + jdgID + "/players",
			`{"nickname": "x", "riotId": "Newcomer#NEW"}`, http.StatusConflict, "player_rostered"},
		{"unknown team", http.MethodPost, "/api/admin/teams/99/players",
			`{"nickname": "Other", "riotId": "Other#NEW"}`, http.StatusNotFound, "team_not_found"},
		{"positions", http.MethodPut, "/api/admin/teams/" + genID + "/positions",
			`{"positions": {"` + koba + `": "mid", "` + pitbull + `": "jungle"}}`, http.StatusNoContent, ""},
		{"a starter twice", http.MethodPut, "/api/admin/teams/" + genID + "/positions",
			`{"positions": {"` + newcomer + `": "mid"}}`, http.StatusBadRequest, "duplicate_position"},
		{"president", http.MethodPut, "/api/admin/teams/" + genID + "/president", `{"playerId": ` + koba + `}`, http.StatusNoContent, ""},
		{"rename", http.MethodPatch, "/api/admin/players/" + newcomer, `{"nickname": "Novato", "riotId": "Newcomer#NEW"}`, http.StatusNoContent, ""},
		{"nickname taken", http.MethodPatch, "/api/admin/players/" + newcomer, `{"nickname": "koba", "riotId": ""}`, http.StatusConflict, "nickname_taken"},
		{"remove", http.MethodDelete, "/api/admin/teams/" + genID + "/players/" + newcomer, "", http.StatusNoContent, ""},
		{"remove again", http.MethodDelete, "/api/admin/teams/" + genID + "/players/" + newcomer, "", http.StatusNotFound, "not_on_roster"},
		{"bad player id", http.MethodDelete, "/api/admin/teams/" + genID + "/players/x", "", http.StatusBadRequest, codeInvalidPlayerID},
		{"refresh without Riot", http.MethodPost, "/api/admin/players/" + pitbull + "/refresh", "", http.StatusServiceUnavailable, "riot_unavailable"},
		{"approve an unknown claim", http.MethodPost, "/api/admin/claims/99/approve", "", http.StatusNotFound, "claim_not_found"},
		{"reject an unknown signing", http.MethodPost, "/api/admin/signings/99/reject", "", http.StatusNotFound, "signing_not_found"},
	}
	for _, tt := range tests {
		status, body := h.send(tt.method, tt.path, tt.body, h.nelly)
		if status != tt.status || tt.code != "" && body["error"] != tt.code {
			t.Errorf("%s: %s %s = %d %v, want %d %s", tt.name, tt.method, tt.path, status, body, tt.status, tt.code)
		}
	}

	_, rosters := h.send(http.MethodGet, "/api/admin/rosters", "", h.nelly)
	gen := rosters["rosters"].([]any)[2].(map[string]any)
	if gen["team"].(map[string]any)["tag"] != "GEN" {
		t.Fatalf("third roster = %v, want GEN", gen["team"])
	}
	for _, p := range gen["players"].([]any) {
		p := p.(map[string]any)
		switch p["nickname"] {
		case "Koba":
			if p["president"] != true || p["position"] != "mid" {
				t.Errorf("Koba = %v, want the president, mid", p)
			}
		case "Novato", "Newcomer":
			t.Errorf("removed player still listed: %v", p)
		}
	}
	if n := h.count(`SELECT COUNT(*) FROM players WHERE nickname = 'Novato'`); n != 1 {
		t.Error("the rename did not stick, or removing deleted the player")
	}
}

// presidents links nelly to Sato and other to Kyppe, and the admin, nelly,
// makes them JDG's and MDP's presidents.
func (h *accountsHarness) presidents() {
	h.t.Helper()
	for user, nickname := range map[int64]string{1: "Sato", 2: "Kyppe"} {
		if _, err := h.db.Exec(`UPDATE players SET user_id = ? WHERE nickname = ?`, user, nickname); err != nil {
			h.t.Fatal(err)
		}
	}
	for team, nickname := range map[string]string{jdgID: "Sato", mdpID: "Kyppe"} {
		body := `{"playerId": ` + itoa(h.playerID(nickname)) + `}`
		if status, out := h.send(http.MethodPut, "/api/admin/teams/"+team+"/president", body, h.nelly); status != http.StatusNoContent {
			h.t.Fatalf("PUT president = %d %v", status, out)
		}
	}
}

func TestPresidentPanel(t *testing.T) {
	h := newAdminHarness(t)
	if status, body := h.send(http.MethodGet, "/api/president", "", h.other); status != http.StatusForbidden || body["error"] != "not_president" {
		t.Fatalf("GET /api/president before presiding = %d %v", status, body)
	}
	h.presidents()

	status, panel := h.send(http.MethodGet, "/api/president", "", h.nelly)
	if status != http.StatusOK || panel["team"].(map[string]any)["team"].(map[string]any)["tag"] != "JDG" {
		t.Fatalf("GET /api/president = %d %v", status, panel)
	}
	if _, me := h.me(h.nelly); me["presides"] != 1.0 {
		t.Errorf("GET /api/me presides = %v, want JDG's id", me["presides"])
	}

	confirm := func(session *http.Cookie, path, body string, wantOfficial bool) {
		t.Helper()
		status, out := h.send(http.MethodPut, path, body, session)
		if status != http.StatusOK || out["official"] != wantOfficial {
			t.Fatalf("PUT %s %s = %d %v, want official %v", path, body, status, out, wantOfficial)
		}
	}
	confirm(h.nelly, presidentJDGvsMDP+"/schedule", `{"scheduledAt": `+weeknight+`}`, false)
	confirm(h.other, presidentJDGvsMDP+"/schedule", `{"scheduledAt": `+weeknight+`}`, true)
	if s := h.firstSeries(); s["scheduledAt"] != "2026-12-09T23:00:00Z" {
		t.Errorf("agreed time = %v, want both presidents' time", s["scheduledAt"])
	}
	confirm(h.nelly, presidentJDGvsMDP+"/result", `{"scoreA": 2, "scoreB": 1}`, false)
	confirm(h.other, presidentJDGvsMDP+"/result", `{"scoreA": 1, "scoreB": 2}`, false)
	_, queue := h.send(http.MethodGet, "/api/admin/queue", "", h.nelly)
	if c := queue["confirmations"].([]any); len(c) != 2 {
		t.Errorf("queue confirmations = %v, want the two differing results", c)
	}
	_, panel = h.send(http.MethodGet, "/api/president", "", h.other)
	if c := panel["confirmations"].([]any); len(c) != 2 {
		t.Errorf("MDP's panel confirmations = %v, want both sides'", c)
	}

	for _, tt := range []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{"another team's series", http.MethodPut, presidentMKOIvsKONO + "/schedule", `{"scheduledAt": ` + weeknight + `}`,
			http.StatusBadRequest, "not_in_series"},
		{"outside the week", http.MethodPut, presidentJDGvsMDP + "/schedule", `{"scheduledAt": ` + nextMonday + `}`,
			http.StatusBadRequest, "outside_week"},
		{"another team's player", http.MethodPut, "/api/president/players/" + itoa(h.playerID("Koba")) + "/riot-id",
			`{"riotId": "Koba#BR1"}`, http.StatusNotFound, "not_on_roster"},
		{"signing a rostered player", http.MethodPost, "/api/president/signings", `{"playerId": ` + itoa(h.playerID("Koba")) + `}`,
			http.StatusConflict, "player_rostered"},
	} {
		status, body := h.send(tt.method, tt.path, tt.body, h.nelly)
		if status != tt.status || body["error"] != tt.code {
			t.Errorf("%s: %s %s = %d %v, want %d %s", tt.name, tt.method, tt.path, status, body, tt.status, tt.code)
		}
	}

	// A proposal waits in the admin's queue; the president can withdraw it.
	status, p := h.send(http.MethodPost, "/api/president/players", `{"nickname": "Rookie", "riotId": "Rookie#BR1", "position": ""}`, h.nelly)
	if status != http.StatusCreated || p["status"] != "pending" {
		t.Fatalf("POST /api/president/players = %d %v", status, p)
	}
	_, queue = h.send(http.MethodGet, "/api/admin/queue", "", h.nelly)
	if q := queue["proposals"].([]any); len(q) != 1 || q[0].(map[string]any)["team"].(map[string]any)["tag"] != "JDG" {
		t.Errorf("queue proposals = %v", q)
	}
	if status, _ := h.send(http.MethodDelete, "/api/president/players/"+itoa(int64(p["id"].(float64))), "", h.nelly); status != http.StatusNoContent {
		t.Errorf("withdraw = %d", status)
	}

	// A Riot ID waits for the admin too.
	yato := itoa(h.playerID("Yato"))
	status, req := h.send(http.MethodPut, "/api/president/players/"+yato+"/riot-id", `{"riotId": "Yato#BR1"}`, h.nelly)
	if status != http.StatusCreated || req["status"] != "pending" {
		t.Fatalf("PUT riot-id = %d %v", status, req)
	}
	if status, _ := h.send(http.MethodPost, "/api/admin/riot-ids/"+itoa(int64(req["id"].(float64)))+"/approve", "", h.nelly); status != http.StatusNoContent {
		t.Fatalf("approve Riot ID = %d", status)
	}
	if n := h.count(`SELECT COUNT(*) FROM players WHERE nickname = 'Yato' AND riot_game_name = 'Yato'`); n != 1 {
		t.Error("the approved Riot ID is not Yato's")
	}

	// During the competition a signing waits for the admin. The account
	// flows read the real clock: the season moves to start this week.
	monday := time.Now().UTC().Truncate(24 * time.Hour)
	monday = monday.AddDate(0, 0, -(int(monday.Weekday())+6)%7-7)
	shift := int(monday.Sub(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	if _, err := h.db.Exec(`UPDATE stages SET starts_on = date(starts_on, ? || ' days')`, shift); err != nil {
		t.Fatal(err)
	}
	var nova int64
	if err := h.db.QueryRow(`INSERT INTO players (nickname, riot_game_name, riot_tag_line) VALUES ('Nova', 'Nova', 'BR1') RETURNING id`).Scan(&nova); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`INSERT INTO free_agents (season_id, player_id, status, created_at) VALUES (1, ?, 'approved', '')`, nova); err != nil {
		t.Fatal(err)
	}
	status, signing := h.send(http.MethodPost, "/api/president/signings", `{"playerId": `+itoa(nova)+`}`, h.other)
	if status != http.StatusCreated || signing["status"] != "pending" {
		t.Fatalf("POST signings = %d %v", status, signing)
	}
	id := itoa(int64(signing["id"].(float64)))
	if status, body := h.send(http.MethodDelete, "/api/president/signings/"+id, "", h.nelly); status != http.StatusNotFound {
		t.Errorf("another team cancelling = %d %v, want 404", status, body)
	}
	if status, _ := h.send(http.MethodPost, "/api/admin/signings/"+id+"/approve", "", h.nelly); status != http.StatusNoContent {
		t.Fatalf("approve signing = %d", status)
	}
	_, panel = h.send(http.MethodGet, "/api/president", "", h.other)
	var signed bool
	for _, p := range panel["team"].(map[string]any)["players"].([]any) {
		signed = signed || p.(map[string]any)["nickname"] == "Nova"
	}
	if !signed || panel["competitionRunning"] != true {
		t.Errorf("MDP's panel = %v, want Nova on the roster, competition running", panel)
	}
}

// TestAdminGrants: nelly is a root admin (ADMIN_DISCORD_IDS); she makes
// other an admin, who makes gala one, then gala takes other's back. Roles
// are read on every request, so each change shows on the next one.
func TestAdminGrants(t *testing.T) {
	h := newAdminHarness(t)
	h.discord.user = map[string]any{"id": "80351110224678914", "username": "gala", "global_name": "Gala", "avatar": nil}
	gala := h.signIn()
	// Users in sign-in order.
	const nelly, other, galaPath = "/api/admin/admins/1", "/api/admin/admins/2", "/api/admin/admins/3"

	isAdmin := func(session *http.Cookie) bool {
		_, me := h.me(session)
		roles, _ := me["roles"].([]any)
		return len(roles) >= 1 && roles[0] == "admin" // a root admin carries "root" too
	}
	tests := []struct {
		name    string
		method  string
		path    string
		session *http.Cookie
		status  int
		code    string
		admins  [3]bool // nelly, other, gala afterwards
	}{
		{"not an admin lists", http.MethodGet, "/api/admin/admins", h.other, http.StatusForbidden, codeForbidden, [3]bool{true, false, false}},
		{"not an admin grants", http.MethodPut, galaPath, h.other, http.StatusForbidden, codeForbidden, [3]bool{true, false, false}},
		{"bad user id", http.MethodPut, "/api/admin/admins/x", h.nelly, http.StatusBadRequest, codeInvalidUserID, [3]bool{true, false, false}},
		{"never signed in", http.MethodPut, "/api/admin/admins/99", h.nelly, http.StatusNotFound, "user_not_found", [3]bool{true, false, false}},
		{"root grants", http.MethodPut, other, h.nelly, http.StatusNoContent, "", [3]bool{true, true, false}},
		{"granted twice", http.MethodPut, other, h.nelly, http.StatusConflict, "already_admin", [3]bool{true, true, false}},
		{"granted admin grants", http.MethodPut, galaPath, h.other, http.StatusNoContent, "", [3]bool{true, true, true}},
		{"root is not granted", http.MethodPut, nelly, h.other, http.StatusConflict, "root_admin", [3]bool{true, true, true}},
		{"root is not revoked", http.MethodDelete, nelly, gala, http.StatusConflict, "root_admin", [3]bool{true, true, true}},
		{"own grant", http.MethodDelete, other, h.other, http.StatusConflict, "own_grant", [3]bool{true, true, true}},
		{"revoked", http.MethodDelete, other, gala, http.StatusNoContent, "", [3]bool{true, false, true}},
		{"revoked admin acts", http.MethodDelete, galaPath, h.other, http.StatusForbidden, codeForbidden, [3]bool{true, false, true}},
		{"revoked twice", http.MethodDelete, other, h.nelly, http.StatusConflict, "not_granted", [3]bool{true, false, true}},
	}
	for _, tt := range tests {
		status, body := h.send(tt.method, tt.path, "", tt.session)
		if status != tt.status || tt.code != "" && body["error"] != tt.code {
			t.Errorf("%s: %s %s = %d %v, want %d %s", tt.name, tt.method, tt.path, status, body, tt.status, tt.code)
		}
		if got := [3]bool{isAdmin(h.nelly), isAdmin(h.other), isAdmin(gala)}; got != tt.admins {
			t.Errorf("%s: admins = %v, want %v", tt.name, got, tt.admins)
		}
	}

	_, body := h.send(http.MethodGet, "/api/admin/admins", "", h.nelly)
	users, _ := body["users"].([]any)
	if len(users) != 3 {
		t.Fatalf("GET /api/admin/admins = %v, want the three users", body)
	}
	byName := map[string]map[string]any{}
	for _, u := range users {
		byName[u.(map[string]any)["name"].(string)] = u.(map[string]any)
	}
	if byName["Nelly"]["admin"] != "root" || byName["Nelly"]["grant"] != nil || byName["Other"]["admin"] != nil {
		t.Errorf("nelly %v, other %v: want root, not an admin", byName["Nelly"], byName["Other"])
	}
	if g, _ := byName["Gala"]["grant"].(map[string]any); byName["Gala"]["admin"] != "granted" ||
		g["by"].(map[string]any)["name"] != "Other" || g["at"] == "" {
		t.Errorf("gala = %v, want granted by Other", byName["Gala"])
	}
	if n := h.count(`SELECT COUNT(*) FROM audit_log WHERE action IN ('admin.grant', 'admin.revoke')`); n != 3 {
		t.Errorf("%d grants and revokes audited, want 3", n)
	}
}

// TestAdminGrantsSameOrigin: a grant or revoke from another site, or
// without a JSON body, is refused before anything is written.
func TestAdminGrantsSameOrigin(t *testing.T) {
	h := newAdminHarness(t)
	for _, tt := range []struct {
		name              string
		method            string
		site, contentType string
		status            int
		code              string
	}{
		{"grant from another site", http.MethodPut, "cross-site", "application/json", http.StatusForbidden, codeCrossOrigin},
		{"grant as a form", http.MethodPut, "same-origin", "application/x-www-form-urlencoded", http.StatusUnsupportedMediaType, codeJSONRequired},
		{"revoke from another site", http.MethodDelete, "cross-site", "application/json", http.StatusForbidden, codeCrossOrigin},
		{"revoke without a body type", http.MethodDelete, "same-origin", "", http.StatusUnsupportedMediaType, codeJSONRequired},
	} {
		req := httptest.NewRequest(tt.method, "/api/admin/admins/2", nil)
		req.Header.Set("Sec-Fetch-Site", tt.site)
		if tt.contentType != "" {
			req.Header.Set("Content-Type", tt.contentType)
		}
		resp := h.do(req, h.nelly)
		var body map[string]any
		json.NewDecoder(resp.Body).Decode(&body)
		if resp.StatusCode != tt.status || body["error"] != tt.code {
			t.Errorf("%s = %d %v, want %d %s", tt.name, resp.StatusCode, body, tt.status, tt.code)
		}
	}
	if n := h.count(`SELECT COUNT(*) FROM admin_grants`); n != 0 {
		t.Errorf("%d grants written by refused requests", n)
	}
}

func TestAdminPairings(t *testing.T) {
	h := newAdminHarness(t)
	const (
		round1   = "/api/admin/stages/1/pairings"
		swap     = `{"id": 1, "teamA": 1, "teamB": 5}, {"id": 2, "teamA": 2, "teamB": 6}, {"id": 3, "teamA": 3, "teamB": 4}` // JDG × KONO, MKOI × MDP, GEN × ACC
		swapBody = `{"series": [` + swap + `]}`
	)
	// Only an admin, and only from the site.
	for _, tt := range []struct {
		name    string
		session *http.Cookie
		status  int
		code    string
	}{
		{"signed out", nil, http.StatusUnauthorized, codeUnauthorized},
		{"not an admin", h.other, http.StatusForbidden, codeForbidden},
	} {
		status, body := h.send(http.MethodPut, round1, swapBody, tt.session)
		if status != tt.status || body["error"] != tt.code {
			t.Errorf("%s: PUT pairings = %d %v, want %d %s", tt.name, status, body, tt.status, tt.code)
		}
	}
	req := httptest.NewRequest(http.MethodPut, round1, strings.NewReader(`{"series": [`+swap+`], "confirmRepeat": true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if resp := h.do(req, h.nelly); resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site PUT pairings = %d, want 403", resp.StatusCode)
	}

	tests := []struct {
		name   string
		path   string
		body   string
		status int
		code   string
	}{
		{"bad stage id", "/api/admin/stages/x/pairings", swapBody, http.StatusBadRequest, codeInvalidStageID},
		{"unknown stage", "/api/admin/stages/99/pairings", swapBody, http.StatusNotFound, "stage_not_found"},
		{"playoff stage", "/api/admin/stages/6/pairings", `{"series": [{"id": 16, "teamA": 1, "teamB": 6}]}`,
			http.StatusBadRequest, "not_a_round"},
		{"malformed body", round1, `{"series": {}}`, http.StatusBadRequest, codeInvalidBody},
		{"team twice", round1, `{"series": [{"id": 1, "teamA": 1, "teamB": 5}, {"id": 2, "teamA": 2, "teamB": 5}, {"id": 3, "teamA": 3, "teamB": 4}]}`,
			http.StatusBadRequest, "invalid_pairings"},
		{"team against itself", round1, `{"series": [{"id": 1, "teamA": 1, "teamB": 1}, {"id": 2, "teamA": 2, "teamB": 5}, {"id": 3, "teamA": 3, "teamB": 4}]}`,
			http.StatusBadRequest, "invalid_pairings"},
		{"a series short", round1, `{"series": [{"id": 1, "teamA": 1, "teamB": 6}, {"id": 2, "teamA": 2, "teamB": 5}]}`,
			http.StatusBadRequest, "invalid_pairings"},
		{"repeat without a confirm", round1, swapBody, http.StatusConflict, codeRepeatedMatchup},
		{"repeat confirmed", round1, `{"series": [` + swap + `], "confirmRepeat": true}`, http.StatusNoContent, ""},
	}
	for _, tt := range tests {
		status, body := h.send(http.MethodPut, tt.path, tt.body, h.nelly)
		if status != tt.status || tt.code != "" && body["error"] != tt.code {
			t.Errorf("%s: PUT %s = %d %v, want %d %s", tt.name, tt.path, status, body, tt.status, tt.code)
		}
	}

	// The 409 names each repeat and the round holding it.
	status, body := h.send(http.MethodPut, "/api/admin/stages/2/pairings",
		`{"series": [{"id": 4, "teamA": 1, "teamB": 2}, {"id": 5, "teamA": 6, "teamB": 4}, {"id": 6, "teamA": 5, "teamB": 3}]}`,
		h.nelly) // JDG × MKOI, MDP × ACC, KONO × GEN
	repeats, _ := body["repeats"].([]any)
	if status != http.StatusConflict || len(repeats) != 2 {
		t.Fatalf("round 2 repeating rounds 5 and 3 = %d %v", status, body)
	}
	if r := repeats[0].(map[string]any); r["seriesId"] != 4.0 || r["round"] != 5.0 || r["heldBy"] != 13.0 {
		t.Errorf("first repeat = %v, want series 4's JDG × MKOI held by round 5's series 13", r)
	}

	// A series with a result keeps its teams.
	if status, _ := h.send(http.MethodPut, mkoiVsKONO+"/result", `{"scoreA": 2, "scoreB": 0}`, h.nelly); status != http.StatusNoContent {
		t.Fatalf("result = %d", status)
	}
	status, body = h.send(http.MethodPut, round1,
		`{"series": [{"id": 1, "teamA": 1, "teamB": 6}, {"id": 2, "teamA": 2, "teamB": 5}, {"id": 3, "teamA": 3, "teamB": 4}], "confirmRepeat": true}`,
		h.nelly)
	if status != http.StatusConflict || body["error"] != "has_result" {
		t.Errorf("changing a series with a result = %d %v, want 409 has_result", status, body)
	}

	s := h.firstSeries()
	if s["teamA"] != 1.0 || s["teamB"] != 5.0 {
		t.Errorf("round 1's first series = %v, want JDG × KONO", s)
	}
	_, audit := h.send(http.MethodGet, "/api/admin/audit", "", h.nelly)
	var subjects []string
	for _, e := range audit["entries"].([]any) {
		if e := e.(map[string]any); e["action"] == "series.pairings" {
			subjects = append(subjects, e["subject"].(string))
		}
	}
	if strings.Join(subjects, " ") != "series:2 series:1" {
		t.Errorf("pairings audit = %v, want series 2 then 1", subjects)
	}
}

// The refresh guard: a player refreshed lately waits the cooldown, whatever
// the outcome; a refresh running holds every other one off.
func TestRefreshGuard(t *testing.T) {
	h := newAdminHarness(t)
	h.s.ingest = ingest.New(h.db, riot.New("test-key"), h.s.log, time.Time{})
	path := "/api/admin/players/999999/refresh" // unknown: refused before any Riot call
	if status, body := h.send(http.MethodPost, path, "", h.nelly); status != http.StatusConflict || body["error"] != "not_collected" {
		t.Fatalf("first refresh = %d %v", status, body)
	}
	if status, body := h.send(http.MethodPost, path, "", h.nelly); status != http.StatusTooManyRequests || body["error"] != "refresh_cooldown" {
		t.Errorf("second refresh within the cooldown = %d %v", status, body)
	}
	if status, body := h.send(http.MethodPost, "/api/admin/players/999998/refresh", "", h.nelly); status != http.StatusConflict || body["error"] != "not_collected" {
		t.Errorf("another player = %d %v", status, body)
	}
	h.s.refreshes.running = true
	if status, body := h.send(http.MethodPost, "/api/admin/players/999997/refresh", "", h.nelly); status != http.StatusConflict || body["error"] != "refresh_busy" {
		t.Errorf("while one runs = %d %v", status, body)
	}
	h.s.refreshes.end()
	g := &refreshGuard{}
	now := time.Now()
	if err := g.begin(1, now); err != nil {
		t.Fatal(err)
	}
	g.end()
	if err := g.begin(1, now.Add(refreshCooldown)); err != nil {
		t.Errorf("after the cooldown: %v", err)
	}
}
