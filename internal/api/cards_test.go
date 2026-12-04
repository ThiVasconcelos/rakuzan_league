package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
)

func TestPlayerCard(t *testing.T) {
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`INSERT INTO players (id, nickname) VALUES (7, 'Koba')`); err != nil {
		t.Fatal(err)
	}
	handler := New(conn, slog.New(slog.DiscardHandler), auth.Config{})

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
