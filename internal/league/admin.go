package league

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Writes from the admin and president panels on series: agreed times,
// results, walkovers and corrections, and the presidents' confirmations;
// plus the audit log of every panel write. Rules: docs/league_rules.md
// (Weekly cycle, Results, Roles).

// Refusals of the series writes; the API answers each with its own code.
var (
	ErrSeriesNotFound = errors.New("league: series not found")
	ErrOutsideWeek    = errors.New("league: time outside the series' stage week")
	ErrInvalidScore   = errors.New("league: score does not fit the series' best-of")
	ErrSidesUndecided = errors.New("league: playoff sides not decided yet")
	ErrNotInSeries    = errors.New("league: team does not play the series")
	ErrResultRecorded = errors.New("league: series already has a result")
	ErrNotPresident   = errors.New("league: user presides no team this season")
	ErrNeedsWinner    = errors.New("league: a playoff series needs a winner")
)

// ConfirmKind is what a president confirms about a series.
type ConfirmKind string

const (
	ConfirmSchedule ConfirmKind = "schedule"
	ConfirmResult   ConfirmKind = "result"
)

// Confirmation is a president's word on their series' agreed time or
// result, waiting for the other president's.
type Confirmation struct {
	SeriesID    int64       `json:"seriesId"`
	TeamID      int64       `json:"teamId"`
	Kind        ConfirmKind `json:"kind"`
	ScheduledAt *string     `json:"scheduledAt,omitempty"` // kind schedule
	ScoreA      *int        `json:"scoreA,omitempty"`      // kind result
	ScoreB      *int        `json:"scoreB,omitempty"`
	CreatedAt   string      `json:"createdAt"`
}

// located is a series of the current season with its stage, playoff sides
// resolved by the bracket.
type located struct {
	season Season
	stage  Stage
	series Series
}

// locate loads the current season and finds the series in it.
func locate(ctx context.Context, db *sql.DB, seriesID int64) (located, error) {
	season, err := LoadCurrentSeason(ctx, db)
	if errors.Is(err, ErrNoSeason) {
		return located{}, ErrSeriesNotFound
	}
	if err != nil {
		return located{}, err
	}
	ResolveBracket(season.Stages, Standings(season.Teams, season.Stages))
	for _, st := range season.Stages {
		for _, s := range st.Series {
			if s.ID == seriesID {
				return located{season: season, stage: st, series: s}, nil
			}
		}
	}
	return located{}, ErrSeriesNotFound
}

// inWeek checks that at falls within the series' stage week, Monday 00:00
// to Sunday 24:00 in the season's timezone.
func (l located) inWeek(at time.Time) error {
	if at.Before(l.stage.StartsOn) || !at.Before(l.stage.Closes()) {
		return ErrOutsideWeek
	}
	return nil
}

// played checks a played score: the winner reaches the wins needed, the
// loser stays below.
func (l located) played(scoreA, scoreB int) (Result, error) {
	need := l.stage.WinsNeeded()
	win, lose := max(scoreA, scoreB), min(scoreA, scoreB)
	if win != need || lose < 0 || lose >= need {
		return Result{}, ErrInvalidScore
	}
	return Result{ScoreA: scoreA, ScoreB: scoreB}, nil
}

// sides returns the series' teams, refusing undecided playoff sides.
func (l located) sides() (a, b int64, err error) {
	if l.series.TeamA == 0 || l.series.TeamB == 0 {
		return 0, 0, ErrSidesUndecided
	}
	return l.series.TeamA, l.series.TeamB, nil
}

// SetSchedule records the series' agreed time, or clears it when at is
// zero. The time must fall within the stage week. Any president
// confirmations of a time are cleared: the admin decided.
func SetSchedule(ctx context.Context, db *sql.DB, seriesID int64, at time.Time) error {
	l, err := locate(ctx, db, seriesID)
	if err != nil {
		return err
	}
	if !at.IsZero() {
		if err := l.inWeek(at); err != nil {
			return err
		}
	}
	return inTx(ctx, db, func(tx *sql.Tx) error {
		return writeSchedule(ctx, tx, seriesID, at)
	})
}

