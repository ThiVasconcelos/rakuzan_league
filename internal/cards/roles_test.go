package cards

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

func TestParseRole(t *testing.T) {
	tests := []struct {
		in   string
		want league.Position
		err  bool
	}{
		{"", "", false}, {"top", "top", false}, {"jungle", "jungle", false}, {"mid", "mid", false},
		{"bot", "bot", false}, {"support", "support", false},
		{"substitute", "", true}, {"Mid", "", true}, {"middle", "", true}, {"adc", "", true}, {" mid", "", true},
	}
	for _, tt := range tests {
		got, err := ParseRole(tt.in)
		if got != tt.want || (err != nil) != tt.err {
			t.Errorf("ParseRole(%q) = %q, %v", tt.in, got, err)
		}
	}
}

// A ranked role is offered from the minimum every ranked metric needs, a
// championship role from any game (the user, 2026-12-05: "pode ser 15").
func TestMinRoleGames(t *testing.T) {
	if got := MinRoleGames(ViewRanked); got != 15 {
		t.Errorf("ranked = %d, want 15", got)
	}
	if got := MinRoleGames(ViewLeague); got != 1 {
		t.Errorf("league = %d, want 1", got)
	}
}

// played builds per-champion-and-position totals: champion, position,
// games, wins, repeated.
func played(spec ...any) []championTotals {
	var out []championTotals
	for i := 0; i < len(spec); i += 4 {
		c := championTotals{Champion: Champion{ID: spec[i].(string), Name: spec[i].(string)},
			position: league.Position(spec[i+1].(string))}
		c.games, c.wins = spec[i+2].(int), spec[i+3].(int)
		out = append(out, c)
	}
	return out
}

// The role a player is grouped by: championship games, else the roster
// lane, else the card queue's main lane; its numbers from the same source.
func TestRoleOf(t *testing.T) {
	share := func(position string, s float64) *RoleShare { return &RoleShare{Position: position, Share: s} }
	tests := []struct {
		name         string
		championship []championTotals
		leaguePos    league.Position
		roster       league.Position
		ranked       []championTotals
		lane         league.Position
		want         Role
	}{
		{"championship games: the league position, their numbers",
			played("Ahri", "mid", 3, 2, "Garen", "top", 1, 1), "mid", "top", played("Annie", "top", 40, 20), "top",
			role(RoleLeague, "mid", 3, 2, ptr(75.0), "Ahri", share("top", 25))},
		{"a lone championship game at another lane still wins over the roster",
			played("Garen", "top", 1, 0), "top", "mid", played("Annie", "mid", 40, 20), "mid",
			role(RoleLeague, "top", 1, 0, ptr(100.0), "Garen", nil)},
		{"no championship game: the roster lane, ranked numbers there",
			nil, "", "jungle", played("Vi", "jungle", 10, 6, "Lee", "jungle", 12, 5, "Annie", "top", 8, 4), "jungle",
			role(RoleRoster, "jungle", 22, 11, ptr(73.3), "Lee", share("top", 26.7))},
		{"the roster lane with no ranked game there",
			nil, "", "support", played("Annie", "mid", 30, 15), "support",
			role(RoleRoster, "support", 0, 0, ptr(0.0), "", share("mid", 100))},
		{"a free agent: the main ranked lane",
			nil, "", "", played("Ahri", "mid", 12, 7, "Jinx", "bot", 3, 1), "mid",
			role(RoleRanked, "mid", 12, 7, ptr(80.0), "Ahri", share("bot", 20))}, // 20% shows
		{"a second lane under 20% does not show",
			nil, "", "", played("Ahri", "mid", 41, 20, "Jinx", "bot", 10, 5), "mid",
			role(RoleRanked, "mid", 41, 20, ptr(80.4), "Ahri", nil)}, // 19.6%
		{"a substitute: the main ranked lane",
			nil, "", league.Substitute, played("Garen", "top", 16, 8), "top",
			role(RoleRanked, "top", 16, 8, ptr(100.0), "Garen", nil)},
		{"games without a position count in the share",
			nil, "", "", played("Garen", "top", 15, 8, "Garen", "", 5, 2), "top",
			role(RoleRanked, "top", 15, 8, ptr(75.0), "Garen", nil)},
		{"no Riot account and no lane: no role yet", nil, "", "", nil, "", Role{}},
		{"no Riot account, a roster lane", nil, "", "mid", nil, "",
			role(RoleRoster, "mid", 0, 0, nil, "", nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := roleOf(tt.championship, tt.leaguePos, tt.roster, tt.ranked, tt.lane)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("role = %s\nwant   %s", roleString(got), roleString(tt.want))
			}
		})
	}
}

