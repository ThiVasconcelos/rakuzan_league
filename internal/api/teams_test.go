package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The season's first stage starts Monday 2026-12-07 in São Paulo.
var (
	beforeSeason = time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC)
	inSeason     = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
)

const novaTeam = `"tag": "nova", "name": "Nova Esports", "color": "#2e6afe"`

// freeAgent puts a new player on the season's board, approved, and returns
// their id.
func (h *accountsHarness) freeAgent(nickname string) int64 {
	h.t.Helper()
	var id int64
	if err := h.db.QueryRow(`INSERT INTO players (nickname) VALUES (?) RETURNING id`, nickname).Scan(&id); err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.db.Exec(`INSERT INTO free_agents (season_id, player_id, status, created_at) VALUES (1, ?, 'approved', '')`, id); err != nil {
		h.t.Fatal(err)
	}
	return id
}

// seasonTeams returns the teams of GET /api/season by tag.
func (h *accountsHarness) seasonTeams() map[string]map[string]any {
	h.t.Helper()
	_, season := h.send(http.MethodGet, "/api/season", "", nil)
	out := map[string]map[string]any{}
	for _, t := range season["teams"].([]any) {
		team := t.(map[string]any)
		out[team["tag"].(string)] = team
	}
	return out
}

func TestTeamAccess(t *testing.T) {
	h := newAdminHarness(t)
	h.s.now = func() time.Time { return beforeSeason }
	body := `{` + novaTeam + `, "players": [], "freeAgents": []}`
	for _, tt := range []struct {
		name    string
		session *http.Cookie
		status  int
		code    string
	}{
		{"signed out", nil, http.StatusUnauthorized, codeUnauthorized},
		{"not an admin", h.other, http.StatusForbidden, codeForbidden},
	} {
		status, answer := h.send(http.MethodPost, "/api/admin/teams", body, tt.session)
		if status != tt.status || answer["error"] != tt.code {
			t.Errorf("%s: POST /api/admin/teams = %d %v, want %d %s", tt.name, status, answer, tt.status, tt.code)
		}
	}
	for _, tt := range []struct {
		name, site, contentType string
		status                  int
	}{
		{"cross-site", "cross-site", "application/json", http.StatusForbidden},
		{"not JSON", "same-origin", "text/plain", http.StatusUnsupportedMediaType},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/admin/teams", strings.NewReader(body))
		req.Header.Set("Content-Type", tt.contentType)
		req.Header.Set("Sec-Fetch-Site", tt.site)
		if resp := h.do(req, h.nelly); resp.StatusCode != tt.status {
			t.Errorf("%s: POST /api/admin/teams = %d, want %d", tt.name, resp.StatusCode, tt.status)
		}
	}
	if n := h.count(`SELECT COUNT(*) FROM teams`); n != 6 {
		t.Errorf("%d teams after the refused requests, want 6", n)
	}
}

