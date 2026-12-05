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
	c, err := Build(f.t.Context(), f.db, playerID)
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func TestBuildPlayerNotFound(t *testing.T) {
	f := newFixture(t)
	if _, err := Build(t.Context(), f.db, 99); !errors.Is(err, ErrPlayerNotFound) {
		t.Fatalf("err = %v, want ErrPlayerNotFound", err)
	}
}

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
		`"axes":{"ranked":{"damage":null,"earlyGame":null,"evasion":null,"farming":null,"fighting":null,` +
		`"precision":null,"survival":null,"vision":null},"league":null},"axesGames":0,"axesPeers":0,` +
		`"topChampions":[],"highlights":[]}`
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
			for axis, v := range c.Axes.Ranked {
				if (v != nil) != (tt.wantStatus == StatusOK) {
					t.Errorf("axis %s = %v with status %s", axis, deref(v), c.Status)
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

func TestBuildAxes(t *testing.T) {
	f := newAxesFixture(t)
	all := func(v int) map[Axis]int {
		m := map[Axis]int{}
		for _, a := range Axes {
			m[a] = v
		}
		return m
	}
	with := func(m map[Axis]int, a Axis, v int) map[Axis]int { m[a] = v; return m }
	tests := []struct {
		name         string
		player       int64
		position     string
		want         map[Axis]int // a missing axis is null
		games, peers int          // axesGames, axesPeers
	}{
		// Mid peers: low, mid and high; few has too few games. Precision
		// leaves high out: 10 known values.
		{"lowest of three", f.low, "mid", with(all(17), Precision, 25), 15, 3},
		{"middle of three", f.mid, "mid", with(all(50), Precision, 75), 16, 3},
		{"highest of three", f.high, "mid", func() map[Axis]int { m := all(83); delete(m, Precision); return m }(), 15, 3},
		{"alone at the position", f.top, "top", all(50), 15, 1},
		{"too few games", f.few, "mid", map[Axis]int{}, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := f.card(tt.player)
			if deref(c.Player.Position) != tt.position {
				t.Errorf("position %q, want %q", deref(c.Player.Position), tt.position)
			}
			checkAxes(t, c, tt.want)
			if c.AxesGames != tt.games || c.AxesPeers != tt.peers {
				t.Errorf("axes games %d, peers %d; want %d, %d", c.AxesGames, c.AxesPeers, tt.games, tt.peers)
			}
		})
	}
}

// checkAxes compares the ranked axes with want, where a missing axis is
// null.
func checkAxes(t *testing.T, c Card, want map[Axis]int) {
	t.Helper()
	if len(c.Axes.Ranked) != len(Axes) || c.Axes.League != nil {
		t.Errorf("axes = %+v", c.Axes)
	}
	for _, a := range Axes {
		w, ok := want[a]
		got := c.Axes.Ranked[a]
		if (got != nil) != ok || got != nil && *got != w {
			t.Errorf("%s = %v, want %v (set %v)", a, deref(got), w, ok)
		}
	}
}

// The axes average the games at the card's position when there are enough
// of them: better games elsewhere do not lift a player.
func TestBuildAxesUseGamesAtPosition(t *testing.T) {
	f := newFixture(t)
	// 15 top games at skill 2.
	top := f.player("Top", "top", "")
	f.games("top", soloQueue.id, 15, skilled(2, "TOP"))
	// 20 top games at skill 1 and 40 mid games at skill 3: the top games only.
	atPosition := f.player("AtPosition", "at", "top")
	f.games("at", soloQueue.id, 20, skilled(1, "TOP"))
	f.games("at", soloQueue.id, 40, skilled(3, "MIDDLE"))
	// 10 top games at skill 1 are too few: all 40 games, mostly skill 3.
	mixed := f.player("Mixed", "mixed", "top")
	f.games("mixed", soloQueue.id, 10, skilled(1, "TOP"))
	f.games("mixed", soloQueue.id, 30, skilled(3, "MIDDLE"))

	all := func(v int) map[Axis]int {
		m := map[Axis]int{}
		for _, a := range Axes {
			m[a] = v
		}
		return m
	}
	tests := []struct {
		name   string
		player int64
		want   int // every axis
		games  int // axesGames
	}{
		{"games at the position", atPosition, 17, 20},
		{"middle of three", top, 50, 15},
		{"too few games at the position", mixed, 83, 40},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := f.card(tt.player)
			if deref(c.Player.Position) != "top" || c.AxesGames != tt.games || c.AxesPeers != 3 {
				t.Errorf("position %v, axes games %d, peers %d; want top, %d, 3",
					deref(c.Player.Position), c.AxesGames, c.AxesPeers, tt.games)
			}
			checkAxes(t, c, all(tt.want))
		})
	}
}

