package cards

import (
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// testBench is a benchmarks file where every scored metric has the same
// scale at every position: floor 10, typical 20, excellence 40 (40, 20, 10
// when lower is better), k 4, and a reference [p01, p99] of [0, 100].
func testBench() *Benchmarks {
	b := &Benchmarks{Version: "test", Metrics: map[string]*MetricBenchmark{}}
	for _, m := range Metrics {
		if m.Axis == "" {
			continue
		}
		mb := &MetricBenchmark{K: 4, Positions: map[league.Position]*PositionBenchmark{}}
		for _, l := range lanes {
			if !m.ScoredAt(l.position) {
				continue
			}
			s := &Scale{Floor: 10, Typical: 20, Excellence: 40}
			if m.LowerIsBetter {
				s = &Scale{Floor: 40, Typical: 20, Excellence: 10}
			}
			mb.Positions[l.position] = &PositionBenchmark{N: 1000, P01: 0, P10: 10, P50: 20, Mean: 20, P90: 30, P99: 100, Scale: s}
		}
		b.Metrics[m.Column] = mb
	}
	return b
}

// useBench makes the cards read b instead of the embedded file.
func useBench(t *testing.T, b *Benchmarks) {
	t.Helper()
	saved := Bench
	Bench = func() *Benchmarks { return b }
	t.Cleanup(func() { Bench = saved })
}

func TestScaleScore(t *testing.T) {
	cs := &Scale{Floor: 5.5, Typical: 7.1, Excellence: 11, Knots: [][2]float64{{10, 95}, {10.5, 97}}}
	deaths := &Scale{Floor: 0.36, Typical: 0.21, Excellence: 0.13}
	zeroLow := &Scale{Floor: 0, Typical: 0, Excellence: 0.15}
	tests := []struct {
		name          string
		scale         *Scale
		lowerIsBetter bool
		x             float64
		want          float64
	}{
		{"floor", cs, false, 5.5, 30},
		{"typical", cs, false, 7.1, 60},
		{"between typical and the first knot", cs, false, 8.3, 60 + 1.2*35/2.9},
		{"10 CS/min, the excellence standard", cs, false, 10, 95},
		{"between knots", cs, false, 10.25, 96},
		{"10.5 CS/min", cs, false, 10.5, 97},
		{"11 CS/min: 99", cs, false, 11, 99},
		{"above excellence clamps", cs, false, 13, 99},
		{"below floor: the lower slope goes on", cs, false, 4.7, 15},
		{"far below floor clamps at 1", cs, false, 0, 1},
		{"lower is better: typical", deaths, true, 0.21, 60},
		{"lower is better: better than typical", deaths, true, 0.17, 60 + 0.04*39/0.08},
		{"lower is better: excellence", deaths, true, 0.10, 99},
		{"lower is better: floor", deaths, true, 0.36, 30},
		{"lower is better: far worse clamps at 1", deaths, true, 0.9, 1},
		{"floor equals typical: below is 30", zeroLow, false, -0.1, 30},
		{"floor equals typical: at it is 60", zeroLow, false, 0, 60},
		{"floor equals typical: above", zeroLow, false, 0.075, 79.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.scale.score(tt.x, tt.lowerIsBetter); math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("score(%v) = %v, want %v", tt.x, got, tt.want)
			}
		})
	}
}

