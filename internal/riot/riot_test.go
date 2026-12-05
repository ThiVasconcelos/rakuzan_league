package riot

import (
	"strings"
	"testing"
)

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

func TestIDKey(t *testing.T) {
	tests := []struct {
		a, b string
		same bool
	}{
		{"pitbull#cat", "PITBULL#CAT", true},
		{"joão bigode#garen", "JOÃO BIGODE#GAREN", true},
		{"João Bigode#GAREN", "jOÃO bIGODE#garen", true},
		{"Ação Évora#BR1", "AÇÃO ÉVORA#br1", true},
		{"Ñandú#ÄÖÜ", "ñandú#äöü", true},
		{"ΣΊΣΥΦΟΣ#GR1", "σίσυφος#gr1", true}, // final sigma folds with Σ and σ
		{"ЖУК#RU1", "жук#ru1", true},
		{"Kelvin#K1", "kelvin#k1", true}, // the Kelvin sign folds with K
		{"ナルト#JP1", "ナルト#jp1", true},
		{"joão bigode#garen", "joao bigode#garen", false}, // the accent is part of the name
		{"Ação#BR1", "Acao#BR1", false},
		{"pitbull#cat", "pitbul#cat", false},
		{"joão bigode#garen", "joãobigode#garen", false},
		{"straße#de1", "strasse#de1", false}, // ß has no single-rune fold to ss
		{"amo coral#Satin", "amo coral#Satim", false},
		{"ナルト#JP1", "ナルド#JP1", false},
	}
	for _, tt := range tests {
		t.Run(tt.a+" vs "+tt.b, func(t *testing.T) {
			if same := IDKey(tt.a) == IDKey(tt.b); same != tt.same {
				t.Errorf("IDKey(%q) == IDKey(%q) is %v, want %v", tt.a, tt.b, same, tt.same)
			}
			if fold := strings.EqualFold(tt.a, tt.b); fold != tt.same {
				t.Errorf("strings.EqualFold(%q, %q) = %v: the key no longer matches it", tt.a, tt.b, fold)
			}
		})
	}
}
