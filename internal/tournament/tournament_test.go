package tournament

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

var (
	_ Riot        = (*riot.Tournament)(nil)
	_ ingest.Riot = (*fakeRiot)(nil)
)

// The seeded season: round 1's first series is JDG (team 1) against MDP
// (team 6); the semifinal (series 16) has no sides before the standings.
const (
	jdgVsMDP, jdg, mdp = 1, 1, 6
	semifinal          = 16
	admin              = 1 // the user who makes codes
	publicURL          = "https://rakuzanleague.site"
)

// now is the tests' clock: the weekend of round 1.
var now = time.Date(2026, 12, 12, 23, 0, 0, 0, time.UTC)

// fakeRiot serves canned Tournament API and match-v5 answers and records
// every call as "Method args", in order. Codes are BR-CODE-1, BR-CODE-2…
type fakeRiot struct {
	accounts map[string]riot.Account // by lower-case Riot ID
	games    map[string][]riot.TournamentGame
	matches  map[string]json.RawMessage
	events   map[string][]riot.LobbyEvent
	fail     map[string]error // by call
	calls    []string
	params   []riot.CodeParams
	codes    int
	ids      int64
}

func newFakeRiot() *fakeRiot {
	return &fakeRiot{accounts: map[string]riot.Account{}, games: map[string][]riot.TournamentGame{},
		matches: map[string]json.RawMessage{}, events: map[string][]riot.LobbyEvent{}, fail: map[string]error{}}
}

func (f *fakeRiot) call(format string, args ...any) error {
	c := fmt.Sprintf(format, args...)
	f.calls = append(f.calls, c)
	return f.fail[c]
}

func (f *fakeRiot) AccountByRiotID(_ context.Context, gameName, tagLine string) (riot.Account, error) {
	id := gameName + "#" + tagLine
	if err := f.call("AccountByRiotID %s", id); err != nil {
		return riot.Account{}, err
	}
	acc, ok := f.accounts[strings.ToLower(id)]
	if !ok {
		return riot.Account{}, riot.ErrNotFound
	}
	return acc, nil
}

func (f *fakeRiot) Region(context.Context, string) (string, error) { return riot.Platform, nil }

func (f *fakeRiot) LeagueEntries(context.Context, string) ([]riot.LeagueEntry, error) {
	return nil, nil
}

func (f *fakeRiot) MatchIDs(context.Context, string, riot.MatchIDsQuery) ([]string, error) {
	return nil, nil
}

func (f *fakeRiot) Match(_ context.Context, id string) (json.RawMessage, error) {
	if err := f.call("Match %s", id); err != nil {
		return nil, err
	}
	raw, ok := f.matches[id]
	if !ok {
		return nil, riot.ErrNotFound
	}
	return raw, nil
}

func (f *fakeRiot) Timeline(_ context.Context, id string) (json.RawMessage, error) {
	if err := f.call("Timeline %s", id); err != nil {
		return nil, err
	}
	return nil, riot.ErrNotFound
}

func (f *fakeRiot) RegisterProvider(_ context.Context, region, callbackURL string) (int64, error) {
	if err := f.call("RegisterProvider %s %s", region, callbackURL); err != nil {
		return 0, err
	}
	f.ids++
	return 100 + f.ids, nil
}

func (f *fakeRiot) RegisterTournament(_ context.Context, providerID int64, name string) (int64, error) {
	if err := f.call("RegisterTournament %d %s", providerID, name); err != nil {
		return 0, err
	}
	f.ids++
	return 200 + f.ids, nil
}

func (f *fakeRiot) CreateCodes(_ context.Context, tournamentID int64, count int, p riot.CodeParams) ([]string, error) {
	if err := f.call("CreateCodes %d %d", tournamentID, count); err != nil {
		return nil, err
	}
	f.params = append(f.params, p)
	f.codes++
	return []string{fmt.Sprintf("BR-CODE-%d", f.codes)}, nil
}

func (f *fakeRiot) GamesByCode(_ context.Context, code string) ([]riot.TournamentGame, error) {
	if err := f.call("GamesByCode %s", code); err != nil {
		return nil, err
	}
	return f.games[code], nil
}