func TestRoundScore(t *testing.T) {
	for _, tt := range []struct {
		in   float64
		want int
	}{{0.2, 1}, {1, 1}, {59.5, 60}, {74.48, 74}, {98.6, 99}, {99, 99}, {120, 99}} {
		if got := roundScore(tt.in); got != tt.want {
			t.Errorf("roundScore(%v) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestShrink(t *testing.T) {
	tests := []struct {
		name  string
		x     float64
		n     int
		agg   Agg
		want  float64
		prior float64
	}{
		{"no game: the prior", 100, 0, AggMean, 60, 60},
		{"mean, n = k: halfway", 100, 4, AggMean, 80, 60},
		{"median weighs less than a mean", 100, 4, AggMedian, 60 + 40*4/(4+4*1.57), 60},
		{"one great game stays near the prior", 100, 1, AggMean, 68, 60},
		{"many games: mostly the player's own", 100, 400, AggMean, 60 + 40*400.0/404, 60},
		{"below the prior pulls up", 20, 4, AggMean, 40, 60},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shrink(tt.x, tt.prior, tt.n, 4, tt.agg); math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("shrink = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMedian(t *testing.T) {
	for _, tt := range []struct {
		xs   []float64
		want float64
	}{{[]float64{3}, 3}, {[]float64{5, 1, 3}, 3}, {[]float64{4, 1, 3, 2}, 2.5}, {[]float64{20, 20, 100, 100, 20}, 20}} {
		if got := median(tt.xs); got != tt.want {
			t.Errorf("median(%v) = %v, want %v", tt.xs, got, tt.want)
		}
	}
}

// The embedded file passes its checks, and its standard knots are the
// hand-set anchors.
func TestEmbeddedBenchmarks(t *testing.T) {
	b, err := ParseBenchmarks(benchmarksJSON)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../tools/benchmarks/anchors.json")
	if err != nil {
		t.Fatal(err)
	}
	var anchors struct {
		Metrics map[string]struct {
			Kind      AxisKind                  `json:"kind"`
			Positions map[league.Position]Scale `json:"positions"`
		} `json:"metrics"`
	}
	if err := json.Unmarshal(data, &anchors); err != nil {
		t.Fatal(err)
	}
	for _, m := range Metrics {
		if m.Axis == "" {
			continue
		}
		a := anchors.Metrics[m.Column]
		if a.Kind != m.Axis.Kind() {
			t.Errorf("%s: anchors kind %q, the Go rule %q", m.Column, a.Kind, m.Axis.Kind())
		}
		for _, l := range lanes {
			pb := b.position(m, l.position)
			if (pb != nil) != m.ScoredAt(l.position) {
				t.Errorf("%s %s: scale %v, scored %v", m.Column, l.position, pb != nil, m.ScoredAt(l.position))
				continue
			}
			want, ok := a.Positions[l.position]
			switch {
			case pb == nil:
			case m.Axis.Kind() == KindStandard:
				if s := *pb.Scale; s.Floor != want.Floor || s.Typical != want.Typical || s.Excellence != want.Excellence ||
					len(s.Knots) != len(want.Knots) {
					t.Errorf("%s %s: %+v, anchors %+v", m.Column, l.position, s, want)
				}
			case ok && pb.Excellence != want.Excellence:
				t.Errorf("%s %s: excellence %v, anchors %v", m.Column, l.position, pb.Excellence, want.Excellence)
			}
		}
	}
	// The user's CS/min anchors, at every farming position.
	for _, p := range []league.Position{"top", "jungle", "mid", "bot"} {
		s := b.Metrics["cs_per_min"].Positions[p].Scale
		for _, tt := range []struct{ x, want float64 }{{10, 95}, {10.5, 97}, {11, 99}, {10.75, 98}} {
			if got := roundScore(s.score(tt.x, false)); float64(got) != tt.want {
				t.Errorf("%s: %v CS/min scores %d, want %v", p, tt.x, got, tt.want)
			}
		}
	}
}

func TestCheckRefuses(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(b *Benchmarks)
	}{
		{"no version", func(b *Benchmarks) { b.Version = "" }},
		{"a scored metric missing", func(b *Benchmarks) { delete(b.Metrics, "cs_per_min") }},
		{"a scored position without a scale", func(b *Benchmarks) { b.Metrics["damage_share"].Positions["mid"].Scale = nil }},
		{"k below 2", func(b *Benchmarks) { b.Metrics["vision_per_min"].K = 1 }},
		{"k above 8", func(b *Benchmarks) { b.Metrics["vision_per_min"].K = 9 }},
		{"floor above typical", func(b *Benchmarks) { b.Metrics["damage_per_min"].Positions["top"].Scale.Floor = 25 }},
		{"excellence below typical", func(b *Benchmarks) { b.Metrics["damage_per_min"].Positions["top"].Scale.Excellence = 15 }},
		{"lower is better upside down", func(b *Benchmarks) {
			b.Metrics["deaths_per_min"].Positions["top"].Scale = &Scale{Floor: 10, Typical: 20, Excellence: 40}
		}},
		{"knots out of order", func(b *Benchmarks) {
			b.Metrics["cs_per_min"].Positions["top"].Scale.Knots = [][2]float64{{30, 97}, {25, 95}}
		}},
		{"quantiles out of order", func(b *Benchmarks) { b.Metrics["gold_per_min"].Positions["bot"].P01 = 50 }},
	}
	if err := testBench().Check(); err != nil {
		t.Fatalf("the test file: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := testBench()
			tt.mutate(b)
			if b.Check() == nil {
				t.Error("checked")
			}
		})
	}
}

// rows returns n games at pos, each with the metric values set gives by
// column (fn(i) per game); every other metric unknown.
func rows(n int, pos league.Position, set map[string]func(i int) float64) []Row {
	out := make([]Row, n)
	for i := range out {
		out[i] = Row{Position: pos, Minutes: 30, Values: make([]sql.NullFloat64, len(Metrics))}
		for j, m := range Metrics {
			if f, ok := set[m.Column]; ok {
				out[i].Values[j] = sql.NullFloat64{Float64: f(i), Valid: true}
			}
		}
	}
	return out
}

// every sets every metric to v.
func every(v float64) map[string]func(int) float64 {
	set := map[string]func(int) float64{}
	for _, m := range Metrics {
		set[m.Column] = func(int) float64 { return v }
	}
	return set
}

func with(set map[string]func(int) float64, column string, f func(i int) float64) map[string]func(int) float64 {
	set[column] = f
	return set
}

func TestRankedAxes(t *testing.T) {
	b := testBench()
	tests := []struct {
		name     string
		rows     []Row
		position league.Position
		check    func(t *testing.T, s *AxisSeries)
	}{
		{"typical everywhere scores 60, small below 30 games", rows(20, "mid", every(20)), "mid", func(t *testing.T, s *AxisSeries) {
			for _, a := range Axes {
				v := s.Values[a]
				if v == nil || v.Score != 60 || !v.Small || v.Games != 20 || v.Kind != a.Kind() {
					t.Errorf("%s = %+v", a, v)
				}
			}
			if deref(s.Position) != "mid" || s.Games != 20 || len(s.Missing) != 0 {
				t.Errorf("series = %+v", s)
			}
			// Headline first, real values in their unit, the view's agg.
			f := s.Values[Farming].Metrics
			if len(f) != 2 || f[0].Key != "csPerMin" || f[0].Value != 20 || f[0].Agg != AggMedian ||
				s.Values[Fighting].Metrics[0] != (MetricValue{"killParticipation", 2000, UnitPercent, AggMedian, 60}) ||
				s.Values[Vision].Metrics[1].Agg != AggMean {
				t.Errorf("metrics = %+v / %+v / %+v", f, s.Values[Fighting].Metrics, s.Values[Vision].Metrics)
			}
		}},
		{"30 games are no longer small", rows(30, "mid", every(20)), "mid", func(t *testing.T, s *AxisSeries) {
			if s.Values[Damage].Small {
				t.Error("small at 30 games")
			}
		}},
		{"14 known games: not enough", rows(14, "mid", every(20)), "mid", func(t *testing.T, s *AxisSeries) {
			for _, a := range Axes {
				if s.Values[a] != nil || s.Missing[a] != MissingNotEnoughGames {
					t.Errorf("%s = %+v, missing %q", a, s.Values[a], s.Missing[a])
				}
			}
		}},
		{"excellence shrunk: one number checked", rows(30, "mid", with(every(20), "kill_participation", func(int) float64 { return 40 })), "mid",
			func(t *testing.T, s *AxisSeries) {
				// x̃ = 20 + 20 · 30 / (30 + 1.57 · 4) = 36.54 → 60 + 16.54 · 39 / 20 = 92.3.
				kp := s.Values[Fighting].Metrics[0]
				if kp.Score != 92 || kp.Value != 4000 {
					t.Errorf("kill participation = %+v, want score 92", kp)
				}
				// Weights 2 (KP) and 1 (takedowns at 60): (2 · 92 + 60) / 3.
				if s.Values[Fighting].Score != 81 {
					t.Errorf("fighting = %d, want 81", s.Values[Fighting].Score)
				}
			}},
		{"median ignores outliers, a mean-agg metric does not", rows(19, "mid", with(with(every(20),
			"vision_per_min", func(i int) float64 { return []float64{20, 100}[i%2] }),
			"control_wards_per_min", func(i int) float64 { return []float64{20, 100}[i%2] })), "mid",
			func(t *testing.T, s *AxisSeries) {
				v := s.Values[Vision].Metrics
				if v[0].Key != "visionPerMin" || v[0].Score != 60 || v[0].Value != 20 {
					t.Errorf("median metric = %+v", v[0])
				}
				if v[1].Key != "controlWardsPerMin" || v[1].Score <= 90 || v[1].Agg != AggMean {
					t.Errorf("mean metric = %+v", v[1])
				}
			}},
		{"lower is better", rows(30, "mid", with(every(20), "deaths_per_min", func(int) float64 { return 10 })), "mid",
			func(t *testing.T, s *AxisSeries) {
				if d := s.Values[Survival].Metrics[0]; d.Key != "deathsPerMin" || d.Score <= 60 {
					t.Errorf("deaths = %+v", d)
				}
			}},
		{"precision gate: 35% of games with a hit", rows(20, "mid", with(every(20), "skillshots_hit_per_min",
			func(i int) float64 { return float64(i % 20 / 13 * 5) })), "mid", func(t *testing.T, s *AxisSeries) {
			if s.Values[Precision] != nil || s.Missing[Precision] != MissingFewSkillshots {
				t.Errorf("precision = %+v, missing %q", s.Values[Precision], s.Missing[Precision])
			}
		}},
		{"precision gate: 40% shows", rows(20, "mid", with(every(20), "skillshots_hit_per_min",
			func(i int) float64 { return float64(i / 12 * 5) })), "mid", func(t *testing.T, s *AxisSeries) {
			if s.Values[Precision] == nil {
				t.Errorf("precision missing %q", s.Missing[Precision])
			}
		}},
		{"no such stat in any game", rows(20, "mid", map[string]func(int) float64{"damage_per_min": func(int) float64 { return 20 }}), "mid",
			func(t *testing.T, s *AxisSeries) {
				if s.Values[Damage] == nil || s.Missing[Precision] != MissingNoData {
					t.Errorf("damage %+v, precision missing %q", s.Values[Damage], s.Missing[Precision])
				}
			}},
		{"support: farming is gold alone, no CS at 10", rows(20, "support", every(20)), "support", func(t *testing.T, s *AxisSeries) {
			f, e := s.Values[Farming].Metrics, s.Values[EarlyGame].Metrics
			if len(f) != 1 || f[0].Key != "goldPerMin" || len(e) != 2 || e[0].Key != "maxCsLead" {
				t.Errorf("farming %+v, early game %+v", f, e)
			}
		}},
		{"too few at the card position: the lane with the most", append(rows(5, "top", every(20)), rows(15, "jungle", every(20))...), "top",
			func(t *testing.T, s *AxisSeries) {
				if deref(s.Position) != "jungle" || s.Games != 15 || s.Values[Fighting].Games != 15 {
					t.Errorf("position %v, games %d", deref(s.Position), s.Games)
				}
			}},
		{"no lane with enough: every game, the card position's anchors", append(rows(10, "top", every(20)), rows(10, "jungle", every(20))...), "top",
			func(t *testing.T, s *AxisSeries) {
				if deref(s.Position) != "top" || s.Games != 20 || s.Values[Damage] == nil {
					t.Errorf("position %v, games %d", deref(s.Position), s.Games)
				}
			}},
		{"enough at the card position: only those", append(rows(15, "top", every(20)), rows(40, "mid", every(40))...), "top",
			func(t *testing.T, s *AxisSeries) {
				if deref(s.Position) != "top" || s.Games != 15 || s.Values[Damage].Score != 60 {
					t.Errorf("position %v, games %d, damage %+v", deref(s.Position), s.Games, s.Values[Damage])
				}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := RankedAxes(b, tt.rows, tt.position)
			if len(s.Values) != len(Axes) {
				t.Fatalf("%d axes", len(s.Values))
			}
			tt.check(t, s)
		})
	}
}

// Values marshal every axis, in radar order.
func TestAxisValuesJSON(t *testing.T) {
	v := AxisValues{Damage: &AxisValue{Score: 70, Kind: KindStandard, Games: 3, Metrics: []MetricValue{}}}
	got, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"fighting":null,"damage":{"score":70,"kind":"standard","games":3,"small":false,"metrics":[]},` +
		`"survival":null,"farming":null,"vision":null,"earlyGame":null,"precision":null,"evasion":null}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
