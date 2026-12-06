package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// FreeAgent is a free agent registration of the current season.
type FreeAgent struct {
	Player    PlayerRef `json:"player"`
	Status    Status    `json:"status"`
	CreatedAt string    `json:"createdAt"`
	DecidedAt *string   `json:"decidedAt"`
	User      *UserRef  `json:"user,omitempty"` // who registered, in admin lists only
	// The icon check on a pending registration proves the account is the
	// registrant's (the user, 2026-12-06); the admin still approves.
	IconCheck bool       `json:"iconCheck"` // Riot is on and the registration holds the account
	Icon      *Challenge `json:"icon"`      // the live challenge, if any
	Proven    bool       `json:"proven"`
}

// RegisterFreeAgent registers the user as a free agent of the current
// season, pending an admin. With Riot on, the Riot ID must exist and play on
// BR and is stored as Riot spells it; without it, as typed. Either way no
// PUUID is stored: an unproven registration must not hold a Riot account
// another player may need, so ingest resolves it once approved. A player
// with the same Riot account is reused, nickname included, when no one else
// holds it; otherwise a new player is created.
func (s *Service) RegisterFreeAgent(ctx context.Context, userID int64, nickname, riotID string) (FreeAgent, error) {
	nickname, ok := league.ValidName(nickname, 1, maxNickname)
	if !ok {
		return FreeAgent{}, ErrInvalidNickname
	}
	gameName, tagLine, ok := riot.ParseRiotID(riotID)
	if !ok {
		return FreeAgent{}, ErrInvalidRiotID
	}
	season, err := league.CurrentSeasonID(ctx, s.db)
	if err != nil {
		return FreeAgent{}, err
	}
	// Refuse before spending Riot requests; checked again below.
	if err := userFree(ctx, s.db, userID, season); err != nil {
		return FreeAgent{}, err
	}
	acc, err := s.Resolve(ctx, userID, gameName, tagLine)
	if err != nil {
		return FreeAgent{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return FreeAgent{}, err
	}
	defer tx.Rollback()
	if err := userFree(ctx, tx, userID, season); err != nil {
		return FreeAgent{}, err
	}
	playerID, err := freeAgentPlayer(ctx, tx, season, nickname, acc)
	if err != nil {
		return FreeAgent{}, err
	}
	// A registration turned down earlier starts over. The account's PUUID
	// stays on the registration, for the icon check, until approval.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO free_agents (season_id, player_id, user_id, status, created_at, puuid)
		VALUES (?, ?, ?, 'pending', ?, NULLIF(?, ''))
		ON CONFLICT (season_id, player_id) DO UPDATE SET
			user_id = excluded.user_id, status = 'pending', created_at = excluded.created_at, decided_at = NULL,
			puuid = excluded.puuid, icon_id = NULL, icon_expires_at = NULL, proven_at = NULL`,
		season, playerID, userID, instant(s.now()), acc.PUUID); err != nil {
		return FreeAgent{}, err
	}
	if err := tx.Commit(); err != nil {
		return FreeAgent{}, err
	}
	fas, err := s.freeAgents(ctx, season, `f.player_id = ?`, playerID)
	if err != nil {
		return FreeAgent{}, err
	}
	fas[0].User = nil
	return fas[0], nil
}

// Resolve looks a Riot ID up for the user and checks the account plays on
// BR; it counts as one of the user's Riot checks. Without a Riot client it
// returns the Riot ID as given, with no PUUID: ingest resolves it once the
// player is approved.
func (s *Service) Resolve(ctx context.Context, userID int64, gameName, tagLine string) (riot.Account, error) {
	if s.riot == nil {
		return riot.Account{GameName: gameName, TagLine: tagLine}, nil
	}
	if err := s.checkRiot(userID); err != nil {
		return riot.Account{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, riotTimeout)
	defer cancel()
	acc, err := s.riot.AccountByRiotID(ctx, gameName, tagLine)
	if errors.Is(err, riot.ErrNotFound) {
		return riot.Account{}, ErrRiotIDNotFound
	}
	if err != nil {
		return riot.Account{}, riotFailed(err)
	}
	region, err := s.riot.Region(ctx, acc.PUUID)
	if errors.Is(err, riot.ErrNotFound) {
		return riot.Account{}, ErrNotBR // never played League
	}
	if err != nil {
		return riot.Account{}, riotFailed(err)
	}
	if !strings.EqualFold(region, riot.Platform) {
		return riot.Account{}, ErrNotBR
	}
	return acc, nil
}

// sameRiotAccount matches the players p with an account's Riot account,
// given as ?2 PUUID (empty when Riot is off), ?3 game name and ?4 tag line:
// by PUUID when known, else by Riot ID, ignoring case as Riot does (the
// riot_id collation).
const sameRiotAccount = `((?2 <> '' AND p.puuid = ?2)
	OR (p.riot_game_name = ?3 COLLATE riot_id AND p.riot_tag_line = ?4 COLLATE riot_id
	    AND (?2 = '' OR p.puuid IS NULL)))`

// freeAgentPlayer returns the player a free agent registers as: the one with
// the same Riot account — by PUUID when known, else by Riot ID — or a new
// one, without a PUUID. acc.PUUID is empty when Riot is off.
func freeAgentPlayer(ctx context.Context, tx *sql.Tx, season int64, nickname string, acc riot.Account) (int64, error) {
	var (
		id       int64
		holder   sql.NullInt64
		rostered bool
		status   sql.NullString
	)
	err := tx.QueryRowContext(ctx, `
		SELECT p.id, p.user_id,
		       EXISTS (SELECT 1 FROM roster_entries r JOIN teams t ON t.id = r.team_id
		               WHERE r.player_id = p.id AND t.season_id = ?1),
		       (SELECT f.status FROM free_agents f WHERE f.player_id = p.id AND f.season_id = ?1)
		FROM players p
		WHERE `+sameRiotAccount+`
		ORDER BY p.puuid IS NULL
		LIMIT 1`, season, acc.PUUID, acc.GameName, acc.TagLine).Scan(&id, &holder, &rostered, &status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return newPlayer(ctx, tx, nickname, riot.Account{GameName: acc.GameName, TagLine: acc.TagLine})
	case err != nil:
		return 0, err
	case rostered:
		return 0, ErrPlayerRostered
	case holder.Valid || status.Valid && Status(status.String) != StatusRejected:
		return 0, ErrRiotIDTaken
	}
	return id, nil
}

// turnedDown matches the players p that only free agent registrations ever
// held, all turned down: on no roster, linked to no user, and with no
// registration pending, approved or signed. Such a player keeps no Riot
// account (decideFreeAgent releases it), and a new player may take its
// nickname (newPlayer).
const turnedDown = `(p.user_id IS NULL
	AND NOT EXISTS (SELECT 1 FROM roster_entries r WHERE r.player_id = p.id)
	AND EXISTS (SELECT 1 FROM free_agents f WHERE f.player_id = p.id)
	AND NOT EXISTS (SELECT 1 FROM free_agents f WHERE f.player_id = p.id AND f.status <> 'rejected'))`

// newPlayer returns a new player named nickname with acc's Riot account. A
// turnedDown player of that nickname is taken over; any other means
// ErrNicknameTaken.
func newPlayer(ctx context.Context, tx *sql.Tx, nickname string, acc riot.Account) (int64, error) {
	var (
		id   int64
		free bool
	)
	err := tx.QueryRowContext(ctx,
		`SELECT p.id, `+turnedDown+` FROM players p WHERE p.nickname = ?`, nickname).Scan(&id, &free)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		err = tx.QueryRowContext(ctx, `
			INSERT INTO players (nickname, riot_game_name, riot_tag_line, puuid)
			VALUES (?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, '')) RETURNING id`,
			nickname, acc.GameName, acc.TagLine, acc.PUUID).Scan(&id)
		return id, err
	case err != nil:
		return 0, err
	case !free:
		return 0, ErrNicknameTaken
	}
	if _, err := tx.ExecContext(ctx, `UPDATE players SET nickname = ? WHERE id = ?`, nickname, id); err != nil {
		return 0, err
	}
	return id, storeRiotAccount(ctx, tx, id, acc)
}

// ApproveFreeAgent puts a pending free agent of the current season on the
// public board, which starts their Riot data collection, and links the user
// who registered to the player.
func (s *Service) ApproveFreeAgent(ctx context.Context, playerID int64) error {
	if err := s.decideFreeAgent(ctx, playerID, StatusApproved); err != nil {
		return err
	}
	s.counts(playerID)
	return nil
}

// RejectFreeAgent turns a pending free agent of the current season down. A
// player that only exists through turned-down registrations gives its Riot
// account back, so the real owner's player can take it.
func (s *Service) RejectFreeAgent(ctx context.Context, playerID int64) error {
	return s.decideFreeAgent(ctx, playerID, StatusRejected)
}

func (s *Service) decideFreeAgent(ctx context.Context, playerID int64, status Status) error {
	season, err := league.CurrentSeasonID(ctx, s.db)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var (
		userID  sql.NullInt64
		current Status
	)
	err = tx.QueryRowContext(ctx,
		`SELECT user_id, status FROM free_agents WHERE season_id = ? AND player_id = ?`, season, playerID,
	).Scan(&userID, &current)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrFreeAgentNotFound
	case err != nil:
		return err
	case current != StatusPending:
		return ErrNotPending
	}
	if status == StatusApproved && userID.Valid {
		if err := linkUser(ctx, tx, userID.Int64, playerID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE free_agents SET status = ?, decided_at = ? WHERE season_id = ? AND player_id = ?`,
		status, instant(s.now()), season, playerID); err != nil {
		return err
	}
	if status == StatusRejected {
		var release bool
		if err := tx.QueryRowContext(ctx,
			`SELECT `+turnedDown+` FROM players p WHERE p.id = ?`, playerID).Scan(&release); err != nil {
			return err
		}
		if release {
			if err := storeRiotAccount(ctx, tx, playerID, riot.Account{}); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// FreeAgents returns the board for the president panel: the approved free
// agents of the current season, by nickname. The public board is the players
// list (league.LoadSeasonPlayers).
func (s *Service) FreeAgents(ctx context.Context) ([]FreeAgent, error) {
	season, err := league.CurrentSeasonID(ctx, s.db)
	if errors.Is(err, league.ErrNoSeason) {
		return []FreeAgent{}, nil
	}
	if err != nil {
		return nil, err
	}
	fas, err := s.freeAgents(ctx, season, `f.status = 'approved' ORDER BY p.nickname`)
	for i := range fas {
		fas[i].User = nil
	}
	return fas, err
}

// PendingFreeAgents returns the pending free agents of the current season,
// oldest first, with the user who registered.
func (s *Service) PendingFreeAgents(ctx context.Context) ([]FreeAgent, error) {
	season, err := league.CurrentSeasonID(ctx, s.db)
	if errors.Is(err, league.ErrNoSeason) {
		return []FreeAgent{}, nil
	}
	if err != nil {
		return nil, err
	}
	return s.freeAgents(ctx, season, `f.status = 'pending' ORDER BY f.created_at, p.id`)
}

// freeAgents loads the registrations of season matching where, which may
// end in ORDER BY, with the user who registered.
func (s *Service) freeAgents(ctx context.Context, season int64, where string, args ...any) ([]FreeAgent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.nickname, p.riot_game_name || '#' || p.riot_tag_line,
		       f.status, f.created_at, f.decided_at, u.id, u.discord_id, u.name,
		       f.puuid IS NOT NULL, f.icon_id, f.icon_expires_at, f.proven_at IS NOT NULL
		FROM free_agents f
		JOIN players p ON p.id = f.player_id
		LEFT JOIN users u ON u.id = f.user_id
		WHERE f.season_id = ? AND `+where, append([]any{season}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("load free agents: %w", err)
	}
	defer rows.Close()
	out := []FreeAgent{}
	for rows.Next() {
		var (
			fa                  FreeAgent
			riotID, decided     sql.NullString
			userID              sql.NullInt64
			discordID, userName sql.NullString
			hasPUUID            bool
			icon                sql.NullInt64
			expires             sql.NullString
		)
		if err := rows.Scan(&fa.Player.ID, &fa.Player.Nickname, &riotID,
			&fa.Status, &fa.CreatedAt, &decided, &userID, &discordID, &userName,
			&hasPUUID, &icon, &expires, &fa.Proven); err != nil {
			return nil, err
		}
		fa.Player.RiotID, fa.DecidedAt = nullable(riotID), nullable(decided)
		fa.IconCheck = fa.Status == StatusPending && s.riot != nil && hasPUUID
		if fa.Status == StatusPending && icon.Valid {
			fa.Icon = &Challenge{IconID: int(icon.Int64), ExpiresAt: expires.String}
		}
		if userID.Valid {
			fa.User = &UserRef{ID: userID.Int64, DiscordID: discordID.String, Name: userName.String}
		}
		out = append(out, fa)
	}
	return out, rows.Err()
}

// pendingRegistration is what the icon check needs from the user's pending
// free agent registration of the current season.
type pendingRegistration struct {
	season, playerID int64
	puuid            string
	iconID           sql.NullInt64
	iconExpiresAt    sql.NullString
}

// ownPendingRegistration finds the user's pending registration this season;
// ErrNotPending without one.
func (s *Service) ownPendingRegistration(ctx context.Context, userID int64) (pendingRegistration, error) {
	var r pendingRegistration
	season, err := league.CurrentSeasonID(ctx, s.db)
	if errors.Is(err, league.ErrNoSeason) {
		return r, ErrNotPending
	}
	if err != nil {
		return r, err
	}
	var puuid sql.NullString
	err = s.db.QueryRowContext(ctx, `
		SELECT player_id, puuid, icon_id, icon_expires_at FROM free_agents
		WHERE season_id = ? AND user_id = ? AND status = 'pending'`, season, userID).
		Scan(&r.playerID, &puuid, &r.iconID, &r.iconExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotPending
	}
	if err != nil {
		return r, err
	}
	r.season, r.puuid = season, puuid.String
	return r, nil
}

// FreeAgentIconChallenge draws an icon for the user's pending free agent
// registration (the claim's icon check, docs/league_rules.md, Free agents):
// one other than the account's current icon, for challengeTTL.
func (s *Service) FreeAgentIconChallenge(ctx context.Context, userID int64) (Challenge, error) {
	r, err := s.ownPendingRegistration(ctx, userID)
	if err != nil {
		return Challenge{}, err
	}
	current, err := s.profileIcon(ctx, userID, r.puuid)
	if err != nil {
		return Challenge{}, err
	}
	icon, ok := pickIcon([]int{current})
	if !ok {
		return Challenge{}, ErrSlowDown
	}
	now := s.now()
	ch := Challenge{IconID: icon, ExpiresAt: instant(now.Add(challengeTTL))}
	res, err := s.db.ExecContext(ctx, `
		UPDATE free_agents SET icon_id = ?, icon_expires_at = ?
		WHERE season_id = ? AND player_id = ? AND status = 'pending'`, ch.IconID, ch.ExpiresAt, r.season, r.playerID)
	if err != nil {
		return Challenge{}, err
	}
	if err := changed(res, ErrNotPending); err != nil {
		return Challenge{}, err
	}
	return ch, nil
}

// VerifyFreeAgent reads the account's profile icon and, when it shows the
// challenge's icon, marks the registration proven; the admin still
// approves it. It returns the registration.
func (s *Service) VerifyFreeAgent(ctx context.Context, userID int64) (FreeAgent, error) {
	r, err := s.ownPendingRegistration(ctx, userID)
	switch {
	case err != nil:
		return FreeAgent{}, err
	case s.riot == nil:
		return FreeAgent{}, ErrRiotUnavailable
	case !r.iconID.Valid:
		return FreeAgent{}, ErrNoChallenge
	case r.iconExpiresAt.String <= instant(s.now()):
		return FreeAgent{}, ErrChallengeExpired
	}
	current, err := s.profileIcon(ctx, userID, r.puuid)
	if err != nil {
		return FreeAgent{}, err
	}
	if int64(current) != r.iconID.Int64 {
		return FreeAgent{}, ErrIconMismatch
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE free_agents SET proven_at = ? WHERE season_id = ? AND player_id = ? AND status = 'pending'`,
		instant(s.now()), r.season, r.playerID)
	if err != nil {
		return FreeAgent{}, err
	}
	if err := changed(res, ErrNotPending); err != nil {
		return FreeAgent{}, err
	}
	fas, err := s.freeAgents(ctx, r.season, `f.player_id = ?`, r.playerID)
	if err != nil {
		return FreeAgent{}, err
	}
	fas[0].User = nil
	return fas[0], nil
}