func (f *fakeRiot) LobbyEvents(_ context.Context, code string) ([]riot.LobbyEvent, error) {
	if err := f.call("LobbyEvents %s", code); err != nil {
		return nil, err
	}
	return f.events[code], nil
}

// newService returns the service in mode over a fresh database seeded
// with the 2026/27 season, every player linked as p<id>, the admin
// signed up and the clock stopped at now.
func newService(t *testing.T, mode riot.TournamentMode) (*Service, *sql.DB, *fakeRiot) {
	t.Helper()
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	seed, err := league.ReadSeedFile("../../seed/season-2026-27.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(t.Context(), conn, false); err != nil {
		t.Fatal(err)
	}
	exec(t, conn, `UPDATE players SET puuid = 'p' || id`)
	exec(t, conn, `INSERT INTO users (id, discord_id, name, created_at, last_login_at) VALUES (?, '1', 'Nelly', ?, ?)`,
		admin, league.Instant(now), league.Instant(now))
	f := newFakeRiot()
	logger := slog.New(slog.NewTextHandler(t.Output(), nil))
	s := New(conn, logger, f, ingest.New(conn, f, logger, time.Time{}), mode, publicURL)
	s.now = func() time.Time { return now }
	return s, conn, f
}

func exec(t *testing.T, conn *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := conn.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, conn *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := conn.QueryRowContext(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// roster returns a seeded team's approved players.
func roster(t *testing.T, conn *sql.DB, team int64) []int64 {
	t.Helper()
	rows, err := conn.QueryContext(t.Context(),
		`SELECT player_id FROM roster_entries WHERE team_id = ? AND status = 'approved' ORDER BY player_id`, team)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	return ids
}

// codeMatch is a finished custom game played with code: blue's first five
// roster players against red's, blue winning when blueWins.
func codeMatch(t *testing.T, code string, blue, red []int64, blueWins bool, edit func(info map[string]any)) json.RawMessage {
	t.Helper()
	positions := []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "UTILITY"}
	var participants []any
	for side, team := range [][]int64{blue, red} {
		for i, id := range team[:5] {
			participants = append(participants, map[string]any{"puuid": fmt.Sprintf("p%d", id), "teamId": 100 * (side + 1),
				"teamPosition": positions[i], "championId": 1 + i + 5*side, "win": (side == 0) == blueWins,
				"timePlayed": 1900, "kills": 3, "deaths": 2, "assists": 4, "totalMinionsKilled": 180,
				"neutralMinionsKilled": 12, "goldEarned": 11000, "totalDamageDealtToChampions": 16000, "visionScore": 22})
		}
	}
	info := map[string]any{"queueId": 0, "mapId": 11, "gameDuration": 1900, "gameStartTimestamp": now.UnixMilli(),
		"endOfGameResult": "GameComplete", "tournamentCode": code, "participants": participants}
	if edit != nil {
		edit(info)
	}
	raw, err := json.Marshal(map[string]any{"info": info})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSeriesCodeRefusals(t *testing.T) {
	for _, tt := range []struct {
		name   string
		mode   riot.TournamentMode
		series int64
		game   int
		want   error
	}{
		{"codes off", riot.TournamentOff, jdgVsMDP, 1, ErrOff},
		{"unknown series", riot.TournamentStub, 999, 1, league.ErrSeriesNotFound},
		{"game 0", riot.TournamentStub, jdgVsMDP, 0, league.ErrInvalidGameNumber},
		{"game 4 of a best of 3", riot.TournamentStub, jdgVsMDP, 4, league.ErrInvalidGameNumber},
		{"playoff sides undecided", riot.TournamentReal, semifinal, 1, league.ErrSidesUndecided},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, conn, f := newService(t, tt.mode)
			if _, _, err := s.SeriesCode(t.Context(), admin, tt.series, tt.game); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			if len(f.calls) != 0 || count(t, conn, `SELECT COUNT(*) FROM tournament_codes`) != 0 {
				t.Errorf("calls %v, codes stored by a refusal", f.calls)
			}
		})
	}
}

