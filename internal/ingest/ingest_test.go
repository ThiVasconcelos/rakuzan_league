package ingest

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

var _ Riot = (*riot.Client)(nil)

const seedPath = "../../seed/season-2026-27.json"

var (
	since          = time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("BRT", -3*60*60))
	now            = time.Date(2026, 12, 4, 21, 30, 0, 0, time.UTC)
	nowRFC3339     = "2026-12-04T21:30:00Z"
	errRejected    = fmt.Errorf("%w: status 403", riot.ErrKeyRejected)
	errRateLimited = fmt.Errorf("%w: gave up after 5 attempts", riot.ErrRateLimited)
	errServer      = errors.New("riot: status 500, gave up after 4 attempts")
)

// fakeRiot serves canned Riot data and records every call as
// "Method args", in order.
type fakeRiot struct {
	accounts  map[string]riot.Account       // by lower-case Riot ID
	regions   map[string]string             // by PUUID; missing: riot.Platform
	entries   map[string][]riot.LeagueEntry // by PUUID
	ids       map[string][]string           // by "puuid/queue", newest first
	matches   map[string]json.RawMessage
	timelines map[string]json.RawMessage
	fail      map[string]error // by call
	calls     []string
	queries   []riot.MatchIDsQuery
}

func (f *fakeRiot) call(ctx context.Context, format string, args ...any) error {
	c := fmt.Sprintf(format, args...)
	f.calls = append(f.calls, c)
	if err := ctx.Err(); err != nil {
		return err
	}
	return f.fail[c]
}

func (f *fakeRiot) AccountByRiotID(ctx context.Context, gameName, tagLine string) (riot.Account, error) {
	id := gameName + "#" + tagLine
	if err := f.call(ctx, "AccountByRiotID %s", id); err != nil {
		return riot.Account{}, err
	}
	acc, ok := f.accounts[strings.ToLower(id)]
	if !ok {
		return riot.Account{}, riot.ErrNotFound
	}
	return acc, nil
}

func (f *fakeRiot) Region(ctx context.Context, puuid string) (string, error) {
	if err := f.call(ctx, "Region %s", puuid); err != nil {
		return "", err
	}
	if r, ok := f.regions[puuid]; ok {
		return r, nil
	}
	return riot.Platform, nil
}

func (f *fakeRiot) LeagueEntries(ctx context.Context, puuid string) ([]riot.LeagueEntry, error) {
	if err := f.call(ctx, "LeagueEntries %s", puuid); err != nil {
		return nil, err
	}
	return f.entries[puuid], nil
}

func (f *fakeRiot) MatchIDs(ctx context.Context, puuid string, q riot.MatchIDsQuery) ([]string, error) {
	if err := f.call(ctx, "MatchIDs %s %d %d", puuid, q.Queue, q.Start); err != nil {
		return nil, err
	}
	f.queries = append(f.queries, q)
	all := f.ids[fmt.Sprintf("%s/%d", puuid, q.Queue)]
	return all[min(q.Start, len(all)):min(q.Start+q.Count, len(all))], nil
}

func (f *fakeRiot) Match(ctx context.Context, matchID string) (json.RawMessage, error) {
	if err := f.call(ctx, "Match %s", matchID); err != nil {
		return nil, err
	}
	raw, ok := f.matches[matchID]
	if !ok {
		return nil, riot.ErrNotFound
	}
	return raw, nil
}

func (f *fakeRiot) Timeline(ctx context.Context, matchID string) (json.RawMessage, error) {
	if err := f.call(ctx, "Timeline %s", matchID); err != nil {
		return nil, err
	}
	raw, ok := f.timelines[matchID]
	if !ok {
		return nil, riot.ErrNotFound
	}
	return raw, nil
}

