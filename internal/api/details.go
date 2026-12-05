package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/ThiVasconcelos/rakuzan_league/internal/stats"
)

const (
	codeInvalidView         = "invalid_view"
	codeInvalidLimit        = "invalid_limit"
	codeTooFewChampionGames = "too_few_champion_games"
)

// detailRoutes registers the player card's details panel and game list
// (docs/players.md, API). Public, like the card.
func (s *server) detailRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/players/{id}/details", s.playerDetails)
	mux.HandleFunc("GET /api/players/{id}/games", s.playerGames)
}

// playerDetails returns the "Mais detalhes" panel of a player of the
// current season's list in ?view=ranked|league, over one champion's games
// with ?champion={id} (stats.Details).
func (s *server) playerDetails(w http.ResponseWriter, r *http.Request) {
	p, ok := s.seasonPlayer(w, r)
	if !ok {
		return
	}
	view, err := stats.ParseView(r.URL.Query().Get("view"))
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidView)
		return
	}
	details, err := stats.BuildDetails(r.Context(), s.db, p.ID, view, r.URL.Query().Get("champion"))
	if errors.Is(err, stats.ErrTooFewChampionGames) {
		writeError(w, http.StatusBadRequest, codeTooFewChampionGames)
		return
	}
	if err != nil {
		s.fail(w, "build player details", err)
		return
	}
	writeJSON(w, http.StatusOK, details)
}

// playerGames returns a player's latest games in ?view=ranked|league, at
// most ?limit (1 to stats.MaxGames, default stats.DefaultGames), newest
// first, one champion's with ?champion={id} (stats.GameList).
func (s *server) playerGames(w http.ResponseWriter, r *http.Request) {
	p, ok := s.seasonPlayer(w, r)
	if !ok {
		return
	}
	view, err := stats.ParseView(r.URL.Query().Get("view"))
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidView)
		return
	}
	limit := stats.DefaultGames
	if q := r.URL.Query().Get("limit"); q != "" {
		if limit, err = strconv.Atoi(q); err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidLimit)
			return
		}
	}
	games, err := stats.BuildGames(r.Context(), s.db, p.ID, view, limit, r.URL.Query().Get("champion"))
	switch {
	case errors.Is(err, stats.ErrInvalidLimit):
		writeError(w, http.StatusBadRequest, codeInvalidLimit)
		return
	case errors.Is(err, stats.ErrTooFewChampionGames):
		writeError(w, http.StatusBadRequest, codeTooFewChampionGames)
		return
	}
	if err != nil {
		s.fail(w, "build player games", err)
		return
	}
	writeJSON(w, http.StatusOK, games)
}
