package league_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

const seedPath = "../../seed/season-2026-27.json"

func TestSeedValidation(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*league.SeedFile)
		wantErr string
	}{
		{"real seed is valid", func(*league.SeedFile) {}, ""},
		{"stage not on a Monday", func(s *league.SeedFile) { s.Stages[0].StartsOn = "2026-12-08" }, "not a Monday"},
		{"team plays twice in a round", func(s *league.SeedFile) { s.Stages[0].Pairings[1][0] = "JDG" }, "plays twice"},
		{"pair missing from the round robin", func(s *league.SeedFile) { s.Stages[4].Pairings = s.Stages[4].Pairings[:2] }, "paired 0 times"},
		{"unreadable team color", func(s *league.SeedFile) { s.Teams[0].Color = "#777777" }, "contrast"},
		{"unknown position", func(s *league.SeedFile) { s.Teams[0].Roster[0].Position = "adc" }, "unknown position"},
		{"overlapping weeks", func(s *league.SeedFile) { s.Stages[1].StartsOn = s.Stages[0].StartsOn }, "overlaps"},
		{"missing final", func(s *league.SeedFile) { s.Stages = s.Stages[:len(s.Stages)-1] }, "one semifinal and one final"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seed, err := league.ReadSeedFile(seedPath)
			if err != nil {
				t.Fatal(err)
			}
			tt.mutate(&seed)
			err = seed.Validate()
			switch {
			case tt.wantErr == "" && err != nil:
				t.Errorf("Validate() = %v, want nil", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Errorf("Validate() = %v, want error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestSeedRiotID(t *testing.T) {
	seed, err := league.ReadSeedFile(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		riotID string
		ok     bool
	}{
		{"", true}, // optional
		{"pitbull#cat", true},
		{"João Bigode#GAREN", true},
		{"joão bigode#garen", true},
		{"Gio Sahip#BR1", true},
		{"Pikachu Dormindo#1234", true},
		{"abc#BR1", true},              // shortest name
		{"abcdefghijklmnop#BR1", true}, // longest name, 16
		{"pitbull#abcde", true},        // longest tag, 5
		{"sato", false},
		{"sato#", false},
		{"#TAG", false},
		{"#", false},
		{"a#b#c", false},
		{"pitbull#cat#br", false},
		{"ab#BR1", false},                // name under 3
		{"abcdefghijklmnopq#BR1", false}, // name over 16
		{"pitbull#br", false},            // tag under 3
		{"pitbull#abcdef", false},        // tag over 5
	}
	for _, tt := range tests {
		t.Run(tt.riotID, func(t *testing.T) {
			seed.Teams[0].Roster[0].RiotID = tt.riotID
			err := seed.Validate()
			switch {
			case tt.ok && err != nil:
				t.Errorf("Validate() = %v, want nil", err)
			case !tt.ok && (err == nil || !strings.Contains(err.Error(), "want Name#TAG")):
				t.Errorf("Validate() = %v, want error containing %q", err, "want Name#TAG")
			}
		})
	}
}

func TestSeedApplyAndLoad(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	seed, err := league.ReadSeedFile(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(ctx, conn, false); err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(ctx, conn, false); !errors.Is(err, league.ErrSeasonExists) {
		t.Fatalf("second Apply() = %v, want ErrSeasonExists", err)
	}
	if err := seed.Apply(ctx, conn, true); err != nil {
		t.Fatalf("Apply(replace) = %v", err)
	}

	season, err := league.LoadCurrentSeason(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	if len(season.Teams) != 6 || len(season.Stages) != 7 || len(season.Breaks) != 1 {
		t.Fatalf("loaded %d teams, %d stages, %d breaks; want 6, 7, 1",
			len(season.Teams), len(season.Stages), len(season.Breaks))
	}
	if closed, total := league.RegularSeasonProgress(season.Stages); closed != 0 || total != 15 {
		t.Errorf("progress = %d/%d, want 0/15", closed, total)
	}
	mdp := season.Teams[5]
	if len(mdp.Roster) != 5 || mdp.Roster[0].Nickname != "Kyppe" || mdp.Roster[0].Position != "top" {
		t.Errorf("MDP roster not ordered by position: %+v", mdp.Roster)
	}
	final := season.Stages[6]
	if final.Kind != league.StageFinal || len(final.Series) != 1 || final.Series[0].TeamA != 0 {
		t.Errorf("final stage = %+v, want one undecided series", final)
	}
}

func TestSeedAfterLink(t *testing.T) {
	ctx := t.Context()
	conn, err := db.Open(ctx, filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	seed, err := league.ReadSeedFile(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(ctx, conn, false); err != nil {
		t.Fatal(err)
	}
	// What ingest stores on link: the PUUID and the canonical Riot ID.
	for _, l := range []struct{ nickname, puuid, gameName, tagLine string }{
		{"Bigode", "p-bigode", "João Bigode", "GAREN"},
		{"Pitbull", "p-pitbull", "pitbull", "cat"},
		{"Gala", "p-gala", "gala", "zone"},
	} {
		if _, err := conn.ExecContext(ctx,
			`UPDATE players SET puuid = ?, riot_game_name = ?, riot_tag_line = ? WHERE nickname = ?`,
			l.puuid, l.gameName, l.tagLine, l.nickname); err != nil {
			t.Fatal(err)
		}
	}

	setRiotID(t, &seed, "Bigode", "JOÃO BIGODE#garen") // the same Riot ID
	setRiotID(t, &seed, "Pitbull", "otheraccount#BR1") // another account
	setRiotID(t, &seed, "Gala", "")                    // left out of the seed
	if err := seed.Apply(ctx, conn, true); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		nickname, puuid, riotID string
	}{
		{"Bigode", "p-bigode", "João Bigode#GAREN"}, // link and canonical spelling kept
		{"Pitbull", "", "otheraccount#BR1"},         // unlinked: ingest resolves it again
		{"Gala", "p-gala", "gala#zone"},
		{"Jovi", "", "jovi#peep"},
	}
	for _, tt := range tests {
		t.Run(tt.nickname, func(t *testing.T) {
			var puuid, riotID string
			if err := conn.QueryRowContext(ctx,
				`SELECT COALESCE(puuid, ''), riot_game_name || '#' || riot_tag_line FROM players WHERE nickname = ?`,
				tt.nickname).Scan(&puuid, &riotID); err != nil {
				t.Fatal(err)
			}
			if puuid != tt.puuid || riotID != tt.riotID {
				t.Errorf("got %q %q, want %q %q", puuid, riotID, tt.puuid, tt.riotID)
			}
		})
	}
}

// setRiotID sets the Riot ID of a player of the seed.
func setRiotID(t *testing.T, seed *league.SeedFile, nickname, riotID string) {
	t.Helper()
	for i := range seed.Teams {
		for j := range seed.Teams[i].Roster {
			if seed.Teams[i].Roster[j].Nickname == nickname {
				seed.Teams[i].Roster[j].RiotID = riotID
				return
			}
		}
	}
	t.Fatalf("no player %s in the seed", nickname)
}
