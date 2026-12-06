package stats

import (
	"reflect"
	"testing"
)

func TestBadges(t *testing.T) {
	for _, tt := range []struct {
		name                   string
		deaths, kills, assists int
		values                 map[string]float64
		want                   []Badge
	}{
		{"nothing", 3, 2, 4, map[string]float64{"pentaKills": 0, "firstBlood": 0}, []Badge{}},
		{"no details", 0, 0, 0, nil, []Badge{}}, // deathless needs a takedown
		{"deathless", 0, 0, 1, nil, []Badge{{"deathless", 0}}},
		{"every badge, in order", 0, 12, 3, map[string]float64{"pentaKills": 2, "perfectGames": 1, "steals": 3, "firstBlood": 1},
			[]Badge{{"deathless", 0}, {"pentakill", 2}, {"perfectGame", 1}, {"objectiveSteal", 3}, {"firstBlood", 1}}},
		{"a typed scoreboard: deaths only", 0, 5, 9, nil, []Badge{{"deathless", 0}}},
	} {
		if got := badges(tt.deaths, tt.kills, tt.assists, tt.values); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
