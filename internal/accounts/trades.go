package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// The president panel's requests an admin decides (docs/league_rules.md,
// Panels; the user, 2026-12-06: "o presidente precisa solicitar ao admin
// para ser aprovado e quando aceita a oferta o admin precisa aprovar tb a
// transação"): a release, a president asking to drop a player from their
// own roster, and a trade, one president offering a player of theirs for a
// player of another team — the other president accepts or declines, and an
// accepted trade waits for the admin.

var (
	ErrReleaseNotFound  = errors.New("accounts: release request not found")
	ErrTradeNotFound    = errors.New("accounts: trade not found")
	ErrReleasePending   = errors.New("accounts: a release of the player is already pending")
	ErrTradePending     = errors.New("accounts: the player is already in a pending trade")
	ErrPresidentEntry   = errors.New("accounts: the president's own entry cannot be released or traded")
	ErrSameTeam         = errors.New("accounts: a trade needs two teams")
	ErrInvalidKrakens   = errors.New("accounts: a trade's Krakens are 0 to MaxTradeKrakens")
	ErrNotEnoughKrakens = errors.New("accounts: the president's wallet cannot cover the Krakens")
	ErrNoPresident      = errors.New("accounts: the team has no president")
)

// Release is a president's request to drop a player from their roster.
type Release struct {
	ID        int64     `json:"id"`
	Player    PlayerRef `json:"player"`
	Team      TeamRef   `json:"team"`
	Status    Status    `json:"status"`
	CreatedAt string    `json:"createdAt"`
	DecidedAt *string   `json:"decidedAt"`
	User      *UserRef  `json:"user,omitempty"` // the president, in admin lists only
}

// Trade is one president's offer to another: Offered (From's player) for
// Wanted (To's).
type Trade struct {
	ID         int64     `json:"id"`
	From       TeamRef   `json:"from"`
	To         TeamRef   `json:"to"`
	Offered    PlayerRef `json:"offered"`
	Wanted     PlayerRef `json:"wanted"`
	Status     Status    `json:"status"`  // pending (the other president), accepted (the admin), declined, cancelled, approved, rejected
	Krakens    int64     `json:"krakens"` // the offering president's Krakens on top of the player; 0: none
	CreatedAt  string    `json:"createdAt"`
	AnsweredAt *string   `json:"answeredAt"`
	DecidedAt  *string   `json:"decidedAt"`
	User       *UserRef  `json:"user,omitempty"` // the offering president, in admin lists only
}

// rosterEntry says whether the player has an approved entry on the team and
// whether it is the president's.
func rosterEntry(ctx context.Context, q querier, teamID, playerID int64) (president bool, err error) {
	err = q.QueryRowContext(ctx, `
		SELECT is_president FROM roster_entries WHERE team_id = ? AND player_id = ? AND status = 'approved'`,
		teamID, playerID).Scan(&president)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotOnRoster
	}
	return president, err
}

// tradeable checks that the player can leave the team: an approved entry,
// not the president's, no pending release and no open trade.
func tradeable(ctx context.Context, q querier, season, teamID, playerID int64) error {
	president, err := rosterEntry(ctx, q, teamID, playerID)
	if err != nil {
		return err
	}
	if president {
		return ErrPresidentEntry
	}
	var release, trade bool
	if err := q.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM roster_releases WHERE team_id = ?1 AND player_id = ?2 AND status = 'pending'),
		       EXISTS (SELECT 1 FROM trades WHERE season_id = ?3 AND status IN ('pending', 'accepted')
		               AND (offered_player_id = ?2 OR wanted_player_id = ?2))`,
		teamID, playerID, season).Scan(&release, &trade); err != nil {
		return err
	}
	switch {
	case release:
		return ErrReleasePending
	case trade:
		return ErrTradePending
	}
	return nil
}

// RequestRelease records the president's request to drop a player from
// the team, pending an admin.
func (s *Service) RequestRelease(ctx context.Context, presidentID, teamID, playerID int64) (Release, error) {
	season, err := league.SeasonTeam(ctx, s.db, teamID)
	if err != nil {
		return Release{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Release{}, err
	}
	defer tx.Rollback()
	if err := tradeable(ctx, tx, season, teamID, playerID); err != nil {
		return Release{}, err
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO roster_releases (season_id, team_id, player_id, user_id, created_at)
		VALUES (?, ?, ?, ?, ?) RETURNING id`, season, teamID, playerID, presidentID, instant(s.now())).Scan(&id); err != nil {
		return Release{}, err
	}
	if err := tx.Commit(); err != nil {
		return Release{}, err
	}
	releases, err := s.releases(ctx, `l.id = ?`, id)
	if err != nil {
		return Release{}, err
	}
	releases[0].User = nil
	return releases[0], nil
}

