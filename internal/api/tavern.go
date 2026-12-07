package api

import (
	"errors"
	"net/http"

	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// The tavern's API (docs/tavern.md, API): Garen's table, where league
// players and approved free agents bet Golden Krakens on every series.
// Every engine call brings the bets up to now first (bets.Sync), in the same
// transaction.

const codeNotParticipant = "not_participant"

// tavernErrors maps the engine's refusals to a status and a stable code.
var tavernErrors = []struct {
	err    error
	status int
	code   string
}{
	{league.ErrNoSeason, http.StatusNotFound, codeSeasonNotFound},
	{bets.ErrNotParticipant, http.StatusForbidden, codeNotParticipant},
	{bets.ErrUnknownSeries, http.StatusNotFound, "series_not_found"},
	{bets.ErrWindowClosed, http.StatusConflict, "window_closed"},
	{bets.ErrSidesUndecided, http.StatusConflict, "sides_undecided"},
	{bets.ErrNotASide, http.StatusBadRequest, "not_a_side"},
	{bets.ErrOwnTeam, http.StatusBadRequest, "own_team"},
	{bets.ErrBroke, http.StatusConflict, "broke"},
	{bets.ErrStakeTooLow, http.StatusBadRequest, "stake_too_low"},
	{bets.ErrStakeTooHigh, http.StatusBadRequest, "stake_too_high"},
	{bets.ErrNotBroke, http.StatusConflict, "not_broke"},
	{bets.ErrNoStage, http.StatusConflict, "no_stage"},
	{bets.ErrAlmsTaken, http.StatusConflict, "alms_taken"},
	{bets.ErrLoanLimit, http.StatusConflict, "loan_limit"},
	{bets.ErrSlowDown, http.StatusTooManyRequests, "slow_down"},
	{bets.ErrBadCoins, http.StatusBadRequest, "invalid_coins"},
	{bets.ErrSaleClosed, http.StatusConflict, "sale_closed"},
	{bets.ErrBadTicketCount, http.StatusBadRequest, "invalid_tickets"},
	{bets.ErrNumbersOut, http.StatusConflict, "numbers_out"},
	{bets.ErrNoFreeTicket, http.StatusConflict, "no_free_ticket"},
	{bets.ErrBadNumber, http.StatusBadRequest, "invalid_number"},
	{bets.ErrNumberTaken, http.StatusConflict, "number_taken"},
}

// tavernRoutes registers the routes for the tavern's bets. Every answer is
// the player's table, bets.Table.
func (s *server) tavernRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tavern", s.requireParticipant(s.tavernTable))
	mux.HandleFunc("POST /api/tavern/bets", s.requireParticipant(s.tavernBet))
	mux.HandleFunc("POST /api/tavern/alms", s.requireParticipant(s.tavernAlms))
	mux.HandleFunc("POST /api/tavern/loan", s.requireParticipant(s.tavernLoan))
	mux.HandleFunc("POST /api/tavern/slot", s.requireParticipant(s.tavernSlot))
	mux.HandleFunc("POST /api/tavern/tickets", s.requireParticipant(s.tavernTickets))
	mux.HandleFunc("POST /api/tavern/tickets/free", s.requireParticipant(s.tavernFreeTicket))
	mux.HandleFunc("POST /api/tavern/access", s.requireUser(s.tavernRequestSeat))
}

// participantHandler is a tavern handler: playerID is the player the
// signed-in user is linked to.
type participantHandler func(w http.ResponseWriter, r *http.Request, playerID int64)

// requireParticipant is requireUser for users linked to a player: others
// get 403 not_participant. The engine checks the player takes part: on a
// roster this season, or an approved free agent.
func (s *server) requireParticipant(next participantHandler) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFrom(r.Context())
		// The linked player, or the guest seat (made on the spot when the
		// tavern is open; docs/tavern.md, Access).
		player, _, err := s.accounts.TavernPlayer(r.Context(), u.ID, u.Name, true)
		switch {
		case err != nil:
			s.fail(w, "load tavern player", err)
		case player == nil:
			writeError(w, http.StatusForbidden, codeNotParticipant)
		default:
			next(w, r, player.ID)
		}
	})
}

