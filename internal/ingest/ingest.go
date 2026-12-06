// Package ingest collects ranked Riot data for the approved players of the
// current season, free agents included: accounts, rank snapshots, match IDs
// and match details.
// What each endpoint returns and its limits: docs/riot_data.md.
package ingest

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// Riot is the subset of *riot.Client the ingester uses.
type Riot interface {
	AccountByRiotID(ctx context.Context, gameName, tagLine string) (riot.Account, error)
	Region(ctx context.Context, puuid string) (string, error)
	LeagueEntries(ctx context.Context, puuid string) ([]riot.LeagueEntry, error)
	MatchIDs(ctx context.Context, puuid string, q riot.MatchIDsQuery) ([]string, error)
	Match(ctx context.Context, matchID string) (json.RawMessage, error)
	Timeline(ctx context.Context, matchID string) (json.RawMessage, error)
}

// Ranked queues collected: match-v5 queue IDs and league-v4 queue types.
var (
	matchQueues = []int{riot.QueueRankedSolo, riot.QueueRankedFlex}
	rankQueues  = []string{"RANKED_SOLO_5x5", "RANKED_FLEX_SR"}
)

// Ingester stores ranked Riot data in the league database.
type Ingester struct {
	db     *sql.DB
	riot   Riot
	logger *slog.Logger
	since  time.Time // start of the ranked season to collect
	now    func() time.Time
	only   int64 // non-zero: the one player in scope (Refresh)
	capped *bool // set when a pass left work for the next run (a Refresh's caps); nil in a run
}

// capIDs keeps at most limit ids when in is a capped refresh, and notes
// that work was left.
func (in *Ingester) capIDs(ids []string, limit int) []string {
	if in.capped == nil || len(ids) <= limit {
		return ids
	}
	*in.capped = true
	return ids[:limit]
}

// New returns an Ingester that collects ranked games played from since on.
func New(db *sql.DB, client Riot, logger *slog.Logger, since time.Time) *Ingester {
	return &Ingester{db: db, riot: client, logger: logger, since: since, now: time.Now}
}

// wake is the process-wide signal that a collection run should start now:
// a Refresh that left work (an approval's, an admin's) kicks it, and the
// server's collector loop (cmd/server) runs ahead of its interval. One
// slot: kicks while a run is pending fold into it.
var wake = make(chan struct{}, 1)

// Kick asks for a collection run as soon as the collector is free. It
// never blocks.
func Kick() {
	select {
	case wake <- struct{}{}:
	default:
	}
}

// Woken is the channel Kick signals on, for the collector loop.
func Woken() <-chan struct{} { return wake }

// Run links accounts, snapshots ranks, discovers match IDs, fetches match
// details, derives the card rows and fetches timelines, in that order. A Riot error about one player or match is
// logged and skipped, and the next run retries it. A rejected key, the rate
// limit, an ended context or a database error stop the run; what was stored
// until then is kept. Its Riot requests are background work: they leave
// room in the rate limits for the checks users wait on.
func (in *Ingester) Run(ctx context.Context) error {
	ctx = riot.Background(ctx)
	for _, p := range in.passes() {
		n, err := p.run(ctx)
		if err != nil {
			return fmt.Errorf("%s: %w", p.name, err)
		}
		in.logger.Info("ingest pass done", "pass", p.name, "count", n)
	}
	return nil
}

// pass is one collection step; run returns how many items it stored.
type pass struct {
	name string
	run  func(context.Context) (int, error)
}

// passes are the collection steps in order: link accounts, snapshot ranks,
// discover match IDs, fetch match details, derive the card rows, fetch
// timelines.
func (in *Ingester) passes() []pass {
	return []pass{
		{"link accounts", in.LinkAccounts},
		{"snapshot ranks", in.SnapshotRanks},
		{"discover matches", in.DiscoverMatches},
		{"fetch matches", in.FetchMatches},
		{"derive games", in.DeriveGames},
		{"fetch timelines", in.FetchTimelines},
	}
}