// role builds a Role; an empty champion is none.
func role(source RoleSource, position string, games, wins int, share *float64, champion string, also *RoleShare) Role {
	r := Role{Position: &position, Source: &source, Games: games, Wins: wins, Share: share, Also: also}
	if champion != "" {
		r.Champion = &Champion{ID: champion, Name: champion}
	}
	return r
}

func roleString(r Role) string {
	b, _ := json.Marshal(r)
	return string(b)
}

// Each view and role has four distinct tiles; the championship's are
// scoreboard metrics, which a typed game holds.
func TestHeadlineTiles(t *testing.T) {
	for _, v := range []View{ViewRanked, ViewLeague} {
		for _, l := range lanes {
			tiles := HeadlineTiles(v, l.position)
			if len(tiles) != 4 || len(slices.Compact(slices.Sorted(slices.Values(tiles)))) != 4 {
				t.Errorf("%s %s: %v, want 4 distinct tiles", v, l.position, tiles)
			}
			if v != ViewLeague {
				continue
			}
			for _, key := range tiles {
				if !slices.ContainsFunc(Metrics, func(m Metric) bool { return m.Key == key && m.Scoreboard }) {
					t.Errorf("league %s tile %s is not on the typed scoreboard", l.position, key)
				}
			}
		}
	}
	if got := HeadlineTiles(ViewRanked, league.Substitute); got != nil {
		t.Errorf("substitute tiles = %v, want none", got)
	}
	// The spec's ranked lists (docs/players.md, Per-role views).
	if got := HeadlineTiles(ViewRanked, "support"); !slices.Equal(got,
		[]string{"visionPerMin", "controlWardsPerMin", "killParticipation", "wardsKilledPerMin"}) {
		t.Errorf("ranked support tiles = %v", got)
	}
}

// playAt plays every game at teamPosition with cs creeps in 30 minutes, a win
// every other game.
func playAt(teamPosition string, cs int) func(i int, p, match map[string]any) {
	return func(i int, p, match map[string]any) {
		p["teamPosition"], p["totalMinionsKilled"], p["neutralMinionsKilled"], p["win"] = teamPosition, cs, 0, i%2 == 0
	}
}

// A card at a role scores that role's games on that role's anchors, and
// its highlights read them too; the role list counts every role whatever
// the card's.
func TestBuildRole(t *testing.T) {
	f := newFixture(t)
	id := f.player("P", "p", "mid")
	f.games("p", soloQueue.id, 20, playAt("MIDDLE", 200)) // 6.67 CS/min, Annie at 50%
	// Jungle: Fiddlesticks at 75% with a pentakill, highlights of that role
	// alone.
	f.games("p", soloQueue.id, 16, func(i int, p, match map[string]any) {
		playAt("JUNGLE", 200)(i, p, match)
		p["championId"], p["championName"], p["win"] = 9, "FiddleSticks", i < 12
		if i == 0 {
			p["pentaKills"] = 1
		}
	})
	f.games("p", soloQueue.id, 5, playAt("TOP", 200))
	f.games("p", flexQueue.id, 30, playAt("BOTTOM", 200)) // another queue: not the card's

	def, mid, jungle, top, support := f.card(id), f.cardAt(id, "mid"), f.cardAt(id, "jungle"), f.cardAt(id, "top"), f.cardAt(id, "support")
	if !reflect.DeepEqual(def.Axes, mid.Axes) || !reflect.DeepEqual(def.Highlights, mid.Highlights) {
		t.Errorf("the card at its own position differs from the default card")
	}
	wantRoles := []RoleGames{{"top", 5, 3}, {"jungle", 16, 12}, {"mid", 20, 10}, {"bot", 0, 0}, {"support", 0, 0}}
	for _, c := range []Card{def, jungle, support} {
		if !slices.Equal(c.Roles.Ranked, wantRoles) {
			t.Errorf("ranked roles = %+v, want %+v", c.Roles.Ranked, wantRoles)
		}
	}
	for _, tt := range []struct {
		card  Card
		role  string
		games int
	}{{mid, "mid", 20}, {jungle, "jungle", 16}, {top, "top", 5}, {support, "support", 0}} {
		if r := tt.card.Axes.Ranked; deref(r.Position) != tt.role || r.Games != tt.games {
			t.Errorf("%s: ranked series at %v over %d games", tt.role, deref(r.Position), r.Games)
		}
		// The card's own fields stay the player's.
		if deref(tt.card.Player.Position) != "mid" || tt.card.Games != 41 || tt.card.Queue == nil || *tt.card.Queue != "solo" {
			t.Errorf("%s: player %+v, %d games", tt.role, tt.card.Player, tt.card.Games)
		}
	}
	// The same 6.67 CS/min scores higher on the jungle's knots than on mid's.
	jf, mf := jungle.Axes.Ranked.Values[Farming], mid.Axes.Ranked.Values[Farming]
	if jf == nil || mf == nil || jf.Metrics[0].Value != mf.Metrics[0].Value || jf.Score <= mf.Score {
		t.Errorf("farming at jungle %+v, at mid %+v: want the same value scoring higher at jungle", jf, mf)
	}
	if jf != nil && jf.Metrics[0].Anchors.Excellence != 8.2 {
		t.Errorf("jungle CS/min anchors = %+v, want 99 at 8.2", jf.Metrics[0].Anchors)
	}
	// Under the ranked minimum: every axis not enough.
	for _, a := range Axes {
		if top.Axes.Ranked.Values[a] != nil || top.Axes.Ranked.Missing[a] != MissingNotEnoughGames {
			t.Errorf("top %s = %+v, missing %q", a, top.Axes.Ranked.Values[a], top.Axes.Ranked.Missing[a])
		}
	}
	// Highlights follow the role: its axes, its champions, its pentakills.
	for _, h := range top.Highlights {
		if h.Kind == "axis" {
			t.Errorf("an axis highlight at a role without enough games: %+v", h)
		}
	}
	kinds := func(c Card) (champions []string, pentaKills int) {
		for _, h := range c.Highlights {
			switch h.Kind {
			case "champion":
				champions = append(champions, h.Champion.ID)
			case "pentakills":
				pentaKills = h.Count
			}
		}
		return champions, pentaKills
	}
	if champions, pentaKills := kinds(jungle); !slices.Equal(champions, []string{"Fiddlesticks"}) || pentaKills != 1 {
		t.Errorf("jungle highlights: champions %v, %d pentakills; want Fiddlesticks and 1", champions, pentaKills)
	}
	for _, c := range []Card{mid, top, support} {
		if champions, pentaKills := kinds(c); len(champions) > 0 || pentaKills > 0 {
			t.Errorf("%s highlights: champions %v, %d pentakills from another role",
				deref(c.Axes.Ranked.Position), champions, pentaKills)
		}
	}
	// The top champions stay every role's.
	if len(mid.TopChampions) != 2 || mid.TopChampions[0].ID != "Annie" || mid.TopChampions[1].ID != "Fiddlesticks" {
		t.Errorf("top champions at mid = %+v, want Annie then Fiddlesticks", mid.TopChampions)
	}
}

