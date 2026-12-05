// Package mvp runs the community MVP polls: one per series, round and
// season. Spec: docs/league_rules.md (MVP).
//
// Polls are derived from the results: Sync opens and voids them, and every
// read and vote syncs first, so no admin action is needed.
package mvp

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Scope is what a poll elects the MVP of.
type Scope string

const (
	ScopeSeries Scope = "series"
	ScopeRound  Scope = "round"
	ScopeSeason Scope = "season"
)

// Duration is how long a poll stays open.
const Duration = 48 * time.Hour

var (
	ErrPollNotFound  = errors.New("mvp: poll not found")
	ErrPollClosed    = errors.New("mvp: poll closed")
	ErrNotACandidate = errors.New("mvp: not a candidate")
)

// Poll is a poll as the API returns it.
type Poll struct {
	ID       int64     `json:"id"`
	Scope    Scope     `json:"scope"`
	StageID  int64     `json:"stageId,omitempty"`  // the round, or the series' stage
	SeriesID int64     `json:"seriesId,omitempty"` // series scope only
	TeamIDs  []int64   `json:"teamIds"`            // whose players are candidates, ascending
	OpenedAt time.Time `json:"openedAt"`
	ClosesAt time.Time `json:"closesAt"`
	Closed   bool      `json:"closed"`
	MyVote   int64     `json:"myVote,omitempty"` // the viewer's candidate
	Result   *Result   `json:"result"`           // nil while open: partial results stay hidden
}

// Result is a closed poll's outcome.
type Result struct {
	Votes   int         `json:"votes"`   // every vote cast
	Winners []Candidate `json:"winners"` // the most voted, ties included; none without votes
}

// PollDetail is a poll with its ballot.
type PollDetail struct {
	Poll
	Candidates []Candidate `json:"candidates"`
}

// Candidate is a player on a ballot, with the team they played for.
type Candidate struct {
	PlayerID int64           `json:"playerId"`
	Nickname string          `json:"nickname"`
	Slug     string          `json:"slug"` // for the player page URL
	TeamID   int64           `json:"teamId"`
	Position league.Position `json:"position,omitempty"` // in the team now
	Votes    *int            `json:"votes,omitempty"`    // closed polls only
}

// subject is what a poll is about: a series, a round (its stage) or the
// season. IDs the scope does not use are zero.
type subject struct {
	scope         Scope
	stage, series int64
}

// ballot is a subject that has its result and its teams column: empty while
// a playoff series' sides are unknown, so it keeps a closed poll but opens
// none.
type ballot struct {
	subject
	teams string
}

// livePoll is a stored poll that is not void.
type livePoll struct {
	id int64
	subject
	teams    string
	closesAt time.Time
}

// leagueStateSQL is what Sync takes from the league about a season (?1),
// as one string: its teams, and every series' sides and result.
const leagueStateSQL = `
	SELECT (SELECT COALESCE(group_concat(id, ',' ORDER BY id), '') FROM teams WHERE season_id = ?1) || '|' ||
		COALESCE(group_concat(concat_ws(',', st.id, st.kind, quote(se.id), quote(se.team_a_id),
			quote(se.team_b_id), quote(se.score_a), quote(se.score_b), quote(se.walkover)), ';' ORDER BY st.id, se.id), '')
	FROM stages st LEFT JOIN series se ON se.stage_id = st.id
	WHERE st.season_id = ?1`

// errLeagueChanged means the league changed between loading the season and
// starting the transaction.
var errLeagueChanged = errors.New("mvp: league changed while loading")

// testHookSeasonLoaded, when set, runs between loading the season and
// starting the transaction.
var testHookSeasonLoaded func()

// Sync brings the current season's polls up to now. Repeating it changes
// nothing.
//
// A subject that qualifies gets a poll, open for Duration, with the
// approved roster entries of its teams as candidates:
//   - a series with a result that was played (not a walkover): both teams;
//   - a regular season round whose series all have results: the teams of
//     its played series, if any;
//   - the season, once the final has a result: every team.
//
// An open poll whose subject changed — it no longer qualifies, or its teams
// differ — is void, and the subject gets a new poll if it still
// qualifies. A correction that keeps the teams, such as a new score, leaves
// the poll alone. A closed poll stands, other teams included, until its
// subject loses its result: the result removed or turned into a walkover.
// Then it is void too, and the subject gets a new poll once it qualifies
// again.
func Sync(ctx context.Context, db *sql.DB, now time.Time) error {
	const attempts = 3
	for i := 1; ; i++ {
		err := syncOnce(ctx, db, now)
		if i == attempts || !errors.Is(err, errLeagueChanged) {
			return err
		}
	}
}