// skip logs err, from a Riot call about one player or match, and reports
// true. It reports false, without logging, for an error every later call
// would hit too: a rejected key, the rate limit or an ended context.
func (in *Ingester) skip(ctx context.Context, err error, msg string, args ...any) bool {
	if ctx.Err() != nil || errors.Is(err, riot.ErrKeyRejected) || errors.Is(err, riot.ErrRateLimited) {
		return false
	}
	in.logger.Warn(msg, append(args, "err", err)...)
	return true
}

// relinkRejected handles err from a Riot call about p's PUUID. A 400 means
// Riot cannot decrypt the PUUID: it was resolved under another
// application's key (docs/riot_data.md, Identity). The player keeps it
// while p's Riot ID is resolved again (link), which re-keys the player's
// rows to the new PUUID. It reports whether p was re-keyed; the pass skips
// the rest of p's work either way, and the following passes read the new
// PUUID.
func (in *Ingester) relinkRejected(ctx context.Context, p player, err error) (bool, error) {
	if !errors.Is(err, riot.ErrBadRequest) {
		return false, nil
	}
	in.logger.Warn("riot PUUID rejected, resolving the Riot ID again", "player", p.nickname)
	return in.link(ctx, p)
}

// player is an approved player of the current season. Empty strings stand
// for unset columns.
type player struct {
	id       int64
	nickname string
	gameName string
	tagLine  string
	puuid    string
}

