package auth

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"
)

// Admins come from two places (docs/auth.md, Roles): the root allowlist,
// Config.Admins (ADMIN_DISCORD_IDS), which the app shows but never
// changes; and the grants any admin gives in the app to a user who signed
// in at least once (admin_grants).

// Refusals of the admin grants; the API answers each with its own code.
var (
	ErrUserNotFound = errors.New("auth: user not found")
	ErrRootAdmin    = errors.New("auth: root admins are set in ADMIN_DISCORD_IDS, not in the app")
	ErrAlreadyAdmin = errors.New("auth: user is already an admin")
	ErrNotGranted   = errors.New("auth: user holds no admin grant")
	ErrOwnGrant     = errors.New("auth: an admin cannot revoke their own grant")
)

// AdminSource is where a user's admin role comes from.
type AdminSource string

const (
	AdminRoot    AdminSource = "root"    // ADMIN_DISCORD_IDS
	AdminGranted AdminSource = "granted" // an admin granted it in the app
)

// Member is a user who signed in at least once, as the admin panel lists
// them to grant and revoke admin.
type Member struct {
	ID          int64       `json:"id"`
	DiscordID   string      `json:"discordId"`
	Name        string      `json:"name"`
	AvatarURL   string      `json:"avatarUrl"`
	LastLoginAt string      `json:"lastLoginAt"`
	Admin       AdminSource `json:"admin,omitempty"` // empty: not an admin
	Grant       *Grant      `json:"grant"`           // set for a granted admin
	Player      *Linked     `json:"player"`          // the player the user is linked to; null: none
}

// Grant is who made a user an admin in the app, and when.
type Grant struct {
	By MemberRef `json:"by"`
	At string    `json:"at"`
}

// MemberRef names a user.
type MemberRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Linked is the player a user is linked to (players.user_id).
type Linked struct {
	ID       int64  `json:"id"`
	Nickname string `json:"nickname"`
	Slug     string `json:"slug"` // the player page's; set by the caller (league.Slug)
}

// root reports whether the Discord account is a root admin.
func (s *Service) root(discordID string) bool { return slices.Contains(s.cfg.Admins, discordID) }

// Members returns every user who ever signed in, by name: admins and the
// users an admin may grant it to.
func (s *Service) Members(ctx context.Context) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.discord_id, u.name, u.avatar, u.last_login_at,
			g.granted_at, gb.id, gb.name, p.id, p.nickname
		FROM users u
		LEFT JOIN admin_grants g ON g.user_id = u.id
		LEFT JOIN users gb ON gb.id = g.granted_by
		LEFT JOIN players p ON p.user_id = u.id
		ORDER BY u.name COLLATE NOCASE, u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var (
			m                 Member
			avatar, grantedAt sql.NullString
			byID, playerID    sql.NullInt64
			byName, nickname  sql.NullString
		)
		if err := rows.Scan(&m.ID, &m.DiscordID, &m.Name, &avatar, &m.LastLoginAt,
			&grantedAt, &byID, &byName, &playerID, &nickname); err != nil {
			return nil, err
		}
		m.AvatarURL = avatarURL(m.DiscordID, avatar.String)
		if grantedAt.Valid {
			m.Admin = AdminGranted
			m.Grant = &Grant{By: MemberRef{ID: byID.Int64, Name: byName.String}, At: grantedAt.String}
		}
		if s.root(m.DiscordID) {
			m.Admin, m.Grant = AdminRoot, nil
		}
		if playerID.Valid {
			m.Player = &Linked{ID: playerID.Int64, Nickname: nickname.String}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GrantAdmin makes the user an admin, granted by adminID. It returns the
// user's name, for the audit log.
func (s *Service) GrantAdmin(ctx context.Context, adminID, userID int64, now time.Time) (string, error) {
	name, discordID, err := s.member(ctx, userID)
	if err != nil {
		return "", err
	}
	if s.root(discordID) {
		return "", ErrRootAdmin
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO admin_grants (user_id, granted_by, granted_at) VALUES (?, ?, ?)
		ON CONFLICT (user_id) DO NOTHING`, userID, adminID, instant(now))
	if err != nil {
		return "", err
	}
	switch n, err := res.RowsAffected(); {
	case err != nil:
		return "", err
	case n == 0:
		return "", ErrAlreadyAdmin
	}
	return name, nil
}

// RevokeAdmin takes back the admin role the app granted the user; it
// returns the user's name, for the audit log. Root admins stay, and no
// admin revokes their own grant: another admin does.
func (s *Service) RevokeAdmin(ctx context.Context, adminID, userID int64) (string, error) {
	name, discordID, err := s.member(ctx, userID)
	switch {
	case err != nil:
		return "", err
	case s.root(discordID):
		return "", ErrRootAdmin
	case userID == adminID:
		return "", ErrOwnGrant
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM admin_grants WHERE user_id = ?`, userID)
	if err != nil {
		return "", err
	}
	switch n, err := res.RowsAffected(); {
	case err != nil:
		return "", err
	case n == 0:
		return "", ErrNotGranted
	}
	return name, nil
}

// member returns the name and Discord ID of a user who signed in.
func (s *Service) member(ctx context.Context, userID int64) (name, discordID string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT name, discord_id FROM users WHERE id = ?`, userID).Scan(&name, &discordID)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrUserNotFound
	}
	return name, discordID, err
}
