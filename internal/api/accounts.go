package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/ThiVasconcelos/rakuzan_league/internal/accounts"
	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

const (
	codeInvalidBody    = "invalid_body"
	codeInvalidClaimID = "invalid_claim_id"
)

// accountErrors maps the account flows' refusals to a status and a stable
// code (docs/auth.md, Accounts API).
var accountErrors = []struct {
	err    error
	status int
	code   string
}{
	{league.ErrNoSeason, http.StatusNotFound, codeSeasonNotFound},
	{accounts.ErrClaimNotFound, http.StatusNotFound, "claim_not_found"},
	{accounts.ErrFreeAgentNotFound, http.StatusNotFound, "free_agent_not_found"},
	{accounts.ErrApplicationNotFound, http.StatusNotFound, "application_not_found"},
	{accounts.ErrPlayerNotFound, http.StatusNotFound, codePlayerNotFound},
	{accounts.ErrNotPending, http.StatusConflict, "not_pending"},
	{accounts.ErrNotClaimable, http.StatusConflict, "not_claimable"},
	{accounts.ErrPlayerLinked, http.StatusConflict, "player_linked"},
	{accounts.ErrNotLinked, http.StatusConflict, "not_linked"},
	{accounts.ErrUserLinked, http.StatusConflict, "user_linked"},
	{accounts.ErrTavernClosed, http.StatusConflict, "tavern_closed"},
	{accounts.ErrGuestNotFound, http.StatusNotFound, "guest_not_found"},
	{accounts.ErrUserNotFound, http.StatusNotFound, "user_not_found"},
	{accounts.ErrClaimPending, http.StatusConflict, "claim_pending"},
	{accounts.ErrNoRiotAccount, http.StatusConflict, "no_riot_account"},
	{accounts.ErrNoChallenge, http.StatusConflict, "no_icon_challenge"},
	{accounts.ErrChallengeExpired, http.StatusConflict, "icon_challenge_expired"},
	{accounts.ErrIconMismatch, http.StatusConflict, "icon_mismatch"},
	{accounts.ErrInvalidNickname, http.StatusBadRequest, "invalid_nickname"},
	{accounts.ErrNicknameTaken, http.StatusConflict, "nickname_taken"},
	{accounts.ErrInvalidRiotID, http.StatusBadRequest, "invalid_riot_id"},
	{accounts.ErrRiotIDNotFound, http.StatusUnprocessableEntity, "riot_id_not_found"},
	{accounts.ErrNotBR, http.StatusUnprocessableEntity, "riot_account_not_br"},
	{accounts.ErrRiotIDTaken, http.StatusConflict, "riot_id_taken"},
	{accounts.ErrPlayerRostered, http.StatusConflict, "player_rostered"},
	{accounts.ErrAlreadyRegistered, http.StatusConflict, "already_registered"},
	{accounts.ErrInvalidTag, http.StatusBadRequest, "invalid_tag"},
	{accounts.ErrInvalidName, http.StatusBadRequest, "invalid_team_name"},
	{accounts.ErrInvalidColor, http.StatusBadRequest, "invalid_color"},
	{accounts.ErrTagTaken, http.StatusConflict, "tag_taken"},
	{accounts.ErrRosterSize, http.StatusBadRequest, "roster_size"},
	{accounts.ErrInvalidPosition, http.StatusBadRequest, "invalid_position"},
	{accounts.ErrDuplicateNickname, http.StatusBadRequest, "duplicate_nickname"},
	{accounts.ErrDuplicateRiotID, http.StatusBadRequest, "duplicate_riot_id"},
	{accounts.ErrDuplicatePosition, http.StatusBadRequest, "duplicate_position"},
	{accounts.ErrApplicationPending, http.StatusConflict, "application_pending"},
	{accounts.ErrRiotUnavailable, http.StatusServiceUnavailable, "riot_unavailable"},
	{accounts.ErrSlowDown, http.StatusTooManyRequests, "slow_down"},
}

// accountRoutes registers the ways into the league and onto a player:
// claims, free agents and team applications (docs/league_rules.md). The
// admin decides them from the admin panel, and alone unlinks a user from
// their player.
func (s *server) accountRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/claims", s.requireUser(s.createClaim))
	mux.HandleFunc("DELETE /api/claims/{id}", s.requireUser(s.cancelClaim))
	mux.HandleFunc("POST /api/claims/{id}/icon", s.requireUser(s.claimIcon))
	mux.HandleFunc("POST /api/claims/{id}/verify", s.requireUser(s.verifyClaim))
	mux.HandleFunc("POST /api/free-agents", s.requireUser(s.registerFreeAgent))
	mux.HandleFunc("POST /api/free-agents/icon", s.requireUser(s.freeAgentIcon))
	mux.HandleFunc("POST /api/free-agents/verify", s.requireUser(s.verifyFreeAgent))
	mux.HandleFunc("POST /api/team-applications", s.requireUser(s.applyTeam))
	mux.HandleFunc("GET /api/me/requests", s.requireUser(s.myRequests))
	mux.HandleFunc("PUT /api/admin/players/{id}/link", s.requireAdmin(s.linkPlayer))
	mux.HandleFunc("DELETE /api/admin/players/{id}/link", s.requireAdmin(s.unlinkPlayer))
}

// createClaim starts the user's claim on a player, {"playerId": 7}.
func (s *server) createClaim(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PlayerID int64  `json:"playerId"`
		RiotID   string `json:"riotId"` // for a player without one: pending the admin
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	claim, err := s.accounts.CreateClaim(r.Context(), u.ID, body.PlayerID, body.RiotID)
	s.writeAccounts(w, http.StatusCreated, claim, err)
}

