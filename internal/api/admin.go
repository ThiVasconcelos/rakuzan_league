package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/accounts"
	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/mvp"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// The admin panel's API (docs/league_rules.md, Roles): the approvals queue,
// series results and agreed times, rosters, a Riot refresh of one player,
// and the admins granted in the app (docs/auth.md, Roles). Every write
// lands in the audit log.

const (
	codeInvalidSeriesID      = "invalid_series_id"
	codeInvalidTeamID        = "invalid_team_id"
	codeInvalidSigningID     = "invalid_signing_id"
	codeInvalidReleaseID     = "invalid_release_id"
	codeInvalidTradeID       = "invalid_trade_id"
	codeInvalidRequestID     = "invalid_request_id"
	codeInvalidApplicationID = "invalid_application_id"
	codeInvalidUserID        = "invalid_user_id"
	codeInvalidStageID       = "invalid_stage_id"
	codeRepeatedMatchup      = "repeated_matchup"
)

// A refresh guard (the user, 2026-12-06: "avalie bem o botão de atualizar
// dados"): one refresh runs at a time, so clicks on several players never
// stampede the shared Riot limiter and starve the collection run; a player
// refreshed lately waits refreshCooldown before another, whatever the
// outcome; and a refresh fetches at most a few matches (ingest.Refresh),
// the rest coming with the next run.
const refreshCooldown = 5 * time.Minute

var (
	errRefreshBusy     = errors.New("api: a refresh is already running")
	errRefreshCooldown = errors.New("api: the player was refreshed lately")
)

type refreshGuard struct {
	mu      sync.Mutex
	running bool
	last    map[int64]time.Time
}

// begin takes the guard for playerID at now; the caller ends it once done.
func (g *refreshGuard) begin(playerID int64, now time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running {
		return errRefreshBusy
	}
	if g.last == nil {
		g.last = map[int64]time.Time{}
	}
	if at, ok := g.last[playerID]; ok && now.Sub(at) < refreshCooldown {
		return errRefreshCooldown
	}
	g.last[playerID] = now
	g.running = true
	return nil
}

func (g *refreshGuard) end() {
	g.mu.Lock()
	g.running = false
	g.mu.Unlock()
}

// refreshTime bounds an admin's Riot refresh of a player, under the HTTP
// server's 15 s write timeout; the next collection run finishes the rest.
const refreshTime = 12 * time.Second

// auditPage is how many audit entries GET /api/admin/audit returns.
const auditPage = 200

