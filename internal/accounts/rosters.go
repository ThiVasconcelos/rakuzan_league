package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Rosters from the panels (docs/league_rules.md, Roles and Player
// registration): an admin adds, removes and edits players; a president
// proposes players and Riot IDs, which wait for an admin, and signs free
// agents, which waits for an admin only while the competition runs.

// Refusals of the roster flows, on top of the ones in accounts.go.
var (
	ErrTeamNotFound    = league.ErrTeamNotFound // league.SeasonTeam's refusal
	ErrNotOnRoster     = errors.New("accounts: player not on the team's roster")
	ErrEntryPending    = errors.New("accounts: roster entry still pending")
	ErrRequestNotFound = errors.New("accounts: Riot ID request not found")
	ErrSigningNotFound = errors.New("accounts: signing not found")
	ErrNotFreeAgent    = league.ErrNotFreeAgent // an admin's team creation refuses the same
	ErrSigningPending  = errors.New("accounts: player already has a pending signing")
)

// RosterPlayer is a player on a team's roster, as the panels show it.
type RosterPlayer struct {
	PlayerRef
	Slug       string           `json:"slug"`       // the player page's readable part
	RiotLinked bool             `json:"riotLinked"` // ingest linked the Riot account
	Position   *league.Position `json:"position"`   // null: not set yet
	President  bool             `json:"president"`
	Status     Status           `json:"status"` // approved, or pending: a president's proposal
	User       *UserRef         `json:"user"`   // the Discord user linked to the player
	// A pending proposal's president and time; null otherwise.
	ProposedBy *UserRef `json:"proposedBy"`
	ProposedAt *string  `json:"proposedAt"`
	// PendingRiotID is the Riot ID a president asked for, waiting for an admin.
	PendingRiotID *string `json:"pendingRiotId"`
	// ImageURL is the card image an admin uploaded (league.PlayerImageURL); null without one.
	ImageURL *string `json:"imageUrl"`
	// Grade is an admin's provisional Nota Rakuzan; null without one.
	Grade *int `json:"grade"`
	// Balance is the tavern balance this season; null before the grant.
	Balance *int64 `json:"balance"`
}

// Roster is a team of the current season with every entry, pending ones
// included.
type Roster struct {
	Team    TeamRef        `json:"team"`
	Players []RosterPlayer `json:"players"`
}

// Proposal is a president's pending roster entry, for the admin queue.
type Proposal struct {
	Team TeamRef `json:"team"`
	RosterPlayer
}

// RiotIDRequest is a president's Riot ID for a player on their roster.
type RiotIDRequest struct {
	ID        int64     `json:"id"`
	Player    PlayerRef `json:"player"` // with the Riot ID on file
	Team      TeamRef   `json:"team"`
	RiotID    string    `json:"riotId"` // the one asked for
	Status    Status    `json:"status"`
	CreatedAt string    `json:"createdAt"`
	DecidedAt *string   `json:"decidedAt"`
	User      *UserRef  `json:"user,omitempty"` // the president, in admin lists only
}

// Signing is a president signing a free agent for their team.
type Signing struct {
	ID        int64     `json:"id"`
	Player    PlayerRef `json:"player"`
	Team      TeamRef   `json:"team"`
	Status    Status    `json:"status"`
	CreatedAt string    `json:"createdAt"`
	DecidedAt *string   `json:"decidedAt"`
	User      *UserRef  `json:"user,omitempty"` // the president, in admin lists only
}

// AddPlayer puts a player on a team of the current season, approved: an
// admin's entry. The known player with the same Riot account is reused,
// nickname kept; otherwise a new player named nickname is created. With
// Riot on, the Riot ID must exist and play on BR.
func (s *Service) AddPlayer(ctx context.Context, adminID, teamID int64, nickname, riotID string, position league.Position) (RosterPlayer, error) {
	p, err := s.addPlayer(ctx, adminID, teamID, nickname, riotID, position, StatusApproved)
	if err == nil {
		s.counts(p.ID)
	}
	return p, err
}

// ProposePlayer is a president's AddPlayer: the entry stays pending until
// an admin approves it, and Riot data is collected only from then on.
func (s *Service) ProposePlayer(ctx context.Context, presidentID, teamID int64, nickname, riotID string, position league.Position) (RosterPlayer, error) {
	return s.addPlayer(ctx, presidentID, teamID, nickname, riotID, position, StatusPending)
}

// addPlayer puts a player on a roster: by Riot ID, resolved on Riot, or by
// nickname alone (the user, 2026-12-06: "adicionar só pelo vulgo") — the
// Riot ID then comes from the president's request or the player's own
// claim (CreateClaim), approved by an admin.
func (s *Service) addPlayer(ctx context.Context, userID, teamID int64, nickname, riotID string, position league.Position, status Status) (RosterPlayer, error) {
	nickname, ok := league.ValidName(nickname, 1, maxNickname)
	if !ok {
		return RosterPlayer{}, ErrInvalidNickname
	}
	var acc riot.Account
	if riotID != "" {
		gameName, tagLine, ok := riot.ParseRiotID(riotID)
		if !ok {
			return RosterPlayer{}, ErrInvalidRiotID
		}
		acc = riot.Account{GameName: gameName, TagLine: tagLine}
	}
	if position != "" && !slices.Contains(league.Positions, position) {
		return RosterPlayer{}, ErrInvalidPosition
	}
	season, err := league.SeasonTeam(ctx, s.db, teamID)
	if err != nil {
		return RosterPlayer{}, err
	}
	if riotID != "" {
		if acc, err = s.Resolve(ctx, userID, acc.GameName, acc.TagLine); err != nil {
			return RosterPlayer{}, err
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RosterPlayer{}, err
	}
	defer tx.Rollback()
	var playerID int64
	if riotID == "" {
		playerID, err = nickOnlyPlayer(ctx, tx, season, nickname)
	} else {
		playerID, err = rosterPlayer(ctx, tx, season, nickname, acc)
	}
	if err != nil {
		return RosterPlayer{}, err
	}
	var proposedBy sql.NullInt64
	var proposedAt sql.NullString
	if status == StatusPending {
		proposedBy, proposedAt = valid(userID), sql.NullString{String: instant(s.now()), Valid: true}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO roster_entries (team_id, player_id, position, status, proposed_by, proposed_at)
		VALUES (?, ?, NULLIF(?, ''), ?, ?, ?)`,
		teamID, playerID, position, status, proposedBy, proposedAt); err != nil {
		return RosterPlayer{}, err
	}
	if err := startersOnce(ctx, tx, teamID); err != nil {
		return RosterPlayer{}, err
	}
	if status == StatusApproved {
		if err := markSigned(ctx, tx, season, playerID); err != nil {
			return RosterPlayer{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return RosterPlayer{}, err
	}
	return s.rosterPlayer(ctx, teamID, playerID)
}

// rosterPlayer returns the player to put on a roster for acc: the known
// player with the same Riot account, its stored Riot ID refreshed when Riot
// resolved one, or a new player named nickname. A player already on a team
// this season, pending or approved, is refused.
func rosterPlayer(ctx context.Context, tx *sql.Tx, season int64, nickname string, acc riot.Account) (int64, error) {
	var (
		id       int64
		rostered bool
	)
	err := tx.QueryRowContext(ctx, `
		SELECT p.id, EXISTS (SELECT 1 FROM roster_entries r JOIN teams t ON t.id = r.team_id
		                     WHERE r.player_id = p.id AND t.season_id = ?1)
		FROM players p
		WHERE `+sameRiotAccount+`
		ORDER BY p.puuid IS NULL
		LIMIT 1`, season, acc.PUUID, acc.GameName, acc.TagLine).Scan(&id, &rostered)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return newPlayer(ctx, tx, nickname, acc)
	case err != nil:
		return 0, err
	case rostered:
		return 0, ErrPlayerRostered
	case acc.PUUID != "":
		return id, storeRiotAccount(ctx, tx, id, acc)
	}
	return id, nil
}

// nickOnlyPlayer returns the player to put on a roster by nickname alone:
// the known player of that nickname (any case), unless on a team this
// season, pending or approved; else a new player with no Riot account.
func nickOnlyPlayer(ctx context.Context, tx *sql.Tx, season int64, nickname string) (int64, error) {
	var (
		id       int64
		rostered bool
	)
	err := tx.QueryRowContext(ctx, `
		SELECT p.id, EXISTS (SELECT 1 FROM roster_entries r JOIN teams t ON t.id = r.team_id
		                     WHERE r.player_id = p.id AND t.season_id = ?)
		FROM players p WHERE p.nickname = ?`, season, nickname).Scan(&id, &rostered)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return newPlayer(ctx, tx, nickname, riot.Account{})
	case err != nil:
		return 0, err
	case rostered:
		return 0, ErrPlayerRostered
	}
	return id, nil
}

// storeRiotAccount writes acc as the player's Riot account; an empty one
// removes it. Without a PUUID (Riot off) the stored one is dropped, so
// ingest resolves the new Riot ID.
func storeRiotAccount(ctx context.Context, tx *sql.Tx, playerID int64, acc riot.Account) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE players SET riot_game_name = NULLIF(?, ''), riot_tag_line = NULLIF(?, ''), puuid = NULLIF(?, '')
		WHERE id = ?`,
		acc.GameName, acc.TagLine, acc.PUUID, playerID); err != nil {
		return fmt.Errorf("store Riot account of player %d: %w", playerID, err)
	}
	return nil
}

// riotAccountTaken reports ErrRiotIDTaken when a player other than playerID
// has acc's Riot account.
func riotAccountTaken(ctx context.Context, q querier, playerID int64, acc riot.Account) error {
	var taken bool
	if err := q.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM players p WHERE p.id <> ?1 AND `+sameRiotAccount+`)`,
		playerID, acc.PUUID, acc.GameName, acc.TagLine).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return ErrRiotIDTaken
	}
	return nil
}

// startersOnce refuses a roster holding a starting position twice.
func startersOnce(ctx context.Context, tx *sql.Tx, teamID int64) error {
	var twice bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM roster_entries
			WHERE team_id = ? AND position IS NOT NULL AND position <> 'substitute'
			GROUP BY position HAVING COUNT(*) > 1)`, teamID).Scan(&twice); err != nil {
		return err
	}
	if twice {
		return ErrDuplicatePosition
	}
	return nil
}

