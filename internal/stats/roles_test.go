package stats

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Every headline tile is a catalog stat; a championship tile is one a typed
// scoreboard holds.
func TestHeadlineTilesInCatalog(t *testing.T) {
	typed := scoreboard{duration: 1800, killParticipation: sql.NullFloat64{Valid: true},
		damageShare: sql.NullFloat64{Valid: true}}.game().values
	for _, view := range []cards.View{cards.ViewRanked, cards.ViewLeague} {
		for _, p := range league.Positions {
			for _, key := range cards.HeadlineTiles(view, p) {
				s, ok := statFor(key)
				if !ok {
					t.Errorf("%s %s tile %s: no catalog stat", view, p, key)
					continue
				}
				if _, known := typed[s.key]; view == cards.ViewLeague && !known {
					t.Errorf("league %s tile %s: not on a typed scoreboard", p, key)
				}
			}
		}
	}
	if s, ok := statFor("laningLead"); !ok || s.key != "aheadAfterLaning" {
		t.Errorf("laningLead reads %q, want aheadAfterLaning", s.key)
	}
}

// seedRoles is seedLeague plus Mid A's (player 1, p-2) solo games, each 5/2/7:
// at mid 10 Wukong (6 wins) and 6 Ahri (0 wins); at top 11 Ahri and 3 Teemo;
// and a championship game at top (Garen), so the championship view has 2
// games at mid and 1 at top.
func seedRoles(t *testing.T) *sql.DB {
	t.Helper()
	conn := openDB(t)
	start := time.Date(2026, 12, 12, 21, 0, 0, 0, time.UTC)
	seedLeague(t, conn, start)
	exec(t, conn, `INSERT INTO series_games (id, series_id, number, match_id, blue_team_id, winner_team_id, duration, played_at)
		VALUES (5, 1, 3, NULL, 1, 1, 1800, ?)`, start.Add(-time.Hour).UTC().Format(time.RFC3339))
	exec(t, conn, `INSERT INTO series_game_players (game_id, player_id, team_id, position, champion_id,
			kills, deaths, assists, cs, gold, damage, vision_score)
		VALUES (5, 1, 1, 'top', 86, 3, 3, 3, 200, 10000, 15000, 20)`)
	kda := map[string]map[string]any{"p-2": {"kills": 5, "deaths": 2, "assists": 7}}
	i := 0
	for _, s := range []struct {
		n, wins  int
		key      int
		name     string
		position *string
	}{{10, 6, 62, "MonkeyKing", mid}, {6, 0, 103, "Ahri", mid}, {11, 0, 103, "Ahri", top}, {3, 0, 17, "Teemo", top}} {
		for j := range s.n {
			id := fmt.Sprintf("BR1_%d", 100+i)
			storeMatch(t, conn, id, 420, start.Add(-time.Duration(i+2)*time.Hour), matchFixture(t, kda), "p-2")
			cardGame(t, conn, "p-2", id, 420, s.position, 0.5)
			exec(t, conn, `UPDATE card_games SET champion_id = ?, champion_name = ?, win = ? WHERE match_id = ?`,
				s.key, s.name, j < s.wins, id)
			i++
		}
	}
	return conn
}

