package league

import (
	"cmp"
	"slices"
)

const pointsPerWin = 1

// Qualification is the playoff spot a rank leads to.
type Qualification string

const (
	QualifiesFinal     Qualification = "final"
	QualifiesSemifinal Qualification = "semifinal"
	Eliminated         Qualification = "eliminated"
)

// Rank 1 goes straight to the final; ranks 2 and 3 play the semifinal.
const (
	finalSpots     = 1
	semifinalSpots = 2
)

type Standing struct {
	TeamID    int64
	Rank      int
	Played    int
	Won       int
	Lost      int
	GamesWon  int
	GamesLost int
}

func (s Standing) Points() int   { return s.Won * pointsPerWin }
func (s Standing) GameDiff() int { return s.GamesWon - s.GamesLost }

func (s Standing) Qualification() Qualification {
	switch {
	case s.Rank <= finalSpots:
		return QualifiesFinal
	case s.Rank <= finalSpots+semifinalSpots:
		return QualifiesSemifinal
	default:
		return Eliminated
	}
}

func (s *Standing) record(won, lost int) {
	s.Played++
	s.GamesWon += won
	s.GamesLost += lost
	if won > lost {
		s.Won++
	} else {
		s.Lost++
	}
}

// Standings ranks the teams on regular season results. Order: points →
// head-to-head points among teams level on points → game difference →
// games won → tag. The tag only keeps the order stable until the league
// settles its final tiebreaker (docs/league_rules.md, open question 2).
// Head-to-head is a key, not a pairwise comparison, so a three-way cycle
// (A beat B, B beat C, C beat A) still sorts consistently.
func Standings(teams []Team, stages []Stage) []Standing {
	rows := make(map[int64]*Standing, len(teams))
	tags := make(map[int64]string, len(teams))
	for _, t := range teams {
		rows[t.ID] = &Standing{TeamID: t.ID}
		tags[t.ID] = t.Tag
	}

	var closed []Series
	for _, st := range stages {
		if st.Kind != StageRound {
			continue
		}
		for _, s := range st.Series {
			if s.Result == nil {
				continue
			}
			closed = append(closed, s)
			rows[s.TeamA].record(s.Result.ScoreA, s.Result.ScoreB)
			rows[s.TeamB].record(s.Result.ScoreB, s.Result.ScoreA)
		}
	}

	headToHead := make(map[int64]int)
	for _, s := range closed {
		if rows[s.TeamA].Points() == rows[s.TeamB].Points() {
			headToHead[s.Winner()] += pointsPerWin
		}
	}

	out := make([]Standing, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b Standing) int {
		return cmp.Or(
			cmp.Compare(b.Points(), a.Points()),
			cmp.Compare(headToHead[b.TeamID], headToHead[a.TeamID]),
			cmp.Compare(b.GameDiff(), a.GameDiff()),
			cmp.Compare(b.GamesWon, a.GamesWon),
			cmp.Compare(tags[a.TeamID], tags[b.TeamID]),
		)
	})
	for i := range out {
		out[i].Rank = i + 1
	}
	return out
}

// InStandings returns the teams in the order of standings, the order every
// list of the season's teams follows (GET /api/season, GET /api/players).
func InStandings(teams []Team, standings []Standing) []Team {
	byID := make(map[int64]Team, len(teams))
	for _, t := range teams {
		byID[t.ID] = t
	}
	out := make([]Team, 0, len(standings))
	for _, st := range standings {
		out = append(out, byID[st.TeamID])
	}
	return out
}

// RegularSeasonProgress counts closed and total regular season series.
func RegularSeasonProgress(stages []Stage) (closed, total int) {
	for _, st := range stages {
		if st.Kind != StageRound {
			continue
		}
		for _, s := range st.Series {
			total++
			if s.Result != nil {
				closed++
			}
		}
	}
	return closed, total
}
