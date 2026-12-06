package league

import (
	"slices"
	"testing"
)

func played(a, b int64, scoreA, scoreB int) Series {
	return Series{TeamA: a, TeamB: b, Result: &Result{ScoreA: scoreA, ScoreB: scoreB}}
}

func doubleWalkover(a, b int64) Series {
	return Series{TeamA: a, TeamB: b, Result: &Result{Walkover: true}}
}

func round(series ...Series) Stage {
	return Stage{Kind: StageRound, BestOf: 3, Series: series}
}

var fourTeams = []Team{{ID: 1, Tag: "AAA"}, {ID: 2, Tag: "BBB"}, {ID: 3, Tag: "CCC"}, {ID: 4, Tag: "DDD"}}

func TestStandingsOrder(t *testing.T) {
	tests := []struct {
		name   string
		stages []Stage
		want   []int64
	}{
		{
			name: "no results: tag order",
			want: []int64{1, 2, 3, 4},
		},
		{
			name:   "points first, then game difference",
			stages: []Stage{round(played(4, 1, 2, 0))},
			want:   []int64{4, 2, 3, 1},
		},
		{
			// AAA and BBB both +1 game difference; BBB has more games won,
			// but AAA won the head-to-head.
			name:   "head-to-head beats games won",
			stages: []Stage{round(played(1, 2, 2, 1)), round(played(2, 3, 2, 0))},
			want:   []int64{1, 2, 4, 3},
		},
		{
			// AAA > BBB > CCC > AAA: head-to-head points are level, its game
			// difference decides: AAA +1, CCC 0, BBB -1.
			name:   "three-way cycle: head-to-head game difference",
			stages: []Stage{round(played(1, 2, 2, 0)), round(played(2, 3, 2, 1)), round(played(3, 1, 2, 1))},
			want:   []int64{1, 3, 2, 4},
		},
		{
			// Three teams on 2 points, each beat DDD. Among them CCC is +1,
			// BBB 0, AAA -1; overall BBB and CCC are both +2 and AAA 0, and
			// BBB would win on tag.
			name: "three-way tie: head-to-head game difference before the overall one",
			stages: []Stage{
				round(played(1, 2, 2, 1), played(3, 4, 2, 1)),
				round(played(2, 3, 2, 1), played(1, 4, 2, 1)),
				round(played(3, 1, 2, 0), played(2, 4, 2, 0)),
			},
			want: []int64{3, 2, 1, 4},
		},
		{
			// BBB and CCC are level on points but have not met yet: overall
			// game difference decides.
			name:   "teams that never met: overall game difference",
			stages: []Stage{round(played(2, 1, 2, 1), played(3, 4, 2, 0))},
			want:   []int64{3, 2, 1, 4},
		},
		{
			name:   "double walkover: both lose by the wins needed",
			stages: []Stage{round(doubleWalkover(1, 2), played(3, 4, 2, 1))},
			want:   []int64{3, 4, 1, 2},
		},
		{
			name: "playoff results don't count",
			stages: []Stage{
				round(played(2, 1, 2, 0)),
				{Kind: StageSemifinal, BestOf: 5, Series: []Series{played(1, 2, 3, 0)}},
			},
			want: []int64{2, 3, 4, 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Standings(fourTeams, tt.stages)
			ids := make([]int64, len(got))
			for i, s := range got {
				ids[i] = s.TeamID
				if s.Rank != i+1 {
					t.Errorf("team %d: rank %d at position %d", s.TeamID, s.Rank, i+1)
				}
			}
			if !slices.Equal(ids, tt.want) {
				t.Errorf("order = %v, want %v", ids, tt.want)
			}
			teams := InStandings(fourTeams, got)
			for i, team := range teams {
				ids[i] = team.ID
				if team.Tag == "" {
					t.Errorf("InStandings lost team %d", team.ID)
				}
			}
			if !slices.Equal(ids, tt.want) || len(teams) != len(tt.want) {
				t.Errorf("InStandings order = %v, want %v", ids, tt.want)
			}
		})
	}
}

func TestStandingsRecord(t *testing.T) {
	walkover := Series{TeamA: 1, TeamB: 2, Result: &Result{ScoreA: 0, ScoreB: 2, Walkover: true}}
	got := Standings(fourTeams, []Stage{round(walkover, played(3, 4, 1, 2)), round(played(2, 3, 2, 1))})

	want := Standing{TeamID: 2, Rank: 1, Played: 2, Won: 2, GamesWon: 4, GamesLost: 1}
	if got[0] != want {
		t.Errorf("leader = %+v, want %+v", got[0], want)
	}
	if got[0].Points() != 2 || got[0].GameDiff() != 3 {
		t.Errorf("points %d, game diff %d; want 2, 3", got[0].Points(), got[0].GameDiff())
	}
}

func TestDoubleWalkoverRecord(t *testing.T) {
	got := Standings(fourTeams, []Stage{round(doubleWalkover(1, 2))})
	for _, s := range got[2:] {
		if want := (Standing{TeamID: s.TeamID, Rank: s.Rank, Played: 1, Lost: 1, GamesLost: 2}); s != want {
			t.Errorf("after a double walkover = %+v, want %+v", s, want)
		}
	}
	if w := doubleWalkover(1, 2).Winner(); w != 0 {
		t.Errorf("double walkover winner = %d, want none", w)
	}
}