// newIngester returns an Ingester over a fresh database seeded with the
// 2026/27 season, with the clock stopped at now.
func newIngester(t *testing.T, f *fakeRiot) (*Ingester, *sql.DB) {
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
	// The tests decide who has a Riot ID, whatever the seed lists today.
	exec(t, conn, `UPDATE players SET riot_game_name = NULL, riot_tag_line = NULL`)
	for nickname, id := range map[string][2]string{
		"Pitbull": {"pitbull", "cat"},
		"Bigode":  {"joão bigode", "garen"},
		"Gala":    {"gala", "zone"},
		"Jovi":    {"jovi", "peep"},
	} {
		exec(t, conn, `UPDATE players SET riot_game_name = ?, riot_tag_line = ? WHERE nickname = ?`, id[0], id[1], nickname)
	}
	in := New(conn, f, slog.New(slog.NewTextHandler(t.Output(), nil)), since)
	in.now = func() time.Time { return now }
	return in, conn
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

func link(t *testing.T, conn *sql.DB, nickname, puuid string) {
	t.Helper()
	exec(t, conn, `UPDATE players SET puuid = ? WHERE nickname = ?`, puuid, nickname)
}

// matchIDs returns n match IDs, newest first, starting at BR1_<newest>.
func matchIDs(newest, n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("BR1_%d", newest-i)
	}
	return ids
}