// tavernRequestSeat asks for a guest seat (docs/tavern.md, Access): 200
// {mode, status} — seated at once when open, pending when approval is
// needed; 409 tavern_closed when the tavern takes no guests.
func (s *server) tavernRequestSeat(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFrom(r.Context())
	access, err := s.accounts.RequestSeat(r.Context(), u.ID, u.Name)
	s.writeAccounts(w, http.StatusOK, access, err)
}

// tavernTable returns the player's table and marks their notifications
// seen. Since that changes state, only the site's own fetch reads it: a
// navigation (a link posted anywhere, a redirect, a typed address) or
// another site's request gets 403 cross_origin, so Sivir's news cannot be
// marked seen behind the player's back. Like sameOrigin, a request without
// fetch metadata (not a browser, or an old one) passes.
func (s *server) tavernTable(w http.ResponseWriter, r *http.Request, playerID int64) {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" ||
		r.Header.Get("Sec-Fetch-Mode") == "navigate" {
		writeError(w, http.StatusForbidden, codeCrossOrigin)
		return
	}
	s.writeTable(w, r, playerID, nil)
}

// tavernBet places or changes the player's bet,
// {"seriesId": 1, "teamId": 6, "amount": 40}.
func (s *server) tavernBet(w http.ResponseWriter, r *http.Request, playerID int64) {
	var body struct {
		SeriesID int64 `json:"seriesId"`
		TeamID   int64 `json:"teamId"`
		Amount   int64 `json:"amount"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	err := s.bets.PlaceBet(r.Context(), playerID, body.SeriesID, body.TeamID, body.Amount, s.now())
	s.writeTable(w, r, playerID, err)
}

// tavernAlms takes Samira's alms for a broke player.
func (s *server) tavernAlms(w http.ResponseWriter, r *http.Request, playerID int64) {
	s.writeTable(w, r, playerID, s.bets.TakeAlms(r.Context(), playerID, s.now()))
}

// tavernLoan takes Vel'Koz's loan for a broke player.
func (s *server) tavernLoan(w http.ResponseWriter, r *http.Request, playerID int64) {
	s.writeTable(w, r, playerID, s.bets.TakeLoan(r.Context(), playerID, s.now()))
}

// tavernSlot pulls the slot machine's lever once with `{coins}` in (1 to
// 3; an empty body plays one): 200 the spin (bets.Spin); 400 invalid_coins;
// 409 broke without Krakens for it (free spins excepted), 429 slow_down
// faster than one a second.
func (s *server) tavernSlot(w http.ResponseWriter, r *http.Request, playerID int64) {
	body := struct {
		Coins int `json:"coins"`
	}{Coins: 1}
	if r.ContentLength != 0 && !readJSON(w, r, &body) {
		return
	}
	spin, err := s.bets.SpinSlot(r.Context(), playerID, body.Coins, s.now())
	for _, e := range tavernErrors {
		if errors.Is(err, e.err) {
			writeError(w, e.status, e.code)
			return
		}
	}
	if err != nil {
		s.fail(w, "slot machine", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, spin)
}

// tavernTickets buys `{count}` lucky tickets (1 to the rules' MaxPerBuy):
// 200 the table; 409 sale_closed, 409 broke (not enough Krakens), 400
// invalid_tickets.
func (s *server) tavernTickets(w http.ResponseWriter, r *http.Request, playerID int64) {
	var body struct {
		Count int `json:"count"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	_, err := s.bets.BuyTickets(r.Context(), playerID, body.Count, s.now())
	s.writeTable(w, r, playerID, err)
}

// tavernFreeTicket picks the free ticket's number, `{number}`: 200 the
// table; 409 no_free_ticket, 400 invalid_number, 409 number_taken.
func (s *server) tavernFreeTicket(w http.ResponseWriter, r *http.Request, playerID int64) {
	var body struct {
		Number int `json:"number"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	_, err := s.bets.PickFree(r.Context(), playerID, body.Number, s.now())
	s.writeTable(w, r, playerID, err)
}

// writeTable answers a tavern request: the write's refusal as its code, or
// else the player's table as it stands after the write (nil for a read).
func (s *server) writeTable(w http.ResponseWriter, r *http.Request, playerID int64, refused error) {
	err := refused
	var table bets.Table
	if err == nil {
		table, err = s.bets.Table(r.Context(), playerID, s.now())
	}
	for _, e := range tavernErrors {
		if errors.Is(err, e.err) {
			writeError(w, e.status, e.code)
			return
		}
	}
	if err != nil {
		s.fail(w, "tavern", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, table)
}
