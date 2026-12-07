package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

const (
	// starterIcons counts the profile icons every account owns: IDs 0 to 28.
	starterIcons = 29
	// challengeTTL is how long an icon challenge can be verified.
	challengeTTL = 15 * time.Minute
)

// Claim methods: how an approved claim was proven.
const (
	MethodAdmin = "admin"
	MethodIcon  = "icon"
)

// Claim is a user's request to be linked to a player ("this is me").
type Claim struct {
	ID     int64     `json:"id"`
	Player PlayerRef `json:"player"`
	Team   *TeamRef  `json:"team"` // the player's team this season; null: none
	Status Status    `json:"status"`
	Method *string   `json:"method"` // MethodAdmin or MethodIcon once approved
	// IconCheck reports that the icon check can prove this claim: Riot is on
	// and the player has a Riot account linked.
	IconCheck bool `json:"iconCheck"`
	// IconLinks reports that passing the icon check links at once: the
	// player is on a roster of the season with a Riot account the league
	// registered. Otherwise the check proves the claim (Proven) and an
	// admin still approves (the user, 2026-12-06).
	IconLinks bool       `json:"iconLinks"`
	Proven    bool       `json:"proven"` // the icon check passed; pending the admin
	Icon      *Challenge `json:"icon"`   // the latest icon challenge, while pending
	CreatedAt string     `json:"createdAt"`
	DecidedAt *string    `json:"decidedAt"`
	User      *UserRef   `json:"user,omitempty"` // the claimant, in admin lists only
	// RequestedRiotID is the Riot ID the claimant gave for a player without
	// one, pending an admin; approving the claim writes it on the player.
	RequestedRiotID *string `json:"requestedRiotId"`
}

// Challenge is an icon check: the player sets profile icon IconID in the
// League client and asks to verify before ExpiresAt.
type Challenge struct {
	IconID    int    `json:"iconId"`
	ExpiresAt string `json:"expiresAt"`
}

// CreateClaim records the user's claim on a player of the current season:
// one on the players list (league.LoadSeasonPlayers), with an approved
// roster entry or on the free agent board, and linked to no one. For a
// rostered player with no Riot account, riotID (checked on Riot) becomes
// a Riot ID request by the claimant, pending the admin: approving the
// claim writes it (the user, 2026-12-06). It is ignored when the player
// already has an account.
func (s *Service) CreateClaim(ctx context.Context, userID, playerID int64, riotID string) (Claim, error) {
	season, err := league.CurrentSeasonID(ctx, s.db)
	if errors.Is(err, league.ErrNoSeason) {
		return Claim{}, ErrNotClaimable
	}
	if err != nil {
		return Claim{}, err
	}
	var acc riot.Account
	if riotID != "" {
		gameName, tagLine, ok := riot.ParseRiotID(riotID)
		if !ok {
			return Claim{}, ErrInvalidRiotID
		}
		acc = riot.Account{GameName: gameName, TagLine: tagLine}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Claim{}, err
	}
	defer tx.Rollback()
	if err := userFree(ctx, tx, userID, season); err != nil {
		return Claim{}, err
	}
	var (
		holder     sql.NullInt64
		claimable  bool
		hasAccount bool
		teamID     sql.NullInt64
	)
	err = tx.QueryRowContext(ctx, `
		SELECT p.user_id, EXISTS (
			SELECT 1 FROM roster_entries r JOIN teams t ON t.id = r.team_id
			WHERE r.player_id = p.id AND r.status = 'approved' AND t.season_id = ?1)
		OR EXISTS (
			SELECT 1 FROM free_agents f WHERE f.player_id = p.id AND f.status = 'approved' AND f.season_id = ?1),
		p.riot_game_name IS NOT NULL,
		(SELECT r.team_id FROM roster_entries r JOIN teams t ON t.id = r.team_id
		 WHERE r.player_id = p.id AND r.status = 'approved' AND t.season_id = ?1 ORDER BY r.team_id LIMIT 1)
		FROM players p WHERE p.id = ?2`, season, playerID).Scan(&holder, &claimable, &hasAccount, &teamID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Claim{}, ErrPlayerNotFound
	case err != nil:
		return Claim{}, err
	case !claimable:
		return Claim{}, ErrNotClaimable
	case holder.Valid:
		return Claim{}, ErrPlayerLinked
	}
	request := riotID != "" && !hasAccount && teamID.Valid
	if request {
		if acc, err = s.Resolve(ctx, userID, acc.GameName, acc.TagLine); err != nil {
			return Claim{}, err
		}
		if err := riotAccountTaken(ctx, tx, playerID, acc); err != nil {
			return Claim{}, err
		}
	}
	now := instant(s.now())
	var id int64
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO player_claims (user_id, player_id, created_at) VALUES (?, ?, ?) RETURNING id`,
		userID, playerID, now).Scan(&id); err != nil {
		return Claim{}, err
	}
	if request {
		if _, err := tx.ExecContext(ctx, `
			UPDATE riot_id_requests SET status = 'cancelled', decided_at = ?, decided_by = ?
			WHERE player_id = ? AND status = 'pending'`, now, userID, playerID); err != nil {
			return Claim{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO riot_id_requests (player_id, team_id, user_id, riot_game_name, riot_tag_line, puuid, created_at)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?)`,
			playerID, teamID.Int64, userID, acc.GameName, acc.TagLine, acc.PUUID, now); err != nil {
			return Claim{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Claim{}, err
	}
	return s.claim(ctx, id)
}

