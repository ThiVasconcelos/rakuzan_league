package league

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// An admin changes who plays whom in a regular season round
// (docs/league_rules.md, Changing a round's pairings).

// Refusals of a pairings change; the API answers each with its own code.
var (
	ErrStageNotFound   = errors.New("league: stage not found")
	ErrNotARound       = errors.New("league: playoff sides come from the standings")
	ErrInvalidPairings = errors.New("league: a round has teams ÷ 2 series, each team at most once, never itself")
	ErrHasResult       = errors.New("league: a series with a result keeps its teams")
	ErrHasBets         = errors.New("league: the tavern has bets on the series")
	ErrRepeatedMatchup = errors.New("league: another round already holds the matchup")
)

// Pairing is a series of a round as the admin wants it: an existing series
// by its id, or a new one with none.
type Pairing struct {
	SeriesID int64 `json:"id,omitempty"`
	TeamA    int64 `json:"teamA"`
	TeamB    int64 `json:"teamB"`
}

// Repeat is a matchup a pairings change takes that another round already
// holds.
type Repeat struct {
	SeriesID int64 `json:"seriesId"` // the series taking it; 0 for a new one
	TeamA    int64 `json:"teamA"`
	TeamB    int64 `json:"teamB"`
	StageID  int64 `json:"stageId"` // the round that holds the matchup
	Round    int   `json:"round"`
	HeldBy   int64 `json:"heldBy"` // its series
}

// RepeatError is ErrRepeatedMatchup with the repeats.
type RepeatError struct{ Repeats []Repeat }

func (e *RepeatError) Error() string {
	return fmt.Sprintf("%v: %d", ErrRepeatedMatchup, len(e.Repeats))
}

func (e *RepeatError) Unwrap() error { return ErrRepeatedMatchup }

// same reports whether two series sides are the same matchup, in either
// order.
func same(a, b, c, d int64) bool { return a == c && b == d || a == d && b == c }

