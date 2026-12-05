package api

import (
	"net/http"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
)

const (
	codeInvalidPlayerID = "invalid_player_id"
	codePlayerNotFound  = "player_not_found"
)

// playerCard returns the stat card of a player of the current season's
// list (seasonPlayer); the JSON shape is cards.Card.
func (s *server) playerCard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.seasonPlayer(w, r)
	if !ok {
		return
	}
	card, err := cards.Build(r.Context(), s.db, p.ID)
	if err != nil {
		s.fail(w, "build player card", err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}
