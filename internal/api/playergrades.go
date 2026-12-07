package api

import (
	"fmt"
	"net/http"

	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Admin hands on a player (docs/league_rules.md, Card images and grades;
// docs/tavern.md, Engine): a provisional Nota Rakuzan, and Krakens given
// or taken. Both go to the audit log with their detail.

func (s *server) playerGradeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/admin/players/{id}/grade", s.requireAdmin(s.adminSetPlayerGrade))
	mux.HandleFunc("DELETE /api/admin/players/{id}/grade", s.requireAdmin(s.adminRemovePlayerGrade))
	mux.HandleFunc("PUT /api/admin/players/{id}/krakens", s.requireRoot(s.adminAdjustKrakens)) // the root admins only
}

// adminSetPlayerGrade sets the provisional grade, {"grade": 72} (55–99).
func (s *server) adminSetPlayerGrade(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPlayerID)
	if !ok {
		return
	}
	var body struct {
		Grade int `json:"grade"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	err := league.SetPlayerGrade(r.Context(), s.db, id, body.Grade, u.ID, s.now())
	if err == nil {
		s.audit(r, "player.grade.set", fmt.Sprintf("player:%d", id), map[string]any{"grade": body.Grade})
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// adminRemovePlayerGrade drops the provisional grade.
func (s *server) adminRemovePlayerGrade(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPlayerID)
	if !ok {
		return
	}
	err := league.RemovePlayerGrade(r.Context(), s.db, id)
	if err == nil {
		s.audit(r, "player.grade.remove", fmt.Sprintf("player:%d", id), nil)
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// adminAdjustKrakens gives or takes Krakens, {"amount": -50, "reason":
// "…"}: 200 {"balance"} after; 400 invalid_amount, 409 not_participant.
// Root admins only (the user, 2026-12-06: "apenas pitbull pode").
func (s *server) adminAdjustKrakens(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPlayerID)
	if !ok {
		return
	}
	var body struct {
		Amount int64  `json:"amount"`
		Reason string `json:"reason"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if len(body.Reason) > 200 {
		body.Reason = body.Reason[:200]
	}
	balance, err := s.bets.Adjust(r.Context(), id, body.Amount, s.now())
	if err == nil {
		s.audit(r, "player.krakens", fmt.Sprintf("player:%d", id), map[string]any{"amount": body.Amount, "reason": body.Reason, "balance": balance})
	}
	s.writePanel(w, http.StatusOK, map[string]int64{"balance": balance}, err)
}
