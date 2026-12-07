package cards

import (
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// testBench is a benchmarks file where every scored metric has the same
// scale at every position: floor 10, typical 20, excellence 40 (40, 20, 10
// when lower is better), k 4, and a reference [p01, p99] of [0, 100].
// CS/min expects 10 at 20 minutes and 20 at its typical 30: a 30-minute
// game (rows) is unchanged.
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
			if m.Column == "cs_per_min" {
				mb.Positions[l.position].Length = &LengthCurve{TypicalMinutes: 30, Points: [][2]float64{{20, 10}, {30, 20}}}
			}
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
	damage := &Scale{Floor: 485, Typical: 840, Excellence: 1040}
	// Knots on both sides of floor and typical (a farming scale).
	knots := &Scale{Floor: 6, Typical: 7.5, Excellence: 10, Knots: [][2]float64{{3, 1}, {5, 20}, {9, 90}}}
	deaths := &Scale{Floor: 0.36, Typical: 0.21, Excellence: 0.13}
	zeroLow := &Scale{Floor: 0, Typical: 0, Excellence: 0.15}
	tests := []struct {
		name          string
		scale         *Scale
		lowerIsBetter bool
		x             float64
		want          float64
	}{
		{"floor", damage, false, 485, 30},
		{"typical", damage, false, 840, 60},
		{"between typical and excellence", damage, false, 940, 79.5},
		{"excellence: 99", damage, false, 1040, 99},
		{"above excellence clamps", damage, false, 1300, 99},
		{"below floor: the lower slope goes on", damage, false, 485 - 355.0/3, 20},
		{"far below floor clamps at 1", damage, false, 0, 1},
		{"a knot below floor", knots, false, 5, 20},
		{"between that knot and floor", knots, false, 5.5, 25},
		{"the lowest knot", knots, false, 3, 1},
		{"below the lowest knot: 1", knots, false, 2, 1},
		{"between the lowest knots", knots, false, 4, 10.5},
		{"a knot between typical and excellence", knots, false, 9, 90},
		{"between it and excellence", knots, false, 9.5, 94.5},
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
				if want.Excellence == 0 { // knots alone
					fixed, err := ScaleFromKnots(want.Knots)
					if err != nil {
						t.Fatalf("%s %s: %v", m.Column, l.position, err)
					}
					want = *fixed
				}
				if s := *pb.Scale; math.Abs(s.Floor-want.Floor) > 1e-3 || math.Abs(s.Typical-want.Typical) > 1e-3 ||
					s.Excellence != want.Excellence || !slices.Equal(s.Knots, want.Knots) {
					t.Errorf("%s %s: %+v, anchors %+v", m.Column, l.position, s, want)
				}
			case ok && pb.Excellence != want.Excellence:
				t.Errorf("%s %s: excellence %v, anchors %v", m.Column, l.position, pb.Excellence, want.Excellence)
			}
			// Only CS/min scales each game to a typical game length.
			if (pb != nil && pb.Length != nil) != (pb != nil && m.Column == "cs_per_min") {
				t.Errorf("%s %s: length curve %+v", m.Column, l.position, pb.Length)
			}
		}
	}
}

// The user's per-role CS/min table (docs/league_rules.md, Player cards):
// every knot, the bands between them, and the same CS/min reading lower
// at bot than at jungle.
func TestFarmingKnots(t *testing.T) {
	b := Bench()
	tests := []struct {
		pos  league.Position
		cs   float64
		want int
	}{
		{"bot", 2.9, 1}, {"bot", 5.8, 25}, {"bot", 7.2, 50}, {"bot", 8.5, 80}, {"bot", 9.5, 95}, {"bot", 10, 99},
		{"mid", 2.6, 1}, {"mid", 5.2, 25}, {"mid", 6.5, 50}, {"mid", 7.8, 80}, {"mid", 8.8, 95}, {"mid", 9.2, 99},
		{"top", 2.6, 1}, {"top", 5.2, 25}, {"top", 6.5, 50}, {"top", 7.8, 80}, {"top", 8.8, 95}, {"top", 9.2, 99},
		{"jungle", 2.4, 1}, {"jungle", 4.8, 25}, {"jungle", 5.8, 50}, {"jungle", 6.8, 80}, {"jungle", 7.5, 95}, {"jungle", 8.2, 99},
		{"bot", 9, 88},   // "80–94 very good": 8.5–9.4
		{"bot", 6.5, 38}, // "25–49 below average": 5.8–7.1
		{"mid", 7.2, 66}, // "50–79 solid": 6.5–7.7
		{"jungle", 7, 84},
		{"bot", 7, 46},     // a jungler's 84 is a bot's 46
		{"jungle", 12, 99}, // clamps
		{"bot", 1, 1},
		{"mid", 4, 14}, // "1–24 critical": under 5.2
	}
	for _, tt := range tests {
		pb := b.position(Metrics[metricIndex(t, "cs_per_min")], tt.pos)
		if got := roundScore(pb.score(tt.cs, false)); got != tt.want {
			t.Errorf("%s at %v CS/min scores %d, want %d", tt.pos, tt.cs, got, tt.want)
		}
	}
	// Support scores on the mid/top knots (the user, 2026-12-05): shown anyway,
	// low by the role's nature.
	if pb := b.position(Metrics[metricIndex(t, "cs_per_min")], "support"); pb == nil {
		t.Error("support CS/min not scored")
	} else if got := roundScore(pb.score(6.5, false)); got != 50 {
		t.Errorf("support at 6.5 CS/min scores %d, want 50 (the mid knots)", got)
	}
	// The Nota's worked example (docs/riot_data.md): a mid with 4 games at
	// 7.8, 24 mid lines at 7.0 this season, scores 70.
	pb := b.position(Metrics[metricIndex(t, "cs_per_min")], "mid")
	mu := (24*7.0 + priorLines*pb.Typical) / (24 + priorLines)
	if s := roundScore(pb.score(shrink(7.8, mu, 4, b.Metrics["cs_per_min"].K, AggMean), false)); s != 70 {
		t.Errorf("worked example: s = %d, want 70", s)
	}
}

