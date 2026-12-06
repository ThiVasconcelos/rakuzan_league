package tournament

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// fixtureMatch is a synthetic ranked game (testdata/ranked_match.json):
// blue (fixture-puuid-01 to 05, top to support) beats red (06 to 10) in
// 30:45. Blue top has no challenges.killParticipation and red support no
// challenges at all, so the team totals give theirs; blue jungle's 0.7 is
// Riot's, above the totals' 15/22.
func fixtureMatch(t *testing.T, edit func(info map[string]any)) json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile("testdata/ranked_match.json")
	if err != nil {
		t.Fatal(err)
	}
	if edit == nil {
		return raw
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	edit(m["info"].(map[string]any))
	if raw, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	return raw
}

func playerID(t *testing.T, s *Service, nickname string) int64 {
	t.Helper()
	var id int64
	if err := s.db.QueryRow(`SELECT id FROM players WHERE nickname = ?`, nickname).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestCreateTestGame(t *testing.T) {
	s, conn, _ := newService(t, riot.TournamentOff)
	pitbull, bigode := playerID(t, s, "Pitbull"), playerID(t, s, "Bigode")
	six := []Entry{{RiotID: "aaa#111"}, {RiotID: "bbb#111"}, {RiotID: "ccc#111"}, {RiotID: "ddd#111"},
		{RiotID: "eee#111"}, {RiotID: "fff#111"}}
	for _, tt := range []struct {
		name  string
		title string
		sides [2][]Entry
	}{
		{"no name", "  ", [2][]Entry{}},
		{"name over 60 characters", strings.Repeat("é", 61), [2][]Entry{}},
		{"six on a side", "x", [2][]Entry{six}},
		{"unknown player", "x", [2][]Entry{{{PlayerID: 99999}}}},
		{"a player twice", "x", [2][]Entry{{{PlayerID: pitbull}}, {{PlayerID: pitbull}}}},
		{"both a player and a Riot ID", "x", [2][]Entry{{{PlayerID: pitbull, RiotID: "nova#br1"}}}},
		{"a bad Riot ID", "x", [2][]Entry{{{RiotID: "nova"}}}},
		{"a Riot ID twice, in another case", "x", [2][]Entry{{{RiotID: "Nova#BR1"}}, {{RiotID: " nova # br1"}}}},
		{"a negative player id", "x", [2][]Entry{{{PlayerID: -1}}}},
	} {
		if _, err := s.CreateTestGame(t.Context(), admin, tt.title, tt.sides); !errors.Is(err, ErrInvalidTestGame) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, ErrInvalidTestGame)
		}
	}
	if n := count(t, conn, `SELECT (SELECT COUNT(*) FROM test_games) + (SELECT COUNT(*) FROM test_game_sides)`); n != 0 {
		t.Errorf("%d rows stored by refused test games", n)
	}

	exec(t, conn, `UPDATE players SET puuid = NULL WHERE id = ?`, bigode)
	g, err := s.CreateTestGame(t.Context(), admin, " Teste 1 ", [2][]Entry{
		{{PlayerID: pitbull}, {RiotID: " Nova # BR1 "}},
		{{PlayerID: bigode}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var sides []string
	for i, side := range g.Sides {
		for _, p := range side {
			sides = append(sides, fmt.Sprintf("%d %d %s %s %v", i+1, p.PlayerID, p.Nickname, p.RiotID, p.Linked))
		}
	}
	riotID := func(id int64) string {
		var r string
		if err := conn.QueryRow(`SELECT riot_game_name || '#' || riot_tag_line FROM players WHERE id = ?`, id).Scan(&r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	want := []string{fmt.Sprintf("1 %d Pitbull %s true", pitbull, riotID(pitbull)), "1 0  Nova#BR1 false",
		fmt.Sprintf("2 %d Bigode %s false", bigode, riotID(bigode))}
	if g.Name != "Teste 1" || g.CreatedBy != "Nelly" || g.Code != nil || g.Match != nil || len(g.Lines) != 0 ||
		!reflect.DeepEqual(sides, want) {
		t.Errorf("test game = %+v\nsides %q\nwant  %q", g, sides, want)
	}
	if _, err := s.CreateTestGame(t.Context(), admin, "Teste 2", [2][]Entry{}); err != nil {
		t.Fatal(err)
	}
	games, err := s.TestGames(t.Context())
	if err != nil || len(games) != 2 || games[0].Name != "Teste 2" || games[1].ID != g.ID {
		t.Errorf("test games = %+v, %v; want newest first", games, err)
	}
}

func TestTestMatch(t *testing.T) {
	s, conn, f := newService(t, riot.TournamentOff)
	pitbull, sato, kairuus := playerID(t, s, "Pitbull"), playerID(t, s, "Sato"), playerID(t, s, "Kairuus")
	// League players played blue top, jungle (neither named on a side) and
	// mid (Pitbull); a side names red support by Riot ID. The other six
	// are outside the league.
	for puuid, id := range map[string]int64{"fixture-puuid-01": sato, "fixture-puuid-02": kairuus, "fixture-puuid-03": pitbull} {
		exec(t, conn, `UPDATE players SET puuid = ? WHERE id = ?`, puuid, id)
	}
	f.accounts["nova#br1"] = riot.Account{PUUID: "fixture-puuid-10", GameName: "Nova", TagLine: "BR1"}
	g, err := s.CreateTestGame(t.Context(), admin, "Pipeline", [2][]Entry{{{PlayerID: pitbull}}, {{RiotID: "Nova#BR1"}}})
	if err != nil {
		t.Fatal(err)
	}
	f.matches["BR1_3300000001"] = fixtureMatch(t, nil)

	got, err := s.TestMatch(t.Context(), g.ID, "br1_3300000001")
	if err != nil {
		t.Fatal(err)
	}
	// The side's Riot ID is resolved to find its line, once.
	if want := []string{"Match BR1_3300000001", "AccountByRiotID Nova#BR1"}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("calls = %v, want %v", f.calls, want)
	}
	if want := (TestMatch{MatchID: "BR1_3300000001", QueueID: 420, Duration: 1845, BlueWon: true,
		PlayedAt: "2026-12-04T22:00:00Z", AttachedAt: league.Instant(now)}); got.Match == nil || *got.Match != want {
		t.Errorf("match = %+v, want %+v", got.Match, want)
	}
	if len(got.Lines) != 4 {
		t.Fatalf("%d lines, want the league players' and the side's 4", len(got.Lines))
	}
	var order []string
	for _, l := range got.Lines {
		order = append(order, fmt.Sprintf("%v %s", l.Blue, l.Position))
	}
	if want := []string{"true top", "true jungle", "true mid", "false support"}; !reflect.DeepEqual(order, want) {
		t.Errorf("order = %v, want blue first, then by lane", order)
	}
	share := func(f *float64) float64 {
		if f == nil {
			return -1
		}
		return math.Round(*f*10000) / 10000
	}
	for _, tt := range []struct {
		i                                   int
		champion, k, d, a, cs, gold, damage int
		vision                              int
		kp, dmg                             float64
		player                              int64
		nickname, riotID                    string
	}{
		// Blue top: kill participation from the team totals, (3 + 6) / 22,
		// strangers' kills included.
		{0, 266, 3, 2, 6, 218, 12000, 18000, 20, 0.4091, 0.2093, sato, "Sato", ""},
		// Blue jungle: Riot's 0.7, not the totals' 15 / 22.
		{1, 64, 5, 3, 10, 190, 11000, 12000, 35, 0.7, 0.1395, kairuus, "Kairuus", ""},
		{2, 103, 7, 2, 8, 202, 13000, 26000, 22, 0.6818, 0.3023, pitbull, "Pitbull", ""},
		// Red support: no challenges, both shares from the totals.
		{3, 89, 0, 3, 9, 30, 7000, 5000, 55, 0.6429, 0.0735, 0, "", "Nova#BR1"},
	} {
		l := got.Lines[tt.i]
		if l.ChampionID != tt.champion || l.Kills != tt.k || l.Deaths != tt.d || l.Assists != tt.a || l.CS != tt.cs ||
			l.Gold != tt.gold || l.Damage != tt.damage || l.VisionScore != tt.vision ||
			share(l.KillParticipation) != tt.kp || share(l.DamageShare) != tt.dmg ||
			l.PlayerID != tt.player || l.Nickname != tt.nickname || l.RiotID != tt.riotID {
			t.Errorf("line %d = %+v (kp %v, dmg %v), want %+v", tt.i, l, share(l.KillParticipation), share(l.DamageShare), tt)
		}
	}
	// Never another participant's name from the match: no historic Riot IDs.
	if raw, _ := json.Marshal(got); strings.Contains(string(raw), "Stranger") {
		t.Error("a Riot ID read from the match reached the test game")
	}
	// Outside the season: nothing a standing, card, Nota or MVP reads.
	for _, table := range []string{"riot_matches", "player_matches", "series_games", "series_game_players", "card_games"} {
		if n := count(t, conn, `SELECT COUNT(*) FROM `+table); n != 0 {
			t.Errorf("%d rows in %s", n, table)
		}
	}

	// Another match replaces the lines; the resolved Riot ID is kept.
	f.matches["BR1_3300000002"] = fixtureMatch(t, func(info map[string]any) {
		info["queueId"] = 400
		for _, p := range info["participants"].([]any) {
			p.(map[string]any)["win"] = !p.(map[string]any)["win"].(bool)
		}
	})
	f.calls = nil
	if got, err = s.TestMatch(t.Context(), g.ID, "3300000002"); err != nil || got.Match.QueueID != 400 || got.Match.BlueWon {
		t.Errorf("replaced match = %+v, %v", got.Match, err)
	}
	if n := count(t, conn, `SELECT COUNT(*) FROM test_game_lines`); n != 4 || len(f.calls) != 1 {
		t.Errorf("%d lines after a replacement, want 4; calls %v", n, f.calls)
	}

	// Co-op vs AI: every bot carries the same placeholder PUUID, and counts
	// in its side's totals only.
	f.matches["BR1_3300000003"] = fixtureMatch(t, func(info map[string]any) {
		info["queueId"] = 870
		for _, p := range info["participants"].([]any)[5:] {
			p.(map[string]any)["puuid"] = "BOT"
		}
	})
	if got, err = s.TestMatch(t.Context(), g.ID, "BR1_3300000003"); err != nil || got.Match.QueueID != 870 || len(got.Lines) != 3 {
		t.Errorf("Co-op vs AI = %+v with %d lines, %v; want the 3 league players' lines", got.Match, len(got.Lines), err)
	}
}

func TestTestMatchRefusals(t *testing.T) {
	for _, tt := range []struct {
		name  string
		id    string
		game  int64 // 0: the test game
		edit  func(info map[string]any)
		noKey bool
		want  error
		calls int
	}{
		{name: "a bad match ID asks Riot nothing", id: "NA1_1", want: ingest.ErrInvalidMatchID},
		{name: "unknown test game", id: "BR1_3300000001", game: 999, want: ErrTestGameNotFound},
		{name: "no Riot key", id: "BR1_3300000001", noKey: true, want: ErrNoRiot},
		{name: "unknown match", id: "BR1_42", want: ingest.ErrMatchNotFound, calls: 1},
		{name: "ARAM", id: "BR1_3300000001", edit: func(info map[string]any) { info["mapId"] = 12 },
			want: ingest.ErrMatchNotRift, calls: 1},
		{name: "a short game", id: "BR1_3300000001", edit: func(info map[string]any) { info["gameDuration"] = 300 },
			want: ingest.ErrMatchIncomplete, calls: 1},
		{name: "a remake", id: "BR1_3300000001", edit: func(info map[string]any) {
			info["participants"].([]any)[3].(map[string]any)["gameEndedInEarlySurrender"] = true
		}, want: ingest.ErrMatchIncomplete, calls: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, conn, f := newService(t, riot.TournamentOff)
			if tt.noKey {
				s = New(conn, s.log, nil, nil, riot.TournamentStub, publicURL)
			}
			g, err := s.CreateTestGame(t.Context(), admin, "x", [2][]Entry{})
			if err != nil {
				t.Fatal(err)
			}
			f.matches["BR1_3300000001"] = fixtureMatch(t, tt.edit)
			id := g.ID
			if tt.game != 0 {
				id = tt.game
			}
			if _, err := s.TestMatch(t.Context(), id, tt.id); !errors.Is(err, tt.want) || len(f.calls) != tt.calls {
				t.Errorf("err = %v after calls %v, want %v after %d", err, f.calls, tt.want, tt.calls)
			}
			if n := count(t, conn, `SELECT COUNT(*) FROM test_game_lines`); n != 0 {
				t.Errorf("%d lines stored by a refusal", n)
			}
		})
	}
}

func TestTestCode(t *testing.T) {
	s, conn, f := newService(t, riot.TournamentReal)
	pitbull, bigode := playerID(t, s, "Pitbull"), playerID(t, s, "Bigode")
	exec(t, conn, `UPDATE players SET puuid = NULL WHERE id = ?`, bigode)
	f.accounts["nova#br1"] = riot.Account{PUUID: "p-nova", GameName: "Nova", TagLine: "BR1"}
	g, err := s.CreateTestGame(t.Context(), admin, "Code", [2][]Entry{
		{{PlayerID: pitbull}, {PlayerID: bigode}},
		{{RiotID: "Nova#BR1"}, {RiotID: "Ghost#BR1"}, {RiotID: "Gone#BR1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := (New(conn, s.log, f, s.ingest, riot.TournamentOff, publicURL)).TestCode(t.Context(), admin, g.ID); !errors.Is(err, ErrOff) {
		t.Errorf("codes off: err = %v", err)
	}
	if _, _, err := s.TestCode(t.Context(), admin, 999); !errors.Is(err, ErrTestGameNotFound) {
		t.Errorf("unknown test game: err = %v", err)
	}

	code, missing, err := s.TestCode(t.Context(), admin, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := []string{"AccountByRiotID Nova#BR1", "AccountByRiotID Ghost#BR1", "AccountByRiotID Gone#BR1",
		"RegisterProvider BR " + publicURL + CallbackPath, "RegisterTournament 101 Rakuzan League tests", "CreateCodes 202 1"}
	if !reflect.DeepEqual(f.calls, wantCalls) {
		t.Errorf("calls = %v\nwant    %v", f.calls, wantCalls)
	}
	want := riot.CodeParams{AllowedParticipants: []string{fmt.Sprintf("p%d", pitbull), "p-nova"},
		Metadata: fmt.Sprintf(`{"testGame":%d}`, g.ID), TeamSize: 3,
		PickType: "TOURNAMENT_DRAFT", MapType: "SUMMONERS_RIFT", SpectatorType: "ALL"}
	if !reflect.DeepEqual(f.params[0], want) {
		t.Errorf("params = %+v\nwant     %+v", f.params[0], want)
	}
	var names []string
	for _, m := range missing {
		names = append(names, m.Nickname+m.RiotID)
	}
	if !reflect.DeepEqual(names, []string{"Bigode", "Ghost#BR1", "Gone#BR1"}) {
		t.Errorf("missing = %v", names)
	}
	if code.TestGameID != g.ID || code.SeriesID != 0 {
		t.Errorf("code = %+v", code)
	}
	// A resolved Riot ID is kept; the unknown ones are asked again.
	f.calls = nil
	if _, _, err := s.TestCode(t.Context(), admin, g.ID); err != nil {
		t.Fatal(err)
	}
	if want := []string{"AccountByRiotID Ghost#BR1", "AccountByRiotID Gone#BR1", "CreateCodes 202 1"}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("second code calls = %v, want %v", f.calls, want)
	}

	// The real API's game reaches the test game through the callback:
	// Pitbull played blue mid and Nova red support.
	code2 := "BR-CODE-2"
	codeGame := func(id int64, start int64) {
		f.games[code2] = append(f.games[code2], riot.TournamentGame{GameID: id, ShortCode: code2})
		f.matches[fmt.Sprintf("BR1_%d", id)] = fixtureMatch(t, func(info map[string]any) {
			info["queueId"], info["tournamentCode"], info["gameStartTimestamp"] = 0, code2, start
			participants := info["participants"].([]any)
			participants[2].(map[string]any)["puuid"] = fmt.Sprintf("p%d", pitbull)
			participants[9].(map[string]any)["puuid"] = "p-nova"
		})
	}
	codeGame(3300000001, 1796421600000)
	f.events[code2] = []riot.LobbyEvent{
		{Timestamp: "1796421000000", EventType: "PracticeGameCreatedEvent", PUUID: fmt.Sprintf("p%d", pitbull)},
		{Timestamp: "1796421010000", EventType: "PlayerJoinedGameEvent", PUUID: "p-nova"},
		{Timestamp: "Sat Dec 05 20:31:06 UTC 2026", EventType: "ChampSelectStartedEvent"}, // the stub's format
		{Timestamp: "soon", EventType: "GameAllocationStartedEvent"},
	}
	events, err := s.LobbyEvents(t.Context(), code2)
	if err != nil {
		t.Fatal(err)
	}
	wantEvents := []LobbyEvent{
		{At: "2026-12-04T21:50:00Z", Type: "PracticeGameCreatedEvent", PlayerID: pitbull, Nickname: "Pitbull"},
		{At: "2026-12-04T21:50:10Z", Type: "PlayerJoinedGameEvent", RiotID: "Nova#BR1"},
		{At: "2026-12-05T20:31:06Z", Type: "ChampSelectStartedEvent"},
		{Type: "GameAllocationStartedEvent"},
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Errorf("events = %+v\nwant     %+v", events, wantEvents)
	}
	if known, err := s.Callback(t.Context(), code2); !known || err != nil {
		t.Fatalf("Callback = %v, %v", known, err)
	}
	if found, err := s.Watch(t.Context()); err != nil || found != 1 {
		t.Fatalf("Watch = %d, %v", found, err)
	}
	got, err := s.TestGame(t.Context(), g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Match == nil || got.Match.MatchID != "BR1_3300000001" || got.Match.QueueID != 0 || len(got.Lines) != 2 ||
		got.Code == nil || got.Code.Code != code2 || len(got.Code.Games) != 1 || got.Code.Games[0].AttachedAt == "" {
		t.Errorf("test game after the callback = %+v", got)
	}
	if n := count(t, conn, `SELECT COUNT(*) FROM series_games`); n != 0 {
		t.Errorf("a test game's code wrote %d series games", n)
	}
	// A later game in the lobby replaces the test game's match.
	s.now = func() time.Time { return now.Add(time.Hour) }
	codeGame(3300000002, 1796425200000)
	if _, err := s.Callback(t.Context(), code2); err != nil {
		t.Fatal(err)
	}
	if attached, err := s.Watch(t.Context()); err != nil || attached != 1 {
		t.Fatalf("Watch = %d, %v", attached, err)
	}
	if got, err = s.TestGame(t.Context(), g.ID); err != nil || got.Match.MatchID != "BR1_3300000002" || len(got.Code.Games) != 2 {
		t.Errorf("test game after a second game = %+v, %v", got, err)
	}

	// Deleting the test game takes its sides, lines and codes.
	if err := s.DeleteTestGame(t.Context(), g.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTestGame(t.Context(), g.ID); !errors.Is(err, ErrTestGameNotFound) {
		t.Errorf("second delete: err = %v", err)
	}
	if n := count(t, conn, `SELECT (SELECT COUNT(*) FROM test_game_sides) + (SELECT COUNT(*) FROM test_game_lines)
		+ (SELECT COUNT(*) FROM tournament_codes)`); n != 0 {
		t.Errorf("%d rows left by the delete", n)
	}
}
