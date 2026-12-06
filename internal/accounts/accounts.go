// Package accounts runs the ways into the league and onto a player: a
// signed-in user claiming a player of the season, free agent registrations
// and team applications. Every entry waits for an admin, except a claim
// proven by the profile icon check; only an admin unlinks a user from their
// player. Rules: docs/league_rules.md (Player registration, Linking a Discord
// account to a player); API: docs/auth.md (Accounts API).
package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// Riot is the subset of *riot.Client the account flows use.
type Riot interface {
	AccountByRiotID(ctx context.Context, gameName, tagLine string) (riot.Account, error)
	Region(ctx context.Context, puuid string) (string, error)
	Summoner(ctx context.Context, puuid string) (riot.Summoner, error)
}

// Status of a claim, a free agent registration or a team application.
type Status string

const (
	StatusPending   Status = "pending"
	StatusApproved  Status = "approved"
	StatusRejected  Status = "rejected"
	StatusCancelled Status = "cancelled" // claims and applications: withdrawn by the user
	StatusSigned    Status = "signed"    // free agents: a team signed them
	StatusAccepted  Status = "accepted"  // trades: the other president accepted, the admin decides
	StatusDeclined  Status = "declined"  // trades: the other president said no
)

// Refusals; the API answers each with its own error code (docs/auth.md,
// Accounts API). Errors about one player of a team application come wrapped
// in a PlayerError.
var (
	ErrClaimNotFound       = errors.New("accounts: claim not found")
	ErrFreeAgentNotFound   = errors.New("accounts: free agent registration not found")
	ErrApplicationNotFound = errors.New("accounts: team application not found")
	ErrPlayerNotFound      = errors.New("accounts: player not found")
	ErrNotPending          = errors.New("accounts: already decided")

	ErrNotClaimable     = errors.New("accounts: player is neither on a team nor a free agent of the current season")
	ErrPlayerLinked     = errors.New("accounts: player already linked to another user")
	ErrNotLinked        = errors.New("accounts: player not linked to a user")
	ErrUserLinked       = errors.New("accounts: user already linked to a player")
	ErrUserNotFound     = errors.New("accounts: user not found")
	ErrClaimPending     = errors.New("accounts: user already has a pending claim")
	ErrNoRiotAccount    = errors.New("accounts: player has no Riot account linked")
	ErrNoChallenge      = errors.New("accounts: no icon challenge requested")
	ErrChallengeExpired = errors.New("accounts: icon challenge expired")
	ErrIconMismatch     = errors.New("accounts: profile icon does not match the challenge")

	ErrInvalidNickname   = errors.New("accounts: invalid nickname")
	ErrNicknameTaken     = errors.New("accounts: nickname taken by another player")
	ErrInvalidRiotID     = errors.New("accounts: invalid Riot ID, want Name#TAG")
	ErrRiotIDNotFound    = errors.New("accounts: Riot ID not found")
	ErrNotBR             = errors.New("accounts: Riot account does not play on BR")
	ErrRiotIDTaken       = errors.New("accounts: Riot ID registered by another user")
	ErrPlayerRostered    = errors.New("accounts: player is on a team of the current season")
	ErrAlreadyRegistered = errors.New("accounts: user already registered as a free agent this season")

	// A team's tag, name and color follow the league's rules (league.TeamInput).
	ErrInvalidTag   = league.ErrInvalidTag
	ErrInvalidName  = league.ErrInvalidTeamName
	ErrInvalidColor = league.ErrInvalidColor
	ErrTagTaken     = league.ErrTagTaken

	ErrRosterSize         = errors.New("accounts: roster size out of range")
	ErrInvalidPosition    = league.ErrInvalidPosition // an admin's team creation refuses the same
	ErrDuplicateNickname  = errors.New("accounts: nickname twice in the roster")
	ErrDuplicateRiotID    = errors.New("accounts: Riot ID twice in the roster")
	ErrDuplicatePosition  = league.ErrDuplicatePosition
	ErrApplicationPending = errors.New("accounts: user already has a pending team application")

	// ErrRiotUnavailable means RIOT_API is not set or Riot did not answer.
	ErrRiotUnavailable = errors.New("accounts: Riot API unavailable")
	// ErrSlowDown means the user ran too many Riot checks lately.
	ErrSlowDown = errors.New("accounts: too many Riot checks")
)

// PlayerError is a refusal about the player at Index of a team application.
type PlayerError struct {
	Index int
	Err   error
}

func (e *PlayerError) Error() string { return fmt.Sprintf("player %d: %v", e.Index, e.Err) }
func (e *PlayerError) Unwrap() error { return e.Err }

const (
	// riotTimeout bounds the Riot calls of one request; the HTTP server
	// gives up on a response after 15 s.
	riotTimeout = 10 * time.Second
	// One user runs at most riotChecks Riot checks per riotWindow: they share
	// the app rate limits with data collection.
	riotChecks, riotWindow = 6, time.Minute
	// maxNickname is the longest nickname, in characters.
	maxNickname = 24
)

// Service runs the account flows over the league database.
type Service struct {
	// Collect, when set, gets each player a write made start to count for
	// Riot data collection, once the write commits: an approved free agent
	// or president's player, a player an admin adds, and a Riot ID an admin
	// sets or approves (docs/riot_data.md, Collection). The request waits on
	// it, so it must not block.
	Collect func(playerID int64)

	db   *sql.DB
	riot Riot // nil: RIOT_API is not set
	now  func() time.Time

	mu     sync.Mutex
	checks map[int64][]time.Time // user → their Riot checks within riotWindow, oldest first
}

