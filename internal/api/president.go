package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/accounts"
	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// The president panel's API (docs/league_rules.md, Roles): a team's
// president confirms their series' agreed time and result, sets positions,
// proposes players and Riot IDs, and signs free agents. Every write lands
// in the audit log.

// presidentRoutes registers the routes for the president panel.
func (s *server) presidentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/president", s.requirePresident(s.presidentPanel))
	mux.HandleFunc("PUT /api/president/series/{id}/schedule", s.requirePresident(s.presidentSchedule))
	mux.HandleFunc("PUT /api/president/series/{id}/result", s.requirePresident(s.presidentResult))
	mux.HandleFunc("PUT /api/president/positions", s.requirePresident(s.presidentPositions))
	mux.HandleFunc("POST /api/president/players", s.requirePresident(s.presidentPropose))
	mux.HandleFunc("DELETE /api/president/players/{player}", s.requirePresident(s.presidentWithdraw))
	mux.HandleFunc("PUT /api/president/players/{player}/riot-id", s.requirePresident(s.presidentRiotID))
	mux.HandleFunc("POST /api/president/signings", s.requirePresident(s.presidentSign))
	mux.HandleFunc("DELETE /api/president/signings/{id}", s.requirePresident(s.presidentCancelSigning))
}

// presidentHandler is a president panel handler: teamID is the team the
// signed-in user presides.
type presidentHandler func(w http.ResponseWriter, r *http.Request, teamID int64)

// requirePresident is requireUser for team presidents only: others get 403
// not_president.
func (s *server) requirePresident(next presidentHandler) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFrom(r.Context())
		teamID, err := league.PresidentTeam(r.Context(), s.db, u.ID)
		if err != nil {
			s.writePanel(w, 0, nil, err)
			return
		}
		next(w, r, teamID)
	})
}

// presidentView is GET /api/president.
type presidentView struct {
	Team          accounts.Roster       `json:"team"`          // every entry, pending ones included
	Confirmations []league.Confirmation `json:"confirmations"` // on the team's series, both sides'
	Signings      []accounts.Signing    `json:"signings"`      // the team's, newest first
	// CompetitionRunning: a signing now waits for an admin. The board to
	// sign from is the players list (GET /api/players).
	CompetitionRunning bool `json:"competitionRunning"`
}

func (s *server) presidentPanel(w http.ResponseWriter, r *http.Request, teamID int64) {
	ctx := r.Context()
	var (
		v   presidentView
		err error
	)
	for _, load := range []func() error{
		func() (err error) { v.Team, err = s.accounts.TeamRoster(ctx, teamID); return },
		func() (err error) { v.Confirmations, err = league.TeamConfirmations(ctx, s.db, teamID); return },
		func() (err error) { v.Signings, err = s.accounts.TeamSignings(ctx, teamID); return },
		func() error {
			season, err := league.LoadCurrentSeason(ctx, s.db)
			v.CompetitionRunning = err == nil && season.CompetitionRunning(s.now())
			return err
		},
	} {
		if err = load(); err != nil {
			break
		}
	}
	s.writePanel(w, http.StatusOK, v, err)
}

// confirmedView answers a president's confirmation: official once both
// presidents confirmed the same value.
type confirmedView struct {
	Official bool `json:"official"`
}