// panelErrors maps the panels' refusals to a status and a stable code; the
// account flows' own refusals follow (accountErrors).
var panelErrors = []struct {
	err    error
	status int
	code   string
}{
	{league.ErrSeriesNotFound, http.StatusNotFound, "series_not_found"},
	{league.ErrOutsideWeek, http.StatusBadRequest, "outside_week"},
	{league.ErrInvalidScore, http.StatusBadRequest, "invalid_score"},
	{league.ErrSidesUndecided, http.StatusConflict, "sides_undecided"},
	{league.ErrNotInSeries, http.StatusBadRequest, "not_in_series"},
	{league.ErrResultRecorded, http.StatusConflict, "result_recorded"},
	{league.ErrNotPresident, http.StatusForbidden, "not_president"},
	{league.ErrNeedsWinner, http.StatusConflict, "needs_winner"},
	{league.ErrStageNotFound, http.StatusNotFound, "stage_not_found"},
	{league.ErrNotARound, http.StatusBadRequest, "not_a_round"},
	{league.ErrInvalidPairings, http.StatusBadRequest, "invalid_pairings"},
	{league.ErrHasResult, http.StatusConflict, "has_result"},
	{league.ErrHasBets, http.StatusConflict, "has_bets"},
	{league.ErrTeamNotFound, http.StatusNotFound, "team_not_found"},  // accounts.ErrTeamNotFound too
	{league.ErrTeamWithdrawn, http.StatusConflict, "team_withdrawn"}, // league.SeasonTeam: no roster or image write
	{accounts.ErrNotOnRoster, http.StatusNotFound, "not_on_roster"},
	{accounts.ErrReleaseNotFound, http.StatusNotFound, "release_not_found"},
	{accounts.ErrTradeNotFound, http.StatusNotFound, "trade_not_found"},
	{accounts.ErrReleasePending, http.StatusConflict, "release_pending"},
	{accounts.ErrTradePending, http.StatusConflict, "trade_pending"},
	{accounts.ErrPresidentEntry, http.StatusConflict, "president_entry"},
	{accounts.ErrSameTeam, http.StatusBadRequest, "same_team"},
	{accounts.ErrInvalidKrakens, http.StatusBadRequest, "invalid_krakens"},
	{accounts.ErrNotEnoughKrakens, http.StatusConflict, "not_enough_krakens"},
	{accounts.ErrNoPresident, http.StatusConflict, "no_president"},
	{accounts.ErrEntryPending, http.StatusConflict, "entry_pending"},
	{accounts.ErrRequestNotFound, http.StatusNotFound, "request_not_found"},
	{accounts.ErrSigningNotFound, http.StatusNotFound, "signing_not_found"},
	{accounts.ErrNotFreeAgent, http.StatusConflict, "not_free_agent"},
	{accounts.ErrSigningPending, http.StatusConflict, "signing_pending"},
	{ingest.ErrNotCollected, http.StatusConflict, "not_collected"},
	{errRefreshBusy, http.StatusConflict, "refresh_busy"},
	{errRefreshCooldown, http.StatusTooManyRequests, "refresh_cooldown"},
	{riot.ErrRateLimited, http.StatusTooManyRequests, "slow_down"},
	{riot.ErrKeyRejected, http.StatusServiceUnavailable, "riot_unavailable"},
	{auth.ErrUserNotFound, http.StatusNotFound, "user_not_found"},
	{auth.ErrRootAdmin, http.StatusConflict, "root_admin"},
	{auth.ErrAlreadyAdmin, http.StatusConflict, "already_admin"},
	{auth.ErrNotGranted, http.StatusConflict, "not_granted"},
	{auth.ErrOwnGrant, http.StatusConflict, "own_grant"},
	{league.ErrInvalidLogo, http.StatusBadRequest, "invalid_image"},  // teamlogos.go
	{league.ErrInvalidImage, http.StatusBadRequest, "invalid_image"}, // playerimages.go
	{league.ErrPlayerNotFound, http.StatusNotFound, codePlayerNotFound},
	{league.ErrInvalidGrade, http.StatusBadRequest, "invalid_grade"}, // playergrades.go
	{bets.ErrBadAmount, http.StatusBadRequest, "invalid_amount"},
	{bets.ErrNotParticipant, http.StatusConflict, codeNotParticipant},
}

// writePanel answers a panel request like writeAccounts, with the panels'
// own refusals first.
func (s *server) writePanel(w http.ResponseWriter, status int, body any, err error) {
	for _, e := range panelErrors {
		if errors.Is(err, e.err) {
			writeError(w, e.status, e.code)
			return
		}
	}
	s.writeAccounts(w, status, body, err)
}

// audit records a successful panel write by the request's user. A failure
// is logged: the write itself already happened.
func (s *server) audit(r *http.Request, action, subject string, detail any) {
	u, _ := auth.UserFrom(r.Context())
	if err := league.Audit(r.Context(), s.db, u.ID, action, subject, detail, s.now()); err != nil {
		s.log.Error("audit", "action", action, "subject", subject, "err", err)
	}
}

// resultsChanged brings the MVP polls up to date after a result or a
// series' sides changed, so polls open as the result lands.
func (s *server) resultsChanged(ctx context.Context) {
	if err := mvp.Sync(ctx, s.db, s.now()); err != nil {
		s.log.Error("mvp sync after a result", "err", err)
	}
}

