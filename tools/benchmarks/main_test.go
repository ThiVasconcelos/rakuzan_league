package main

import (
	"database/sql"
	"math"
	"slices"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

func TestQuantile(t *testing.T) {
	five := []float64{1, 2, 3, 4, 5}
	for _, tt := range []struct {
		sorted []float64
		q      float64
		want   float64
	}{
		{five, 0, 1},
		{five, .1, 1.4}, // h = 0.4: linear between the first two
		{five, .5, 3},
		{five, .99, 4.96},
		{five, 1, 5},
		{[]float64{7}, .5, 7},
	} {
		if got := quantile(tt.sorted, tt.q); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("quantile(%v, %v) = %v, want %v", tt.sorted, tt.q, got, tt.want)
		}
	}
}

func TestRho(t *testing.T) {
	pb := &cards.PositionBenchmark{P01: 0, P99: 10}
	for _, tt := range []struct {
		name      string
		byAccount map[string][]float64
		want      float64
	}{
		{"players differ, games do not: 1", map[string][]float64{"a": {1, 1, 1}, "b": {3, 3, 3}}, 1},
		{"games differ, players do not: 0", map[string][]float64{"a": {1, 3}, "b": {1, 3}}, 0},
		// Within 2, between (16 − 2) / 2 = 7: √(7 / 9).
		{"both", map[string][]float64{"a": {0, 2}, "b": {4, 6}}, math.Sqrt(7.0 / 9)},
		{"winsorized first", map[string][]float64{"a": {0, 2}, "b": {4, 6, 50, 50}}, rho(map[string][]float64{"a": {0, 2}, "b": {4, 6, 10, 10}}, pb)},
		{"one-game accounts left out", map[string][]float64{"a": {0, 2}, "b": {4, 6}, "c": {9}}, math.Sqrt(7.0 / 9)},
		{"one account: 0", map[string][]float64{"a": {0, 2}, "c": {9}}, 0},
	} {
		if got := rho(tt.byAccount, pb); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: rho = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestShrinkK(t *testing.T) {
	for _, tt := range []struct{ rho, want float64 }{
		{0, 8},
		{0.2, 8}, // 24, clamped
		{0.4, 5.25},
		{0.5, 3},
		{0.6, 2}, // 1.78, clamped
		{1, 2},
	} {
		if got := shrinkK(tt.rho); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("shrinkK(%v) = %v, want %v", tt.rho, got, tt.want)
		}
	}
}

func TestLeagueScale(t *testing.T) {
	pb := &cards.PositionBenchmark{P10: 0.2, P50: 0.5, Mean: 0.55, P90: 0.9, SD: 0.25}
	median := cards.Metric{Agg: cards.AggMedian}
	tests := []struct {
		name  string
		m     cards.Metric
		rho   float64
		fixed *cards.Scale
		old   *cards.Scale
		want  cards.Scale
	}{
		// typical + max(2·ρ·sd, 0.3·(p90 − p10)) = 0.5 + max(0.25, 0.21).
		{"derived from the spread between players", median, 0.5, nil, nil, cards.Scale{Floor: 0.2, Typical: 0.5, Excellence: 0.75}},
		{"derived from the range when ρ is small", median, 0.1, nil, nil, cards.Scale{Floor: 0.2, Typical: 0.5, Excellence: 0.71}},
		{"a mean-aggregated metric: typical is the mean", cards.Metric{Agg: cards.AggMean}, 0.5, nil, nil,
			cards.Scale{Floor: 0.2, Typical: 0.55, Excellence: 0.8}},
		{"lower is better: floor at p90, excellence below typical", cards.Metric{Agg: cards.AggMedian, LowerIsBetter: true}, 0.5, nil, nil,
			cards.Scale{Floor: 0.9, Typical: 0.5, Excellence: 0.25}},
		{"a curated excellence wins", median, 0.5, &cards.Scale{Excellence: 1.2}, nil, cards.Scale{Floor: 0.2, Typical: 0.5, Excellence: 1.2}},
		// Band 3% of |0.745 − 0.502|: moves of 0.001 to 0.005 keep the old knots.
		{"under the dead band: the old knots", median, 0.5, nil, &cards.Scale{Floor: 0.201, Typical: 0.502, Excellence: 0.745},
			cards.Scale{Floor: 0.201, Typical: 0.502, Excellence: 0.745}},
		{"past the dead band: the new knots", median, 0.5, nil, &cards.Scale{Floor: 0.3, Typical: 0.45, Excellence: 0.7},
			cards.Scale{Floor: 0.2, Typical: 0.5, Excellence: 0.75}},
		{"a curated excellence ignores the dead band", median, 0.5, &cards.Scale{Excellence: 0.746}, &cards.Scale{Floor: 0.2, Typical: 0.5, Excellence: 0.745},
			cards.Scale{Floor: 0.2, Typical: 0.5, Excellence: 0.746}},
	}
	for _, tt := range tests {
		got := leagueScale(tt.m, pb, tt.rho, tt.fixed, tt.old)
		if math.Abs(got.Floor-tt.want.Floor) > 1e-9 || math.Abs(got.Typical-tt.want.Typical) > 1e-9 ||
			math.Abs(got.Excellence-tt.want.Excellence) > 1e-9 {
			t.Errorf("%s: %+v, want %+v", tt.name, *got, tt.want)
		}
	}
}

// row is one reference game of minutes, metric column at v; nil v unknown.
func row(t *testing.T, puuid string, minutes float64, column string, v *float64) cards.Row {
	t.Helper()
	r := cards.Row{PUUID: puuid, Position: "mid", Minutes: minutes, Values: make([]sql.NullFloat64, len(cards.Metrics))}
	i := index(column)
	if i < 0 {
		t.Fatalf("no metric %s", column)
	}
	if v != nil {
		r.Values[i] = sql.NullFloat64{Float64: *v, Valid: true}
	}
	return r
}

func index(column string) int {
	return slices.IndexFunc(cards.Metrics, func(m cards.Metric) bool { return m.Column == column })
}

func TestLengthCurve(t *testing.T) {
	var rows []cards.Row
	add := func(n int, minutes, cs float64) {
		for range n {
			rows = append(rows, row(t, "a", minutes, "cs_per_min", &cs))
		}
	}
	add(minBucketRows, 17, 6) // 15–20 minutes: median 6
	// 20–25: 6.5 and 7.5 in equal parts, median 7.
	add(minBucketRows/2, 24, 6.5)
	add(minBucketRows/2, 21, 7.5)
	add(minBucketRows-1, 33, 9) // 30–35: one row short, no point
	add(minBucketRows, 41.9, 7) // 40–45
	// An unknown value is left out.
	rows = append(rows, row(t, "a", 18, "cs_per_min", nil))
	got := lengthCurve(rows, index("cs_per_min"), 28)
	want := [][2]float64{{17.5, 6}, {22.5, 7}, {42.5, 7}}
	if got.TypicalMinutes != 28 || !slices.Equal(got.Points, want) {
		t.Errorf("curve %+v, want points %v", got, want)
	}
	// A curve with no bucket of enough rows fails the file's check.
	if c := lengthCurve(rows[:10], index("cs_per_min"), 28); len(c.Points) != 0 {
		t.Errorf("10 rows: %+v", c)
	}
}

func TestMedianMinutes(t *testing.T) {
	byPosition := map[league.Position][]cards.Row{
		"top": {{Minutes: 20}, {Minutes: 40}},
		"mid": {{Minutes: 25}, {Minutes: 30}, {Minutes: 35}},
	}
	if got := medianMinutes(byPosition); got != 30 {
		t.Errorf("median minutes %v, want 30", got)
	}
}

// Precision's reference holds the games with a hit only; any other metric
// keeps its zeros.
func TestKnownCounts(t *testing.T) {
	zero, two := 0.0, 2.0
	for _, tt := range []struct {
		column string
		want   []float64
	}{
		{"skillshots_hit_per_min", []float64{2}},
		{"skillshots_dodged_per_min", []float64{0, 2}},
	} {
		rows := []cards.Row{row(t, "a", 30, tt.column, &zero), row(t, "a", 30, tt.column, &two), row(t, "b", 30, tt.column, nil)}
		values, byAccount := known(rows, index(tt.column))
		if !slices.Equal(values, tt.want) || len(byAccount["a"]) != len(tt.want) || len(byAccount["b"]) != 0 {
			t.Errorf("%s: %v, %v; want %v", tt.column, values, byAccount, tt.want)
		}
	}
}

func TestStandardScale(t *testing.T) {
	given := &cards.Scale{Floor: 1, Typical: 2, Excellence: 3}
	for _, tt := range []struct {
		name  string
		fixed *cards.Scale
		want  *cards.Scale // nil: refused
	}{
		{"floor, typical and excellence as given", given, given},
		{"knots alone, read off the line", &cards.Scale{Knots: [][2]float64{{4, 1}, {5, 30}, {6, 60}, {8, 99}}},
			&cards.Scale{Floor: 5, Typical: 6, Excellence: 8, Knots: [][2]float64{{4, 1}}}},
		{"knots not reaching 99", &cards.Scale{Knots: [][2]float64{{4, 1}, {5, 30}, {6, 60}}}, nil},
		{"none", nil, nil},
	} {
		got, err := standardScale(tt.fixed)
		switch {
		case tt.want == nil && err == nil:
			t.Errorf("%s: %+v, want refused", tt.name, got)
		case tt.want != nil && (err != nil || got.Floor != tt.want.Floor || got.Typical != tt.want.Typical ||
			got.Excellence != tt.want.Excellence || !slices.Equal(got.Knots, tt.want.Knots)):
			t.Errorf("%s: %+v, %v; want %+v", tt.name, got, err, tt.want)
		}
	}
}

func TestSig4(t *testing.T) {
	for _, tt := range []struct{ in, want float64 }{
		{1234.567, 1235},
		{4.2342, 4.234},
		{-7.60249, -7.602},
		{0.000123456, 0.0001235},
		{99999, 100000},
		{0, 0},
	} {
		if got := sig4(tt.in); got != tt.want {
			t.Errorf("sig4(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