// presidentSchedule confirms the agreed time of the team's series,
// {"scheduledAt": "2026-12-09T23:00:00Z"}.
func (s *server) presidentSchedule(w http.ResponseWriter, r *http.Request, teamID int64) {
	id, ok := pathID(w, r, "id", codeInvalidSeriesID)
	if !ok {
		return
	}
	var body struct {
		ScheduledAt time.Time `json:"scheduledAt"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	official, err := league.Confirm(r.Context(), s.db, u.ID, teamID, id, league.ConfirmSchedule, body.ScheduledAt, 0, 0, s.now())
	if err == nil {
		s.audit(r, "series.confirm_schedule", fmt.Sprintf("series:%d", id),
			map[string]any{"team": teamID, "scheduledAt": body.ScheduledAt, "official": official})
	}
	s.writePanel(w, http.StatusOK, confirmedView{official}, err)
}

// presidentResult confirms the result of the team's series, a played score
// {"scoreA": 2, "scoreB": 1}; walkovers are the admin's.
func (s *server) presidentResult(w http.ResponseWriter, r *http.Request, teamID int64) {
	id, ok := pathID(w, r, "id", codeInvalidSeriesID)
	if !ok {
		return
	}
	var body struct {
		ScoreA int `json:"scoreA"`
		ScoreB int `json:"scoreB"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	official, err := league.Confirm(r.Context(), s.db, u.ID, teamID, id, league.ConfirmResult, time.Time{}, body.ScoreA, body.ScoreB, s.now())
	if err == nil {
		s.audit(r, "series.confirm_result", fmt.Sprintf("series:%d", id),
			map[string]any{"team": teamID, "scoreA": body.ScoreA, "scoreB": body.ScoreB, "official": official})
		if official {
			s.resultsChanged(r.Context())
		}
	}
	s.writePanel(w, http.StatusOK, confirmedView{official}, err)
}

// presidentPositions sets positions on the team's roster, like
// adminPositions.
func (s *server) presidentPositions(w http.ResponseWriter, r *http.Request, teamID int64) {
	var body positionsBody
	if !readJSON(w, r, &body) {
		return
	}
	err := s.accounts.SetPositions(r.Context(), teamID, body.Positions)
	if err == nil {
		s.audit(r, "roster.positions", fmt.Sprintf("team:%d", teamID), body.Positions)
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// presidentPropose proposes a player for the team, pending an admin,
// {"nickname", "riotId", "position"}.
func (s *server) presidentPropose(w http.ResponseWriter, r *http.Request, teamID int64) {
	var body playerBody
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	p, err := s.accounts.ProposePlayer(r.Context(), u.ID, teamID, body.Nickname, body.RiotID, body.Position)
	if err == nil {
		s.audit(r, "proposal.create", fmt.Sprintf("team:%d", teamID), map[string]any{"player": p.ID, "nickname": p.Nickname, "riotId": p.RiotID})
	}
	s.writePanel(w, http.StatusCreated, p, err)
}

// presidentWithdraw withdraws the team's pending proposal of a player.
func (s *server) presidentWithdraw(w http.ResponseWriter, r *http.Request, teamID int64) {
	playerID, ok := pathID(w, r, "player", codeInvalidPlayerID)
	if !ok {
		return
	}
	err := s.accounts.RejectProposal(r.Context(), teamID, playerID)
	if err == nil {
		s.audit(r, "proposal.withdraw", fmt.Sprintf("team:%d", teamID), map[string]int64{"player": playerID})
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// presidentRiotID asks for a Riot ID on a player of the team, pending an
// admin, {"riotId": "Name#TAG"}.
func (s *server) presidentRiotID(w http.ResponseWriter, r *http.Request, teamID int64) {
	playerID, ok := pathID(w, r, "player", codeInvalidPlayerID)
	if !ok {
		return
	}
	var body struct {
		RiotID string `json:"riotId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	req, err := s.accounts.RequestRiotID(r.Context(), u.ID, teamID, playerID, body.RiotID)
	if err == nil {
		s.audit(r, "riot_id.request", fmt.Sprintf("player:%d", playerID), map[string]any{"team": teamID, "riotId": req.RiotID})
	}
	s.writePanel(w, http.StatusCreated, req, err)
}

// presidentSign signs a free agent for the team, {"playerId": 7}: final at
// once outside the competition, pending an admin while it runs.
func (s *server) presidentSign(w http.ResponseWriter, r *http.Request, teamID int64) {
	var body struct {
		PlayerID int64 `json:"playerId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	signing, err := s.accounts.SignFreeAgent(r.Context(), u.ID, teamID, body.PlayerID)
	if err == nil {
		s.audit(r, "signing.create", fmt.Sprintf("signing:%d", signing.ID),
			map[string]any{"team": teamID, "player": body.PlayerID, "status": signing.Status})
	}
	s.writePanel(w, http.StatusCreated, signing, err)
}

// presidentCancelSigning withdraws one of the team's pending signings.
func (s *server) presidentCancelSigning(w http.ResponseWriter, r *http.Request, teamID int64) {
	id, ok := pathID(w, r, "id", codeInvalidSigningID)
	if !ok {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	err := s.accounts.CancelSigning(r.Context(), u.ID, teamID, id)
	if err == nil {
		s.audit(r, "signing.cancel", fmt.Sprintf("signing:%d", id), nil)
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}
