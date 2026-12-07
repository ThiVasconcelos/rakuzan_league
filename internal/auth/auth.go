// Package auth signs users in with Discord — OAuth2 authorization code flow
// with PKCE, scope identify — and keeps their sessions. Spec: docs/auth.md.
package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"net/http"
	"slices"
	"time"
)

// CallbackPath is where Discord sends the browser back, under Config.PublicURL.
const CallbackPath = "/api/auth/discord/callback"

// SessionTTL is how long a session lasts from sign-in.
const SessionTTL = 30 * 24 * time.Hour

// Role grants more than a signed-in user has.
type Role string

const (
	RoleAdmin Role = "admin"
	// RoleRoot is an admin from ADMIN_DISCORD_IDS: the league's owner,
	// the only one who moves Krakens by hand (docs/league_rules.md).
	RoleRoot Role = "root"
)

// User is a signed-in Discord account.
type User struct {
	ID        int64  `json:"id"`
	DiscordID string `json:"discordId"` // a snowflake: too big for a JS number
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
	Roles     []Role `json:"-"` // never nil
}

// Has reports whether u holds role r.
func (u User) Has(r Role) bool { return slices.Contains(u.Roles, r) }

type userKey struct{}

// WithUser returns ctx carrying u, the request's signed-in user.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// UserFrom returns the signed-in user WithUser put in ctx.
func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userKey{}).(User)
	return u, ok
}

// Config turns Discord sign-in on.
type Config struct {
	ClientID     string    // empty: sign-in off
	ClientSecret string    // never log it
	PublicURL    string    // site origin, lowercase, no trailing slash: http://localhost:5173
	Admins       []string  // root admins, by Discord user ID: ADMIN_DISCORD_IDS; never changed in the app
	Endpoints    Endpoints // zero: Discord's; tests point them at a fake
}

// Service runs the sign-in flow and resolves sessions.
type Service struct {
	db     *sql.DB
	cfg    Config
	client *http.Client
}

// New returns the sign-in service for cfg, which must have a ClientID.
func New(db *sql.DB, cfg Config) *Service {
	if cfg.Endpoints == (Endpoints{}) {
		cfg.Endpoints = discord
	}
	return &Service{db: db, cfg: cfg, client: http.DefaultClient}
}

// NewToken returns 32 random bytes, base64url-encoded: session tokens, OAuth
// state and PKCE verifiers.
func NewToken() string {
	b := make([]byte, 32)
	rand.Read(b) // never fails: crypto/rand crashes the program instead
	return base64.RawURLEncoding.EncodeToString(b)
}
