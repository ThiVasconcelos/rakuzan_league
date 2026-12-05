package stats

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"sync"
	"time"
)

// syncBatch is how many matches Sync derives per transaction: the server
// shares one database connection, so a batch keeps writes short. A
// variable so tests can shrink it.
var syncBatch = 100

// syncSem serializes Sync batches: concurrent Syncs would derive the same
// matches. A channel, so a wait ends with its context.
var syncSem = make(chan struct{}, 1)

// Sync derives the card_game_details rows still missing: one per usable
// card_games row (cards.Sync derives those first) not derived with the
// current detailsVersion, for the accounts in puuids, or every account when
// puuids is nil. It derives the newest games first, so a request's bounded
// Sync covers the games its list shows. Each batch commits on its own; past
// deadline (zero: none) it stops after the batch it is in. It returns how
// many rows it wrote.
func Sync(ctx context.Context, db *sql.DB, puuids []string, deadline time.Time) (int, error) {
	var scope any // NULL: every account
	if puuids != nil {
		list, err := json.Marshal(puuids)
		if err != nil {
			return 0, err
		}
		scope = string(list)
	}
	written := 0
	for {
		n, err := syncStep(ctx, db, scope)
		written += n
		if err != nil || n == 0 || (!deadline.IsZero() && time.Now().After(deadline)) {
			return written, err
		}
	}
}

// pendingMatch is a stored match and the accounts it still needs rows for.
type pendingMatch struct {
	id     string
	data   []byte // gzip-compressed match-v5 JSON
	puuids []string
}

// syncStep derives one batch under the lock and returns how many rows it
// wrote: 0 when nothing was pending.
func syncStep(ctx context.Context, db *sql.DB, scope any) (int, error) {
	select {
	case syncSem <- struct{}{}:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	defer func() { <-syncSem }()
	// The batch's keys first, then their details: grouping rows that carry
	// the details would read every pending one per batch.
	rows, err := db.QueryContext(ctx, `
		WITH pending AS (
			SELECT cg.match_id, json_group_array(cg.puuid) AS puuids
			FROM card_games cg JOIN riot_matches rm ON rm.match_id = cg.match_id
			WHERE cg.usable = 1
			  AND (?1 IS NULL OR cg.puuid IN (SELECT value FROM json_each(?1)))
			  AND NOT EXISTS (
				SELECT 1 FROM card_game_details d
				WHERE d.puuid = cg.puuid AND d.match_id = cg.match_id AND d.version = ?2)
			GROUP BY cg.match_id
			ORDER BY MAX(rm.game_start) DESC
			LIMIT ?3)
		SELECT p.match_id, rm.data, p.puuids
		FROM pending p JOIN riot_matches rm ON rm.match_id = p.match_id`, scope, detailsVersion, syncBatch)
	if err != nil {
		return 0, fmt.Errorf("load pending game details: %w", err)
	}
	var batch []pendingMatch
	for rows.Next() {
		var (
			m      pendingMatch
			puuids string
		)
		if err := rows.Scan(&m.id, &m.data, &puuids); err != nil {
			rows.Close()
			return 0, err
		}
		if err := json.Unmarshal([]byte(puuids), &m.puuids); err != nil {
			rows.Close()
			return 0, err
		}
		batch = append(batch, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(batch) == 0 {
		return 0, nil
	}
	return storeDetails(ctx, db, batch, deriveBatch(batch))
}

// deriveBatch derives each match's rows on every CPU (decoding the JSON is
// most of the time): per match, the JSON stats object of each account.
func deriveBatch(batch []pendingMatch) [][]string {
	out := make([][]string, len(batch))
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for i, m := range batch {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			out[i] = m.derive()
		})
	}
	wg.Wait()
	return out
}

// derive returns the stats object of each of the match's accounts, in
// order. An unreadable detail or a missing account yields "{}" (nothing
// known), so the row is not derived again until detailsVersion changes.
func (m pendingMatch) derive() []string {
	var games map[string]map[string]float64
	if detail, err := gunzip(m.data); err == nil {
		games, _ = DetailStats(detail, m.puuids)
	}
	out := make([]string, len(m.puuids))
	for i, puuid := range m.puuids {
		b, _ := json.Marshal(games[puuid]) // a map of floats always marshals
		if string(b) == "null" {
			b = []byte("{}")
		}
		out[i] = string(b)
	}
	return out
}

func storeDetails(ctx context.Context, db *sql.DB, batch []pendingMatch, stats [][]string) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `
		INSERT OR REPLACE INTO card_game_details (puuid, match_id, version, stats) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	written := 0
	for i, m := range batch {
		for j, puuid := range m.puuids {
			if _, err := stmt.ExecContext(ctx, puuid, m.id, detailsVersion, stats[i][j]); err != nil {
				return 0, fmt.Errorf("store game details %s %s: %w", m.id, puuid, err)
			}
			written++
		}
	}
	return written, tx.Commit()
}

func gunzip(b []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}
