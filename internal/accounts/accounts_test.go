package accounts

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

var _ Riot = (*riot.Client)(nil)

const seedPath = "../../seed/season-2026-27.json"

var start = time.Date(2026, 12, 4, 21, 30, 0, 0, time.UTC)

// fakeRiot serves canned Riot data and counts calls.
type fakeRiot struct {
	mu       sync.Mutex
	accounts map[string]riot.Account // by lower-case Riot ID
	regions  map[string]string       // by PUUID; missing: riot.Platform
	icons    map[string]int          // by PUUID; missing: 404
	fail     error                   // every call fails with it
	calls    int
}

func newFakeRiot() *fakeRiot {
	return &fakeRiot{
		accounts: map[string]riot.Account{
			"pitbull#cat": {PUUID: "p-pitbull", GameName: "pitbull", TagLine: "cat"},
			"nova#br1":    {PUUID: "p-nova", GameName: "Nova", TagLine: "BR1"},
			"gringo#na1":  {PUUID: "p-gringo", GameName: "gringo", TagLine: "NA1"},
			"retired#old": {PUUID: "p-retired", GameName: "Retired", TagLine: "OLD"},
			"another#br1": {PUUID: "p-another", GameName: "another", TagLine: "BR1"},
			"bigode2#gar": {PUUID: "p-bigode2", GameName: "Bigode2", TagLine: "GAR"},
			// Riot's canonical spelling of the seed's "joão bigode#garen"
			"joão bigode#garen": {PUUID: "p-bigode", GameName: "JOÃO BIGODE", TagLine: "GAREN"},
			"newcomer#new":      {PUUID: "p-newcomer", GameName: "Newcomer", TagLine: "NEW"},
		},
		regions: map[string]string{"p-gringo": "na1"},
		icons:   map[string]int{"p-pitbull": 4012},
	}
}

func (f *fakeRiot) call() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.fail
}

func (f *fakeRiot) AccountByRiotID(_ context.Context, gameName, tagLine string) (riot.Account, error) {
	if err := f.call(); err != nil {
		return riot.Account{}, err
	}
	acc, ok := f.accounts[strings.ToLower(gameName+"#"+tagLine)]
	if !ok {
		return riot.Account{}, riot.ErrNotFound
	}
	return acc, nil
}

func (f *fakeRiot) Region(_ context.Context, puuid string) (string, error) {
	if err := f.call(); err != nil {
		return "", err
	}
	if r, ok := f.regions[puuid]; ok {
		return r, nil
	}
	return riot.Platform, nil
}

