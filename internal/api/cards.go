package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
)

const (
	codeInvalidPlayerID = "invalid_player_id"
	codePlayerNotFound  = "player_not_found"
)

// playerCard returns a player's stat card; the JSON shape is cards.Card.
func (s *server) playerCard(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, codeInvalidPlayerID)
		return
	}
	card, err := cards.Build(r.Context(), s.db, id)
	if errors.Is(err, cards.ErrPlayerNotFound) {
		writeError(w, http.StatusNotFound, codePlayerNotFound)
		return
	}
	if err != nil {
		s.fail(w, "build player card", err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}