// adminRoutes registers the routes for the admin panel.
func (s *server) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/queue", s.requireAdmin(s.adminQueue))
	mux.HandleFunc("GET /api/admin/rosters", s.requireAdmin(s.adminRosters))
	mux.HandleFunc("GET /api/admin/audit", s.requireAdmin(s.adminAudit))
	mux.HandleFunc("GET /api/admin/tavern/tickets", s.requireAdmin(s.adminTickets))
	mux.HandleFunc("PUT /api/admin/tavern/tickets", s.requireAdmin(s.adminTicketSale))
	mux.HandleFunc("GET /api/admin/tavern/access", s.requireAdmin(s.adminTavernAccess))
	mux.HandleFunc("PUT /api/admin/tavern/access", s.requireRoot(s.adminSetTavernAccess)) // the root admins only
	mux.HandleFunc("PUT /api/admin/tavern/guests/{id}", s.requireAdmin(s.adminDecideGuest))

	// Decisions on the queue, by method expression: s.accounts is read per
	// request.
	type decision = func(a *accounts.Service, ctx context.Context, adminID, id int64) error
	for _, d := range []struct {
		path, subject, code string
		approve, reject     decision
	}{
		{"claims", "claim", codeInvalidClaimID, (*accounts.Service).ApproveClaim, (*accounts.Service).RejectClaim},
		{"free-agents", "player", codeInvalidPlayerID,
			func(a *accounts.Service, ctx context.Context, _, id int64) error { return a.ApproveFreeAgent(ctx, id) },
			func(a *accounts.Service, ctx context.Context, _, id int64) error { return a.RejectFreeAgent(ctx, id) }},
		{"team-applications", "team_application", codeInvalidApplicationID,
			(*accounts.Service).ApproveTeamApplication, (*accounts.Service).RejectTeamApplication},
		{"signings", "signing", codeInvalidSigningID, (*accounts.Service).ApproveSigning, (*accounts.Service).RejectSigning},
		{"riot-ids", "riot_id", codeInvalidRequestID, (*accounts.Service).ApproveRiotID, (*accounts.Service).RejectRiotID},
		{"releases", "release", codeInvalidReleaseID, (*accounts.Service).ApproveRelease, (*accounts.Service).RejectRelease},
		{"trades", "trade", codeInvalidTradeID, (*accounts.Service).ApproveTrade, (*accounts.Service).RejectTrade},
	} {
		for verb, decide := range map[string]decision{"approve": d.approve, "reject": d.reject} {
			action := d.subject + "." + verb
			mux.HandleFunc("POST /api/admin/"+d.path+"/{id}/"+verb, s.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
				id, ok := pathID(w, r, "id", d.code)
				if !ok {
					return
				}
				u, _ := auth.UserFrom(r.Context())
				err := decide(s.accounts, r.Context(), u.ID, id)
				if err == nil {
					s.audit(r, action, fmt.Sprintf("%s:%d", d.subject, id), nil)
				}
				s.writePanel(w, http.StatusNoContent, nil, err)
			}))
		}
	}

	mux.HandleFunc("PUT /api/admin/series/{id}/schedule", s.requireAdmin(s.adminSchedule))
	mux.HandleFunc("PUT /api/admin/series/{id}/result", s.requireAdmin(s.adminResult))
	mux.HandleFunc("DELETE /api/admin/series/{id}/result", s.requireAdmin(s.adminClearResult))
	mux.HandleFunc("PUT /api/admin/stages/{id}/pairings", s.requireAdmin(s.adminPairings))

	mux.HandleFunc("POST /api/admin/teams/{id}/players", s.requireAdmin(s.adminAddPlayer))
	mux.HandleFunc("DELETE /api/admin/teams/{id}/players/{player}",
		s.requireAdmin(s.adminTeamPlayer("roster.remove", (*accounts.Service).RemovePlayer)))
	mux.HandleFunc("POST /api/admin/teams/{id}/players/{player}/approve",
		s.requireAdmin(s.adminTeamPlayer("proposal.approve", (*accounts.Service).ApproveProposal)))
	mux.HandleFunc("POST /api/admin/teams/{id}/players/{player}/reject",
		s.requireAdmin(s.adminTeamPlayer("proposal.reject", (*accounts.Service).RejectProposal)))
	mux.HandleFunc("PUT /api/admin/teams/{id}/positions", s.requireAdmin(s.adminPositions))
	mux.HandleFunc("PUT /api/admin/teams/{id}/president", s.requireAdmin(s.adminPresident))
	mux.HandleFunc("PATCH /api/admin/players/{id}", s.requireAdmin(s.adminEditPlayer))
	mux.HandleFunc("POST /api/admin/players/{id}/refresh", s.requireAdmin(s.adminRefresh))

	mux.HandleFunc("GET /api/admin/admins", s.requireAdmin(s.adminMembers))
	mux.HandleFunc("PUT /api/admin/admins/{id}", s.requireAdmin(s.adminGrant("admin.grant", (*auth.Service).GrantAdmin)))
	mux.HandleFunc("DELETE /api/admin/admins/{id}", s.requireAdmin(s.adminGrant("admin.revoke",
		func(a *auth.Service, ctx context.Context, adminID, userID int64, _ time.Time) (string, error) {
			return a.RevokeAdmin(ctx, adminID, userID)
		})))
}