// CancelRelease withdraws a pending release of the president's team.
func (s *Service) CancelRelease(ctx context.Context, presidentID, teamID, id int64) error {
	var owner int64
	err := s.db.QueryRowContext(ctx, `SELECT team_id FROM roster_releases WHERE id = ?`, id).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) || err == nil && owner != teamID {
		return ErrReleaseNotFound
	}
	if err != nil {
		return err
	}
	return s.decide(ctx, "roster_releases", id, StatusCancelled, valid(presidentID), ErrReleaseNotFound)
}

// ApproveRelease drops the player from the team, as an admin's removal
// does (RemovePlayer): a signed free agent goes back on the board.
func (s *Service) ApproveRelease(ctx context.Context, adminID, id int64) error {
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
		`SELECT season_id, team_id, player_id, status FROM roster_releases WHERE id = ?`, id,
	).Scan(&season, &teamID, &playerID, &status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrReleaseNotFound
	case err != nil:
		return err
	case status != StatusPending:
		return ErrNotPending
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE roster_releases SET status = 'approved', decided_at = ?, decided_by = ? WHERE id = ?`,
		instant(s.now()), adminID, id); err != nil {
		return err
	}
	if err := s.dropEntry(ctx, tx, teamID, playerID); err != nil {
		return err
	}
	if err := backOnBoard(ctx, tx, season, playerID); err != nil {
		return err
	}
	return tx.Commit()
}

// backOnBoard puts a signed free agent who left every team back on the board.
func backOnBoard(ctx context.Context, tx *sql.Tx, season, playerID int64) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE free_agents SET status = 'approved' WHERE season_id = ?1 AND player_id = ?2 AND status = 'signed'
		AND NOT EXISTS (SELECT 1 FROM roster_entries r JOIN teams t ON t.id = r.team_id
		                WHERE r.player_id = ?2 AND t.season_id = ?1)`, season, playerID)
	return err
}

// RejectRelease turns a pending release down.
func (s *Service) RejectRelease(ctx context.Context, adminID, id int64) error {
	return s.decide(ctx, "roster_releases", id, StatusRejected, valid(adminID), ErrReleaseNotFound)
}

// PendingReleases returns the current season's pending releases, oldest
// first, with their president.
func (s *Service) PendingReleases(ctx context.Context) ([]Release, error) {
	return s.releases(ctx, `l.status = 'pending' ORDER BY l.id`)
}

// TeamReleases returns a team's releases this season, newest first.
func (s *Service) TeamReleases(ctx context.Context, teamID int64) ([]Release, error) {
	releases, err := s.releases(ctx, `l.team_id = ? ORDER BY l.id DESC`, teamID)
	for i := range releases {
		releases[i].User = nil
	}
	return releases, err
}