// matchJSON builds a minimal match-v5 detail. A remake flags a single
// participant, which is enough to drop the game.
func matchJSON(t *testing.T, id string, queue int, start time.Time, duration int, remake bool) json.RawMessage {
	t.Helper()
	participants := make([]map[string]any, 10)
	for i := range participants {
		participants[i] = map[string]any{
			"puuid":                     fmt.Sprintf("p-%d", i),
			"gameEndedInEarlySurrender": remake && i == 7,
		}
	}
	raw, err := json.Marshal(map[string]any{
		"metadata": map[string]any{"matchId": id},
		"info": map[string]any{
			"queueId":            queue,
			"gameStartTimestamp": start.UnixMilli() + 123,
			"gameDuration":       duration,
			"participants":       participants,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestLinkAccounts(t *testing.T) {
	f := &fakeRiot{
		accounts: map[string]riot.Account{
			"pitbull#cat":       {PUUID: "p-pitbull", GameName: "pitbull", TagLine: "cat"},
			"joão bigode#garen": {PUUID: "p-bigode", GameName: "João Bigode", TagLine: "GAREN"},
			"jovi#peep":         {PUUID: "p-jovi", GameName: "jovi", TagLine: "peep"},
			"smurf#br1":         {PUUID: "p-pitbull", GameName: "smurf", TagLine: "BR1"},
			"gringo#na1":        {PUUID: "p-gringo", GameName: "gringo", TagLine: "NA1"},
			// gala#zone is missing: Riot answers 404.
		},
		regions: map[string]string{"p-gringo": "na1"},
		fail:    map[string]error{"AccountByRiotID sato#br1": errServer},
	}
	in, conn := newIngester(t, f)
	// Sato comes first: his failed lookup must not stop the others.
	exec(t, conn, `UPDATE players SET riot_game_name = 'sato', riot_tag_line = 'br1' WHERE nickname = 'Sato'`)
	exec(t, conn, `UPDATE roster_entries SET status = 'pending'
		WHERE player_id = (SELECT id FROM players WHERE nickname = 'Jovi')`)
	exec(t, conn, `INSERT INTO players (nickname, riot_game_name, riot_tag_line) VALUES ('Smurf', 'smurf', 'BR1')`)
	exec(t, conn, `INSERT INTO players (nickname, riot_game_name, riot_tag_line) VALUES ('Gringo', 'gringo', 'NA1')`)
	exec(t, conn, `INSERT INTO roster_entries (team_id, player_id)
		SELECT t.id, p.id FROM teams t, players p WHERE t.tag = 'KONO' AND p.nickname IN ('Smurf', 'Gringo')`)

	n, err := in.LinkAccounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("LinkAccounts() = %d, want 2", n)
	}

	tests := []struct {
		nickname, puuid, riotID string
	}{
		{"Pitbull", "p-pitbull", "pitbull#cat"},
		{"Bigode", "p-bigode", "João Bigode#GAREN"}, // canonical Riot ID
		{"Gala", "", "gala#zone"},                   // not found
		{"Jovi", "", "jovi#peep"},                   // pending
		{"Smurf", "", "smurf#BR1"},                  // PUUID already linked to Pitbull
		{"Gringo", "", "gringo#NA1"},                // plays on NA
		{"Sato", "", "sato#br1"},                    // lookup failed
	}
	for _, tt := range tests {
		t.Run(tt.nickname, func(t *testing.T) {
			var puuid, riotID string
			if err := conn.QueryRowContext(t.Context(),
				`SELECT COALESCE(puuid, ''), riot_game_name || '#' || riot_tag_line FROM players WHERE nickname = ?`,
				tt.nickname).Scan(&puuid, &riotID); err != nil {
				t.Fatal(err)
			}
			if puuid != tt.puuid || riotID != tt.riotID {
				t.Errorf("got %q %q, want %q %q", puuid, riotID, tt.puuid, tt.riotID)
			}
		})
	}
	if slices.Contains(f.calls, "AccountByRiotID jovi#peep") {
		t.Error("looked up a pending player")
	}
}

func TestSnapshotRanks(t *testing.T) {
	solo := riot.LeagueEntry{QueueType: "RANKED_SOLO_5x5", Tier: "MASTER", Rank: "I", LeaguePoints: 46, Wins: 433, Losses: 440}
	flex := riot.LeagueEntry{QueueType: "RANKED_FLEX_SR", Tier: "DIAMOND", Rank: "IV", LeaguePoints: 5, Wins: 20, Losses: 18}
	premade := riot.LeagueEntry{QueueType: "RANKED_PREMADE_5x5", Tier: "DIAMOND", Rank: "II", LeaguePoints: 24}
	soloWon := solo
	soloWon.LeaguePoints, soloWon.Wins = 66, 434

	f := &fakeRiot{}
	in, conn := newIngester(t, f)
	link(t, conn, "Pitbull", "p-pitbull")

	steps := []struct {
		name    string
		entries []riot.LeagueEntry
		stored  int
		rows    int
	}{
		{"solo and flex only", []riot.LeagueEntry{premade, solo, flex}, 2, 2},
		{"unchanged", []riot.LeagueEntry{premade, solo, flex}, 0, 2},
		{"solo LP changed", []riot.LeagueEntry{premade, soloWon, flex}, 1, 3},
		{"unchanged again", []riot.LeagueEntry{soloWon, flex}, 0, 3},
	}
	for i, st := range steps {
		f.entries = map[string][]riot.LeagueEntry{"p-pitbull": st.entries}
		in.now = func() time.Time { return now.Add(time.Duration(i) * time.Hour) }
		n, err := in.SnapshotRanks(t.Context())
		if err != nil {
			t.Fatalf("%s: %v", st.name, err)
		}
		rows := count(t, conn, `SELECT COUNT(*) FROM rank_snapshots`)
		if n != st.stored || rows != st.rows {
			t.Errorf("%s: stored %d, %d rows; want %d, %d", st.name, n, rows, st.stored, st.rows)
		}
	}

	var division, takenAt string
	var lp int
	if err := conn.QueryRowContext(t.Context(), `
		SELECT division, league_points, taken_at FROM rank_snapshots
		WHERE puuid = 'p-pitbull' AND queue_type = 'RANKED_SOLO_5x5'
		ORDER BY taken_at DESC LIMIT 1`).Scan(&division, &lp, &takenAt); err != nil {
		t.Fatal(err)
	}
	if division != "I" || lp != 66 || takenAt != "2026-12-04T23:30:00Z" {
		t.Errorf("latest solo snapshot = %s %d LP at %s, want I 66 LP at 2026-12-04T23:30:00Z", division, lp, takenAt)
	}
}

func TestDiscoverMatchesBackfill(t *testing.T) {
	f := &fakeRiot{
		ids:  map[string][]string{"p-pitbull/420": matchIDs(1250, 250)},
		fail: map[string]error{"MatchIDs p-pitbull 420 100": errRejected},
	}
	in, conn := newIngester(t, f)
	link(t, conn, "Pitbull", "p-pitbull")

	// Interrupted on the second page: nothing stored, no backfill.
	n, err := in.DiscoverMatches(t.Context())
	if !errors.Is(err, errRejected) {
		t.Fatalf("DiscoverMatches() error = %v, want %v", err, errRejected)
	}
	if ids, backfills := count(t, conn, `SELECT COUNT(*) FROM player_matches`),
		count(t, conn, `SELECT COUNT(*) FROM match_backfills`); n != 0 || ids != 0 || backfills != 0 {
		t.Fatalf("interrupted run stored %d (%d) IDs and %d backfills, want none", n, ids, backfills)
	}

	// The next run pages the whole history again, down to the short page.
	f.fail, f.calls, f.queries = nil, nil, nil
	if n, err = in.DiscoverMatches(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n != 250 {
		t.Errorf("DiscoverMatches() = %d, want 250", n)
	}
	want := []string{
		"MatchIDs p-pitbull 420 0", "MatchIDs p-pitbull 420 100", "MatchIDs p-pitbull 420 200",
		"MatchIDs p-pitbull 440 0",
	}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %q, want %q", f.calls, want)
	}
	for _, q := range f.queries {
		if !q.StartTime.Equal(since) || q.Count != riot.MaxMatchIDsPerPage {
			t.Errorf("query %+v: want StartTime %v and Count %d", q, since, riot.MaxMatchIDsPerPage)
		}
	}
	if got := count(t, conn, `SELECT COUNT(*) FROM player_matches WHERE puuid = 'p-pitbull' AND queue_id = 420`); got != 250 {
		t.Errorf("player_matches has %d solo IDs, want 250", got)
	}
	if got := count(t, conn, `SELECT COUNT(*) FROM match_backfills WHERE puuid = 'p-pitbull' AND completed_at = ?`,
		nowRFC3339); got != 2 {
		t.Errorf("match_backfills has %d rows, want 2 (solo and flex)", got)
	}
}

func TestDiscoverMatchesIncremental(t *testing.T) {
	f := &fakeRiot{ids: map[string][]string{"p-pitbull/420": matchIDs(1250, 250)}}
	in, conn := newIngester(t, f)
	link(t, conn, "Pitbull", "p-pitbull")
	if _, err := in.DiscoverMatches(t.Context()); err != nil {
		t.Fatal(err)
	}

	// 120 new games: page 0 is all new, page 1 reaches known IDs.
	f.ids["p-pitbull/420"] = append(matchIDs(1370, 120), f.ids["p-pitbull/420"]...)
	f.calls = nil
	n, err := in.DiscoverMatches(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 120 {
		t.Errorf("DiscoverMatches() = %d, want 120", n)
	}
	want := []string{"MatchIDs p-pitbull 420 0", "MatchIDs p-pitbull 420 100", "MatchIDs p-pitbull 440 0"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %q, want %q", f.calls, want)
	}
	if got := count(t, conn, `SELECT COUNT(*) FROM player_matches`); got != 370 {
		t.Errorf("player_matches has %d rows, want 370", got)
	}
}

func TestDiscoverMatchesIncrementalInterrupted(t *testing.T) {
	f := &fakeRiot{ids: map[string][]string{"p-pitbull/420": matchIDs(1250, 250)}}
	in, conn := newIngester(t, f)
	link(t, conn, "Pitbull", "p-pitbull")
	if _, err := in.DiscoverMatches(t.Context()); err != nil {
		t.Fatal(err)
	}

	// 250 new games; the run paging them fails on the second page.
	f.ids["p-pitbull/420"] = append(matchIDs(1500, 250), f.ids["p-pitbull/420"]...)
	f.fail = map[string]error{"MatchIDs p-pitbull 420 100": errServer}
	if n, err := in.DiscoverMatches(t.Context()); err != nil || n != 0 {
		t.Fatalf("interrupted DiscoverMatches() = %d, %v; want 0, nil", n, err)
	}

	// The next run pages from the top again, down to the stored history.
	f.fail, f.calls = nil, nil
	n, err := in.DiscoverMatches(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 250 {
		t.Errorf("DiscoverMatches() = %d, want 250", n)
	}
	want := []string{
		"MatchIDs p-pitbull 420 0", "MatchIDs p-pitbull 420 100", "MatchIDs p-pitbull 420 200",
		"MatchIDs p-pitbull 440 0",
	}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %q, want %q", f.calls, want)
	}
	if got := count(t, conn, `SELECT COUNT(*) FROM player_matches`); got != 500 {
		t.Errorf("player_matches has %d rows, want 500", got)
	}
}

func TestFetchMatches(t *testing.T) {
	start := time.Date(2026, 11, 30, 22, 15, 0, 0, time.UTC)
	f := &fakeRiot{
		matches: map[string]json.RawMessage{
			"BR1_100": matchJSON(t, "BR1_100", riot.QueueRankedSolo, start, 1814, false),
			"BR1_99":  matchJSON(t, "BR1_99", riot.QueueRankedFlex, start.Add(-time.Hour), 210, true),
			"BR1_8":   json.RawMessage(`{"info":{"queueId":"solo"}}`),
			// BR1_7 is missing: Riot answers 404.
		},
		fail: map[string]error{"Match BR1_9": errServer},
	}
	in, conn := newIngester(t, f)
	link(t, conn, "Pitbull", "p-pitbull")
	link(t, conn, "Bigode", "p-bigode")
	link(t, conn, "Jovi", "p-jovi")
	exec(t, conn, `UPDATE roster_entries SET status = 'pending'
		WHERE player_id = (SELECT id FROM players WHERE nickname = 'Jovi')`)
	for _, pm := range []struct {
		puuid, matchID string
		queue          int
	}{
		{"p-pitbull", "BR1_7", 420},
		{"p-pitbull", "BR1_8", 420},
		{"p-pitbull", "BR1_9", 420}, // Riot keeps failing: skipped
		{"p-jovi", "BR1_110", 420},  // pending player: never fetched
		{"p-gone", "BR1_120", 420},  // no player holds this PUUID: never fetched
		{"p-pitbull", "BR1_99", 440},
		{"p-pitbull", "BR1_100", 420},
		{"p-bigode", "BR1_100", 420}, // shared game: fetched once
		{"p-pitbull", "BR1_50", 420}, // already stored
	} {
		exec(t, conn, `INSERT INTO player_matches (puuid, match_id, queue_id) VALUES (?, ?, ?)`,
			pm.puuid, pm.matchID, pm.queue)
	}
	exec(t, conn, `INSERT INTO riot_matches (match_id, queue_id, game_start, game_duration, remake, data, fetched_at)
		VALUES ('BR1_50', 420, '2026-11-01T00:00:00Z', 1500, 0, x'00', '2026-11-01T01:00:00Z')`)

	n, err := in.FetchMatches(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("FetchMatches() = %d, want 2", n)
	}
	want := []string{"Match BR1_100", "Match BR1_99", "Match BR1_9", "Match BR1_8", "Match BR1_7"} // numeric order, newest first
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %q, want %q", f.calls, want)
	}

	tests := []struct {
		matchID  string
		queue    int
		start    string
		duration int
		remake   bool
	}{
		{"BR1_100", 420, "2026-11-30T22:15:00Z", 1814, false},
		{"BR1_99", 440, "2026-11-30T21:15:00Z", 210, true},
	}
	for _, tt := range tests {
		t.Run(tt.matchID, func(t *testing.T) {
			var (
				queue, duration int
				remake          bool
				start, fetched  string
				data            []byte
			)
			if err := conn.QueryRowContext(t.Context(), `
				SELECT queue_id, game_start, game_duration, remake, data, fetched_at
				FROM riot_matches WHERE match_id = ?`, tt.matchID,
			).Scan(&queue, &start, &duration, &remake, &data, &fetched); err != nil {
				t.Fatal(err)
			}
			if queue != tt.queue || start != tt.start || duration != tt.duration || remake != tt.remake || fetched != nowRFC3339 {
				t.Errorf("got %d %s %ds remake=%v fetched %s, want %d %s %ds remake=%v fetched %s",
					queue, start, duration, remake, fetched, tt.queue, tt.start, tt.duration, tt.remake, nowRFC3339)
			}
			zr, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			raw, err := io.ReadAll(zr)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(raw, f.matches[tt.matchID]) {
				t.Error("stored data does not decompress to the raw match JSON")
			}
		})
	}

	if got := count(t, conn, `SELECT COUNT(*) FROM player_matches WHERE match_id = 'BR1_7'`); got != 0 {
		t.Errorf("404 match still in player_matches (%d rows)", got)
	}
	if got := count(t, conn, `SELECT COUNT(*) FROM player_matches WHERE match_id = 'BR1_8'`); got != 1 {
		t.Errorf("unreadable match dropped from player_matches, want it kept for a retry")
	}

	// Only the failing and the unreadable matches are left to fetch.
	f.calls = nil
	if n, err = in.FetchMatches(t.Context()); err != nil || n != 0 {
		t.Errorf("second FetchMatches() = %d, %v; want 0, nil", n, err)
	}
	if want := []string{"Match BR1_9", "Match BR1_8"}; !slices.Equal(f.calls, want) {
		t.Errorf("second run calls = %q, want %q", f.calls, want)
	}
}

func TestRun(t *testing.T) {
	tables := []string{"rank_snapshots", "match_backfills", "player_matches", "riot_matches"}
	tests := []struct {
		name     string
		cancel   bool
		fail     map[string]error
		wantErr  error
		wantRows []int // per table, in order
	}{
		{
			name:     "complete",
			wantRows: []int{1, 2, 2, 2},
		},
		{
			name:     "not found is skipped",
			fail:     map[string]error{"MatchIDs p-pitbull 420 0": riot.ErrNotFound},
			wantRows: []int{1, 1, 0, 0},
		},
		{
			name:     "failing rank is skipped",
			fail:     map[string]error{"LeagueEntries p-pitbull": errServer},
			wantRows: []int{0, 2, 2, 2},
		},
		{
			name:     "failing match is skipped",
			fail:     map[string]error{"Match BR1_2": errServer},
			wantRows: []int{1, 2, 2, 1},
		},
		{
			name:     "rejected key aborts",
			fail:     map[string]error{"MatchIDs p-pitbull 420 0": errRejected},
			wantErr:  errRejected,
			wantRows: []int{1, 0, 0, 0},
		},
		{
			name:     "rate limit aborts",
			fail:     map[string]error{"MatchIDs p-pitbull 420 0": errRateLimited},
			wantErr:  errRateLimited,
			wantRows: []int{1, 0, 0, 0},
		},
		{
			name:     "canceled context aborts",
			cancel:   true,
			wantErr:  context.Canceled,
			wantRows: []int{0, 0, 0, 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start := time.Date(2026, 11, 30, 22, 15, 0, 0, time.UTC)
			f := &fakeRiot{
				accounts: map[string]riot.Account{"pitbull#cat": {PUUID: "p-pitbull", GameName: "pitbull", TagLine: "cat"}},
				entries: map[string][]riot.LeagueEntry{"p-pitbull": {
					{QueueType: "RANKED_SOLO_5x5", Tier: "MASTER", Rank: "I", LeaguePoints: 46, Wins: 433, Losses: 440},
				}},
				ids: map[string][]string{"p-pitbull/420": {"BR1_2", "BR1_1"}},
				matches: map[string]json.RawMessage{
					"BR1_2": matchJSON(t, "BR1_2", riot.QueueRankedSolo, start, 1814, false),
					"BR1_1": matchJSON(t, "BR1_1", riot.QueueRankedSolo, start.Add(-time.Hour), 1500, false),
				},
				fail: tt.fail,
			}
			in, conn := newIngester(t, f)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.cancel {
				cancel()
			}

			err := in.Run(ctx)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Run() = %v, want %v", err, tt.wantErr)
			}
			for i, table := range tables {
				if got := count(t, conn, `SELECT COUNT(*) FROM `+table); got != tt.wantRows[i] {
					t.Errorf("%s has %d rows, want %d", table, got, tt.wantRows[i])
				}
			}
			if tt.wantErr != nil && slices.ContainsFunc(f.calls, func(c string) bool { return strings.HasPrefix(c, "Match ") }) {
				t.Error("fetched match details after an aborting error")
			}
		})
	}
}

func TestRejectedPUUIDIsRelinked(t *testing.T) {
	// Riot answers 400 for a PUUID encrypted by another application's key.
	errBadPUUID := fmt.Errorf("%w: status 400", riot.ErrBadRequest)
	tests := []struct {
		name string
		fail map[string]error
	}{
		{"rank", map[string]error{"LeagueEntries p-old": errBadPUUID}},
		{"match ids", map[string]error{"MatchIDs p-old 420 0": errBadPUUID, "MatchIDs p-old 440 0": errBadPUUID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeRiot{
				accounts: map[string]riot.Account{"pitbull#cat": {PUUID: "p-pitbull", GameName: "pitbull", TagLine: "cat"}},
				fail:     tt.fail,
			}
			in, conn := newIngester(t, f)
			link(t, conn, "Pitbull", "p-old")
			puuid := func() string {
				t.Helper()
				var puuid string
				if err := conn.QueryRowContext(t.Context(),
					`SELECT COALESCE(puuid, '') FROM players WHERE nickname = 'Pitbull'`).Scan(&puuid); err != nil {
					t.Fatal(err)
				}
				return puuid
			}

			if err := in.Run(t.Context()); err != nil {
				t.Fatalf("Run() = %v, want the rejected PUUID skipped", err)
			}
			if got := puuid(); got != "" {
				t.Fatalf("PUUID after a 400 = %q, want unlinked", got)
			}

			f.calls = nil
			if err := in.Run(t.Context()); err != nil {
				t.Fatal(err)
			}
			if got := puuid(); got != "p-pitbull" {
				t.Errorf("PUUID after the next run = %q, want p-pitbull", got)
			}
			for _, c := range []string{"AccountByRiotID pitbull#cat", "LeagueEntries p-pitbull", "MatchIDs p-pitbull 420 0"} {
				if !slices.Contains(f.calls, c) {
					t.Errorf("next run calls = %q, want %q among them", f.calls, c)
				}
			}
		})
	}
}

func TestCollectsCurrentSeasonOnly(t *testing.T) {
	f := &fakeRiot{accounts: map[string]riot.Account{
		"pitbull#cat":       {PUUID: "p-pitbull", GameName: "pitbull", TagLine: "cat"},
		"joão bigode#garen": {PUUID: "p-bigode", GameName: "João Bigode", TagLine: "GAREN"},
	}}
	in, conn := newIngester(t, f)
	link(t, conn, "Jovi", "p-jovi")
	exec(t, conn, `INSERT INTO player_matches (puuid, match_id, queue_id) VALUES ('p-jovi', 'BR1_90', 420)`)

	// The next season drops Pitbull, not linked yet, and Jovi, with a match
	// still to fetch.
	next, err := league.ReadSeedFile(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	next.Slug, next.Name = "2027-28", "Rakuzan League 2027/28"
	for i := range next.Teams {
		roster := next.Teams[i].Roster[:0]
		for _, p := range next.Teams[i].Roster {
			if p.Nickname != "Pitbull" && p.Nickname != "Jovi" {
				roster = append(roster, p)
			}
		}
		next.Teams[i].Roster = roster
	}
	if err := next.Apply(t.Context(), conn, false); err != nil {
		t.Fatal(err)
	}

	if err := in.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.calls, "AccountByRiotID joão bigode#garen") {
		t.Errorf("calls = %q, want Bigode looked up", f.calls)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "pitbull") || strings.Contains(c, "p-jovi") || c == "Match BR1_90" {
			t.Errorf("call %q for a player of the previous season only", c)
		}
	}
}

func TestCollectsApprovedFreeAgents(t *testing.T) {
	f := &fakeRiot{accounts: map[string]riot.Account{}}
	in, conn := newIngester(t, f)
	exec(t, conn, `UPDATE players SET riot_game_name = NULL, riot_tag_line = NULL`)
	exec(t, conn, `INSERT INTO seasons (id, slug, name, timezone) VALUES (0, '2025-26', 'Old', 'America/Sao_Paulo')`)
	current := count(t, conn, `SELECT max(id) FROM seasons`)

	tests := []struct {
		nickname  string
		season    int
		status    string
		collected bool
	}{
		{"Pending", current, "pending", false},
		{"Approved", current, "approved", true},
		{"Rejected", current, "rejected", false},
		{"Signed", current, "signed", true},
		{"Old", 0, "approved", false}, // a free agent of an older season
	}
	for _, tt := range tests {
		f.accounts[strings.ToLower(tt.nickname)+"#fa1"] = riot.Account{PUUID: "p-" + tt.nickname, GameName: tt.nickname, TagLine: "FA1"}
		exec(t, conn, `INSERT INTO players (nickname, riot_game_name, riot_tag_line) VALUES (?, lower(?), 'fa1')`, tt.nickname, tt.nickname)
		exec(t, conn, `INSERT INTO free_agents (season_id, player_id, status, created_at)
			SELECT ?, id, ?, ? FROM players WHERE nickname = ?`, tt.season, tt.status, nowRFC3339, tt.nickname)
	}

	if _, err := in.LinkAccounts(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.nickname, func(t *testing.T) {
			looked := slices.Contains(f.calls, "AccountByRiotID "+strings.ToLower(tt.nickname)+"#fa1")
			linked := count(t, conn, `SELECT count(*) FROM players WHERE nickname = ? AND puuid IS NOT NULL`, tt.nickname) == 1
			if looked != tt.collected || linked != tt.collected {
				t.Errorf("looked up %v, linked %v; want %v", looked, linked, tt.collected)
			}
		})
	}
}

