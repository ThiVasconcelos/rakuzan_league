package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestTavern walks Koba (nelly's player, on GEN) through round 1 at Garen's
// table: every refusal, a bet, going broke, Samira's alms and Vel'Koz's
// loan; then Leo (other's player), who never bet, meets Sivir's fines.
func TestTavern(t *testing.T) {
	h := newAccountsHarness(t, false)
	link := func(discordID, nickname string) {
		t.Helper()
		if _, err := h.db.Exec(`UPDATE players SET user_id = (SELECT id FROM users WHERE discord_id = ?) WHERE nickname = ?`,
			discordID, nickname); err != nil {
			t.Fatal(err)
		}
	}
	link(nellyID, "Koba")
	link(otherID, "Leo")
	h.discord.user = map[string]any{"id": "80351110224678914", "username": "fan", "global_name": "Fan", "avatar": nil}
	fan := h.signIn() // linked to no player
	// Round 1's series in calendar order, and the seeded team ids.
	const (
		jdgMDP, mkoiKONO, genACC = "1", "2", "3"
		jdg, gen                 = jdgID, genID
		mkoi, acc                = "2", "4"
	)
	bet := func(series, team string, amount int) string {
		return `{"seriesId": ` + series + `, "teamId": ` + team + `, "amount": ` + itoa(int64(amount)) + `}`
	}
	tuesday := time.Date(2026, time.December, 8, 15, 0, 0, 0, time.UTC)  // round 1 windows open
	saturday := time.Date(2026, time.December, 12, 3, 0, 0, 0, time.UTC) // and closed
	now := tuesday
	h.s.now = func() time.Time { return now }

	code := func(want string) func(*testing.T, map[string]any) {
		return func(t *testing.T, body map[string]any) {
			if body["error"] != want {
				t.Errorf("error = %v, want %s", body["error"], want)
			}
		}
	}
	wallet := func(balance, debt float64, broke, alms bool) func(*testing.T, map[string]any) {
		return func(t *testing.T, body map[string]any) {
			w, _ := body["wallet"].(map[string]any)
			if w["balance"] != balance || w["debt"] != debt || w["broke"] != broke || body["almsReady"] != alms {
				t.Errorf("wallet %v, alms ready %v; want balance %v, debt %v, broke %v, alms ready %v",
					w, body["almsReady"], balance, debt, broke, alms)
			}
		}
	}
	tests := []struct {
		name    string
		method  string
		path    string
		body    string
		session *http.Cookie
		at      time.Time
		status  int
		check   func(*testing.T, map[string]any)
	}{
		{"signed out", http.MethodGet, "/api/tavern", "", nil, tuesday, http.StatusUnauthorized, code(codeUnauthorized)},
		{"no player linked", http.MethodGet, "/api/tavern", "", fan, tuesday, http.StatusForbidden, code(codeNotParticipant)},
		{"no player linked, bet", http.MethodPost, "/api/tavern/bets", bet(jdgMDP, jdg, 30), fan, tuesday,
			http.StatusForbidden, code(codeNotParticipant)},
		{"the table", http.MethodGet, "/api/tavern", "", h.nelly, tuesday, http.StatusOK,
			func(t *testing.T, body map[string]any) {
				series, _ := body["series"].([]any)
				rules, _ := body["rules"].(map[string]any)
				if len(series) != 3 || rules["startingBalance"] != 300.0 || body["nextOpens"] != nil {
					t.Errorf("table = %v, want round 1's three series and the rules", body)
				}
				first := series[0].(map[string]any)
				if first["closesAt"] != "2026-12-12T03:00:00Z" || first["minStake"] != 30.0 || first["maxStake"] != 300.0 ||
					first["myBet"] != nil {
					t.Errorf("first series = %v, want closing Saturday 00:00 BRT, stakes 30..300, no bet", first)
				}
			}},
		{"malformed bet", http.MethodPost, "/api/tavern/bets", `{"seriesId": "JDG"}`, h.nelly, tuesday,
			http.StatusBadRequest, code(codeInvalidBody)},
		{"unknown series", http.MethodPost, "/api/tavern/bets", bet("999", jdg, 30), h.nelly, tuesday,
			http.StatusNotFound, code("series_not_found")},
		{"not a side", http.MethodPost, "/api/tavern/bets", bet(jdgMDP, gen, 30), h.nelly, tuesday,
			http.StatusBadRequest, code("not_a_side")},
		{"against the own team", http.MethodPost, "/api/tavern/bets", bet(genACC, acc, 30), h.nelly, tuesday,
			http.StatusBadRequest, code("own_team")},
		{"below the minimum", http.MethodPost, "/api/tavern/bets", bet(genACC, gen, 29), h.nelly, tuesday,
			http.StatusBadRequest, code("stake_too_low")},
		{"above the balance", http.MethodPost, "/api/tavern/bets", bet(genACC, gen, 301), h.nelly, tuesday,
			http.StatusBadRequest, code("stake_too_high")},
		{"alms while rich", http.MethodPost, "/api/tavern/alms", "", h.nelly, tuesday, http.StatusConflict, code("not_broke")},
		{"loan while rich", http.MethodPost, "/api/tavern/loan", "", h.nelly, tuesday, http.StatusConflict, code("not_broke")},
		{"bet", http.MethodPost, "/api/tavern/bets", bet(genACC, gen, 100), h.nelly, tuesday, http.StatusOK,
			func(t *testing.T, body map[string]any) {
				wallet(200, 0, false, false)(t, body)
				mine := body["series"].([]any)[2].(map[string]any)
				if b, _ := mine["myBet"].(map[string]any); b["stake"] != 100.0 || mine["minStake"] != 100.0 ||
					mine["ownTeam"] != 3.0 {
					t.Errorf("GEN vs ACC = %v, want my 100 on GEN, changes from 100", mine)
				}
			}},
		{"all in", http.MethodPost, "/api/tavern/bets", bet(jdgMDP, jdg, 200), h.nelly, tuesday, http.StatusOK,
			wallet(0, 0, true, true)},
		{"bet while broke", http.MethodPost, "/api/tavern/bets", bet(mkoiKONO, mkoi, 10), h.nelly, tuesday,
			http.StatusConflict, code("broke")},
		{"alms", http.MethodPost, "/api/tavern/alms", "", h.nelly, tuesday, http.StatusOK, wallet(20, 0, false, false)},
		{"all in again", http.MethodPost, "/api/tavern/bets", bet(mkoiKONO, mkoi, 20), h.nelly, tuesday, http.StatusOK,
			wallet(0, 0, true, false)},
		{"alms twice a stage", http.MethodPost, "/api/tavern/alms", "", h.nelly, tuesday, http.StatusConflict, code("alms_taken")},
		{"loan", http.MethodPost, "/api/tavern/loan", "", h.nelly, tuesday, http.StatusOK, wallet(50, 75, false, false)},
		{"raise", http.MethodPost, "/api/tavern/bets", bet(mkoiKONO, mkoi, 70), h.nelly, tuesday, http.StatusOK,
			wallet(0, 75, true, false)},
		{"second loan", http.MethodPost, "/api/tavern/loan", "", h.nelly, tuesday, http.StatusConflict, code("loan_limit")},
		{"window closed", http.MethodPost, "/api/tavern/bets", bet(mkoiKONO, mkoi, 70), h.nelly, saturday,
			http.StatusConflict, code("window_closed")},
		{"fines", http.MethodGet, "/api/tavern", "", h.other, saturday, http.StatusOK,
			func(t *testing.T, body map[string]any) {
				notes, _ := body["notifications"].([]any)
				var fines []any
				for _, n := range notes {
					if n := n.(map[string]any); n["kind"] == "fine" {
						fines = append(fines, -n["amount"].(float64))
					}
				}
				if len(fines) != 3 || fines[0] != 30.0 || len(body["series"].([]any)) != 0 {
					t.Errorf("Leo's notifications = %v, series %v; want three fines, the first 30, no series",
						notes, body["series"])
				}
			}},
		{"fines seen", http.MethodGet, "/api/tavern", "", h.other, saturday, http.StatusOK,
			func(t *testing.T, body map[string]any) {
				if notes, _ := body["notifications"].([]any); len(notes) != 0 {
					t.Errorf("notifications again: %v", notes)
				}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now = tt.at
			status, body := h.send(tt.method, tt.path, tt.body, tt.session)
			if status != tt.status {
				t.Fatalf("status %d, want %d: %v", status, tt.status, body)
			}
			tt.check(t, body)
		})
	}
}

// TestTavernOffRoster: a user linked to a player who is on no roster this
// season, or with no season at all, does not sit at the table.
func TestTavernOffRoster(t *testing.T) {
	h := newAccountsHarness(t, false)
	if _, err := h.db.Exec(`INSERT INTO players (nickname, user_id) SELECT 'Fan', id FROM users WHERE discord_id = ?`,
		nellyID); err != nil {
		t.Fatal(err)
	}
	if status, body := h.send(http.MethodGet, "/api/tavern", "", h.nelly); status != http.StatusForbidden ||
		body["error"] != codeNotParticipant {
		t.Errorf("off the roster = %d %v, want 403 %s", status, body, codeNotParticipant)
	}
	if _, err := h.db.Exec(`DELETE FROM seasons`); err != nil {
		t.Fatal(err)
	}
	if status, body := h.send(http.MethodGet, "/api/tavern", "", h.nelly); status != http.StatusNotFound ||
		body["error"] != codeSeasonNotFound {
		t.Errorf("no season = %d %v, want 404 %s", status, body, codeSeasonNotFound)
	}
}

// TestTavernReadIsTheSitesOwn: reading the table marks Sivir's news seen, so
// only the site's own fetch reads it. Koba never bet in round 1: by Saturday
// he has three fines waiting.
func TestTavernReadIsTheSitesOwn(t *testing.T) {
	h := newAccountsHarness(t, false)
	if _, err := h.db.Exec(`UPDATE players SET user_id = (SELECT id FROM users WHERE discord_id = ?) WHERE nickname = 'Koba'`,
		nellyID); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.December, 8, 15, 0, 0, 0, time.UTC) // round 1 windows open
	h.s.now = func() time.Time { return now }
	if status, body := h.send(http.MethodGet, "/api/tavern", "", h.nelly); status != http.StatusOK {
		t.Fatalf("Tuesday's table = %d %v", status, body)
	}
	now = time.Date(2026, time.December, 12, 3, 0, 0, 0, time.UTC) // and closed

	tests := []struct {
		name       string
		site, mode string // Sec-Fetch-Site and Sec-Fetch-Mode; empty: not sent
		status     int
		notes      int
	}{
		{"a link on another site", "cross-site", "navigate", http.StatusForbidden, 0},
		{"another site's request", "cross-site", "no-cors", http.StatusForbidden, 0},
		{"a sibling site's fetch", "same-site", "cors", http.StatusForbidden, 0},
		{"a typed address", "none", "navigate", http.StatusForbidden, 0},
		{"a link on the site", "same-origin", "navigate", http.StatusForbidden, 0},
		{"the site's fetch", "same-origin", "cors", http.StatusOK, 3},
		{"the site's fetch again: seen", "same-origin", "cors", http.StatusOK, 0},
		{"no fetch metadata", "", "", http.StatusOK, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/tavern", nil)
			for name, value := range map[string]string{"Sec-Fetch-Site": tt.site, "Sec-Fetch-Mode": tt.mode} {
				if value != "" {
					req.Header.Set(name, value)
				}
			}
			resp := h.do(req, h.nelly)
			var body struct {
				Error         string `json:"error"`
				Notifications []any  `json:"notifications"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tt.status || len(body.Notifications) != tt.notes ||
				tt.status == http.StatusForbidden && body.Error != codeCrossOrigin {
				t.Errorf("= %d %+v, want %d with %d notifications", resp.StatusCode, body, tt.status, tt.notes)
			}
		})
	}
}

// TestTavernParticipants: who sits at Garen's table — a signed-in user
// linked to a player on a roster (substitutes included) or to an approved
// free agent. A free agent backs either side; a signed one, their team.
func TestTavernParticipants(t *testing.T) {
	tuesday := time.Date(2026, time.December, 8, 15, 0, 0, 0, time.UTC) // round 1 windows open
	freeAgent := func(status string) string {
		return `INSERT INTO players (nickname) VALUES ('Mike');
			INSERT INTO free_agents (season_id, player_id, status, created_at)
			SELECT 1, id, '` + status + `', '' FROM players WHERE nickname = 'Mike'`
	}
	const onMDP = `INSERT INTO roster_entries (team_id, player_id, position, status)
		SELECT ` + mdpID + `, id, 'substitute', 'approved' FROM players WHERE nickname = 'Mike'`
	tests := []struct {
		name    string
		setup   string // SQL; Mike is linked to nelly if he exists
		status  int
		ownTeam any // in JDG vs MDP, round 1's first series
	}{
		{"rostered", `UPDATE players SET nickname = 'Mike' WHERE nickname = 'Koba'`, http.StatusOK, nil},
		{"substitute", `INSERT INTO players (nickname) VALUES ('Mike');` + onMDP, http.StatusOK, 6.0},
		{"approved free agent", freeAgent("approved"), http.StatusOK, nil},
		{"free agent waiting for an admin", freeAgent("pending"), http.StatusForbidden, nil},
		{"signed free agent", freeAgent("signed") + ";" + onMDP, http.StatusOK, 6.0},
		{"signed in, linked to no player", `SELECT 1`, http.StatusForbidden, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newAccountsHarness(t, false)
			h.s.now = func() time.Time { return tuesday }
			if _, err := h.db.Exec(tt.setup); err != nil {
				t.Fatal(err)
			}
			if _, err := h.db.Exec(`UPDATE players SET user_id = (SELECT id FROM users WHERE discord_id = ?) WHERE nickname = 'Mike'`,
				nellyID); err != nil {
				t.Fatal(err)
			}
			status, body := h.send(http.MethodGet, "/api/tavern", "", h.nelly)
			if status != tt.status {
				t.Fatalf("GET /api/tavern = %d %v, want %d", status, body, tt.status)
			}
			if status != http.StatusOK {
				if body["error"] != codeNotParticipant {
					t.Errorf("error = %v, want %s", body["error"], codeNotParticipant)
				}
				return
			}
			first := body["series"].([]any)[0].(map[string]any)
			if first["ownTeam"] != tt.ownTeam || first["maxStake"] != 300.0 {
				t.Errorf("JDG vs MDP = %v, want own team %v and the starting 300", first, tt.ownTeam)
			}
		})
	}
}