func (s *Service) releases(ctx context.Context, where string, args ...any) ([]Release, error) {
	season, err := seasonOrNone(ctx, s.db)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.id, l.status, l.created_at, l.decided_at,
		       p.id, p.nickname, p.riot_game_name || '#' || p.riot_tag_line,
		       t.id, t.tag, t.name, t.color, u.id, u.discord_id, u.name
		FROM roster_releases l
		JOIN players p ON p.id = l.player_id
		JOIN teams t ON t.id = l.team_id
		JOIN users u ON u.id = l.user_id
		WHERE l.season_id = ? AND `+where, append([]any{season}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("load releases: %w", err)
	}
	defer rows.Close()
	out := []Release{}
	for rows.Next() {
		var (
			l               Release
			decided, riotID sql.NullString
			user            UserRef
		)
		if err := rows.Scan(&l.ID, &l.Status, &l.CreatedAt, &decided,
			&l.Player.ID, &l.Player.Nickname, &riotID,
			&l.Team.ID, &l.Team.Tag, &l.Team.Name, &l.Team.Color, &user.ID, &user.DiscordID, &user.Name); err != nil {
			return nil, err
		}
		l.Player.RiotID, l.DecidedAt = nullable(riotID), nullable(decided)
		l.User = &user
		out = append(out, l)
	}
	return out, rows.Err()
}

// OfferTrade records the president's offer: their player (offered) for a
// player of another team of the season (wanted), pending that team's
// president — with krakens from the president's own wallet on top, held
// now (the user, 2026-12-09), paid when an admin approves, given back
// otherwise (settleKrakens).
func (s *Service) OfferTrade(ctx context.Context, presidentID, teamID, offeredID, toTeamID, wantedID, krakens int64) (Trade, error) {
	if teamID == toTeamID {
		return Trade{}, ErrSameTeam
	}
	if krakens < 0 || krakens > MaxTradeKrakens {
		return Trade{}, ErrInvalidKrakens
	}
	season, err := league.SeasonTeam(ctx, s.db, teamID)
	if err != nil {
		return Trade{}, err
	}
	if other, err := league.SeasonTeam(ctx, s.db, toTeamID); err != nil || other != season {
		if err == nil {
			err = league.ErrTeamNotFound
		}
		return Trade{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Trade{}, err
	}
	defer tx.Rollback()
	if err := tradeable(ctx, tx, season, teamID, offeredID); err != nil {
		return Trade{}, err
	}
	if err := tradeable(ctx, tx, season, toTeamID, wantedID); err != nil {
		return Trade{}, err
	}
	// The Krakens come from the offering president's wallet, held now so the
	// trade can never bounce later.
	var payer sql.NullInt64
	if krakens > 0 {
		id, err := presidentPlayer(ctx, tx, teamID)
		if err != nil {
			return Trade{}, err
		}
		var balance int64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id = ? AND season_id = ?`,
			id, season).Scan(&balance); err != nil {
			return Trade{}, err
		}
		if balance < krakens {
			return Trade{}, ErrNotEnoughKrakens
		}
		if err := tradeLedger(ctx, tx, id, season, -krakens, s.now()); err != nil {
			return Trade{}, err
		}
		payer = sql.NullInt64{Int64: id, Valid: true}
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO trades (season_id, from_team_id, to_team_id, offered_player_id, wanted_player_id, user_id, created_at, krakens, payer_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		season, teamID, toTeamID, offeredID, wantedID, presidentID, instant(s.now()), krakens, payer).Scan(&id); err != nil {
		return Trade{}, err
	}
	if err := tx.Commit(); err != nil {
		return Trade{}, err
	}
	trades, err := s.trades(ctx, `d.id = ?`, id)
	if err != nil {
		return Trade{}, err
	}
	trades[0].User = nil
	return trades[0], nil
}

// AnswerTrade is the other president's answer to a pending offer made to
// their team: accepted (now pending the admin) or declined.
func (s *Service) AnswerTrade(ctx context.Context, presidentID, teamID, id int64, accept bool) error {
	var (
		to     int64
		status Status
	)
	err := s.db.QueryRowContext(ctx, `SELECT to_team_id, status FROM trades WHERE id = ?`, id).Scan(&to, &status)
	switch {
	case errors.Is(err, sql.ErrNoRows) || err == nil && to != teamID:
		return ErrTradeNotFound
	case err != nil:
		return err
	case status != StatusPending:
		return ErrNotPending
	}
	answer := StatusDeclined
	if accept {
		answer = StatusAccepted
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE trades SET status = ?, answered_at = ?, answered_by = ? WHERE id = ? AND status = 'pending'`,
		answer, instant(s.now()), presidentID, id)
	if err != nil {
		return err
	}
	if err := changed(res, ErrNotPending); err != nil {
		return err
	}
	if !accept {
		if err := s.settleKrakens(ctx, tx, id, false); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CancelTrade withdraws the offering team's trade while the admin has not
// decided it: pending or accepted.
func (s *Service) CancelTrade(ctx context.Context, presidentID, teamID, id int64) error {
	var (
		from   int64
		status Status
	)
	err := s.db.QueryRowContext(ctx, `SELECT from_team_id, status FROM trades WHERE id = ?`, id).Scan(&from, &status)
	switch {
	case errors.Is(err, sql.ErrNoRows) || err == nil && from != teamID:
		return ErrTradeNotFound
	case err != nil:
		return err
	case status != StatusPending && status != StatusAccepted:
		return ErrNotPending
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE trades SET status = 'cancelled', decided_at = ?, decided_by = ? WHERE id = ? AND status IN ('pending', 'accepted')`,
		instant(s.now()), presidentID, id)
	if err != nil {
		return err
	}
	if err := changed(res, ErrNotPending); err != nil {
		return err
	}
	if err := s.settleKrakens(ctx, tx, id, false); err != nil {
		return err
	}
	return tx.Commit()
}