// userFree checks that the user may ask for a player: not linked to one, and
// no pending claim or free agent registration of the current season.
func userFree(ctx context.Context, q querier, userID, season int64) error {
	var linked, claim, freeAgent bool
	if err := q.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM players WHERE user_id = ?1),
		       EXISTS (SELECT 1 FROM player_claims WHERE user_id = ?1 AND status = 'pending'),
		       EXISTS (SELECT 1 FROM free_agents WHERE user_id = ?1 AND season_id = ?2 AND status = 'pending')`,
		userID, season).Scan(&linked, &claim, &freeAgent); err != nil {
		return err
	}
	switch {
	case linked:
		return ErrUserLinked
	case claim:
		return ErrClaimPending
	case freeAgent:
		return ErrAlreadyRegistered
	}
	return nil
}

// CancelClaim withdraws the user's pending claim.
func (s *Service) CancelClaim(ctx context.Context, userID, claimID int64) error {
	if _, err := s.ownPendingClaim(ctx, userID, claimID); err != nil {
		return err
	}
	return s.decide(ctx, "player_claims", claimID, StatusCancelled, valid(userID), ErrClaimNotFound)
}

// IconChallenge draws a free starter icon for the user's pending claim,
// replacing any earlier challenge. It is neither the account's current icon
// nor the live challenge of a rival claim on the same player: the first
// claimant to verify a shared icon would take the player. When every icon is
// held it answers ErrSlowDown: challenges expire within challengeTTL.
func (s *Service) IconChallenge(ctx context.Context, userID, claimID int64) (Challenge, error) {
	c, err := s.ownPendingClaim(ctx, userID, claimID)
	if err != nil {
		return Challenge{}, err
	}
	current, err := s.profileIcon(ctx, userID, c.puuid)
	if err != nil {
		return Challenge{}, err
	}
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Challenge{}, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
		SELECT icon_id FROM player_claims
		WHERE player_id = (SELECT player_id FROM player_claims WHERE id = ?1) AND id <> ?1
		  AND status = 'pending' AND icon_id IS NOT NULL AND icon_expires_at > ?2`,
		claimID, instant(now))
	if err != nil {
		return Challenge{}, err
	}
	taken := []int{current}
	for rows.Next() {
		var icon int
		if err := rows.Scan(&icon); err != nil {
			rows.Close()
			return Challenge{}, err
		}
		taken = append(taken, icon)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Challenge{}, err
	}
	icon, ok := pickIcon(taken)
	if !ok {
		return Challenge{}, ErrSlowDown
	}
	ch := Challenge{IconID: icon, ExpiresAt: instant(now.Add(challengeTTL))}
	res, err := tx.ExecContext(ctx,
		`UPDATE player_claims SET icon_id = ?, icon_expires_at = ? WHERE id = ? AND status = 'pending'`,
		ch.IconID, ch.ExpiresAt, claimID)
	if err != nil {
		return Challenge{}, err
	}
	// No row: the claim was decided while Riot answered.
	if err := changed(res, ErrNotPending); err != nil {
		return Challenge{}, err
	}
	if err := tx.Commit(); err != nil {
		return Challenge{}, err
	}
	return ch, nil
}