// markSigned takes a player who is now on a team off the free agent board.
func markSigned(ctx context.Context, tx *sql.Tx, season, playerID int64) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE free_agents SET status = 'signed' WHERE season_id = ? AND player_id = ? AND status = 'approved'`,
		season, playerID)
	return err
}

// seasonOrNone is the current season's id, 0 without a season: lists of
// the season are then empty.
func seasonOrNone(ctx context.Context, db *sql.DB) (int64, error) {
	season, err := league.CurrentSeasonID(ctx, db)
	if errors.Is(err, league.ErrNoSeason) {
		return 0, nil
	}
	return season, err
}

// ApproveProposal puts a president's pending player on the team: their Riot
// data collection starts.
func (s *Service) ApproveProposal(ctx context.Context, teamID, playerID int64) error {
	season, err := league.SeasonTeam(ctx, s.db, teamID)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := pendingEntry(ctx, tx, teamID, playerID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE roster_entries SET status = 'approved', proposed_by = NULL, proposed_at = NULL
		WHERE team_id = ? AND player_id = ?`, teamID, playerID); err != nil {
		return err
	}
	if err := markSigned(ctx, tx, season, playerID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.counts(playerID)
	return nil
}

// RejectProposal drops a president's pending player: an admin turning it
// down, or the president withdrawing it. A player with nothing else to
// them — no row of another table (an entry, a registration, a ballot…), no
// user, no collected Riot data, as when the proposal created them — is
// deleted with it, freeing the nickname.
func (s *Service) RejectProposal(ctx context.Context, teamID, playerID int64) error {
	if _, err := league.SeasonTeam(ctx, s.db, teamID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := pendingEntry(ctx, tx, teamID, playerID); err != nil {
		return err
	}
	if err := s.dropEntry(ctx, tx, teamID, playerID); err != nil {
		return err
	}
	// The foreign keys refuse the delete while any table refers to the
	// player: they stay, and the refused statement alone is undone.
	_, err = tx.ExecContext(ctx, `
		DELETE FROM players WHERE id = ? AND user_id IS NULL
		AND (puuid IS NULL OR NOT EXISTS (SELECT 1 FROM rank_snapshots WHERE puuid = players.puuid)
		                   AND NOT EXISTS (SELECT 1 FROM player_matches WHERE puuid = players.puuid))`, playerID)
	if se := (*sqlite.Error)(nil); errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
		err = nil
	}
	if err != nil {
		return fmt.Errorf("drop proposed player %d: %w", playerID, err)
	}
	return tx.Commit()
}