// The championship series and the Nota follow the role: that role's lines,
// any count; the role list counts each role's lines and wins.
func TestBuildRoleLeague(t *testing.T) {
	f := newLeagueFixture(t)
	s := f.series(2, 1)
	f.typed(s, 1, f.team)
	f.typed(s, 2, f.opp)
	f.typed(s, 3, f.team)
	// Game 3: GEN's mid plays top (and its top player sits out).
	f.exec(`DELETE FROM series_game_players WHERE player_id = ? AND game_id = (SELECT MAX(id) FROM series_games)`, f.gen[0])
	f.exec(`UPDATE series_game_players SET position = 'top' WHERE player_id = ? AND game_id = (SELECT MAX(id) FROM series_games)`, f.gen[2])
	mid := f.gen[2]
	def, top, jungle := f.card(mid), f.cardAt(mid, "top"), f.cardAt(mid, "jungle")
	if !slices.Equal(def.Roles.League, []RoleGames{{"top", 1, 1}, {"jungle", 0, 0}, {"mid", 2, 1}, {"bot", 0, 0}, {"support", 0, 0}}) {
		t.Errorf("league roles = %+v", def.Roles.League)
	}
	if l := def.Axes.League; deref(l.Position) != "mid" || l.Games != 2 || deref(def.Overall.Position) != "mid" {
		t.Errorf("default: league series %+v, overall %+v", l, def.Overall)
	}
	if l := top.Axes.League; deref(l.Position) != "top" || l.Games != 1 || l.Values[Damage] != nil ||
		top.Overall.Games != 1 || top.Overall.Status != OverallFewGames || deref(top.Overall.Position) != "top" {
		t.Errorf("at top: league series %+v, overall %+v", l, top.Overall)
	}
	if l := jungle.Axes.League; l == nil || l.Games != 0 || deref(jungle.Overall.Position) != "jungle" {
		t.Errorf("at a role without a line: league series %+v, overall %+v", l, jungle.Overall)
	}
	// Without a Riot account the ranked roles are all 0.
	if !slices.Equal(def.Roles.Ranked, roleGames(nil)) || def.Axes.Ranked != nil {
		t.Errorf("ranked without an account: roles %+v, series %+v", def.Roles.Ranked, def.Axes.Ranked)
	}
}

