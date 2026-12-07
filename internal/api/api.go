// Package api serves the JSON HTTP API. Errors carry stable codes; the
// frontend maps them to locale keys.
package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/accounts"
	"github.com/ThiVasconcelos/rakuzan_league/internal/arena"
	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
	"github.com/ThiVasconcelos/rakuzan_league/internal/tournament"
)

const (
	codeSeasonNotFound = "season_not_found"
	codeInternal       = "internal"
)

type server struct {
	db  *sql.DB
	log *slog.Logger
	now func() time.Time

	auth      *auth.Service // nil: sign-in off
	publicURL string
	secure    bool // PUBLIC_URL is https: cookies are Secure and __Host- prefixed
	origins   *http.CrossOriginProtection

	accounts   *accounts.Service   // claims, free agents, team applications
	ingest     *ingest.Ingester    // the admin's Riot refresh of one player; nil: Riot off
	refreshes  refreshGuard        // one admin refresh at a time, a cooldown per player (admin.go)
	bets       *bets.Engine        // the tavern
	tournament *tournament.Service // tournament codes and test games
	arena      *arena.Hub          // Gnar Fu's rooms; nil: no arena (tests without one)
	rtc        *ArenaRTC           // the match's WebRTC lane; nil: WebSocket only
}

// New returns the API handler. Discord sign-in is on when signIn has a
// ClientID; the Riot checks of the account flows and the admin's refresh of
// a player, which collects ranked games from rankedSince, are on with a
// client. tourney runs the tournament codes and test games; nil: codes
// off, test games without matches. tavern is the server's bets engine,
// the one with the odds' strength source: the API must price with it (a
// second engine here priced every series at 1.90 until 2026-12-07); nil
// keeps a plain engine, for tests.
func New(db *sql.DB, log *slog.Logger, signIn auth.Config, client *riot.Client, rankedSince time.Time,
	tourney *tournament.Service, hub *arena.Hub, rtc *ArenaRTC, tavern *bets.Engine) http.Handler {
	s := newServer(db, log, signIn)
	if tavern != nil {
		s.bets = tavern
	}
	s.arena = hub
	s.rtc = rtc
	if client != nil {
		s.accounts = accounts.New(db, client)
		s.ingest = ingest.New(db, client, log, rankedSince)
		s.accounts.Collect = s.collect
	}
	if tourney != nil {
		s.tournament = tourney
	}
	return s.routes()
}

func newServer(db *sql.DB, log *slog.Logger, signIn auth.Config) *server {
	s := &server{
		db:         db,
		log:        log,
		now:        time.Now,
		publicURL:  signIn.PublicURL,
		secure:     strings.HasPrefix(signIn.PublicURL, "https://"),
		origins:    http.NewCrossOriginProtection(),
		accounts:   accounts.New(db, nil),
		bets:       bets.New(db, bets.DefaultRules()),
		tournament: tournament.New(db, log, nil, nil, riot.TournamentOff, signIn.PublicURL),
	}
	if signIn.ClientID != "" {
		s.auth = auth.New(db, signIn)
	}
	// Behind a proxy that rewrites Host (Vite in dev), browsers that send no
	// Sec-Fetch-Site are matched by Origin against the public URL instead.
	if signIn.PublicURL != "" {
		if err := s.origins.AddTrustedOrigin(signIn.PublicURL); err != nil {
			log.Error("PUBLIC_URL is not an origin", "err", err)
		}
	}
	return s
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	s.arenaRoutes(mux)       // arena.go
	s.playerGradeRoutes(mux) // playergrades.go
	mux.HandleFunc("GET /api/season", s.season)
	mux.HandleFunc("GET /api/players/{id}/card", s.playerCard)    // cards.go
	mux.HandleFunc("GET /api/auth/discord/login", s.discordLogin) // auth.go
	mux.HandleFunc("GET "+auth.CallbackPath, s.discordCallback)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /api/me", s.me)
	mux.HandleFunc("PUT /api/me/settings", s.requireUser(s.setSettings))
	// One file per area registers its own routes.
	s.playerRoutes(mux)      // players.go
	s.accountRoutes(mux)     // accounts.go
	s.adminRoutes(mux)       // admin.go
	s.presidentRoutes(mux)   // president.go
	s.mvpRoutes(mux)         // mvp.go
	s.tavernRoutes(mux)      // tavern.go
	s.leagueGameRoutes(mux)  // leaguegames.go
	s.detailRoutes(mux)      // details.go
	s.teamLogoRoutes(mux)    // teamlogos.go
	s.playerImageRoutes(mux) // playerimages.go
	s.teamRoutes(mux)        // teams.go
	s.tournamentRoutes(mux)  // tournament.go
	return mux
}

func (s *server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// season returns the current season: teams, standings, calendar and bracket.
func (s *server) season(w http.ResponseWriter, r *http.Request) {
	season, err := league.LoadCurrentSeason(r.Context(), s.db)
	if errors.Is(err, league.ErrNoSeason) {
		writeError(w, http.StatusNotFound, codeSeasonNotFound)
		return
	}
	if err != nil {
		s.fail(w, "load season", err)
		return
	}
	view, err := newSeasonView(season, s.now())
	if err != nil {
		s.fail(w, "build season view", err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *server) fail(w http.ResponseWriter, msg string, err error) {
	if errors.Is(err, context.Canceled) {
		return // the client went away; nobody reads the response
	}
	s.log.Error(msg, "err", err)
	writeError(w, http.StatusInternalServerError, codeInternal)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}