// pendingEntry checks that the player's entry on the team is pending.
func pendingEntry(ctx context.Context, tx *sql.Tx, teamID, playerID int64) error {
	var status Status
	err := tx.QueryRowContext(ctx,
		`SELECT status FROM roster_entries WHERE team_id = ? AND player_id = ?`, teamID, playerID).Scan(&status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotOnRoster
	case err != nil:
		return err
	case status != StatusPending:
		return ErrNotPending
	}
	return nil
}

// RemovePlayer takes a player off a team of the current season. A free
// agent the team signed goes back on the board.
func (s *Service) RemovePlayer(ctx context.Context, teamID, playerID int64) error {
	season, err := league.SeasonTeam(ctx, s.db, teamID)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.dropEntry(ctx, tx, teamID, playerID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE free_agents SET status = 'approved' WHERE season_id = ?1 AND player_id = ?2 AND status = 'signed'
		AND NOT EXISTS (SELECT 1 FROM roster_entries r JOIN teams t ON t.id = r.team_id
		                WHERE r.player_id = ?2 AND t.season_id = ?1)`, season, playerID); err != nil {
		return err
	}
	return tx.Commit()
}

// dropEntry deletes the player's entry on the team and cancels the pending
// Riot ID requests made for them there.
func (s *Service) dropEntry(ctx context.Context, tx *sql.Tx, teamID, playerID int64) error {
	res, err := tx.ExecContext(ctx, `DELETE FROM roster_entries WHERE team_id = ? AND player_id = ?`, teamID, playerID)
	if err != nil {
		return err
	}
	if err := changed(res, ErrNotOnRoster); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE riot_id_requests SET status = 'cancelled', decided_at = ?
		WHERE team_id = ? AND player_id = ? AND status = 'pending'`, instant(s.now()), teamID, playerID)
	return err
}