// adminQueueView is GET /api/admin/queue: everything waiting for an admin.
type adminQueueView struct {
	Claims           []accounts.Claim           `json:"claims"`
	FreeAgents       []accounts.FreeAgent       `json:"freeAgents"`
	TeamApplications []accounts.TeamApplication `json:"teamApplications"`
	Signings         []accounts.Signing         `json:"signings"`
	Proposals        []accounts.Proposal        `json:"proposals"`
	Releases         []accounts.Release         `json:"releases"` // presidents' release requests
	Trades           []accounts.Trade           `json:"trades"`   // trades the other president accepted
	RiotIDs          []accounts.RiotIDRequest   `json:"riotIds"`
	// The presidents' confirmations still open: one president's waits for
	// the other's; two that differ wait for an admin.
	Confirmations []league.Confirmation `json:"confirmations"`
}

func (s *server) adminQueue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var (
		q   adminQueueView
		err error
	)
	for _, load := range []func() error{
		func() (err error) { q.Claims, err = s.accounts.PendingClaims(ctx); return },
		func() (err error) { q.FreeAgents, err = s.accounts.PendingFreeAgents(ctx); return },
		func() (err error) { q.TeamApplications, err = s.accounts.PendingTeamApplications(ctx); return },
		func() (err error) { q.Signings, err = s.accounts.PendingSignings(ctx); return },
		func() (err error) { q.Proposals, err = s.accounts.PendingProposals(ctx); return },
		func() (err error) { q.Releases, err = s.accounts.PendingReleases(ctx); return },
		func() (err error) { q.Trades, err = s.accounts.PendingTrades(ctx); return },
		func() (err error) { q.RiotIDs, err = s.accounts.PendingRiotIDs(ctx); return },
		func() (err error) { q.Confirmations, err = league.Confirmations(ctx, s.db); return },
	} {
		if err = load(); err != nil {
			break
		}
	}
	s.writePanel(w, http.StatusOK, q, err)
}

// adminRosters returns {"rosters": [...]}: every team with every entry.
func (s *server) adminRosters(w http.ResponseWriter, r *http.Request) {
	rosters, err := s.accounts.Rosters(r.Context())
	s.writePanel(w, http.StatusOK, map[string][]accounts.Roster{"rosters": rosters}, err)
}

// adminAudit returns {"entries": [...]}: the latest panel writes, newest
// first.
func (s *server) adminAudit(w http.ResponseWriter, r *http.Request) {
	entries, err := league.AuditLog(r.Context(), s.db, auditPage)
	s.writePanel(w, http.StatusOK, map[string][]league.AuditEntry{"entries": entries}, err)
}