func TestSeriesCode(t *testing.T) {
	s, conn, f := newService(t, riot.TournamentStub)
	jdgPlayers, mdpPlayers := roster(t, conn, jdg), roster(t, conn, mdp)
	unlinked := jdgPlayers[2]
	exec(t, conn, `UPDATE players SET puuid = NULL WHERE id = ?`, unlinked)

	code, missing, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, 2)
	if err != nil {
		t.Fatal(err)
	}
	// The first code registers the provider, then the season's tournament.
	wantCalls := []string{"RegisterProvider BR " + publicURL + CallbackPath,
		"RegisterTournament 101 Rakuzan League 2026/27", "CreateCodes 202 1"}
	if !reflect.DeepEqual(f.calls, wantCalls) {
		t.Errorf("calls = %v, want %v", f.calls, wantCalls)
	}
	var allowed []string
	for _, id := range slices.Concat(jdgPlayers, mdpPlayers) {
		if id != unlinked {
			allowed = append(allowed, fmt.Sprintf("p%d", id))
		}
	}
	want := riot.CodeParams{AllowedParticipants: allowed, Metadata: `{"series":1,"game":2}`, TeamSize: 5,
		PickType: "TOURNAMENT_DRAFT", MapType: "SUMMONERS_RIFT", SpectatorType: "ALL"}
	if !reflect.DeepEqual(f.params[0], want) {
		t.Errorf("params = %+v\nwant     %+v", f.params[0], want)
	}
	if len(missing) != 1 || missing[0].PlayerID != unlinked || missing[0].TeamID != jdg || missing[0].Nickname == "" {
		t.Errorf("missing = %+v, want the unlinked JDG player", missing)
	}
	if code.Code != "BR-CODE-1" || code.Mode != riot.TournamentStub || code.SeriesID != jdgVsMDP || code.Game != 2 ||
		code.CreatedAt != league.Instant(now) || len(code.Games) != 0 || code.Superseded {
		t.Errorf("code = %+v", code)
	}

	// Regenerating keeps the old code, unused; the ids are reused.
	f.calls = nil
	if _, _, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, 2); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, 3); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.calls, []string{"CreateCodes 202 1", "CreateCodes 202 1"}) {
		t.Errorf("calls = %v, want codes only", f.calls)
	}
	codes, err := s.Codes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range codes {
		got = append(got, fmt.Sprintf("%s game %d superseded %v", c.Code, c.Game, c.Superseded))
	}
	if want := []string{"BR-CODE-3 game 3 superseded false", "BR-CODE-2 game 2 superseded false",
		"BR-CODE-1 game 2 superseded true"}; !reflect.DeepEqual(got, want) {
		t.Errorf("codes = %v, want %v", got, want)
	}
	if reg, err := s.Registration(t.Context()); err != nil || reg != (Registration{ProviderID: 101, TournamentID: 202}) {
		t.Errorf("registration = %+v, %v", reg, err)
	}

	// The real API registers its own provider and tournament: stub ids
	// never serve real use.
	real := New(conn, s.log, f, s.ingest, riot.TournamentReal, publicURL)
	f.calls = nil
	if _, _, err := real.SeriesCode(t.Context(), admin, jdgVsMDP, 1); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 3 || !strings.HasPrefix(f.calls[0], "RegisterProvider") {
		t.Errorf("real mode calls = %v, want a new registration", f.calls)
	}
	if n := count(t, conn, `SELECT COUNT(*) FROM tournament_providers`); n != 2 {
		t.Errorf("%d providers, want one per mode", n)
	}
	// A new PUBLIC_URL registers a new provider too.
	moved := New(conn, s.log, f, s.ingest, riot.TournamentStub, "https://example.org")
	if _, _, err := moved.SeriesCode(t.Context(), admin, jdgVsMDP, 1); err != nil {
		t.Fatal(err)
	}
	if n := count(t, conn, `SELECT COUNT(*) FROM tournament_providers`); n != 3 {
		t.Errorf("%d providers, want a new one for the new callback URL", n)
	}
}

func TestRegistrationFailureStoresNothing(t *testing.T) {
	s, conn, f := newService(t, riot.TournamentReal)
	f.fail["RegisterProvider BR "+publicURL+CallbackPath] = fmt.Errorf("%w: status 403", riot.ErrKeyRejected)
	if _, _, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, 1); !errors.Is(err, riot.ErrKeyRejected) {
		t.Fatalf("err = %v, want the rejected key", err)
	}
	if n := count(t, conn, `SELECT (SELECT COUNT(*) FROM tournament_providers) + (SELECT COUNT(*) FROM tournament_codes)`); n != 0 {
		t.Errorf("%d rows stored by a failed registration", n)
	}
}