func TestCreateTeam(t *testing.T) {
	h := newAdminHarness(t)
	h.s.now = func() time.Time { return beforeSeason }
	zed := h.freeAgent("Zed")
	players := `"players": [
		{"nickname": "Ana", "riotId": "Ana#BR1", "position": "top"},
		{"nickname": "Bia", "riotId": "Bia#BR1", "position": "jungle"},
		{"nickname": "Pitbull", "riotId": "Other#BR1", "position": "mid"}]`

	tests := []struct {
		name   string
		body   string
		status int
		code   string
	}{
		{"invalid color", `{"tag": "NOVA", "name": "Nova", "color": "#777777", "players": [], "freeAgents": []}`, http.StatusBadRequest, "invalid_color"},
		{"tag of a team", `{"tag": "jdg", "name": "Nova", "color": "#2e6afe", "players": [], "freeAgents": []}`, http.StatusConflict, "tag_taken"},
		{"a player who is no free agent", `{` + novaTeam + `, "players": [], "freeAgents": [{"playerId": ` + itoa(h.playerID("Pitbull")) + `, "position": "bot"}]}`, http.StatusConflict, "not_free_agent"},
		{"malformed", `{"tag": 7}`, http.StatusBadRequest, codeInvalidBody},
		{"created", `{` + novaTeam + `, ` + players + `, "freeAgents": [{"playerId": ` + itoa(zed) + `, "position": "bot"}], "applicationId": 0}`, http.StatusCreated, ""},
		{"tag taken by the new team", `{` + novaTeam + `, "players": [], "freeAgents": []}`, http.StatusConflict, "tag_taken"},
	}
	for _, tt := range tests {
		status, answer := h.send(http.MethodPost, "/api/admin/teams", tt.body, h.nelly)
		if status != tt.status || tt.code != "" && answer["error"] != tt.code {
			t.Errorf("%s: POST /api/admin/teams = %d %v, want %d %s", tt.name, status, answer, tt.status, tt.code)
		}
		if tt.status != http.StatusCreated {
			continue
		}
		// Pitbull's nickname is taken: the team is created without him.
		if failed, _ := answer["failed"].([]any); len(failed) != 1 ||
			!jsonEqual(failed[0], map[string]any{"index": float64(2), "error": "nickname_taken"}) {
			t.Errorf("failed players = %v, want Pitbull's nickname taken", answer["failed"])
		}
	}

	nova := h.seasonTeams()["NOVA"]
	if nova == nil || nova["name"] != "Nova Esports" || nova["withdrawn"] != false {
		t.Fatalf("NOVA in the season = %v", nova)
	}
	var nicknames []string
	for _, r := range nova["roster"].([]any) {
		nicknames = append(nicknames, r.(map[string]any)["nickname"].(string))
	}
	if want := []string{"Ana", "Bia", "Zed"}; !jsonEqual(nicknames, want) {
		t.Errorf("NOVA's roster = %v, want %v", nicknames, want)
	}
	if n := h.count(`SELECT COUNT(*) FROM free_agents WHERE player_id = ? AND status = 'signed'`, zed); n != 1 {
		t.Error("Zed is still on the board")
	}
	if n := h.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'team.create'`); n != 1 {
		t.Errorf("%d team.create audit entries, want 1", n)
	}
	if n := h.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'roster.add'`); n != 3 {
		t.Errorf("%d roster.add audit entries, want 3", n)
	}

	// Once the season started no team joins it.
	h.s.now = func() time.Time { return inSeason }
	body := `{"tag": "LATE", "name": "Late Comers", "color": "#2e6afe", "players": [], "freeAgents": []}`
	if status, answer := h.send(http.MethodPost, "/api/admin/teams", body, h.nelly); status != http.StatusConflict || answer["error"] != "season_started" {
		t.Errorf("POST /api/admin/teams in the season = %d %v, want 409 season_started", status, answer)
	}
}

func TestTeamApplications(t *testing.T) {
	h := newAdminHarness(t)
	h.s.now = func() time.Time { return beforeSeason }
	body := `{` + novaTeam + `, "players": [
		{"nickname": "Ana", "riotId": "Ana#BR1", "position": "top"},
		{"nickname": "Bia", "riotId": "Bia#BR1", "position": "jungle"},
		{"nickname": "Cris", "riotId": "Cris#BR1", "position": "mid"},
		{"nickname": "Duda", "riotId": "Duda#BR1", "position": "bot"},
		{"nickname": "Edu", "riotId": "Edu#BR1", "position": "support"}]}`
	status, app := h.send(http.MethodPost, "/api/team-applications", body, h.other)
	if status != http.StatusCreated {
		t.Fatalf("POST /api/team-applications = %d %v", status, app)
	}
	id := itoa(int64(app["id"].(float64)))

	listed := func() []any {
		h.t.Helper()
		status, answer := h.send(http.MethodGet, "/api/admin/team-applications", "", h.nelly)
		if status != http.StatusOK {
			h.t.Fatalf("GET /api/admin/team-applications = %d %v", status, answer)
		}
		return answer["applications"].([]any)
	}
	if apps := listed(); len(apps) != 0 {
		t.Errorf("a pending application is offered: %v", apps)
	}
	if status, _ := h.send(http.MethodPost, "/api/admin/team-applications/"+id+"/approve", "", h.nelly); status != http.StatusNoContent {
		t.Fatalf("approve = %d", status)
	}
	apps := listed()
	if len(apps) != 1 || apps[0].(map[string]any)["tag"] != "NOVA" || apps[0].(map[string]any)["user"] == nil {
		t.Fatalf("approved applications = %v, want NOVA with its captain", apps)
	}
	if status, _ := h.send(http.MethodPost, "/api/admin/teams", `{`+novaTeam+`, "players": [], "freeAgents": [], "applicationId": `+id+`}`, h.nelly); status != http.StatusCreated {
		t.Fatalf("create from the application = %d", status)
	}
	if apps := listed(); len(apps) != 0 {
		t.Errorf("an application whose team exists is still offered: %v", apps)
	}
	if status, _ := h.send(http.MethodGet, "/api/admin/team-applications", "", h.other); status != http.StatusForbidden {
		t.Errorf("GET /api/admin/team-applications by a player = %d, want 403", status)
	}
}

