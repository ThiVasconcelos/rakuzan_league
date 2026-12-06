package stats

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func exec(t *testing.T, conn *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := conn.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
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

func gz(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// storeMatch stores a match detail played at start, with player_matches
// rows for puuids.
func storeMatch(t *testing.T, conn *sql.DB, id string, queue int, start time.Time, detail []byte, puuids ...string) {
	t.Helper()
	exec(t, conn, `INSERT INTO riot_matches (match_id, queue_id, game_start, game_duration, remake, data, fetched_at)
		VALUES (?, ?, ?, 1800, 0, ?, '')`, id, queue, start.UTC().Format(time.RFC3339), gz(t, detail))
	for _, p := range puuids {
		exec(t, conn, `INSERT INTO player_matches (puuid, match_id, queue_id) VALUES (?, ?, ?)`, p, id, queue)
	}
}

// cardGame stores a card_games row; a nil position is an unusable row.
func cardGame(t *testing.T, conn *sql.DB, puuid, matchID string, queue int, position *string, kp float64) {
	t.Helper()
	usable := position != nil
	if !usable {
		exec(t, conn, `INSERT INTO card_games (puuid, match_id, version, queue_id, usable) VALUES (?, ?, 1, ?, 0)`,
			puuid, matchID, queue)
		return
	}
	exec(t, conn, `INSERT INTO card_games (puuid, match_id, version, queue_id, usable, position, champion_id,
			champion_name, win, time_played, kills, deaths, assists, cs, penta_kills, kill_participation,
			cs_per_min, damage_share, cs_at_10, takedowns_per_min)
		VALUES (?, ?, 1, ?, 1, ?, 62, 'MonkeyKing', 1, 1800, 5, 2, 7, 240, 0, ?, 8, 0.24, 78, 0.4)`,
		puuid, matchID, queue, *position, kp)
}

var mid, top = ptr("mid"), ptr("top")

func TestSync(t *testing.T) {
	conn := openDB(t)
	start := time.Date(2026, 11, 30, 22, 0, 0, 0, time.UTC)
	storeMatch(t, conn, "BR1_1", 420, start, matchFixture(t, detailExtra), "p-0", "p-1", "p-9")
	storeMatch(t, conn, "BR1_2", 420, start.Add(time.Hour), []byte(`not json`), "p-0")
	cardGame(t, conn, "p-0", "BR1_1", 420, top, 0.5)
	cardGame(t, conn, "p-1", "BR1_1", 420, ptr("jungle"), 0.5)
	cardGame(t, conn, "p-9", "BR1_1", 420, nil, 0) // never played: unusable
	cardGame(t, conn, "p-0", "BR1_2", 420, top, 0.5)

	n, err := Sync(t.Context(), conn, []string{"p-1"}, time.Time{})
	if err != nil || n != 1 {
		t.Fatalf("Sync(p-1) = %d, %v; want 1 row", n, err)
	}
	if n, err = Sync(t.Context(), conn, nil, time.Time{}); err != nil || n != 2 {
		t.Fatalf("Sync(all) = %d, %v; want the 2 rows left", n, err)
	}
	if n, err = Sync(t.Context(), conn, nil, time.Time{}); err != nil || n != 0 {
		t.Fatalf("second Sync = %d, %v; want nothing pending", n, err)
	}
	var stats string
	if err := conn.QueryRow(`SELECT stats FROM card_game_details WHERE puuid = 'p-0' AND match_id = 'BR1_1'`).Scan(&stats); err != nil {
		t.Fatal(err)
	}
	var got map[string]float64
	if err := json.Unmarshal([]byte(stats), &got); err != nil {
		t.Fatal(err)
	}
	if got["kills"] != 5 || got["soloKills"] != 2 {
		t.Errorf("p-0 BR1_1 stats = %s, want kills 5 and soloKills 2", stats)
	}
	if err := conn.QueryRow(`SELECT stats FROM card_game_details WHERE match_id = 'BR1_2'`).Scan(&stats); err != nil || stats != "{}" {
		t.Errorf("unreadable match stats = %q, %v; want {} so it is not derived again", stats, err)
	}
	if c := count(t, conn, `SELECT COUNT(*) FROM card_game_details WHERE puuid = 'p-9'`); c != 0 {
		t.Error("derived an unusable game")
	}

	// A formula change derives every row again.
	exec(t, conn, `UPDATE card_game_details SET version = 0`)
	if n, err = Sync(t.Context(), conn, nil, time.Time{}); err != nil || n != 3 {
		t.Errorf("Sync after a version bump = %d, %v; want 3", n, err)
	}
}

// A bounded Sync covers the newest games, which the game list shows, even
// when match IDs do not sort by time.
func TestSyncNewestFirst(t *testing.T) {
	conn := openDB(t)
	syncBatch = 1
	t.Cleanup(func() { syncBatch = 100 })
	start := time.Date(2026, 11, 30, 22, 0, 0, 0, time.UTC)
	for i, id := range []string{"BR1_3", "BR1_1", "BR1_2"} { // BR1_3 oldest, BR1_2 newest
		storeMatch(t, conn, id, 420, start.Add(time.Duration(i)*time.Hour), matchFixture(t, nil), "p-0")
		cardGame(t, conn, "p-0", id, 420, top, 0.5)
	}
	want := []string{"BR1_2", "BR1_1", "BR1_3"}
	for i := range want {
		// A past deadline: one batch, one match.
		if _, err := Sync(t.Context(), conn, []string{"p-0"}, time.Now().Add(-time.Second)); err != nil {
			t.Fatal(err)
		}
		var got string
		if err := conn.QueryRow(`SELECT group_concat(match_id, ' ' ORDER BY rowid) FROM card_game_details`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if w := strings.Join(want[:i+1], " "); got != w {
			t.Fatalf("after %d batches: derived %q, want %q", i+1, got, w)
		}
	}
}

// The ranked panel covers the axes games at the card position, with the
// position's references and the latest timelines.
func TestBuildDetailsRanked(t *testing.T) {
	conn := openDB(t)
	exec(t, conn, `INSERT INTO players (id, nickname, puuid) VALUES (1, 'Mid', 'p-0')`)
	start := time.Date(2026, 11, 1, 20, 0, 0, 0, time.UTC)
	detail := matchFixture(t, detailExtra)
	// 16 solo games at mid (the card position: the most played lane), 4 at
	// top and 2 flex games, which another queue's card would count.
	for i := range 22 {
		id, queue, position := fmt.Sprintf("BR1_%d", 100+i), 420, mid
		switch {
		case i >= 20:
			queue = 440
		case i >= 16:
			position = top
		}
		storeMatch(t, conn, id, queue, start.Add(time.Duration(i)*time.Hour), detail, "p-0")
		cardGame(t, conn, "p-0", id, queue, position, 0.5)
	}
	if err := StoreTimeline(t.Context(), conn, "BR1_115", timelineFixture(t)); err != nil {
		t.Fatal(err)
	}
	// 4 of the mid games without a skillshot hit: the champion had none, so
	// their 0 early hits are no sample either; BR1_104 hit later only.
	exec(t, conn, `UPDATE card_games SET skillshots_hit_per_min = CASE WHEN match_id < 'BR1_104' THEN 0 ELSE 1.5 END,
		early_skillshots_hit = CASE WHEN match_id < 'BR1_105' THEN 0 ELSE 3 END`)

	d, err := BuildDetails(t.Context(), conn, 1, Ranked, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != StatusOK || deref(d.Queue) != "solo" || deref(d.Position) != "mid" || d.Games != 16 {
		t.Fatalf("details = %s %s at %s on %d games, want ok solo at mid on 16", d.Status, deref(d.Queue), deref(d.Position), d.Games)
	}
	b := cards.Bench()
	kp, kills := statOf(d, "killParticipation"), statOf(d, "kills")
	if kp.Value != 50 || kp.Games != 16 || kp.Reference == nil ||
		*kp.Reference != round(100*b.Metrics["kill_participation"].Positions["mid"].P50, 1) {
		t.Errorf("killParticipation = %+v, want 50 on 16 games beside the mid p50", kp)
	}
	if kills.Value != 5 || kills.Games != 16 || kills.Reference == nil || *kills.Reference != round(b.Details["kills"]["mid"], 2) {
		t.Errorf("kills = %+v, want 5 on 16 games beside the mid reference", kills)
	}
	if d.Timeline == nil || d.Timeline.Games != 1 {
		t.Errorf("timeline = %+v, want BR1_115's", d.Timeline)
	}
	if hits := statOf(d, keySkillshotsHit); hits.Value != 1.5 || hits.Games != 12 {
		t.Errorf("skillshotsHitPerMin = %+v, want 1.5 on the 12 games with a hit", hits)
	}
	if early := statOf(d, keyEarlySkillshotsHit); early.Value != 3 || early.Games != 12 {
		t.Errorf("earlySkillshotsHit = %+v, want 3 on the 12 games with a hit", early)
	}
}

// The champion filter (docs/players.md, Per-champion view): each champion
// is counted at the position it was played most at in the view, at any
// position — ranked offers it with 10+ games there, the championship view
// with any —, and a pick is measured there: its games, the reference, the
// timeline and the game list at that position. Anything else is
// ErrTooFewChampionGames. Mid A (p-2) has 42 solo games: Wukong 10 at mid;
// Ahri 9 at mid (one with a timeline) and 11 at top (one with a timeline);
// Teemo 6 at mid and 6 at top. Mid is the axes position (25 games). In the
// championship: Wukong (typed) and Ahri (attached, with a timeline) at mid,
// Garen once at top.
func TestChampionFilter(t *testing.T) {
	conn := openDB(t)
	start := time.Date(2026, 12, 12, 21, 0, 0, 0, time.UTC)
	seedLeague(t, conn, start)
	exec(t, conn, `UPDATE series_game_players SET champion_id = 62 WHERE game_id = 1 AND player_id = 1`)
	exec(t, conn, `INSERT INTO series_games (id, series_id, number, match_id, blue_team_id, winner_team_id, duration, played_at)
		VALUES (5, 1, 3, NULL, 1, 1, 1800, ?)`, start.Add(-time.Hour).UTC().Format(time.RFC3339))
	exec(t, conn, `INSERT INTO series_game_players (game_id, player_id, team_id, position, champion_id,
			kills, deaths, assists, cs, gold, damage, vision_score)
		VALUES (5, 1, 1, 'top', 86, 3, 3, 3, 200, 10000, 15000, 20)`)
	i := 0
	for _, s := range []struct {
		n        int
		key      int
		name     string
		position *string
	}{{10, 62, "MonkeyKing", mid}, {9, 103, "Ahri", mid}, {11, 103, "Ahri", top}, {6, 17, "Teemo", mid}, {6, 17, "Teemo", top}} {
		for range s.n {
			id := fmt.Sprintf("BR1_%d", 100+i)
			storeMatch(t, conn, id, 420, start.Add(-time.Duration(i+1)*time.Hour), matchFixture(t, nil), "p-2")
			cardGame(t, conn, "p-2", id, 420, s.position, 0.5)
			exec(t, conn, `UPDATE card_games SET champion_id = ?, champion_name = ? WHERE match_id = ?`, s.key, s.name, id)
			i++
		}
	}
	for _, id := range []string{"BR1_118", "BR1_125"} { // Ahri at mid, Ahri at top
		if err := StoreTimeline(t.Context(), conn, id, timelineFixture(t)); err != nil {
			t.Fatal(err)
		}
	}
	wukong, ahri, garen := cards.ChampionOf(62, ""), cards.ChampionOf(103, ""), cards.ChampionOf(86, "")
	rankedOffers := []ChampionGames{{ahri, "top", 11}, {wukong, "mid", 10}}
	leagueOffers := []ChampionGames{{ahri, "mid", 1}, {garen, "top", 1}, {wukong, "mid", 1}}
	b := cards.Bench()

	tests := []struct {
		view      View
		champion  string
		wantErr   bool
		games     int
		position  string
		timeline  int // games behind the timeline block; 0: none
		champions []ChampionGames
		rows      int // in the game list (limit 20)
	}{
		{Ranked, "", false, 25, "mid", 2, rankedOffers, 20},
		{Ranked, "Ahri", false, 11, "top", 1, rankedOffers, 11}, // 11 at top beats 9 at mid
		{Ranked, "MonkeyKing", false, 10, "mid", 0, rankedOffers, 10},
		{Ranked, "Teemo", true, 0, "", 0, nil, 0}, // 12 games, but 6 at each position
		{Ranked, "Garen", true, 0, "", 0, nil, 0}, // never played in ranked
		{League, "", false, 2, "mid", 1, leagueOffers, 3},
		{League, "MonkeyKing", false, 1, "mid", 0, leagueOffers, 1}, // 1 game is enough
		{League, "Ahri", false, 1, "mid", 1, leagueOffers, 1},
		{League, "Garen", false, 1, "top", 0, leagueOffers, 1}, // off the league position
		{League, "Teemo", true, 0, "", 0, nil, 0},
		{League, "monkeyking", true, 0, "", 0, nil, 0}, // IDs are exact
	}
	for _, tt := range tests {
		t.Run(string(tt.view)+"/"+tt.champion, func(t *testing.T) {
			d, err := BuildDetails(t.Context(), conn, 1, tt.view, "", tt.champion)
			list, listErr := BuildGames(t.Context(), conn, 1, tt.view, MaxGames, 0, "", tt.champion)
			if tt.wantErr {
				if !errors.Is(err, ErrTooFewChampionGames) || !errors.Is(listErr, ErrTooFewChampionGames) {
					t.Fatalf("errors = %v, %v; want ErrTooFewChampionGames from both", err, listErr)
				}
				return
			}
			if err != nil || listErr != nil {
				t.Fatal(err, listErr)
			}
			if d.Status != StatusOK || d.Games != tt.games || deref(d.Position) != tt.position ||
				d.MinChampionGames != tt.view.minChampionGames() {
				t.Errorf("details = %s on %d games at %q (min %d), want ok on %d at %q",
					d.Status, d.Games, deref(d.Position), d.MinChampionGames, tt.games, tt.position)
			}
			if !reflect.DeepEqual(d.Champions, tt.champions) {
				t.Errorf("champions = %+v, want %+v", d.Champions, tt.champions)
			}
			if (tt.champion == "") != (d.Champion == nil) || d.Champion != nil && d.Champion.ID != tt.champion {
				t.Errorf("champion = %+v, want %q", d.Champion, tt.champion)
			}
			if tt.view == Ranked { // the reference of the pick's position
				want := round(100*b.Metrics["kill_participation"].Positions[league.Position(tt.position)].P50, 1)
				if s := statOf(d, "killParticipation"); s.Reference == nil || *s.Reference != want {
					t.Errorf("killParticipation reference = %v, want the %s p50, %v", s.Reference, tt.position, want)
				}
			}
			timeline := 0
			if d.Timeline != nil {
				timeline = d.Timeline.Games
			}
			if timeline != tt.timeline {
				t.Errorf("timeline on %d games, want %d", timeline, tt.timeline)
			}
			if len(list.Games) != tt.rows {
				t.Errorf("%d game rows, want %d", len(list.Games), tt.rows)
			}
			for _, r := range list.Games {
				if tt.champion != "" && (r.Champion.ID != tt.champion || deref(r.Position) != tt.position) {
					t.Errorf("a %s row at %s in the %s list at %s", r.Champion.ID, deref(r.Position), tt.champion, tt.position)
				}
			}
		})
	}
}

// statOf returns the stat with key in d; the zero Stat when d has none.
func statOf(d Details, key string) Stat {
	for _, g := range d.Groups {
		for _, s := range g.Stats {
			if s.Key == key {
				return s
			}
		}
	}
	return Stat{}
}

func TestTimelines(t *testing.T) {
	conn := openDB(t)
	start := time.Date(2026, 11, 1, 20, 0, 0, 0, time.UTC)
	detail := matchFixture(t, nil)
	// p-0: 12 usable ranked games (solo and flex), one unusable newer one, and
	// a championship game; p-1 shares the newest ranked game.
	for i := 1; i <= 12; i++ {
		queue := 420
		if i%3 == 0 {
			queue = 440
		}
		id := fmt.Sprintf("BR1_%d", 100+i)
		puuids := []string{"p-0"}
		if i == 12 {
			puuids = append(puuids, "p-1")
		}
		storeMatch(t, conn, id, queue, start.Add(time.Duration(i)*time.Hour), detail, puuids...)
		cardGame(t, conn, "p-0", id, queue, top, 0.5)
		if i == 12 {
			cardGame(t, conn, "p-1", id, queue, ptr("jungle"), 0.5)
		}
	}
	storeMatch(t, conn, "BR1_150", 420, start.Add(20*time.Hour), detail, "p-0")
	cardGame(t, conn, "p-0", "BR1_150", 420, nil, 0)
	storeMatch(t, conn, "BR1_200", 0, start.Add(-time.Hour), detail, "p-0", "p-5")
	cardGame(t, conn, "p-0", "BR1_200", 0, top, 0.5)
	cardGame(t, conn, "p-5", "BR1_200", 0, top, 0.5)

	pending := func(puuids ...string) []string {
		t.Helper()
		ids, err := PendingTimelines(t.Context(), conn, puuids)
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	want := []string{"BR1_200", "BR1_112", "BR1_111", "BR1_110", "BR1_109", "BR1_108", "BR1_107", "BR1_106",
		"BR1_105", "BR1_104", "BR1_103"}
	if got := pending("p-0", "p-1"); !slices.Equal(got, want) {
		t.Fatalf("pending = %q, want %q", got, want)
	}

	if err := StoreTimeline(t.Context(), conn, "BR1_112", timelineFixture(t)); err != nil {
		t.Fatal(err)
	}
	if err := StoreTimeline(t.Context(), conn, "BR1_111", nil); err != nil { // Riot has none
		t.Fatal(err)
	}
	if err := StoreTimeline(t.Context(), conn, "BR1_110", []byte(`{"info":`)); err == nil {
		t.Error("StoreTimeline(truncated JSON) = nil error")
	}
	if c := count(t, conn, `SELECT COUNT(*) FROM card_timelines WHERE match_id = 'BR1_112' AND data IS NOT NULL`); c != 2 {
		t.Errorf("BR1_112 has %d rows, want one per league account in it (p-0, p-1)", c)
	}
	if c := count(t, conn, `SELECT COUNT(*) FROM card_timelines WHERE match_id = 'BR1_111' AND data IS NULL`); c != 1 {
		t.Errorf("BR1_111 has %d NULL rows, want 1", c)
	}
	if got := pending("p-0", "p-1"); slices.Contains(got, "BR1_112") || slices.Contains(got, "BR1_111") {
		t.Errorf("pending after storing = %q, want BR1_112 and BR1_111 gone", got)
	}

	// The ranked view's timeline block: the latest ranked games that have one.
	got, err := rankedTimelines(t.Context(), conn, "p-0", filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].EarlyTakedowns != 2 {
		t.Errorf("rankedTimelines = %+v, want BR1_112's only", got)
	}

	// An extraction change fetches what is still in scope again.
	exec(t, conn, `UPDATE card_timelines SET version = 0`)
	if got := pending("p-1"); !slices.Equal(got, []string{"BR1_112"}) {
		t.Errorf("pending after a version bump = %q, want [BR1_112]", got)
	}
}

// seedLeague stores a season with teams AAA (blue) and BBB, players 1–3 and
// a series AAA 2–1 BBB with games 1 (typed), 2 (an attached Riot game, p-2
// for player 1) and 4 (beyond the 3 played: ignored), plus a walkover
// series whose game is ignored.
func seedLeague(t *testing.T, conn *sql.DB, start time.Time) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO seasons (id, slug, name, timezone) VALUES (1, 's', 'Season', 'America/Sao_Paulo')`,
		`INSERT INTO teams (id, season_id, tag, name, color) VALUES (1, 1, 'AAA', 'Alpha', '#b8892f'), (2, 1, 'BBB', 'Bravo', '#2e6afe')`,
		`INSERT INTO stages (id, season_id, kind, number, best_of, starts_on) VALUES (1, 1, 'round', 1, 3, '2026-12-07')`,
		`INSERT INTO series (id, stage_id, team_a_id, team_b_id, score_a, score_b) VALUES (1, 1, 1, 2, 2, 1)`,
		`INSERT INTO series (id, stage_id, team_a_id, team_b_id, score_a, score_b, walkover) VALUES (2, 1, 1, 2, 2, 0, 1)`,
		`INSERT INTO players (id, nickname, puuid) VALUES (1, 'Mid A', 'p-2'), (2, 'Mid B', NULL), (3, 'Top A', NULL)`,
	} {
		exec(t, conn, q)
	}
	game := func(id, series, number int, matchID any, winner int, at time.Time) {
		exec(t, conn, `INSERT INTO series_games (id, series_id, number, match_id, blue_team_id, winner_team_id, duration, played_at)
			VALUES (?, ?, ?, ?, 1, ?, 1800, ?)`, id, series, number, matchID, winner, at.UTC().Format(time.RFC3339))
	}
	line := func(game, player, team int, position string, puuid any, kills, cs int, kp any) {
		exec(t, conn, `INSERT INTO series_game_players (game_id, player_id, team_id, position, champion_id, puuid,
				kills, deaths, assists, cs, gold, damage, vision_score, kill_participation, damage_share)
			VALUES (?, ?, ?, ?, 103, ?, ?, 3, 6, ?, 12000, 18000, 30, ?, 0.2)`, game, player, team, position, puuid, kills, cs, kp)
	}
	game(1, 1, 1, nil, 1, start)
	game(2, 1, 2, "BR1_1", 2, start.Add(time.Hour))
	game(3, 1, 4, nil, 1, start.Add(2*time.Hour))
	game(4, 2, 1, nil, 1, start.Add(3*time.Hour))
	line(1, 1, 1, "mid", nil, 4, 240, 0.5)
	line(1, 2, 2, "mid", nil, 2, 210, nil)
	line(1, 3, 1, "top", nil, 1, 200, 0.25)
	line(2, 1, 1, "mid", "p-2", 9, 300, 0.75)
	line(2, 2, 2, "mid", nil, 0, 180, 0.1)
	line(3, 1, 1, "mid", nil, 20, 400, 0.9)
	line(4, 1, 1, "mid", nil, 20, 400, 0.9)
	storeMatch(t, conn, "BR1_1", 0, start.Add(time.Hour), matchFixture(t, nil), "p-2")
	cardGame(t, conn, "p-2", "BR1_1", 0, mid, 0.7)
	if err := StoreTimeline(t.Context(), conn, "BR1_1", timelineFixture(t)); err != nil {
		t.Fatal(err)
	}
}

func TestLeagueGames(t *testing.T) {
	conn := openDB(t)
	start := time.Date(2026, 12, 12, 21, 0, 0, 0, time.UTC)
	seedLeague(t, conn, start)
	if _, err := Sync(t.Context(), conn, nil, time.Time{}); err != nil {
		t.Fatal(err)
	}

	all, err := leagueGames(t.Context(), conn, 1)
	if err != nil {
		t.Fatal(err)
	}
	type line struct {
		player   int64
		position league.Position
		minutes  float64
		kp       float64
		csPerMin float64
		timeline bool
	}
	var (
		lines []line
		got   []game // at mid
	)
	for _, g := range all {
		lines = append(lines, line{g.player, g.position, g.minutes, g.values["killParticipation"], g.values["csPerMin"], g.timeline != nil})
		if g.position == "mid" {
			got = append(got, g)
		}
	}
	slices.SortFunc(lines, func(a, b line) int { return cmp.Or(cmp.Compare(a.player, b.player), cmp.Compare(a.kp, b.kp)) })
	want := []line{
		{1, "mid", 30, 0.5, 8, false}, // typed: per minute over the game's duration
		{1, "mid", 30, 0.7, 8, true},  // attached: its card_games row and timeline
		{2, "mid", 30, 0, 7, false},   // typed, kill participation unknown
		{2, "mid", 30, 0.1, 6, false},
		{3, "top", 30, 0.25, 200.0 / 30, false}, // another position, loaded too
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %+v\nwant  %+v", lines, want)
	}
	for _, g := range got {
		if _, ok := g.values["killParticipation"]; ok && g.player == 2 && g.values["csPerMin"] == 7 {
			t.Error("unknown kill participation read as a value")
		}
	}

	ref := leagueReference(got, 2)(stat{key: "csPerMin", perMin: true})
	if ref != nil {
		t.Errorf("reference with 2 players = %v, want none", *ref)
	}
	ref = leagueReference(got, 3)(stat{key: "csPerMin", perMin: true})
	if ref == nil || *ref != 7.25 {
		t.Errorf("reference = %v, want the league's mean 7.25", ref)
	}
}

func TestGameRows(t *testing.T) {
	conn := openDB(t)
	start := time.Date(2026, 12, 12, 21, 0, 0, 0, time.UTC)
	seedLeague(t, conn, start)
	storeMatch(t, conn, "BR1_9", 440, start.Add(-24*time.Hour), matchFixture(t, map[string]map[string]any{
		"p-2": {"goldEarned": 11000, "totalDamageDealtToChampions": 21000, "visionScore": 25,
			// Never in a row: the Riot ID stored in the match.
			"riotIdGameName": "old name", "riotIdTagline": "OLD"},
	}), "p-2")
	cardGame(t, conn, "p-2", "BR1_9", 440, mid, 0.5)
	storeMatch(t, conn, "BR1_8", 420, start.Add(-48*time.Hour), matchFixture(t, nil), "p-2")
	cardGame(t, conn, "p-2", "BR1_8", 420, mid, 0.5)
	// CS at 10 adds Riot's float jungle CS; the attached game's champion is
	// newer than the embedded table.
	exec(t, conn, `UPDATE card_games SET cs_at_10 = 68.00000008940697 WHERE match_id = 'BR1_9'`)
	exec(t, conn, `UPDATE card_games SET cs_at_10 = 72.40000006556511, champion_id = 9999, champion_name = 'Newchamp'
		WHERE match_id = 'BR1_1'`)
	exec(t, conn, `UPDATE series_game_players SET champion_id = 9999 WHERE game_id = 2 AND player_id = 1`)
	if _, err := Sync(t.Context(), conn, nil, time.Time{}); err != nil {
		t.Fatal(err)
	}

	ranked, err := rankedRows(t.Context(), conn, "p-2", filter{}, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	wantRanked := []GameRow{{
		MatchID: ptr("BR1_9"), Source: "riot", Queue: "flex", PlayedAt: "2026-12-11T21:00:00Z", Duration: 1800,
		Position: mid, Champion: cards.ChampionOf(62, "MonkeyKing"), Win: true, Kills: 5, Deaths: 2, Assists: 7, CS: 240,
		Gold: intp(11000), Damage: intp(21000), VisionScore: intp(25),
		KillParticipation: ptr(50.0), DamageShare: ptr(24.0), CSAt10: ptr(68.0), Badges: []Badge{},
	}}
	if !reflect.DeepEqual(ranked, wantRanked) {
		a, _ := json.Marshal(ranked)
		b, _ := json.Marshal(wantRanked)
		t.Errorf("ranked rows:\ngot  %s\nwant %s", a, b)
	}
	if raw, _ := json.Marshal(ranked); bytes.Contains(raw, []byte("old name")) {
		t.Error("a row carries the Riot ID stored in the match")
	}

	rows, err := leagueRows(t.Context(), conn, 1, 1, filter{}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("%d league rows, want 2 (game 4 of a 2-1 series and the walkover do not count)", len(rows))
	}
	attached, typed := rows[0], rows[1]
	if attached.Source != "riot" || *attached.MatchID != "BR1_1" || attached.Win || attached.Kills != 9 ||
		*attached.KillParticipation != 75 || attached.Timeline == nil || *attached.Timeline.GoldDiff10 != -50 ||
		attached.Series.Game != 2 || attached.Series.Opponent.Tag != "BBB" || *attached.CSAt10 != 72.4 ||
		attached.Champion != (cards.Champion{ID: "Newchamp", Name: "Newchamp"}) {
		a, _ := json.Marshal(attached)
		t.Errorf("attached row = %s", a)
	}
	// Paging: the second ranked row from offset 1, and the totals.
	if second, err := rankedRows(t.Context(), conn, "p-2", filter{}, 1, 1); err != nil || len(second) != 1 || *second[0].MatchID != "BR1_8" {
		t.Errorf("ranked rows from offset 1 = %v, %v, want BR1_8", second, err)
	}
	if n, err := rankedTotal(t.Context(), conn, "p-2", filter{}); err != nil || n != 2 {
		t.Errorf("ranked total = %d, %v, want 2", n, err)
	}
	if n, err := leagueTotal(t.Context(), conn, 1, 1, filter{}); err != nil || n != 2 {
		t.Errorf("league total = %d, %v, want 2", n, err)
	}
	if list, err := BuildGames(t.Context(), conn, 1, League, 1, 1, "", ""); err != nil || list.Total != 2 || list.Offset != 1 || len(list.Games) != 1 || list.Games[0].Source != "manual" {
		t.Errorf("league list from offset 1 = %+v, %v", list, err)
	}
	if _, err := BuildGames(t.Context(), conn, 1, League, 1, -1, "", ""); !errors.Is(err, ErrInvalidOffset) {
		t.Errorf("offset -1 = %v, want ErrInvalidOffset", err)
	}
	if typed.Source != "manual" || typed.MatchID != nil || !typed.Win || typed.Timeline != nil ||
		typed.Queue != "league" || *typed.Position != "mid" || *typed.Gold != 12000 || *typed.DamageShare != 20 ||
		typed.Champion != cards.ChampionOf(103, "") || typed.CSAt10 != nil ||
		typed.EndGold == nil || typed.EndGold.Lane == nil || typed.EndGold.Team == nil {
		a, _ := json.Marshal(typed)
		t.Errorf("typed row = %s", a)
	}
}
