package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
	"github.com/ThiVasconcelos/rakuzan_league/internal/tournament"
)

// Tournament codes and test games (docs/riot_data.md, Tournament codes):
// the admin's codes per series game, the test games outside the season,
// and Riot's callback — the one POST without a session (docs/auth.md).

const codeInvalidTestGameID = "invalid_test_game_id"

// callbackBodyLimit bounds Riot's callback body: a few hundred bytes.
const callbackBodyLimit = 16 << 10

// lobbyEventsTime bounds the Riot call for a test game's lobby events.
const lobbyEventsTime = 5 * time.Second

// tournamentErrors maps the tournament refusals to a status and a stable
// code; the game writes' own refusals follow (writeGame).
var tournamentErrors = []struct {
	err    error
	status int
	code   string
}{
	{tournament.ErrOff, http.StatusConflict, "tournament_off"},
	{tournament.ErrNoRiot, http.StatusServiceUnavailable, "riot_unavailable"},
	{tournament.ErrTestGameNotFound, http.StatusNotFound, "test_game_not_found"},
	{tournament.ErrInvalidTestGame, http.StatusBadRequest, "invalid_test_game"},
	{tournament.ErrAccountsRejected, http.StatusConflict, "accounts_rejected"},
	{ingest.ErrMatchNotRift, http.StatusConflict, "match_not_rift"},
	{riot.ErrBadRequest, http.StatusServiceUnavailable, "riot_unavailable"},
	{context.DeadlineExceeded, http.StatusServiceUnavailable, "riot_unavailable"},
}

// tournamentRoutes registers Riot's callback and the admin routes for
// codes and test games.
func (s *server) tournamentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+tournament.CallbackPath, s.tournamentCallback)
	mux.HandleFunc("GET /api/admin/tournament", s.requireAdmin(s.adminTournament))
	mux.HandleFunc("POST /api/admin/series/{id}/games/{n}/code", s.requireAdmin(s.adminSeriesCode))
	mux.HandleFunc("GET /api/admin/test-games", s.requireAdmin(s.adminTestGames))
	mux.HandleFunc("POST /api/admin/test-games", s.requireAdmin(s.adminCreateTestGame))
	mux.HandleFunc("GET /api/admin/test-games/{id}", s.requireAdmin(s.adminTestGame))
	mux.HandleFunc("DELETE /api/admin/test-games/{id}", s.requireAdmin(s.adminDeleteTestGame))
	mux.HandleFunc("PUT /api/admin/test-games/{id}/match", s.requireAdmin(s.adminTestMatch))
	mux.HandleFunc("POST /api/admin/test-games/{id}/code", s.requireAdmin(s.adminTestCode))
}

// writeTournament answers a tournament request like writeGame, with the
// tournament refusals first.
func (s *server) writeTournament(w http.ResponseWriter, status int, body any, err error) {
	for _, e := range tournamentErrors {
		if errors.Is(err, e.err) {
			if e.code == "riot_unavailable" {
				s.log.Warn("tournament riot call failed", "err", err)
			}
			writeError(w, e.status, e.code)
			return
		}
	}
	s.writeGame(w, status, body, err)
}