// adminTickets lists the tavern's lucky tickets with their holders, by
// number, and whether the sale is open: {"open", "tickets": [...]}.
func (s *server) adminTickets(w http.ResponseWriter, r *http.Request) {
	open, err := s.bets.SaleOpen(r.Context(), s.now())
	var tickets []bets.Holder
	if err == nil {
		tickets, err = s.bets.Holders(r.Context(), s.now())
	}
	s.writePanel(w, http.StatusOK, map[string]any{"open": open, "tickets": tickets}, err)
}

// adminTicketSale opens or closes the ticket sale, {"open": true}; the
// answer counts the players whose free ticket is still theirs to pick.
func (s *server) adminTicketSale(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Open bool `json:"open"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	pending, err := s.bets.SetSale(r.Context(), body.Open, s.now())
	if err == nil {
		s.audit(r, "tavern.tickets", "tavern", map[string]any{"open": body.Open, "pending": pending})
	}
	s.writePanel(w, http.StatusOK, map[string]any{"open": body.Open, "pending": pending}, err)
}

// adminTavernAccess is the tavern's access mode and its guests
// (docs/tavern.md, Access): {mode, guests: [{playerId, userId, name,
// nickname, status, createdAt}]}, the pending ones first.
func (s *server) adminTavernAccess(w http.ResponseWriter, r *http.Request) {
	mode, err := s.accounts.AccessMode(r.Context())
	var guests []accounts.Guest
	if err == nil {
		guests, err = s.accounts.Guests(r.Context())
	}
	s.writePanel(w, http.StatusOK, map[string]any{"mode": mode, "guests": guests}, err)
}

// adminSetTavernAccess sets the mode, {"mode": "closed"|"approval"|"open"};
// root admins only (the user, 2026-12-07).
func (s *server) adminSetTavernAccess(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode accounts.AccessMode `json:"mode"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	switch body.Mode {
	case accounts.AccessClosed, accounts.AccessApproval, accounts.AccessOpen:
	default:
		writeError(w, http.StatusBadRequest, codeInvalidBody)
		return
	}
	err := s.accounts.SetAccessMode(r.Context(), body.Mode)
	if err == nil {
		s.audit(r, "tavern.access", "tavern", map[string]any{"mode": body.Mode})
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// adminDecideGuest approves or rejects a guest by their player id,
// {"approved": true}; 404 guest_not_found.
func (s *server) adminDecideGuest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPlayerID)
	if !ok {
		return
	}
	var body struct {
		Approved bool `json:"approved"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	err := s.accounts.DecideGuest(r.Context(), id, body.Approved)
	if err == nil {
		s.audit(r, "tavern.guest", fmt.Sprintf("player:%d", id), map[string]any{"approved": body.Approved})
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// adminSchedule sets a series' agreed time, {"scheduledAt": "2026-12-09T23:00:00Z"},
// or clears it with null.
func (s *server) adminSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidSeriesID)
	if !ok {
		return
	}
	var body struct {
		ScheduledAt *time.Time `json:"scheduledAt"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	var at time.Time
	if body.ScheduledAt != nil {
		at = *body.ScheduledAt
	}
	err := league.SetSchedule(r.Context(), s.db, id, at)
	if err == nil {
		s.audit(r, "series.schedule", fmt.Sprintf("series:%d", id), body)
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// resultBody is a series result: a played score {"scoreA": 2, "scoreB": 1},
// a walkover {"forfeit": <the team that did not show up>}, or a double
// walkover {"doubleWalkover": true}, neither team there.
type resultBody struct {
	ScoreA         *int  `json:"scoreA,omitempty"`
	ScoreB         *int  `json:"scoreB,omitempty"`
	Forfeit        int64 `json:"forfeit,omitempty"`
	DoubleWalkover bool  `json:"doubleWalkover,omitempty"`
}

// adminResult records or corrects a series' result.
func (s *server) adminResult(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidSeriesID)
	if !ok {
		return
	}
	var body resultBody
	if !readJSON(w, r, &body) {
		return
	}
	var err error
	switch {
	case body.DoubleWalkover:
		err = league.RecordDoubleWalkover(r.Context(), s.db, id)
	case body.Forfeit != 0:
		err = league.RecordWalkover(r.Context(), s.db, id, body.Forfeit)
	case body.ScoreA == nil || body.ScoreB == nil:
		err = league.ErrInvalidScore
	default:
		err = league.RecordResult(r.Context(), s.db, id, *body.ScoreA, *body.ScoreB)
	}
	if err == nil {
		s.audit(r, "series.result", fmt.Sprintf("series:%d", id), body)
		s.resultsChanged(r.Context())
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// adminClearResult removes a series' result.
func (s *server) adminClearResult(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidSeriesID)
	if !ok {
		return
	}
	err := league.ClearResult(r.Context(), s.db, id)
	if err == nil {
		s.audit(r, "series.clear", fmt.Sprintf("series:%d", id), nil)
		s.resultsChanged(r.Context())
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// adminPairings sets a regular season round's series, the whole round:
// {"series": [{"id", "teamA", "teamB"}], "confirmRepeat": false}, no id for
// a new series, a series left out removed (league.SetPairings, which
// audits each change itself). A matchup another round holds answers 409
// with the repeats: {"error": "repeated_matchup", "repeats": [...]}.
func (s *server) adminPairings(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidStageID)
	if !ok {
		return
	}
	var body struct {
		Series        []league.Pairing `json:"series"`
		ConfirmRepeat bool             `json:"confirmRepeat"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	err := league.SetPairings(r.Context(), s.db, u.ID, id, body.Series, body.ConfirmRepeat, s.now())
	if re, ok := errors.AsType[*league.RepeatError](err); ok {
		writeJSON(w, http.StatusConflict, map[string]any{"error": codeRepeatedMatchup, "repeats": re.Repeats})
		return
	}
	if err == nil {
		s.resultsChanged(r.Context())
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// playerBody is a player to put on a roster.
type playerBody struct {
	Nickname string          `json:"nickname"`
	RiotID   string          `json:"riotId"`
	Position league.Position `json:"position"` // empty: not set yet
}

// adminAddPlayer puts a player on a team, approved,
// {"nickname", "riotId", "position"}, and returns the roster entry.
func (s *server) adminAddPlayer(w http.ResponseWriter, r *http.Request) {
	teamID, ok := pathID(w, r, "id", codeInvalidTeamID)
	if !ok {
		return
	}
	var body playerBody
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	p, err := s.accounts.AddPlayer(r.Context(), u.ID, teamID, body.Nickname, body.RiotID, body.Position)
	if err == nil {
		s.audit(r, "roster.add", fmt.Sprintf("team:%d", teamID), map[string]any{"player": p.ID, "nickname": p.Nickname, "riotId": p.RiotID})
	}
	s.writePanel(w, http.StatusCreated, p, err)
}

// adminTeamPlayer answers a write on one player of a team, audited as
// action: removing them, or deciding a president's proposal.
func (s *server) adminTeamPlayer(action string, write func(a *accounts.Service, ctx context.Context, teamID, playerID int64) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		teamID, ok := pathID(w, r, "id", codeInvalidTeamID)
		if !ok {
			return
		}
		playerID, ok := pathID(w, r, "player", codeInvalidPlayerID)
		if !ok {
			return
		}
		err := write(s.accounts, r.Context(), teamID, playerID)
		if err == nil {
			s.audit(r, action, fmt.Sprintf("team:%d", teamID), map[string]int64{"player": playerID})
		}
		s.writePanel(w, http.StatusNoContent, nil, err)
	}
}

// positionsBody sets positions by player id, {"positions": {"7": "top"}};
// "" unsets one.
type positionsBody struct {
	Positions map[int64]league.Position `json:"positions"`
}

// adminPositions sets positions on a team's roster.
func (s *server) adminPositions(w http.ResponseWriter, r *http.Request) {
	teamID, ok := pathID(w, r, "id", codeInvalidTeamID)
	if !ok {
		return
	}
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

// adminPresident makes a player the team's president, {"playerId": 7}; 0
// leaves the team without one.
func (s *server) adminPresident(w http.ResponseWriter, r *http.Request) {
	teamID, ok := pathID(w, r, "id", codeInvalidTeamID)
	if !ok {
		return
	}
	var body struct {
		PlayerID int64 `json:"playerId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	err := s.accounts.SetPresident(r.Context(), teamID, body.PlayerID)
	if err == nil {
		s.audit(r, "roster.president", fmt.Sprintf("team:%d", teamID), body)
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// adminEditPlayer renames a player and sets their Riot ID,
// {"nickname", "riotId"}; an empty riotId removes it.
func (s *server) adminEditPlayer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPlayerID)
	if !ok {
		return
	}
	var body struct {
		Nickname string `json:"nickname"`
		RiotID   string `json:"riotId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	err := s.accounts.EditPlayer(r.Context(), u.ID, id, body.Nickname, body.RiotID)
	if err == nil {
		s.audit(r, "player.edit", fmt.Sprintf("player:%d", id), body)
	}
	s.writePanel(w, http.StatusNoContent, nil, err)
}

// collect is accounts.Service.Collect: a player who just started to count
// (an approved Riot ID or free agent, a player an admin added or edited)
// gets their Riot data collected in the background, within refreshTime,
// so the approval never waits and the card shows up before the next
// collection run (docs/riot_data.md, Collection). Errors are logged like
// a collection run's; the next run retries.
func (s *server) collect(playerID int64) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), refreshTime)
		defer cancel()
		done, err := s.ingest.Refresh(ctx, playerID)
		if err != nil {
			s.log.Error("collection on approval failed", "player", playerID, "err", err)
			return
		}
		if !done.Complete {
			ingest.Kick() // the rest of their history: the collector runs now, not at its next tick
		}
	}()
}

// adminRefresh collects one player's Riot data now: account link, rank and
// new matches, within refreshTime (ingest.Refreshed).
func (s *server) adminRefresh(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPlayerID)
	if !ok {
		return
	}
	if s.ingest == nil {
		s.writePanel(w, 0, nil, accounts.ErrRiotUnavailable)
		return
	}
	if err := s.refreshes.begin(id, s.now()); err != nil {
		s.writePanel(w, 0, nil, err)
		return
	}
	defer s.refreshes.end()
	ctx, cancel := context.WithTimeout(r.Context(), refreshTime)
	defer cancel()
	done, err := s.ingest.Refresh(ctx, id)
	if err == nil {
		s.audit(r, "player.refresh", fmt.Sprintf("player:%d", id), done)
		if !done.Complete {
			ingest.Kick()
		}
	}
	s.writePanel(w, http.StatusOK, done, err)
}

// adminMembers returns {"users": [...]}: everyone who ever signed in, by
// name, each with where their admin role comes from, if anywhere.
func (s *server) adminMembers(w http.ResponseWriter, r *http.Request) {
	members, err := s.auth.Members(r.Context())
	for _, m := range members {
		if m.Player != nil {
			m.Player.Slug = league.Slug(m.Player.Nickname)
		}
	}
	s.writePanel(w, http.StatusOK, map[string][]auth.Member{"users": members}, err)
}

// adminGrant answers a grant or a revoke of the admin role on the user in
// the path, audited as action with the user's name.
func (s *server) adminGrant(action string,
	write func(a *auth.Service, ctx context.Context, adminID, userID int64, now time.Time) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := pathID(w, r, "id", codeInvalidUserID)
		if !ok {
			return
		}
		u, _ := auth.UserFrom(r.Context())
		name, err := write(s.auth, r.Context(), u.ID, userID, s.now())
		if err == nil {
			s.audit(r, action, fmt.Sprintf("user:%d", userID), map[string]string{"name": name})
		}
		s.writePanel(w, http.StatusNoContent, nil, err)
	}
}