func TestScaleFromKnots(t *testing.T) {
	bot := [][2]float64{{2.9, 1}, {5.8, 25}, {7.2, 50}, {8.5, 80}, {9.5, 95}, {10, 99}}
	tests := []struct {
		name  string
		knots [][2]float64
		want  *Scale // nil: refused
	}{
		// Floor at 30: 5.8 + 5/25 · 1.4; typical at 60: 7.2 + 10/30 · 1.3.
		{"the user's bot knots", bot, &Scale{Floor: 6.08, Typical: 7.2 + 1.3/3, Excellence: 10,
			Knots: [][2]float64{{2.9, 1}, {5.8, 25}, {7.2, 50}, {8.5, 80}, {9.5, 95}}}},
		{"knots at 30 and 60 become floor and typical", [][2]float64{{1, 30}, {2, 60}, {3, 99}}, &Scale{Floor: 1, Typical: 2, Excellence: 3}},
		{"no 99", bot[:5], nil},
		{"starting above 30", bot[2:], nil},
		{"one knot", [][2]float64{{10, 99}}, nil},
		{"none", nil, nil},
	}
	for _, tt := range tests {
		got, err := ScaleFromKnots(tt.knots)
		switch {
		case tt.want == nil && err == nil:
			t.Errorf("%s: %+v, want refused", tt.name, got)
		case tt.want != nil && (err != nil || math.Abs(got.Floor-tt.want.Floor) > 1e-9 ||
			math.Abs(got.Typical-tt.want.Typical) > 1e-9 || got.Excellence != tt.want.Excellence || !slices.Equal(got.Knots, tt.want.Knots)):
			t.Errorf("%s: %+v, %v; want %+v", tt.name, got, err, tt.want)
		}
	}
}

