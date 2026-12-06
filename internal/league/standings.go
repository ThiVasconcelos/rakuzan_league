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
	Withdrawn          Qualification = "withdrawn" // the team left the season (RemoveTeam)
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
	Withdrawn bool // ranked after every team still playing; takes no playoff slot
}

func (s Standing) Points() int   { return s.Won * pointsPerWin }
func (s Standing) GameDiff() int { return s.GamesWon - s.GamesLost }

func (s Standing) Qualification() Qualification {
	switch {
	case s.Withdrawn:
		return Withdrawn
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

// Standings ranks the teams on regular season results (docs/league_rules.md,
// Format). Order: points → a head-to-head mini-table among all the teams
// level on points (its points, then its game difference) → overall game
// difference → games won → tag. The tag only keeps the order stable where
// the rules call for an admin decision, which the site does not record.
// Head-to-head is a key, not a pairwise comparison, so a three-way cycle
// (A beat B, B beat C, C beat A) still sorts consistently. A withdrawn team
// keeps its results (its remaining series were walkovers) but ranks after
// every team still playing: it takes no playoff slot (Managing teams).
func Standings(teams []Team, stages []Stage) []Standing {
	rows := make(map[int64]*Standing, len(teams))
	tags := make(map[int64]string, len(teams))
	for _, t := range teams {
		rows[t.ID] = &Standing{TeamID: t.ID, Withdrawn: t.Withdrawn}
		tags[t.ID] = t.Tag
	}

	type games struct {
		s                        Series
		wonA, lostA, wonB, lostB int
	}
	var closed []games
	for _, st := range stages {
		if st.Kind != StageRound {
			continue
		}
		for _, s := range st.Series {
			if s.Result == nil {
				continue
			}
			g := games{s, s.Result.ScoreA, s.Result.ScoreB, s.Result.ScoreB, s.Result.ScoreA}
			if s.Result.DoubleWalkover() {
				g.lostA, g.lostB = st.WinsNeeded(), st.WinsNeeded()
			}
			closed = append(closed, g)
			rows[s.TeamA].record(g.wonA, g.lostA)
			rows[s.TeamB].record(g.wonB, g.lostB)
		}
	}

	// The mini-table: series between teams level on points.
	h2hPoints, h2hGames := make(map[int64]int), make(map[int64]int)
	for _, g := range closed {
		if rows[g.s.TeamA].Points() != rows[g.s.TeamB].Points() {
			continue
		}
		if w := g.s.Winner(); w != 0 {
			h2hPoints[w] += pointsPerWin
		}
		h2hGames[g.s.TeamA] += g.wonA - g.lostA
		h2hGames[g.s.TeamB] += g.wonB - g.lostB
	}

	out := make([]Standing, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b Standing) int {
		return cmp.Or(
			cmp.Compare(btoi(a.Withdrawn), btoi(b.Withdrawn)),
			cmp.Compare(b.Points(), a.Points()),
			cmp.Compare(h2hPoints[b.TeamID], h2hPoints[a.TeamID]),
			cmp.Compare(h2hGames[b.TeamID], h2hGames[a.TeamID]),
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

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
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