// players returns the players in scope, the approved players of the current
// season: those with an approved roster entry on one of its teams, and its
// approved free agents (docs/league_rules.md, Player registration).
func (in *Ingester) players(ctx context.Context) ([]player, error) {
	season, err := league.CurrentSeasonID(ctx, in.db)
	if errors.Is(err, league.ErrNoSeason) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := in.db.QueryContext(ctx, `
		SELECT p.id, p.nickname, COALESCE(p.riot_game_name, ''), COALESCE(p.riot_tag_line, ''), COALESCE(p.puuid, '')
		FROM players p
		WHERE (EXISTS (
			SELECT 1 FROM roster_entries r JOIN teams t ON t.id = r.team_id
			WHERE r.player_id = p.id AND r.status = 'approved' AND t.season_id = ?1)
		   OR EXISTS (
			SELECT 1 FROM free_agents f
			WHERE f.player_id = p.id AND f.status IN ('approved', 'signed') AND f.season_id = ?1))
		  AND (?2 = 0 OR p.id = ?2)
		ORDER BY p.id`, season, in.only)
	if err != nil {
		return nil, fmt.Errorf("load players: %w", err)
	}
	defer rows.Close()
	var out []player
	for rows.Next() {
		var p player
		if err := rows.Scan(&p.id, &p.nickname, &p.gameName, &p.tagLine, &p.puuid); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// LinkAccounts resolves the Riot ID of every player in scope without a
// PUUID and, when the account plays on BR, stores the PUUID with the
// canonical Riot ID. It returns how many players were linked.
func (in *Ingester) LinkAccounts(ctx context.Context) (int, error) {
	players, err := in.players(ctx)
	if err != nil {
		return 0, err
	}
	linked := 0
	for _, p := range players {
		if p.puuid != "" {
			continue
		}
		ok, err := in.link(ctx, p)
		if err != nil {
			return linked, err
		}
		if ok {
			linked++
		}
	}
	return linked, nil
}

// link resolves p's Riot ID and, when the account plays on BR and no other
// player holds it, stores the PUUID with the canonical Riot ID. A player
// who already has a PUUID is one Riot rejected (relinkRejected): their
// Riot ID has not changed, since changing it drops the PUUID (the seed,
// internal/accounts), so a different PUUID is the same account under
// another key and the player's rows are re-keyed to it (storeAccount). It
// reports whether the player was linked or re-keyed. A Riot error about
// the account is logged and reported false; one every call would hit is
// returned.
func (in *Ingester) link(ctx context.Context, p player) (bool, error) {
	if p.gameName == "" || p.tagLine == "" {
		return false, nil
	}
	riotID := p.gameName + "#" + p.tagLine
	acc, err := in.riot.AccountByRiotID(ctx, p.gameName, p.tagLine)
	var region string
	if err == nil {
		region, err = in.riot.Region(ctx, acc.PUUID)
	}
	if err != nil {
		if in.skip(ctx, err, "riot account not linked", "player", p.nickname, "riot_id", riotID) {
			return false, nil
		}
		return false, fmt.Errorf("account %s: %w", riotID, err)
	}
	if !strings.EqualFold(region, riot.Platform) {
		in.logger.Error("riot account does not play on BR, not linked",
			"player", p.nickname, "riot_id", riotID, "region", region)
		return false, nil
	}
	if acc.PUUID == p.puuid {
		in.logger.Warn("riot rejected a PUUID it still resolves, kept", "player", p.nickname, "riot_id", riotID)
		return false, nil
	}
	var holder string
	err = in.db.QueryRowContext(ctx, `SELECT nickname FROM players WHERE puuid = ?`, acc.PUUID).Scan(&holder)
	if err == nil {
		in.logger.Error("riot account already linked to another player",
			"player", p.nickname, "riot_id", riotID, "holder", holder)
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if err := in.storeAccount(ctx, p, acc); err != nil {
		return false, fmt.Errorf("link %s: %w", p.nickname, err)
	}
	return true, nil
}

// SnapshotRanks stores the solo and flex league-v4 entries of every linked
// player in scope that changed since their latest snapshot: league-v4 keeps
// no history. It returns how many snapshots were stored.
func (in *Ingester) SnapshotRanks(ctx context.Context) (int, error) {
	players, err := in.players(ctx)
	if err != nil {
		return 0, err
	}
	stored := 0
	for _, p := range players {
		if p.puuid == "" {
			continue
		}
		entries, err := in.riot.LeagueEntries(ctx, p.puuid)
		if err != nil {
			if !in.skip(ctx, err, "rank skipped", "player", p.nickname) {
				return stored, fmt.Errorf("rank %s: %w", p.nickname, err)
			}
			if _, err := in.relinkRejected(ctx, p, err); err != nil {
				return stored, err
			}
			continue
		}
		takenAt := in.timestamp()
		for _, e := range entries {
			if !slices.Contains(rankQueues, e.QueueType) {
				continue
			}
			ok, err := in.snapshot(ctx, p.puuid, e, takenAt)
			if err != nil {
				return stored, fmt.Errorf("rank %s %s: %w", p.nickname, e.QueueType, err)
			}
			if ok {
				stored++
			}
		}
	}
	return stored, nil
}

// snapshot inserts e unless it matches the latest snapshot of its queue,
// and reports whether it did.
func (in *Ingester) snapshot(ctx context.Context, puuid string, e riot.LeagueEntry, takenAt string) (bool, error) {
	var last riot.LeagueEntry
	err := in.db.QueryRowContext(ctx, `
		SELECT tier, division, league_points, wins, losses FROM rank_snapshots
		WHERE puuid = ? AND queue_type = ?
		ORDER BY taken_at DESC LIMIT 1`, puuid, e.QueueType,
	).Scan(&last.Tier, &last.Rank, &last.LeaguePoints, &last.Wins, &last.Losses)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return false, err
	case last.Tier == e.Tier && last.Rank == e.Rank && last.LeaguePoints == e.LeaguePoints &&
		last.Wins == e.Wins && last.Losses == e.Losses:
		return false, nil
	}
	// Two runs within the same second keep the later reading.
	if _, err := in.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO rank_snapshots
			(puuid, queue_type, tier, division, league_points, wins, losses, taken_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		puuid, e.QueueType, e.Tier, e.Rank, e.LeaguePoints, e.Wins, e.Losses, takenAt); err != nil {
		return false, err
	}
	return true, nil
}

// DiscoverMatches pages the solo and flex match IDs every linked player in
// scope played since the season start into player_matches. Until an
// account and queue has a backfill, it pages back to the API horizon and
// then records one; after that it stops at the first page whose oldest ID
// is stored. It returns how many new match IDs were stored.
func (in *Ingester) DiscoverMatches(ctx context.Context) (int, error) {
	players, err := in.players(ctx)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, p := range players {
		if p.puuid == "" {
			continue
		}
		for _, queue := range matchQueues {
			n, rekeyed, err := in.discover(ctx, p, queue)
			added += n
			if err != nil {
				return added, fmt.Errorf("match ids %s queue %d: %w", p.nickname, queue, err)
			}
			if rekeyed {
				break // the next run pages the new PUUID
			}
		}
	}
	return added, nil
}

// discover pages p's match IDs in queue, then stores them in one
// transaction with the backfill, if this paging was one. An interrupted
// paging stores nothing, so the next run pages from the top again instead
// of stopping at the IDs it stored. It returns how many IDs were new, and
// whether Riot rejected p's PUUID and the player was re-keyed instead.
func (in *Ingester) discover(ctx context.Context, p player, queue int) (added int, rekeyed bool, err error) {
	var backfilled bool
	if err := in.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM match_backfills WHERE puuid = ? AND queue_id = ?)`,
		p.puuid, queue).Scan(&backfilled); err != nil {
		return 0, false, err
	}
	var ids []string
	for start := 0; ; start += riot.MaxMatchIDsPerPage {
		page, err := in.riot.MatchIDs(ctx, p.puuid, riot.MatchIDsQuery{
			Queue:     queue,
			StartTime: in.since,
			Start:     start,
			Count:     riot.MaxMatchIDsPerPage,
		})
		if err != nil {
			if !in.skip(ctx, err, "match ids skipped", "player", p.nickname, "queue", queue) {
				return 0, false, err
			}
			rekeyed, err := in.relinkRejected(ctx, p, err)
			return 0, rekeyed, err
		}
		ids = append(ids, page...)
		if len(page) < riot.MaxMatchIDsPerPage {
			break // the API horizon
		}
		if !backfilled {
			continue
		}
		// IDs come newest first: a stored oldest ID means the page reached
		// the history stored by earlier runs.
		var known bool
		if err := in.db.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM player_matches WHERE puuid = ? AND match_id = ?)`,
			p.puuid, page[len(page)-1]).Scan(&known); err != nil {
			return 0, false, err
		}
		if known {
			break
		}
	}
	added, err = in.storeMatchIDs(ctx, p.puuid, queue, ids, !backfilled)
	return added, false, err
}

