package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// TestMVPPolls walks a series poll through the API: opened by the list,
// voted in, then closed with its result.
func TestMVPPolls(t *testing.T) {
	h := newAuthHarness(t, "http://localhost:5173")
	seed, err := league.ReadSeedFile("../../seed/season-2026-27.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(t.Context(), h.db, false); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`
		UPDATE series SET score_a = 2, score_b = 1 WHERE id = (
			SELECT se.id FROM series se
			JOIN teams ta ON ta.id = se.team_a_id JOIN teams tb ON tb.id = se.team_b_id
			WHERE ta.tag = 'JDG' AND tb.tag = 'MDP')`); err != nil {
		t.Fatal(err)
	}
	player := func(nickname string) float64 {
		var id int64
		if err := h.db.QueryRow(`SELECT id FROM players WHERE nickname = ?`, nickname).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return float64(id)
	}
	sato, koba := player("Sato"), player("Koba") // Koba's team did not play

	opened := time.Date(2026, time.December, 12, 23, 0, 0, 0, time.UTC)
	now := opened
	h.s.now = func() time.Time { return now }
	session := h.signIn()
	poll := "/api/mvp/polls/1" // the first poll the list opens
	vote := func(id float64) string { return fmt.Sprintf(`{"playerId": %v}`, id) }
	wantCode := func(code string) func(*testing.T, map[string]any) {
		return func(t *testing.T, body map[string]any) {
			if body["error"] != code {
				t.Errorf("error = %v, want %s", body["error"], code)
			}
		}
	}

	tests := []struct {
		name    string
		method  string
		path    string
		body    string
		session bool
		at      time.Time
		status  int
		check   func(t *testing.T, body map[string]any)
	}{
		{
			name: "list opens the poll", method: http.MethodGet, path: "/api/mvp/polls", at: opened, status: http.StatusOK,
			check: func(t *testing.T, body map[string]any) {
				polls, _ := body["polls"].([]any)
				if len(polls) != 1 {
					t.Fatalf("polls = %v, want one", body["polls"])
				}
				p := polls[0].(map[string]any)
				if p["id"] != 1.0 || p["scope"] != "series" || p["closed"] != false || p["result"] != nil || p["myVote"] != nil {
					t.Errorf("poll = %v, want poll 1, open, no result, no vote", p)
				}
				if p["closesAt"] != opened.Add(48*time.Hour).Format(time.RFC3339) {
					t.Errorf("closesAt = %v, want 48 h after %s", p["closesAt"], opened)
				}
			},
		},
		{
			name: "detail hides the votes", method: http.MethodGet, path: poll, at: opened, status: http.StatusOK,
			check: func(t *testing.T, body map[string]any) {
				candidates, _ := body["candidates"].([]any)
				if len(candidates) != 10 {
					t.Fatalf("%d candidates, want JDG's and MDP's 10", len(candidates))
				}
				c := candidates[0].(map[string]any)
				if _, shown := c["votes"]; shown || c["nickname"] == nil || c["slug"] == nil || c["teamId"] == nil {
					t.Errorf("candidate = %v, want nickname, slug and team, no votes", c)
				}
			},
		},
		{
			name: "vote, signed out", method: http.MethodPost, path: poll + "/vote", body: vote(sato), at: opened,
			status: http.StatusUnauthorized, check: wantCode(codeUnauthorized),
		},
		{
			name: "vote, bad poll ID", method: http.MethodPost, path: "/api/mvp/polls/abc/vote", body: vote(sato),
			session: true, at: opened, status: http.StatusBadRequest, check: wantCode(codeInvalidPollID),
		},
		{
			name: "detail, bad poll ID", method: http.MethodGet, path: "/api/mvp/polls/0", at: opened,
			status: http.StatusBadRequest, check: wantCode(codeInvalidPollID),
		},
		{
			name: "vote, unknown poll", method: http.MethodPost, path: "/api/mvp/polls/99/vote", body: vote(sato),
			session: true, at: opened, status: http.StatusNotFound, check: wantCode(codePollNotFound),
		},
		{
			name: "detail, unknown poll", method: http.MethodGet, path: "/api/mvp/polls/99", at: opened,
			status: http.StatusNotFound, check: wantCode(codePollNotFound),
		},
		{
			name: "vote, malformed body", method: http.MethodPost, path: poll + "/vote", body: `{"playerId": "Sato"}`,
			session: true, at: opened, status: http.StatusBadRequest, check: wantCode(codeInvalidBody),
		},
		{
			name: "vote, no player", method: http.MethodPost, path: poll + "/vote", body: `{}`,
			session: true, at: opened, status: http.StatusBadRequest, check: wantCode(codeNotACandidate),
		},
		{
			name: "vote, not a candidate", method: http.MethodPost, path: poll + "/vote", body: vote(koba),
			session: true, at: opened, status: http.StatusBadRequest, check: wantCode(codeNotACandidate),
		},
		{
			name: "vote", method: http.MethodPost, path: poll + "/vote", body: vote(sato),
			session: true, at: opened.Add(time.Hour), status: http.StatusOK,
			check: func(t *testing.T, body map[string]any) {
				if body["myVote"] != sato || body["result"] != nil {
					t.Errorf("myVote %v, result %v; want %v and no result", body["myVote"], body["result"], sato)
				}
			},
		},
		{
			name: "list shows my vote", method: http.MethodGet, path: "/api/mvp/polls",
			session: true, at: opened.Add(time.Hour), status: http.StatusOK,
			check: func(t *testing.T, body map[string]any) {
				if p := body["polls"].([]any)[0].(map[string]any); p["myVote"] != sato {
					t.Errorf("myVote = %v, want %v", p["myVote"], sato)
				}
			},
		},
		{
			name: "vote, closed", method: http.MethodPost, path: poll + "/vote", body: vote(sato),
			session: true, at: opened.Add(48 * time.Hour), status: http.StatusConflict, check: wantCode(codePollClosed),
		},
		{
			name: "detail, closed", method: http.MethodGet, path: poll, at: opened.Add(48 * time.Hour), status: http.StatusOK,
			check: func(t *testing.T, body map[string]any) {
				result, _ := body["result"].(map[string]any)
				winners, _ := result["winners"].([]any)
				if result["votes"] != 1.0 || len(winners) != 1 || winners[0].(map[string]any)["playerId"] != sato {
					t.Errorf("result = %v, want 1 vote and Sato winning", body["result"])
				}
				for _, c := range body["candidates"].([]any) {
					if _, shown := c.(map[string]any)["votes"]; !shown {
						t.Errorf("candidate %v without votes after closing", c)
					}
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now = tt.at
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			req.Header.Set("Content-Type", "application/json")
			var resp *http.Response
			if tt.session {
				resp = h.do(req, session)
			} else {
				resp = h.do(req)
			}
			var body map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tt.status {
				t.Fatalf("status %d, want %d: %v", resp.StatusCode, tt.status, body)
			}
			tt.check(t, body)
		})
	}
}