// Riot's stub refuses a code whose participants include a PUUID it cannot
// decrypt (2026-12-05: "Exception decrypting …" for the dev database's
// PUUIDs after a key change).
func TestAccountsRejected(t *testing.T) {
	s, conn, f := newService(t, riot.TournamentStub)
	f.fail["CreateCodes 202 1"] = fmt.Errorf("%w: /lol/tournament-stub/v5/codes", riot.ErrBadRequest)
	if _, _, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, 1); !errors.Is(err, ErrAccountsRejected) {
		t.Errorf("err = %v, want %v", err, ErrAccountsRejected)
	}
	// Without participants a 400 is Riot's, not the accounts'.
	g, err := s.CreateTestGame(t.Context(), admin, "x", [2][]Entry{})
	if err != nil {
		t.Fatal(err)
	}
	f.fail["CreateCodes 203 1"] = fmt.Errorf("%w: /lol/tournament-stub/v5/codes", riot.ErrBadRequest)
	if _, _, err := s.TestCode(t.Context(), admin, g.ID); !errors.Is(err, riot.ErrBadRequest) || errors.Is(err, ErrAccountsRejected) {
		t.Errorf("err = %v, want Riot's bad request", err)
	}
	if n := count(t, conn, `SELECT COUNT(*) FROM tournament_codes`); n != 0 {
		t.Errorf("%d codes stored by refusals", n)
	}
}

func TestCallback(t *testing.T) {
	s, conn, f := newService(t, riot.TournamentReal)
	if _, _, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, 1); err != nil {
		t.Fatal(err)
	}
	callbackAt := func() string {
		var at sql.NullString
		if err := conn.QueryRow(`SELECT callback_at FROM tournament_codes WHERE code = 'BR-CODE-1'`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at.String
	}
	steps := []struct {
		name      string
		code      string
		after     time.Duration // since now
		attached  bool          // the code has an attached game before this callback
		wantKnown bool
		want      time.Duration // callback_at, since now; -1: none
	}{
		{"unknown code", "BR-NOPE", 0, false, false, -1},
		{"empty code", "", 0, false, false, -1},
		{"oversized code", strings.Repeat("x", maxCodeLength+1), 0, false, false, -1},
		{"known code opens a watch", "BR-CODE-1", 0, false, true, 0},
		{"a replay within the minute keeps it", "BR-CODE-1", 30 * time.Second, false, true, 0},
		// A remake's replay can end within the first watch.
		{"a later callback restarts it", "BR-CODE-1", 15 * time.Minute, false, true, 15 * time.Minute},
		{"so does one after it ended", "BR-CODE-1", 50 * time.Minute, false, true, 50 * time.Minute},
		// The lobby may play the series' next game.
		{"a code with an attached game too", "BR-CODE-1", 2 * time.Hour, true, true, 2 * time.Hour},
	}
	for _, st := range steps {
		s.now = func() time.Time { return now.Add(st.after) }
		if st.attached {
			exec(t, conn, `INSERT INTO tournament_code_games (code, match_id, played_at, complete, attached_at)
				VALUES ('BR-CODE-1', 'BR1_77', ?1, 1, ?1)`, league.Instant(now))
		}
		known, err := s.Callback(t.Context(), st.code)
		if err != nil || known != st.wantKnown {
			t.Errorf("%s: known = %v, %v; want %v", st.name, known, err, st.wantKnown)
		}
		want := ""
		if st.want >= 0 {
			want = league.Instant(now.Add(st.want))
		}
		if got := callbackAt(); st.wantKnown && got != want {
			t.Errorf("%s: callback_at = %q, want %q", st.name, got, want)
		}
	}
	// The last callback's watch lasts 20 minutes, attached game or not.
	for _, tt := range []struct {
		after time.Duration
		calls []string
	}{
		{2*time.Hour + 19*time.Minute, []string{"GamesByCode BR-CODE-1"}},
		{2*time.Hour + 21*time.Minute, nil},
	} {
		s.now = func() time.Time { return now.Add(tt.after) }
		f.calls = nil
		if _, err := s.Watch(t.Context()); err != nil || !reflect.DeepEqual(f.calls, tt.calls) {
			t.Errorf("Watch at +%v = %v after calls %v, want %v", tt.after, err, f.calls, tt.calls)
		}
	}
}

