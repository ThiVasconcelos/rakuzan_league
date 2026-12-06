package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/stats"
)

const (
	codeInvalidView         = "invalid_view"
	codeInvalidLimit        = "invalid_limit"
	codeInvalidOffset       = "invalid_offset"
	codeTooFewChampionGames = "too_few_champion_games"
	codeTooFewRoleGames     = "too_few_role_games"
)

// detailRoutes registers the player card's details panel, game list and
// champion table (docs/players.md, API). Public, like the card.
func (s *server) detailRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/players/{id}/details", s.playerDetails)
	mux.HandleFunc("GET /api/players/{id}/games", s.playerGames)
	mux.HandleFunc("GET /api/players/{id}/champions", s.playerChampions)
	mux.HandleFunc("GET /api/players/{id}/records", s.playerRecords)
	mux.HandleFunc("GET /api/players/{id}/together", s.playerTogether)
	mux.HandleFunc("GET /api/records", s.leagueRecords)
	mux.HandleFunc("GET /api/players/{id}/matchups", s.playerMatchups)
	mux.HandleFunc("GET /api/championship/stats", s.championshipStats)
}

// playerRecords returns a player's ranked records (stats.PlayerRecords).
func (s *server) playerRecords(w http.ResponseWriter, r *http.Request) {
	p, ok := s.seasonPlayer(w, r)
	if !ok {
		return
	}
	records, err := stats.BuildPlayerRecords(r.Context(), s.db, p.ID)
	if err != nil {
		s.fail(w, "build player records", err)
		return
	}
	writeJSON(w, http.StatusOK, records)
}

// playerTogether returns who the player queued ranked games with, when
// both chose to show it (stats.BuildTogether).
func (s *server) playerTogether(w http.ResponseWriter, r *http.Request) {
	p, ok := s.seasonPlayer(w, r)
	if !ok {
		return
	}
	together, err := stats.BuildTogether(r.Context(), s.db, p.ID)
	if err != nil {
		s.fail(w, "build player together", err)
		return
	}
	writeJSON(w, http.StatusOK, together)
}

// leagueRecords returns the season's championship records
// (stats.LeagueRecords).
func (s *server) leagueRecords(w http.ResponseWriter, r *http.Request) {
	records, err := stats.BuildLeagueRecords(r.Context(), s.db)
	if err != nil {
		s.fail(w, "build league records", err)
		return
	}
	writeJSON(w, http.StatusOK, records)
}

// playerMatchups returns the champions the player faced in lane in ranked,
// at ?position= (stats.BuildMatchups).
func (s *server) playerMatchups(w http.ResponseWriter, r *http.Request) {
	p, ok := s.seasonPlayer(w, r)
	if !ok {
		return
	}
	role, ok := queryRole(w, r)
	if !ok {
		return
	}
	if role == cards.RoleAll {
		role = ""
	}
	matchups, err := stats.BuildMatchups(r.Context(), s.db, p.ID, role)
	if viewError(w, err) {
		return
	}
	if err != nil {
		s.fail(w, "build matchups", err)
		return
	}
	writeJSON(w, http.StatusOK, matchups)
}

// championshipStats returns the season's championship games by role and
// the champion meta (stats.BuildChampionshipStats).
func (s *server) championshipStats(w http.ResponseWriter, r *http.Request) {
	out, err := stats.BuildChampionshipStats(r.Context(), s.db)
	if err != nil {
		s.fail(w, "build championship stats", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// viewQuery reads the player, ?view=ranked|league and ?position= (a lane;
// none for the view's own position) every view endpoint takes. Otherwise
// it writes the error and returns false.
func (s *server) viewQuery(w http.ResponseWriter, r *http.Request) (league.SeasonPlayer, stats.View, league.Position, bool) {
	p, ok := s.seasonPlayer(w, r)
	if !ok {
		return league.SeasonPlayer{}, "", "", false
	}
	view, err := stats.ParseView(r.URL.Query().Get("view"))
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidView)
		return league.SeasonPlayer{}, "", "", false
	}
	role, ok := queryRole(w, r)
	if role == cards.RoleAll {
		role = "" // the overall role reads the view's own position here
	}
	return p, view, role, ok
}

// viewError writes the 400 of a role or champion the view does not offer
// and reports true; false for any other error.
func viewError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, stats.ErrTooFewRoleGames):
		writeError(w, http.StatusBadRequest, codeTooFewRoleGames)
	case errors.Is(err, stats.ErrTooFewChampionGames):
		writeError(w, http.StatusBadRequest, codeTooFewChampionGames)
	default:
		return false
	}
	return true
}

// playerDetails returns the "Mais detalhes" panel of a player of the
// current season's list in ?view=ranked|league at ?position=, over one
// champion's games with ?champion={id} (stats.Details).
func (s *server) playerDetails(w http.ResponseWriter, r *http.Request) {
	p, view, role, ok := s.viewQuery(w, r)
	if !ok {
		return
	}
	details, err := stats.BuildDetails(r.Context(), s.db, p.ID, view, role, r.URL.Query().Get("champion"))
	if viewError(w, err) {
		return
	}
	if err != nil {
		s.fail(w, "build player details", err)
		return
	}
	writeJSON(w, http.StatusOK, details)
}

// playerGames returns a player's latest games in ?view=ranked|league at
// ?position=, at most ?limit (1 to stats.MaxGames, default
// stats.DefaultGames), newest first, one champion's with ?champion={id}
// (stats.GameList).
func (s *server) playerGames(w http.ResponseWriter, r *http.Request) {
	p, view, role, ok := s.viewQuery(w, r)
	if !ok {
		return
	}
	limit := stats.DefaultGames
	if q := r.URL.Query().Get("limit"); q != "" {
		var err error
		if limit, err = strconv.Atoi(q); err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidLimit)
			return
		}
	}
	offset := 0
	if q := r.URL.Query().Get("offset"); q != "" {
		var err error
		if offset, err = strconv.Atoi(q); err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidOffset)
			return
		}
	}
	games, err := stats.BuildGames(r.Context(), s.db, p.ID, view, limit, offset, role, r.URL.Query().Get("champion"))
	if errors.Is(err, stats.ErrInvalidLimit) {
		writeError(w, http.StatusBadRequest, codeInvalidLimit)
		return
	}
	if errors.Is(err, stats.ErrInvalidOffset) {
		writeError(w, http.StatusBadRequest, codeInvalidOffset)
		return
	}
	if viewError(w, err) {
		return
	}
	if err != nil {
		s.fail(w, "build player games", err)
		return
	}
	writeJSON(w, http.StatusOK, games)
}

// playerChampions returns a player's champion table in ?view=ranked|league
// at ?position= (stats.ChampionTable).
func (s *server) playerChampions(w http.ResponseWriter, r *http.Request) {
	p, view, role, ok := s.viewQuery(w, r)
	if !ok {
		return
	}
	table, err := stats.BuildChampions(r.Context(), s.db, p.ID, view, role)
	if viewError(w, err) {
		return
	}
	if err != nil {
		s.fail(w, "build player champions", err)
		return
	}
	writeJSON(w, http.StatusOK, table)
}
