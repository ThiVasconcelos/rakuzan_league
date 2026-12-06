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

// Team images (docs/league_rules.md, Team images): an admin uploads or
// removes a team's image; anyone loads it from the URL the team JSON
// carries (logoUrl), which names the image's version.

const codeLogoNotFound = "logo_not_found"

// teamLogoRoutes registers the routes for team images.
func (s *server) teamLogoRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/teams/{id}/logo", s.teamLogo)
	mux.HandleFunc("PUT /api/admin/teams/{id}/logo", s.requireAdmin(s.adminSetLogo))
	mux.HandleFunc("DELETE /api/admin/teams/{id}/logo", s.requireAdmin(s.adminRemoveLogo))
}

// teamLogo serves a team's image. Asked at its current version, as logoUrl
// asks, the answer is cached for good: a new image has a new URL. Any other
// request revalidates (ETag).
func (s *server) teamLogo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidTeamID)
	if !ok {
		return
	}
	png, version, err := league.TeamLogo(r.Context(), s.db, id)
	if errors.Is(err, league.ErrNoLogo) {
		writeError(w, http.StatusNotFound, codeLogoNotFound)
		return
	}
	if err != nil {
		s.fail(w, "load team image", err)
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

// adminSetLogo keeps the body, a PNG sent as image/png — the one write that
// is not JSON (docs/auth.md, Protecting endpoints) — as the team's image.
func (s *server) adminSetLogo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidTeamID)
	if !ok {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, league.MaxLogoBytes))
	if err != nil {
		s.writePanel(w, 0, nil, league.ErrInvalidLogo) // over the limit, or the upload broke off
		return
	}
	version, err := league.SetTeamLogo(r.Context(), s.db, id, data)
	if err == nil {
		s.audit(r, "team.logo.upload", fmt.Sprintf("team:%d", id), map[string]string{"version": version})
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// adminRemoveLogo removes the team's image: its tags show the letters again.
func (s *server) adminRemoveLogo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidTeamID)
	if !ok {
		return
	}
	err := league.RemoveTeamLogo(r.Context(), s.db, id)
	if err == nil {
		s.audit(r, "team.logo.remove", fmt.Sprintf("team:%d", id), nil)
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}
