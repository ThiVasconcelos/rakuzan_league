package api

import (
	"net/http"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/stats"
)

const (
	codeInvalidPlayerID = "invalid_player_id"
	codePlayerNotFound  = "player_not_found"
	codeInvalidPosition = "invalid_position"
)

// playerCard returns the stat card of a player of the current season's
// list (seasonPlayer) at ?position= (a lane; none for each view's own
// position), with its headline tiles and recent form: stats.Card.
func (s *server) playerCard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.seasonPlayer(w, r)
	if !ok {
		return
	}
	role, ok := queryRole(w, r)
	if !ok {
		return
	}
	card, err := stats.BuildCard(r.Context(), s.db, p.ID, role)
	if err != nil {
		s.fail(w, "build player card", err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

// queryRole reads the role in ?position=: a lane, or empty for none
// (docs/players.md, Per-role views). Otherwise it writes the 400
// invalid_position and returns false.
func queryRole(w http.ResponseWriter, r *http.Request) (league.Position, bool) {
	role, err := cards.ParseRole(r.URL.Query().Get("position"))
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidPosition)
		return "", false
	}
	return role, true
}