// An approved free agent has a card and is a peer; a pending or rejected
// registration is neither shown nor compared.
func TestBuildFreeAgent(t *testing.T) {
	f := newFixture(t)
	rostered := f.player("Rostered", "rostered", "mid")
	f.games("rostered", soloQueue.id, 15, skilled(1, "MIDDLE"))
	agent := f.freeAgent("Agent", "agent", "approved")
	f.games("agent", soloQueue.id, 15, skilled(3, "MIDDLE"))
	for _, status := range []string{"pending", "rejected"} {
		f.freeAgent(status, status, status)
		f.games(status, soloQueue.id, 15, skilled(2, "MIDDLE"))
	}
	all := func(v int) map[Axis]int {
		m := map[Axis]int{}
		for _, a := range Axes {
			m[a] = v
		}
		return m
	}
	tests := []struct {
		name   string
		player int64
		team   bool
		want   int // every axis
	}{
		{"rostered player compared with the free agent", rostered, true, 25},
		{"free agent compared with the rostered player", agent, false, 75},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := f.card(tt.player)
			if c.Status != StatusOK || (c.Player.Team != nil) != tt.team || deref(c.Player.Position) != "mid" {
				t.Errorf("status %s, team %+v, position %q; want ok, team %v, mid",
					c.Status, c.Player.Team, deref(c.Player.Position), tt.team)
			}
			if c.AxesGames != 15 || c.AxesPeers != 2 {
				t.Errorf("axes games %d, peers %d; want 15, 2", c.AxesGames, c.AxesPeers)
			}
			checkAxes(t, c, all(tt.want))
		})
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
		wantAt     bool
	}{
		{"solo with enough games", "", counts{"top": 15}, counts{"mid": 30}, "solo", true, "top", true},
		{"flex fallback", "", counts{"top": 14}, counts{"mid": 15}, "flex", true, "mid", true},
		{"too few, solo has more", "", counts{"top": 14}, counts{"mid": 3}, "solo", false, "top", false},
		{"too few, flex has more", "", counts{"top": 2}, counts{"mid": 10}, "flex", false, "mid", false},
		{"no games", "", counts{}, counts{}, "solo", false, "", false},
		{"most frequent lane", "", counts{"top": 5, "jungle": 9, "mid": 8}, counts{}, "solo", true, "jungle", false},
		{"tie: the earlier lane", "", counts{"bot": 10, "mid": 10}, counts{}, "solo", true, "mid", false},
		{"no position is not a lane", "", counts{"": 20, "support": 3}, counts{}, "solo", true, "support", false},
		{"roster lane wins", "support", counts{"top": 30}, counts{}, "solo", true, "support", false},
		{"substitute: most frequent lane", "substitute", counts{"top": 30}, counts{}, "solo", true, "top", true},
		{"enough games at the position", "", counts{"top": 15, "mid": 14}, counts{}, "solo", true, "top", true},
		{"too few games at the position", "", counts{"top": 14, "mid": 13}, counts{}, "solo", true, "top", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := subject{rosterPosition: tt.roster,
				games: map[int]map[league.Position]int{soloQueue.id: tt.solo, flexQueue.id: tt.flex}}
			s.resolve()
			if s.queue.name != tt.wantQueue || s.enough != tt.wantEnough || s.position != tt.wantPos || s.atPosition != tt.wantAt {
				t.Errorf("queue %s, enough %v, position %q, at position %v; want %s, %v, %q, %v",
					s.queue.name, s.enough, s.position, s.atPosition, tt.wantQueue, tt.wantEnough, tt.wantPos, tt.wantAt)
			}
		})
	}
}

func TestBuildHighlightsArePositive(t *testing.T) {
	f := newAxesFixture(t)
	high := f.card(f.high)
	want := []Highlight{}
	for _, a := range Axes {
		if a != Precision {
			want = append(want, Highlight{Kind: "axis", Axis: a, Value: 83})
		}
	}
	// Wukong: 10 games at 60%. Fiddlesticks wins all 5: too few games.
	want = append(want,
		Highlight{Kind: "champion", Champion: &Champion{ID: "MonkeyKing", Name: "Wukong"}, Games: 10, WinRate: 60},
		Highlight{Kind: "pentakills", Count: 1})
	got, _ := json.Marshal(high.Highlights)
	wantJSON, _ := json.Marshal(want)
	if string(got) != string(wantJSON) {
		t.Errorf("highlights\n got %s\nwant %s", got, wantJSON)
	}
	// The lowest player: no axis at 80, no winning champion, no pentakill,
	// and nothing negative instead.
	if low := f.card(f.low); len(low.Highlights) != 0 {
		t.Errorf("lowest player highlights = %+v, want none", low.Highlights)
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