// A ranked role is offered from 15 games, a championship role from any; a
// role is checked only once the view has games; inside a role the champion
// filter counts that role's games alone.
func TestRoleViews(t *testing.T) {
	conn := seedRoles(t)
	wukong := cards.ChampionOf(62, "")
	rankedRoles := []cards.RoleGames{
		{Position: "top", Games: 14, Wins: 0}, {Position: "jungle", Games: 0, Wins: 0}, {Position: "mid", Games: 16, Wins: 6}, {Position: "bot", Games: 0, Wins: 0}, {Position: "support", Games: 0, Wins: 0}}
	leagueRoles := []cards.RoleGames{{Position: "top", Games: 1, Wins: 1}, {Position: "jungle", Games: 0, Wins: 0}, {Position: "mid", Games: 2, Wins: 1}, {Position: "bot", Games: 0, Wins: 0}, {Position: "support", Games: 0, Wins: 0}}
	tests := []struct {
		name      string
		player    int64
		view      View
		role      league.Position
		champion  string
		err       error
		status    string
		position  string
		games     int
		champions []ChampionGames
		rows      int // in the game list
	}{
		{"ranked at mid: its 16 games", 1, Ranked, "mid", "", nil, StatusOK, "mid", 16,
			[]ChampionGames{{wukong, "mid", 10}}, 16},
		{"ranked default: every champion at its most played lane", 1, Ranked, "", "", nil, StatusOK, "mid", 16,
			[]ChampionGames{{cards.ChampionOf(103, ""), "top", 11}, {wukong, "mid", 10}}, 20},
		{"ranked at mid on Wukong", 1, Ranked, "mid", "MonkeyKing", nil, StatusOK, "mid", 10,
			[]ChampionGames{{wukong, "mid", 10}}, 10},
		{"inside mid, Ahri has 6 games: not offered", 1, Ranked, "mid", "Ahri", ErrTooFewChampionGames, "", "", 0, nil, 0},
		{"ranked at top: 14 games, under 15", 1, Ranked, "top", "", ErrTooFewRoleGames, "", "", 0, nil, 0},
		{"ranked at jungle: none", 1, Ranked, "jungle", "", ErrTooFewRoleGames, "", "", 0, nil, 0},
		{"championship at top: one game is enough", 1, League, "top", "", nil, StatusOK, "top", 1,
			[]ChampionGames{{cards.ChampionOf(86, ""), "top", 1}}, 1},
		{"championship at mid", 1, League, "mid", "", nil, StatusOK, "mid", 2,
			[]ChampionGames{{cards.ChampionOf(103, ""), "mid", 2}}, 2},
		{"championship at bot: none", 1, League, "bot", "", ErrTooFewRoleGames, "", "", 0, nil, 0},
		{"no Riot account: the status, whatever the role", 2, Ranked, "top", "", nil, StatusNoRiotAccount, "", 0,
			[]ChampionGames{}, 0},
		{"no championship game at the role nor elsewhere", 4, League, "top", "", nil, StatusNoGames, "", 0,
			[]ChampionGames{}, 0},
	}
	exec(t, conn, `INSERT INTO players (id, nickname) VALUES (4, 'Bench')`)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := BuildDetails(t.Context(), conn, tt.player, tt.view, tt.role, tt.champion)
			list, listErr := BuildGames(t.Context(), conn, tt.player, tt.view, MaxGames, 0, tt.role, tt.champion)
			if tt.err != nil {
				if !errors.Is(err, tt.err) || !errors.Is(listErr, tt.err) {
					t.Fatalf("errors = %v, %v; want %v from both", err, listErr, tt.err)
				}
				if tt.champion == "" {
					if _, err := BuildChampions(t.Context(), conn, tt.player, tt.view, tt.role); !errors.Is(err, tt.err) {
						t.Errorf("champion table error = %v, want %v", err, tt.err)
					}
				}
				return
			}
			if err != nil || listErr != nil {
				t.Fatal(err, listErr)
			}
			if d.Status != tt.status || deref(d.Position) != tt.position || d.Games != tt.games {
				t.Errorf("details = %s at %q on %d games, want %s at %q on %d",
					d.Status, deref(d.Position), d.Games, tt.status, tt.position, tt.games)
			}
			if !reflect.DeepEqual(d.Champions, tt.champions) {
				t.Errorf("champions = %+v, want %+v", d.Champions, tt.champions)
			}
			wantRoles := rankedRoles
			switch {
			case tt.view == League && tt.player == 1:
				wantRoles = leagueRoles
			case tt.player != 1:
				wantRoles = []cards.RoleGames{{Position: "top", Games: 0, Wins: 0}, {Position: "jungle", Games: 0, Wins: 0}, {Position: "mid", Games: 0, Wins: 0}, {Position: "bot", Games: 0, Wins: 0}, {Position: "support", Games: 0, Wins: 0}}
			}
			if !slices.Equal(d.Roles, wantRoles) {
				t.Errorf("roles = %+v, want %+v", d.Roles, wantRoles)
			}
			if len(list.Games) != tt.rows {
				t.Errorf("%d game rows, want %d", len(list.Games), tt.rows)
			}
			for _, r := range list.Games {
				if tt.role != "" && deref(r.Position) != string(tt.role) {
					t.Errorf("a row at %s in the list at %s", deref(r.Position), tt.role)
				}
			}
		})
	}
}