// ApproveTrade swaps the two players, decided by an admin, once the other
// president accepted: each leaves their team (pending Riot ID requests
// there are cancelled) and joins the other, approved, keeping their
// position where it is free on the new team, else with none.
func (s *Service) ApproveTrade(ctx context.Context, adminID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var (
		season, from, to, offered, wanted int64
		status                            Status
	)
	err = tx.QueryRowContext(ctx, `
		SELECT season_id, from_team_id, to_team_id, offered_player_id, wanted_player_id, status FROM trades WHERE id = ?`, id,
	).Scan(&season, &from, &to, &offered, &wanted, &status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrTradeNotFound
	case err != nil:
		return err
	case status != StatusAccepted:
		return ErrNotPending
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE trades SET status = 'approved', decided_at = ?, decided_by = ? WHERE id = ?`,
		instant(s.now()), adminID, id); err != nil {
		return err
	}
	// Both still there, neither the president: the rosters may have changed.
	for _, side := range []struct{ team, player int64 }{{from, offered}, {to, wanted}} {
		president, err := rosterEntry(ctx, tx, side.team, side.player)
		if err != nil {
			return err
		}
		if president {
			return ErrPresidentEntry
		}
	}
	positions := map[int64]sql.NullString{}
	for _, side := range []struct{ team, player int64 }{{from, offered}, {to, wanted}} {
		var position sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT position FROM roster_entries WHERE team_id = ? AND player_id = ?`,
			side.team, side.player).Scan(&position); err != nil {
			return err
		}
		positions[side.player] = position
		if err := s.dropEntry(ctx, tx, side.team, side.player); err != nil {
			return err
		}
	}
	for _, move := range []struct{ team, player int64 }{{to, offered}, {from, wanted}} {
		position := positions[move.player]
		if position.Valid && position.String != string(league.Substitute) {
			var held bool
			if err := tx.QueryRowContext(ctx, `
				SELECT EXISTS (SELECT 1 FROM roster_entries WHERE team_id = ? AND position = ? AND status = 'approved')`,
				move.team, position.String).Scan(&held); err != nil {
				return err
			}
			if held {
				position = sql.NullString{}
			}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO roster_entries (team_id, player_id, status, position) VALUES (?, ?, 'approved', ?)`,
			move.team, move.player, position); err != nil {
			return err
		}
	}
	if err := s.settleKrakens(ctx, tx, id, true); err != nil {
		return err
	}
	return tx.Commit()
}

// RejectTrade turns an accepted trade down, decided by an admin; its
// Krakens go back to the offering president.
func (s *Service) RejectTrade(ctx context.Context, adminID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE trades SET status = 'rejected', decided_at = ?, decided_by = ? WHERE id = ? AND status = 'accepted'`,
		instant(s.now()), adminID, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		if err := s.settleKrakens(ctx, tx, id, false); err != nil {
			return err
		}
		return tx.Commit()
	}
	var exists bool // in the transaction: the pool's one connection is its
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM trades WHERE id = ?)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrTradeNotFound
	}
	return ErrNotPending
}

// PendingTrades returns the current season's trades waiting for the admin
// (accepted by the other president), oldest first, with their offering
// president.
func (s *Service) PendingTrades(ctx context.Context) ([]Trade, error) {
	return s.trades(ctx, `d.status = 'accepted' ORDER BY d.id`)
}

