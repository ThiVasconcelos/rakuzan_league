package cards

import (
	"database/sql"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

func TestScoreboardRow(t *testing.T) {
	l := scoreboardLine{position: "mid", duration: 1800, kills: 3, deaths: 2, assists: 6, cs: 240, gold: 12000,
		damage: 24000, vision: 30, killParticipation: sql.NullFloat64{Float64: 0.6, Valid: true}}
	r := l.row()
	want := map[string]float64{"kill_participation": 0.6, "takedowns_per_min": 0.3, "damage_per_min": 800,
		"deaths_per_min": 2.0 / 30, "cs_per_min": 8, "gold_per_min": 400, "vision_per_min": 1}
	if r.Position != "mid" || r.Minutes != 30 {
		t.Errorf("row %+v", r)
	}
	for i, m := range Metrics {
		v := r.Values[i]
		w, ok := want[m.Column]
		switch {
		case ok && (!v.Valid || math.Abs(v.Float64-w) > 1e-9):
			t.Errorf("%s = %+v, want %v", m.Column, v, w)
		case !ok && v.Valid:
			t.Errorf("%s known in a typed line", m.Column)
		}
		// Every scoreboard metric but a NULL share is known, and nothing else.
		if m.Scoreboard != (ok || m.Column == "damage_share") {
			t.Errorf("%s: scoreboard flag %v disagrees with the typed line", m.Column, m.Scoreboard)
		}
	}
}

func TestLeagueMean(t *testing.T) {
	pb := &PositionBenchmark{P01: 0, P99: 50, Scale: &Scale{Floor: 10, Typical: 20, Excellence: 40}}
	// The scale reaches past the reference: excellence above p99, floor
	// below p01; for a lower-is-better metric, the floor is the high end.
	wide := &PositionBenchmark{P01: 5, P99: 30, Scale: &Scale{Floor: 2, Typical: 20, Excellence: 40}}
	wideLow := &PositionBenchmark{P01: 5, P99: 30, Scale: &Scale{Floor: 40, Typical: 20, Excellence: 2}}
	// Expects 10 at 20 minutes, 20 at its typical 30.
	curve := &PositionBenchmark{P01: 0, P99: 100, Scale: pb.Scale, Length: &LengthCurve{TypicalMinutes: 30, Points: [][2]float64{{20, 10}, {30, 20}}}}
	perMin, share := metricIndex(t, "damage_per_min"), metricIndex(t, "kill_participation")
	precision, cs := metricIndex(t, "skillshots_hit_per_min"), metricIndex(t, "cs_per_min")
	value := func(i int, minutes, v float64) Row {
		r := Row{Minutes: minutes, Values: make([]sql.NullFloat64, len(Metrics))}
		r.Values[i] = sql.NullFloat64{Float64: v, Valid: true}
		return r
	}
	tests := []struct {
		name     string
		i        int
		rows     []Row
		pb       *PositionBenchmark
		want     float64
		n, known int
	}{
		{"per minute: total over total minutes", perMin, []Row{value(perMin, 30, 10), value(perMin, 10, 30)}, nil, 15, 2, 2},
		{"one stomp is winsorized", perMin, []Row{value(perMin, 30, 10), value(perMin, 10, 100)}, pb, 20, 2, 2},
		{"winsorized at excellence, not at a lower p99", share, []Row{value(share, 30, 100)}, wide, 40, 1, 1},
		{"between p99 and excellence: kept", share, []Row{value(share, 30, 35)}, wide, 35, 1, 1},
		{"down to the floor below p01", share, []Row{value(share, 30, 3), value(share, 30, 0)}, wide, 2.5, 2, 2},
		{"lower is better: the floor is the high end", share, []Row{value(share, 30, 50), value(share, 30, 1)}, wideLow, 21, 2, 2},
		{"a share is a plain mean", share, []Row{value(share, 30, 10), value(share, 10, 30)}, nil, 20, 2, 2},
		{"unknown values are left out", share, []Row{value(share, 30, 0), value(perMin, 10, 30)}, nil, 0, 1, 1},
		{"no game", share, nil, nil, 0, 0, 0},
		{"precision: a game without a hit is left out, though known", precision,
			[]Row{value(precision, 30, 2), value(precision, 30, 0), value(perMin, 30, 5)}, nil, 2, 1, 2},
		{"precision: no hit at all", precision, []Row{value(precision, 30, 0)}, nil, 0, 0, 1},
		// 10 CS/min in 20 minutes reads 20, in 30 minutes 20: weighted by minutes.
		{"CS/min at typical length when scored", cs, []Row{value(cs, 20, 10), value(cs, 30, 20)}, curve, 20, 2, 2},
		{"CS/min as played when shown", cs, []Row{value(cs, 20, 10), value(cs, 30, 20)}, nil, 16, 2, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, n, known := leagueMean(tt.rows, tt.i, tt.pb)
			if math.Abs(got-tt.want) > 1e-9 || n != tt.n || known != tt.known {
				t.Errorf("leagueMean = %v, %d, %d; want %v, %d, %d", got, n, known, tt.want, tt.n, tt.known)
			}
		})
	}
}