// VerifyClaim reads the account's profile icon from Riot and, when it shows
// the challenge's icon, links the user to the player.
func (s *Service) VerifyClaim(ctx context.Context, userID, claimID int64) (Claim, error) {
	c, err := s.ownPendingClaim(ctx, userID, claimID)
	switch {
	case err != nil:
		return Claim{}, err
	case s.riot == nil:
		return Claim{}, ErrRiotUnavailable
	case !c.iconID.Valid:
		return Claim{}, ErrNoChallenge
	case c.iconExpiresAt.String <= instant(s.now()):
		return Claim{}, ErrChallengeExpired
	}
	current, err := s.profileIcon(ctx, userID, c.puuid)
	if err != nil {
		return Claim{}, err
	}
	if int64(current) != c.iconID.Int64 {
		return Claim{}, ErrIconMismatch
	}
	if c.links {
		if err := s.approveClaim(ctx, claimID, MethodIcon, sql.NullInt64{}); err != nil {
			return Claim{}, err
		}
		return s.claim(ctx, claimID)
	}
	// Proven, not linked: the admin approves (Claim.IconLinks).
	res, err := s.db.ExecContext(ctx, `UPDATE player_claims SET proven_at = ? WHERE id = ? AND status = 'pending'`,
		instant(s.now()), claimID)
	if err != nil {
		return Claim{}, err
	}
	if err := changed(res, ErrNotPending); err != nil {
		return Claim{}, err
	}
	return s.claim(ctx, claimID)
}

// profileIcon reads the account's current profile icon.
func (s *Service) profileIcon(ctx context.Context, userID int64, puuid string) (int, error) {
	if s.riot == nil {
		return 0, ErrRiotUnavailable
	}
	if puuid == "" {
		return 0, ErrNoRiotAccount
	}
	if err := s.checkRiot(userID); err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, riotTimeout)
	defer cancel()
	summoner, err := s.riot.Summoner(ctx, puuid)
	if err != nil {
		return 0, riotFailed(err)
	}
	return summoner.ProfileIconID, nil
}

// pickIcon draws a starter icon not in taken; false when every one is.
func pickIcon(taken []int) (int, bool) {
	free := make([]int, 0, starterIcons)
	for icon := range starterIcons {
		if !slices.Contains(taken, icon) {
			free = append(free, icon)
		}
	}
	if len(free) == 0 {
		return 0, false
	}
	return free[rand.IntN(len(free))], true
}

// ApproveClaim links the claimant to the player, decided by an admin.
func (s *Service) ApproveClaim(ctx context.Context, adminID, claimID int64) error {
	return s.approveClaim(ctx, claimID, MethodAdmin, valid(adminID))
}

// RejectClaim turns a pending claim down, decided by an admin.
func (s *Service) RejectClaim(ctx context.Context, adminID, claimID int64) error {
	return s.decide(ctx, "player_claims", claimID, StatusRejected, valid(adminID), ErrClaimNotFound)
}

// PendingClaims returns every pending claim, oldest first, with its claimant.
func (s *Service) PendingClaims(ctx context.Context) ([]Claim, error) {
	claims, err := s.claims(ctx, `c.status = 'pending' ORDER BY c.id`)
	for i := range claims {
		claims[i].Icon = nil // the challenge is between the claimant and Riot
	}
	return claims, err
}

