package cards

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// formulaVersion versions the card_games derivation. Bump it when a metric
// formula or a derived column changes: Sync then derives every row again.
const formulaVersion = 1

// syncBatch is how many matches Sync derives per transaction. The server
// shares one database connection, so a batch keeps writes short.
const syncBatch = 100

// cardSyncTime bounds the deriving a card request does (Build): on a new
// database or after a formulaVersion bump, deriving every stored match can
// outlast the server's write timeout.
var cardSyncTime = 2 * time.Second

// syncSem serializes Sync batches, since concurrent Syncs would derive the
// same matches, and guards synced. A channel, so a wait ends with its
// context.
var (
	syncSem = make(chan struct{}, 1)
	synced  = map[*sql.DB]sources{}
)

// sources fingerprints the tables Sync reads. riot_matches only gains rows.
// player_matches also loses some, and SQLite gives a new row the rowid of a
// deleted last row, so its last row's key is part of the fingerprint.
type sources struct {
	lastMatch int64
	lastPair  string
}

func readSources(ctx context.Context, db *sql.DB) (sources, error) {
	var s sources
	err := db.QueryRowContext(ctx, `SELECT
		(SELECT COALESCE(MAX(rowid), 0) FROM riot_matches),
		COALESCE((SELECT rowid || ' ' || puuid || ' ' || match_id FROM player_matches ORDER BY rowid DESC LIMIT 1), '')`,
	).Scan(&s.lastMatch, &s.lastPair)
	return s, err
}

// card_games columns: the row's key and status, then the inputs, NULL in an
// unusable row, then one column per metrics entry.
var (
	statusColumns = []string{"puuid", "match_id", "version", "queue_id", "usable"}
	inputColumns  = []string{"position", "champion_id", "champion_name", "win", "time_played",
		"kills", "deaths", "assists", "cs", "penta_kills"}
)

var insertGame = func() string {
	cols := slices.Concat(statusColumns, inputColumns)
	for _, m := range metrics {
		cols = append(cols, m.column)
	}
	return "INSERT OR REPLACE INTO card_games (" + strings.Join(cols, ", ") +
		") VALUES (" + strings.Repeat("?, ", len(cols)-1) + "?)"
}()

// Sync derives the card_games rows still missing: one per account in
// player_matches whose match detail is stored, unless already derived with
// the current formulaVersion. It holds the lock one batch at a time and
// each batch commits on its own, so concurrent Syncs take turns and an
// ended context keeps the progress. When no match or match ID was stored
// since its last complete run on db, it returns at once. It returns how
// many rows it wrote.
//
// Build derives for at most cardSyncTime, so a card lacks the games still
// pending after it; calling Sync after each ingest run keeps that work off
// card requests.
func Sync(ctx context.Context, db *sql.DB) (int, error) {
	return syncUntil(ctx, db, time.Time{})
}

// syncUntil is Sync stopping after the first batch that ends past
// deadline; a zero deadline never stops it.
func syncUntil(ctx context.Context, db *sql.DB, deadline time.Time) (int, error) {
	src, err := readSources(ctx, db)
	if err != nil {
		return 0, fmt.Errorf("read card sources: %w", err)
	}
	written := 0
	for {
		n, done, err := syncStep(ctx, db, src)
		written += n
		if err != nil || done || (!deadline.IsZero() && time.Now().After(deadline)) {
			return written, err
		}
	}
}

// syncStep derives one batch under the lock. done reports that no match was
// pending, so every match in src is derived.
func syncStep(ctx context.Context, db *sql.DB, src sources) (written int, done bool, err error) {
	select {
	case syncSem <- struct{}{}:
	case <-ctx.Done():
		return 0, false, ctx.Err()
	}
	defer func() { <-syncSem }()
	if last, ok := synced[db]; ok && last == src {
		return 0, true, nil
	}
	batch, err := pendingMatches(ctx, db)
	if err != nil {
		return 0, false, err
	}
	if len(batch) == 0 {
		synced[db] = src
		return 0, true, nil
	}
	games := deriveAll(batch)
	if err := storeGames(ctx, db, games); err != nil {
		return 0, false, err
	}
	return len(games), false, nil
}

// storedMatch is a stored match detail and the accounts it still needs
// rows for.
type storedMatch struct {
	id      string
	queueID int
	remake  bool
	data    []byte // gzip-compressed match-v5 JSON
	puuids  []string
}

// pendingMatches returns up to syncBatch stored matches with accounts not
// derived yet.
func pendingMatches(ctx context.Context, db *sql.DB) ([]storedMatch, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT rm.match_id, rm.queue_id, rm.remake, rm.data, json_group_array(pm.puuid)
		FROM player_matches pm
		JOIN riot_matches rm ON rm.match_id = pm.match_id
		WHERE NOT EXISTS (
			SELECT 1 FROM card_games cg
			WHERE cg.puuid = pm.puuid AND cg.match_id = pm.match_id AND cg.version = ?)
		GROUP BY rm.match_id
		LIMIT ?`, formulaVersion, syncBatch)
	if err != nil {
		return nil, fmt.Errorf("load pending card games: %w", err)
	}
	defer rows.Close()
	var out []storedMatch
	for rows.Next() {
		var (
			m      storedMatch
			puuids string
		)
		if err := rows.Scan(&m.id, &m.queueID, &m.remake, &m.data, &puuids); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(puuids), &m.puuids); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// deriveAll derives the batch's matches on every CPU: decoding the JSON is
// most of a Sync's time.
func deriveAll(batch []storedMatch) []game {
	derived := make([][]game, len(batch))
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for i, m := range batch {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			derived[i] = m.derive()
		})
	}
	wg.Wait()
	return slices.Concat(derived...)
}

// derive returns the match's rows; an undecodable detail yields unusable
// rows, so it is not read again until formulaVersion changes.
func (m storedMatch) derive() []game {
	var detail []byte
	if zr, err := gzip.NewReader(bytes.NewReader(m.data)); err == nil {
		detail, _ = io.ReadAll(zr)
	}
	return deriveGames(m.id, m.queueID, m.remake, detail, m.puuids)
}

func storeGames(ctx context.Context, db *sql.DB, games []game) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, insertGame)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, g := range games {
		if _, err := stmt.ExecContext(ctx, g.args()...); err != nil {
			return fmt.Errorf("store card game %s %s: %w", g.matchID, g.puuid, err)
		}
	}
	return tx.Commit()
}

// args are the insertGame arguments, in column order.
func (g game) args() []any {
	args := []any{g.puuid, g.matchID, formulaVersion, g.queueID, g.usable}
	if !g.usable {
		return append(args, make([]any, len(inputColumns)+len(metrics))...)
	}
	var position any
	if g.position != "" {
		position = string(g.position)
	}
	p := g.p
	args = append(args, position, p.ChampionID, p.ChampionName, p.Win, p.TimePlayed,
		p.Kills, p.Deaths, p.Assists, p.cs(), p.PentaKills)
	for _, v := range g.values {
		args = append(args, v)
	}
	return args
}
