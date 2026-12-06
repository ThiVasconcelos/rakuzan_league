package league

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const dateLayout = time.DateOnly

// ErrNoSeason means the database has no season yet.
var ErrNoSeason = errors.New("no season")

// CurrentSeasonID returns the id of the current season: the most recently
// created one.
func CurrentSeasonID(ctx context.Context, db *sql.DB) (int64, error) {
	var id int64
	err := db.QueryRowContext(ctx, `SELECT id FROM seasons ORDER BY id DESC LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoSeason
	}
	if err != nil {
		return 0, fmt.Errorf("load season: %w", err)
	}
	return id, nil
}

// ErrTeamNotFound means a team id is not one of the current season's teams.
var ErrTeamNotFound = errors.New("team not found this season")

// SeasonTeam returns the current season's id when teamID is one of its
// teams still playing: ErrTeamNotFound otherwise, a database without a
// season included, and ErrTeamWithdrawn for a team that withdrew — the
// roster and image writes take it no further.
func SeasonTeam(ctx context.Context, db *sql.DB, teamID int64) (int64, error) {
	season, err := CurrentSeasonID(ctx, db)
	if errors.Is(err, ErrNoSeason) {
		return 0, ErrTeamNotFound
	}
	if err != nil {
		return 0, err
	}
	var withdrawn bool
	err = db.QueryRowContext(ctx,
		`SELECT withdrawn_at IS NOT NULL FROM teams WHERE id = ? AND season_id = ?`, teamID, season).Scan(&withdrawn)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, ErrTeamNotFound
	case err != nil:
		return 0, fmt.Errorf("find team %d: %w", teamID, err)
	case withdrawn:
		return 0, ErrTeamWithdrawn
	}
	return season, nil
}

// LoadCurrentSeason loads the current season with its teams, rosters,
// stages and series.
func LoadCurrentSeason(ctx context.Context, db *sql.DB) (Season, error) {
	id, err := CurrentSeasonID(ctx, db)
	if err != nil {
		return Season{}, err
	}
	var (
		s        = Season{ID: id}
		timezone string
		reserved sql.NullString
	)
	if err := db.QueryRowContext(ctx,
		`SELECT slug, name, timezone, reserve_day FROM seasons WHERE id = ?`, id,
	).Scan(&s.Slug, &s.Name, &timezone, &reserved); err != nil {
		return Season{}, fmt.Errorf("load season: %w", err)
	}
	if s.Location, err = time.LoadLocation(timezone); err != nil {
		return Season{}, fmt.Errorf("season %s: %w", s.Slug, err)
	}
	if reserved.Valid {
		if s.ReserveDay, err = time.ParseInLocation(dateLayout, reserved.String, s.Location); err != nil {
			return Season{}, fmt.Errorf("season %s reserve day: %w", s.Slug, err)
		}
	}
	if s.Breaks, err = loadBreaks(ctx, db, s); err != nil {
		return Season{}, err
	}
	if s.Teams, err = loadTeams(ctx, db, s.ID); err != nil {
		return Season{}, err
	}
	if s.Stages, err = loadStages(ctx, db, s); err != nil {
		return Season{}, err
	}
	return s, nil
}

func loadBreaks(ctx context.Context, db *sql.DB, s Season) ([]Break, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT starts_on, ends_on FROM season_breaks WHERE season_id = ? ORDER BY starts_on`, s.ID)
	if err != nil {
		return nil, fmt.Errorf("load breaks: %w", err)
	}
	defer rows.Close()
	var out []Break
	for rows.Next() {
		var starts, ends string
		if err := rows.Scan(&starts, &ends); err != nil {
			return nil, err
		}
		var b Break
		if b.StartsOn, err = time.ParseInLocation(dateLayout, starts, s.Location); err != nil {
			return nil, err
		}
		if b.EndsOn, err = time.ParseInLocation(dateLayout, ends, s.Location); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func loadTeams(ctx context.Context, db *sql.DB, seasonID int64) ([]Team, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT t.id, t.tag, t.name, t.color, COALESCE(l.version, ''), t.withdrawn_at IS NOT NULL,
		       p.id, p.nickname, r.position, r.is_president
		FROM teams t
		LEFT JOIN team_logos l ON l.team_id = t.id
		LEFT JOIN roster_entries r ON r.team_id = t.id AND r.status = 'approved' -- a proposal is not on the team yet
		LEFT JOIN players p ON p.id = r.player_id
		WHERE t.season_id = ?
		ORDER BY t.id`, seasonID)
	if err != nil {
		return nil, fmt.Errorf("load teams: %w", err)
	}
	defer rows.Close()

	var teams []Team
	for rows.Next() {
		var (
			t         Team
			playerID  sql.NullInt64
			nickname  sql.NullString
			position  sql.NullString
			president sql.NullBool
		)
		if err := rows.Scan(&t.ID, &t.Tag, &t.Name, &t.Color, &t.LogoVersion, &t.Withdrawn,
			&playerID, &nickname, &position, &president); err != nil {
			return nil, err
		}
		if len(teams) == 0 || teams[len(teams)-1].ID != t.ID {
			teams = append(teams, t)
		}
		if playerID.Valid {
			last := &teams[len(teams)-1]
			last.Roster = append(last.Roster, RosterEntry{
				PlayerID:  playerID.Int64,
				Nickname:  nickname.String,
				Position:  Position(position.String),
				President: president.Bool,
			})
		}
	}
	for i := range teams {
		slices.SortFunc(teams[i].Roster, func(a, b RosterEntry) int {
			return rosterOrder(a.Position, a.Nickname, b.Position, b.Nickname)
		})
	}
	return teams, rows.Err()
}

// rosterOrder is the order of a team's players wherever they are listed:
// by position, then by nickname ignoring case.
func rosterOrder(aPosition Position, aNickname string, bPosition Position, bNickname string) int {
	return cmp.Or(
		cmp.Compare(positionOrder(aPosition), positionOrder(bPosition)),
		cmp.Compare(strings.ToLower(aNickname), strings.ToLower(bNickname)),
	)
}

// positionOrder sorts unset positions last.
func positionOrder(p Position) int {
	if i := slices.Index(Positions, p); i >= 0 {
		return i
	}
	return len(Positions)
}

func loadStages(ctx context.Context, db *sql.DB, s Season) ([]Stage, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT st.id, st.kind, st.number, st.best_of, st.starts_on,
		       se.id, se.team_a_id, se.team_b_id, se.scheduled_at, se.score_a, se.score_b, se.walkover,
		       (SELECT COUNT(*) FROM series_games g WHERE g.series_id = se.id)
		FROM stages st
		LEFT JOIN series se ON se.stage_id = st.id
		WHERE st.season_id = ?
		ORDER BY st.starts_on, se.id`, s.ID)
	if err != nil {
		return nil, fmt.Errorf("load stages: %w", err)
	}
	defer rows.Close()

	var stages []Stage
	for rows.Next() {
		var (
			st             Stage
			startsOn       string
			seriesID       sql.NullInt64
			teamA, teamB   sql.NullInt64
			scheduledAt    sql.NullString
			scoreA, scoreB sql.NullInt64
			walkover       sql.NullBool
			games          sql.NullInt64
		)
		if err := rows.Scan(&st.ID, &st.Kind, &st.Number, &st.BestOf, &startsOn,
			&seriesID, &teamA, &teamB, &scheduledAt, &scoreA, &scoreB, &walkover, &games); err != nil {
			return nil, err
		}
		if len(stages) == 0 || stages[len(stages)-1].ID != st.ID {
			if st.StartsOn, err = time.ParseInLocation(dateLayout, startsOn, s.Location); err != nil {
				return nil, fmt.Errorf("stage %d: %w", st.ID, err)
			}
			stages = append(stages, st)
		}
		if !seriesID.Valid {
			continue
		}
		series := Series{ID: seriesID.Int64, TeamA: teamA.Int64, TeamB: teamB.Int64, Games: int(games.Int64)}
		if scheduledAt.Valid {
			if series.ScheduledAt, err = time.Parse(time.RFC3339, scheduledAt.String); err != nil {
				return nil, fmt.Errorf("series %d: %w", series.ID, err)
			}
		}
		if scoreA.Valid {
			series.Result = &Result{ScoreA: int(scoreA.Int64), ScoreB: int(scoreB.Int64), Walkover: walkover.Bool}
		}
		last := &stages[len(stages)-1]
		last.Series = append(last.Series, series)
	}
	return stages, rows.Err()
}