// The championship prior μ = (N·L + 10·typical) / (N + 10): the mean of
// every counting line at the position, pulled toward typical (20 in
// testBench) while lines are few.
func TestPrior(t *testing.T) {
	set := map[string]func(int) float64{
		"damage_per_min":         func(int) float64 { return 32 },
		"skillshots_hit_per_min": func(i int) float64 { return float64(i%2) * 40 }, // a hit every other game
	}
	c := &championship{b: testBench(), lines: map[int64][]Row{
		1: rows(4, "mid", set),
		2: append(rows(1, "mid", set), rows(5, "top", every(90))...), // top lines are not mid's
	}}
	mu := c.prior("mid")
	for _, tt := range []struct {
		column string
		want   float64
	}{
		{"damage_per_min", (5*32.0 + 10*20) / 15},         // 5 mid lines
		{"skillshots_hit_per_min", (2*40.0 + 10*20) / 12}, // only the 2 with a hit
		{"cs_at_10", 20}, // no line knows it: typical
	} {
		if got := mu[metricIndex(t, tt.column)]; math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: μ = %v, want %v", tt.column, got, tt.want)
		}
	}
}

func TestLeaguePosition(t *testing.T) {
	at := func(positions ...league.Position) []Row {
		var out []Row
		for _, p := range positions {
			out = append(out, Row{Position: p})
		}
		return out
	}
	tests := []struct {
		name   string
		rows   []Row
		roster league.Position
		want   league.Position
	}{
		{"most lines", at("mid", "top", "mid"), "top", "mid"},
		{"a tie goes to the roster position", at("mid", "top"), "top", "top"},
		{"a tie without the roster lane: the earlier lane", at("bot", "mid"), "top", "mid"},
		{"a substitute's tie: the earlier lane", at("support", "jungle"), "substitute", "jungle"},
	}
	for _, tt := range tests {
		if got := leaguePosition(tt.rows, tt.roster); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestNotaPoints(t *testing.T) {
	tests := []struct {
		name  string
		s     int
		peers []int
		want  float64
	}{
		// The spec's worked example: six mid peers, the lowest at 48.
		{"worked example", 70, []int{48, 55, 60, 64, 70, 80}, 55 + 44*(70-46.8)/(99-46.8)},
		{"the league's lowest reads about 55", 48, []int{48, 55, 60, 64, 70, 80}, 55 + 44*(48-46.8)/(99-46.8)},
		{"excellence reads 99", 99, []int{48, 99}, 99},
		{"below the floor clamps at 55", 30, []int{30, 60, 70}, 55},
		{"few peers lean the floor toward 45", 70, []int{70}, 55 + 44*(70-(70.0+180)/5)/(99-(70.0+180)/5)},
	}
	for _, tt := range tests {
		if got := notaPoints(tt.s, tt.peers); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestOverall covers the Nota's statuses and its value from known metric
// scores: one score s on every scoreboard metric at a position. The peers
// at a position are every player with 3+ lines there, whatever their own
// league position; at a role, the Nota reads that role's lines alone.
func TestOverall(t *testing.T) {
	c := &championship{b: testBench(), lines: map[int64][]Row{}, positions: map[int64]league.Position{},
		aggs: map[int64]map[league.Position][]*aggregate{}}
	// add gives the player games lines at pos, scoring s on every metric;
	// their first is their league position.
	add := func(id int64, pos league.Position, games int, s float64) {
		if _, ok := c.positions[id]; !ok {
			c.positions[id] = pos
			c.aggs[id] = map[league.Position][]*aggregate{}
		}
		c.lines[id] = append(c.lines[id], rows(games, pos, nil)...)
		aggs := make([]*aggregate, len(Metrics))
		for i, m := range Metrics {
			if m.ScoredAt(pos) {
				aggs[i] = &aggregate{n: games, score: s}
			}
		}
		c.aggs[id][pos] = aggs
	}
	add(1, "mid", 6, 99)
	add(1, "top", 1, 99)
	add(2, "mid", 3, 50)
	add(3, "mid", 5, 70)
	add(4, "mid", 2, 90)
	add(5, "top", 4, 80)
	add(5, "mid", 3, 60) // a top player's 3 mid lines: a mid peer
	add(6, "top", 3, 40)
	add(7, "top", 3, 70)
	// Player 9 never played: an admin's provisional grade stands in, at
	// the roster's position (docs/league_rules.md).
	c.grades = map[int64]int{9: 72, 1: 60} // player 1's is ignored: they played
	c.rosterPositions = map[int64]league.Position{9: "bot"}
	// The floor of q peers whose lowest is low; a score's points over it.
	floor := func(low float64, q int) float64 { return (float64(q)*low + 4*45) / float64(q+4) }
	points := func(s, floor float64) int { return int(math.Round(55 + 44*(s-floor)/(99-floor))) }
	midFloor, topFloor := floor(50, 4), floor(40, 3)
	tests := []struct {
		id       int64
		role     league.Position
		status   OverallStatus
		value    int // 0: null
		position string
		games    int
		peers    int
	}{
		{1, "", OverallOK, 99, "mid", 6, 4},
		{2, "", OverallProvisional, points(50, midFloor), "mid", 3, 4},
		{3, "", OverallProvisional, points(70, midFloor), "mid", 5, 4},
		{4, "", OverallFewGames, 0, "mid", 2, 4},
		{5, "", OverallProvisional, points(80, topFloor), "top", 4, 3},
		{1, "mid", OverallOK, 99, "mid", 6, 4}, // the league position as a role: the same Nota
		{5, "mid", OverallProvisional, points(60, midFloor), "mid", 3, 4},
		{1, "top", OverallFewGames, 0, "top", 1, 3},
		{4, "top", OverallFewGames, 0, "top", 0, 3}, // no line there
		{2, "jungle", OverallFewGames, 0, "jungle", 0, 0},
		{8, "", OverallNoGames, 0, "", 0, 0},
		{8, "mid", OverallNoGames, 0, "", 0, 0},
		{9, "", OverallAdmin, 72, "bot", 0, 0},
		{9, "mid", OverallAdmin, 72, "bot", 0, 0},
	}
	for _, tt := range tests {
		o := c.overall(tt.id, tt.role)
		value := 0
		if o.Value != nil {
			value = *o.Value
		}
		if o.Status != tt.status || value != tt.value || deref(o.Position) != deref(ptrOrNil(tt.position)) ||
			o.Games != tt.games || o.Peers != tt.peers {
			t.Errorf("player %d at %q: %+v (value %d); want %s, %d at %q, %d games, %d peers",
				tt.id, tt.role, o, value, tt.status, tt.value, tt.position, tt.games, tt.peers)
		}
	}
	// The league's lowest at the position reads about 55, never far below.
	if v := *c.overall(2, "").Value; v < 55 || v > 58 {
		t.Errorf("lowest = %d", v)
	}
	// The championship series follows the role too: its lines there.
	if s := c.series(5, "mid"); deref(s.Position) != "mid" || s.Games != 3 {
		t.Errorf("series at mid = %+v", s)
	}
	if s := c.series(4, "top"); s == nil || s.Games != 0 || s.Missing[Damage] != MissingNotEnoughGames {
		t.Errorf("series at a role without a line = %+v", s)
	}
	if s := c.series(8, "mid"); s != nil {
		t.Errorf("series without a line this season = %+v, want nil", s)
	}
}

func ptrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// An excellence average over many championship games (of typical length)
// scores 99 at every scored metric and position, as in the ranked view:
// winsorizing never cuts below the excellence anchor (support vision's 4.2
// sits above its p99).
func TestChampionshipExcellence(t *testing.T) {
	b := Bench()
	for i, m := range Metrics {
		for _, l := range lanes {
			pb := b.position(m, l.position)
			if pb == nil {
				continue
			}
			lines := rows(200, l.position, map[string]func(int) float64{m.Column: func(int) float64 { return pb.Excellence }})
			for j := range lines {
				if pb.Length != nil {
					lines[j].Minutes = pb.Length.TypicalMinutes
				}
			}
			c := &championship{b: b, lines: map[int64][]Row{1: lines}}
			c.priors = map[league.Position][]float64{l.position: c.prior(l.position)}
			if got := roundScore(c.aggregates(lines, l.position)[i].score); got != scoreExcellence {
				t.Errorf("%s %s: %v every game scores %d, want 99", m.Column, l.position, pb.Excellence, got)
			}
		}
	}
}

// Each axis weighs as the position's Nota weights say: a player at
// excellence on one metric alone, at the league's lowest elsewhere, reads
// 55 + 44 · W / 100. Farming (CS) and gold weigh apart.
func TestNotaWeights(t *testing.T) {
	tests := []struct {
		pos    league.Position
		column string
		weight float64
	}{
		{"top", "cs_per_min", 15},
		{"top", "gold_per_min", 10},
		{"jungle", "cs_per_min", 10},
		{"jungle", "gold_per_min", 5},
		{"mid", "cs_per_min", 10},
		{"mid", "gold_per_min", 10},
		{"bot", "cs_per_min", 20},
		{"bot", "gold_per_min", 10},
		{"support", "gold_per_min", 0},
		{"support", "vision_per_min", 35 * 2.0 / 2}, // vision's only scoreboard metric
		{"mid", "kill_participation", 20 * 2.0 / 3}, // weight 2 of fighting's 3
	}
	for _, tt := range tests {
		c := &championship{b: testBench(), lines: map[int64][]Row{}, positions: map[int64]league.Position{},
			aggs: map[int64]map[league.Position][]*aggregate{}}
		for id := int64(1); id <= 3; id++ {
			c.positions[id], c.lines[id] = tt.pos, rows(6, tt.pos, nil)
			aggs := make([]*aggregate, len(Metrics))
			for i, m := range Metrics {
				if m.ScoredAt(tt.pos) {
					aggs[i] = &aggregate{n: 6, score: 30}
					if id == 1 && m.Column == tt.column {
						aggs[i].score = 99
					}
				}
			}
			c.aggs[id] = map[league.Position][]*aggregate{tt.pos: aggs}
		}
		o := c.overall(1, "")
		if want := int(math.Round(55 + 44*tt.weight/100)); o.Value == nil || *o.Value != want {
			t.Errorf("%s %s: %+v, want %d", tt.pos, tt.column, o, want)
		}
	}
	for pos, w := range notaWeights {
		sum := 0.0
		for _, x := range w {
			sum += x
		}
		if sum != 100 {
			t.Errorf("%s weights sum to %v", pos, sum)
		}
	}
}

// leagueFixture is a season of two teams of five, GEN (unlinked but its
// top) and OPP, and a best-of-three round.
type leagueFixture struct {
	*fixture
	opp      int64
	stage    int64
	gen, own []int64 // GEN's and OPP's players by lane
}

func newLeagueFixture(t *testing.T) *leagueFixture {
	f := &leagueFixture{fixture: newFixture(t)}
	f.opp = f.insert(`INSERT INTO teams (season_id, tag, name, color) SELECT season_id, 'OPP', 'Opponents', '#3060c0' FROM teams WHERE id = ?`, f.team)
	f.stage = f.insert(`INSERT INTO stages (season_id, kind, number, best_of, starts_on)
		SELECT season_id, 'round', 1, 3, '2026-12-07' FROM teams WHERE id = ?`, f.team)
	for _, l := range lanes {
		puuid := ""
		if l.position == "top" {
			puuid = "gtop"
		}
		f.gen = append(f.gen, f.player("G"+string(l.position), puuid, string(l.position)))
		id := f.insert(`INSERT INTO players (nickname) VALUES (?)`, "O"+string(l.position))
		f.insert(`INSERT INTO roster_entries (team_id, player_id, position) VALUES (?, ?, ?)`, f.opp, id, l.position)
		f.own = append(f.own, id)
	}
	return f
}

// series adds GEN vs OPP with a played result.
func (f *leagueFixture) series(scoreA, scoreB int) int64 {
	return f.insert(`INSERT INTO series (stage_id, team_a_id, team_b_id, score_a, score_b) VALUES (?, ?, ?, ?, ?)`,
		f.stage, f.team, f.opp, scoreA, scoreB)
}

// typed saves game number of the series as a scoreboard: every player 3/3/6,
// 210 CS, 12000 gold, 20000 damage and 25 vision in 30 minutes.
func (f *leagueFixture) typed(series int64, number int, winner int64) {
	f.t.Helper()
	var lines []league.GameLine
	for i, l := range lanes {
		for side, id := range []int64{f.gen[i], f.own[i]} {
			team := []int64{f.team, f.opp}[side]
			lines = append(lines, league.GameLine{PlayerID: id, TeamID: team, Position: l.position, ChampionID: 1 + i + 5*side,
				Kills: 3, Deaths: 3, Assists: 6, CS: 210, Gold: 12000, Damage: 20000, VisionScore: 25})
		}
	}
	if _, err := league.SaveScoreboard(f.t.Context(), f.db, series, number,
		league.Scoreboard{BlueTeamID: f.team, WinnerTeamID: winner, Duration: 1800, Lines: lines}, time.Now()); err != nil {
		f.t.Fatal(err)
	}
}

func TestBuildChampionship(t *testing.T) {
	f := newLeagueFixture(t)
	s1 := f.series(2, 1)
	f.typed(s1, 1, f.team)
	f.typed(s1, 2, f.opp)
	f.typed(s1, 3, f.team)
	// A correction to a walkover leaves its game, ignored.
	s2 := f.series(2, 1)
	f.typed(s2, 1, f.team)
	f.exec(`UPDATE series SET score_b = 0, walkover = 1 WHERE id = ?`, s2)
	// A correction to fewer games leaves the third, ignored.
	s3 := f.series(2, 1)
	f.typed(s3, 1, f.team)
	f.typed(s3, 2, f.team)
	f.typed(s3, 3, f.opp)
	f.exec(`UPDATE series SET score_b = 0 WHERE id = ?`, s3)

	mid := f.card(f.gen[2]) // no Riot account
	if mid.Status != StatusNoRiotAccount || mid.Axes.Ranked != nil || mid.Axes.League == nil {
		t.Fatalf("card = %+v", mid)
	}
	o := mid.Overall
	if o.Status != OverallFewPeers || o.Value != nil || deref(o.Position) != "mid" || o.Games != 5 || o.Peers != 2 {
		t.Errorf("overall = %+v", o)
	}
	l := mid.Axes.League
	if l.Games != 5 || deref(l.Position) != "mid" {
		t.Errorf("league series over %d games at %v", l.Games, deref(l.Position))
	}
	for _, a := range []Axis{EarlyGame, Precision, Evasion} {
		if l.Values[a] != nil || l.Missing[a] != MissingNoData {
			t.Errorf("%s = %+v, missing %q", a, l.Values[a], l.Missing[a])
		}
	}
	d := l.Values[Damage]
	if d == nil || !d.Small || d.Games != 5 || len(d.Metrics) != 2 || d.Metrics[0].Agg != AggMean ||
		d.Metrics[0].Value != round(20000.0/30, 2) || d.Metrics[1].Value != 20 {
		t.Errorf("damage = %+v", d)
	}
	if s := l.Values[Survival]; s == nil || len(s.Metrics) != 1 || s.Metrics[0].Key != "deathsPerMin" {
		t.Errorf("survival on typed games = %+v", s)
	}

	// An attached Riot game reads its card_games row: early game known
	// there, though in too few games to show.
	f.storeMatch("BR1_9", 0, func() []byte {
		p := baseParticipant("gtop")
		p["teamPosition"] = "TOP"
		return matchJSON(t, p)
	}())
	f.insert(`INSERT INTO player_matches (puuid, match_id, queue_id) VALUES ('gtop', 'BR1_9', 0)`)
	f.exec(`UPDATE series_games SET match_id = 'BR1_9' WHERE series_id = ? AND number = 1`, s1)
	f.exec(`UPDATE series_game_players SET puuid = 'gtop'
		WHERE player_id = ? AND game_id = (SELECT id FROM series_games WHERE match_id = 'BR1_9')`, f.gen[0])
	top := f.card(f.gen[0])
	if top.Axes.League == nil || top.Axes.League.Missing[EarlyGame] != MissingNotEnoughGames ||
		top.Axes.League.Values[Survival] == nil || len(top.Axes.League.Values[Survival].Metrics) != 2 {
		t.Errorf("top's league series = %+v", top.Axes.League)
	}
	if top.Axes.Ranked == nil || top.Axes.Ranked.Games != 0 {
		t.Errorf("a championship game in the ranked series: %+v", top.Axes.Ranked)
	}

	// The list shows the card's Nota.
	players, err := league.LoadSeasonPlayers(t.Context(), f.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	fronts, err := Fronts(t.Context(), f.db, players)
	if err != nil {
		t.Fatal(err)
	}
	if got := fronts[f.gen[2]].Overall; !reflect.DeepEqual(got, mid.Overall) {
		t.Errorf("front overall %+v, card %+v", got, mid.Overall)
	}
}

// A season deleted with its games (seed -replace) takes them along.
func TestDeleteSeasonWithGames(t *testing.T) {
	f := newLeagueFixture(t)
	s := f.series(2, 0)
	f.typed(s, 1, f.team)
	f.exec(`DELETE FROM seasons`)
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM series_game_players`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d lines left, err %v", n, err)
	}
}

func (f *fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.ExecContext(f.t.Context(), query, args...); err != nil {
		f.t.Fatal(err)
	}
}