// playedAt sets a match's start, since now.
func playedAt(d time.Duration) func(info map[string]any) {
	return func(info map[string]any) { info["gameStartTimestamp"] = now.Add(d).UnixMilli() }
}

// codeGames returns the code's games as "match complete winner game".
func codeGames(t *testing.T, s *Service, code string) []string {
	t.Helper()
	codes, err := s.codes(t.Context(), `c.code = ?`, code)
	if err != nil || len(codes) != 1 {
		t.Fatalf("code %s: %v, %v", code, codes, err)
	}
	var out []string
	for _, g := range codes[0].Games {
		out = append(out, fmt.Sprintf("%s %v %d %d", g.MatchID, g.Complete, g.WinnerTeamID, g.Number))
	}
	return out
}

func TestCheck(t *testing.T) {
	type build = func(code string, jdg, mdp []int64) json.RawMessage
	won := func(blueWins bool, edit func(info map[string]any)) build {
		return func(code string, j, m []int64) json.RawMessage { return codeMatch(t, code, j, m, blueWins, edit) }
	}
	remade := won(false, func(info map[string]any) { info["endOfGameResult"] = "Abort_AntiCheatExit" })
	jdgWins, mdpWins := won(true, nil), won(false, nil)
	for _, tt := range []struct {
		name     string
		result   []int   // JDG and MDP's series score; nil: not played yet
		games    []int64 // games by code, BR1_<id>, in play order
		matches  map[int64]build
		want     []string // the code's games: match, complete, winner, series game
		attached int
	}{
		{name: "attach", result: []int{2, 0}, games: []int64{77}, matches: map[int64]build{77: jdgWins},
			want: []string{"BR1_77 true 1 1"}, attached: 1},
		{name: "wrong winner: a suggestion, never the series result", result: []int{2, 0}, games: []int64{77},
			matches: map[int64]build{77: mdpWins}, want: []string{"BR1_77 true 6 0"}},
		{name: "series without its result yet", games: []int64{77}, matches: map[int64]build{77: jdgWins},
			want: []string{"BR1_77 true 1 0"}},
		{name: "a match that does not carry the code", result: []int{2, 0}, games: []int64{77},
			matches: map[int64]build{77: func(_ string, j, m []int64) json.RawMessage {
				return codeMatch(t, "BR-OTHER", j, m, true, nil)
			}}},
		{name: "no game yet", result: []int{2, 0}},
		{name: "Riot's match data lags", result: []int{2, 0}, games: []int64{77}},
		{name: "a remake then its replay", result: []int{2, 1}, games: []int64{78, 77},
			matches: map[int64]build{77: remade, 78: jdgWins},
			want:    []string{"BR1_77 false 0 0", "BR1_78 true 1 1"}, attached: 1},
		{name: "a remade game alone is recorded, not attached", result: []int{2, 0}, games: []int64{77},
			matches: map[int64]build{77: won(true, func(info map[string]any) { info["gameDuration"] = 240 })},
			want:    []string{"BR1_77 false 0 0"}},
		// "Play again": the lobby's next game is the series' next game.
		{name: "two games in one lobby", result: []int{2, 0}, games: []int64{77, 78},
			matches: map[int64]build{77: jdgWins, 78: won(true, playedAt(40*time.Minute))},
			want:    []string{"BR1_77 true 1 1", "BR1_78 true 1 2"}, attached: 2},
		{name: "a game, then a remake", result: []int{2, 0}, games: []int64{77, 78},
			matches: map[int64]build{77: jdgWins, 78: remade},
			want:    []string{"BR1_77 true 1 1", "BR1_78 false 0 0"}, attached: 1},
		{name: "a game beyond the games played", result: []int{2, 0}, games: []int64{77, 78, 79},
			matches: map[int64]build{77: jdgWins, 78: won(true, playedAt(40*time.Minute)),
				79: won(false, playedAt(80*time.Minute))},
			want: []string{"BR1_77 true 1 1", "BR1_78 true 1 2", "BR1_79 true 6 0"}, attached: 2},
		// Riot's list order means nothing: the games' start does.
		{name: "games listed out of order", result: []int{2, 1}, games: []int64{78, 77},
			matches: map[int64]build{77: won(false, playedAt(40*time.Minute)), 78: jdgWins},
			want:    []string{"BR1_78 true 1 1", "BR1_77 true 6 2"}, attached: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, conn, f := newService(t, riot.TournamentReal)
			if tt.result != nil {
				if err := league.RecordResult(t.Context(), conn, jdgVsMDP, tt.result[0], tt.result[1]); err != nil {
					t.Fatal(err)
				}
			}
			code, _, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, 1)
			if err != nil {
				t.Fatal(err)
			}
			j, m := roster(t, conn, jdg), roster(t, conn, mdp)
			for _, id := range tt.games {
				f.games[code.Code] = append(f.games[code.Code], riot.TournamentGame{GameID: id, ShortCode: code.Code})
				if build := tt.matches[id]; build != nil {
					f.matches[fmt.Sprintf("BR1_%d", id)] = build(code.Code, j, m)
				}
			}
			if _, err := s.Callback(t.Context(), code.Code); err != nil {
				t.Fatal(err)
			}
			attached, err := s.Watch(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if got := codeGames(t, s, code.Code); !reflect.DeepEqual(got, tt.want) || attached != tt.attached {
				t.Errorf("games = %q, %d attached; want %q, %d", got, attached, tt.want, tt.attached)
			}
			if n := count(t, conn, `SELECT (SELECT COUNT(*) FROM series_games WHERE match_id IS NOT NULL)
				+ (SELECT COUNT(*) FROM tournament_code_games WHERE attached_at IS NOT NULL)`); n != 2*tt.attached {
				t.Errorf("%d series games and attached code games, want %d of each", n, tt.attached)
			}
			// The detected winner never changes the series result.
			var a, b sql.NullInt64
			if err := conn.QueryRow(`SELECT score_a, score_b FROM series WHERE id = ?`, jdgVsMDP).Scan(&a, &b); err != nil {
				t.Fatal(err)
			}
			if tt.result == nil && a.Valid || tt.result != nil && (int(a.Int64) != tt.result[0] || int(b.Int64) != tt.result[1]) {
				t.Errorf("series result = %v-%v, want %v", a, b, tt.result)
			}
		})
	}
}

