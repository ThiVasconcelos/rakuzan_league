package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Tavern access (docs/tavern.md, Access; the user, 2026-12-07): the root
// admins pick who sits at the table this season. Closed: only users
// linked to a league player (a roster or the free agent board). Approval:
// a signed-in user with no player asks, and an admin lets them in as a
// guest. Open: anyone signed in with Discord walks in as a guest at once.
// A guest is a flagged player row of their own (migration 0026), so every
// tavern table keeps one key; linking a real player later absorbs it.

type AccessMode string

const (
	AccessClosed   AccessMode = "closed"
	AccessApproval AccessMode = "approval"
	AccessOpen     AccessMode = "open"
)

// Guest statuses, and the seat statuses /api/me reports.
const (
	GuestPending  = "pending"
	GuestApproved = "approved"
	GuestRejected = "rejected"

	SeatPlayer = "player" // linked to a league player
	SeatGuest  = "guest"  // an approved guest
	SeatNone   = "none"   // nothing yet
)

var (
	ErrTavernClosed  = errors.New("accounts: the tavern takes no guests")
	ErrGuestNotFound = errors.New("accounts: guest not found")
)

// TavernAccess is what /api/me tells the site: the mode, and the user's
// seat status — player, guest, pending, rejected or none.
type TavernAccess struct {
	Mode   AccessMode `json:"mode"`
	Status string     `json:"status"`
}

// Guest is a row of the admin's list.
type Guest struct {
	PlayerID  int64     `json:"playerId"`
	UserID    int64     `json:"userId"`
	Name      string    `json:"name"` // the Discord name
	Nickname  string    `json:"nickname"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

// AccessMode is the season's mode; closed until a root admin sets one.
func (s *Service) AccessMode(ctx context.Context) (AccessMode, error) {
	season, err := league.CurrentSeasonID(ctx, s.db)
	if err != nil {
		return "", err
	}
	return accessMode(ctx, s.db, season)
}

func accessMode(ctx context.Context, q querier, season int64) (AccessMode, error) {
	var mode string
	err := q.QueryRowContext(ctx, `SELECT mode FROM tavern_access WHERE season_id = ?`, season).Scan(&mode)
	if errors.Is(err, sql.ErrNoRows) {
		return AccessClosed, nil
	}
	if err != nil {
		return "", err
	}
	return AccessMode(mode), nil
}

// SetAccessMode sets the season's mode (a root admin's hand).
func (s *Service) SetAccessMode(ctx context.Context, mode AccessMode) error {
	switch mode {
	case AccessClosed, AccessApproval, AccessOpen:
	default:
		return fmt.Errorf("accounts: bad access mode %q", mode)
	}
	season, err := league.CurrentSeasonID(ctx, s.db)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO tavern_access (season_id, mode, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (season_id) DO UPDATE SET mode = excluded.mode, updated_at = excluded.updated_at`,
		season, string(mode), instant(s.now()))
	return err
}

// TavernPlayer is the player the user sits at the table as: the linked
// league player, else their approved guest row. With create, a user with
// no seat gets one where the mode allows it at once (open); so the first
// visit to the table seats them. The access reported tells the rest.
func (s *Service) TavernPlayer(ctx context.Context, userID int64, name string, create bool) (*PlayerRef, TavernAccess, error) {
	access := TavernAccess{Mode: AccessClosed, Status: SeatNone}
	linked, err := s.LinkedPlayer(ctx, userID)
	if err != nil {
		return nil, access, err
	}
	season, err := league.CurrentSeasonID(ctx, s.db)
	if errors.Is(err, league.ErrNoSeason) {
		// No season: nobody sits; the linked player still counts as one.
		if linked != nil {
			access.Status = SeatPlayer
		}
		return linked, access, nil
	}
	if err != nil {
		return nil, access, err
	}
	if access.Mode, err = accessMode(ctx, s.db, season); err != nil {
		return nil, access, err
	}
	if linked != nil {
		access.Status = SeatPlayer
		return linked, access, nil
	}
	guest, status, err := s.guest(ctx, season, userID)
	if err != nil {
		return nil, access, err
	}
	if status == "" && create && access.Mode == AccessOpen {
		if guest, err = s.seatGuest(ctx, season, userID, name, GuestApproved); err != nil {
			return nil, access, err
		}
		status = GuestApproved
	}
	switch status {
	case GuestApproved:
		access.Status = SeatGuest
		return guest, access, nil
	case GuestPending, GuestRejected:
		access.Status = status
	}
	return nil, access, nil
}

