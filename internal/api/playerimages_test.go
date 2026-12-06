package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// TestPlayerImages: only an admin uploads a player's card image, a PNG
// within the limits; the card JSON tells its URL; removing it brings the
// champion art back; both go to the audit log.
func TestPlayerImages(t *testing.T) {
	h := newAdminHarness(t)
	koba := itoa(h.playerID("Koba"))
	path := "/api/admin/players/" + koba + "/image"
	image := logoPNG(t, 640, 480)
	tests := []struct {
		name        string
		path        string
		site        string
		contentType string
		body        []byte
		session     *http.Cookie
		status      int
		code        string
	}{
		{"signed out", path, "same-origin", "image/png", image, nil, http.StatusUnauthorized, codeUnauthorized},
		{"not an admin", path, "same-origin", "image/png", image, h.other, http.StatusForbidden, codeForbidden},
		{"from another site", path, "cross-site", "image/png", image, h.nelly, http.StatusForbidden, codeCrossOrigin},
		{"bad player id", "/api/admin/players/x/image", "same-origin", "image/png", image, h.nelly, http.StatusBadRequest, codeInvalidPlayerID},
		{"no such player", "/api/admin/players/9999/image", "same-origin", "image/png", image, h.nelly, http.StatusNotFound, codePlayerNotFound},
		{"not a PNG", path, "same-origin", "image/png", []byte("GIF89a"), h.nelly, http.StatusBadRequest, "invalid_image"},
		{"over 1024 wide", path, "same-origin", "image/png", logoPNG(t, 1100, 400), h.nelly, http.StatusBadRequest, "invalid_image"},
		{"over 1 MB", path, "same-origin", "image/png", append(bytes.Clone(image), make([]byte, 1<<20)...), h.nelly, http.StatusBadRequest, "invalid_image"},
		{"the panel's image", path, "same-origin", "image/png", image, h.nelly, http.StatusNoContent, ""},
	}
	for _, tt := range tests {
		status, code := h.putLogo(tt.path, tt.site, tt.contentType, tt.body, tt.session)
		if status != tt.status || code != tt.code {
			t.Errorf("%s: PUT %s = %d %q, want %d %q", tt.name, tt.path, status, code, tt.status, tt.code)
		}
	}
	if n := h.count(`SELECT COUNT(*) FROM player_images`); n != 1 {
		t.Errorf("%d images kept, want the one accepted", n)
	}

	// The players list and the card tell the image's URL; it serves, cached at its version.
	resp := h.get("/api/players")
	var list struct {
		Players []struct {
			Nickname string  `json:"nickname"`
			ImageURL *string `json:"imageUrl"`
		} `json:"players"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	var url string
	for _, p := range list.Players {
		if p.Nickname == "Koba" && p.ImageURL != nil {
			url = *p.ImageURL
		}
	}
	if !strings.HasPrefix(url, "/api/players/"+koba+"/image?v=") {
		t.Fatalf("Koba's imageUrl = %q", url)
	}
	if resp := h.get(url); resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" ||
		!strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("GET %s = %d %s %s", url, resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Cache-Control"))
	}
	if resp := h.get("/api/players/" + koba + "/image"); resp.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("GET without a version: Cache-Control %q, want no-cache", resp.Header.Get("Cache-Control"))
	}

	if status, body := h.send(http.MethodDelete, path, "", h.other); status != http.StatusForbidden {
		t.Errorf("DELETE as a user = %d %v", status, body)
	}
	if status, body := h.send(http.MethodDelete, path, "", h.nelly); status != http.StatusNoContent {
		t.Errorf("DELETE = %d %v", status, body)
	}
	if resp := h.get("/api/players/" + koba + "/image"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET after removal = %d, want 404", resp.StatusCode)
	}
	_, audit := h.send(http.MethodGet, "/api/admin/audit", "", h.nelly)
	var actions []string
	for _, e := range audit["entries"].([]any) {
		entry := e.(map[string]any)
		actions = append(actions, entry["action"].(string))
	}
	if got := strings.Join(actions, ", "); got != "player.image.remove, player.image.upload" {
		t.Errorf("audit = %s", got)
	}
}