// SetPositions sets the positions of players on a team of the current
// season, by player id; an empty position unsets it. Each starting
// position may be held once.
func (s *Service) SetPositions(ctx context.Context, teamID int64, positions map[int64]league.Position) error {
	for _, p := range positions {
		if p != "" && !slices.Contains(league.Positions, p) {
			return ErrInvalidPosition
		}
	}
	if _, err := league.SeasonTeam(ctx, s.db, teamID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for playerID, p := range positions {
		res, err := tx.ExecContext(ctx,
			`UPDATE roster_entries SET position = NULLIF(?, '') WHERE team_id = ? AND player_id = ?`, p, teamID, playerID)
		if err != nil {
			return err
		}
		if err := changed(res, ErrNotOnRoster); err != nil {
			return err
		}
	}
	if err := startersOnce(ctx, tx, teamID); err != nil {
		return err
	}
	return tx.Commit()
}

// SetPresident makes the player, approved on the team, its president; 0
// leaves the team without one.
func (s *Service) SetPresident(ctx context.Context, teamID, playerID int64) error {
	if _, err := league.SeasonTeam(ctx, s.db, teamID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if playerID != 0 {
		var status Status
		err := tx.QueryRowContext(ctx,
			`SELECT status FROM roster_entries WHERE team_id = ? AND player_id = ?`, teamID, playerID).Scan(&status)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotOnRoster
		case err != nil:
			return err
		case status != StatusApproved:
			return ErrEntryPending
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE roster_entries SET is_president = 0 WHERE team_id = ?`, teamID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE roster_entries SET is_president = 1 WHERE team_id = ? AND player_id = ?`, teamID, playerID); err != nil {
		return err
	}
	return tx.Commit()
}

// EditPlayer renames a player and sets their Riot ID; an empty riotID
// removes it. A new Riot ID is checked like any other and replaces the
// linked account, so ingest collects the new one.
func (s *Service) EditPlayer(ctx context.Context, adminID, playerID int64, nickname, riotID string) error {
	nickname, ok := league.ValidName(nickname, 1, maxNickname)
	if !ok {
		return ErrInvalidNickname
	}
	var current riot.Account
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(riot_game_name, ''), COALESCE(riot_tag_line, '') FROM players WHERE id = ?`, playerID,
	).Scan(&current.GameName, &current.TagLine)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPlayerNotFound
	}
	if err != nil {
		return err
	}
	var acc riot.Account // empty: no Riot ID
	if riotID != "" {
		gameName, tagLine, ok := riot.ParseRiotID(riotID)
		if !ok {
			return ErrInvalidRiotID
		}
		acc = riot.Account{GameName: gameName, TagLine: tagLine}
	}
	newAccount := riot.IDKey(acc.GameName+"#"+acc.TagLine) != riot.IDKey(current.GameName+"#"+current.TagLine)
	if newAccount && riotID != "" {
		if acc, err = s.Resolve(ctx, adminID, acc.GameName, acc.TagLine); err != nil {
			return err
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var taken bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM players WHERE nickname = ? AND id <> ?)`, nickname, playerID).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return ErrNicknameTaken
	}
	if _, err := tx.ExecContext(ctx, `UPDATE players SET nickname = ? WHERE id = ?`, nickname, playerID); err != nil {
		return err
	}
	if newAccount {
		if riotID != "" {
			if err := riotAccountTaken(ctx, tx, playerID, acc); err != nil {
				return err
			}
		}
		if err := storeRiotAccount(ctx, tx, playerID, acc); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if newAccount && riotID != "" {
		s.counts(playerID)
	}
	return nil
}

// RequestRiotID records a president's Riot ID for a player on their roster,
// pending an admin; it replaces the player's earlier pending request.
func (s *Service) RequestRiotID(ctx context.Context, presidentID, teamID, playerID int64, riotID string) (RiotIDRequest, error) {
	gameName, tagLine, ok := riot.ParseRiotID(riotID)
	if !ok {
		return RiotIDRequest{}, ErrInvalidRiotID
	}
	if _, err := league.SeasonTeam(ctx, s.db, teamID); err != nil {
		return RiotIDRequest{}, err
	}
	var onRoster bool
	if err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM roster_entries WHERE team_id = ? AND player_id = ?)`,
		teamID, playerID).Scan(&onRoster); err != nil {
		return RiotIDRequest{}, err
	}
	if !onRoster {
		return RiotIDRequest{}, ErrNotOnRoster
	}
	acc, err := s.Resolve(ctx, presidentID, gameName, tagLine)
	if err != nil {
		return RiotIDRequest{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RiotIDRequest{}, err
	}
	defer tx.Rollback()
	if err := riotAccountTaken(ctx, tx, playerID, acc); err != nil {
		return RiotIDRequest{}, err
	}
	now := instant(s.now())
	if _, err := tx.ExecContext(ctx, `
		UPDATE riot_id_requests SET status = 'cancelled', decided_at = ?, decided_by = ?
		WHERE player_id = ? AND status = 'pending'`, now, presidentID, playerID); err != nil {
		return RiotIDRequest{}, err
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO riot_id_requests (player_id, team_id, user_id, riot_game_name, riot_tag_line, puuid, created_at)
		VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?) RETURNING id`,
		playerID, teamID, presidentID, acc.GameName, acc.TagLine, acc.PUUID, now).Scan(&id); err != nil {
		return RiotIDRequest{}, err
	}
	if err := tx.Commit(); err != nil {
		return RiotIDRequest{}, err
	}
	requests, err := s.riotIDRequests(ctx, `q.id = ?`, id)
	if err != nil {
		return RiotIDRequest{}, err
	}
	requests[0].User = nil
	return requests[0], nil
}