// The list groups each player by their role (Fronts).
func TestFrontsRole(t *testing.T) {
	f := newLeagueFixture(t)
	s := f.series(2, 1)
	f.typed(s, 1, f.team)
	f.typed(s, 2, f.opp)
	f.typed(s, 3, f.team)
	bench := f.player("Bench", "bench", "jungle")
	f.games("bench", soloQueue.id, 10, playAt("JUNGLE", 200))
	f.games("bench", soloQueue.id, 5, playAt("TOP", 200))
	agent := f.freeAgent("Agent", "agent", "approved")
	f.games("agent", soloQueue.id, 12, playAt("MIDDLE", 200))
	sub := f.player("Sub", "sub", "substitute")
	f.games("sub", flexQueue.id, 16, playAt("TOP", 200))
	nobody := f.freeAgent("Nobody", "nobody", "approved")

	players, err := league.LoadSeasonPlayers(t.Context(), f.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	fronts, err := Fronts(t.Context(), f.db, players)
	if err != nil {
		t.Fatal(err)
	}
	annie := "Annie"
	tests := []struct {
		id   int64
		want Role
	}{
		{f.gen[2], role(RoleLeague, "mid", 3, 2, ptr(100.0), "", nil)}, // champion 3 in the typed fixture
		{bench, role(RoleRoster, "jungle", 10, 5, ptr(66.7), annie, &RoleShare{"top", 33.3})},
		{agent, role(RoleRanked, "mid", 12, 6, ptr(100.0), annie, nil)},
		{sub, role(RoleRanked, "top", 16, 8, ptr(100.0), annie, nil)}, // the card queue: flex
		{nobody, Role{}},
	}
	for _, tt := range tests {
		got := fronts[tt.id].Role
		got.Champion, tt.want.Champion = nil, nil
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("player %d: role %s, want %s", tt.id, roleString(got), roleString(tt.want))
		}
	}
	if c := fronts[agent].Role.Champion; c == nil || c.ID != "Annie" {
		t.Errorf("agent's main champion at mid = %+v", c)
	}
	if c := fronts[f.gen[2]].Role.Champion; c == nil || *c != ChampionOf(3, "") {
		t.Errorf("mid's main championship champion = %+v", c)
	}
}

// The overall role: every lane with enough games combined, weighted by
// games; no position, no anchors; the reason an axis is missing kept when
// the lanes agree.
func TestCombine(t *testing.T) {
	mid := &AxisSeries{Games: 30, Position: ptr("mid"), Values: AxisValues{}, Missing: map[Axis]Missing{}}
	top := &AxisSeries{Games: 10, Position: ptr("top"), Values: AxisValues{}, Missing: map[Axis]Missing{}}
	for _, a := range Axes {
		mid.Values[a], top.Values[a] = nil, nil
		mid.Missing[a], top.Missing[a] = MissingNotEnoughGames, MissingNotEnoughGames
	}
	mid.Values[Farming] = &AxisValue{Score: 80, Games: 30, Metrics: []MetricValue{{Key: "csPerMin", Value: 8, Score: 80, Anchors: &Anchors{}}}}
	top.Values[Farming] = &AxisValue{Score: 40, Games: 10, Metrics: []MetricValue{{Key: "csPerMin", Value: 6, Score: 40, Anchors: &Anchors{}}}}
	mid.Values[Vision] = &AxisValue{Score: 70, Games: 30, Metrics: []MetricValue{}}
	top.Values[Precision], top.Missing[Precision] = nil, MissingFewSkillshots
	delete(mid.Missing, Farming)
	delete(mid.Missing, Vision)
	delete(top.Missing, Farming)

	got := combine([]*AxisSeries{mid, nil, top, {Games: 0}}, rankedRules)
	if got == nil || got.Position != nil || got.Games != 40 {
		t.Fatalf("combine() = %+v", got)
	}
	farm := got.Values[Farming]
	if farm == nil || farm.Score != 70 || farm.Games != 40 || farm.Small || len(farm.Metrics) != 1 ||
		farm.Metrics[0].Value != 7.5 || farm.Metrics[0].Score != 70 || farm.Metrics[0].Anchors != nil {
		t.Errorf("farming = %+v", farm)
	}
	if v := got.Values[Vision]; v == nil || v.Score != 70 || v.Games != 30 || v.Small {
		t.Errorf("vision (mid only) = %+v", v)
	}
	if got.Values[Precision] != nil || got.Missing[Precision] != MissingNotEnoughGames {
		t.Errorf("precision: %v / %v, want not_enough_games (the lanes disagree)", got.Values[Precision], got.Missing[Precision])
	}
	if combine(nil, rankedRules) != nil {
		t.Error("combine(nil) != nil")
	}
	if p, err := ParseRole("all"); err != nil || p != RoleAll {
		t.Errorf("ParseRole(all) = %q, %v", p, err)
	}
}