func writeSchedule(ctx context.Context, tx *sql.Tx, seriesID int64, at time.Time) error {
	var stored sql.NullString
	if !at.IsZero() {
		stored = sql.NullString{String: Instant(at), Valid: true}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE series SET scheduled_at = ? WHERE id = ?`, stored, seriesID); err != nil {
		return err
	}
	return clearConfirmations(ctx, tx, seriesID, ConfirmSchedule)
}

// RecordResult records a played series' score, replacing any earlier
// result (a correction).
func RecordResult(ctx context.Context, db *sql.DB, seriesID int64, scoreA, scoreB int) error {
	l, err := locate(ctx, db, seriesID)
	if err != nil {
		return err
	}
	r, err := l.played(scoreA, scoreB)
	if err != nil {
		return err
	}
	return l.record(ctx, db, r)
}

// RecordWalkover records a walkover: forfeit, the team that did not show
// up, gets zero and the other the wins needed.
func RecordWalkover(ctx context.Context, db *sql.DB, seriesID, forfeit int64) error {
	l, err := locate(ctx, db, seriesID)
	if err != nil {
		return err
	}
	a, b, err := l.sides()
	if err != nil {
		return err
	}
	r := Result{Walkover: true}
	switch forfeit {
	case a:
		r.ScoreB = l.stage.WinsNeeded()
	case b:
		r.ScoreA = l.stage.WinsNeeded()
	default:
		return ErrNotInSeries
	}
	return l.record(ctx, db, r)
}

// RecordDoubleWalkover records that neither team showed up: both lose,
// each by the wins needed. A playoff series needs a winner, so it takes
// none (ErrNeedsWinner).
func RecordDoubleWalkover(ctx context.Context, db *sql.DB, seriesID int64) error {
	l, err := locate(ctx, db, seriesID)
	if err != nil {
		return err
	}
	if _, _, playoff := PlayoffSlots(l.stage.Kind); playoff {
		return ErrNeedsWinner
	}
	return l.record(ctx, db, Result{Walkover: true})
}

// record stores r with the series' sides as the bracket resolves them now:
// a playoff result locks its sides, so a later correction elsewhere never
// moves it to another team.
func (l located) record(ctx context.Context, db *sql.DB, r Result) error {
	a, b, err := l.sides()
	if err != nil {
		return err
	}
	return inTx(ctx, db, func(tx *sql.Tx) error {
		return l.writeResult(ctx, tx, a, b, r)
	})
}

// writeResult stores the series' result. It settles every president's word
// on the series, its time's too: none can change once a result is in. A
// playoff result also locks the bracket's rank slots: every one it resolves
// now is stored, so a late regular season correction moves the standings,
// never the playoffs. The semifinal winner's slot is locked only by the
// final's own result: l resolved it before this write, so a semifinal
// correction would lock the old winner.
func (l located) writeResult(ctx context.Context, tx *sql.Tx, a, b int64, r Result) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE series SET team_a_id = ?, team_b_id = ?, score_a = ?, score_b = ?, walkover = ? WHERE id = ?`,
		a, b, r.ScoreA, r.ScoreB, r.Walkover, l.series.ID); err != nil {
		return err
	}
	if _, _, playoff := PlayoffSlots(l.stage.Kind); playoff {
		for _, st := range l.season.Stages {
			_, slotB, playoff := PlayoffSlots(st.Kind)
			if !playoff {
				continue
			}
			for _, s := range st.Series {
				lockB := s.TeamB
				if slotB == SlotSemifinalWinner {
					lockB = 0
				}
				if _, err := tx.ExecContext(ctx, `
					UPDATE series SET team_a_id = COALESCE(team_a_id, NULLIF(?, 0)),
						team_b_id = COALESCE(team_b_id, NULLIF(?, 0))
					WHERE id = ?`, s.TeamA, lockB, s.ID); err != nil {
					return err
				}
			}
		}
	}
	return clearConfirmations(ctx, tx, l.series.ID, "")
}