func (f *fakeRiot) Summoner(_ context.Context, puuid string) (riot.Summoner, error) {
	if err := f.call(); err != nil {
		return riot.Summoner{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	icon, ok := f.icons[puuid]
	if !ok {
		return riot.Summoner{}, riot.ErrNotFound
	}
	return riot.Summoner{ProfileIconID: icon}, nil
}

func (f *fakeRiot) setIcon(puuid string, icon int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.icons[puuid] = icon
}

// fixture is a Service over a fresh database seeded with the 2026/27
// season, with users nelly (1), other (2) and admin (3), and Pitbull linked
// to his Riot account. The clock stays at start until a test moves it.
type fixture struct {
	t    *testing.T
	db   *sql.DB
	s    *Service
	riot *fakeRiot
	now  time.Time
}

const (
	nelly int64 = 1
	other int64 = 2
	admin int64 = 3
)

func newFixture(t *testing.T, riotOn bool) *fixture {
	t.Helper()
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	seed, err := league.ReadSeedFile(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(t.Context(), conn, false); err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, db: conn, riot: newFakeRiot(), now: start}
	if riotOn {
		f.s = New(conn, f.riot)
	} else {
		f.s = New(conn, nil)
	}
	f.s.now = func() time.Time { return f.now }
	for id, name := range map[int64]string{nelly: "Nelly", other: "Other", admin: "Admin"} {
		f.exec(`INSERT INTO users (id, discord_id, name, created_at, last_login_at) VALUES (?, ?, ?, ?, ?)`,
			id, fmt.Sprint(80351110224678900+id), name, instant(start), instant(start))
	}
	f.exec(`UPDATE players SET puuid = 'p-pitbull' WHERE nickname = 'Pitbull'`)
	return f
}

func (f *fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.ExecContext(f.t.Context(), query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) value(query string, args ...any) any {
	f.t.Helper()
	var v any
	if err := f.db.QueryRowContext(f.t.Context(), query, args...).Scan(&v); err != nil {
		f.t.Fatal(err)
	}
	return v
}

// player returns the id of the player with nickname.
func (f *fixture) player(nickname string) int64 {
	f.t.Helper()
	return f.value(`SELECT id FROM players WHERE nickname = ?`, nickname).(int64)
}

// linkedTo returns the id of the user linked to the player, or 0.
func (f *fixture) linkedTo(playerID int64) int64 {
	f.t.Helper()
	v, _ := f.value(`SELECT COALESCE(user_id, 0) FROM players WHERE id = ?`, playerID).(int64)
	return v
}

func (f *fixture) claim(userID int64, nickname string) Claim {
	f.t.Helper()
	c, err := f.s.CreateClaim(f.t.Context(), userID, f.player(nickname))
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func (f *fixture) claimStatus(id int64) Status {
	f.t.Helper()
	return Status(f.value(`SELECT status FROM player_claims WHERE id = ?`, id).(string))
}

// freePlayer adds a player on no team.
func (f *fixture) freePlayer(nickname, gameName, tagLine string) int64 {
	f.t.Helper()
	var id int64
	if err := f.db.QueryRowContext(f.t.Context(),
		`INSERT INTO players (nickname, riot_game_name, riot_tag_line) VALUES (?, ?, ?) RETURNING id`,
		nickname, gameName, tagLine).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func TestValidName(t *testing.T) {
	tests := []struct {
		in, want string // want empty: rejected
	}{
		{"Pitbull", "Pitbull"},
		{"  Cenoura Milanesa ", "Cenoura Milanesa"},
		{"Bulhões", "Bulhões"},
		{"ナルト", "ナルト"},
		{"x", "x"},
		{"", ""},
		{"   ", ""},
		{"tab\tinside", ""},
		{"line\nbreak", ""},
		{"\xff\xfe", ""},
		{strings.Repeat("a", maxNickname+1), ""},
	}
	for _, tt := range tests {
		got, ok := validName(tt.in, 1, maxNickname)
		if ok != (tt.want != "") || got != tt.want {
			t.Errorf("validName(%q) = %q, %v; want %q", tt.in, got, ok, tt.want)
		}
	}
}

func TestCheckRiotWindow(t *testing.T) {
	f := newFixture(t, true)
	for i := range riotChecks {
		if err := f.s.checkRiot(nelly); err != nil {
			t.Fatalf("check %d: %v", i+1, err)
		}
	}
	if err := f.s.checkRiot(nelly); err != ErrSlowDown {
		t.Errorf("check over the limit = %v, want ErrSlowDown", err)
	}
	if err := f.s.checkRiot(other); err != nil {
		t.Errorf("another user's check = %v, want nil", err)
	}
	f.now = f.now.Add(riotWindow)
	if err := f.s.checkRiot(nelly); err != nil {
		t.Errorf("check after the window = %v, want nil", err)
	}
	if err := New(f.db, nil).checkRiot(nelly); err != ErrRiotUnavailable {
		t.Errorf("check without Riot = %v, want ErrRiotUnavailable", err)
	}
}

// TestCollect checks which writes hand a player to Collect: those that make
// them start to count for Riot data collection, and no other.
func TestCollect(t *testing.T) {
	tests := []struct {
		name string
		// act makes the writes and returns the players they must hand over.
		act func(f *fixture, must func(error)) []int64
	}{
		{"free agent approved", func(f *fixture, must func(error)) []int64 {
			fa := register(f, nelly, "Nova", "nova#br1")
			must(f.s.ApproveFreeAgent(f.t.Context(), fa.Player.ID))
			return []int64{fa.Player.ID}
		}},
		{"free agent rejected", func(f *fixture, must func(error)) []int64 {
			must(f.s.RejectFreeAgent(f.t.Context(), register(f, nelly, "Nova", "nova#br1").Player.ID))
			return nil
		}},
		{"player added by an admin", func(f *fixture, must func(error)) []int64 {
			p, err := f.s.AddPlayer(f.t.Context(), admin, teamGEN, "Newcomer", "newcomer#new", "substitute")
			must(err)
			return []int64{p.ID}
		}},
		{"president's player approved", func(f *fixture, must func(error)) []int64 {
			p, err := f.s.ProposePlayer(f.t.Context(), nelly, teamGEN, "Newcomer", "newcomer#new", "substitute")
			must(err)
			must(f.s.ApproveProposal(f.t.Context(), teamGEN, p.ID))
			return []int64{p.ID}
		}},
		{"president's player rejected", func(f *fixture, must func(error)) []int64 {
			p, err := f.s.ProposePlayer(f.t.Context(), nelly, teamGEN, "Newcomer", "newcomer#new", "substitute")
			must(err)
			must(f.s.RejectProposal(f.t.Context(), teamGEN, p.ID))
			return nil
		}},
		{"president's Riot ID approved", func(f *fixture, must func(error)) []int64 {
			koba := f.player("Koba")
			r, err := f.s.RequestRiotID(f.t.Context(), nelly, teamGEN, koba, "newcomer#new")
			must(err)
			must(f.s.ApproveRiotID(f.t.Context(), admin, r.ID))
			return []int64{koba}
		}},
		{"president's Riot ID rejected", func(f *fixture, must func(error)) []int64 {
			r, err := f.s.RequestRiotID(f.t.Context(), nelly, teamGEN, f.player("Koba"), "newcomer#new")
			must(err)
			must(f.s.RejectRiotID(f.t.Context(), admin, r.ID))
			return nil
		}},
		{"new Riot ID set by an admin", func(f *fixture, must func(error)) []int64 {
			pitbull := f.player("Pitbull")
			must(f.s.EditPlayer(f.t.Context(), admin, pitbull, "Pitbull", "newcomer#new"))
			return []int64{pitbull}
		}},
		{"rename keeping the Riot ID", func(f *fixture, must func(error)) []int64 {
			must(f.s.EditPlayer(f.t.Context(), admin, f.player("Pitbull"), "Pit Bull", "PITBULL#CAT"))
			return nil
		}},
		{"Riot ID removed", func(f *fixture, must func(error)) []int64 {
			must(f.s.EditPlayer(f.t.Context(), admin, f.player("Pitbull"), "Pitbull", ""))
			return nil
		}},
		{"refused edit", func(f *fixture, _ func(error)) []int64 {
			if err := f.s.EditPlayer(f.t.Context(), admin, f.player("Pitbull"), "koba", "newcomer#new"); err != ErrNicknameTaken {
				f.t.Fatalf("EditPlayer() = %v, want ErrNicknameTaken", err)
			}
			return nil
		}},
		{"team application approved: no team yet", func(f *fixture, must func(error)) []int64 {
			must(f.s.ApproveTeamApplication(f.t.Context(), admin, apply(f, nelly, "NEW").ID))
			return nil
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, true)
			var got []int64
			f.s.Collect = func(playerID int64) { got = append(got, playerID) }
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			if want := tt.act(f, must); fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("Collect got players %v, want %v", got, want)
			}
		})
	}
}