// tournamentCallback takes Riot's report that a code's game ended. Riot
// calls it, so it has no session and no same-origin or JSON check; it is
// never trusted: the body only names a code, which at most opens a watch
// on a stored code, and the match is then read from Riot itself. It
// answers 200 for an unknown code or a body it cannot read too (logged):
// a callback is only a hint that the poll covers, and anything else asks
// Riot to send it again.
func (s *server) tournamentCallback(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ShortCode string `json:"shortCode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, callbackBodyLimit)).Decode(&body); err != nil {
		s.log.Warn("tournament callback unreadable", "err", err)
		w.WriteHeader(http.StatusOK)
		return
	}
	known, err := s.tournament.Callback(r.Context(), body.ShortCode)
	if err != nil {
		s.fail(w, "tournament callback", err)
		return
	}
	if !known {
		s.log.Warn("tournament callback for an unknown code", "code", truncate(body.ShortCode, 64))
	}
	w.WriteHeader(http.StatusOK)
}

// truncate cuts s to at most n bytes, for a log line.
func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// codeView is a stored tournament code with the games it played.
type codeView struct {
	Code       string              `json:"code"`
	Mode       riot.TournamentMode `json:"mode"`
	SeriesID   *int64              `json:"seriesId"`
	Game       *int                `json:"game"`
	TestGameID *int64              `json:"testGameId"`
	CreatedAt  string              `json:"createdAt"`
	CallbackAt *string             `json:"callbackAt"`
	CheckedAt  *string             `json:"checkedAt"`
	Games      []codeGameView      `json:"games"`
	Superseded bool                `json:"superseded"`
}

// codeGameView is a game a code played.
type codeGameView struct {
	MatchID      string  `json:"matchId"`
	PlayedAt     string  `json:"playedAt"`
	Complete     bool    `json:"complete"`
	WinnerTeamID *int64  `json:"winnerTeamId"` // a suggestion, never the series result
	AttachedAt   *string `json:"attachedAt"`
	Game         *int    `json:"game"` // the series game holding the match now
}

func newCodeView(c tournament.Code) codeView {
	v := codeView{Code: c.Code, Mode: c.Mode, SeriesID: orNull(c.SeriesID), Game: orNull(c.Game),
		TestGameID: orNull(c.TestGameID), CreatedAt: c.CreatedAt, CallbackAt: orNull(c.CallbackAt),
		CheckedAt: orNull(c.CheckedAt), Games: make([]codeGameView, 0, len(c.Games)), Superseded: c.Superseded}
	for _, g := range c.Games {
		v.Games = append(v.Games, codeGameView{MatchID: g.MatchID, PlayedAt: g.PlayedAt, Complete: g.Complete,
			WinnerTeamID: orNull(g.WinnerTeamID), AttachedAt: orNull(g.AttachedAt), Game: orNull(g.Number)})
	}
	return v
}

// missingView is someone a new code cannot let in.
type missingView struct {
	PlayerID *int64  `json:"playerId"`
	Nickname *string `json:"nickname"`
	RiotID   *string `json:"riotId"`
	TeamID   *int64  `json:"teamId"`
}

// newCodeAnswer is a new code with who it cannot let in.
func newCodeAnswer(c tournament.Code, missing []tournament.Missing) map[string]any {
	views := make([]missingView, 0, len(missing))
	for _, m := range missing {
		views = append(views, missingView{PlayerID: orNull(m.PlayerID), Nickname: orNull(m.Nickname),
			RiotID: orNull(m.RiotID), TeamID: orNull(m.TeamID)})
	}
	return map[string]any{"code": newCodeView(c), "missing": views}
}

// adminTournament returns {mode, providerId, tournamentId,
// testTournamentId, codes}: the ids registered in the current mode (null
// until the first code) and every code, newest first.
func (s *server) adminTournament(w http.ResponseWriter, r *http.Request) {
	reg, err := s.tournament.Registration(r.Context())
	if err != nil {
		s.fail(w, "load tournament registration", err)
		return
	}
	codes, err := s.tournament.Codes(r.Context())
	views := make([]codeView, 0, len(codes))
	for _, c := range codes {
		views = append(views, newCodeView(c))
	}
	s.writeTournament(w, http.StatusOK, map[string]any{"mode": s.tournament.Mode(), "providerId": orNull(reg.ProviderID),
		"tournamentId": orNull(reg.TournamentID), "testTournamentId": orNull(reg.TestTournamentID), "codes": views}, err)
}

// adminSeriesCode makes a code for a series game: 201 {code, missing}.
func (s *server) adminSeriesCode(w http.ResponseWriter, r *http.Request) {
	id, number, ok := gamePath(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), refreshTime)
	defer cancel()
	u, _ := auth.UserFrom(r.Context())
	code, missing, err := s.tournament.SeriesCode(ctx, u.ID, id, number)
	if err == nil {
		s.audit(r, "tournament.code", fmt.Sprintf("series:%d", id),
			map[string]any{"game": number, "code": code.Code, "mode": code.Mode, "missing": len(missing)})
	}
	s.writeTournament(w, http.StatusCreated, newCodeAnswer(code, missing), err)
}

// participantView is a test game side's participant.
type participantView struct {
	PlayerID *int64  `json:"playerId"`
	Nickname *string `json:"nickname"`
	RiotID   *string `json:"riotId"`
	Linked   bool    `json:"linked"`
}

// testGameView is a test game; lines (null in the list) and lobbyEvents
// (null unless asked Riot) are its detail's.
type testGameView struct {
	ID          int64                `json:"id"`
	Name        string               `json:"name"`
	CreatedAt   string               `json:"createdAt"`
	CreatedBy   map[string]any       `json:"createdBy"`
	Sides       [2][]participantView `json:"sides"`
	Code        *codeView            `json:"code"`
	Match       *testMatchView       `json:"match"`
	Lines       []testLineView       `json:"lines"`
	LobbyEvents []lobbyEventView     `json:"lobbyEvents"`
}

type testMatchView struct {
	MatchID    string `json:"matchId"`
	QueueID    int    `json:"queueId"`
	Duration   int    `json:"duration"` // seconds
	Winner     string `json:"winner"`   // "blue" | "red"
	PlayedAt   string `json:"playedAt"`
	AttachedAt string `json:"attachedAt"`
}

// testLineView is a test game line with a championship game line's
// columns (gameLineView), the side instead of the team; the player is
// named only when the account is a league player's or a side's Riot ID.
type testLineView struct {
	PlayerID          *int64         `json:"playerId"`
	Nickname          *string        `json:"nickname"`
	RiotID            *string        `json:"riotId"`
	Side              string         `json:"side"` // "blue" | "red"
	Win               bool           `json:"win"`
	Position          *string        `json:"position"`
	Champion          cards.Champion `json:"champion"`
	Kills             int            `json:"kills"`
	Deaths            int            `json:"deaths"`
	Assists           int            `json:"assists"`
	CS                int            `json:"cs"`
	Gold              int            `json:"gold"`
	Damage            int            `json:"damage"`
	VisionScore       int            `json:"visionScore"`
	KillParticipation *float64       `json:"killParticipation"`
	DamageShare       *float64       `json:"damageShare"`
}

type lobbyEventView struct {
	At       *string `json:"at"`
	Type     string  `json:"type"`
	PlayerID *int64  `json:"playerId"`
	Nickname *string `json:"nickname"`
	RiotID   *string `json:"riotId"`
}

func side(blue bool) string {
	if blue {
		return "blue"
	}
	return "red"
}

func newTestGameView(g tournament.TestGame) testGameView {
	v := testGameView{ID: g.ID, Name: g.Name, CreatedAt: g.CreatedAt,
		CreatedBy: map[string]any{"id": g.CreatedByID, "name": g.CreatedBy}}
	for i, participants := range g.Sides {
		v.Sides[i] = make([]participantView, 0, len(participants))
		for _, p := range participants {
			v.Sides[i] = append(v.Sides[i], participantView{PlayerID: orNull(p.PlayerID), Nickname: orNull(p.Nickname),
				RiotID: orNull(p.RiotID), Linked: p.Linked})
		}
	}
	if g.Code != nil {
		c := newCodeView(*g.Code)
		v.Code = &c
	}
	if m := g.Match; m != nil {
		v.Match = &testMatchView{MatchID: m.MatchID, QueueID: m.QueueID, Duration: m.Duration, Winner: side(m.BlueWon),
			PlayedAt: m.PlayedAt, AttachedAt: m.AttachedAt}
	}
	if g.Lines != nil {
		v.Lines = make([]testLineView, 0, len(g.Lines))
		for _, l := range g.Lines {
			v.Lines = append(v.Lines, testLineView{PlayerID: orNull(l.PlayerID), Nickname: orNull(l.Nickname),
				RiotID: orNull(l.RiotID), Side: side(l.Blue), Win: g.Match != nil && l.Blue == g.Match.BlueWon,
				Position: orNull(string(l.Position)), Champion: cards.ChampionOf(l.ChampionID, strconv.Itoa(l.ChampionID)),
				Kills: l.Kills, Deaths: l.Deaths, Assists: l.Assists, CS: l.CS, Gold: l.Gold, Damage: l.Damage,
				VisionScore: l.VisionScore, KillParticipation: percentOf(l.KillParticipation), DamageShare: percentOf(l.DamageShare)})
		}
	}
	return v
}

// adminTestGames returns {"testGames": [TestGame]}, newest first.
func (s *server) adminTestGames(w http.ResponseWriter, r *http.Request) {
	games, err := s.tournament.TestGames(r.Context())
	views := make([]testGameView, 0, len(games))
	for _, g := range games {
		views = append(views, newTestGameView(g))
	}
	s.writeTournament(w, http.StatusOK, map[string][]testGameView{"testGames": views}, err)
}

// testGameBody names a test game: {name, sides: [[{playerId} | {riotId}],
// [...]]}, up to five a side.
type testGameBody struct {
	Name  string `json:"name"`
	Sides [2][]struct {
		PlayerID int64  `json:"playerId"`
		RiotID   string `json:"riotId"`
	} `json:"sides"`
}

// adminCreateTestGame stores a test game: 201 TestGame.
func (s *server) adminCreateTestGame(w http.ResponseWriter, r *http.Request) {
	var body testGameBody
	if !readJSON(w, r, &body) {
		return
	}
	var sides [2][]tournament.Entry
	for i, entries := range body.Sides {
		for _, e := range entries {
			sides[i] = append(sides[i], tournament.Entry{PlayerID: e.PlayerID, RiotID: e.RiotID})
		}
	}
	u, _ := auth.UserFrom(r.Context())
	g, err := s.tournament.CreateTestGame(r.Context(), u.ID, body.Name, sides)
	if err == nil {
		s.audit(r, "test_game.create", fmt.Sprintf("test_game:%d", g.ID), body)
	}
	s.writeTournament(w, http.StatusCreated, newTestGameView(g), err)
}

// adminTestGame returns a test game with its lines and, while its code
// has played no game, its lobby's events from Riot (null when Riot does
// not answer within lobbyEventsTime; one Riot request per call).
func (s *server) adminTestGame(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidTestGameID)
	if !ok {
		return
	}
	g, err := s.tournament.TestGame(r.Context(), id)
	if err != nil {
		s.writeTournament(w, 0, nil, err)
		return
	}
	v := newTestGameView(g)
	if c := g.Code; c != nil && len(c.Games) == 0 && c.Mode == s.tournament.Mode() {
		ctx, cancel := context.WithTimeout(r.Context(), lobbyEventsTime)
		defer cancel()
		events, err := s.tournament.LobbyEvents(ctx, c.Code)
		if err != nil {
			s.log.Warn("tournament lobby events", "code", c.Code, "err", err)
		} else {
			v.LobbyEvents = make([]lobbyEventView, 0, len(events))
			for _, e := range events {
				v.LobbyEvents = append(v.LobbyEvents, lobbyEventView{At: orNull(e.At), Type: e.Type,
					PlayerID: orNull(e.PlayerID), Nickname: orNull(e.Nickname), RiotID: orNull(e.RiotID)})
			}
		}
	}
	s.writeTournament(w, http.StatusOK, v, nil)
}

// adminDeleteTestGame removes a test game, its lines and codes.
func (s *server) adminDeleteTestGame(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidTestGameID)
	if !ok {
		return
	}
	err := s.tournament.DeleteTestGame(r.Context(), id)
	if err == nil {
		s.audit(r, "test_game.delete", fmt.Sprintf("test_game:%d", id), map[string]int64{"id": id})
	}
	s.writeTournament(w, http.StatusNoContent, nil, err)
}

// adminTestMatch reads a match into a test game, {"matchId":
// "BR1_3310192592"}, within refreshTime: any finished game on Summoner's
// Rift, normal and ranked ones too. 200 TestGame with its lines.
func (s *server) adminTestMatch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidTestGameID)
	if !ok {
		return
	}
	var body struct {
		MatchID string `json:"matchId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), refreshTime)
	defer cancel()
	g, err := s.tournament.TestMatch(ctx, id, body.MatchID)
	if err == nil {
		s.audit(r, "test_game.match", fmt.Sprintf("test_game:%d", id), map[string]string{"matchId": g.Match.MatchID})
	}
	s.writeTournament(w, http.StatusOK, newTestGameView(g), err)
}

// adminTestCode makes a code for a test game: 201 {code, missing}.
func (s *server) adminTestCode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", codeInvalidTestGameID)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), refreshTime)
	defer cancel()
	u, _ := auth.UserFrom(r.Context())
	code, missing, err := s.tournament.TestCode(ctx, u.ID, id)
	if err == nil {
		s.audit(r, "test_game.code", fmt.Sprintf("test_game:%d", id),
			map[string]any{"code": code.Code, "mode": code.Mode, "missing": len(missing)})
	}
	s.writeTournament(w, http.StatusCreated, newCodeAnswer(code, missing), err)
}
