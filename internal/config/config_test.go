package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

func TestLoad(t *testing.T) {
	// 2026-01-01 00:00 in São Paulo (UTC-3, no DST).
	newYear := time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, since, interval string
		wantSince             time.Time
		wantInterval          time.Duration
		wantErr               bool
	}{
		{name: "defaults", wantSince: newYear, wantInterval: 6 * time.Hour},
		{name: "date at São Paulo midnight", since: "2026-03-15",
			wantSince: time.Date(2026, 3, 15, 3, 0, 0, 0, time.UTC), wantInterval: 6 * time.Hour},
		{name: "interval", interval: "90m", wantSince: newYear, wantInterval: 90 * time.Minute},
		{name: "interval 0 turns collection off", interval: "0", wantSince: newYear},
		{name: "date day first", since: "01/01/2026", wantErr: true},
		{name: "date without padding", since: "2026-1-1", wantErr: true},
		{name: "date month 13", since: "2026-13-01", wantErr: true},
		{name: "date with time", since: "2026-01-01T00:00:00Z", wantErr: true},
		{name: "interval without unit", interval: "6", wantErr: true},
		{name: "interval not a duration", interval: "daily", wantErr: true},
		{name: "interval negative", interval: "-1h", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("RIOT_API", "test-key")
			t.Setenv("RANKED_SINCE", tc.since)
			t.Setenv("INGEST_INTERVAL", tc.interval)
			cfg, err := Load()
			if tc.wantErr {
				if err == nil {
					t.Fatal("Load() succeeded, want an error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !cfg.RankedSince.Equal(tc.wantSince) {
				t.Errorf("RankedSince = %v, want %v", cfg.RankedSince, tc.wantSince)
			}
			if cfg.IngestInterval != tc.wantInterval {
				t.Errorf("IngestInterval = %v, want %v", cfg.IngestInterval, tc.wantInterval)
			}
			if cfg.RiotAPIKey != "test-key" {
				t.Errorf("RiotAPIKey not read from RIOT_API")
			}
		})
	}
}

func TestLoadTournament(t *testing.T) {
	for _, tc := range []struct {
		value   string
		want    riot.TournamentMode
		wantErr bool
	}{
		{"", riot.TournamentOff, false},
		{"off", riot.TournamentOff, false},
		{"stub", riot.TournamentStub, false},
		{"real", riot.TournamentReal, false},
		{"on", "", true},
		{"Stub", "", true},
	} {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv("RIOT_TOURNAMENT", tc.value)
			cfg, err := Load()
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "RIOT_TOURNAMENT") {
					t.Fatalf("Load() = %v, want a RIOT_TOURNAMENT error", err)
				}
				return
			}
			if err != nil || cfg.Tournament != tc.want {
				t.Fatalf("Load() = %q, %v; want %q", cfg.Tournament, err, tc.want)
			}
		})
	}
}

