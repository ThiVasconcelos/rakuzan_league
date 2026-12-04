package league

import (
	"testing"
	"time"
)

func TestSeriesStatus(t *testing.T) {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 12, 7, 0, 0, 0, 0, loc)
	stage := Stage{Kind: StageRound, BestOf: 3, StartsOn: monday}
	agreed := time.Date(2026, 12, 9, 21, 0, 0, 0, loc)
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, loc) }

	tests := []struct {
		name   string
		series Series
		now    time.Time
		want   SeriesStatus
	}{
		{"no time agreed, mid-week", Series{}, at(8, 12), StatusAwaitingSchedule},
		{"no time agreed, on the weekend", Series{}, at(13, 20), StatusAwaitingSchedule},
		{"agreed, before the time", Series{ScheduledAt: agreed}, at(9, 20), StatusScheduled},
		{"agreed, time passed", Series{ScheduledAt: agreed}, at(9, 22), StatusAwaitingResult},
		{"week over without result", Series{}, at(14, 0), StatusWalkoverOverdue},
		{"agreed, week over without result", Series{ScheduledAt: agreed}, at(14, 0), StatusWalkoverOverdue},
		{"finished", Series{Result: &Result{ScoreA: 2, ScoreB: 1}}, at(14, 0), StatusFinished},
		{"walkover", Series{Result: &Result{ScoreA: 0, ScoreB: 2, Walkover: true}}, at(14, 0), StatusWalkover},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.series.Status(stage, tt.now); got != tt.want {
				t.Errorf("Status() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestStageWeek(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	st := Stage{BestOf: 5, StartsOn: time.Date(2027, 1, 25, 0, 0, 0, 0, loc)}
	checks := []struct {
		name string
		got  time.Weekday
		want time.Weekday
	}{
		{"scheduling ends", st.SchedulingEnds().Weekday(), time.Friday},
		{"weekend starts", st.WeekendStarts().Weekday(), time.Saturday},
		{"weekend ends", st.WeekendEnds().Weekday(), time.Sunday},
		{"closes", st.Closes().Weekday(), time.Monday},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s on %s, want %s", c.name, c.got, c.want)
		}
	}
	if st.WinsNeeded() != 3 {
		t.Errorf("WinsNeeded() = %d, want 3", st.WinsNeeded())
	}
}