// ClearResult removes the series' result. The final also releases its
// semifinal winner's side, which only its result locked; with no playoff
// result left, every playoff series releases its sides too (writeResult
// locked them), and the bracket resolves them again.
func ClearResult(ctx context.Context, db *sql.DB, seriesID int64) error {
	l, err := locate(ctx, db, seriesID)
	if err != nil {
		return err
	}
	_, slotB, playoff := PlayoffSlots(l.stage.Kind)
	return inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			UPDATE series SET score_a = NULL, score_b = NULL, walkover = 0,
				team_b_id = CASE WHEN ? THEN NULL ELSE team_b_id END
			WHERE id = ?`, slotB == SlotSemifinalWinner, seriesID); err != nil {
			return err
		}
		if playoff {
			if _, err := tx.ExecContext(ctx, `
				UPDATE series SET team_a_id = NULL, team_b_id = NULL
				WHERE stage_id IN (SELECT id FROM stages WHERE season_id = ?1 AND kind <> 'round')
				  AND NOT EXISTS (SELECT 1 FROM series se JOIN stages st ON st.id = se.stage_id
					WHERE st.season_id = ?1 AND st.kind <> 'round' AND se.score_a IS NOT NULL)`,
				l.season.ID); err != nil {
				return err
			}
		}
		return clearConfirmations(ctx, tx, seriesID, "")
	})
}

// PresidentTeam returns the team the user presides this season: the
// player linked to the user holds its approved president entry.
func PresidentTeam(ctx context.Context, db *sql.DB, userID int64) (int64, error) {
	season, err := CurrentSeasonID(ctx, db)
	if errors.Is(err, ErrNoSeason) {
		return 0, ErrNotPresident
	}
	if err != nil {
		return 0, err
	}
	var teamID int64
	err = db.QueryRowContext(ctx, `
		SELECT r.team_id FROM roster_entries r
		JOIN players p ON p.id = r.player_id
		JOIN teams t ON t.id = r.team_id
		WHERE p.user_id = ? AND r.is_president = 1 AND r.status = 'approved' AND t.season_id = ?
		ORDER BY r.team_id LIMIT 1`, userID, season).Scan(&teamID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotPresident
	}
	return teamID, err
}

// Confirm records the word of teamID's president, userID, on the series'
// agreed time (at) or result (scoreA, scoreB), as kind says. When the other
// president already confirmed the same value it is official at once and
// both confirmations go; official reports that. A series with a result
// takes neither: a correction is the admin's.
func Confirm(ctx context.Context, db *sql.DB, userID, teamID, seriesID int64, kind ConfirmKind,
	at time.Time, scoreA, scoreB int, now time.Time) (official bool, err error) {
	l, err := locate(ctx, db, seriesID)
	if err != nil {
		return false, err
	}
	a, b, err := l.sides()
	if err != nil {
		return false, err
	}
	if teamID != a && teamID != b {
		return false, ErrNotInSeries
	}
	if l.series.Result != nil {
		return false, ErrResultRecorded
	}
	var (
		scheduled        sql.NullString
		scoreAV, scoreBV sql.NullInt64
		r                Result
	)
	switch kind {
	case ConfirmSchedule:
		if err := l.inWeek(at); err != nil {
			return false, err
		}
		scheduled = sql.NullString{String: Instant(at), Valid: true}
	case ConfirmResult:
		if r, err = l.played(scoreA, scoreB); err != nil {
			return false, err
		}
		scoreAV = sql.NullInt64{Int64: int64(scoreA), Valid: true}
		scoreBV = sql.NullInt64{Int64: int64(scoreB), Valid: true}
	default:
		return false, fmt.Errorf("league: unknown confirmation kind %q", kind)
	}
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO series_confirmations (series_id, team_id, kind, scheduled_at, score_a, score_b, user_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (series_id, team_id, kind) DO UPDATE SET
				scheduled_at = excluded.scheduled_at, score_a = excluded.score_a, score_b = excluded.score_b,
				user_id = excluded.user_id, created_at = excluded.created_at`,
			seriesID, teamID, kind, scheduled, scoreAV, scoreBV, userID, Instant(now)); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM series_confirmations
				WHERE series_id = ? AND kind = ? AND team_id <> ?
				  AND scheduled_at IS ? AND score_a IS ? AND score_b IS ?)`,
			seriesID, kind, teamID, scheduled, scoreAV, scoreBV).Scan(&official); err != nil || !official {
			return err
		}
		if kind == ConfirmSchedule {
			return writeSchedule(ctx, tx, seriesID, at)
		}
		return l.writeResult(ctx, tx, a, b, r)
	})
	return official, err
}

// clearConfirmations deletes the series' confirmations of kind, or of every
// kind when kind is empty.
func clearConfirmations(ctx context.Context, tx *sql.Tx, seriesID int64, kind ConfirmKind) error {
	_, err := tx.ExecContext(ctx,
		`DELETE FROM series_confirmations WHERE series_id = ?1 AND (?2 = '' OR kind = ?2)`, seriesID, kind)
	return err
}

// Confirmations returns the current season's confirmations waiting for the
// other president, or for an admin when the two differ, by series.
func Confirmations(ctx context.Context, db *sql.DB) ([]Confirmation, error) {
	season, err := CurrentSeasonID(ctx, db)
	if errors.Is(err, ErrNoSeason) {
		return []Confirmation{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT c.series_id, c.team_id, c.kind, c.scheduled_at, c.score_a, c.score_b, c.created_at
		FROM series_confirmations c
		JOIN series se ON se.id = c.series_id
		JOIN stages st ON st.id = se.stage_id
		WHERE st.season_id = ?
		ORDER BY st.starts_on, c.series_id, c.kind, c.team_id`, season)
	if err != nil {
		return nil, fmt.Errorf("load confirmations: %w", err)
	}
	defer rows.Close()
	out := []Confirmation{}
	for rows.Next() {
		var (
			c              Confirmation
			scheduled      sql.NullString
			scoreA, scoreB sql.NullInt64
		)
		if err := rows.Scan(&c.SeriesID, &c.TeamID, &c.Kind, &scheduled, &scoreA, &scoreB, &c.CreatedAt); err != nil {
			return nil, err
		}
		if scheduled.Valid {
			c.ScheduledAt = &scheduled.String
		}
		if scoreA.Valid {
			a, b := int(scoreA.Int64), int(scoreB.Int64)
			c.ScoreA, c.ScoreB = &a, &b
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// TeamConfirmations returns the confirmations on the series of a team, its
// own and its opponents'. The team's series come from the bracket: an
// unplayed playoff series stores no sides.
func TeamConfirmations(ctx context.Context, db *sql.DB, teamID int64) ([]Confirmation, error) {
	season, err := LoadCurrentSeason(ctx, db)
	if errors.Is(err, ErrNoSeason) {
		return []Confirmation{}, nil
	}
	if err != nil {
		return nil, err
	}
	ResolveBracket(season.Stages, Standings(season.Teams, season.Stages))
	plays := map[int64]bool{}
	for _, st := range season.Stages {
		for _, s := range st.Series {
			if s.TeamA == teamID || s.TeamB == teamID {
				plays[s.ID] = true
			}
		}
	}
	all, err := Confirmations(ctx, db)
	if err != nil {
		return nil, err
	}
	out := []Confirmation{}
	for _, c := range all {
		if plays[c.SeriesID] || c.TeamID == teamID {
			out = append(out, c)
		}
	}
	return out, nil
}

// CompetitionRunning reports whether now falls between the first stage's
// Monday and the end of the final's week.
func (s Season) CompetitionRunning(now time.Time) bool {
	if len(s.Stages) == 0 {
		return false
	}
	first, last := s.Stages[0], s.Stages[len(s.Stages)-1] // calendar order
	return !now.Before(first.StartsOn) && now.Before(last.Closes())
}

// AuditEntry is one write from the panels: who, what, when.
type AuditEntry struct {
	ID        int64           `json:"id"`
	User      AuditUser       `json:"user"`
	Action    string          `json:"action"`  // e.g. series.result
	Subject   string          `json:"subject"` // e.g. series:12
	Detail    json.RawMessage `json:"detail"`  // the values written
	CreatedAt string          `json:"createdAt"`
}

// AuditUser names who wrote.
type AuditUser struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Audit records a write by the user in the current season's log. detail is
// marshalled to JSON.
func Audit(ctx context.Context, db *sql.DB, userID int64, action, subject string, detail any, now time.Time) error {
	season, err := CurrentSeasonID(ctx, db)
	if err != nil {
		return err
	}
	return audit(ctx, db, season, userID, action, subject, detail, now)
}

// execer is the database or a transaction.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// audit records a write in the season's log through ex, so a write can log
// itself in its own transaction.
func audit(ctx context.Context, ex execer, season, userID int64, action, subject string, detail any, now time.Time) error {
	raw, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = ex.ExecContext(ctx, `
		INSERT INTO audit_log (season_id, user_id, action, subject, detail, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		season, userID, action, subject, string(raw), Instant(now))
	return err
}

// AuditLog returns the current season's latest limit entries, newest first.
func AuditLog(ctx context.Context, db *sql.DB, limit int) ([]AuditEntry, error) {
	season, err := CurrentSeasonID(ctx, db)
	if errors.Is(err, ErrNoSeason) {
		return []AuditEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT a.id, a.user_id, u.name, a.action, a.subject, a.detail, a.created_at
		FROM audit_log a JOIN users u ON u.id = a.user_id
		WHERE a.season_id = ?
		ORDER BY a.id DESC LIMIT ?`, season, limit)
	if err != nil {
		return nil, fmt.Errorf("load audit log: %w", err)
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var (
			e      AuditEntry
			detail string
		)
		if err := rows.Scan(&e.ID, &e.User.ID, &e.User.Name, &e.Action, &e.Subject, &detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Detail = json.RawMessage(detail)
		out = append(out, e)
	}
	return out, rows.Err()
}

// inTx runs fn in a transaction and commits it when fn succeeds. The
// database has one connection: fn must query through tx only.
func inTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Instant formats t like every stored instant: RFC 3339 UTC, whole seconds,
// so text comparison is time order.
func Instant(t time.Time) string { return t.UTC().Format(time.RFC3339) }