// SetPairings makes round, as userID, the regular season round stageID's
// series: a pairing with an id sets that series' teams, one without adds a
// series, and a series of the round left out is removed. The round must
// have ⌊teams ÷ 2⌋ series, every team in at most one, never against itself
// (ErrInvalidPairings): with an odd number of teams one has a bye. A
// withdrawn team's series stays as it is and its opponent is paired no
// further (checkRound). A series
// given its two teams in the other order is unchanged — the order means
// nothing, sides are drawn per game. A series with a result keeps its
// teams and stays (ErrHasResult); one the tavern took bets on stays
// (ErrHasBets): its ledger rows cannot go. A changed or new series taking
// a matchup another round holds is refused with a *RepeatError unless
// confirmRepeat.
//
// In one transaction: a changed series gets its teams and loses its agreed
// time, its presidents' words, its leftover championship games and its
// tournament codes — all about another matchup; removed series go with all
// of that; every change gets an audit entry. The tavern refunds the bets on
// a team that left, and those against a player's own team that came in,
// when it settles the series (docs/tavern.md, Settlement).
func SetPairings(ctx context.Context, db *sql.DB, userID, stageID int64, round []Pairing,
	confirmRepeat bool, now time.Time) error {
	err := SeasonTx(ctx, db, func(tx *sql.Tx, season Season) error {
		i := slices.IndexFunc(season.Stages, func(st Stage) bool { return st.ID == stageID })
		if i < 0 {
			return ErrStageNotFound
		}
		stage := season.Stages[i]
		if stage.Kind != StageRound {
			return ErrNotARound
		}
		removed, err := checkRound(stage, season.Teams, round)
		if err != nil {
			return err
		}
		for _, s := range removed {
			if s.Result != nil {
				return ErrHasResult
			}
			var bets bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ledger WHERE series_id = ?)`, s.ID).
				Scan(&bets); err != nil {
				return err
			}
			if bets {
				return ErrHasBets
			}
		}

		var (
			writes  []Pairing // changed and new series
			before  = map[int64]Series{}
			repeats []Repeat
		)
		for _, p := range round {
			if p.SeriesID != 0 {
				s := stage.Series[slices.IndexFunc(stage.Series, func(s Series) bool { return s.ID == p.SeriesID })]
				if same(s.TeamA, s.TeamB, p.TeamA, p.TeamB) {
					continue
				}
				if s.Result != nil {
					return ErrHasResult
				}
				before[s.ID] = s
			}
			writes = append(writes, p)
			for _, other := range season.Stages {
				if other.Kind != StageRound || other.ID == stage.ID {
					continue
				}
				for _, o := range other.Series {
					if same(o.TeamA, o.TeamB, p.TeamA, p.TeamB) {
						repeats = append(repeats, Repeat{SeriesID: p.SeriesID, TeamA: p.TeamA, TeamB: p.TeamB,
							StageID: other.ID, Round: other.Number, HeldBy: o.ID})
					}
				}
			}
		}
		if len(repeats) > 0 && !confirmRepeat {
			return &RepeatError{Repeats: repeats}
		}

		logged := func(action string, series int64, detail map[string]int64) error {
			return audit(ctx, tx, season.ID, userID, action, fmt.Sprintf("series:%d", series), detail, now)
		}
		for _, s := range removed {
			// Its words, games, polls and book go with it (ON DELETE CASCADE).
			if _, err := tx.ExecContext(ctx, `DELETE FROM series WHERE id = ?`, s.ID); err != nil {
				return err
			}
			if err := logged("series.remove", s.ID, map[string]int64{"teamA": s.TeamA, "teamB": s.TeamB}); err != nil {
				return err
			}
		}
		for _, p := range writes {
			if p.SeriesID == 0 {
				res, err := tx.ExecContext(ctx,
					`INSERT INTO series (stage_id, team_a_id, team_b_id) VALUES (?, ?, ?)`, stage.ID, p.TeamA, p.TeamB)
				if err != nil {
					return err
				}
				id, err := res.LastInsertId()
				if err != nil {
					return err
				}
				if err := logged("series.add", id, map[string]int64{"teamA": p.TeamA, "teamB": p.TeamB}); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE series SET team_a_id = ?, team_b_id = ?, scheduled_at = NULL WHERE id = ?`,
				p.TeamA, p.TeamB, p.SeriesID); err != nil {
				return err
			}
			if err := clearConfirmations(ctx, tx, p.SeriesID, ""); err != nil {
				return err
			}
			// Its tournament codes go with its games: their lobbies admit the
			// old teams' players (docs/riot_data.md, Tournament codes).
			for _, table := range []string{"series_games", "tournament_codes"} {
				if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE series_id = ?`, p.SeriesID); err != nil {
					return err
				}
			}
			s := before[p.SeriesID]
			if err := logged("series.pairings", p.SeriesID, map[string]int64{
				"teamA": p.TeamA, "teamB": p.TeamB, "previousA": s.TeamA, "previousB": s.TeamB}); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, ErrNoSeason) {
		return ErrStageNotFound
	}
	return err
}

// checkRound checks round as the stage's series: each id only once and only
// of the stage's series, every team still playing in at most one, never
// against itself, and ⌊free ÷ 2⌋ series among the teams free to be paired.
// A series a withdrawn team was in stays as it is (its walkover stands) and
// takes its opponent out of the pairing; the other teams are free. It
// returns the stage's series round leaves out.
func checkRound(stage Stage, teams []Team, round []Pairing) (removed []Series, err error) {
	kept := map[int64]bool{}
	plays := map[int64]bool{}
	active := map[int64]bool{}
	for _, t := range teams {
		if !t.Withdrawn {
			active[t.ID] = true
		}
	}
	free := len(active)
	paired := 0
	for _, p := range round {
		if p.SeriesID != 0 {
			if kept[p.SeriesID] || !slices.ContainsFunc(stage.Series, func(s Series) bool { return s.ID == p.SeriesID }) {
				return nil, ErrInvalidPairings
			}
			kept[p.SeriesID] = true
		}
		withdrawn := !active[p.TeamA] || !active[p.TeamB]
		if withdrawn { // the stored series, as it is
			i := slices.IndexFunc(stage.Series, func(s Series) bool { return s.ID == p.SeriesID })
			if i < 0 || !same(stage.Series[i].TeamA, stage.Series[i].TeamB, p.TeamA, p.TeamB) {
				return nil, ErrInvalidPairings
			}
		} else {
			paired++
		}
		for _, team := range []int64{p.TeamA, p.TeamB} {
			if plays[team] || !slices.ContainsFunc(teams, func(t Team) bool { return t.ID == team }) {
				return nil, ErrInvalidPairings
			}
			plays[team] = true
			if withdrawn && active[team] {
				free--
			}
		}
	}
	if paired != free/2 {
		return nil, ErrInvalidPairings
	}
	for _, s := range stage.Series {
		if !kept[s.ID] {
			removed = append(removed, s)
		}
	}
	return removed, nil
}
