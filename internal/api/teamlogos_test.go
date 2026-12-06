package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// logoPNG is a w×h PNG of one color, as the admin panel draws one.
func logoPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:], []byte{20, 120, 200, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// putLogo uploads body as GEN's image from the given site and content type.
func (h *accountsHarness) putLogo(path, site, contentType string, body []byte, session *http.Cookie) (int, string) {
	h.t.Helper()
	req := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Sec-Fetch-Site", site)
	var cookies []*http.Cookie
	if session != nil {
		cookies = append(cookies, session)
	}
	resp := h.do(req, cookies...)
	var answer struct {
		Error string `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&answer)
	return resp.StatusCode, answer.Error
}

// teamLogoURLs returns each team's logoUrl by tag, from GET /api/season and
// GET /api/players.
func (h *accountsHarness) teamLogoURLs() (season, players map[string]*string) {
	h.t.Helper()
	read := func(path string, teams any) {
		resp := h.get(path)
		if err := json.NewDecoder(resp.Body).Decode(teams); err != nil {
			h.t.Fatalf("GET %s: %v", path, err)
		}
	}
	type team struct {
		Tag     string  `json:"tag"`
		LogoURL *string `json:"logoUrl"`
	}
	var view struct{ Teams []team }
	byTag := func() map[string]*string {
		out := map[string]*string{}
		for _, t := range view.Teams {
			out[t.Tag] = t.LogoURL
		}
		return out
	}
	read("/api/season", &view)
	season = byTag()
	view.Teams = nil
	read("/api/players", &view)
	return season, byTag()
}

// cardLogoURL returns the logoUrl of the team on a GEN player's card
// (GET /api/players/{id}/card).
func (h *accountsHarness) cardLogoURL() *string {
	h.t.Helper()
	var player string
	if err := h.db.QueryRow(`
		SELECT player_id FROM roster_entries WHERE team_id = ? AND status = 'approved' LIMIT 1`, genID).Scan(&player); err != nil {
		h.t.Fatal(err)
	}
	var card struct {
		Player struct {
			Team struct {
				LogoURL *string `json:"logoUrl"`
			} `json:"team"`
		} `json:"player"`
	}
	path := "/api/players/" + player + "/card"
	if err := json.NewDecoder(h.get(path).Body).Decode(&card); err != nil {
		h.t.Fatalf("GET %s: %v", path, err)
	}
	return card.Player.Team.LogoURL
}

func TestTeamLogoWrites(t *testing.T) {
	h := newAdminHarness(t)
	gen := "/api/admin/teams/" + genID + "/logo"
	logo := logoPNG(t, 256, 256)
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
		{"signed out", gen, "same-origin", "image/png", logo, nil, http.StatusUnauthorized, codeUnauthorized},
		{"not an admin", gen, "same-origin", "image/png", logo, h.other, http.StatusForbidden, codeForbidden},
		{"from another site", gen, "cross-site", "image/png", logo, h.nelly, http.StatusForbidden, codeCrossOrigin},
		{"as a form", gen, "same-origin", "application/x-www-form-urlencoded", logo, h.nelly, http.StatusUnsupportedMediaType, codeJSONRequired},
		{"without a body type", gen, "same-origin", "", logo, h.nelly, http.StatusUnsupportedMediaType, codeJSONRequired},
		{"bad team id", "/api/admin/teams/x/logo", "same-origin", "image/png", logo, h.nelly, http.StatusBadRequest, codeInvalidTeamID},
		{"no such team", "/api/admin/teams/99/logo", "same-origin", "image/png", logo, h.nelly, http.StatusNotFound, "team_not_found"},
		{"empty", gen, "same-origin", "image/png", nil, h.nelly, http.StatusBadRequest, "invalid_image"},
		{"not a PNG", gen, "same-origin", "image/png", []byte("GIF89a"), h.nelly, http.StatusBadRequest, "invalid_image"},
		{"JSON", gen, "same-origin", "application/json", []byte(`{"png": "x"}`), h.nelly, http.StatusBadRequest, "invalid_image"},
		{"cut short", gen, "same-origin", "image/png", logo[:len(logo)/2], h.nelly, http.StatusBadRequest, "invalid_image"},
		{"over 512×512", gen, "same-origin", "image/png", logoPNG(t, 600, 600), h.nelly, http.StatusBadRequest, "invalid_image"},
		{"over 512 KB", gen, "same-origin", "image/png", append(bytes.Clone(logo), make([]byte, 512<<10)...), h.nelly, http.StatusBadRequest, "invalid_image"},
		{"the panel's image", gen, "same-origin", "image/png", logo, h.nelly, http.StatusNoContent, ""},
	}
	for _, tt := range tests {
		status, code := h.putLogo(tt.path, tt.site, tt.contentType, tt.body, tt.session)
		if status != tt.status || code != tt.code {
			t.Errorf("%s: PUT %s = %d %q, want %d %q", tt.name, tt.path, status, code, tt.status, tt.code)
		}
	}
	if n := h.count(`SELECT COUNT(*) FROM team_logos`); n != 1 {
		t.Errorf("%d images kept, want the one accepted", n)
	}

	// Removing: the same guards, then the letters are back.
	for _, tt := range []struct {
		name    string
		path    string
		session *http.Cookie
		status  int
		code    string
	}{
		{"not an admin", gen, h.other, http.StatusForbidden, codeForbidden},
		{"no such team", "/api/admin/teams/99/logo", h.nelly, http.StatusNotFound, "team_not_found"},
		{"admin", gen, h.nelly, http.StatusNoContent, ""},
		{"already gone", gen, h.nelly, http.StatusNoContent, ""},
	} {
		status, body := h.send(http.MethodDelete, tt.path, "", tt.session)
		if status != tt.status || tt.code != "" && body["error"] != tt.code {
			t.Errorf("%s: DELETE %s = %d %v, want %d %s", tt.name, tt.path, status, body, tt.status, tt.code)
		}
	}
	if n := h.count(`SELECT COUNT(*) FROM team_logos`); n != 0 {
		t.Errorf("%d images left after removing", n)
	}

	_, audit := h.send(http.MethodGet, "/api/admin/audit", "", h.nelly)
	var actions []string
	for _, e := range audit["entries"].([]any) {
		entry := e.(map[string]any)
		actions = append(actions, entry["action"].(string)+" "+entry["subject"].(string))
	}
	want := "team.logo.remove team:3, team.logo.remove team:3, team.logo.upload team:3"
	if got := strings.Join(actions, ", "); got != want {
		t.Errorf("audit = %s, want %s", got, want)
	}
}

func TestTeamLogoServing(t *testing.T) {
	h := newAdminHarness(t)
	season, players := h.teamLogoURLs()
	if season["GEN"] != nil || players["GEN"] != nil {
		t.Fatalf("GEN has an image before any upload: %v %v", season["GEN"], players["GEN"])
	}
	if resp := h.get("/api/teams/" + genID + "/logo"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET a missing image = %d, want 404", resp.StatusCode)
	}

	upload := func(w int) string {
		t.Helper()
		if status, code := h.putLogo("/api/admin/teams/"+genID+"/logo", "same-origin", "image/png", logoPNG(t, w, w), h.nelly); status != http.StatusNoContent {
			t.Fatalf("upload = %d %s", status, code)
		}
		season, players := h.teamLogoURLs()
		if season["GEN"] == nil || players["GEN"] == nil || *season["GEN"] != *players["GEN"] {
			t.Fatalf("after an upload: season %v, players %v", season["GEN"], players["GEN"])
		}
		if card := h.cardLogoURL(); card == nil || *card != *season["GEN"] {
			t.Errorf("after an upload: card %v, want %s", card, *season["GEN"])
		}
		if season["JDG"] != nil {
			t.Errorf("JDG has an image: %s", *season["JDG"])
		}
		return *season["GEN"]
	}
	first := upload(256)
	if !strings.HasPrefix(first, "/api/teams/"+genID+"/logo?v=") {
		t.Fatalf("logoUrl = %s", first)
	}

	resp := h.get(first)
	body, _ := io.ReadAll(resp.Body)
	etag := resp.Header.Get("ETag")
	img, err := png.Decode(bytes.NewReader(body))
	switch {
	case resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png":
		t.Fatalf("GET %s = %d %s", first, resp.StatusCode, resp.Header.Get("Content-Type"))
	case err != nil || img.Bounds().Dx() != 256:
		t.Errorf("served image: %v, %v", err, img)
	case resp.Header.Get("Cache-Control") != "public, max-age=31536000, immutable":
		t.Errorf("Cache-Control at the current version = %q", resp.Header.Get("Cache-Control"))
	case etag == "":
		t.Error("no ETag")
	}

	// Without its version (or with an old one) the image revalidates.
	for _, path := range []string{"/api/teams/" + genID + "/logo", "/api/teams/" + genID + "/logo?v=old"} {
		if resp := h.get(path); resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != "no-cache" {
			t.Errorf("GET %s = %d, Cache-Control %q; want 200, no-cache", path, resp.StatusCode, resp.Header.Get("Cache-Control"))
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/api/teams/"+genID+"/logo", nil)
	req.Header.Set("If-None-Match", etag)
	if resp := h.do(req); resp.StatusCode != http.StatusNotModified {
		t.Errorf("revalidating an unchanged image = %d, want 304", resp.StatusCode)
	}

	// A new image is a new URL; the old version is no longer cached for good.
	second := upload(128)
	if second == first {
		t.Errorf("a new image kept the URL %s", first)
	}
	if resp := h.get(first); resp.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("the old URL is still cached for good: %q", resp.Header.Get("Cache-Control"))
	}

	if status, _ := h.send(http.MethodDelete, "/api/admin/teams/"+genID+"/logo", "", h.nelly); status != http.StatusNoContent {
		t.Fatalf("remove = %d", status)
	}
	if season, players := h.teamLogoURLs(); season["GEN"] != nil || players["GEN"] != nil || h.cardLogoURL() != nil {
		t.Errorf("after removing: season %v, players %v, card %v", season["GEN"], players["GEN"], h.cardLogoURL())
	}
	if resp := h.get(second); resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET a removed image = %d, want 404", resp.StatusCode)
	}
	if resp := h.get("/api/teams/x/logo"); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("GET a bad team id = %d, want 400", resp.StatusCode)
	}
}