// storeMatchIDs inserts an account's match IDs in queue, and records its
// backfill when backfill is set, in one transaction. It returns how many
// IDs were new.
func (in *Ingester) storeMatchIDs(ctx context.Context, puuid string, queue int, ids []string, backfill bool) (int, error) {
	tx, err := in.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	added := 0
	for _, id := range ids {
		res, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO player_matches (puuid, match_id, queue_id) VALUES (?, ?, ?)`,
			puuid, id, queue)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		added += int(n)
	}
	if backfill {
		// OR IGNORE: a Refresh and a run may page the same account at once.
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO match_backfills (puuid, queue_id, completed_at) VALUES (?, ?, ?)`,
			puuid, queue, in.timestamp()); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return added, nil
}

// FetchMatches stores the detail of every match discovered for a player in
// scope and not stored yet, newest first, one commit per match so an
// interrupted run keeps its progress. A match Riot does not have is dropped
// from player_matches. It returns how many matches were stored.
func (in *Ingester) FetchMatches(ctx context.Context) (int, error) {
	players, err := in.players(ctx)
	if err != nil {
		return 0, err
	}
	ids, err := in.pendingMatches(ctx, players)
	if err != nil {
		return 0, err
	}
	ids = in.capIDs(ids, refreshMatchCap)
	stored := 0
	for _, id := range ids {
		raw, err := in.riot.Match(ctx, id)
		if errors.Is(err, riot.ErrNotFound) {
			in.logger.Warn("match not found, dropped", "match_id", id)
			if _, err := in.db.ExecContext(ctx, `DELETE FROM player_matches WHERE match_id = ?`, id); err != nil {
				return stored, fmt.Errorf("drop match %s: %w", id, err)
			}
			continue
		}
		// A skipped match stays in player_matches: the next run retries it.
		if err != nil {
			if in.skip(ctx, err, "match skipped", "match_id", id) {
				continue
			}
			return stored, fmt.Errorf("match %s: %w", id, err)
		}
		m, err := parseMatch(raw)
		if err != nil {
			in.logger.Error("unreadable match, skipped", "match_id", id, "err", err)
			continue
		}
		data, err := gzipBytes(raw)
		if err != nil {
			return stored, fmt.Errorf("compress match %s: %w", id, err)
		}
		if _, err := in.db.ExecContext(ctx, `
			INSERT INTO riot_matches (match_id, queue_id, game_start, game_duration, remake, data, fetched_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (match_id) DO NOTHING`,
			id, m.queueID, m.gameStart, m.duration, m.remake, data, in.timestamp()); err != nil {
			return stored, fmt.Errorf("store match %s: %w", id, err)
		}
		stored++
	}
	return stored, nil
}