// New returns the service. Without a Riot client the icon check answers
// ErrRiotUnavailable and Riot IDs are checked for shape only; ingest resolves
// them once approved.
func New(db *sql.DB, client Riot) *Service {
	return &Service{db: db, riot: client, now: time.Now, checks: map[int64][]time.Time{}}
}

// counts hands Collect a player who now counts for Riot data collection.
func (s *Service) counts(playerID int64) {
	if s.Collect != nil {
		s.Collect(playerID)
	}
}

// PlayerRef names a player.
type PlayerRef struct {
	ID       int64   `json:"id"`
	Nickname string  `json:"nickname"`
	RiotID   *string `json:"riotId"` // Name#TAG; null: none on file
}

// TeamRef names a team.
type TeamRef struct {
	ID    int64  `json:"id"`
	Tag   string `json:"tag"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// UserRef names the user behind a request, for the admin.
type UserRef struct {
	ID        int64  `json:"id"`
	DiscordID string `json:"discordId"`
	Name      string `json:"name"`
}

// LinkedPlayer returns the player linked to the user, or nil.
func (s *Service) LinkedPlayer(ctx context.Context, userID int64) (*PlayerRef, error) {
	p := &PlayerRef{}
	var riotID sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT id, nickname, riot_game_name || '#' || riot_tag_line FROM players WHERE user_id = ?`, userID,
	).Scan(&p.ID, &p.Nickname, &riotID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.RiotID = nullable(riotID)
	return p, nil
}

// Requests are a user's own claims, free agent registration and team
// applications, with their status.
type Requests struct {
	Claims           []Claim           `json:"claims"`           // newest first
	FreeAgent        *FreeAgent        `json:"freeAgent"`        // this season's; null: none
	TeamApplications []TeamApplication `json:"teamApplications"` // this season's, newest first
	// Timezone is the season's IANA timezone, the one request times show
	// in, as every time on the site; empty without a season.
	Timezone string `json:"timezone"`
}

// MyRequests returns the user's own requests.
func (s *Service) MyRequests(ctx context.Context, userID int64) (Requests, error) {
	r := Requests{TeamApplications: []TeamApplication{}}
	var err error
	if r.Claims, err = s.claims(ctx, `c.user_id = ? ORDER BY c.id DESC`, userID); err != nil {
		return r, err
	}
	for i := range r.Claims {
		r.Claims[i].User = nil
	}
	season, err := league.CurrentSeasonID(ctx, s.db)
	if errors.Is(err, league.ErrNoSeason) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT timezone FROM seasons WHERE id = ?`, season).Scan(&r.Timezone); err != nil {
		return r, err
	}
	fas, err := s.freeAgents(ctx, season, `f.user_id = ? ORDER BY f.created_at DESC, f.rowid DESC LIMIT 1`, userID)
	if err != nil {
		return r, err
	}
	if len(fas) > 0 {
		fas[0].User = nil
		r.FreeAgent = &fas[0]
	}
	if r.TeamApplications, err = s.applications(ctx,
		`a.season_id = ? AND a.user_id = ? ORDER BY a.id DESC`, season, userID); err != nil {
		return r, err
	}
	for i := range r.TeamApplications {
		r.TeamApplications[i].User = nil
	}
	return r, nil
}

// decide closes a pending row of table, player_claims or team_applications,
// as status. decidedBy is the user who decided; notFound is the error for an
// unknown id.
func (s *Service) decide(ctx context.Context, table string, id int64, status Status, decidedBy sql.NullInt64, notFound error) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE `+table+` SET status = ?, decided_at = ?, decided_by = ? WHERE id = ? AND status = 'pending'`,
		status, instant(s.now()), decidedBy, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	var exists bool
	if err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id = ?)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return notFound
	}
	return ErrNotPending
}

// checkRiot starts one Riot check for the user: it fails without a client or
// when the user ran riotChecks checks within the last riotWindow.
func (s *Service) checkRiot(userID int64) error {
	if s.riot == nil {
		return ErrRiotUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	recent := s.checks[userID]
	for len(recent) > 0 && now.Sub(recent[0]) >= riotWindow {
		recent = recent[1:]
	}
	if len(recent) >= riotChecks {
		s.checks[userID] = recent
		return ErrSlowDown
	}
	s.checks[userID] = append(recent, now)
	return nil
}

// riotFailed wraps a Riot error as ErrRiotUnavailable, keeping the cause.
func riotFailed(err error) error {
	return fmt.Errorf("%w: %w", ErrRiotUnavailable, err)
}

// instant formats t like every stored instant: RFC 3339 UTC, whole seconds,
// so text comparison is time order.
func instant(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func valid(id int64) sql.NullInt64 { return sql.NullInt64{Int64: id, Valid: true} }

func nullable(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

// userLinked reports whether the user is linked to a player.
func userLinked(ctx context.Context, q querier, userID int64) (bool, error) {
	var linked bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM players WHERE user_id = ?)`, userID).Scan(&linked)
	return linked, err
}

// querier is a *sql.DB or a *sql.Tx. The database has one connection, so
// code inside a transaction must query through it.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// SharesTeammates says whether the user's player chose to show who they
// queue ranked games with (docs/players.md, Stats views — played together);
// false without a player.
func (s *Service) SharesTeammates(ctx context.Context, userID int64) (bool, error) {
	var on bool
	err := s.db.QueryRowContext(ctx, `SELECT shares_teammates FROM players WHERE user_id = ?`, userID).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return on, err
}

// SetSharesTeammates records the user's player's choice. ErrNotLinked
// without a player.
func (s *Service) SetSharesTeammates(ctx context.Context, userID int64, on bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE players SET shares_teammates = ? WHERE user_id = ?`, on, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotLinked
	}
	return nil
}