// ApproveRiotID writes a pending request's Riot ID on the player: data
// collection starts on the new account, and the player can claim it.
func (s *Service) ApproveRiotID(ctx context.Context, adminID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var (
		playerID int64
		acc      riot.Account
		puuid    sql.NullString
		status   Status
	)
	err = tx.QueryRowContext(ctx, `
		SELECT player_id, riot_game_name, riot_tag_line, puuid, status FROM riot_id_requests WHERE id = ?`, id,
	).Scan(&playerID, &acc.GameName, &acc.TagLine, &puuid, &status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrRequestNotFound
	case err != nil:
		return err
	case status != StatusPending:
		return ErrNotPending
	}
	acc.PUUID = puuid.String
	if err := riotAccountTaken(ctx, tx, playerID, acc); err != nil {
		return err
	}
	if err := storeRiotAccount(ctx, tx, playerID, acc); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE riot_id_requests SET status = 'approved', decided_at = ?, decided_by = ? WHERE id = ?`,
		instant(s.now()), adminID, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.counts(playerID)
	return nil
}

// RejectRiotID turns a pending Riot ID request down.
func (s *Service) RejectRiotID(ctx context.Context, adminID, id int64) error {
	return s.decide(ctx, "riot_id_requests", id, StatusRejected, valid(adminID), ErrRequestNotFound)
}

// PendingRiotIDs returns the current season's pending Riot ID requests,
// oldest first, with their president.
func (s *Service) PendingRiotIDs(ctx context.Context) ([]RiotIDRequest, error) {
	return s.riotIDRequests(ctx, `q.status = 'pending' ORDER BY q.id`)
}

func (s *Service) riotIDRequests(ctx context.Context, where string, args ...any) ([]RiotIDRequest, error) {
	season, err := seasonOrNone(ctx, s.db)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT q.id, q.riot_game_name || '#' || q.riot_tag_line, q.status, q.created_at, q.decided_at,
		       p.id, p.nickname, p.riot_game_name || '#' || p.riot_tag_line,
		       t.id, t.tag, t.name, t.color, u.id, u.discord_id, u.name
		FROM riot_id_requests q
		JOIN players p ON p.id = q.player_id
		JOIN teams t ON t.id = q.team_id
		JOIN users u ON u.id = q.user_id
		WHERE t.season_id = ? AND `+where, append([]any{season}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("load Riot ID requests: %w", err)
	}
	defer rows.Close()
	out := []RiotIDRequest{}
	for rows.Next() {
		var (
			q               RiotIDRequest
			decided, onFile sql.NullString
			user            UserRef
		)
		if err := rows.Scan(&q.ID, &q.RiotID, &q.Status, &q.CreatedAt, &decided,
			&q.Player.ID, &q.Player.Nickname, &onFile,
			&q.Team.ID, &q.Team.Tag, &q.Team.Name, &q.Team.Color, &user.ID, &user.DiscordID, &user.Name); err != nil {
			return nil, err
		}
		q.DecidedAt, q.Player.RiotID, q.User = nullable(decided), nullable(onFile), &user
		out = append(out, q)
	}
	return out, rows.Err()
}