func TestCheckRetriesUntilTheResult(t *testing.T) {
	s, conn, f := newService(t, riot.TournamentReal)
	code, _, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, 1)
	if err != nil {
		t.Fatal(err)
	}
	f.games[code.Code] = []riot.TournamentGame{{GameID: 77}}
	f.matches["BR1_77"] = codeMatch(t, code.Code, roster(t, conn, jdg), roster(t, conn, mdp), true, nil)
	// No callback: the collection run's poll finds the game.
	if _, err := s.Poll(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := codeGames(t, s, code.Code); !reflect.DeepEqual(got, []string{"BR1_77 true 1 0"}) {
		t.Fatalf("games before the result = %q, want BR1_77 recorded, unattached", got)
	}
	if err := league.RecordResult(t.Context(), conn, jdgVsMDP, 2, 1); err != nil {
		t.Fatal(err)
	}
	if attached, err := s.Poll(t.Context()); err != nil || attached != 1 {
		t.Fatalf("Poll = %d, %v", attached, err)
	}
	if n := count(t, conn, `SELECT COUNT(*) FROM series_games WHERE match_id = 'BR1_77' AND number = 1`); n != 1 {
		t.Errorf("match not attached once the result is in")
	}
	if n := count(t, conn, `SELECT COUNT(*) FROM series_game_players l JOIN series_games g ON g.id = l.game_id
		WHERE g.match_id = 'BR1_77' AND l.cs = 192 AND l.puuid IS NOT NULL`); n != 10 {
		t.Errorf("%d scoreboard lines from the match, want 10", n)
	}
	if n := count(t, conn, `SELECT COUNT(*) FROM riot_matches WHERE match_id = 'BR1_77' AND queue_id = 0`); n != 1 {
		t.Errorf("match not stored for the cards")
	}
	// A replayed callback, and the next runs, only ask for the code's games.
	f.calls = nil
	if known, err := s.Callback(t.Context(), code.Code); !known || err != nil {
		t.Errorf("Callback = %v, %v", known, err)
	}
	for _, run := range []func(context.Context) (int, error){s.Watch, s.Poll} {
		if attached, err := run(t.Context()); err != nil || attached != 0 {
			t.Errorf("run = %d, %v", attached, err)
		}
	}
	if want := []string{"GamesByCode BR-CODE-1", "GamesByCode BR-CODE-1"}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("calls after the attach: %v, want %v", f.calls, want)
	}
}