// playedMatchJSON builds a finished match-v5 detail in which every PUUID
// played 30 minutes.
func playedMatchJSON(t *testing.T, queue int, start time.Time, puuids ...string) json.RawMessage {
	t.Helper()
	participants := make([]map[string]any, len(puuids))
	for i, p := range puuids {
		participants[i] = map[string]any{"puuid": p, "participantId": i + 1, "teamId": 100 + 100*(i%2),
			"teamPosition": "MIDDLE", "timePlayed": 1800}
	}
	raw, err := json.Marshal(map[string]any{"info": map[string]any{
		"queueId": queue, "gameStartTimestamp": start.UnixMilli(), "gameDuration": 1800,
		"endOfGameResult": "GameComplete", "participants": participants,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestFetchTimelines(t *testing.T) {
	start := time.Date(2026, 11, 30, 22, 0, 0, 0, time.UTC)
	timeline := json.RawMessage(`{"info":{"frameInterval":60000,"frames":[]}}`)
	f := &fakeRiot{
		matches: map[string]json.RawMessage{
			"BR1_3": playedMatchJSON(t, riot.QueueRankedSolo, start, "p-pitbull", "p-bigode"),
			"BR1_2": playedMatchJSON(t, riot.QueueRankedFlex, start.Add(-time.Hour), "p-pitbull"),
			"BR1_1": playedMatchJSON(t, riot.QueueRankedSolo, start.Add(-2*time.Hour), "p-pitbull"),
			"BR1_9": playedMatchJSON(t, 0, start.Add(-48*time.Hour), "p-pitbull", "p-bigode"),
		},
		timelines: map[string]json.RawMessage{"BR1_3": timeline, "BR1_9": timeline, "BR1_1": timeline},
		// BR1_2 has no timeline: Riot answers 404.
		fail: map[string]error{"Timeline BR1_1": errServer},
	}
	in, conn := newIngester(t, f)
	link(t, conn, "Pitbull", "p-pitbull")
	link(t, conn, "Bigode", "p-bigode")
	for _, pm := range []struct {
		puuid, matchID string
		queue          int
	}{
		{"p-pitbull", "BR1_3", 420}, {"p-bigode", "BR1_3", 420}, {"p-pitbull", "BR1_2", 440},
		{"p-pitbull", "BR1_1", 420}, {"p-pitbull", "BR1_9", 0}, {"p-bigode", "BR1_9", 0},
	} {
		exec(t, conn, `INSERT INTO player_matches (puuid, match_id, queue_id) VALUES (?, ?, ?)`, pm.puuid, pm.matchID, pm.queue)
	}
	if _, err := in.FetchMatches(t.Context()); err != nil {
		t.Fatal(err)
	}
	// A one-player refresh derives that player's detail rows only.
	one := *in
	if err := conn.QueryRow(`SELECT id FROM players WHERE nickname = 'Bigode'`).Scan(&one.only); err != nil {
		t.Fatal(err)
	}
	if n, err := one.DeriveGames(t.Context()); err != nil || n != 2 {
		t.Fatalf("DeriveGames() for Bigode = %d, %v; want his 2 detail rows", n, err)
	}
	if n, err := in.DeriveGames(t.Context()); err != nil || n != 4 {
		t.Fatalf("DeriveGames() = %d, %v; want the 4 detail rows left", n, err)
	}

	f.calls = nil
	n, err := in.FetchTimelines(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("FetchTimelines() = %d, want 3 (BR1_1 failed)", n)
	}
	// The championship game first, then ranked newest first; shared games once.
	want := []string{"Timeline BR1_9", "Timeline BR1_3", "Timeline BR1_2", "Timeline BR1_1"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls = %q, want %q", f.calls, want)
	}
	if got := count(t, conn, `SELECT COUNT(*) FROM card_timelines WHERE data IS NOT NULL`); got != 4 {
		t.Errorf("%d timeline rows, want 4 (BR1_3 and BR1_9 for both players)", got)
	}
	if got := count(t, conn, `SELECT COUNT(*) FROM card_timelines WHERE match_id = 'BR1_2' AND data IS NULL`); got != 1 {
		t.Errorf("BR1_2 has %d NULL rows, want 1: Riot has no timeline, never ask again", got)
	}

	// Only the failed one is asked again; a rejected key ends the run.
	f.calls, f.fail = nil, map[string]error{"Timeline BR1_1": errRejected}
	if _, err := in.FetchTimelines(t.Context()); !errors.Is(err, riot.ErrKeyRejected) {
		t.Errorf("FetchTimelines() with a rejected key = %v, want %v", err, riot.ErrKeyRejected)
	}
	if want := []string{"Timeline BR1_1"}; !slices.Equal(f.calls, want) {
		t.Errorf("second run calls = %q, want %q", f.calls, want)
	}
}
