package api

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Card images (docs/league_rules.md, Card images): an admin uploads or
// removes a player's image; anyone loads it from the URL the card JSON
// carries (imageUrl), which names the image's version.

const codeImageNotFound = "image_not_found"

// playerImageRoutes registers the routes for card images.
func (s *server) playerImageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/players/{id}/image", s.playerImage)
	mux.HandleFunc("PUT /api/admin/players/{id}/image", s.requireAdmin(s.adminSetPlayerImage))
	mux.HandleFunc("DELETE /api/admin/players/{id}/image", s.requireAdmin(s.adminRemovePlayerImage))
}

// playerImage serves a player's card image. Asked at its current version,
// as imageUrl asks, the answer is cached for good: a new image has a new
// URL. Any other request revalidates (ETag).
func (s *server) playerImage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPlayerID)
	if !ok {
		return
	}
	png, version, err := league.PlayerImage(r.Context(), s.db, id)
	if errors.Is(err, league.ErrNoImage) {
		writeError(w, http.StatusNotFound, codeImageNotFound)
		return
	}
	if err != nil {
		s.fail(w, "load card image", err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("ETag", `"`+version+`"`)
	if r.URL.Query().Get("v") == version {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(png))
}

// adminSetPlayerImage keeps the body, a PNG sent as image/png, as the
// player's card image.
func (s *server) adminSetPlayerImage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPlayerID)
	if !ok {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, league.MaxImageBytes))
	if err != nil {
		s.writePanel(w, 0, nil, league.ErrInvalidImage) // over the limit, or the upload broke off
		return
	}
	version, err := league.SetPlayerImage(r.Context(), s.db, id, data)
	if err == nil {
		s.audit(r, "player.image.upload", fmt.Sprintf("player:%d", id), map[string]string{"version": version})
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// adminRemovePlayerImage removes the player's card image: the card shows
// the main champion's art again.
func (s *server) adminRemovePlayerImage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPlayerID)
	if !ok {
		return
	}
	err := league.RemovePlayerImage(r.Context(), s.db, id)
	if err == nil {
		s.audit(r, "player.image.remove", fmt.Sprintf("player:%d", id), nil)
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}