// syncOnce loads the season before its transaction, since the league loader
// needs the pool's only connection; if the league changed in between, it
// rolls back with errLeagueChanged. Without changes to make, it takes no
// write lock.
func syncOnce(ctx context.Context, db *sql.DB, now time.Time) error {
	seasonID, err := league.CurrentSeasonID(ctx, db)
	if errors.Is(err, league.ErrNoSeason) {
		return nil
	}
	if err != nil {
		return err
	}
	var loaded string
	if err := db.QueryRowContext(ctx, leagueStateSQL, seasonID).Scan(&loaded); err != nil {
		return fmt.Errorf("read league state: %w", err)
	}
	season, err := league.LoadCurrentSeason(ctx, db)
	if err != nil {
		return err
	}
	if season.ID != seasonID {
		return errLeagueChanged
	}
	if testHookSeasonLoaded != nil {
		testHookSeasonLoaded()
	}
	want := qualifying(season)
	live, err := livePolls(ctx, db, seasonID)
	if err != nil {
		return err
	}
	if void, open := plan(want, live, now); len(void) == 0 && len(open) == 0 {
		return nil
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRowContext(ctx, leagueStateSQL, seasonID).Scan(&current); err != nil {
		return fmt.Errorf("read league state: %w", err)
	}
	if current != loaded {
		return errLeagueChanged
	}
	if live, err = livePolls(ctx, tx, seasonID); err != nil { // another sync may have written since
		return err
	}
	void, open := plan(want, live, now)
	for _, id := range void {
		if _, err := tx.ExecContext(ctx, `UPDATE mvp_polls SET voided_at = ? WHERE id = ?`, stamp(now), id); err != nil {
			return fmt.Errorf("void poll %d: %w", id, err)
		}
	}
	for _, b := range open {
		var id int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO mvp_polls (season_id, scope, series_id, stage_id, teams, opened_at, closes_at)
			VALUES (?, ?, NULLIF(?, 0), NULLIF(?, 0), ?, ?, ?) RETURNING id`,
			seasonID, b.scope, b.series, b.stage, b.teams, stamp(now), stamp(now.Add(Duration)),
		).Scan(&id); err != nil {
			return fmt.Errorf("open %s poll: %w", b.scope, err)
		}
		// A player on two of the teams is listed once, with the first.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO mvp_candidates (poll_id, player_id, team_id)
			SELECT ?, player_id, MIN(team_id) FROM roster_entries
			WHERE status = 'approved' AND team_id IN (SELECT value FROM json_each(?))
			GROUP BY player_id`, id, b.teams); err != nil {
			return fmt.Errorf("list candidates of poll %d: %w", id, err)
		}
	}
	return tx.Commit()
}

// qualifying lists the subjects of season that have their result, in
// calendar order.
func qualifying(season league.Season) []ballot {
	league.ResolveBracket(season.Stages, league.Standings(season.Teams, season.Stages))
	var out []ballot
	for _, st := range season.Stages {
		var played []int64
		decided := len(st.Series) > 0
		for _, s := range st.Series {
			switch {
			case s.Result == nil:
				decided = false
			case !s.Result.Walkover:
				b := ballot{subject: subject{scope: ScopeSeries, series: s.ID}}
				if s.TeamA != 0 && s.TeamB != 0 { // playoff sides wait for the regular season
					b.teams = teamsColumn(s.TeamA, s.TeamB)
					played = append(played, s.TeamA, s.TeamB)
				}
				out = append(out, b)
			}
		}
		switch {
		case !decided:
		case st.Kind == league.StageRound && len(played) > 0:
			out = append(out, ballot{subject{scope: ScopeRound, stage: st.ID}, teamsColumn(played...)})
		case st.Kind == league.StageFinal && len(season.Teams) > 0:
			all := make([]int64, len(season.Teams))
			for i, t := range season.Teams {
				all[i] = t.ID
			}
			out = append(out, ballot{subject{scope: ScopeSeason}, teamsColumn(all...)})
		}
	}
	return out
}

// teamsColumn is the stored form of a poll's teams: the distinct IDs,
// ascending, as a JSON array. It sorts ids in place.
func teamsColumn(ids ...int64) string {
	slices.Sort(ids)
	b, _ := json.Marshal(slices.Compact(ids)) // a slice of numbers always encodes
	return string(b)
}

