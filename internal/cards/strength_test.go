package cards

import "testing"

// A player's number for the odds: the overall first, else the ranked
// radar's mean, else nothing.
func TestStrengthOf(t *testing.T) {
	grade, a, b := 72, 60, 80
	if v, ok := strengthOf(Front{Overall: Overall{Value: &grade}}); !ok || v != 72 {
		t.Errorf("overall: %.0f %v", v, ok)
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
