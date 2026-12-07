package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"time"
)

// ErrNoSession means the token matches no live session.
var ErrNoSession = errors.New("auth: no session")

// SignIn finishes a sign-in: it trades the code from Discord's redirect for
// the user's profile, records the user and starts a session. The returned
// token goes in the session cookie; only its SHA-256 is stored.
func (s *Service) SignIn(ctx context.Context, code, verifier string, now time.Time) (string, error) {
	p, err := s.fetchProfile(ctx, code, verifier)
	if err != nil {
		return "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	at := instant(now)
	var userID int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO users (discord_id, name, avatar, created_at, last_login_at)
		VALUES (?, ?, NULLIF(?, ''), ?, ?)
		ON CONFLICT (discord_id) DO UPDATE SET
			name = excluded.name, avatar = excluded.avatar, last_login_at = excluded.last_login_at
		RETURNING id`, p.id, p.name, p.avatar, at, at).Scan(&userID); err != nil {
		return "", err
	}
	// Expired sessions are only ever read as "no session"; prune them here.
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, at); err != nil {
		return "", err
	}
	token := NewToken()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		hashToken(token), userID, at, instant(now.Add(SessionTTL))); err != nil {
		return "", err
	}
	return token, tx.Commit()
}

// User returns the owner of the session token. Its roles are read on every
// call, so a revoked admin grant takes effect on the next request.
func (s *Service) User(ctx context.Context, token string, now time.Time) (User, error) {
	var (
		u       User
		avatar  sql.NullString
		granted bool
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.discord_id, u.name, u.avatar,
			EXISTS (SELECT 1 FROM admin_grants g WHERE g.user_id = u.id)
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, hashToken(token), instant(now)).
		Scan(&u.ID, &u.DiscordID, &u.Name, &avatar, &granted)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNoSession
	}
	if err != nil {
		return User{}, err
	}
	u.AvatarURL = avatarURL(u.DiscordID, avatar.String)
	u.Roles = []Role{}
	if granted || s.root(u.DiscordID) {
		u.Roles = append(u.Roles, RoleAdmin)
	}
	if s.root(u.DiscordID) {
		u.Roles = append(u.Roles, RoleRoot)
	}
	return u, nil
}

// SignOut ends the session; an unknown token is not an error.
func (s *Service) SignOut(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token))
	return err
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// instant formats t like every stored instant: RFC 3339 UTC, whole seconds,
// so text comparison is time order.
func instant(t time.Time) string { return t.UTC().Format(time.RFC3339) }