// pendingMatches returns the match IDs discovered for players without a
// stored detail. Match IDs are <platform>_<game id>; newest first by game id.
func (in *Ingester) pendingMatches(ctx context.Context, players []player) ([]string, error) {
	puuids := []string{}
	for _, p := range players {
		if p.puuid != "" {
			puuids = append(puuids, p.puuid)
		}
	}
	list, err := json.Marshal(puuids)
	if err != nil {
		return nil, err
	}
	rows, err := in.db.QueryContext(ctx, `
		SELECT match_id FROM player_matches
		WHERE puuid IN (SELECT value FROM json_each(?))
		  AND match_id NOT IN (SELECT match_id FROM riot_matches)
		GROUP BY match_id
		ORDER BY CAST(substr(match_id, instr(match_id, '_') + 1) AS INTEGER) DESC`, string(list))
	if err != nil {
		return nil, fmt.Errorf("load pending matches: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// match holds the riot_matches columns read from a match-v5 detail.
type match struct {
	queueID   int
	gameStart string // RFC 3339 UTC
	duration  int    // seconds
	remake    bool
}

func parseMatch(raw json.RawMessage) (match, error) {
	var m struct {
		Info struct {
			QueueID            int   `json:"queueId"`
			GameStartTimestamp int64 `json:"gameStartTimestamp"` // epoch ms
			GameDuration       int   `json:"gameDuration"`       // seconds
			Participants       []struct {
				GameEndedInEarlySurrender bool `json:"gameEndedInEarlySurrender"`
			} `json:"participants"`
		} `json:"info"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return match{}, err
	}
	if m.Info.GameStartTimestamp == 0 {
		return match{}, errors.New("no info.gameStartTimestamp")
	}
	out := match{
		queueID:   m.Info.QueueID,
		gameStart: time.UnixMilli(m.Info.GameStartTimestamp).UTC().Format(time.RFC3339),
		duration:  m.Info.GameDuration,
	}
	for _, p := range m.Info.Participants {
		out.remake = out.remake || p.GameEndedInEarlySurrender
	}
	return out, nil
}

func gzipBytes(b []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(b); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// timestamp is now in RFC 3339 UTC, seconds precision.
func (in *Ingester) timestamp() string {
	return in.now().UTC().Format(time.RFC3339)
}
