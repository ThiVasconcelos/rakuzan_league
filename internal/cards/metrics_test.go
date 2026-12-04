package cards

import (
	"encoding/json"
	"maps"
	"math"
	"testing"
)

// baseParticipant is a 30-minute participant with every field the cards
// read. Tests override fields on the returned map.
func baseParticipant(puuid string) map[string]any {
	return map[string]any{
		"puuid": puuid, "teamPosition": "MIDDLE", "championId": 1, "championName": "Annie", "win": false,
		"timePlayed": 1800, "kills": 6, "deaths": 3, "assists": 9, "pentaKills": 0,
		"totalDamageDealtToChampions": 30000, "totalTimeSpentDead": 90,
		"totalMinionsKilled": 240, "neutralMinionsKilled": 30, "goldEarned": 15000,
		"visionScore": 45, "detectorWardsPlaced": 6, "wardsKilled": 9,
		"gameEndedInEarlySurrender": false, "teamEarlySurrendered": false,
		"challenges": map[string]any{
			"killParticipation": 0.6, "teamDamagePercentage": 0.3,
			"laneMinionsFirst10Minutes": 80, "jungleCsBefore10Minutes": 4,
			"maxCsAdvantageOnLaneOpponent": 25, "laningPhaseGoldExpAdvantage": 1,
			"skillshotsHit": 60, "landSkillShotsEarlyGame": 12,
			"skillshotsDodged": 30, "dodgeSkillShotsSmallWindow": 15,
		},
	}
}

// matchJSON is a match-v5 detail; gameDuration differs from timePlayed to
// show per-minute metrics use the participant's time.
func matchJSON(t *testing.T, participants ...map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"metadata": map[string]any{"dataVersion": "2"},
		"info": map[string]any{
			"endOfGameResult": "GameComplete", "gameDuration": 2400, "queueId": 420,
			"participants": participants,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// withChallenges returns p with challenge keys set; a nil value deletes the
// key.
func withChallenges(p map[string]any, set map[string]any) map[string]any {
	c := maps.Clone(p["challenges"].(map[string]any))
	for k, v := range set {
		if v == nil {
			delete(c, k)
		} else {
			c[k] = v
		}
	}
	p["challenges"] = c
	return p
}

func metricIndex(t *testing.T, column string) int {
	t.Helper()
	for i, m := range metrics {
		if m.column == column {
			return i
		}
	}
	t.Fatalf("no metric %s", column)
	return -1
}

func TestMetrics(t *testing.T) {
	tests := []struct {
		column string
		want   float64
		// unknownWithout lists challenge keys whose absence makes the metric
		// unknown; empty for fields every participant carries.
		unknownWithout []string
	}{
		{"takedowns_per_min", 0.5, nil}, // (6 + 9) / 30 min
		{"kill_participation", 0.6, []string{"killParticipation"}},
		{"damage_per_min", 1000, nil},
		{"damage_share", 0.3, []string{"teamDamagePercentage"}},
		{"deaths_per_min", 0.1, nil},
		{"dead_share", 0.05, nil}, // 90 s of 1800 s
		{"cs_per_min", 9, nil},    // (240 + 30) / 30
		{"gold_per_min", 500, nil},
		{"vision_per_min", 1.5, nil},
		{"control_wards_per_min", 0.2, nil},
		{"wards_killed_per_min", 0.3, nil},
		{"cs_at_10", 84, []string{"laneMinionsFirst10Minutes", "jungleCsBefore10Minutes"}},
		{"max_cs_lead", 25, []string{"maxCsAdvantageOnLaneOpponent"}},
		{"laning_lead", 1, []string{"laningPhaseGoldExpAdvantage"}},
		{"skillshots_hit_per_min", 2, []string{"skillshotsHit"}},
		{"early_skillshots_hit", 12, []string{"landSkillShotsEarlyGame"}},
		{"skillshots_dodged_per_min", 1, []string{"skillshotsDodged"}},
		{"quick_dodges_per_min", 0.5, []string{"dodgeSkillShotsSmallWindow"}},
	}
	if len(tests) != len(metrics) {
		t.Fatalf("%d metric tests for %d metrics", len(tests), len(metrics))
	}
	value := func(t *testing.T, i int, p map[string]any) (float64, bool) {
		t.Helper()
		g := deriveGames("BR1_1", 420, false, matchJSON(t, p), []string{"me"})[0]
		if !g.usable {
			t.Fatal("game not usable")
		}
		return g.values[i].Float64, g.values[i].Valid
	}
	for _, tt := range tests {
		t.Run(tt.column, func(t *testing.T) {
			i := metricIndex(t, tt.column)
			got, ok := value(t, i, baseParticipant("me"))
			if !ok || math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("value = %v (known %v), want %v", got, ok, tt.want)
			}
			for _, key := range tt.unknownWithout {
				for _, missing := range []any{nil, "n/a"} { // absent, then not a number
					p := withChallenges(baseParticipant("me"), map[string]any{key: missing})
					if _, ok := value(t, i, p); ok {
						t.Errorf("known without %s (%v)", key, missing)
					}
				}
			}
			p := baseParticipant("me")
			delete(p, "challenges")
			_, ok = value(t, i, p)
			if wantKnown := len(tt.unknownWithout) == 0; ok != wantKnown {
				t.Errorf("without challenges: known = %v, want %v", ok, wantKnown)
			}
		})
	}
}

func TestDeriveGamesUsable(t *testing.T) {
	other := baseParticipant("other")
	tests := []struct {
		name   string
		remake bool // riot_matches.remake
		detail func(t *testing.T) []byte
		want   bool
	}{
		{"complete game", false, func(t *testing.T) []byte { return matchJSON(t, baseParticipant("me"), other) }, true},
		{"remake column", true, func(t *testing.T) []byte { return matchJSON(t, baseParticipant("me"), other) }, false},
		{"early surrender of another player", false, func(t *testing.T) []byte {
			o := baseParticipant("other")
			o["gameEndedInEarlySurrender"] = true
			return matchJSON(t, baseParticipant("me"), o)
		}, false},
		{"team early surrendered", false, func(t *testing.T) []byte {
			p := baseParticipant("me")
			p["teamEarlySurrendered"] = true
			return matchJSON(t, p, other)
		}, false},
		{"unfinished game", false, func(t *testing.T) []byte {
			var m map[string]any
			json.Unmarshal(matchJSON(t, baseParticipant("me")), &m)
			m["info"].(map[string]any)["endOfGameResult"] = "Abort_TooFewPlayers"
			b, _ := json.Marshal(m)
			return b
		}, false},
		{"no endOfGameResult", false, func(t *testing.T) []byte {
			var m map[string]any
			json.Unmarshal(matchJSON(t, baseParticipant("me")), &m)
			delete(m["info"].(map[string]any), "endOfGameResult")
			b, _ := json.Marshal(m)
			return b
		}, true},
		{"account not in the game", false, func(t *testing.T) []byte { return matchJSON(t, other) }, false},
		{"no time played", false, func(t *testing.T) []byte {
			p := baseParticipant("me")
			p["timePlayed"] = 0
			return matchJSON(t, p)
		}, false},
		{"unreadable detail", false, func(t *testing.T) []byte { return []byte("{") }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := deriveGames("BR1_1", 420, tt.remake, tt.detail(t), []string{"me"})[0]
			if g.usable != tt.want {
				t.Errorf("usable = %v, want %v", g.usable, tt.want)
			}
			if args := g.args(); len(args) != len(statusColumns)+len(inputColumns)+len(metrics) {
				t.Errorf("%d insert arguments", len(args))
			}
		})
	}
}