// A best of three played in game 1's lobby, then with game 3's code: the
// codes' games fill the series in play order, each attached once, never
// over another match.
func TestCheckSeries(t *testing.T) {
	s, conn, f := newService(t, riot.TournamentReal)
	j, m := roster(t, conn, jdg), roster(t, conn, mdp)
	game1, _, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, 1)
	if err != nil {
		t.Fatal(err)
	}
	play := func(code string, id int64, blueWins bool, start time.Duration) {
		f.games[code] = append(f.games[code], riot.TournamentGame{GameID: id, ShortCode: code})
		f.matches[fmt.Sprintf("BR1_%d", id)] = codeMatch(t, code, j, m, blueWins, playedAt(start))
	}
	at := func(d time.Duration) { s.now = func() time.Time { return now.Add(d) } }
	callback := func(code string) {
		t.Helper()
		if _, err := s.Callback(t.Context(), code); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Watch(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	held := func() string {
		var games string
		if err := conn.QueryRow(`SELECT COALESCE(GROUP_CONCAT(number || ' ' || COALESCE(match_id, 'typed'), ', '), '')
			FROM (SELECT number, match_id FROM series_games WHERE series_id = ? ORDER BY number)`, jdgVsMDP).Scan(&games); err != nil {
			t.Fatal(err)
		}
		return games
	}

	// JDG wins game 1; its callback's watch records it.
	play(game1.Code, 77, true, -40*time.Minute)
	callback(game1.Code)
	// "Play again": MDP wins game 2 in the same lobby; its callback, 40
	// minutes later, opens a new watch, which records it too.
	at(40 * time.Minute)
	play(game1.Code, 78, false, 0)
	callback(game1.Code)
	if got, want := codeGames(t, s, game1.Code), []string{"BR1_77 true 1 0", "BR1_78 true 6 0"}; !reflect.DeepEqual(got, want) {
		t.Errorf("before the result: %q, want %q", got, want)
	}
	// An admin attaches game 3 by hand; then the result is recorded.
	f.matches["BR1_90"] = codeMatch(t, "", j, m, true, playedAt(80*time.Minute))
	if err := league.RecordResult(t.Context(), conn, jdgVsMDP, 2, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ingest.Attach(t.Context(), jdgVsMDP, 3, "BR1_90"); err != nil {
		t.Fatal(err)
	}
	if attached, err := s.Poll(t.Context()); err != nil || attached != 2 || held() != "1 BR1_77, 2 BR1_78, 3 BR1_90" {
		t.Errorf("Poll = %d, %v; series games %q", attached, err, held())
	}
	// Game 3's code also played a game: it never replaces the admin's.
	at(2 * time.Hour)
	game3, _, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, 3)
	if err != nil {
		t.Fatal(err)
	}
	play(game3.Code, 79, true, 80*time.Minute)
	callback(game3.Code)
	if got := codeGames(t, s, game3.Code); !reflect.DeepEqual(got, []string{"BR1_79 true 1 0"}) || held() != "1 BR1_77, 2 BR1_78, 3 BR1_90" {
		t.Errorf("game 3's code: %q; series games %q", got, held())
	}
	// Once the admin removes game 3, the code's game fills it.
	if err := league.DeleteGame(t.Context(), conn, jdgVsMDP, 3); err != nil {
		t.Fatal(err)
	}
	if attached, err := s.Poll(t.Context()); err != nil || attached != 1 || held() != "1 BR1_77, 2 BR1_78, 3 BR1_79" {
		t.Errorf("Poll = %d, %v; series games %q", attached, err, held())
	}
	// A game is attached once: an admin's later change stands, and the
	// next checks fetch no detail.
	if err := league.DeleteGame(t.Context(), conn, jdgVsMDP, 1); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	if attached, err := s.Poll(t.Context()); err != nil || attached != 0 || held() != "2 BR1_78, 3 BR1_79" {
		t.Errorf("Poll = %d, %v; series games %q", attached, err, held())
	}
	if want := []string{"GamesByCode BR-CODE-1", "GamesByCode BR-CODE-2"}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("calls = %v, want %v", f.calls, want)
	}
}