func TestLoadDotEnv(t *testing.T) {
	const fakeKey = "RGAPI-00000000-0000-0000-0000-000000000000" // a pasted key without RIOT_API=
	keys := []string{"RAKUZAN_TEST_A", "RAKUZAN_TEST_B", "RAKUZAN_TEST_C"}
	for _, tc := range []struct {
		name    string
		file    string
		preset  map[string]string // already in the environment
		want    map[string]string // keys missing here stay unset
		wantErr string
	}{
		{
			name: "sets lines, skips blanks and comments",
			file: "# Copy to .env\n\n  RAKUZAN_TEST_A=one\nRAKUZAN_TEST_B = two words \n  # RAKUZAN_TEST_C=3\n",
			want: map[string]string{"RAKUZAN_TEST_A": "one", "RAKUZAN_TEST_B": "two words"},
		},
		{
			name: "value keeps its equals signs",
			file: "RAKUZAN_TEST_A=a=b=",
			want: map[string]string{"RAKUZAN_TEST_A": "a=b="},
		},
		{
			name:   "environment wins over the file",
			file:   "RAKUZAN_TEST_A=file\nRAKUZAN_TEST_B=file\n",
			preset: map[string]string{"RAKUZAN_TEST_A": "env"},
			want:   map[string]string{"RAKUZAN_TEST_A": "env", "RAKUZAN_TEST_B": "file"},
		},
		{
			name:    "malformed line is not echoed",
			file:    "RAKUZAN_TEST_A=one\n" + fakeKey + "\n",
			want:    map[string]string{"RAKUZAN_TEST_A": "one"},
			wantErr: ".env:2: expected KEY=VALUE",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range keys {
				t.Setenv(k, "") // restored after the test
				os.Unsetenv(k)
			}
			for k, v := range tc.preset {
				t.Setenv(k, v)
			}
			path := filepath.Join(t.TempDir(), ".env")
			if err := os.WriteFile(path, []byte(tc.file), 0o600); err != nil {
				t.Fatal(err)
			}

			err := loadDotEnv(path)
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("loadDotEnv() = %v, want nil", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("loadDotEnv() = %v, want an error containing %q", err, tc.wantErr)
			case err != nil && strings.Contains(err.Error(), fakeKey):
				t.Fatalf("error %q echoes the malformed line", err)
			}
			for _, k := range keys {
				got, set := os.LookupEnv(k)
				want, wantSet := tc.want[k]
				if got != want || set != wantSet {
					t.Errorf("%s = %q (set %v), want %q (set %v)", k, got, set, want, wantSet)
				}
			}
		})
	}
	if err := loadDotEnv(filepath.Join(t.TempDir(), ".env")); err != nil {
		t.Errorf("loadDotEnv(missing file) = %v, want nil", err)
	}
}

func TestLoadAuth(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		id, secret, url, admins string
		wantURL                 string
		wantAdmins              []string
		wantErr                 string
	}{
		{name: "off by default", wantURL: "http://localhost:5173"},
		{name: "on", id: "123", secret: "s", url: "https://rakuzanleague.site", admins: "80351110224678912",
			wantURL: "https://rakuzanleague.site", wantAdmins: []string{"80351110224678912"}},
		{name: "trailing slash dropped", url: "https://rakuzanleague.site/", wantURL: "https://rakuzanleague.site"},
		{name: "port kept", url: "http://127.0.0.1:5173", wantURL: "http://127.0.0.1:5173"},
		// Cookie security and the Origin check compare it as text.
		{name: "scheme and host lowercased", url: "HTTPS://RakuzanLeague.Site/", wantURL: "https://rakuzanleague.site"},
		{name: "admins trimmed, blanks skipped", admins: " 1, 2 ,,3,", wantURL: "http://localhost:5173",
			wantAdmins: []string{"1", "2", "3"}},
		{name: "secret required with id", id: "123", wantErr: "DISCORD_CLIENT_SECRET is required"},
		{name: "url with path", url: "https://rakuzanleague.site/app", wantErr: "PUBLIC_URL"},
		{name: "url with query", url: "https://rakuzanleague.site?x=1", wantErr: "PUBLIC_URL"},
		{name: "url without scheme", url: "rakuzanleague.site", wantErr: "PUBLIC_URL"},
		{name: "url other scheme", url: "ftp://rakuzanleague.site", wantErr: "PUBLIC_URL"},
		{name: "url with user", url: "https://a:b@rakuzanleague.site", wantErr: "PUBLIC_URL"},
		{name: "admin not an ID", admins: "1,thiago", wantErr: `"thiago" is not a Discord user ID`},
		{name: "admin negative", admins: "-1", wantErr: "is not a Discord user ID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DISCORD_CLIENT_ID", tc.id)
			t.Setenv("DISCORD_CLIENT_SECRET", tc.secret)
			t.Setenv("PUBLIC_URL", tc.url)
			t.Setenv("ADMIN_DISCORD_IDS", tc.admins)
			cfg, err := loadAuth()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("loadAuth() = %v, want an error containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.ClientID != tc.id || cfg.ClientSecret != tc.secret {
				t.Errorf("client = %q / secret set %v, want %q / %v", cfg.ClientID, cfg.ClientSecret != "", tc.id, tc.secret != "")
			}
			if cfg.PublicURL != tc.wantURL {
				t.Errorf("PublicURL = %q, want %q", cfg.PublicURL, tc.wantURL)
			}
			if !slices.Equal(cfg.Admins, tc.wantAdmins) {
				t.Errorf("Admins = %q, want %q", cfg.Admins, tc.wantAdmins)
			}
		})
	}
}