// approveClaim links the claimant to the player, approves the claim and
// rejects the other pending claims on that player, which can no longer
// succeed. decidedBy is the admin, or NULL for the icon check.
func (s *Service) approveClaim(ctx context.Context, claimID int64, method string, decidedBy sql.NullInt64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var userID, playerID int64
	var status Status
	err = tx.QueryRowContext(ctx, `SELECT user_id, player_id, status FROM player_claims WHERE id = ?`, claimID).
		Scan(&userID, &playerID, &status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrClaimNotFound
	case err != nil:
		return err
	case status != StatusPending:
		return ErrNotPending
	}
	if err := linkUser(ctx, tx, userID, playerID); err != nil {
		return err
	}
	at := instant(s.now())
	// The claimant's own Riot ID request (CreateClaim) goes on the player
	// with the claim: the admin approving it vouches for both.
	var requestID int64
	var acc riot.Account
	var puuid sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT id, riot_game_name, riot_tag_line, puuid FROM riot_id_requests
		WHERE player_id = ? AND user_id = ? AND status = 'pending'`, playerID, userID).Scan(&requestID, &acc.GameName, &acc.TagLine, &puuid)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if requestID != 0 {
		acc.PUUID = puuid.String
		if err := riotAccountTaken(ctx, tx, playerID, acc); err != nil {
			return err
		}
		if err := storeRiotAccount(ctx, tx, playerID, acc); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE riot_id_requests SET status = 'approved', decided_at = ?, decided_by = ? WHERE id = ?`,
			at, decidedBy, requestID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE player_claims SET status = 'approved', method = ?, decided_at = ?, decided_by = ? WHERE id = ?`,
		method, at, decidedBy, claimID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE player_claims SET status = 'rejected', decided_at = ?, decided_by = ?
		WHERE player_id = ? AND status = 'pending'`, at, decidedBy, playerID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if requestID != 0 {
		s.counts(playerID) // data collection starts on the new account
	}
	return nil
}

// linkUser links the user to the player; neither may be linked to anyone else.
func linkUser(ctx context.Context, tx *sql.Tx, userID, playerID int64) error {
	var linked bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM players WHERE user_id = ? AND id <> ?)`, userID, playerID).Scan(&linked); err != nil {
		return err
	}
	if linked {
		return ErrUserLinked
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE players SET user_id = ? WHERE id = ? AND (user_id IS NULL OR user_id = ?)`, userID, playerID, userID)
	if err != nil {
		return err
	}
	if err := changed(res, ErrPlayerLinked); err != nil {
		return err
	}
	return absorbGuest(ctx, tx, userID, playerID) // a tavern guest keeps their wallet
}