// The champion table: the view's champions at one position, the details'
// typical values for each, most played first.
func TestChampionTable(t *testing.T) {
	conn := seedRoles(t)
	f := func(x float64) *float64 { return &x }
	tests := []struct {
		name     string
		view     View
		role     league.Position
		position string
		min      int
		rows     []ChampionRow
	}{
		{"ranked at mid", Ranked, "mid", "mid", 10, []ChampionRow{
			{Champion: cards.ChampionOf(62, ""), Games: 10, Wins: 6, KDA: f(6), CSPerMin: f(8), KillParticipation: f(50)},
			{Champion: cards.ChampionOf(103, ""), Games: 6, KDA: f(6), CSPerMin: f(8), KillParticipation: f(50)},
		}},
		{"ranked default: the axes position's", Ranked, "", "mid", 10, nil},
		// Typed game 1 (a win, 4/3/6, 240 CS and 18000 damage in 30 min) and
		// attached game 2 (a loss; its K/D/A and damage unknown to the
		// fixture, 8 CS/min).
		{"championship at mid", League, "mid", "mid", 1, []ChampionRow{
			{Champion: cards.ChampionOf(103, ""), Games: 2, Wins: 1, KDA: f(3.33), CSPerMin: f(8), DamagePerMin: f(600),
				KillParticipation: f(60)},
		}},
		{"championship at top", League, "top", "top", 1, []ChampionRow{
			{Champion: cards.ChampionOf(86, ""), Games: 1, Wins: 1, KDA: f(2), CSPerMin: f(6.67), DamagePerMin: f(500)},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table, err := BuildChampions(t.Context(), conn, 1, tt.view, tt.role)
			if err != nil {
				t.Fatal(err)
			}
			if table.Status != StatusOK || deref(table.Position) != tt.position || table.MinChampionGames != tt.min {
				t.Errorf("table = %s at %q (min %d)", table.Status, deref(table.Position), table.MinChampionGames)
			}
			if tt.rows == nil {
				return
			}
			if !reflect.DeepEqual(table.Champions, tt.rows) {
				t.Errorf("rows:\ngot  %s\nwant %s", jsonOf(table.Champions), jsonOf(tt.rows))
			}
		})
	}
	none, err := BuildChampions(t.Context(), conn, 2, Ranked, "")
	if err != nil || none.Status != StatusNoRiotAccount || none.Champions == nil || len(none.Champions) != 0 {
		t.Errorf("no Riot account = %+v, %v", none, err)
	}
}

// With no lane at 15 games the default ranked view counts every game at the
// card position (cards.RankedAxes: top, the first of the tied lanes), and
// its champion table sits there; a row that sets the filter links with the
// table's own position= — none here, as the details at the role top, 14
// games, are refused.
func TestChampionTableAxesFallback(t *testing.T) {
	conn := seedRoles(t)
	exec(t, conn, `UPDATE card_games SET position = 'bot' WHERE match_id IN ('BR1_110', 'BR1_111')`) // mid 14, top 14
	table, err := BuildChampions(t.Context(), conn, 1, Ranked, "")
	if err != nil {
		t.Fatal(err)
	}
	if deref(table.Position) != "top" || table.Games != 14 || len(table.Champions) != 2 ||
		table.Champions[0].Games < table.MinChampionGames {
		t.Fatalf("table = %s", jsonOf(table))
	}
	row := table.Champions[0]
	d, err := BuildDetails(t.Context(), conn, 1, Ranked, "", row.ID)
	if err != nil || deref(d.Position) != "top" || d.Games != row.Games {
		t.Errorf("the row's link: details at %q on %d games (%v), want top on %d", deref(d.Position), d.Games, err, row.Games)
	}
	if _, err := BuildDetails(t.Context(), conn, 1, Ranked, "top", row.ID); !errors.Is(err, ErrTooFewRoleGames) {
		t.Errorf("at the role top: %v, want ErrTooFewRoleGames", err)
	}
}