// SignFreeAgent signs a player on the free agent board for the president's
// team. While the competition runs (league.Season.CompetitionRunning) the
// signing waits for an admin; otherwise it is final at once.
func (s *Service) SignFreeAgent(ctx context.Context, presidentID, teamID, playerID int64) (Signing, error) {
	season, err := league.LoadCurrentSeason(ctx, s.db)
	if errors.Is(err, league.ErrNoSeason) {
		return Signing{}, ErrTeamNotFound
	}
	if err != nil {
		return Signing{}, err
	}
	if _, err := league.SeasonTeam(ctx, s.db, teamID); err != nil {
		return Signing{}, err
	}
	now := s.now()
	status := StatusApproved
	if season.CompetitionRunning(now) {
		status = StatusPending
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Signing{}, err
	}
	defer tx.Rollback()
	if err := signable(ctx, tx, season.ID, playerID); err != nil {
		return Signing{}, err
	}
	var decided sql.NullString
	if status == StatusApproved {
		decided = sql.NullString{String: instant(now), Valid: true}
		if err := sign(ctx, tx, season.ID, teamID, playerID); err != nil {
			return Signing{}, err
		}
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO signings (season_id, player_id, team_id, user_id, status, created_at, decided_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		season.ID, playerID, teamID, presidentID, status, instant(now), decided).Scan(&id); err != nil {
		return Signing{}, err
	}
	if err := tx.Commit(); err != nil {
		return Signing{}, err
	}
	signings, err := s.signings(ctx, `g.id = ?`, id)
	if err != nil {
		return Signing{}, err
	}
	signings[0].User = nil
	return signings[0], nil
}

// signable checks that the player is on the free agent board, on no team
// and not already being signed.
func signable(ctx context.Context, tx *sql.Tx, season, playerID int64) error {
	var onBoard, rostered, pending bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM free_agents WHERE season_id = ?1 AND player_id = ?2 AND status = 'approved'),
		       EXISTS (SELECT 1 FROM roster_entries r JOIN teams t ON t.id = r.team_id
		               WHERE r.player_id = ?2 AND t.season_id = ?1),
		       EXISTS (SELECT 1 FROM signings WHERE season_id = ?1 AND player_id = ?2 AND status = 'pending')`,
		season, playerID).Scan(&onBoard, &rostered, &pending); err != nil {
		return err
	}
	switch {
	case rostered:
		return ErrPlayerRostered
	case pending:
		return ErrSigningPending
	case !onBoard:
		return ErrNotFreeAgent
	}
	return nil
}

// sign puts a signed free agent on the team, approved, position to be set.
func sign(ctx context.Context, tx *sql.Tx, season, teamID, playerID int64) error {
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO roster_entries (team_id, player_id, status) VALUES (?, ?, 'approved')`, teamID, playerID); err != nil {
		return err
	}
	return markSigned(ctx, tx, season, playerID)
}