func TestLengthCurve(t *testing.T) {
	// Expected 7 at 17.5 minutes, 6 at 27.5 and 5 at 37.5; typical 27.5.
	c := &LengthCurve{TypicalMinutes: 27.5, Points: [][2]float64{{17.5, 7}, {27.5, 6}, {37.5, 5}}}
	tests := []struct {
		name       string
		curve      *LengthCurve
		x, minutes float64
		want       float64
	}{
		{"a game of typical length is unchanged", c, 8, 27.5, 8},
		{"a short game that reads high scales down", c, 7, 17.5, 6},
		{"a long game that reads low scales up", c, 5, 37.5, 6},
		{"between midpoints: linear", c, 6.5, 22.5, 6},
		{"shorter than the first bucket: its value", c, 7, 12, 6},
		{"longer than the last bucket: its value", c, 5, 50, 6},
		{"no curve: unchanged", nil, 8, 15, 8},
	}
	for _, tt := range tests {
		if got := tt.curve.adjust(tt.x, tt.minutes); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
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
			b.Metrics["cs_per_min"].Positions["top"].Scale.Knots = [][2]float64{{30, 95}, {25, 97}}
		}},
		{"a knot below floor above it", func(b *Benchmarks) {
			b.Metrics["cs_per_min"].Positions["top"].Scale.Knots = [][2]float64{{12, 20}}
		}},
		{"two knots on one score", func(b *Benchmarks) {
			b.Metrics["cs_per_min"].Positions["top"].Scale.Knots = [][2]float64{{25, 95}, {30, 95}}
		}},
		{"a knot above 99", func(b *Benchmarks) {
			b.Metrics["cs_per_min"].Positions["top"].Scale.Knots = [][2]float64{{50, 100}}
		}},
		{"a knot below 1", func(b *Benchmarks) {
			b.Metrics["cs_per_min"].Positions["top"].Scale.Knots = [][2]float64{{1, 0}}
		}},
		{"an empty length curve", func(b *Benchmarks) {
			b.Metrics["cs_per_min"].Positions["top"].Length = &LengthCurve{TypicalMinutes: 28}
		}},
		{"a length curve not rising in minutes", func(b *Benchmarks) {
			b.Metrics["cs_per_min"].Positions["top"].Length = &LengthCurve{TypicalMinutes: 28, Points: [][2]float64{{22.5, 7}, {17.5, 7}}}
		}},
		{"a length curve expecting 0", func(b *Benchmarks) {
			b.Metrics["cs_per_min"].Positions["top"].Length = &LengthCurve{TypicalMinutes: 28, Points: [][2]float64{{17.5, 0}}}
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
			if len(f) != 1 || f[0].Key != "csPerMin" || f[0].Value != 20 || f[0].Agg != AggMedian ||
				s.Values[Gold].Metrics[0].Key != "goldPerMin" ||
				!reflect.DeepEqual(s.Values[Fighting].Metrics[0], MetricValue{"killParticipation", 2000, UnitPercent, AggMedian, 60,
					&Anchors{Floor: 1000, Typical: 2000, Excellence: 4000}}) ||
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
		// Precision leaves out the games without a hit, and counts the rest
		// however few (the user, 2026-12-05).
		{"precision: games without a hit are left out", rows(20, "mid", with(every(20), "skillshots_hit_per_min",
			func(i int) float64 { return float64(i % 4 / 3 * 40) })), "mid", func(t *testing.T, s *AxisSeries) {
			// 5 games at 40, 15 at 0: the median of the 5, x̃ = 20 + 20 · 5 / (5 + 1.57 · 4) = 28.9 → 77.
			p := s.Values[Precision]
			if p == nil || p.Games != 5 || !p.Small || p.Metrics[0].Value != 40 || p.Score != 77 {
				t.Errorf("precision = %+v, missing %q", p, s.Missing[Precision])
			}
		}},
		{"precision: one game with a hit is enough", rows(20, "mid", with(every(20), "skillshots_hit_per_min",
			func(i int) float64 { return float64(i / 19 * 20) })), "mid", func(t *testing.T, s *AxisSeries) {
			if p := s.Values[Precision]; p == nil || p.Games != 1 || p.Score != 60 {
				t.Errorf("precision = %+v, missing %q", p, s.Missing[Precision])
			}
		}},
		{"precision: no game with a hit", rows(20, "mid", with(every(20), "skillshots_hit_per_min", func(int) float64 { return 0 })), "mid",
			func(t *testing.T, s *AxisSeries) {
				if s.Values[Precision] != nil || s.Missing[Precision] != MissingFewSkillshots {
					t.Errorf("precision = %+v, missing %q", s.Values[Precision], s.Missing[Precision])
				}
			}},
		{"precision: too few games in the view, hits or not", rows(14, "mid", every(20)), "mid", func(t *testing.T, s *AxisSeries) {
			if s.Values[Precision] != nil || s.Missing[Precision] != MissingNotEnoughGames {
				t.Errorf("precision = %+v, missing %q", s.Values[Precision], s.Missing[Precision])
			}
		}},
		{"farming scores each game at typical length, shows it as played", func() []Row {
			out := rows(15, "mid", with(every(20), "cs_per_min", func(int) float64 { return 10 }))
			for i := range out {
				out[i].Minutes = 20
			}
			return out
		}(), "mid", func(t *testing.T, s *AxisSeries) {
			// testBench expects 10 CS/min at 20 minutes, 20 at its typical
			// 30: 15 such games at 10 read as 20, typical, so 60.
			if f := s.Values[Farming]; f == nil || f.Score != 60 || f.Metrics[0].Value != 10 {
				t.Errorf("farming = %+v", f)
			}
		}},
		{"no such stat in any game", rows(20, "mid", map[string]func(int) float64{"damage_per_min": func(int) float64 { return 20 }}), "mid",
			func(t *testing.T, s *AxisSeries) {
				if s.Values[Damage] == nil || s.Missing[Precision] != MissingNoData {
					t.Errorf("damage %+v, precision missing %q", s.Values[Damage], s.Missing[Precision])
				}
			}},
		// Support farming is left out at support (the user, 2026-12-07; shown
		// from 2026-12-05 until then); the overall role still scores it.
		{"support: no farming, gold scores, no CS at 10", rows(20, "support", every(20)), "support", func(t *testing.T, s *AxisSeries) {
			f, g, e := s.Values[Farming], s.Values[Gold], s.Values[EarlyGame].Metrics
			if f != nil || s.Missing[Farming] != MissingNotApplicable {
				t.Errorf("farming %+v, missing %q; want none, not_applicable", f, s.Missing[Farming])
			}
			if g == nil || len(g.Metrics) != 1 || g.Metrics[0].Key != "goldPerMin" || len(e) != 2 || e[0].Key != "maxCsLead" {
				t.Errorf("gold %+v, early game %+v", g, e)
			}
		}},
		{"support with too few games: gold waits, farming does not apply", rows(5, "support", every(20)), "support", func(t *testing.T, s *AxisSeries) {
			if s.Missing[Farming] != MissingNotApplicable || s.Missing[Gold] != MissingNotEnoughGames {
				t.Errorf("missing %v", s.Missing)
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
		`"survival":null,"farming":null,"gold":null,"vision":null,"earlyGame":null,"precision":null,"evasion":null}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
