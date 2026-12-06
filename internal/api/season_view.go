package api

import (
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// JSON shape of GET /api/season. Mirrored by web/src/api.ts.

type seasonView struct {
	Slug       string         `json:"slug"`
	Name       string         `json:"name"`
	Timezone   string         `json:"timezone"`
	ReserveDay string         `json:"reserveDay,omitempty"`
	Breaks     []breakView    `json:"breaks"`
	Progress   progressView   `json:"progress"`
	Teams      []teamView     `json:"teams"` // in standings order
	Standings  []standingView `json:"standings"`
	Stages     []stageView    `json:"stages"`
}

type breakView struct {
	StartsOn string `json:"startsOn"`
	EndsOn   string `json:"endsOn"`
}

type progressView struct {
	Closed int `json:"closed"`
	Total  int `json:"total"`
}

type teamView struct {
	ID        int64        `json:"id"`
	Tag       string       `json:"tag"`
	Name      string       `json:"name"`
	Color     string       `json:"color"`
	TextColor string       `json:"textColor"`
	LogoURL   *string      `json:"logoUrl"`   // the team's image (teamlogos.go); null: none
	Withdrawn bool         `json:"withdrawn"` // removed during the season (teams.go): its results stand
	Roster    []rosterView `json:"roster"`
}

type rosterView struct {
	PlayerID  int64  `json:"playerId"`
	Nickname  string `json:"nickname"`
	Position  string `json:"position,omitempty"`
	President bool   `json:"president"`
}

type standingView struct {
	TeamID        int64  `json:"teamId"`
	Rank          int    `json:"rank"`
	Played        int    `json:"played"`
	Won           int    `json:"won"`
	Lost          int    `json:"lost"`
	GamesWon      int    `json:"gamesWon"`
	GamesLost     int    `json:"gamesLost"`
	GameDiff      int    `json:"gameDiff"`
	Points        int    `json:"points"`
	Qualification string `json:"qualification"`
}

type stageView struct {
	ID             int64        `json:"id"`
	Kind           string       `json:"kind"`
	Number         int          `json:"number"`
	BestOf         int          `json:"bestOf"`
	StartsOn       string       `json:"startsOn"`
	SchedulingEnds string       `json:"schedulingEnds"`
	WeekendStarts  string       `json:"weekendStarts"`
	WeekendEnds    string       `json:"weekendEnds"`
	Series         []seriesView `json:"series"`
}

type seriesView struct {
	ID          int64      `json:"id"`
	TeamA       *int64     `json:"teamA"`
	TeamB       *int64     `json:"teamB"`
	SlotA       string     `json:"slotA,omitempty"`
	SlotB       string     `json:"slotB,omitempty"`
	ScheduledAt *time.Time `json:"scheduledAt"`
	Status      string     `json:"status"`
	ScoreA      *int       `json:"scoreA"`
	ScoreB      *int       `json:"scoreB"`
	WinnerID    *int64     `json:"winnerId"`
	Games       int        `json:"games"` // championship games entered: the game page has something to show
}

func newSeasonView(s league.Season, now time.Time) (seasonView, error) {
	standings := league.Standings(s.Teams, s.Stages)
	league.ResolveBracket(s.Stages, standings)
	closed, total := league.RegularSeasonProgress(s.Stages)

	v := seasonView{
		Slug:      s.Slug,
		Name:      s.Name,
		Timezone:  s.Location.String(),
		Breaks:    make([]breakView, 0, len(s.Breaks)),
		Progress:  progressView{Closed: closed, Total: total},
		Teams:     make([]teamView, 0, len(s.Teams)),
		Standings: make([]standingView, 0, len(standings)),
		Stages:    make([]stageView, 0, len(s.Stages)),
	}
	if !s.ReserveDay.IsZero() {
		v.ReserveDay = date(s.ReserveDay)
	}
	for _, b := range s.Breaks {
		v.Breaks = append(v.Breaks, breakView{StartsOn: date(b.StartsOn), EndsOn: date(b.EndsOn)})
	}
	for _, t := range league.InStandings(s.Teams, standings) {
		text, err := league.TagTextColor(t.Color)
		if err != nil {
			return seasonView{}, err
		}
		tv := teamView{ID: t.ID, Tag: t.Tag, Name: t.Name, Color: t.Color, TextColor: text, LogoURL: league.TeamLogoURL(t.ID, t.LogoVersion),
			Withdrawn: t.Withdrawn, Roster: make([]rosterView, 0, len(t.Roster))}
		for _, r := range t.Roster {
			tv.Roster = append(tv.Roster, rosterView{
				PlayerID: r.PlayerID, Nickname: r.Nickname, Position: string(r.Position), President: r.President,
			})
		}
		v.Teams = append(v.Teams, tv)
	}
	for _, st := range standings {
		v.Standings = append(v.Standings, standingView{
			TeamID: st.TeamID, Rank: st.Rank, Played: st.Played, Won: st.Won, Lost: st.Lost,
			GamesWon: st.GamesWon, GamesLost: st.GamesLost, GameDiff: st.GameDiff(), Points: st.Points(),
			Qualification: string(st.Qualification()),
		})
	}
	for _, st := range s.Stages {
		v.Stages = append(v.Stages, newStageView(st, now))
	}
	return v, nil
}

func newStageView(st league.Stage, now time.Time) stageView {
	v := stageView{
		ID: st.ID, Kind: string(st.Kind), Number: st.Number, BestOf: st.BestOf,
		StartsOn:       date(st.StartsOn),
		SchedulingEnds: date(st.SchedulingEnds()),
		WeekendStarts:  date(st.WeekendStarts()),
		WeekendEnds:    date(st.WeekendEnds()),
		Series:         make([]seriesView, 0, len(st.Series)),
	}
	slotA, slotB, playoff := league.PlayoffSlots(st.Kind)
	for _, s := range st.Series {
		sv := seriesView{
			ID:       s.ID,
			TeamA:    orNull(s.TeamA),
			TeamB:    orNull(s.TeamB),
			Status:   string(s.Status(st, now)),
			WinnerID: orNull(s.Winner()),
			Games:    s.Games,
		}
		if playoff {
			sv.SlotA, sv.SlotB = string(slotA), string(slotB)
		}
		if !s.ScheduledAt.IsZero() {
			at := s.ScheduledAt.UTC()
			sv.ScheduledAt = &at
		}
		if s.Result != nil {
			sv.ScoreA, sv.ScoreB = &s.Result.ScoreA, &s.Result.ScoreB
		}
		v.Series = append(v.Series, sv)
	}
	return v
}

func date(t time.Time) string { return t.Format(time.DateOnly) }

// orNull is a pointer to v, nil for its zero value.
func orNull[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}