func TestQualification(t *testing.T) {
	want := map[int]Qualification{1: QualifiesFinal, 2: QualifiesSemifinal, 3: QualifiesSemifinal, 4: Eliminated, 6: Eliminated}
	for rank, q := range want {
		if got := (Standing{Rank: rank}).Qualification(); got != q {
			t.Errorf("rank %d: %s, want %s", rank, got, q)
		}
	}
}

func TestResolveBracket(t *testing.T) {
	playoffs := func(semifinal Series) []Stage {
		return []Stage{
			round(played(1, 2, 2, 0), played(3, 4, 2, 1)),
			round(played(1, 3, 2, 0), played(2, 4, 2, 0)),
			{Kind: StageSemifinal, BestOf: 5, Series: []Series{semifinal}},
			{Kind: StageFinal, BestOf: 5, Series: []Series{{}}},
		}
	}

	t.Run("waits for the regular season", func(t *testing.T) {
		stages := playoffs(Series{})
		stages[0].Series[0].Result = nil
		ResolveBracket(stages, Standings(fourTeams, stages))
		if s := stages[2].Series[0]; s.TeamA != 0 || s.TeamB != 0 {
			t.Errorf("semifinal resolved early: %d vs %d", s.TeamA, s.TeamB)
		}
	})

	t.Run("seeds 2nd vs 3rd, 1st waits in the final", func(t *testing.T) {
		stages := playoffs(Series{})
		ResolveBracket(stages, Standings(fourTeams, stages))
		// AAA 2-0, BBB 1-1 (+0), CCC 1-1 (-1), DDD 0-2.
		semi, final := stages[2].Series[0], stages[3].Series[0]
		if semi.TeamA != 2 || semi.TeamB != 3 {
			t.Errorf("semifinal = %d vs %d, want 2 vs 3", semi.TeamA, semi.TeamB)
		}
		if final.TeamA != 1 || final.TeamB != 0 {
			t.Errorf("final = %d vs %d, want 1 vs 0", final.TeamA, final.TeamB)
		}
	})

	t.Run("semifinal winner reaches the final", func(t *testing.T) {
		stages := playoffs(Series{Result: &Result{ScoreA: 1, ScoreB: 3}})
		ResolveBracket(stages, Standings(fourTeams, stages))
		if final := stages[3].Series[0]; final.TeamB != 3 {
			t.Errorf("final side B = %d, want 3", final.TeamB)
		}
	})

	t.Run("keeps sides already set", func(t *testing.T) {
		stages := playoffs(Series{TeamA: 4, TeamB: 1})
		ResolveBracket(stages, Standings(fourTeams, stages))
		if s := stages[2].Series[0]; s.TeamA != 4 || s.TeamB != 1 {
			t.Errorf("semifinal = %d vs %d, want 4 vs 1", s.TeamA, s.TeamB)
		}
	})

	t.Run("a withdrawn semifinal winner leaves the final's side open", func(t *testing.T) {
		teams := slices.Clone(fourTeams)
		teams[2].Withdrawn = true // CCC won the semifinal, then withdrew
		stages := playoffs(Series{TeamA: 2, TeamB: 3, Result: &Result{ScoreA: 1, ScoreB: 3}})
		ResolveBracket(stages, Standings(teams, stages))
		if final := stages[3].Series[0]; final.TeamA != 1 || final.TeamB != 0 {
			t.Errorf("final = %d vs %d, want 1 vs none", final.TeamA, final.TeamB)
		}
	})
}

// A withdrawn team keeps its results but ranks after every team still
// playing, with its own qualification, and the bracket skips it.
func TestStandingsWithdrawn(t *testing.T) {
	teams := slices.Clone(fourTeams)
	teams[0].Withdrawn = true // AAA won twice before withdrawing
	stages := []Stage{
		round(played(1, 2, 2, 0), played(3, 4, 2, 1)),
		round(played(1, 3, 2, 0), played(2, 4, 2, 1)),
		{Kind: StageSemifinal, BestOf: 5, Series: []Series{{}}},
		{Kind: StageFinal, BestOf: 5, Series: []Series{{}}},
	}
	got := Standings(teams, stages)
	var order []int64
	for _, s := range got {
		order = append(order, s.TeamID)
	}
	if want := []int64{2, 3, 4, 1}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	if last := got[3]; !last.Withdrawn || last.Rank != 4 || last.Won != 2 || last.Qualification() != Withdrawn {
		t.Errorf("withdrawn standing = %+v, want rank 4 with its 2 wins and qualification %q", last, Withdrawn)
	}
	if q := []Qualification{got[0].Qualification(), got[1].Qualification(), got[2].Qualification()}; !slices.Equal(q,
		[]Qualification{QualifiesFinal, QualifiesSemifinal, QualifiesSemifinal}) {
		t.Errorf("qualifications = %v", q)
	}
	ResolveBracket(stages, got)
	semifinal, final := stages[2].Series[0], stages[3].Series[0]
	if semifinal.TeamA != 3 || semifinal.TeamB != 4 || final.TeamA != 2 {
		t.Errorf("bracket: semifinal %d × %d, final %d × …; want 3 × 4 and 2", semifinal.TeamA, semifinal.TeamB, final.TeamA)
	}
}