// ApproveSigning puts a pending signing's free agent on the team.
func (s *Service) ApproveSigning(ctx context.Context, adminID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var (
		season, teamID, playerID int64
		status                   Status
	)
	err = tx.QueryRowContext(ctx,
		`SELECT season_id, team_id, player_id, status FROM signings WHERE id = ?`, id,
	).Scan(&season, &teamID, &playerID, &status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrSigningNotFound
	case err != nil:
		return err
	case status != StatusPending:
		return ErrNotPending
	}
	// The pending signing itself is no obstacle; the board and rosters may
	// have changed since.
	if _, err := tx.ExecContext(ctx, `
		UPDATE signings SET status = 'approved', decided_at = ?, decided_by = ? WHERE id = ?`,
		instant(s.now()), adminID, id); err != nil {
		return err
	}
	if err := signable(ctx, tx, season, playerID); err != nil {
		return err
	}
	if err := sign(ctx, tx, season, teamID, playerID); err != nil {
		return err
	}
	return tx.Commit()
}

// RejectSigning turns a pending signing down.
func (s *Service) RejectSigning(ctx context.Context, adminID, id int64) error {
	return s.decide(ctx, "signings", id, StatusRejected, valid(adminID), ErrSigningNotFound)
}

// CancelSigning withdraws a pending signing of the president's team.
func (s *Service) CancelSigning(ctx context.Context, presidentID, teamID, id int64) error {
	var owner int64
	err := s.db.QueryRowContext(ctx, `SELECT team_id FROM signings WHERE id = ?`, id).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) || err == nil && owner != teamID {
		return ErrSigningNotFound
	}
	if err != nil {
		return err
	}
	return s.decide(ctx, "signings", id, StatusCancelled, valid(presidentID), ErrSigningNotFound)
}

// PendingSignings returns the current season's pending signings, oldest
// first, with their president.
func (s *Service) PendingSignings(ctx context.Context) ([]Signing, error) {
	return s.signings(ctx, `g.status = 'pending' ORDER BY g.id`)
}

// TeamSignings returns a team's signings this season, newest first.
func (s *Service) TeamSignings(ctx context.Context, teamID int64) ([]Signing, error) {
	signings, err := s.signings(ctx, `g.team_id = ? ORDER BY g.id DESC`, teamID)
	for i := range signings {
		signings[i].User = nil
	}
	return signings, err
}

func (s *Service) signings(ctx context.Context, where string, args ...any) ([]Signing, error) {
	season, err := seasonOrNone(ctx, s.db)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT g.id, g.status, g.created_at, g.decided_at,
		       p.id, p.nickname, p.riot_game_name || '#' || p.riot_tag_line,
		       t.id, t.tag, t.name, t.color, u.id, u.discord_id, u.name
		FROM signings g
		JOIN players p ON p.id = g.player_id
		JOIN teams t ON t.id = g.team_id
		JOIN users u ON u.id = g.user_id
		WHERE g.season_id = ? AND `+where, append([]any{season}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("load signings: %w", err)
	}
	defer rows.Close()
	out := []Signing{}
	for rows.Next() {
		var (
			g               Signing
			decided, riotID sql.NullString
			user            UserRef
		)
		if err := rows.Scan(&g.ID, &g.Status, &g.CreatedAt, &decided,
			&g.Player.ID, &g.Player.Nickname, &riotID,
			&g.Team.ID, &g.Team.Tag, &g.Team.Name, &g.Team.Color, &user.ID, &user.DiscordID, &user.Name); err != nil {
			return nil, err
		}
		g.DecidedAt, g.Player.RiotID, g.User = nullable(decided), nullable(riotID), &user
		out = append(out, g)
	}
	return out, rows.Err()
}

// Rosters returns every team of the current season with all its entries,
// in team order, each roster by nickname.
func (s *Service) Rosters(ctx context.Context) ([]Roster, error) {
	rows, err := s.rosterRows(ctx, `1 ORDER BY t.id, p.nickname COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	out := []Roster{}
	for _, r := range rows {
		if len(out) == 0 || out[len(out)-1].Team.ID != r.Team.ID {
			out = append(out, Roster{Team: r.Team, Players: []RosterPlayer{}})
		}
		if r.ID != 0 {
			last := &out[len(out)-1]
			last.Players = append(last.Players, r.RosterPlayer)
		}
	}
	return out, nil
}

// TeamRoster returns one team of the current season with all its entries.
func (s *Service) TeamRoster(ctx context.Context, teamID int64) (Roster, error) {
	rows, err := s.rosterRows(ctx, `t.id = ? ORDER BY p.nickname COLLATE NOCASE`, teamID)
	if err != nil {
		return Roster{}, err
	}
	if len(rows) == 0 {
		return Roster{}, ErrTeamNotFound
	}
	roster := Roster{Team: rows[0].Team, Players: []RosterPlayer{}}
	for _, r := range rows {
		if r.ID != 0 {
			roster.Players = append(roster.Players, r.RosterPlayer)
		}
	}
	return roster, nil
}