// TeamTrades returns the trades a team offered or received this season,
// newest first.
func (s *Service) TeamTrades(ctx context.Context, teamID int64) ([]Trade, error) {
	// ?2: the helper's own first argument is the season (?1 matched the
	// team against the season's id, so only team 1 saw its trades — the
	// user, 2026-12-09: "no painel do presidente não mostra ofertas").
	trades, err := s.trades(ctx, `(d.from_team_id = ?2 OR d.to_team_id = ?2) ORDER BY d.id DESC`, teamID)
	for i := range trades {
		trades[i].User = nil
	}
	return trades, err
}

// trades loads the season's trades matching where; the season is the
// query's first argument, so where numbers its own from ?2.
func (s *Service) trades(ctx context.Context, where string, args ...any) ([]Trade, error) {
	season, err := seasonOrNone(ctx, s.db)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.status, d.created_at, d.answered_at, d.decided_at, d.krakens,
		       f.id, f.tag, f.name, f.color, t.id, t.tag, t.name, t.color,
		       o.id, o.nickname, o.riot_game_name || '#' || o.riot_tag_line,
		       w.id, w.nickname, w.riot_game_name || '#' || w.riot_tag_line,
		       u.id, u.discord_id, u.name
		FROM trades d
		JOIN teams f ON f.id = d.from_team_id
		JOIN teams t ON t.id = d.to_team_id
		JOIN players o ON o.id = d.offered_player_id
		JOIN players w ON w.id = d.wanted_player_id
		JOIN users u ON u.id = d.user_id
		WHERE d.season_id = ? AND `+where, append([]any{season}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("load trades: %w", err)
	}
	defer rows.Close()
	out := []Trade{}
	for rows.Next() {
		var (
			d                           Trade
			answered, decided           sql.NullString
			offeredRiotID, wantedRiotID sql.NullString
			user                        UserRef
		)
		if err := rows.Scan(&d.ID, &d.Status, &d.CreatedAt, &answered, &decided, &d.Krakens,
			&d.From.ID, &d.From.Tag, &d.From.Name, &d.From.Color, &d.To.ID, &d.To.Tag, &d.To.Name, &d.To.Color,
			&d.Offered.ID, &d.Offered.Nickname, &offeredRiotID,
			&d.Wanted.ID, &d.Wanted.Nickname, &wantedRiotID,
			&user.ID, &user.DiscordID, &user.Name); err != nil {
			return nil, err
		}
		d.AnsweredAt, d.DecidedAt = nullable(answered), nullable(decided)
		d.Offered.RiotID, d.Wanted.RiotID = nullable(offeredRiotID), nullable(wantedRiotID)
		d.User = &user
		out = append(out, d)
	}
	return out, rows.Err()
}

// MaxTradeKrakens caps the Krakens one trade may carry.
const MaxTradeKrakens = 100000

// presidentPlayer is the team's president's player.
func presidentPlayer(ctx context.Context, q querier, teamID int64) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `
		SELECT player_id FROM roster_entries WHERE team_id = ? AND is_president = 1 AND status = 'approved'`, teamID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoPresident
	}
	return id, err
}

// tradeLedger writes one `trade` row of the tavern's ledger
// (bets.KindTrade): a hold (negative) or a payment or return (positive).
func tradeLedger(ctx context.Context, tx *sql.Tx, player, season, amount int64, now time.Time) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO ledger (player_id, season_id, kind, amount, created_at) VALUES (?, ?, 'trade', ?, ?)`,
		player, season, amount, instant(now))
	return err
}

// settleKrakens ends a trade's held Krakens: paid to the receiving team's
// president when it is done, back to the payer otherwise (or when that
// team has no president to pay). Nothing for a trade without Krakens.
func (s *Service) settleKrakens(ctx context.Context, tx *sql.Tx, tradeID int64, done bool) error {
	var (
		season, to, krakens int64
		payer               sql.NullInt64
	)
	if err := tx.QueryRowContext(ctx, `SELECT season_id, to_team_id, krakens, payer_id FROM trades WHERE id = ?`, tradeID).
		Scan(&season, &to, &krakens, &payer); err != nil {
		return err
	}
	if krakens == 0 || !payer.Valid {
		return nil
	}
	receiver := payer.Int64
	if done {
		if id, err := presidentPlayer(ctx, tx, to); err == nil {
			receiver = id
		} else if !errors.Is(err, ErrNoPresident) {
			return err
		}
	}
	return tradeLedger(ctx, tx, receiver, season, krakens, s.now())
}
