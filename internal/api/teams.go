package api

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/ThiVasconcelos/rakuzan_league/internal/accounts"
	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Managing teams (docs/league_rules.md, Managing teams): an admin creates a
// team before the season starts, edits one, and removes one — deleted with
// its series while it has no result, withdrawn with walkovers once it has.

// teamErrors maps the team writes' refusals to a status and a stable code;
// the tag, name and color ones are the account flows' (accountErrors), the
// withdrawn team's the panels' (panelErrors).
var teamErrors = []struct {
	err    error
	status int
	code   string
}{
	{league.ErrSeasonStarted, http.StatusConflict, "season_started"},
	{league.ErrInvalidDisposition, http.StatusBadRequest, "invalid_disposition"},
}

// teamRoutes registers the routes for managing teams.
func (s *server) teamRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/team-applications", s.requireAdmin(s.adminApplications))
	mux.HandleFunc("POST /api/admin/teams", s.requireAdmin(s.adminCreateTeam))
	mux.HandleFunc("PATCH /api/admin/teams/{id}", s.requireAdmin(s.adminEditTeam))
	mux.HandleFunc("POST /api/admin/teams/{id}/remove", s.requireAdmin(s.adminRemoveTeam))
}

// writeTeam answers a team write like writePanel, with the team writes' own
// refusals first.
func (s *server) writeTeam(w http.ResponseWriter, status int, body any, err error) {
	for _, e := range teamErrors {
		if errors.Is(err, e.err) {
			writeError(w, e.status, e.code)
			return
		}
	}
	s.writePanel(w, status, body, err)
}

// refusalCode is the stable code a roster write's error answers with, for
// the per-player report of a team creation; "internal" for an unknown one.
func refusalCode(err error) string {
	for _, e := range panelErrors {
		if errors.Is(err, e.err) {
			return e.code
		}
	}
	for _, e := range accountErrors {
		if errors.Is(err, e.err) {
			return e.code
		}
	}
	return codeInternal
}

// adminApplications returns {"applications": [...]}: the approved team
// applications no team was created from yet, oldest first — the ones
// "create from application" offers.
func (s *server) adminApplications(w http.ResponseWriter, r *http.Request) {
	apps, err := s.accounts.ApprovedTeamApplications(r.Context())
	s.writeTeam(w, http.StatusOK, map[string][]accounts.TeamApplication{"applications": apps}, err)
}

// newTeamBody is a team to create: its tag, name and color, the players to
// add by Riot ID (each as the roster flow takes them), the approved free
// agents to sign by player id, and the approved team application it comes
// from, if any.
type newTeamBody struct {
	league.TeamInput
	Players       []playerBody           `json:"players"`
	FreeAgents    []league.FreeAgentPick `json:"freeAgents"`
	ApplicationID int64                  `json:"applicationId"`
}

// failedPlayer is a player by Riot ID the roster flow refused, by their
// index in the body and the refusal's code.
type failedPlayer struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

// adminCreateTeam creates a team, {"tag", "name", "color", "players":
// [{nickname, riotId, position}], "freeAgents": [{playerId, position}],
// "applicationId"}, and answers 201 {"id", "failed": [{index, error}]}. The
// team and its free agents are one write (league.CreateTeam); the players by
// Riot ID then join one by one through the roster flow — Riot checks each —
// and the ones it refuses are reported, the team created all the same: the
// admin adds them from the Rosters tab.
func (s *server) adminCreateTeam(w http.ResponseWriter, r *http.Request) {
	var body newTeamBody
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	id, err := league.CreateTeam(r.Context(), s.db, u.ID, body.TeamInput, body.FreeAgents, body.ApplicationID, s.now())
	if err != nil {
		s.writeTeam(w, 0, nil, err)
		return
	}
	failed := []failedPlayer{}
	for i, p := range body.Players {
		added, err := s.accounts.AddPlayer(r.Context(), u.ID, id, p.Nickname, p.RiotID, p.Position)
		if err != nil {
			failed = append(failed, failedPlayer{Index: i, Error: refusalCode(err)})
			continue
		}
		s.audit(r, "roster.add", fmt.Sprintf("team:%d", id),
			map[string]any{"player": added.ID, "nickname": added.Nickname, "riotId": added.RiotID})
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "failed": failed})
}

// adminEditTeam sets a team's tag, name and color, {"tag", "name",
// "color"}; the tag changes only before the season starts.
func (s *server) adminEditTeam(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidTeamID)
	if !ok {
		return
	}
	var body league.TeamInput
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	err := league.UpdateTeam(r.Context(), s.db, u.ID, id, body, s.now())
	s.writeTeam(w, http.StatusNoContent, nil, err)
}

// adminRemoveTeam takes a team out of the season, {"players": {playerId:
// "remove" | "free_agent"}} for every player on its roster, and answers 200
// {"withdrawn", "series"}: whether the team withdrew (its series became
// walkovers) or was deleted with its series (league.RemoveTeam, which
// audits each step). The MVP polls follow the results it wrote.
func (s *server) adminRemoveTeam(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidTeamID)
	if !ok {
		return
	}
	var body struct {
		Players map[int64]league.Disposition `json:"players"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	done, err := league.RemoveTeam(r.Context(), s.db, u.ID, id, body.Players, s.now())
	if err == nil {
		s.resultsChanged(r.Context())
	}
	s.writeTeam(w, http.StatusOK, done, err)
}