func TestDeriveGamesPosition(t *testing.T) {
	tests := []struct{ teamPosition, want string }{
		{"TOP", "top"}, {"JUNGLE", "jungle"}, {"MIDDLE", "mid"}, {"BOTTOM", "bot"}, {"UTILITY", "support"},
		{"", ""}, {"Invalid", ""},
	}
	for _, tt := range tests {
		p := baseParticipant("me")
		p["teamPosition"] = tt.teamPosition
		if got := deriveGames("BR1_1", 420, false, matchJSON(t, p), []string{"me"})[0].position; string(got) != tt.want {
			t.Errorf("teamPosition %q: position %q, want %q", tt.teamPosition, got, tt.want)
		}
	}
}

func TestPercentile(t *testing.T) {
	tests := []struct {
		name          string
		v             float64
		values        []float64
		lowerIsBetter bool
		want          float64
	}{
		{"alone", 3, []float64{3}, false, 50},
		{"lower of two", 1, []float64{1, 2}, false, 25},
		{"higher of two", 2, []float64{1, 2}, false, 75},
		{"tie of two", 2, []float64{2, 2}, false, 50},
		{"tie at the top of three", 5, []float64{1, 5, 5}, false, 100 * 2.0 / 3},
		{"lowest of six", 1, []float64{1, 2, 3, 4, 5, 6}, false, 100.0 / 12},
		{"highest of six", 6, []float64{1, 2, 3, 4, 5, 6}, false, 100 - 100.0/12},
		{"lower is better, lowest", 1, []float64{1, 2}, true, 75},
		{"lower is better, highest", 2, []float64{1, 2}, true, 25},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := percentile(tt.v, tt.values, tt.lowerIsBetter); math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("percentile = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestChampion(t *testing.T) {
	tests := []struct {
		id        int
		matchName string
		want      Champion
	}{
		{62, "MonkeyKing", Champion{ID: "MonkeyKing", Name: "Wukong"}},
		{9, "FiddleSticks", Champion{ID: "Fiddlesticks", Name: "Fiddlesticks"}},
		{1, "Annie", Champion{ID: "Annie", Name: "Annie"}},
		{99999, "Newchamp", Champion{ID: "Newchamp", Name: "Newchamp"}}, // released after the table
	}
	for _, tt := range tests {
		if got := champion(tt.id, tt.matchName); got != tt.want {
			t.Errorf("champion(%d) = %+v, want %+v", tt.id, got, tt.want)
		}
	}
}
