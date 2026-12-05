package api

import (
	"errors"
	"net/http"

	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/mvp"
)

// Error codes of the MVP polls (docs/league_rules.md, MVP).
const (
	codeInvalidPollID = "invalid_poll_id"
	codePollNotFound  = "poll_not_found"
	codePollClosed    = "poll_closed"
	codeNotACandidate = "not_a_candidate"
)

// mvpRoutes registers the routes for MVP polls. The JSON shapes are
// mvp.Poll and mvp.PollDetail.
func (s *server) mvpRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/mvp/polls", s.mvpPolls)
	mux.HandleFunc("GET /api/mvp/polls/{id}", s.mvpPoll)
	mux.HandleFunc("POST /api/mvp/polls/{id}/vote", s.requireUser(s.mvpVote))
}

// mvpPolls returns {"polls": [...]}: the current season's polls, open ones
// first.
func (s *server) mvpPolls(w http.ResponseWriter, r *http.Request) {
	viewer, ok := s.viewerID(w, r)
	if !ok {
		return
	}
	polls, err := mvp.Polls(r.Context(), s.db, viewer, s.now())
	if err != nil {
		s.fail(w, "list mvp polls", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string][]mvp.Poll{"polls": polls})
}

// mvpPoll returns a poll with its candidates.
func (s *server) mvpPoll(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPollID)
	if !ok {
		return
	}
	viewer, ok := s.viewerID(w, r)
	if !ok {
		return
	}
	poll, err := mvp.Get(r.Context(), s.db, id, viewer, s.now())
	s.writePoll(w, poll, err)
}

// mvpVote records the user's vote, {"playerId": 7}, replacing their earlier
// one, and returns the poll.
func (s *server) mvpVote(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidPollID)
	if !ok {
		return
	}
	var body struct {
		PlayerID int64 `json:"playerId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	poll, err := mvp.Vote(r.Context(), s.db, id, u.ID, body.PlayerID, s.now())
	s.writePoll(w, poll, err)
}

func (s *server) writePoll(w http.ResponseWriter, poll mvp.PollDetail, err error) {
	switch {
	case errors.Is(err, mvp.ErrPollNotFound):
		writeError(w, http.StatusNotFound, codePollNotFound)
	case errors.Is(err, mvp.ErrPollClosed):
		writeError(w, http.StatusConflict, codePollClosed)
	case errors.Is(err, mvp.ErrNotACandidate):
		writeError(w, http.StatusBadRequest, codeNotACandidate)
	case err != nil:
		s.fail(w, "mvp poll", err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, poll)
	}
}

// viewerID is the signed-in user's ID on a page anyone may read: 0 when
// signed out, when sign-in is off, or for an unknown or expired session
// (whose cookie is cleared).
// When ok is false it has already written the error response.
func (s *server) viewerID(w http.ResponseWriter, r *http.Request) (id int64, ok bool) {
	if s.auth == nil {
		return 0, true
	}
	u, err := s.sessionUser(w, r)
	switch {
	case errors.Is(err, auth.ErrNoSession):
		return 0, true
	case err != nil:
		s.fail(w, "load session", err)
		return 0, false
	}
	return u.ID, true
}
