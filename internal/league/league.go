// Package league holds the championship domain: seasons, teams, stages and
// series, plus the rules that derive statuses, standings and the bracket.
// Behavior spec: docs/league_rules.md.
package league

import "time"

type StageKind string

const (
	StageRound     StageKind = "round"
	StageSemifinal StageKind = "semifinal"
	StageFinal     StageKind = "final"
)

type Position string

// Positions in roster display order.
var Positions = []Position{"top", "jungle", "mid", "bot", "support", "substitute"}

type Season struct {
	ID         int64
	Slug       string
	Name       string
	Location   *time.Location
	ReserveDay time.Time // zero when there is none
	Breaks     []Break
	Teams      []Team
	Stages     []Stage
}

type Break struct {
	StartsOn time.Time
	EndsOn   time.Time
}

type Team struct {
	ID          int64
	Tag         string
	Name        string
	Color       string
	LogoVersion string // the team image's version (SetTeamLogo); empty without one
	Withdrawn   bool   // removed during the season (RemoveTeam): its results stand, it plays no more
	Roster      []RosterEntry
}

type RosterEntry struct {
	PlayerID  int64
	Nickname  string
	Position  Position // empty until the president sets it
	President bool
}

// Stage is one week, Monday to Sunday: presidents agree on a time Monday to
// Friday; without one, the series is mandatory on the weekend.
type Stage struct {
	ID       int64
	Kind     StageKind
	Number   int
	BestOf   int
	StartsOn time.Time // Monday 00:00 in the season timezone
	Series   []Series
}

func (st Stage) SchedulingEnds() time.Time { return st.StartsOn.AddDate(0, 0, 4) }
func (st Stage) WeekendStarts() time.Time  { return st.StartsOn.AddDate(0, 0, 5) }
func (st Stage) WeekendEnds() time.Time    { return st.StartsOn.AddDate(0, 0, 6) }

// Closes is the instant the stage week is over.
func (st Stage) Closes() time.Time { return st.StartsOn.AddDate(0, 0, 7) }

// WinsNeeded is the number of games that wins the series.
func (st Stage) WinsNeeded() int { return st.BestOf/2 + 1 }

type Series struct {
	ID          int64
	TeamA       int64     // 0 while a playoff slot is undecided
	TeamB       int64     // 0 while a playoff slot is undecided
	ScheduledAt time.Time // zero until the presidents agree on a time
	Result      *Result
	Games       int // championship games entered (Games), for the game page's links
}

// Result is a closed series. A walkover is recorded with the forfeiting
// team on zero and the other on the wins needed; a double walkover (both
// teams did not show up, both lose) with both on zero.
type Result struct {
	ScoreA   int
	ScoreB   int
	Walkover bool
}

// DoubleWalkover reports whether neither team showed up: no winner, and
// each team loses by the wins needed.
func (r Result) DoubleWalkover() bool { return r.Walkover && r.ScoreA == r.ScoreB }

// Winner is the winning team's ID, or 0 while there is no result and after
// a double walkover.
func (s Series) Winner() int64 {
	switch {
	case s.Result == nil, s.Result.DoubleWalkover():
		return 0
	case s.Result.ScoreA > s.Result.ScoreB:
		return s.TeamA
	default:
		return s.TeamB
	}
}

type SeriesStatus string

const (
	StatusAwaitingSchedule SeriesStatus = "awaiting_schedule"
	StatusScheduled        SeriesStatus = "scheduled"
	StatusAwaitingResult   SeriesStatus = "awaiting_result"
	StatusWalkoverOverdue  SeriesStatus = "walkover_overdue"
	StatusFinished         SeriesStatus = "finished"
	StatusWalkover         SeriesStatus = "walkover"
)

// Status is where the series stands at instant now, within its stage week.
func (s Series) Status(st Stage, now time.Time) SeriesStatus {
	switch {
	case s.Result != nil && s.Result.Walkover:
		return StatusWalkover
	case s.Result != nil:
		return StatusFinished
	case !now.Before(st.Closes()):
		return StatusWalkoverOverdue
	case s.ScheduledAt.IsZero():
		return StatusAwaitingSchedule
	case now.Before(s.ScheduledAt):
		return StatusScheduled
	default:
		return StatusAwaitingResult
	}
}