// Link links the user to a player of the season by an admin's hand, with no
// claim from the user (the user, 2026-12-06: "vincular sem o cara precisar
// reivindicar"): the user's pending claim on that player, if any, becomes
// approved; every other pending claim on the player, and the user's on
// other players, is rejected. Returns both for the audit entry.
func (s *Service) Link(ctx context.Context, adminID, userID, playerID int64) (UserRef, PlayerRef, error) {
	season, err := league.CurrentSeasonID(ctx, s.db)
	if errors.Is(err, league.ErrNoSeason) {
		return UserRef{}, PlayerRef{}, ErrNotClaimable
	}
	if err != nil {
		return UserRef{}, PlayerRef{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return UserRef{}, PlayerRef{}, err
	}
	defer tx.Rollback()
	u := UserRef{ID: userID}
	err = tx.QueryRowContext(ctx, `SELECT discord_id, name FROM users WHERE id = ?`, userID).Scan(&u.DiscordID, &u.Name)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return UserRef{}, PlayerRef{}, ErrUserNotFound
	case err != nil:
		return UserRef{}, PlayerRef{}, err
	}
	var (
		p         = PlayerRef{ID: playerID}
		riotID    sql.NullString
		holder    sql.NullInt64
		claimable bool
	)
	err = tx.QueryRowContext(ctx, `
		SELECT p.nickname, p.riot_game_name || '#' || p.riot_tag_line, p.user_id, EXISTS (
			SELECT 1 FROM roster_entries r JOIN teams t ON t.id = r.team_id
			WHERE r.player_id = p.id AND r.status = 'approved' AND t.season_id = ?1)
		OR EXISTS (
			SELECT 1 FROM free_agents f WHERE f.player_id = p.id AND f.status = 'approved' AND f.season_id = ?1)
		FROM players p WHERE p.id = ?2`, season, playerID).Scan(&p.Nickname, &riotID, &holder, &claimable)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return UserRef{}, PlayerRef{}, ErrPlayerNotFound
	case err != nil:
		return UserRef{}, PlayerRef{}, err
	case holder.Valid:
		return UserRef{}, PlayerRef{}, ErrPlayerLinked
	case !claimable:
		return UserRef{}, PlayerRef{}, ErrNotClaimable
	}
	if err := linkUser(ctx, tx, userID, playerID); err != nil {
		return UserRef{}, PlayerRef{}, err
	}
	at := instant(s.now())
	if _, err := tx.ExecContext(ctx, `
		UPDATE player_claims SET status = 'approved', method = ?, decided_at = ?, decided_by = ?
		WHERE user_id = ? AND player_id = ? AND status = 'pending'`, MethodAdmin, at, adminID, userID, playerID); err != nil {
		return UserRef{}, PlayerRef{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE player_claims SET status = 'rejected', decided_at = ?, decided_by = ?
		WHERE (player_id = ? OR user_id = ?) AND status = 'pending'`, at, adminID, playerID, userID); err != nil {
		return UserRef{}, PlayerRef{}, err
	}
	if err := tx.Commit(); err != nil {
		return UserRef{}, PlayerRef{}, err
	}
	p.RiotID = nullable(riotID)
	return u, p, nil
}

// Unlink frees the player from the user linked to it, decided by an admin,
// and returns both. Only the link goes: the player keeps their roster entry,
// president role, free agent registration, wallet and card, and can be
// claimed again; the user keeps their requests and MVP votes, and may claim
// a player or register as a free agent again.
func (s *Service) Unlink(ctx context.Context, playerID int64) (UserRef, PlayerRef, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return UserRef{}, PlayerRef{}, err
	}
	defer tx.Rollback()
	var (
		p               = PlayerRef{ID: playerID}
		riotID          sql.NullString
		userID          sql.NullInt64
		discordID, name sql.NullString
	)
	err = tx.QueryRowContext(ctx, `
		SELECT p.nickname, p.riot_game_name || '#' || p.riot_tag_line, u.id, u.discord_id, u.name
		FROM players p LEFT JOIN users u ON u.id = p.user_id WHERE p.id = ?`,
		playerID).Scan(&p.Nickname, &riotID, &userID, &discordID, &name)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return UserRef{}, PlayerRef{}, ErrPlayerNotFound
	case err != nil:
		return UserRef{}, PlayerRef{}, err
	case !userID.Valid:
		return UserRef{}, PlayerRef{}, ErrNotLinked
	}
	if _, err := tx.ExecContext(ctx, `UPDATE players SET user_id = NULL WHERE id = ?`, playerID); err != nil {
		return UserRef{}, PlayerRef{}, err
	}
	if err := tx.Commit(); err != nil {
		return UserRef{}, PlayerRef{}, err
	}
	p.RiotID = nullable(riotID)
	return UserRef{ID: userID.Int64, DiscordID: discordID.String, Name: name.String}, p, nil
}

// pendingClaim is what the icon check needs from a claim: the account to
// read (the player's, else the one the claimant asked for) and whether a
// pass links at once (Claim.IconLinks).
type pendingClaim struct {
	puuid         string
	links         bool
	iconID        sql.NullInt64
	iconExpiresAt sql.NullString
}

// ownPendingClaim loads the user's claim and checks it is pending. Another
// user's claim reads as not found.
func (s *Service) ownPendingClaim(ctx context.Context, userID, claimID int64) (pendingClaim, error) {
	var (
		c     pendingClaim
		owner int64
		puuid sql.NullString
		st    Status
	)
	season, err := league.CurrentSeasonID(ctx, s.db)
	if err != nil && !errors.Is(err, league.ErrNoSeason) {
		return c, err
	}
	err = s.db.QueryRowContext(ctx, `
		SELECT c.user_id, c.status, c.icon_id, c.icon_expires_at,
		       COALESCE(p.puuid, (SELECT q.puuid FROM riot_id_requests q
		                          WHERE q.player_id = p.id AND q.user_id = c.user_id AND q.status = 'pending')),
		       p.puuid IS NOT NULL AND EXISTS (
		           SELECT 1 FROM roster_entries r JOIN teams t ON t.id = r.team_id
		           WHERE r.player_id = p.id AND r.status = 'approved' AND t.season_id = ?)
		FROM player_claims c JOIN players p ON p.id = c.player_id
		WHERE c.id = ?`, season, claimID).Scan(&owner, &st, &c.iconID, &c.iconExpiresAt, &puuid, &c.links)
	switch {
	case errors.Is(err, sql.ErrNoRows) || err == nil && owner != userID:
		return c, ErrClaimNotFound
	case err != nil:
		return c, err
	case st != StatusPending:
		return c, ErrNotPending
	}
	c.puuid = puuid.String
	return c, nil
}

// claim loads one claim.
func (s *Service) claim(ctx context.Context, id int64) (Claim, error) {
	claims, err := s.claims(ctx, `c.id = ?`, id)
	if err != nil {
		return Claim{}, err
	}
	if len(claims) == 0 {
		return Claim{}, ErrClaimNotFound
	}
	claims[0].User = nil
	return claims[0], nil
}

// claims loads the claims matching where, which may end in ORDER BY, with
// their claimant.
func (s *Service) claims(ctx context.Context, where string, args ...any) ([]Claim, error) {
	season, err := league.CurrentSeasonID(ctx, s.db)
	if err != nil && !errors.Is(err, league.ErrNoSeason) {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.status, c.method, c.icon_id, c.icon_expires_at, c.created_at, c.decided_at, c.proven_at IS NOT NULL,
		       p.id, p.nickname, p.riot_game_name || '#' || p.riot_tag_line, p.puuid IS NOT NULL,
		       t.id, t.tag, t.name, t.color, u.id, u.discord_id, u.name,
		       (SELECT q.riot_game_name || '#' || q.riot_tag_line FROM riot_id_requests q
		        WHERE q.player_id = p.id AND q.user_id = c.user_id AND q.status = 'pending'),
		       (SELECT q.puuid IS NOT NULL FROM riot_id_requests q
		        WHERE q.player_id = p.id AND q.user_id = c.user_id AND q.status = 'pending')
		FROM player_claims c
		JOIN players p ON p.id = c.player_id
		JOIN users u ON u.id = c.user_id
		LEFT JOIN teams t ON t.id = (
			SELECT r.team_id FROM roster_entries r JOIN teams rt ON rt.id = r.team_id
			WHERE r.player_id = p.id AND r.status = 'approved' AND rt.season_id = ?
			ORDER BY r.team_id LIMIT 1)
		WHERE `+where, append([]any{season}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("load claims: %w", err)
	}
	defer rows.Close()
	out := []Claim{}
	for rows.Next() {
		var (
			c                Claim
			method, riotID   sql.NullString
			requested        sql.NullString
			expires, decided sql.NullString
			icon             sql.NullInt64
			hasPUUID         bool
			requestedPUUID   sql.NullBool
			teamID           sql.NullInt64
			tag, name, color sql.NullString
			user             UserRef
		)
		if err := rows.Scan(&c.ID, &c.Status, &method, &icon, &expires, &c.CreatedAt, &decided, &c.Proven,
			&c.Player.ID, &c.Player.Nickname, &riotID, &hasPUUID,
			&teamID, &tag, &name, &color, &user.ID, &user.DiscordID, &user.Name, &requested, &requestedPUUID); err != nil {
			return nil, err
		}
		c.Method, c.DecidedAt, c.Player.RiotID = nullable(method), nullable(decided), nullable(riotID)
		c.RequestedRiotID = nullable(requested)
		c.IconCheck = c.Status == StatusPending && s.riot != nil && (hasPUUID || requestedPUUID.Valid && requestedPUUID.Bool)
		c.IconLinks = c.IconCheck && teamID.Valid && hasPUUID
		if c.Status == StatusPending && icon.Valid {
			c.Icon = &Challenge{IconID: int(icon.Int64), ExpiresAt: expires.String}
		}
		if teamID.Valid {
			c.Team = &TeamRef{ID: teamID.Int64, Tag: tag.String, Name: name.String, Color: color.String}
		}
		c.User = &user
		out = append(out, c)
	}
	return out, rows.Err()
}

// changed returns none when res changed no row.
func changed(res sql.Result, none error) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return none
	}
	return nil
}
