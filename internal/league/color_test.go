package league

import "testing"

func TestTagTextColor(t *testing.T) {
	tests := []struct{ color, want string }{
		{"#e86b8f", pageBackground},
		{"#2e6afe", lightText},
		{"#b8892f", pageBackground},
		{"#8e5bd6", lightText},
		{"#1fa97a", pageBackground},
		{"#e0b400", pageBackground}, // the prototype used white here: 1.96:1
	}
	for _, tt := range tests {
		got, err := TagTextColor(tt.color)
		if err != nil || got != tt.want {
			t.Errorf("TagTextColor(%s) = %s, %v; want %s", tt.color, got, err, tt.want)
		}
	}
}

func TestValidateTeamColor(t *testing.T) {
	tests := []struct {
		color string
		ok    bool
	}{
		{"#e86b8f", true},
		{"#2e6afe", true},
		{"#E0B400", true},
		{"#8e5bd6", true},
		{"#1fa97a", true},
		{"#777777", false}, // best tag text 4.48:1, just under 4.5
		{"#2f6bff", false}, // the prototype's MKOI blue: 4.499:1 with white
		{"#1f1f24", false}, // vanishes against the page
		{"e86b8f", false},  // no #
		{"#e86b8", false},  // too short
		{"#gggggg", false}, // not hex
		{"", false},
	}
	for _, tt := range tests {
		if err := ValidateTeamColor(tt.color); (err == nil) != tt.ok {
			t.Errorf("ValidateTeamColor(%q) = %v, want ok=%v", tt.color, err, tt.ok)
		}
	}
}
