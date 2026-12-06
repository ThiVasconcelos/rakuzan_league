package stats

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Fixture: a 30-minute game, blue team p-0…p-4 (participantIds 1–5), red
// team p-5…p-9 (6–10), positions TOP, JUNGLE, MIDDLE, BOTTOM, UTILITY on
// each side. p-3 has no teamPosition; p-9 never played.
var positions = []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "UTILITY"}

// participants returns the fixture's participants, with extra fields per
// PUUID merged in (challenges merge into "challenges").
func participants(extra map[string]map[string]any) []map[string]any {
	out := make([]map[string]any, 10)
	for i := range out {
		puuid := fmt.Sprintf("p-%d", i)
		p := map[string]any{
			"puuid": puuid, "participantId": i + 1, "teamId": 100 + 100*(i/5),
			"teamPosition": positions[i%5], "timePlayed": 1800, "challenges": map[string]any{},
		}
		if i == 3 {
			p["teamPosition"] = ""
		}
		if i == 9 {
			p["timePlayed"] = 0
		}
		for k, v := range extra[puuid] {
			if k == "challenges" {
				for ck, cv := range v.(map[string]any) {
					p["challenges"].(map[string]any)[ck] = cv
				}
				continue
			}
			p[k] = v
		}
		out[i] = p
	}
	return out
}