// RequestSeat asks for a guest seat: open seats the user at once,
// approval leaves them pending for an admin, closed refuses. Asking
// again changes nothing (the status comes back).
func (s *Service) RequestSeat(ctx context.Context, userID int64, name string) (TavernAccess, error) {
	_, access, err := s.TavernPlayer(ctx, userID, name, true)
	if err != nil || access.Status != SeatNone {
		return access, err
	}
	if access.Mode == AccessClosed {
		return access, ErrTavernClosed
	}
	season, err := league.CurrentSeasonID(ctx, s.db)
	if err != nil {
		return access, err
	}
	if _, err := s.seatGuest(ctx, season, userID, name, GuestPending); err != nil {
		return access, err
	}
	access.Status = GuestPending
	return access, nil
}

func (s *Service) guest(ctx context.Context, season, userID int64) (*PlayerRef, string, error) {
	p := &PlayerRef{}
	var status string
	err := s.db.QueryRowContext(ctx, `
		SELECT p.id, p.nickname, g.status FROM tavern_guests g JOIN players p ON p.id = g.player_id
		WHERE g.season_id = ? AND g.user_id = ?`, season, userID).Scan(&p.ID, &p.Nickname, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	return p, status, nil
}

// seatGuest makes the guest's player row (the Discord name as nickname,
// numbered when taken) and the guest row with the status.
func (s *Service) seatGuest(ctx context.Context, season, userID int64, name, status string) (*PlayerRef, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	base := guestNickname(name)
	var id int64
	for i := 1; ; i++ {
		nickname := base
		if i > 1 {
			nickname = fmt.Sprintf("%s %d", base, i)
		}
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM players WHERE nickname = ?)`, nickname).Scan(&taken); err != nil {
			return nil, err
		}
		if taken {
			continue
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO players (nickname, guest) VALUES (?, 1) RETURNING id`, nickname).Scan(&id); err != nil {
			return nil, err
		}
		base = nickname
		break
	}
	now := instant(s.now())
	var decided any
	if status != GuestPending {
		decided = now
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tavern_guests (season_id, user_id, player_id, status, created_at, decided_at) VALUES (?, ?, ?, ?, ?, ?)`,
		season, userID, id, status, now, decided); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &PlayerRef{ID: id, Nickname: base}, nil
}

// guestNickname trims the Discord name to a nickname: one line, at most
// 24 characters, "Convidado" when nothing is left.
func guestNickname(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if utf8.RuneCountInString(name) > 24 {
		name = string([]rune(name)[:24])
		name = strings.TrimSpace(name)
	}
	if name == "" {
		return "Convidado"
	}
	return name
}

// Guests lists the season's guests, newest first, for the admin panel.
func (s *Service) Guests(ctx context.Context) ([]Guest, error) {
	season, err := league.CurrentSeasonID(ctx, s.db)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT g.player_id, g.user_id, u.name, p.nickname, g.status, g.created_at
		FROM tavern_guests g JOIN players p ON p.id = g.player_id JOIN users u ON u.id = g.user_id
		WHERE g.season_id = ?
		ORDER BY CASE g.status WHEN 'pending' THEN 0 ELSE 1 END, g.created_at DESC`, season)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Guest{}
	for rows.Next() {
		var g Guest
		var created string
		if err := rows.Scan(&g.PlayerID, &g.UserID, &g.Name, &g.Nickname, &g.Status, &created); err != nil {
			return nil, err
		}
		g.CreatedAt, _ = time.Parse(time.RFC3339, created)
		out = append(out, g)
	}
	return out, rows.Err()
}

// DecideGuest approves or rejects a guest (any status: an admin may
// change their mind; a rejected guest's rows stay, out of the table).
func (s *Service) DecideGuest(ctx context.Context, playerID int64, approve bool) error {
	status := GuestRejected
	if approve {
		status = GuestApproved
	}
	res, err := s.db.ExecContext(ctx, `UPDATE tavern_guests SET status = ?, decided_at = ? WHERE player_id = ?`,
		status, instant(s.now()), playerID)
	if err != nil {
		return err
	}
	return changed(res, ErrGuestNotFound)
}