func TestEditTeam(t *testing.T) {
	h := newAdminHarness(t)
	h.s.now = func() time.Time { return inSeason }
	kono := "/api/admin/teams/5"
	tests := []struct {
		name   string
		path   string
		body   string
		status int
		code   string
	}{
		{"name and color", kono, `{"tag": "KONO", "name": "Kono Dio Da", "color": "#e0b400"}`, http.StatusNoContent, ""},
		{"invalid name", kono, `{"tag": "KONO", "name": "K", "color": "#1fa97a"}`, http.StatusBadRequest, "invalid_team_name"},
		{"unknown team", "/api/admin/teams/99", `{"tag": "X9", "name": "Nobody", "color": "#1fa97a"}`, http.StatusNotFound, "team_not_found"},
		{"bad id", "/api/admin/teams/x", `{}`, http.StatusBadRequest, codeInvalidTeamID},
	}
	for _, tt := range tests {
		status, answer := h.send(http.MethodPatch, tt.path, tt.body, h.nelly)
		if status != tt.status || tt.code != "" && answer["error"] != tt.code {
			t.Errorf("%s: PATCH %s = %d %v, want %d %s", tt.name, tt.path, status, answer, tt.status, tt.code)
		}
	}
	if team := h.seasonTeams()["KONO"]; team["name"] != "Kono Dio Da" || team["color"] != "#e0b400" {
		t.Errorf("KONO = %v", team)
	}
	// The tag changes during the season too (2026-12-09).
	if status, answer := h.send(http.MethodPatch, kono, `{"tag": "KND", "name": "Kono Dio Da", "color": "#e0b400"}`, h.nelly); status != http.StatusNoContent {
		t.Fatalf("tag during the season: %d %v", status, answer)
	}
	if team := h.seasonTeams()["KND"]; team["name"] != "Kono Dio Da" {
		t.Errorf("KND = %v", team)
	}
	if n := h.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'team.edit'`); n != 2 {
		t.Errorf("%d team.edit audit entries, want 2", n)
	}
}

// dispositions is the removal body for a team: every player on its roster
// with d, the first one made a free agent.
func (h *accountsHarness) dispositions(tag string) string {
	h.t.Helper()
	var parts []string
	for i, r := range h.seasonTeams()[tag]["roster"].([]any) {
		d := `"remove"`
		if i == 0 {
			d = `"free_agent"`
		}
		parts = append(parts, `"`+itoa(int64(r.(map[string]any)["playerId"].(float64)))+`": `+d)
	}
	return `{"players": {` + strings.Join(parts, ", ") + `}}`
}

func TestRemoveTeam(t *testing.T) {
	h := newAdminHarness(t)
	h.s.now = func() time.Time { return inSeason }
	kono, mdp := "/api/admin/teams/5", "/api/admin/teams/"+mdpID
	konoBody := h.dispositions("KONO")
	konoFirst := h.seasonTeams()["KONO"]["roster"].([]any)[0].(map[string]any)["nickname"].(string)

	// Refusals first: nothing changes.
	for _, tt := range []struct {
		name, path, body string
		status           int
		code             string
	}{
		{"a player without a disposition", kono, `{"players": {}}`, http.StatusBadRequest, "invalid_disposition"},
		{"unknown team", "/api/admin/teams/99", `{"players": {}}`, http.StatusNotFound, "team_not_found"},
		{"bad id", "/api/admin/teams/x", `{"players": {}}`, http.StatusBadRequest, codeInvalidTeamID},
	} {
		status, answer := h.send(http.MethodPost, tt.path+"/remove", tt.body, h.nelly)
		if status != tt.status || answer["error"] != tt.code {
			t.Errorf("%s: POST %s/remove = %d %v, want %d %s", tt.name, tt.path, status, answer, tt.status, tt.code)
		}
	}
	if n := h.count(`SELECT COUNT(*) FROM teams`); n != 6 {
		t.Fatalf("%d teams after the refused removals, want 6", n)
	}

	// KONO has no result: it goes with its five series, round 1 keeps two.
	status, answer := h.send(http.MethodPost, kono+"/remove", konoBody, h.nelly)
	if status != http.StatusOK || !jsonEqual(answer, map[string]any{"withdrawn": false, "series": float64(5)}) {
		t.Fatalf("POST %s/remove = %d %v, want 200 {withdrawn: false, series: 5}", kono, status, answer)
	}
	_, season := h.send(http.MethodGet, "/api/season", "", nil)
	if teams := season["teams"].([]any); len(teams) != 5 {
		t.Errorf("%d teams after KONO left, want 5", len(teams))
	}
	round1 := season["stages"].([]any)[0].(map[string]any)["series"].([]any)
	if len(round1) != 2 {
		t.Errorf("round 1 has %d series, want 2 (MKOI has the bye)", len(round1))
	}
	if progress := season["progress"]; !jsonEqual(progress, map[string]any{"closed": float64(0), "total": float64(10)}) {
		t.Errorf("progress = %v, want 0 of 10", progress)
	}
	if board := h.board(); !jsonEqual(board, []string{konoFirst}) {
		t.Errorf("free agent board = %v, want %s", board, konoFirst)
	}
	if status, answer := h.send(http.MethodPost, kono+"/remove", konoBody, h.nelly); status != http.StatusNotFound || answer["error"] != "team_not_found" {
		t.Errorf("removing KONO again = %d %v, want 404 team_not_found", status, answer)
	}

	// MDP lost round 1: it withdraws, its other series are walkovers for the
	// opponents, and it stays last in the standings, withdrawn.
	if status, _ := h.send(http.MethodPut, jdgVsMDP+"/result", `{"scoreA": 2, "scoreB": 0}`, h.nelly); status != http.StatusNoContent {
		t.Fatalf("JDG × MDP result = %d", status)
	}
	status, answer = h.send(http.MethodPost, mdp+"/remove", h.dispositions("MDP"), h.nelly)
	if status != http.StatusOK || !jsonEqual(answer, map[string]any{"withdrawn": true, "series": float64(3)}) {
		t.Fatalf("POST %s/remove = %d %v, want 200 {withdrawn: true, series: 3}", mdp, status, answer)
	}
	_, season = h.send(http.MethodGet, "/api/season", "", nil)
	standings := season["standings"].([]any)
	last := standings[len(standings)-1].(map[string]any)
	if len(standings) != 5 || last["teamId"] != float64(6) || last["qualification"] != "withdrawn" || last["lost"] != float64(4) {
		t.Errorf("last standing = %v, want MDP withdrawn with 4 losses", last)
	}
	if team := h.seasonTeams()["MDP"]; team["withdrawn"] != true || len(team["roster"].([]any)) != 0 {
		t.Errorf("MDP = %v, want withdrawn with an empty roster", team)
	}
	if progress := season["progress"]; !jsonEqual(progress, map[string]any{"closed": float64(4), "total": float64(10)}) {
		t.Errorf("progress = %v, want 4 of 10", progress)
	}
	if n := h.count(`SELECT COUNT(*) FROM series WHERE (team_a_id = 6 OR team_b_id = 6) AND walkover = 1 AND score_a + score_b = 2`); n != 3 {
		t.Errorf("%d walkovers against MDP, want 3", n)
	}
	if status, answer := h.send(http.MethodPost, mdp+"/remove", `{"players": {}}`, h.nelly); status != http.StatusConflict || answer["error"] != "team_withdrawn" {
		t.Errorf("removing MDP again = %d %v, want 409 team_withdrawn", status, answer)
	}
	if status, answer := h.send(http.MethodPatch, mdp, `{"tag": "MDP", "name": "Gone", "color": "#e0b400"}`, h.nelly); status != http.StatusConflict || answer["error"] != "team_withdrawn" {
		t.Errorf("editing MDP = %d %v, want 409 team_withdrawn", status, answer)
	}
	if status, answer := h.send(http.MethodPost, mdp+"/players", `{"nickname": "Late", "riotId": "late#br1"}`, h.nelly); status != http.StatusConflict || answer["error"] != "team_withdrawn" {
		t.Errorf("adding a player to MDP = %d %v, want 409 team_withdrawn", status, answer)
	}
	for _, action := range []string{"team.remove", "team.withdraw"} {
		if n := h.count(`SELECT COUNT(*) FROM audit_log WHERE action = ?`, action); n != 1 {
			t.Errorf("%d %s audit entries, want 1", n, action)
		}
	}
}