func TestWatchAndPollScope(t *testing.T) {
	s, conn, f := newService(t, riot.TournamentReal)
	for game := 1; game <= 3; game++ {
		if _, _, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, game); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, conn, `UPDATE tournament_codes SET callback_at = ? WHERE code = 'BR-CODE-1'`, league.Instant(now.Add(-5*time.Minute)))
	exec(t, conn, `UPDATE tournament_codes SET callback_at = ? WHERE code = 'BR-CODE-2'`, league.Instant(now.Add(-30*time.Minute)))
	exec(t, conn, `UPDATE tournament_codes SET created_at = ? WHERE code = 'BR-CODE-3'`, league.Instant(now.Add(-31*24*time.Hour)))
	// A code with an attached game is still asked: its lobby may play on.
	exec(t, conn, `INSERT INTO tournament_code_games (code, match_id, played_at, complete, attached_at)
		VALUES ('BR-CODE-1', 'BR1_77', ?1, 1, ?1)`, league.Instant(now))

	f.calls = nil
	if _, err := s.Watch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"GamesByCode BR-CODE-1"}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("Watch calls = %v, want %v: only a recent callback's code", f.calls, want)
	}
	f.calls = nil
	if _, err := s.Poll(t.Context()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"GamesByCode BR-CODE-1", "GamesByCode BR-CODE-2"}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("Poll calls = %v, want %v: the codes of the last 30 days", f.calls, want)
	}

	// An error about one code skips it; a rejected key stops the run.
	f.calls = nil
	f.fail["GamesByCode BR-CODE-1"] = errors.New("riot: status 500, gave up after 4 attempts")
	if _, err := s.Poll(t.Context()); err != nil || len(f.calls) != 2 {
		t.Errorf("Poll = %v after calls %v, want the second code checked", err, f.calls)
	}
	f.calls = nil
	f.fail["GamesByCode BR-CODE-1"] = fmt.Errorf("%w: status 403", riot.ErrKeyRejected)
	if _, err := s.Poll(t.Context()); !errors.Is(err, riot.ErrKeyRejected) || len(f.calls) != 1 {
		t.Errorf("Poll = %v after calls %v, want it stopped", err, f.calls)
	}

	// Riot's stub plays no game: in stub mode nothing is asked.
	stub := New(conn, s.log, f, s.ingest, riot.TournamentStub, publicURL)
	stub.now = s.now
	exec(t, conn, `UPDATE tournament_codes SET mode = 'stub'`)
	f.calls = nil
	for _, run := range []func(context.Context) (int, error){stub.Watch, stub.Poll} {
		if _, err := run(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("stub mode calls: %v", f.calls)
	}
}

// slowRiot answers games by code slowly and counts the checks in flight.
type slowRiot struct {
	*fakeRiot
	inFlight, most atomic.Int32
}

func (f *slowRiot) GamesByCode(context.Context, string) ([]riot.TournamentGame, error) {
	n := f.inFlight.Add(1)
	defer f.inFlight.Add(-1)
	for m := f.most.Load(); n > m && !f.most.CompareAndSwap(m, n); m = f.most.Load() {
	}
	time.Sleep(10 * time.Millisecond)
	return nil, nil
}

// serve's watch and a collection run's poll never check codes at once.
func TestWatchAndPollTakeTurns(t *testing.T) {
	s, conn, f := newService(t, riot.TournamentReal)
	for game := 1; game <= 3; game++ {
		if _, _, err := s.SeriesCode(t.Context(), admin, jdgVsMDP, game); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, conn, `UPDATE tournament_codes SET callback_at = ?`, league.Instant(now))
	slow := &slowRiot{fakeRiot: f}
	s.riot = slow
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { s.Watch(t.Context()) })
		wg.Go(func() { s.Poll(t.Context()) })
	}
	wg.Wait()
	if most := slow.most.Load(); most != 1 {
		t.Errorf("%d checks at once, want 1", most)
	}
}
