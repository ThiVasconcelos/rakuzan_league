package riot

import "testing"

func TestParseRiotID(t *testing.T) {
	tests := []struct {
		id            string
		gameName, tag string // empty: rejected
	}{
		{"pitbull#cat", "pitbull", "cat"},
		{"João Bigode#GAREN", "João Bigode", "GAREN"},
		{"joão bigode#garen", "joão bigode", "garen"},
		{"Gio Sahip#BR1", "Gio Sahip", "BR1"},
		{"Pikachu Dormindo#1234", "Pikachu Dormindo", "1234"},
		{" amo coral # Satin ", "amo coral", "Satin"},
		{"ナルト#JP1", "ナルト", "JP1"},
		{"", "", ""},
		{"pitbull", "", ""},
		{"pitbull#", "", ""},
		{"#cat", "", ""},
		{"#", "", ""},
		{"a#b#c", "", ""},
		{"pitbull#cat#br", "", ""},
		{"ab#cat", "", ""},                // game name under 3
		{"seventeen chars x#cat", "", ""}, // game name over 16
		{"pitbull#ab", "", ""},            // tag line under 3
		{"pitbull#abcdef", "", ""},        // tag line over 5
		{"   #cat", "", ""},               // blank game name
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			gameName, tag, ok := ParseRiotID(tt.id)
			if want := tt.gameName != ""; ok != want || gameName != tt.gameName || tag != tt.tag {
				t.Errorf("ParseRiotID(%q) = %q, %q, %v; want %q, %q, %v", tt.id, gameName, tag, ok, tt.gameName, tt.tag, want)
			}
		})
	}
}