// absorbGuest moves a user's guest rows to the league player they are
// being linked to — one wallet per person (docs/tavern.md, Access) — and
// drops the guest row. A grant the player already has wins over the
// guest's. Nothing happens for a user who was never a guest.
func absorbGuest(ctx context.Context, tx *sql.Tx, userID, playerID int64) error {
	var guest int64
	err := tx.QueryRowContext(ctx, `
		SELECT g.player_id FROM tavern_guests g JOIN players p ON p.id = g.player_id
		WHERE g.user_id = ? AND p.guest = 1`, userID).Scan(&guest)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// The ledger is append-only (its rows are never updated): the guest's
	// rows are copied under the player, in order, reversals re-pointed,
	// a second grant for a season left out; then the originals go.
	rows, err := tx.QueryContext(ctx, `
		SELECT id, season_id, stage_id, series_id, kind, amount, reverses, created_at
		FROM ledger WHERE player_id = ? ORDER BY id`, guest)
	if err != nil {
		return err
	}
	type entry struct {
		id, season           int64
		stage, series, flips sql.NullInt64
		kind, created        string
		amount               int64
	}
	var entries []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.id, &e.season, &e.stage, &e.series, &e.kind, &e.amount, &e.flips, &e.created); err != nil {
			rows.Close()
			return err
		}
		entries = append(entries, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	moved := map[int64]int64{}
	for _, e := range entries {
		if e.kind == "grant" {
			var has bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ledger WHERE player_id = ? AND season_id = ? AND kind = 'grant')`,
				playerID, e.season).Scan(&has); err != nil {
				return err
			}
			if has {
				continue // one wallet: the player's grant stands
			}
		}
		var flips any
		if e.flips.Valid {
			if to, ok := moved[e.flips.Int64]; ok {
				flips = to
			}
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO ledger (player_id, season_id, stage_id, series_id, kind, amount, reverses, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			playerID, e.season, e.stage, e.series, e.kind, e.amount, flips, e.created).Scan(&id); err != nil {
			return fmt.Errorf("absorb guest: %w", err)
		}
		moved[e.id] = id
	}
	steps := []string{
		`DELETE FROM ledger WHERE player_id = ?1`,
		`UPDATE bets SET player_id = ?2 WHERE player_id = ?1`,
		`UPDATE loans SET player_id = ?2 WHERE player_id = ?1`,
		`UPDATE slot_spins SET player_id = ?2 WHERE player_id = ?1`,
		`UPDATE slot_jackpots SET player_id = ?2 WHERE player_id = ?1`,
		`UPDATE tavern_tickets SET player_id = ?2 WHERE player_id = ?1`,
		`UPDATE arena_matches SET winner_id = ?2 WHERE winner_id = ?1`,
		// The match's roster and kills name players by id too (a JSON
		// array and an object keyed by id): left behind, the arena's
		// ranking showed a nameless row (2026-12-09).
		`UPDATE arena_matches SET players = (SELECT json_group_array(CASE WHEN value = ?1 THEN ?2 ELSE value END) FROM json_each(arena_matches.players))
			WHERE EXISTS (SELECT 1 FROM json_each(arena_matches.players) WHERE value = ?1)`,
		`UPDATE arena_matches SET kills = (SELECT json_group_object(CASE WHEN key = CAST(?1 AS TEXT) THEN CAST(?2 AS TEXT) ELSE key END, value) FROM json_each(arena_matches.kills))
			WHERE EXISTS (SELECT 1 FROM json_each(arena_matches.kills) WHERE key = CAST(?1 AS TEXT))`,
		`DELETE FROM tavern_guests WHERE player_id = ?1`,
		`DELETE FROM players WHERE id = ?1 AND guest = 1`,
	}
	for _, q := range steps {
		if _, err := tx.ExecContext(ctx, q, guest, playerID); err != nil {
			return fmt.Errorf("absorb guest: %w", err)
		}
	}
	return nil
}
