package cards

import "testing"

// A player's number for the odds: the championship Nota first, else the
// radar's mean, else nothing; never an admin's grade.
func TestStrengthOf(t *testing.T) {
	grade, a, b := 72, 60, 80
	if v, ok := strengthOf(Front{Overall: Overall{Value: &grade, Status: OverallOK}}); !ok || v != 72 {
		t.Errorf("championship Nota: %.0f %v", v, ok)
	}
	if v, ok := strengthOf(Front{Overall: Overall{Value: &grade, Status: OverallProvisional}}); !ok || v != 72 {
		t.Errorf("provisional championship Nota: %.0f %v", v, ok)
	}
	// An admin's grade never counts: the ranked radar answers instead.
	if v, ok := strengthOf(Front{Overall: Overall{Value: &grade, Status: OverallAdmin}, Radar: &FrontRadar{Scores: []*int{&a, &b}}}); !ok || v != 70 {
		t.Errorf("admin grade: %.0f %v, want the radar's 70", v, ok)
	}
	if v, ok := strengthOf(Front{Radar: &FrontRadar{Scores: []*int{&a, nil, &b}}}); !ok || v != 70 {
		t.Errorf("ranked radar: %.0f %v, want 70", v, ok)
	}
	if _, ok := strengthOf(Front{Radar: &FrontRadar{Scores: []*int{nil, nil}}}); ok {
		t.Errorf("no scores should give no number")
	}
	if _, ok := strengthOf(Front{}); ok {
		t.Errorf("nothing should give no number")
	}
}

// A team's strength is the median of its numbers, each held to the
// floor and ceiling: an admin's 0 or 99 moves it no further than 50/85.
func TestMedianClamped(t *testing.T) {
	clamp := func(vs ...float64) []float64 {
		out := make([]float64, len(vs))
		for i, v := range vs {
			out[i] = min(max(v, StrengthFloor), StrengthCeiling)
		}
		return out
	}
	for _, tc := range []struct {
		in   []float64
		want float64
	}{
		{clamp(60, 62, 64), 62},
		{clamp(60, 62, 64, 99), 63},
		{clamp(0, 60, 62, 64, 99), 62},
		{clamp(0, 0, 0), 50},
		{clamp(99, 99, 99), 85},
	} {
		if got := median(tc.in); got != tc.want {
			t.Errorf("median(%v) = %.1f, want %.1f", tc.in, got, tc.want)
		}
	}
}
