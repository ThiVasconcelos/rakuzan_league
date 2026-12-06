package ingest

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// storeMatch stores a gzipped match-v5 detail naming puuids, as Riot
// does: in metadata.participants and once per info.participants entry
// with the Riot ID the account had at the time.
func storeMatch(t *testing.T, conn *sql.DB, id string, puuids ...string) {
	t.Helper()
	participants := make([]map[string]any, len(puuids))
	for i, puuid := range puuids {
		participants[i] = map[string]any{"puuid": puuid, "riotIdGameName": "name of " + puuid, "riotIdTagline": "BR1"}
	}
	raw, err := json.Marshal(map[string]any{
		"metadata": map[string]any{"matchId": id, "participants": puuids},
		"info":     map[string]any{"queueId": riot.QueueRankedSolo, "gameStartTimestamp": 1764540900123, "participants": participants},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := gzipBytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, conn, `INSERT INTO riot_matches (match_id, queue_id, game_start, game_duration, remake, data, fetched_at)
		VALUES (?, 420, '2026-11-30T22:15:00Z', 1800, 0, ?, ?)`, id, data, nowRFC3339)
}

// matchDetail returns the stored detail of a match, decompressed.
func matchDetail(t *testing.T, conn *sql.DB, id string) []byte {
	t.Helper()
	var data []byte
	if err := conn.QueryRowContext(t.Context(), `SELECT data FROM riot_matches WHERE match_id = ?`, id).Scan(&data); err != nil {
		t.Fatal(err)
	}
	raw, err := gunzipBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// puuidRows are the rows keyed by a PUUID in the tables the re-key moves,
// as "table: n" lines, so a test compares one string.
func puuidRows(t *testing.T, conn *sql.DB, puuid string) string {
	t.Helper()
	tx, err := conn.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	tables, err := puuidTables(t.Context(), tx)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, table := range tables {
		var n int
		if err := tx.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM "`+table+`" WHERE puuid = ?`, puuid).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			fmt.Fprintf(&b, "%s: %d\n", table, n)
		}
	}
	return b.String()
}

// seedOldPUUID gives Pitbull the PUUID p-old with rows in every table a
// re-key moves, plus three stored matches: his own game with Bigode, a
// game of Bigode's he is in but has no row for yet, and one he is not in.
func seedOldPUUID(t *testing.T, conn *sql.DB) {
	t.Helper()
	link(t, conn, "Pitbull", "p-old")
	link(t, conn, "Bigode", "p-bigode")
	storeMatch(t, conn, "BR1_1", "p-old", "p-bigode", "p-2", "p-3")
	storeMatch(t, conn, "BR1_2", "p-bigode", "p-old", "p-2", "p-3")
	storeMatch(t, conn, "BR1_3", "p-bigode", "p-2", "p-3", "p-4")
	exec(t, conn, `INSERT INTO player_matches (puuid, match_id, queue_id) VALUES
		('p-old', 'BR1_1', 420), ('p-bigode', 'BR1_1', 420), ('p-bigode', 'BR1_2', 420), ('p-bigode', 'BR1_3', 420)`)
	exec(t, conn, `INSERT INTO match_backfills (puuid, queue_id, completed_at) VALUES ('p-old', 420, ?), ('p-old', 440, ?)`,
		nowRFC3339, nowRFC3339)
	exec(t, conn, `INSERT INTO rank_snapshots (puuid, queue_type, tier, division, league_points, wins, losses, taken_at) VALUES
		('p-old', 'RANKED_SOLO_5x5', 'MASTER', 'I', 46, 433, 440, '2026-12-01T00:00:00Z'),
		('p-old', 'RANKED_SOLO_5x5', 'MASTER', 'I', 66, 434, 440, '2026-12-02T00:00:00Z')`)
	exec(t, conn, `INSERT INTO card_games (puuid, match_id, version, queue_id, usable) VALUES ('p-old', 'BR1_1', 1, 420, 0)`)
	exec(t, conn, `INSERT INTO card_game_details (puuid, match_id, version, stats) VALUES ('p-old', 'BR1_1', 1, '{}')`)
	exec(t, conn, `INSERT INTO card_timelines (puuid, match_id, version, data) VALUES ('p-old', 'BR1_1', 1, NULL)`)
	exec(t, conn, `INSERT INTO users (id, discord_id, name, created_at, last_login_at) VALUES (1, 'd1', 'President', ?, ?)`,
		nowRFC3339, nowRFC3339)
	exec(t, conn, `INSERT INTO riot_id_requests (player_id, team_id, user_id, riot_game_name, riot_tag_line, puuid, status, created_at)
		SELECT p.id, t.id, 1, 'pitbull', 'cat', 'p-old', 'approved', ? FROM players p, teams t WHERE p.nickname = 'Pitbull' AND t.tag = 'KONO'`,
		nowRFC3339)
}

func TestPUUIDTables(t *testing.T) {
	_, conn := newIngester(t, &fakeRiot{})
	tx, err := conn.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	tables, err := puuidTables(t.Context(), tx)
	if err != nil {
		t.Fatal(err)
	}
	// The tables of the shipped migrations; one a later migration adds is
	// listed too, never players.
	for _, want := range []string{"card_game_details", "card_games", "card_timelines", "match_backfills",
		"player_matches", "rank_snapshots", "riot_id_requests", "series_game_players"} {
		if !slices.Contains(tables, want) {
			t.Errorf("puuidTables() = %q, want %q among them", tables, want)
		}
	}
	if slices.Contains(tables, "players") {
		t.Errorf("puuidTables() = %q, want players left out", tables)
	}
}

func TestStoreAccountRekeys(t *testing.T) {
	in, conn := newIngester(t, &fakeRiot{})
	seedOldPUUID(t, conn)
	// A row the new PUUID already has: the old one is dropped, not moved.
	exec(t, conn, `INSERT INTO rank_snapshots (puuid, queue_type, tier, division, league_points, wins, losses, taken_at) VALUES
		('p-new', 'RANKED_SOLO_5x5', 'MASTER', 'I', 70, 435, 440, '2026-12-02T00:00:00Z')`)
	untouched := matchDetail(t, conn, "BR1_3")
	var p player
	if err := conn.QueryRowContext(t.Context(),
		`SELECT id, nickname, riot_game_name, riot_tag_line, puuid FROM players WHERE nickname = 'Pitbull'`,
	).Scan(&p.id, &p.nickname, &p.gameName, &p.tagLine, &p.puuid); err != nil {
		t.Fatal(err)
	}
	acc := riot.Account{PUUID: "p-new", GameName: "Pitbull", TagLine: "CAT"}

	wantRows := "card_game_details: 1\ncard_games: 1\ncard_timelines: 1\nmatch_backfills: 2\n" +
		"player_matches: 1\nrank_snapshots: 2\nriot_id_requests: 1\n"
	for _, pass := range []string{"re-key", "again"} { // the second changes nothing
		if err := in.storeAccount(t.Context(), p, acc); err != nil {
			t.Fatalf("%s: %v", pass, err)
		}
		var puuid, riotID string
		if err := conn.QueryRowContext(t.Context(),
			`SELECT puuid, riot_game_name || '#' || riot_tag_line FROM players WHERE id = ?`, p.id).Scan(&puuid, &riotID); err != nil {
			t.Fatal(err)
		}
		if puuid != "p-new" || riotID != "Pitbull#CAT" {
			t.Errorf("%s: player = %s %s, want p-new Pitbull#CAT", pass, puuid, riotID)
		}
		if got := puuidRows(t, conn, "p-old"); got != "" {
			t.Errorf("%s: rows left at p-old:\n%s", pass, got)
		}
		if got := puuidRows(t, conn, "p-new"); got != wantRows {
			t.Errorf("%s: rows at p-new:\n%swant:\n%s", pass, got, wantRows)
		}
		var lp int
		if err := conn.QueryRowContext(t.Context(), `SELECT league_points FROM rank_snapshots
			WHERE puuid = 'p-new' AND taken_at = '2026-12-02T00:00:00Z'`).Scan(&lp); err != nil || lp != 70 {
			t.Errorf("%s: colliding snapshot = %d LP, %v; want the new PUUID's 70 kept", pass, lp, err)
		}
		for _, id := range []string{"BR1_1", "BR1_2"} {
			raw := matchDetail(t, conn, id)
			if bytes.Contains(raw, []byte("p-old")) || bytes.Count(raw, []byte(`"p-new"`)) != 2 {
				t.Errorf("%s: %s detail = %s, want p-old rewritten to p-new twice", pass, id, raw)
			}
		}
		if raw := matchDetail(t, conn, "BR1_3"); !bytes.Equal(raw, untouched) {
			t.Errorf("%s: a match without the PUUID was rewritten", pass)
		}
	}
}

// TestRunKeyChangeVsAccountChange runs a collection after Riot starts
// rejecting Pitbull's PUUID (a key change: his rows are re-keyed, unless
// the Riot ID no longer resolves or still answers the same PUUID, when the
// row keeps it) and after his Riot ID changed to another account's (the
// seed drops the PUUID first: the new account is linked and the old one's
// rows stay).
func TestRunKeyChangeVsAccountChange(t *testing.T) {
	errBadPUUID := fmt.Errorf("%w: status 400", riot.ErrBadRequest)
	newAccount := map[string]riot.Account{"pitbull#cat": {PUUID: "p-new", GameName: "pitbull", TagLine: "cat"}}
	tests := []struct {
		name     string
		fail     map[string]error
		accounts map[string]riot.Account
		setup    string // SQL run before the collection
		want     string // Pitbull's PUUID after the run
		rekeyed  bool
	}{
		{
			name:     "key change on rank",
			fail:     map[string]error{"LeagueEntries p-old": errBadPUUID},
			accounts: newAccount,
			want:     "p-new",
			rekeyed:  true,
		},
		{
			name:     "key change on match ids",
			fail:     map[string]error{"MatchIDs p-old 420 0": errBadPUUID},
			accounts: newAccount,
			want:     "p-new",
			rekeyed:  true,
		},
		{
			name:     "account change",
			accounts: map[string]riot.Account{"pit#two": {PUUID: "p-new", GameName: "pit", TagLine: "two"}},
			setup:    `UPDATE players SET riot_game_name = 'pit', riot_tag_line = 'two', puuid = NULL WHERE nickname = 'Pitbull'`,
			want:     "p-new",
		},
		{
			// The player renamed: the rejected PUUID stays on the row, never
			// NULLed, and the run goes on.
			name: "riot id no longer resolves",
			fail: map[string]error{"LeagueEntries p-old": errBadPUUID, "AccountByRiotID pitbull#cat": riot.ErrNotFound},
			want: "p-old",
		},
		{
			name:     "same puuid answered",
			fail:     map[string]error{"LeagueEntries p-old": errBadPUUID},
			accounts: map[string]riot.Account{"pitbull#cat": {PUUID: "p-old", GameName: "pitbull", TagLine: "cat"}},
			want:     "p-old",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeRiot{accounts: tt.accounts, fail: tt.fail}
			in, conn := newIngester(t, f)
			seedOldPUUID(t, conn)
			oldRows := puuidRows(t, conn, "p-old")
			if tt.setup != "" {
				exec(t, conn, tt.setup)
			}

			if err := in.Run(t.Context()); err != nil {
				t.Fatalf("Run() = %v", err)
			}
			var puuid string
			if err := conn.QueryRowContext(t.Context(),
				`SELECT COALESCE(puuid, '') FROM players WHERE nickname = 'Pitbull'`).Scan(&puuid); err != nil {
				t.Fatal(err)
			}
			if puuid != tt.want {
				t.Errorf("PUUID after the run = %q, want %s", puuid, tt.want)
			}
			left, rewritten := puuidRows(t, conn, "p-old"), !bytes.Contains(matchDetail(t, conn, "BR1_1"), []byte("p-old"))
			if tt.rekeyed && (left != "" || !rewritten) {
				t.Errorf("rows left at p-old:\n%smatch rewritten: %t; want every row and match re-keyed", left, rewritten)
			}
			if !tt.rekeyed && (left != oldRows || rewritten) {
				t.Errorf("rows at p-old:\n%smatch rewritten: %t; want the old account's rows kept:\n%s", left, rewritten, oldRows)
			}
			// The pass that hit the 400 skips the rest of the player's work;
			// a re-keyed player is never unlinked, so the next run collects
			// the PUUID the row holds and nothing else.
			if tt.rekeyed && slices.Contains(f.calls, "MatchIDs p-old 440 0") {
				t.Error("paged the rejected PUUID after the re-key")
			}
			f.calls = nil
			if err := in.Run(t.Context()); err != nil {
				t.Fatalf("next Run() = %v", err)
			}
			for _, c := range []string{"LeagueEntries %s", "MatchIDs %s 420 0", "MatchIDs %s 440 0"} {
				if c = fmt.Sprintf(c, tt.want); !slices.Contains(f.calls, c) {
					t.Errorf("next run calls = %q, want %q among them", f.calls, c)
				}
			}
			other := map[string]string{"p-new": "p-old", "p-old": "p-new"}[tt.want]
			if slices.ContainsFunc(f.calls, func(c string) bool { return strings.Contains(c, other) }) {
				t.Errorf("next run calls = %q, want none about %s", f.calls, other)
			}
		})
	}
}
