package cards

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// fixture is a fresh database with one season and one team.
type fixture struct {
	t       *testing.T
	db      *sql.DB
	team    int64
	matches int
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	f := &fixture{t: t, db: conn}
	season := f.insert(`INSERT INTO seasons (slug, name, timezone) VALUES ('s', 'Season', 'America/Sao_Paulo')`)
	f.team = f.insert(`INSERT INTO teams (season_id, tag, name, color) VALUES (?, 'GEN', 'Geralmente é Noob', '#b8892f')`, season)
	return f
}

func (f *fixture) insert(query string, args ...any) int64 {
	f.t.Helper()
	res, err := f.db.ExecContext(f.t.Context(), query, args...)
	if err != nil {
		f.t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

// player adds an approved player to the team; an empty puuid leaves the
// Riot account unlinked and an empty position unset.
func (f *fixture) player(nickname, puuid, position string) int64 {
	f.t.Helper()
	var id int64
	if puuid == "" {
		id = f.insert(`INSERT INTO players (nickname) VALUES (?)`, nickname)
	} else {
		id = f.insert(`INSERT INTO players (nickname, riot_game_name, riot_tag_line, puuid) VALUES (?, ?, 'BR1', ?)`,
			nickname, nickname, puuid)
	}
	var pos any
	if position != "" {
		pos = position
	}
	f.insert(`INSERT INTO roster_entries (team_id, player_id, position) VALUES (?, ?, ?)`, f.team, id, pos)
	return id
}

// freeAgent adds a player with a linked Riot account to the season's free
// agents, with the registration status given.
func (f *fixture) freeAgent(nickname, puuid, status string) int64 {
	f.t.Helper()
	id := f.insert(`INSERT INTO players (nickname, riot_game_name, riot_tag_line, puuid) VALUES (?, ?, 'BR1', ?)`,
		nickname, nickname, puuid)
	f.insert(`INSERT INTO free_agents (season_id, player_id, status, created_at)
		SELECT season_id, ?, ?, '2026-12-01T00:00:00Z' FROM teams WHERE id = ?`, id, status, f.team)
	return id
}

// games stores n matches of puuid in queue; edit, when set, changes game
// i's participant or, through the match map, the whole detail.
func (f *fixture) games(puuid string, queue, n int, edit func(i int, p, match map[string]any)) {
	f.t.Helper()
	for i := range n {
		f.matches++
		id := fmt.Sprintf("BR1_%d", f.matches)
		p := baseParticipant(puuid)
		match := map[string]any{"endOfGameResult": "GameComplete"}
		if edit != nil {
			edit(i, p, match)
		}
		match["participants"] = []any{p}
		raw, err := json.Marshal(map[string]any{"info": match})
		if err != nil {
			f.t.Fatal(err)
		}
		f.storeMatch(id, queue, raw)
		f.insert(`INSERT INTO player_matches (puuid, match_id, queue_id) VALUES (?, ?, ?)`, puuid, id, queue)
	}
}

func (f *fixture) storeMatch(id string, queue int, raw []byte) {
	f.t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write(raw)
	zw.Close()
	f.insert(`INSERT INTO riot_matches (match_id, queue_id, game_start, game_duration, remake, data, fetched_at)
		VALUES (?, ?, '2026-11-01T20:00:00Z', 1800, 0, ?, '2026-12-04T00:00:00Z')`, id, queue, buf.Bytes())
}

func (f *fixture) rank(puuid, queueType string, wins, losses int) {
	f.t.Helper()
	f.insert(`INSERT INTO rank_snapshots (puuid, queue_type, tier, division, league_points, wins, losses, taken_at)
		VALUES (?, ?, 'GOLD', 'IV', 10, 1, 1, '2026-12-01T00:00:00Z')`, puuid, queueType)
	f.insert(`INSERT INTO rank_snapshots (puuid, queue_type, tier, division, league_points, wins, losses, taken_at)
		VALUES (?, ?, 'MASTER', 'I', 46, ?, ?, '2026-12-04T00:00:00Z')`, puuid, queueType, wins, losses)
}

func (f *fixture) card(playerID int64) Card {
	f.t.Helper()
	return f.cardAt(playerID, "")
}

// cardAt is the player's card at a role ("" for none).
func (f *fixture) cardAt(playerID int64, role league.Position) Card {
	f.t.Helper()
	c, err := Build(f.t.Context(), f.db, playerID, role)
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func TestBuildPlayerNotFound(t *testing.T) {
	f := newFixture(t)
	if _, err := Build(t.Context(), f.db, 99, ""); !errors.Is(err, ErrPlayerNotFound) {
		t.Fatalf("err = %v, want ErrPlayerNotFound", err)
	}
}

// noRoles is a view's role list without a game.
const noRoles = `[{"position":"top","games":0,"wins":0},{"position":"jungle","games":0,"wins":0},` +
	`{"position":"mid","games":0,"wins":0},{"position":"bot","games":0,"wins":0},{"position":"support","games":0,"wins":0}]`

func TestBuildNoRiotAccount(t *testing.T) {
	f := newFixture(t)
	c := f.card(f.player("Koba", "", "jungle"))
	body, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"status":"no_riot_account","player":{"id":1,"nickname":"Koba","riotId":null,"position":"jungle",` +
		`"team":{"id":1,"tag":"GEN","name":"Geralmente é Noob","color":"#b8892f","textColor":"#0c0c0e"}},` +
		`"queue":null,"games":0,"rank":null,"stats":{"kda":null,"csPerMin":null,"winRate":null},"mainChampion":null,` +
		`"overall":{"value":null,"status":"no_games","position":null,"games":0,"peers":0},` +
		`"axes":{"benchmark":"` + Bench().Version + `","ranked":null,"league":null},"topChampions":[],"highlights":[],` +
		`"roles":{"ranked":` + noRoles + `,"league":` + noRoles + `}}`
	if string(body) != want {
		t.Errorf("card\n got %s\nwant %s", body, want)
	}
}

func TestBuildQueue(t *testing.T) {
	remakeEvery := func(k int) func(i int, p, match map[string]any) {
		return func(i int, p, match map[string]any) {
			if i%k == 0 {
				p["gameEndedInEarlySurrender"] = true
			}
		}
	}
	unfinished := func(i int, p, match map[string]any) {
		if i == 0 {
			match["endOfGameResult"] = "Abort_TooFewPlayers"
		}
	}
	tests := []struct {
		name       string
		solo, flex int
		soloEdit   func(i int, p, match map[string]any)
		wantQueue  string
		wantStatus Status
		wantGames  int
	}{
		{"enough solo", 15, 30, nil, "solo", StatusOK, 15},
		{"flex fallback", 14, 15, nil, "flex", StatusOK, 15},
		{"remakes leave too few solo games", 16, 15, remakeEvery(8), "flex", StatusOK, 15}, // 14 usable
		{"an unfinished game leaves too few", 15, 0, unfinished, "solo", StatusNotEnoughData, 14},
		{"too few anywhere, solo has more", 14, 3, nil, "solo", StatusNotEnoughData, 14},
		{"too few anywhere, flex has more", 2, 10, nil, "flex", StatusNotEnoughData, 10},
		{"no games", 0, 0, nil, "solo", StatusNotEnoughData, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.player("Pitbull", "pp", "")
			f.games("pp", soloQueue.id, tt.solo, tt.soloEdit)
			f.games("pp", flexQueue.id, tt.flex, nil)
			f.rank("pp", soloQueue.queueType, 30, 10)
			f.rank("pp", flexQueue.queueType, 5, 15)
			c := f.card(id)
			if c.Queue == nil || *c.Queue != tt.wantQueue || c.Status != tt.wantStatus || c.Games != tt.wantGames {
				t.Fatalf("queue %v, status %s, games %d; want %s, %s, %d",
					deref(c.Queue), c.Status, c.Games, tt.wantQueue, tt.wantStatus, tt.wantGames)
			}
			wantWins := map[string]int{"solo": 30, "flex": 5}[tt.wantQueue]
			if c.Rank == nil || c.Rank.Tier != "MASTER" || c.Rank.Wins != wantWins {
				t.Errorf("rank = %+v, want the latest %s snapshot", c.Rank, tt.wantQueue)
			}
			if c.Axes.Ranked == nil || c.Axes.League != nil {
				t.Fatalf("axes = %+v", c.Axes)
			}
			for _, a := range Axes {
				v := c.Axes.Ranked.Values[a]
				if (v != nil) != (tt.wantStatus == StatusOK) || v == nil && c.Axes.Ranked.Missing[a] != MissingNotEnoughGames {
					t.Errorf("axis %s = %+v (missing %q) with status %s", a, v, c.Axes.Ranked.Missing[a], c.Status)
				}
			}
		})
	}
}

// skilled returns an edit for a player at skill k (1 to 3): every metric
// improves with k. Precision inputs are missing in the games listed.
func skilled(k int, teamPosition string, noPrecision ...int) func(i int, p, match map[string]any) {
	return func(i int, p, match map[string]any) {
		p["teamPosition"] = teamPosition
		p["kills"], p["assists"], p["deaths"] = 2*k, 4*k, 8-2*k
		p["totalTimeSpentDead"] = 400 - 100*k
		p["totalDamageDealtToChampions"] = 10000 * k
		p["totalMinionsKilled"], p["neutralMinionsKilled"] = 100*k, 0
		p["goldEarned"], p["visionScore"] = 5000*k, 10*k
		p["detectorWardsPlaced"], p["wardsKilled"] = k, 2*k
		lead := 0
		if i%3 < k-1 {
			lead = 1
		}
		withChallenges(p, map[string]any{
			"killParticipation": 0.2 * float64(k), "teamDamagePercentage": 0.1 * float64(k),
			"laneMinionsFirst10Minutes": 20 * k, "jungleCsBefore10Minutes": 0,
			"maxCsAdvantageOnLaneOpponent": 5 * k, "laningPhaseGoldExpAdvantage": lead,
			"skillshotsHit": 10 * k, "landSkillShotsEarlyGame": 3 * k,
			"skillshotsDodged": 5 * k, "dodgeSkillShotsSmallWindow": 2 * k,
		})
		if slices.Contains(noPrecision, i) {
			withChallenges(p, map[string]any{"skillshotsHit": nil, "landSkillShotsEarlyGame": nil})
		}
	}
}

// axesFixture has three mid players of rising skill, a top substitute and a
// mid player with too few games.
type axesFixture struct {
	*fixture
	low, mid, high, top, few int64
}

func newAxesFixture(t *testing.T) axesFixture {
	f := axesFixture{fixture: newFixture(t)}
	// Roster position beats the games' teamPosition.
	f.low = f.player("Low", "low", "mid")
	f.games("low", soloQueue.id, 15, func(i int, p, match map[string]any) {
		skilled(1, "TOP")(i, p, match)
		p["championId"], p["championName"] = 1, "Annie"
	})
	f.mid = f.player("Mid", "mid", "")
	f.games("mid", soloQueue.id, 16, func(i int, p, match map[string]any) {
		skilled(2, "MIDDLE")(i, p, match)
		if i == 15 { // still 15 known values: the metric counts
			withChallenges(p, map[string]any{"killParticipation": nil})
		}
	})
	// The best player lacks precision inputs in 5 games: 10 known values.
	f.high = f.player("High", "high", "")
	f.games("high", soloQueue.id, 15, func(i int, p, match map[string]any) {
		skilled(3, "MIDDLE", 0, 1, 2, 3, 4)(i, p, match)
		if i < 10 {
			p["championId"], p["championName"], p["win"] = 62, "MonkeyKing", i < 6
		} else {
			p["championId"], p["championName"], p["win"] = 9, "FiddleSticks", true
		}
		if i == 0 {
			p["pentaKills"] = 1
		}
	})
	// A substitute is compared at the lane they play.
	f.top = f.player("Top", "top", "substitute")
	f.games("top", soloQueue.id, 15, skilled(1, "TOP"))
	f.few = f.player("Few", "few", "")
	f.games("few", soloQueue.id, 10, skilled(3, "MIDDLE"))
	return f
}

// The ranked axes come from the player's own games against fixed
// references: a better player scores at least as high on every axis, and
// no league player moves another's axes.
func TestBuildRankedAxes(t *testing.T) {
	f := newAxesFixture(t)
	low, mid, high := f.card(f.low), f.card(f.mid), f.card(f.high)
	// Low's 15 games are at top, not at the roster's mid: attributes as top.
	if deref(low.Player.Position) != "mid" || deref(low.Axes.Ranked.Position) != "top" || low.Axes.Ranked.Games != 15 {
		t.Errorf("low: card %v, axes %+v", deref(low.Player.Position), low.Axes.Ranked)
	}
	for _, c := range []Card{mid, high} {
		if c.Axes.Ranked == nil || deref(c.Axes.Ranked.Position) != "mid" || c.Axes.Benchmark != Bench().Version {
			t.Fatalf("%s: axes %+v", c.Player.Nickname, c.Axes)
		}
	}
	sum := func(c Card) int {
		n := 0
		for _, v := range c.Axes.Ranked.Values {
			if v != nil {
				n += v.Score
			}
		}
		return n
	}
	for _, a := range Axes {
		if a == Precision {
			continue // high lacks it: 10 known games
		}
		m, h := mid.Axes.Ranked.Values[a], high.Axes.Ranked.Values[a]
		if m == nil || h == nil || m.Score > h.Score {
			t.Errorf("%s: %+v, %+v not rising with skill", a, m, h)
			continue
		}
		if !m.Small || m.Games != 16 || low.Axes.Ranked.Values[a].Games != 15 {
			t.Errorf("%s: mid %+v", a, m)
		}
	}
	if sum(mid) >= sum(high) {
		t.Errorf("sums %d, %d", sum(mid), sum(high))
	}
	// Precision counts the 10 games that know it, however few.
	if p := high.Axes.Ranked.Values[Precision]; p == nil || p.Games != 10 || !p.Small {
		t.Errorf("precision on 10 known games = %+v, missing %q", p, high.Axes.Ranked.Missing[Precision])
	}
	// Another player's games change nothing.
	f.games("few", soloQueue.id, 30, skilled(1, "MIDDLE"))
	if again := f.card(f.mid); !reflect.DeepEqual(again.Axes, mid.Axes) {
		t.Errorf("axes moved with another player's games")
	}
}

func TestBuildRankedAxesPosition(t *testing.T) {
	tests := []struct {
		name        string
		roster      string
		games       map[string]int // teamPosition → games
		wantCard    string
		wantAxes    string
		wantGames   int
		wantSmall   bool
		wantShowing bool
	}{
		{"games at the card position", "mid", map[string]int{"MIDDLE": 20, "TOP": 40}, "mid", "mid", 20, true, true},
		{"30 games are not small", "mid", map[string]int{"MIDDLE": 30}, "mid", "mid", 30, false, true},
		{"attributes at the lane with the most", "top", map[string]int{"TOP": 5, "MIDDLE": 20}, "top", "mid", 20, true, true},
		{"no lane with enough: every game", "top", map[string]int{"TOP": 10, "MIDDLE": 10}, "top", "top", 20, true, true},
		{"too few games", "mid", map[string]int{"MIDDLE": 14}, "mid", "mid", 14, false, false},
		{"no roster lane: the most frequent", "", map[string]int{"JUNGLE": 16, "TOP": 4}, "jungle", "jungle", 16, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.player("P", "p", tt.roster)
			for _, pos := range []string{"TOP", "JUNGLE", "MIDDLE"} {
				f.games("p", soloQueue.id, tt.games[pos], skilled(2, pos))
			}
			c := f.card(id)
			r := c.Axes.Ranked
			if deref(c.Player.Position) != tt.wantCard || deref(r.Position) != tt.wantAxes || r.Games != tt.wantGames {
				t.Fatalf("card %v, axes %v over %d games; want %s, %s, %d",
					deref(c.Player.Position), deref(r.Position), r.Games, tt.wantCard, tt.wantAxes, tt.wantGames)
			}
			v := r.Values[Damage]
			if (v != nil) != tt.wantShowing || v != nil && v.Small != tt.wantSmall {
				t.Errorf("damage = %+v", v)
			}
		})
	}
}

// Precision leaves out the games without a hit and counts every other one,
// however few; with no hit at all it is few_skillshots.
func TestBuildPrecision(t *testing.T) {
	for _, hits := range []int{0, 1, 7, 20} { // of 20 games
		f := newFixture(t)
		id := f.player("P", "p", "mid")
		f.games("p", soloQueue.id, 20, func(i int, p, match map[string]any) {
			if i >= hits {
				withChallenges(p, map[string]any{"skillshotsHit": 0})
			}
		})
		r := f.card(id).Axes.Ranked
		p := r.Values[Precision]
		switch {
		case hits == 0 && (p != nil || r.Missing[Precision] != MissingFewSkillshots):
			t.Errorf("no hit: precision %+v, missing %q", p, r.Missing[Precision])
		case hits > 0 && (p == nil || p.Games != hits || p.Metrics[0].Value == 0):
			t.Errorf("%d hits: precision %+v, missing %q", hits, p, r.Missing[Precision])
		}
	}
}

// An approved free agent has a card like a rostered player's.
func TestBuildFreeAgent(t *testing.T) {
	f := newFixture(t)
	agent := f.freeAgent("Agent", "agent", "approved")
	f.games("agent", soloQueue.id, 15, skilled(3, "MIDDLE"))
	c := f.card(agent)
	if c.Status != StatusOK || c.Player.Team != nil || deref(c.Player.Position) != "mid" ||
		c.Axes.Ranked == nil || c.Axes.Ranked.Values[Damage] == nil {
		t.Errorf("free agent card = %+v", c)
	}
}

func TestResolve(t *testing.T) {
	type counts map[league.Position]int
	tests := []struct {
		name       string
		roster     league.Position
		solo, flex counts
		wantQueue  string
		wantEnough bool
		wantPos    league.Position
	}{
		{"solo with enough games", "", counts{"top": 15}, counts{"mid": 30}, "solo", true, "top"},
		{"flex fallback", "", counts{"top": 14}, counts{"mid": 15}, "flex", true, "mid"},
		{"too few, solo has more", "", counts{"top": 14}, counts{"mid": 3}, "solo", false, "top"},
		{"too few, flex has more", "", counts{"top": 2}, counts{"mid": 10}, "flex", false, "mid"},
		{"no games", "", counts{}, counts{}, "solo", false, ""},
		{"most frequent lane", "", counts{"top": 5, "jungle": 9, "mid": 8}, counts{}, "solo", true, "jungle"},
		{"tie: the earlier lane", "", counts{"bot": 10, "mid": 10}, counts{}, "solo", true, "mid"},
		{"no position is not a lane", "", counts{"": 20, "support": 3}, counts{}, "solo", true, "support"},
		{"roster lane wins", "support", counts{"top": 30}, counts{}, "solo", true, "support"},
		{"substitute: most frequent lane", "substitute", counts{"top": 30}, counts{}, "solo", true, "top"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := subject{rosterPosition: tt.roster,
				games: map[int]map[league.Position]int{soloQueue.id: tt.solo, flexQueue.id: tt.flex}}
			s.resolve()
			if s.queue.name != tt.wantQueue || s.enough != tt.wantEnough || s.position != tt.wantPos {
				t.Errorf("queue %s, enough %v, position %q; want %s, %v, %q",
					s.queue.name, s.enough, s.position, tt.wantQueue, tt.wantEnough, tt.wantPos)
			}
		})
	}
}

func TestHighlights(t *testing.T) {
	series := func(values map[Axis]*AxisValue) *AxisSeries { return &AxisSeries{Values: values} }
	axes := CardAxes{
		Ranked: series(map[Axis]*AxisValue{Fighting: {Score: 85, Small: true}, Damage: {Score: 79}, Vision: {Score: 90}}),
		League: series(map[Axis]*AxisValue{Vision: {Score: 95, Small: true}, Survival: {Score: 90}, Farming: {Score: 80}}),
	}
	// Best first, ranked first on a tie; a small championship axis is left
	// out, a small ranked one is not.
	want := []Highlight{
		{Kind: "axis", View: ViewRanked, Axis: Vision, Value: 90},
		{Kind: "axis", View: ViewLeague, Axis: Survival, Value: 90},
		{Kind: "axis", View: ViewRanked, Axis: Fighting, Value: 85},
		{Kind: "axis", View: ViewLeague, Axis: Farming, Value: 80},
	}
	if got := highlights(axes, nil); !reflect.DeepEqual(got, want) {
		t.Errorf("highlights\n got %+v\nwant %+v", got, want)
	}
	if got := highlights(CardAxes{}, nil); got == nil || len(got) != 0 {
		t.Errorf("no axes: %+v", got)
	}
}

func TestBuildHighlightsArePositive(t *testing.T) {
	f := newAxesFixture(t)
	high := f.card(f.high)
	var got []Highlight
	for _, h := range high.Highlights {
		if h.Kind != "axis" {
			got = append(got, h)
		} else if h.View != ViewRanked || h.Value < highlightAxis {
			t.Errorf("axis highlight %+v", h)
		}
	}
	// Wukong: 10 games at 60%. Fiddlesticks wins all 5: too few games.
	want := []Highlight{
		{Kind: "champion", Champion: &Champion{ID: "MonkeyKing", Name: "Wukong"}, Games: 10, WinRate: 60},
		{Kind: "pentakills", Count: 1},
	}
	gotJSON, _ := json.Marshal(got)
	wantJSON, _ := json.Marshal(want)
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("highlights\n got %s\nwant %s", gotJSON, wantJSON)
	}
	// The lowest player: no winning champion, no pentakill, and nothing
	// negative instead.
	for _, h := range f.card(f.low).Highlights {
		if h.Kind != "axis" || h.Value < highlightAxis {
			t.Errorf("lowest player highlight %+v", h)
		}
	}
}

func TestBuildFrontStats(t *testing.T) {
	f := newAxesFixture(t)
	f.rank("mid", soloQueue.queueType, 30, 10)

	high := f.card(f.high) // no rank snapshot: win rate from the games
	wantChamps := []ChampionStats{
		{Champion: Champion{ID: "MonkeyKing", Name: "Wukong"}, Games: 10, WinRate: 60, KDA: 9},
		{Champion: Champion{ID: "Fiddlesticks", Name: "Fiddlesticks"}, Games: 5, WinRate: 100, KDA: 9},
	}
	if !slices.Equal(high.TopChampions, wantChamps) {
		t.Errorf("top champions = %+v, want %+v", high.TopChampions, wantChamps)
	}
	if high.MainChampion == nil || *high.MainChampion != wantChamps[0].Champion {
		t.Errorf("main champion = %+v", high.MainChampion)
	}
	// (6 + 12) / 2 per game; 300 CS in 30 min; 6 + 5 wins in 15 games.
	if s := high.Stats; deref(s.KDA) != 9.0 || deref(s.CSPerMin) != 10.0 || deref(s.WinRate) != 73.3 {
		t.Errorf("stats = %v %v %v", deref(s.KDA), deref(s.CSPerMin), deref(s.WinRate))
	}
	if high.Rank != nil || deref(high.Player.RiotID) != "High#BR1" {
		t.Errorf("rank %+v, riot ID %v", high.Rank, deref(high.Player.RiotID))
	}

	mid := f.card(f.mid) // the rank snapshot covers the whole season
	if deref(mid.Stats.WinRate) != 75.0 || mid.Rank == nil || mid.Rank.LP != 46 {
		t.Errorf("win rate %v, rank %+v", deref(mid.Stats.WinRate), mid.Rank)
	}
}

func TestSync(t *testing.T) {
	f := newFixture(t)
	f.games("a", soloQueue.id, 3, nil)
	sync := func(want int) {
		t.Helper()
		n, err := Sync(t.Context(), f.db)
		if err != nil || n != want {
			t.Fatalf("Sync = %d, %v; want %d", n, err, want)
		}
	}
	sync(3)
	sync(0)
	f.games("a", soloQueue.id, 1, nil)
	sync(1)
	// A newly linked account in an already derived match.
	f.storeMatch("BR1_shared", soloQueue.id,
		matchJSON(t, baseParticipant("a"), baseParticipant("b"), baseParticipant("c")))
	f.insert(`INSERT INTO player_matches (puuid, match_id, queue_id) VALUES ('a', 'BR1_shared', 420)`)
	sync(1)
	f.insert(`INSERT INTO player_matches (puuid, match_id, queue_id) VALUES ('b', 'BR1_shared', 420)`)
	sync(1)
	// SQLite gives the next row the rowid of a deleted last row.
	if _, err := f.db.Exec(`DELETE FROM player_matches WHERE puuid = 'b'`); err != nil {
		t.Fatal(err)
	}
	f.insert(`INSERT INTO player_matches (puuid, match_id, queue_id) VALUES ('c', 'BR1_shared', 420)`)
	sync(1)
	for _, puuid := range []string{"b", "c"} {
		var usable, version int
		if err := f.db.QueryRow(`SELECT usable, version FROM card_games WHERE puuid = ? AND match_id = 'BR1_shared'`, puuid).
			Scan(&usable, &version); err != nil || usable != 1 || version != formulaVersion {
			t.Errorf("row for %s: usable %d, version %d, err %v", puuid, usable, version, err)
		}
	}
}

func TestBuildSyncTime(t *testing.T) {
	f := newFixture(t)
	id := f.player("A", "a", "")
	f.games("a", soloQueue.id, syncBatch+5, nil)
	saved := cardSyncTime
	cardSyncTime = 0 // one batch
	t.Cleanup(func() { cardSyncTime = saved })
	if c := f.card(id); c.Games != syncBatch {
		t.Errorf("card over %d games, want the %d derived", c.Games, syncBatch)
	}
	if n, err := Sync(t.Context(), f.db); err != nil || n != 5 {
		t.Fatalf("Sync = %d, %v; want 5", n, err)
	}
	if c := f.card(id); c.Games != syncBatch+5 {
		t.Errorf("card over %d games, want %d", c.Games, syncBatch+5)
	}
}

func TestSyncWaitEndsWithContext(t *testing.T) {
	f := newFixture(t)
	f.games("a", soloQueue.id, 1, nil)
	syncSem <- struct{}{} // another Sync's batch
	defer func() { <-syncSem }()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := Sync(ctx, f.db)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Sync still waits for the lock after its context ended")
	}
}

// TestPositionIndexMigration covers databases that applied 0004_cards.sql
// before the index moved to its own migration: production without the
// index, some development databases with it.
func TestPositionIndexMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "league.db")
	for _, dropIndex := range []bool{false, true} {
		conn, err := db.Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if dropIndex {
			if _, err := conn.Exec(`DROP INDEX card_games_position`); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := conn.Exec(`DELETE FROM schema_migrations WHERE name = 'migrations/0006_cards_position.sql'`); err != nil {
			t.Fatal(err)
		}
		conn.Close()
		if conn, err = db.Open(t.Context(), path); err != nil {
			t.Fatalf("reopen (index dropped: %v): %v", dropIndex, err)
		}
		var n int
		if err := conn.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'card_games_position'`).
			Scan(&n); err != nil || n != 1 {
			t.Errorf("index dropped %v: %d indexes, err %v", dropIndex, n, err)
		}
		conn.Close()
	}
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}
