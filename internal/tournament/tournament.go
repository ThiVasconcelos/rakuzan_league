// Package tournament runs the league's Riot tournament codes and the
// admin's test games (docs/riot_data.md, Tournament codes): a provider and
// a tournament registered on first use, a code per series game, Riot's
// callback and a poll that attach the games a code's lobby played, and
// test games outside the season that try the same pipeline.
package tournament

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// CallbackPath is where Riot reports a code's game: the provider's
// callback URL is PUBLIC_URL + CallbackPath.
const CallbackPath = "/api/riot/tournament/callback"

// testTournament names the tournament of the test games' codes, apart
// from the season's.
const testTournament = "Rakuzan League tests"

var (
	// ErrOff is returned for a code while RIOT_TOURNAMENT is off or
	// RIOT_API is not set.
	ErrOff = errors.New("tournament: codes are off")
	// ErrNoRiot is returned for a test game's match without RIOT_API.
	ErrNoRiot = errors.New("tournament: the Riot API is off")
	// ErrTestGameNotFound is returned for an unknown test game id.
	ErrTestGameNotFound = errors.New("tournament: test game not found")
	// ErrAccountsRejected is returned when Riot refuses a code's
	// participants: a PUUID encrypted under another API key
	// (docs/riot_data.md, Identity) — the dev database after a key change,
	// or every account right after the switch to a Production key — until
	// collection links the players again.
	ErrAccountsRejected = errors.New("tournament: Riot rejected the participants' accounts")
	// ErrInvalidTestGame is returned for a test game without a name of 1
	// to 60 characters, or with a side of more than five, an entry that
	// is neither a known player nor a Riot ID, or someone twice.
	ErrInvalidTestGame = errors.New("tournament: invalid test game")
)

// Riot is the subset of *riot.Tournament the service uses.
type Riot interface {
	AccountByRiotID(ctx context.Context, gameName, tagLine string) (riot.Account, error)
	Match(ctx context.Context, matchID string) (json.RawMessage, error)
	RegisterProvider(ctx context.Context, region, callbackURL string) (int64, error)
	RegisterTournament(ctx context.Context, providerID int64, name string) (int64, error)
	CreateCodes(ctx context.Context, tournamentID int64, count int, p riot.CodeParams) ([]string, error)
	GamesByCode(ctx context.Context, code string) ([]riot.TournamentGame, error)
	LobbyEvents(ctx context.Context, code string) ([]riot.LobbyEvent, error)
}

// Service runs the codes and the test games. Safe for concurrent use.
type Service struct {
	db          *sql.DB
	log         *slog.Logger
	riot        Riot             // nil: no Riot API key
	ingest      *ingest.Ingester // attaches a code's match to its series game
	mode        riot.TournamentMode
	callbackURL string
	now         func() time.Time
	register    sync.Mutex // one provider and tournament registration at a time
	checking    sync.Mutex // one pass of checks at a time: Watch and Poll never interleave
}

// New returns the service. Without a Riot client (nil) codes are off and
// test games take no match; codes are also off in mode
// riot.TournamentOff, but test games read matches.
func New(db *sql.DB, log *slog.Logger, client Riot, in *ingest.Ingester, mode riot.TournamentMode, publicURL string) *Service {
	if client == nil {
		mode = riot.TournamentOff
	}
	return &Service{db: db, log: log, riot: client, ingest: in, mode: mode,
		callbackURL: publicURL + CallbackPath, now: time.Now}
}

// Mode is the Tournament API in use: off without a Riot client.
func (s *Service) Mode() riot.TournamentMode { return s.mode }

// codesOn returns ErrOff unless codes are on.
func (s *Service) codesOn() error {
	if s.mode == riot.TournamentOff {
		return ErrOff
	}
	return nil
}

// Registration is the current mode's provider and tournaments; 0 for one
// not registered yet.
type Registration struct {
	ProviderID       int64
	TournamentID     int64 // the current season's
	TestTournamentID int64
}

// Registration returns the ids registered in the current mode for the
// current callback URL.
func (s *Service) Registration(ctx context.Context) (Registration, error) {
	var r Registration
	if s.mode == riot.TournamentOff {
		return r, nil
	}
	season, err := league.CurrentSeasonID(ctx, s.db)
	if err != nil && !errors.Is(err, league.ErrNoSeason) {
		return r, err
	}
	err = s.db.QueryRowContext(ctx, `
		SELECT p.provider_id,
		       COALESCE((SELECT t.tournament_id FROM tournaments t
		                 WHERE t.mode = p.mode AND t.provider_id = p.provider_id
		                   AND t.name = (SELECT name FROM seasons WHERE id = ?)), 0),
		       COALESCE((SELECT t.tournament_id FROM tournaments t
		                 WHERE t.mode = p.mode AND t.provider_id = p.provider_id AND t.name = ?), 0)
		FROM tournament_providers p WHERE p.mode = ? AND p.callback_url = ?`,
		season, testTournament, s.mode, s.callbackURL).Scan(&r.ProviderID, &r.TournamentID, &r.TestTournamentID)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	return r, err
}

// tournamentID returns the id of the tournament named name in the current
// mode, registering the provider (region BR, our callback URL) and the
// tournament with Riot on first use.
func (s *Service) tournamentID(ctx context.Context, name string) (int64, error) {
	s.register.Lock()
	defer s.register.Unlock()
	var provider int64
	err := s.db.QueryRowContext(ctx, `SELECT provider_id FROM tournament_providers WHERE mode = ? AND callback_url = ?`,
		s.mode, s.callbackURL).Scan(&provider)
	if errors.Is(err, sql.ErrNoRows) {
		if provider, err = s.riot.RegisterProvider(ctx, riot.TournamentRegion, s.callbackURL); err != nil {
			return 0, fmt.Errorf("register provider: %w", err)
		}
		if _, err := s.db.ExecContext(ctx, `
			INSERT INTO tournament_providers (mode, callback_url, provider_id, created_at) VALUES (?, ?, ?, ?)`,
			s.mode, s.callbackURL, provider, league.Instant(s.now())); err != nil {
			return 0, err
		}
		s.log.Info("tournament provider registered", "mode", s.mode, "provider", provider, "callback", s.callbackURL)
	} else if err != nil {
		return 0, err
	}
	var id int64
	err = s.db.QueryRowContext(ctx, `SELECT tournament_id FROM tournaments WHERE mode = ? AND provider_id = ? AND name = ?`,
		s.mode, provider, name).Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	if id, err = s.riot.RegisterTournament(ctx, provider, name); err != nil {
		return 0, fmt.Errorf("register tournament: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO tournaments (mode, provider_id, name, tournament_id, created_at) VALUES (?, ?, ?, ?, ?)`,
		s.mode, provider, name, id, league.Instant(s.now())); err != nil {
		return 0, err
	}
	s.log.Info("tournament registered", "mode", s.mode, "tournament", id, "name", name)
	return id, nil
}
