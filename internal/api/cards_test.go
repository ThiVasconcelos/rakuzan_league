package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
)

func TestPlayerCard(t *testing.T) {
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// Koba is on the season's roster; Nobody exists but is on no list.
	for _, q := range []string{
		`INSERT INTO seasons (id, slug, name, timezone) VALUES (1, 's', 'Season', 'America/Sao_Paulo')`,
		`INSERT INTO teams (id, season_id, tag, name, color) VALUES (1, 1, 'GEN', 'Geralmente', '#b8892f')`,
		`INSERT INTO players (id, nickname) VALUES (7, 'Koba'), (8, 'Nobody')`,
		`INSERT INTO roster_entries (team_id, player_id, position) VALUES (1, 7, 'jungle')`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	handler := New(conn, slog.New(slog.DiscardHandler), auth.Config{}, nil, time.Time{}, nil, nil, nil, nil)

	tests := []struct {
		path       string
		wantStatus int
		wantBody   map[string]any // keys checked in the JSON body
	}{
		{"/api/players/7/card", http.StatusOK, map[string]any{"status": "no_riot_account", "queue": nil}},
		{"/api/players/8/card", http.StatusNotFound, map[string]any{"error": "player_not_found"}},
		{"/api/players/abc/card", http.StatusBadRequest, map[string]any{"error": "invalid_player_id"}},
		{"/api/players/0/card", http.StatusBadRequest, map[string]any{"error": "invalid_player_id"}},
		{"/api/players/-3/card", http.StatusBadRequest, map[string]any{"error": "invalid_player_id"}},
		{"/api/players/99999999999999999999/card", http.StatusBadRequest, map[string]any{"error": "invalid_player_id"}},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d: %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type %q", ct)
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			for k, want := range tt.wantBody {
				if got, ok := body[k]; !ok || got != want {
					t.Errorf("%s = %v, want %v", k, got, want)
				}
			}
		})
	}
}