func matchFixture(t *testing.T, extra map[string]map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"metadata": map[string]any{"matchId": "BR1_1"},
		"info": map[string]any{
			"participants": participants(extra),
			"teams": []map[string]any{
				{"teamId": 100, "objectives": map[string]any{
					"tower": map[string]any{"kills": 4}, "dragon": map[string]any{"kills": 5},
					"baron": map[string]any{"kills": 1}, "riftHerald": map[string]any{"kills": 1}}},
				{"teamId": 200, "objectives": map[string]any{
					"tower": map[string]any{"kills": 0}, "dragon": map[string]any{"kills": 0},
					"baron": map[string]any{"kills": 0}, "riftHerald": map[string]any{"kills": 0}}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

var detailExtra = map[string]map[string]any{
	"p-0": {
		"kills": 5, "deaths": 2, "assists": 7, "doubleKills": 1,
		"firstBloodKill": false, "firstBloodAssist": true, "firstTowerKill": false, "firstTowerAssist": false,
		"timeCCingOthers": 30, "spell1Casts": 90, "summoner1Casts": 4, "summoner2Casts": 3,
		"totalDamageDealtToChampions": 24000, "physicalDamageDealtToChampions": 18000,
		"damageDealtToBuildings": 6000, "turretTakedowns": 2,
		"objectivesStolen": 1, "objectivesStolenAssists": 0, "goldEarned": 12000,
		// Never read: behavior flags and pings.
		"wasAfk": true, "allInPings": 9,
		"challenges": map[string]any{
			"soloKills": 2, "damageTakenOnTeamPercentage": 0.25, "completeSupportQuestInTime": 0,
			"killsOnOtherLanesEarlyJungleAsLaner": 1, "teamElderDragonKills": 1,
			"dragonTakedowns": 1, "baronTakedowns": 1, "riftHeraldTakedowns": 0,
		},
	},
	"p-1": {"challenges": map[string]any{
		"killsOnLanersEarlyJungleAsJungler": 3, "killsOnOtherLanesEarlyJungleAsLaner": 0}},
	"p-3": {"challenges": map[string]any{"killsOnOtherLanesEarlyJungleAsLaner": 2}},
	"p-4": {"challenges": map[string]any{"completeSupportQuestInTime": 1}},
	"p-5": {"turretTakedowns": 0, "goldEarned": 10800, "challenges": map[string]any{"teamElderDragonKills": 0}},
}

func TestDetailStats(t *testing.T) {
	games, err := DetailStats(matchFixture(t, detailExtra), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := games["p-9"]; ok {
		t.Error("p-9 never played, want no stats")
	}
	if len(games) != 9 {
		t.Errorf("%d players, want 9", len(games))
	}
	tests := []struct {
		puuid, key string
		want       float64 // NaN: unknown
	}{
		{"p-0", "kills", 5},
		{"p-0", "doubleKills", 1},
		{"p-0", "tripleKills", math.NaN()}, // not in the game: unknown, never 0
		{"p-0", "firstBlood", 1},           // an assist counts
		{"p-0", "firstTower", 0},
		{"p-0", "soloKills", 2},
		{"p-0", "ccPerMin", 1}, // 30 s over 30 min
		{"p-0", "castsQ", 3},   // 90 casts over 30 min
		{"p-0", "castsW", math.NaN()},
		{"p-0", "summonerCasts", 7},
		{"p-0", "damage", 24000},
		{"p-0", keyPhysicalDamage, 18000},
		{"p-0", keyMagicDamage, math.NaN()},
		{"p-0", "buildingDamagePerMin", 200},
		{"p-0", "damageTakenShare", 0.25},
		{"p-0", "supportQuest", math.NaN()}, // support games only
		{"p-0", "roamKills", 1},
		{"p-0", "gankKills", math.NaN()},
		{"p-0", "turretShare", 0.5},   // 2 of the team's 4
		{"p-0", "epicShare", 2.0 / 7}, // dragon + baron over 5 + 1 + 1
		{"p-0", "dragonSoul", 1},      // 5 dragons, 1 elder
		{"p-0", "steals", 1},
		{"p-0", "earlySkillshotsHit", math.NaN()}, // a card_games column, not a detail
		{"p-1", "gankKills", 3},
		{"p-1", "roamKills", math.NaN()}, // jungle games are not roams
		{"p-3", "roamKills", math.NaN()}, // no teamPosition
		{"p-4", "supportQuest", 1},
		{"p-5", "turretShare", math.NaN()}, // the team took no tower
		{"p-5", "epicShare", math.NaN()},
		{"p-5", "dragonSoul", 0},
		{"p-6", "dragonSoul", math.NaN()}, // elder count unknown
		{"p-0", "laneGoldDiff", 1200},     // 12000 against the lane opponent's 10800
		{"p-5", "laneGoldDiff", -1200},
		{"p-1", "laneGoldDiff", math.NaN()}, // the opponent's gold unknown
		{"p-0", "teamGoldDiff", math.NaN()}, // not every participant's gold known
	}
	for _, tt := range tests {
		t.Run(tt.puuid+" "+tt.key, func(t *testing.T) {
			got, ok := games[tt.puuid][tt.key]
			switch {
			case math.IsNaN(tt.want) && ok:
				t.Errorf("= %v, want unknown", got)
			case !math.IsNaN(tt.want) && (!ok || math.Abs(got-tt.want) > 1e-9):
				t.Errorf("= %v (known %v), want %v", got, ok, tt.want)
			}
		})
	}
	for key := range games["p-0"] {
		if key == "wasAfk" || key == "allInPings" {
			t.Errorf("stat %q read from a behavior flag or ping", key)
		}
	}
}

func TestDetailStatsOnlyWanted(t *testing.T) {
	games, err := DetailStats(matchFixture(t, detailExtra), []string{"p-1", "p-9", "p-x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 1 || games["p-1"]["gankKills"] != 3 {
		t.Errorf("DetailStats(p-1, p-9, p-x) = %v, want p-1 only (p-9 never played, p-x is not in the game)", games)
	}
}

func TestDetailStatsRejectsBadJSON(t *testing.T) {
	if _, err := DetailStats([]byte(`{"info":`), nil); err == nil {
		t.Error("DetailStats(truncated) = nil error")
	}
}

// timelineFixture is a 16:20 game: frames 0–16, frame 16 the end. Each
// participant id's totals grow with the minute m.
func timelineFixture(t *testing.T) []byte {
	t.Helper()
	frames := make([]map[string]any, 17)
	for m := range frames {
		pf := map[string]any{}
		for id := 1; id <= 10; id++ {
			jungle := 0
			if id == 2 || id == 7 {
				jungle = 5 * m
			}
			pf[fmt.Sprint(id)] = map[string]any{
				"totalGold": 500 + 300*m + 10*id, "xp": 200*m + id, "level": 1 + m/3 + id/10,
				"minionsKilled": 7*m - id, "jungleMinionsKilled": jungle,
			}
		}
		frames[m] = map[string]any{"timestamp": m * 60000, "participantFrames": pf, "events": []any{}}
	}
	kill := func(ms, killer, victim int, assists []int, x, y float64) map[string]any {
		return map[string]any{"type": "CHAMPION_KILL", "timestamp": ms, "killerId": killer, "victimId": victim,
			"assistingParticipantIds": assists, "position": map[string]any{"x": x, "y": y}}
	}
	frames[3]["events"] = []any{
		kill(120000, 1, 7, []int{2}, -120, -120),
		map[string]any{"type": "WARD_PLACED", "timestamp": 130000, "creatorId": 1},
	}
	frames[6]["events"] = []any{kill(300000, 3, 8, []int{1, 2}, 7375, 7430)}
	frames[11]["events"] = []any{
		kill(650000, 6, 1, nil, 14870, 14980),
		map[string]any{"type": "CHAMPION_KILL", "timestamp": 660000, "killerId": 2, "victimId": 9}, // no position
	}
	raw, err := json.Marshal(map[string]any{"info": map[string]any{"frameInterval": 60000, "frames": frames}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func intp(v int) *int { return &v }

func TestExtractTimeline(t *testing.T) {
	got, err := ExtractTimeline(matchFixture(t, nil), timelineFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		puuid string
		want  Timeline
	}{
		{
			name: "killer, victim and assister; lane against the other top", puuid: "p-0",
			want: Timeline{
				GoldAt:         []*int{intp(2010), intp(3510), intp(5010), nil, nil, nil}, // the game ended at 16
				Lane:           []*LaneDiff{{Gold: -50, CS: 5, XP: -5}, {Gold: -50, CS: 5, XP: -5}},
				EarlyTakedowns: 2, // the 2:00 kill and the 5:00 assist; the death is no takedown
				Kills:          []Point{{0, 1, 2}},
				Deaths:         []Point{{1, 0, 10}},
				Assists:        []Point{{0.5, 0.5, 5}},
			},
		},
		{
			name: "jungle CS counts; a kill without a position is still early only if before 10", puuid: "p-1",
			want: Timeline{
				GoldAt:         []*int{intp(2020), intp(3520), intp(5020), nil, nil, nil},
				Lane:           []*LaneDiff{{Gold: -50, CS: 5, XP: -5}, {Gold: -50, CS: 5, XP: -5}},
				EarlyTakedowns: 2,
				Kills:          []Point{},
				Deaths:         []Point{},
				Assists:        []Point{{0, 1, 2}, {0.5, 0.5, 5}},
			},
		},
		{
			name: "no teamPosition: no lane opponent", puuid: "p-3",
			want: Timeline{
				GoldAt: []*int{intp(2040), intp(3540), intp(5040), nil, nil, nil},
				Lane:   []*LaneDiff{nil, nil},
				Kills:  []Point{}, Deaths: []Point{}, Assists: []Point{},
			},
		},
		{
			name: "red top: the mirror of p-0", puuid: "p-5",
			want: Timeline{
				GoldAt:  []*int{intp(2060), intp(3560), intp(5060), nil, nil, nil},
				Lane:    []*LaneDiff{{Gold: 50, CS: -5, XP: 5}, {Gold: 50, CS: -5, XP: 5}},
				Kills:   []Point{{1, 0, 10}},
				Deaths:  []Point{},
				Assists: []Point{},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if g := got[tt.puuid]; !reflect.DeepEqual(g, tt.want) {
				a, _ := json.Marshal(g)
				b, _ := json.Marshal(tt.want)
				t.Errorf("got  %s\nwant %s", a, b)
			}
		})
	}
	if l := got["p-9"].Lane[0]; l == nil || l.Level != 1 {
		t.Errorf("p-9 lane at 10 = %+v, want a level lead of 1 (participant 10 levels faster)", l)
	}
}

func TestPoint(t *testing.T) {
	tests := []struct {
		x, y float64
		ms   int64
		want Point
	}{
		{-120, -120, 0, Point{0, 1, 0}},           // bottom-left corner: blue fountain side
		{14870, 14980, 59999, Point{1, 0, 0}},     // top-right corner
		{7375, 7430, 61000, Point{0.5, 0.5, 1}},   // map centre
		{-500, 20000, 1_800_000, Point{0, 0, 30}}, // outside the bounds: clamped
	}
	for _, tt := range tests {
		if got := point(tt.x, tt.y, tt.ms); got != tt.want {
			t.Errorf("point(%v, %v, %d) = %v, want %v", tt.x, tt.y, tt.ms, got, tt.want)
		}
	}
}

func values(kv ...any) map[string]float64 {
	m := map[string]float64{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i].(string)] = float64(kv[i+1].(int))
	}
	return m
}

func TestAggregate(t *testing.T) {
	// Three games: 20, 30 and 40 minutes.
	games := []game{
		{minutes: 20, values: map[string]float64{"x": 1, "kills": 2, "deaths": 0, "assists": 4, "damage": 0, "flag": 1}},
		{minutes: 30, values: map[string]float64{"x": 2, "kills": 1, "deaths": 0, "assists": 1, "damage": 0, "flag": 0}},
		{minutes: 40, values: map[string]float64{"x": 6, "kills": 0, "flag": 1}},
	}
	tests := []struct {
		name    string
		s       stat
		ranked  bool
		value   float64
		perGame *float64
		n       int
		label   string
	}{
		{"typical ranked: median", stat{key: "x"}, true, 2, nil, 3, "median"},
		{"typical league: mean", stat{key: "x"}, false, 3, nil, 3, "mean"},
		{"per minute league: total over total minutes", stat{key: "x", perMin: true}, false, (20 + 60 + 240) / 90.0, nil, 3, "mean"},
		{"per minute ranked: median", stat{key: "x", perMin: true}, true, 2, nil, 3, "median"},
		{"mean ranked", stat{key: "x", agg: aggMean}, true, 3, nil, 3, "mean"},
		{"rate in percent", stat{key: "flag", agg: aggRate, unit: unitPercent}, true, 100 * 2 / 3.0, nil, 3, "rate"},
		{"total with per-game rate", stat{key: "kills", agg: aggTotal}, true, 3, ptr(1.0), 3, "total"},
		{"kda floors deaths at 1", stat{key: "kda", agg: aggRatio, num: takedowns, den: []string{"deaths"}, denFloor: 1},
			true, 8, nil, 2, "ratio"},
		{"share with no damage: hidden", stat{key: "s", agg: aggRatio, num: []string{"kills"}, den: damageAll}, true, 0, nil, 0, "ratio"},
		{"nobody knows it: hidden", stat{key: "missing"}, true, 0, nil, 0, "median"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, perGame, n := tt.s.aggregate(games, tt.ranked)
			if math.Abs(value-tt.value) > 1e-9 || n != tt.n || !reflect.DeepEqual(perGame, tt.perGame) {
				t.Errorf("aggregate = %v, %v, %d; want %v, %v, %d", value, perGame, n, tt.value, tt.perGame, tt.n)
			}
			if got := tt.s.label(tt.ranked); got != tt.label {
				t.Errorf("label = %q, want %q", got, tt.label)
			}
		})
	}
}

func TestBuildGroups(t *testing.T) {
	games := []game{
		{minutes: 30, values: map[string]float64{"kills": 4, "deaths": 2, "assists": 6, "killParticipation": 0.5,
			"pentaKills": 1, "castsQ": 3.333}},
		{minutes: 30, values: map[string]float64{"kills": 2, "deaths": 4, "assists": 2, "killParticipation": 0.62,
			"pentaKills": 0, "castsQ": 2}},
	}
	refs := func(s stat) *float64 {
		r := map[string]float64{"killParticipation": 48.84, "pentaKills": 0.0021, "castsQ": 1, "kills": 3.456}[s.key]
		return &r
	}
	got := buildGroups(games, true, refs)
	if len(got) != 1 || got[0].Key != "combat" {
		t.Fatalf("groups = %+v, want combat only (no other stat is known)", got)
	}
	byKey := map[string]Stat{}
	for _, s := range got[0].Stats {
		byKey[s.Key] = s
	}
	axis := "fighting"
	tests := []Stat{
		{Key: "kills", Agg: "median", Unit: unitCount, Value: 3, Games: 2, Reference: ptr(3.46)},
		{Key: "kda", Agg: "ratio", Unit: unitRatio, Value: 2.33, Games: 2, Reference: ptr(0.0)},
		{Key: "killParticipation", Agg: "median", Unit: unitPercent, Value: 56, Games: 2, Reference: ptr(48.8), Axis: &axis},
		{Key: "pentaKills", Agg: "total", Unit: unitCount, Value: 1, PerGame: ptr(0.5), Games: 2, Reference: ptr(0.002)},
		{Key: "castsQ", Agg: "median", Unit: unitPerMin, Value: 2.67, Games: 2}, // casts carry no reference
	}
	for _, want := range tests {
		if g := byKey[want.Key]; !reflect.DeepEqual(g, want) {
			a, _ := json.Marshal(g)
			b, _ := json.Marshal(want)
			t.Errorf("%s:\ngot  %s\nwant %s", want.Key, a, b)
		}
	}
	if _, ok := byKey["soloKills"]; ok {
		t.Error("soloKills shown with no known game")
	}
}

func TestRankedAxesGames(t *testing.T) {
	games := func(counts map[league.Position]int) []game {
		var out []game
		for p, n := range counts {
			for range n {
				out = append(out, game{position: p})
			}
		}
		return out
	}
	tests := []struct {
		name         string
		all          []game
		card         league.Position
		wantPosition league.Position
		wantGames    int
	}{
		{"15 games at the card position: those", games(map[league.Position]int{"top": 15, "mid": 20}), "top", "top", 15},
		{"too few there: the lane with the most", games(map[league.Position]int{"top": 5, "mid": 16, "jungle": 15}),
			"top", "mid", 16},
		{"under 15 at every lane: every game, card anchors", games(map[league.Position]int{"top": 10, "mid": 10, "": 3}),
			"top", "top", 23},
		{"no card position", games(map[league.Position]int{"mid": 3}), "", "", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			position, got := rankedAxesGames(tt.all, tt.card)
			if position != tt.wantPosition || len(got) != tt.wantGames {
				t.Fatalf("rankedAxesGames = %q with %d games, want %q with %d", position, len(got), tt.wantPosition, tt.wantGames)
			}
			for _, g := range got {
				if len(got) < len(tt.all) && g.position != position {
					t.Errorf("a game at %q among the %q games", g.position, position)
				}
			}
		})
	}
}

func TestSummarize(t *testing.T) {
	if summarize(nil) != nil {
		t.Error("summarize(nil) != nil")
	}
	timelines := []Timeline{
		{GoldAt: []*int{intp(1500), intp(3000), nil, nil, nil, nil},
			Lane:           []*LaneDiff{{Gold: -100, CS: 2, XP: -50, Level: 0}, nil},
			EarlyTakedowns: 1, Kills: []Point{{0.1, 0.2, 3}}, Deaths: []Point{}, Assists: []Point{}},
		{GoldAt: []*int{intp(1600), intp(3300), intp(5000), nil, nil, nil},
			Lane:           []*LaneDiff{{Gold: 300, CS: 5, XP: 100, Level: 1}, {Gold: 400, CS: 6, XP: 80, Level: 1}},
			EarlyTakedowns: 2, Kills: []Point{}, Deaths: []Point{{0.9, 0.8, 12}}, Assists: []Point{{0.5, 0.5, 7}}},
	}
	want := &TimelineView{
		Games:  2,
		GoldAt: []GoldAt{{5, 1550, 2}, {10, 3150, 2}, {15, 5000, 1}},
		LaneDiff: []LaneDiffMean{{Minute: 10, Gold: 100, CS: 3.5, XP: 25, Level: 0.5, Games: 2},
			{Minute: 15, Gold: 400, CS: 6, XP: 80, Level: 1, Games: 1}},
		EarlyTakedowns: 1.5,
		Points:         Points{Kills: []Point{{0.1, 0.2, 3}}, Deaths: []Point{{0.9, 0.8, 12}}, Assists: []Point{{0.5, 0.5, 7}}},
	}
	if got := summarize(timelines); !reflect.DeepEqual(got, want) {
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		t.Errorf("got  %s\nwant %s", a, b)
	}
}

func TestReferences(t *testing.T) {
	got := References(map[league.Position][]map[string]float64{
		"mid": {
			values("kills", 2, "deaths", 1, "assists", 4, "soloKills", 1, "pentaKills", 0, "firstBlood", 1, "castsQ", 9,
				"earlySkillshotsHit", 10, "killParticipation", 1),
			values("kills", 6, "deaths", 3, "assists", 2, "soloKills", 0, "pentaKills", 1, "firstBlood", 0,
				"earlySkillshotsHit", 14),
			values("kills", 4, "deaths", 4, "assists", 6, "soloKills", 2, "pentaKills", 0, "firstBlood", 0,
				"earlySkillshotsHit", 12),
		},
	})
	want := map[string]float64{
		"kills":              4,        // typical: the median
		"soloKills":          1,        // mean
		"pentaKills":         0.333,    // total: per game
		"firstBlood":         1.0 / 3,  // rate, as a fraction
		"kda":                24.0 / 8, // Σ (K + A) / Σ D
		"earlySkillshotsHit": 12,       // a card_games value, not a radar input
	}
	for key, w := range want {
		if g, ok := got[key]["mid"]; !ok || math.Abs(g-w) > 1e-9 {
			t.Errorf("%s = %v (%v), want %v", key, g, ok, w)
		}
	}
	for _, key := range []string{"castsQ", "killParticipation", keyEarlyTakedowns} {
		if _, ok := got[key]; ok {
			t.Errorf("%s has a reference: casts, radar inputs and timeline values have none here", key)
		}
	}
}

func TestRankedReference(t *testing.T) {
	b := &cards.Benchmarks{
		Metrics: map[string]*cards.MetricBenchmark{
			"kill_participation": {Positions: map[league.Position]*cards.PositionBenchmark{"mid": {P50: 0.55, Mean: 0.5}}},
			"laning_lead":        {Positions: map[league.Position]*cards.PositionBenchmark{"mid": {P50: 1, Mean: 0.48}}},
		},
		Details: map[string]map[league.Position]float64{"kills": {"mid": 6}, "earlySkillshotsHit": {"mid": 12}},
	}
	byKey := map[string]stat{}
	for _, g := range groups {
		for _, s := range g.stats {
			byKey[s.key] = s
		}
	}
	tests := []struct {
		key      string
		position league.Position
		want     float64 // NaN: none
	}{
		{"killParticipation", "mid", 55},  // a radar input: its p50, in percent
		{"aheadAfterLaning", "mid", 48},   // a radar input rate: its mean
		{"earlySkillshotsHit", "mid", 12}, // a card_games column with no axis: details
		{"kills", "mid", 6},               // details
		{"soloKills", "mid", math.NaN()},  // not in the file
		{"killParticipation", "top", math.NaN()},
	}
	for _, tt := range tests {
		got := rankedReference(b, tt.position)(byKey[tt.key])
		switch {
		case math.IsNaN(tt.want) && got != nil:
			t.Errorf("%s at %s = %v, want none", tt.key, tt.position, *got)
		case !math.IsNaN(tt.want) && (got == nil || math.Abs(*got-tt.want) > 1e-9):
			t.Errorf("%s at %s = %v, want %v", tt.key, tt.position, got, tt.want)
		}
	}
}

func TestParseView(t *testing.T) {
	tests := []struct {
		in   string
		want View
		err  bool
	}{
		{"", Ranked, false}, {"ranked", Ranked, false}, {"league", League, false},
		{"Ranked", "", true}, {"tavern", "", true},
	}
	for _, tt := range tests {
		got, err := ParseView(tt.in)
		if got != tt.want || (err != nil) != tt.err {
			t.Errorf("ParseView(%q) = %q, %v", tt.in, got, err)
		}
	}
}

func TestGoldDiffs(t *testing.T) {
	g := func(v float64) *float64 { return &v }
	seats := []goldSeat{
		{"a", 100, "TOP", g(12000), nil}, {"b", 100, "JUNGLE", g(9000), nil}, {"c", 100, "", g(8000), nil},
		{"d", 200, "TOP", g(10000), nil}, {"e", 200, "JUNGLE", g(11000), nil}, {"f", 200, "", g(7000), nil},
	}
	diffs := goldDiffs(seats)
	for _, tt := range []struct {
		puuid      string
		lane, team float64 // NaN: unknown
	}{
		{"a", 2000, 1000}, {"d", -2000, -1000}, {"b", -2000, 1000}, {"c", math.NaN(), 1000},
	} {
		got := diffs[tt.puuid]
		if (got[0] == nil) != math.IsNaN(tt.lane) || (got[0] != nil && *got[0] != tt.lane) ||
			got[1] == nil || *got[1] != tt.team {
			t.Errorf("%s: lane %v team %v, want %v %v", tt.puuid, got[0], got[1], tt.lane, tt.team)
		}
	}
	// One missing gold: the lane difference beside it and every team one unknown.
	seats[4].GoldEarned = nil
	diffs = goldDiffs(seats)
	if diffs["b"][0] != nil || diffs["a"][1] != nil || diffs["a"][0] == nil {
		t.Errorf("with e's gold unknown: b lane %v, a team %v, a lane %v", diffs["b"][0], diffs["a"][1], diffs["a"][0])
	}
}

// The lane opponent's champion: the other team's player at the same
// position, when the game names it; none without a lane.
func TestOpponentChampion(t *testing.T) {
	games, err := DetailStats(matchFixture(t, map[string]map[string]any{
		"p-0": {"championId": 103}, "p-5": {"championId": 238},
	}), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := games["p-0"][keyOpponentChampion]; !ok || got != 238 {
		t.Errorf("p-0 opponent = %v, %v; want 238", got, ok)
	}
	if got, ok := games["p-5"][keyOpponentChampion]; !ok || got != 103 {
		t.Errorf("p-5 opponent = %v, %v; want 103", got, ok)
	}
	if _, ok := games["p-1"][keyOpponentChampion]; ok {
		t.Error("p-1's opponent has no championId: want unknown")
	}
	if _, ok := games["p-3"][keyOpponentChampion]; ok {
		t.Error("p-3 has no lane: want unknown")
	}
}