// PendingProposals returns the presidents' pending players, oldest first.
func (s *Service) PendingProposals(ctx context.Context) ([]Proposal, error) {
	return s.rosterRows(ctx, `r.status = 'pending' ORDER BY r.proposed_at, t.id`)
}

// rosterPlayer loads one player's entry on a team.
func (s *Service) rosterPlayer(ctx context.Context, teamID, playerID int64) (RosterPlayer, error) {
	rows, err := s.rosterRows(ctx, `t.id = ? AND p.id = ?`, teamID, playerID)
	if err != nil {
		return RosterPlayer{}, err
	}
	if len(rows) == 0 || rows[0].ID == 0 {
		return RosterPlayer{}, ErrNotOnRoster
	}
	return rows[0].RosterPlayer, nil
}

// rosterRows loads the current season's teams joined with their entries,
// matching where, which may end in ORDER BY; a team without entries gives
// one row with player id 0.
func (s *Service) rosterRows(ctx context.Context, where string, args ...any) ([]Proposal, error) {
	season, err := seasonOrNone(ctx, s.db)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.tag, t.name, t.color,
		       p.id, p.nickname, p.riot_game_name || '#' || p.riot_tag_line, p.puuid IS NOT NULL,
		       r.position, r.is_president, r.status, r.proposed_at,
		       u.id, u.discord_id, u.name, pb.id, pb.discord_id, pb.name,
		       (SELECT q.riot_game_name || '#' || q.riot_tag_line FROM riot_id_requests q
		        WHERE q.player_id = p.id AND q.status = 'pending'),
		       (SELECT i.version FROM player_images i WHERE i.player_id = p.id),
		       (SELECT g.grade FROM player_grades g WHERE g.player_id = p.id),
		       (SELECT SUM(l.amount) FROM ledger l WHERE l.player_id = p.id AND l.season_id = t.season_id)
		FROM teams t
		LEFT JOIN roster_entries r ON r.team_id = t.id
		LEFT JOIN players p ON p.id = r.player_id
		LEFT JOIN users u ON u.id = p.user_id
		LEFT JOIN users pb ON pb.id = r.proposed_by
		WHERE t.season_id = ? AND `+where, append([]any{season}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("load rosters: %w", err)
	}
	defer rows.Close()
	out := []Proposal{}
	for rows.Next() {
		var (
			r                                  Proposal
			playerID                           sql.NullInt64
			nickname, riotID, position, status sql.NullString
			proposedAt, pendingRiotID          sql.NullString
			imageVersion                       sql.NullString
			grade, balance                     sql.NullInt64
			riotLinked, president              sql.NullBool
			userID, proposerID                 sql.NullInt64
			discordID, userName                sql.NullString
			proposerDiscordID, proposerName    sql.NullString
		)
		if err := rows.Scan(&r.Team.ID, &r.Team.Tag, &r.Team.Name, &r.Team.Color,
			&playerID, &nickname, &riotID, &riotLinked, &position, &president, &status, &proposedAt,
			&userID, &discordID, &userName, &proposerID, &proposerDiscordID, &proposerName,
			&pendingRiotID, &imageVersion, &grade, &balance); err != nil {
			return nil, err
		}
		if playerID.Valid {
			r.ID, r.Nickname, r.RiotID = playerID.Int64, nickname.String, nullable(riotID)
			r.Slug = league.Slug(nickname.String)
			r.RiotLinked, r.President, r.Status = riotLinked.Bool, president.Bool, Status(status.String)
			r.ProposedAt, r.PendingRiotID = nullable(proposedAt), nullable(pendingRiotID)
			r.ImageURL = league.PlayerImageURL(playerID.Int64, imageVersion.String)
			if grade.Valid {
				g := int(grade.Int64)
				r.Grade = &g
			}
			if balance.Valid {
				b := balance.Int64
				r.Balance = &b
			}
			if position.Valid {
				pos := league.Position(position.String)
				r.Position = &pos
			}
			if userID.Valid {
				r.User = &UserRef{ID: userID.Int64, DiscordID: discordID.String, Name: userName.String}
			}
			if proposerID.Valid {
				r.ProposedBy = &UserRef{ID: proposerID.Int64, DiscordID: proposerDiscordID.String, Name: proposerName.String}
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