// The card's headline tiles: the role's four, over the games behind its
// series, each with its games and reference; a value only from the view's
// minimum known games.
func TestBuildCardHeadlines(t *testing.T) {
	conn := seedRoles(t)
	keys := func(hs []Headline) []string {
		out := []string{}
		for _, h := range hs {
			out = append(out, h.Key)
		}
		return out
	}
	byKey := func(hs []Headline, key string) Headline {
		i := slices.IndexFunc(hs, func(h Headline) bool { return h.Key == key })
		if i < 0 {
			return Headline{}
		}
		return hs[i]
	}
	b := cards.Bench()

	at := func(role league.Position) Card {
		t.Helper()
		c, err := BuildCard(t.Context(), conn, 1, role)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	mid := at("mid")
	if got := keys(mid.Headlines.Ranked); !slices.Equal(got, cards.HeadlineTiles(cards.ViewRanked, "mid")) {
		t.Errorf("ranked tiles at mid = %v", got)
	}
	kp := byKey(mid.Headlines.Ranked, "killParticipation")
	if kp.Value == nil || *kp.Value != 50 || kp.Games != 16 || !kp.Small || kp.Agg != "median" ||
		kp.Reference == nil || *kp.Reference != round(100*b.Metrics["kill_participation"].Positions["mid"].P50, 1) {
		t.Errorf("kill participation tile = %s", jsonOf(kp))
	}
	if dmg := byKey(mid.Headlines.Ranked, "damagePerMin"); dmg.Value != nil || dmg.Games != 0 {
		t.Errorf("a tile no game knows = %s, want no value", jsonOf(dmg))
	}
	if got := keys(mid.Headlines.League); !slices.Equal(got, cards.HeadlineTiles(cards.ViewLeague, "mid")) {
		t.Errorf("league tiles at mid = %v", got)
	}
	// Two players at mid: no league reference until three.
	if cs := byKey(mid.Headlines.League, "csPerMin"); cs.Value == nil || cs.Games != 2 || cs.Reference != nil ||
		cs.Agg != "mean" || !cs.Small {
		t.Errorf("league CS tile = %s", jsonOf(cs))
	}
	if mid.Form != nil {
		t.Errorf("form on 16 games = %+v, want none under 40", mid.Form)
	}

	// Top: 14 ranked games, under the minimum, and one championship game.
	top := at("top")
	if cs := byKey(top.Headlines.Ranked, "csPerMin"); cs.Value != nil || cs.Games != 14 {
		t.Errorf("ranked CS tile on 14 games = %s, want no value", jsonOf(cs))
	}
	if cs := byKey(top.Headlines.League, "csPerMin"); cs.Value == nil || *cs.Value != round(200.0/30, 2) || cs.Games != 1 {
		t.Errorf("league CS tile at top = %s", jsonOf(cs))
	}
	jungle := at("jungle")
	if len(jungle.Headlines.Ranked) != 0 || len(jungle.Headlines.League) != 0 || jungle.Form != nil {
		t.Errorf("tiles at a role without games = %s, form %+v", jsonOf(jungle.Headlines), jungle.Form)
	}
	// The default card: each view at its own position.
	def := at("")
	if !reflect.DeepEqual(def.Headlines, mid.Headlines) {
		t.Errorf("default tiles %s differ from mid's %s", jsonOf(def.Headlines), jsonOf(mid.Headlines))
	}
}

// Recent form: the latest 20 games at the role against every one there,
// from 40; win rate, KDA, kill participation, then the role's first ranked
// tile not among them.
func TestRecentForm(t *testing.T) {
	// games returns n games at mid, newest first: the newest 20 wins at
	// 60% KP, the rest losses at 40%.
	games := func(n int) []game {
		var out []game
		start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
		for i := range n {
			recent := i < formRecent
			kp := map[bool]float64{true: 0.6, false: 0.4}[recent]
			out = append(out, game{position: "mid", win: recent, minutes: 30,
				start:  start.Add(-time.Duration(i) * time.Hour).Format(time.RFC3339),
				values: map[string]float64{"kills": 4, "deaths": 2, "assists": 6, "killParticipation": kp, "damagePerMin": 800}})
		}
		slices.Reverse(out) // order does not matter
		return out
	}
	if f := recentForm(games(39), "mid"); f != nil {
		t.Errorf("form on 39 games = %+v, want none", f)
	}
	f := recentForm(games(40), "mid")
	if f == nil || f.Recent != 20 || f.Games != 40 {
		t.Fatalf("form = %+v", f)
	}
	v := func(x float64) *float64 { return &x }
	want := []FormBlock{
		{Key: "winRate", Unit: unitPercent, Agg: "rate", Recent: v(100), Season: v(50)},
		{Key: "kda", Unit: unitRatio, Agg: "ratio", Recent: v(5), Season: v(5)},
		{Key: "killParticipation", Unit: unitPercent, Agg: "median", Recent: v(60), Season: v(50)},
		{Key: "damagePerMin", Unit: unitPerMin, Agg: "median", Recent: v(800), Season: v(800)},
	}
	if !reflect.DeepEqual(f.Blocks, want) {
		t.Errorf("blocks:\ngot  %s\nwant %s", jsonOf(f.Blocks), jsonOf(want))
	}
	for _, tt := range []struct {
		role league.Position
		last string
	}{{"top", "laningLead"}, {"jungle", "epicShare"}, {"bot", "csPerMin"}, {"support", "visionPerMin"}} {
		f := recentForm(games(40), tt.role)
		if got := f.Blocks[len(f.Blocks)-1]; len(f.Blocks) != 4 || got.Key != tt.last || got.Recent != nil {
			t.Errorf("%s: last block %s, want %s (unknown in these games)", tt.role, jsonOf(got), tt.last)
		}
	}
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestByLength(t *testing.T) {
	// 40 mid games: 10 of 20 minutes (all won), 10 of 27, 10 of 32 (none
	// won), 10 of 40; damage per minute rises with the length.
	var games []game
	for i := range 40 {
		minutes := []float64{20, 27, 32, 40}[i/10]
		games = append(games, game{position: "mid", win: i < 10 || i >= 30, minutes: minutes,
			values: map[string]float64{"damagePerMin": minutes * 10}})
	}
	if b := byLength(games[:39], "mid"); b != nil {
		t.Errorf("on 39 games = %+v, want none", b)
	}
	b := byLength(games, "mid")
	if b == nil || b.Tile.Key != "damagePerMin" || b.Tile.Unit != unitPerMin || len(b.Buckets) != 4 {
		t.Fatalf("byLength = %+v", b)
	}
	v := func(x float64) *float64 { return &x }
	to := func(n int) *int { return &n }
	want := []LengthBucket{
		{From: 0, To: to(25), Games: 10, WinRate: v(100), Value: v(200)},
		{From: 25, To: to(30), Games: 10, WinRate: v(0), Value: v(270)},
		{From: 30, To: to(35), Games: 10, WinRate: v(0), Value: v(320)},
		{From: 35, To: nil, Games: 10, WinRate: v(100), Value: v(400)},
	}
	if !reflect.DeepEqual(b.Buckets, want) {
		got, _ := json.Marshal(b.Buckets)
		w, _ := json.Marshal(want)
		t.Errorf("buckets:\ngot  %s\nwant %s", got, w)
	}
	// An empty bucket has no numbers.
	short := slices.Clone(games)
	for i := range short {
		if short[i].minutes == 27 {
			short[i].minutes = 20
		}
	}
	if b := byLength(short, "mid"); b.Buckets[1].Games != 0 || b.Buckets[1].WinRate != nil || b.Buckets[1].Value != nil {
		t.Errorf("empty bucket = %+v", b.Buckets[1])
	}
}
