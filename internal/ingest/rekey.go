package ingest

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"fmt"
	"io"

	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// rekeyPage is how many stored matches a scan for a PUUID reads per query:
// the server shares one database connection, so a page keeps it free
// between reads.
const rekeyPage = 200

// storeAccount links p to acc: the PUUID and the canonical Riot ID on the
// player's row. When p already had another PUUID, acc is the same account
// under another application's key (link), and the player's rows move to
// the new PUUID in the same transaction: the old PUUID is rewritten inside
// every stored match that names it and the rows of every table with a
// puuid column move, the derived card rows included, so nothing is derived
// or fetched again (docs/riot_data.md, Collection).
func (in *Ingester) storeAccount(ctx context.Context, p player, acc riot.Account) error {
	var matches []string
	if p.puuid != "" {
		var err error
		if matches, err = in.matchesWith(ctx, p.puuid); err != nil {
			return err
		}
	}
	tx, err := in.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	moved := 0
	if p.puuid != "" {
		if err := rewriteMatches(ctx, tx, matches, p.puuid, acc.PUUID); err != nil {
			return err
		}
		if moved, err = movePUUIDRows(ctx, tx, p.puuid, acc.PUUID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE players SET puuid = ?, riot_game_name = ?, riot_tag_line = ? WHERE id = ?`,
		acc.PUUID, acc.GameName, acc.TagLine, p.id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if p.puuid != "" {
		in.logger.Info("riot PUUID re-keyed", "player", p.nickname, "matches", len(matches), "rows", moved)
	}
	return nil
}

// matchesWith returns the IDs of the stored matches whose detail names
// puuid: the player's own games and the games of other league accounts
// they played in, which their own account may have no row for yet. The
// details are gzipped, so every one is read, a page at a time: about a
// second per 3000 matches.
func (in *Ingester) matchesWith(ctx context.Context, puuid string) ([]string, error) {
	needle := []byte(puuid)
	var ids []string
	for last := int64(0); ; {
		page, err := in.matchPage(ctx, last)
		if err != nil || len(page) == 0 {
			return ids, err
		}
		for _, m := range page {
			raw, err := gunzipBytes(m.data)
			if err != nil {
				return nil, fmt.Errorf("read match %s: %w", m.id, err)
			}
			if bytes.Contains(raw, needle) {
				ids = append(ids, m.id)
			}
			last = m.rowid
		}
	}
}

// storedDetail is a riot_matches row's key and gzipped detail.
type storedDetail struct {
	rowid int64
	id    string
	data  []byte
}

// matchPage returns the next rekeyPage stored matches after rowid after.
func (in *Ingester) matchPage(ctx context.Context, after int64) ([]storedDetail, error) {
	rows, err := in.db.QueryContext(ctx,
		`SELECT rowid, match_id, data FROM riot_matches WHERE rowid > ? ORDER BY rowid LIMIT ?`, after, rekeyPage)
	if err != nil {
		return nil, fmt.Errorf("load matches: %w", err)
	}
	defer rows.Close()
	var page []storedDetail
	for rows.Next() {
		var m storedDetail
		if err := rows.Scan(&m.rowid, &m.id, &m.data); err != nil {
			return nil, err
		}
		page = append(page, m)
	}
	return page, rows.Err()
}

// rewriteMatches replaces old with new inside the details of the stored
// matches ids. A PUUID is URL-safe base64, so it reads the same in JSON.
func rewriteMatches(ctx context.Context, tx *sql.Tx, ids []string, old, new string) error {
	for _, id := range ids {
		var data []byte
		if err := tx.QueryRowContext(ctx, `SELECT data FROM riot_matches WHERE match_id = ?`, id).Scan(&data); err != nil {
			return fmt.Errorf("load match %s: %w", id, err)
		}
		raw, err := gunzipBytes(data)
		if err != nil {
			return fmt.Errorf("read match %s: %w", id, err)
		}
		if data, err = gzipBytes(bytes.ReplaceAll(raw, []byte(old), []byte(new))); err != nil {
			return fmt.Errorf("compress match %s: %w", id, err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE riot_matches SET data = ? WHERE match_id = ?`, data, id); err != nil {
			return fmt.Errorf("rewrite match %s: %w", id, err)
		}
	}
	return nil
}

// movePUUIDRows moves the rows keyed by old to new in every table with a
// puuid column but players (puuidTables). A row new already has wins: the
// old one is deleted. It returns how many rows moved.
func movePUUIDRows(ctx context.Context, tx *sql.Tx, old, new string) (int, error) {
	tables, err := puuidTables(ctx, tx)
	if err != nil {
		return 0, err
	}
	moved := 0
	for _, t := range tables {
		res, err := tx.ExecContext(ctx, `UPDATE OR IGNORE "`+t+`" SET puuid = ? WHERE puuid = ?`, new, old)
		if err != nil {
			return 0, fmt.Errorf("re-key %s: %w", t, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		moved += int(n)
		if _, err := tx.ExecContext(ctx, `DELETE FROM "`+t+`" WHERE puuid = ?`, old); err != nil {
			return 0, fmt.Errorf("re-key %s: %w", t, err)
		}
	}
	return moved, nil
}

// puuidTables returns the tables of the schema at hand with a puuid column,
// players excepted, so a table a later migration adds moves too.
func puuidTables(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT m.name FROM sqlite_master m JOIN pragma_table_info(m.name) c ON c.name = 'puuid'
		WHERE m.type = 'table' AND m.name <> 'players'
		ORDER BY m.name`)
	if err != nil {
		return nil, fmt.Errorf("list puuid tables: %w", err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		tables = append(tables, t)
	}
	return tables, rows.Err()
}

func gunzipBytes(b []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}