// plan returns the live polls to void and the subjects to open a poll for.
// An open poll stands while its subject has its result with the same teams;
// a closed one, while its subject has its result.
func plan(want []ballot, live []livePoll, now time.Time) (void []int64, open []ballot) {
	teams := make(map[subject]string, len(want))
	for _, b := range want {
		teams[b.subject] = b.teams
	}
	covered := map[subject]bool{}
	for _, p := range live {
		if t, ok := teams[p.subject]; ok && (!now.Before(p.closesAt) || t == p.teams) {
			covered[p.subject] = true
			continue
		}
		void = append(void, p.id)
	}
	for _, b := range want {
		if !covered[b.subject] && b.teams != "" {
			open = append(open, b)
		}
	}
	return void, open
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func livePolls(ctx context.Context, q querier, seasonID int64) ([]livePoll, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, scope, COALESCE(stage_id, 0), COALESCE(series_id, 0), teams, closes_at
		FROM mvp_polls WHERE season_id = ? AND voided_at IS NULL`, seasonID)
	if err != nil {
		return nil, fmt.Errorf("load polls: %w", err)
	}
	defer rows.Close()
	var out []livePoll
	for rows.Next() {
		var (
			p     livePoll
			until string
		)
		if err := rows.Scan(&p.id, &p.scope, &p.stage, &p.series, &p.teams, &until); err != nil {
			return nil, err
		}
		if p.closesAt, err = time.Parse(time.RFC3339, until); err != nil {
			return nil, fmt.Errorf("poll %d: %w", p.id, err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Polls syncs, then returns the current season's polls: the open ones,
// closing soonest first, then the closed ones, newest first. viewer is the
// signed-in user's ID, 0 when signed out.
func Polls(ctx context.Context, db *sql.DB, viewer int64, now time.Time) ([]Poll, error) {
	if err := Sync(ctx, db, now); err != nil {
		return nil, err
	}
	seasonID, err := league.CurrentSeasonID(ctx, db)
	if errors.Is(err, league.ErrNoSeason) {
		return []Poll{}, nil
	}
	if err != nil {
		return nil, err
	}
	polls, err := loadPolls(ctx, db, pollsOfSeasonSQL, seasonID, viewer, now)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(polls, func(a, b Poll) int {
		if a.Closed != b.Closed {
			if a.Closed {
				return 1
			}
			return -1
		}
		order := cmp.Or(a.ClosesAt.Compare(b.ClosesAt), cmp.Compare(a.ID, b.ID))
		if a.Closed {
			return -order
		}
		return order
	})
	for i := range polls {
		if !polls[i].Closed {
			continue
		}
		cands, err := candidates(ctx, db, polls[i].ID)
		if err != nil {
			return nil, err
		}
		tally(&polls[i], cands)
	}
	return polls, nil
}

// Get syncs, then returns a poll with its ballot. A void poll is not found.
func Get(ctx context.Context, db *sql.DB, id, viewer int64, now time.Time) (PollDetail, error) {
	if err := Sync(ctx, db, now); err != nil {
		return PollDetail{}, err
	}
	return get(ctx, db, id, viewer, now)
}

// Vote syncs, then records the user's vote in a poll, replacing their
// earlier one, and returns the poll. Any signed-in user votes; voting for
// yourself is allowed.
func Vote(ctx context.Context, db *sql.DB, pollID, userID, playerID int64, now time.Time) (PollDetail, error) {
	if err := Sync(ctx, db, now); err != nil {
		return PollDetail{}, err
	}
	if err := vote(ctx, db, pollID, userID, playerID, now); err != nil {
		return PollDetail{}, err
	}
	return get(ctx, db, pollID, userID, now)
}

func vote(ctx context.Context, db *sql.DB, pollID, userID, playerID int64, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var until string
	err = tx.QueryRowContext(ctx,
		`SELECT closes_at FROM mvp_polls WHERE id = ? AND voided_at IS NULL`, pollID).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPollNotFound
	}
	if err != nil {
		return err
	}
	closesAt, err := time.Parse(time.RFC3339, until)
	if err != nil {
		return fmt.Errorf("poll %d: %w", pollID, err)
	}
	if !now.Before(closesAt) {
		return ErrPollClosed
	}
	var candidate bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM mvp_candidates WHERE poll_id = ? AND player_id = ?)`,
		pollID, playerID).Scan(&candidate); err != nil {
		return err
	}
	if !candidate {
		return ErrNotACandidate
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO mvp_votes (poll_id, user_id, player_id, voted_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (poll_id, user_id) DO UPDATE SET player_id = excluded.player_id, voted_at = excluded.voted_at`,
		pollID, userID, playerID, stamp(now)); err != nil {
		return fmt.Errorf("vote: %w", err)
	}
	return tx.Commit()
}

func get(ctx context.Context, db *sql.DB, id, viewer int64, now time.Time) (PollDetail, error) {
	polls, err := loadPolls(ctx, db, pollByIDSQL, id, viewer, now)
	if err != nil {
		return PollDetail{}, err
	}
	if len(polls) == 0 {
		return PollDetail{}, ErrPollNotFound
	}
	d := PollDetail{Poll: polls[0]}
	if d.Candidates, err = candidates(ctx, db, id); err != nil {
		return PollDetail{}, err
	}
	tally(&d.Poll, d.Candidates)
	return d, nil
}

// Live polls with the viewer's (?1) vote; ?2 is the season or the poll ID.
const (
	pollSQL = `
		SELECT p.id, p.scope, COALESCE(p.stage_id, se.stage_id, 0), COALESCE(p.series_id, 0), p.teams,
			p.opened_at, p.closes_at,
			COALESCE((SELECT v.player_id FROM mvp_votes v WHERE v.poll_id = p.id AND v.user_id = ?1), 0)
		FROM mvp_polls p LEFT JOIN series se ON se.id = p.series_id
		WHERE p.voided_at IS NULL`
	pollsOfSeasonSQL = pollSQL + ` AND p.season_id = ?2`
	pollByIDSQL      = pollSQL + ` AND p.id = ?2`
)

func loadPolls(ctx context.Context, db *sql.DB, query string, arg, viewer int64, now time.Time) ([]Poll, error) {
	rows, err := db.QueryContext(ctx, query, viewer, arg)
	if err != nil {
		return nil, fmt.Errorf("load polls: %w", err)
	}
	defer rows.Close()
	out := []Poll{}
	for rows.Next() {
		var (
			p                  Poll
			teams, from, until string
		)
		if err := rows.Scan(&p.ID, &p.Scope, &p.StageID, &p.SeriesID, &teams, &from, &until, &p.MyVote); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(teams), &p.TeamIDs); err != nil {
			return nil, fmt.Errorf("poll %d teams: %w", p.ID, err)
		}
		if p.OpenedAt, err = time.Parse(time.RFC3339, from); err != nil {
			return nil, fmt.Errorf("poll %d: %w", p.ID, err)
		}
		if p.ClosesAt, err = time.Parse(time.RFC3339, until); err != nil {
			return nil, fmt.Errorf("poll %d: %w", p.ID, err)
		}
		p.Closed = !now.Before(p.ClosesAt)
		out = append(out, p)
	}
	return out, rows.Err()
}

// candidates returns a poll's ballot by team, then nickname, with every
// candidate's votes.
func candidates(ctx context.Context, db *sql.DB, pollID int64) ([]Candidate, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT c.player_id, pl.nickname, c.team_id, COALESCE(r.position, ''),
			(SELECT COUNT(*) FROM mvp_votes v WHERE v.poll_id = c.poll_id AND v.player_id = c.player_id)
		FROM mvp_candidates c
		JOIN players pl ON pl.id = c.player_id
		LEFT JOIN roster_entries r ON r.team_id = c.team_id AND r.player_id = c.player_id
		WHERE c.poll_id = ?
		ORDER BY c.team_id, pl.nickname`, pollID)
	if err != nil {
		return nil, fmt.Errorf("load candidates: %w", err)
	}
	defer rows.Close()
	out := []Candidate{}
	for rows.Next() {
		var (
			c     Candidate
			votes int
		)
		if err := rows.Scan(&c.PlayerID, &c.Nickname, &c.TeamID, &c.Position, &votes); err != nil {
			return nil, err
		}
		c.Slug, c.Votes = league.Slug(c.Nickname), &votes
		out = append(out, c)
	}
	return out, rows.Err()
}

// tally sets a closed poll's result from its candidates, or hides their
// votes while the poll is open.
func tally(p *Poll, cands []Candidate) {
	if !p.Closed {
		for i := range cands {
			cands[i].Votes = nil
		}
		return
	}
	r := &Result{Winners: []Candidate{}}
	most := 0
	for _, c := range cands {
		r.Votes += *c.Votes
		most = max(most, *c.Votes)
	}
	for _, c := range cands {
		if most > 0 && *c.Votes == most {
			r.Winners = append(r.Winners, c)
		}
	}
	p.Result = r
}

// stamp is an instant as stored.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }
