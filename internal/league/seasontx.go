package league

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrSeasonChanged means the league kept changing while SeasonTx loaded the
// season: every attempt found it changed before its transaction began.
var ErrSeasonChanged = errors.New("league: season changed while loading")

// seasonStateSQL fingerprints, as one string, what an operation over the
// current season takes from the loader: the season, its teams, and every
// stage and series with its sides, agreed time and result. Rosters are not
// part of it: operations read them inside their transaction.
const seasonStateSQL = `
	SELECT cur.id || '|' ||
		(SELECT COALESCE(group_concat(id, ',' ORDER BY id), '') FROM teams WHERE season_id = cur.id) || '|' ||
		(SELECT COALESCE(group_concat(concat_ws(',', st.id, st.kind, st.best_of, st.starts_on, quote(se.id),
			quote(se.team_a_id), quote(se.team_b_id), quote(se.scheduled_at), quote(se.score_a),
			quote(se.score_b), quote(se.walkover)), ';' ORDER BY st.id, se.id), '')
		 FROM stages st LEFT JOIN series se ON se.stage_id = st.id WHERE st.season_id = cur.id)
	FROM (SELECT id FROM seasons ORDER BY id DESC LIMIT 1) cur`

// testHookSeasonLoaded, when set, runs between loading the season and
// starting the transaction.
var testHookSeasonLoaded func()

// SeasonTx runs fn in one transaction over the current season, and commits
// unless fn fails. The loader needs the pool's only connection, so the
// season is loaded just before the transaction begins; if the league
// changed in between, that attempt rolls back without calling fn and the
// season is loaded again — three attempts in all, then ErrSeasonChanged.
// Without a season it returns ErrNoSeason. Used by every operation that
// writes what it derives from the league (bets, MVP polls).
func SeasonTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx, season Season) error) error {
	const attempts = 3
	for i := 1; ; i++ {
		err := seasonTx(ctx, db, fn)
		if i == attempts || !errors.Is(err, ErrSeasonChanged) {
			return err
		}
	}
}

func seasonTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx, Season) error) error {
	var loaded string
	err := db.QueryRowContext(ctx, seasonStateSQL).Scan(&loaded)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoSeason
	}
	if err != nil {
		return fmt.Errorf("read season state: %w", err)
	}
	season, err := LoadCurrentSeason(ctx, db)
	if err != nil {
		return err
	}
	if testHookSeasonLoaded != nil {
		testHookSeasonLoaded()
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current string
	switch err := tx.QueryRowContext(ctx, seasonStateSQL).Scan(&current); {
	case errors.Is(err, sql.ErrNoRows):
		return ErrSeasonChanged // deleted meanwhile; the next attempt finds out
	case err != nil:
		return fmt.Errorf("read season state: %w", err)
	case current != loaded:
		return ErrSeasonChanged
	}
	if err := fn(tx, season); err != nil {
		return err
	}
	return tx.Commit()
}