// cancelClaim withdraws the user's pending claim.
func (s *server) cancelClaim(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidClaimID)
	if !ok {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	s.writeAccounts(w, http.StatusNoContent, nil, s.accounts.CancelClaim(r.Context(), u.ID, id))
}

// claimIcon draws the icon check's challenge for the user's pending claim.
func (s *server) claimIcon(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidClaimID)
	if !ok {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	challenge, err := s.accounts.IconChallenge(r.Context(), u.ID, id)
	s.writeAccounts(w, http.StatusOK, challenge, err)
}

// verifyClaim checks the account's profile icon and, on a match, links the
// user to the player; it returns the approved claim.
func (s *server) verifyClaim(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidClaimID)
	if !ok {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	claim, err := s.accounts.VerifyClaim(r.Context(), u.ID, id)
	s.writeAccounts(w, http.StatusOK, claim, err)
}

// freeAgentIcon draws the icon challenge of the user's pending free agent
// registration.
func (s *server) freeAgentIcon(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	challenge, err := s.accounts.FreeAgentIconChallenge(r.Context(), u.ID)
	s.writeAccounts(w, http.StatusOK, challenge, err)
}

// verifyFreeAgent checks the account's profile icon and, on a match, marks
// the registration proven; it returns the registration, still pending.
func (s *server) verifyFreeAgent(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	fa, err := s.accounts.VerifyFreeAgent(r.Context(), u.ID)
	s.writeAccounts(w, http.StatusOK, fa, err)
}

// registerFreeAgent registers the user as a free agent,
// {"nickname": "Nova", "riotId": "Nova#BR1"}.
func (s *server) registerFreeAgent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Nickname string `json:"nickname"`
		RiotID   string `json:"riotId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	fa, err := s.accounts.RegisterFreeAgent(r.Context(), u.ID, body.Nickname, body.RiotID)
	s.writeAccounts(w, http.StatusCreated, fa, err)
}

// applyTeam records the user's team application,
// {"tag", "name", "color", "players": [{"nickname", "riotId", "position"}]}.
func (s *server) applyTeam(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tag     string                       `json:"tag"`
		Name    string                       `json:"name"`
		Color   string                       `json:"color"`
		Players []accounts.ApplicationPlayer `json:"players"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	app, err := s.accounts.ApplyTeam(r.Context(), u.ID, body.Tag, body.Name, body.Color, body.Players)
	s.writeAccounts(w, http.StatusCreated, app, err)
}

// linkPlayer links a Discord user to a player by the admin's hand,
// {"userId": 7}, with no claim from the user. Audited like an unlink: who
// linked whom, to which player.
func (s *server) linkPlayer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPlayerID)
	if !ok {
		return
	}
	var body struct {
		UserID int64 `json:"userId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	user, player, err := s.accounts.Link(r.Context(), u.ID, body.UserID, id)
	if err == nil {
		s.audit(r, "player.link", fmt.Sprintf("user:%d", user.ID),
			map[string]any{"name": user.Name, "player": player.ID, "nickname": player.Nickname})
	}
	s.writeAccounts(w, http.StatusNoContent, nil, err)
}

// unlinkPlayer frees a player from the Discord user linked to it, so the
// user can claim another player. The audit entry is about the user, as an
// admin grant's is: who unlinked whom, from which player.
func (s *server) unlinkPlayer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPlayerID)
	if !ok {
		return
	}
	user, player, err := s.accounts.Unlink(r.Context(), id)
	if err == nil {
		s.audit(r, "player.unlink", fmt.Sprintf("user:%d", user.ID),
			map[string]any{"name": user.Name, "player": player.ID, "nickname": player.Nickname})
	}
	s.writeAccounts(w, http.StatusNoContent, nil, err)
}

// myRequests returns the user's own claims, free agent registration and team
// applications, with their status.
func (s *server) myRequests(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	requests, err := s.accounts.MyRequests(r.Context(), u.ID)
	s.writeAccounts(w, http.StatusOK, requests, err)
}

// writeAccounts answers an account flow: body with status, or err as its
// code. An error about one player of a team application also names the
// player's index: {"error": "invalid_riot_id", "player": 2}.
func (s *server) writeAccounts(w http.ResponseWriter, status int, body any, err error) {
	if err == nil {
		w.Header().Set("Cache-Control", "no-store")
		if status == http.StatusNoContent {
			w.WriteHeader(status)
			return
		}
		writeJSON(w, status, body)
		return
	}
	for _, e := range accountErrors {
		if !errors.Is(err, e.err) {
			continue
		}
		if errors.Is(err, accounts.ErrRiotUnavailable) {
			s.log.Warn("riot check failed", "err", err)
		}
		var pe *accounts.PlayerError
		if errors.As(err, &pe) {
			writeJSON(w, e.status, map[string]any{"error": e.code, "player": pe.Index})
			return
		}
		writeError(w, e.status, e.code)
		return
	}
	s.fail(w, "account flow", err)
}

// readJSON decodes a JSON request body of at most 16 KiB into v. When ok is
// false it has already written the error response.
func readJSON(w http.ResponseWriter, r *http.Request, v any) (ok bool) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidBody)
		return false
	}
	return true
}

// pathID reads the path value name ("id" for {id}), a positive integer; a
// bad one gets a 400 with code and false.
func pathID(w http.ResponseWriter, r *http.Request, name, code string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, code)
		return 0, false
	}
	return id, true
}
