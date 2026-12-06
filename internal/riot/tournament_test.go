package riot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseTournamentMode(t *testing.T) {
	for in, want := range map[string]TournamentMode{"": TournamentOff, "off": TournamentOff, "stub": TournamentStub, "real": TournamentReal} {
		if got, err := ParseTournamentMode(in); err != nil || got != want {
			t.Errorf("ParseTournamentMode(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"on", "STUB", "Real", " stub", "true", "1"} {
		if got, err := ParseTournamentMode(in); err == nil {
			t.Errorf("ParseTournamentMode(%q) = %q, want an error", in, got)
		}
	}
}

func TestTournamentEndpoints(t *testing.T) {
	type request struct {
		method, path, query, contentType, body, token string
	}
	var got request
	var answer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = request{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get("Content-Type"), string(body), r.Header.Get("X-Riot-Token")}
		io.WriteString(w, answer)
	}))
	defer srv.Close()
	ctx := context.Background()
	params := CodeParams{AllowedParticipants: []string{"p1", "p2"}, Metadata: `{"series":1,"game":2}`, TeamSize: 5,
		PickType: PickTournamentDraft, MapType: MapSummonersRift, SpectatorType: SpectatorAll}
	const paramsJSON = `{"allowedParticipants":["p1","p2"],"metadata":"{\"series\":1,\"game\":2}","teamSize":5,` +
		`"pickType":"TOURNAMENT_DRAFT","mapType":"SUMMONERS_RIFT","spectatorType":"ALL","enoughPlayers":false}`

	for _, mode := range []struct {
		stub bool
		base string
	}{{true, "/lol/tournament-stub/v5"}, {false, "/lol/tournament/v5"}} {
		api := newFakeClock().use(newTestClient("http://platform.invalid", srv.URL)).Tournament(mode.stub)
		tests := []struct {
			name   string
			call   func() (any, error)
			answer string
			want   request
			out    any
		}{
			{
				name: "provider",
				call: func() (any, error) {
					return api.RegisterProvider(ctx, TournamentRegion, "https://rakuzanleague.site/api/riot/tournament/callback")
				},
				answer: `1234`,
				want: request{"POST", mode.base + "/providers", "", "application/json",
					`{"region":"BR","url":"https://rakuzanleague.site/api/riot/tournament/callback"}`, testKey},
				out: int64(1234),
			},
			{
				name:   "tournament",
				call:   func() (any, error) { return api.RegisterTournament(ctx, 1234, "Rakuzan League 2026/27") },
				answer: `5678`,
				want: request{"POST", mode.base + "/tournaments", "", "application/json",
					`{"name":"Rakuzan League 2026/27","providerId":1234}`, testKey},
				out: int64(5678),
			},
			{
				name:   "codes",
				call:   func() (any, error) { return api.CreateCodes(ctx, 5678, 1, params) },
				answer: `["BR04a1b-TOURNAMENTCODE"]`,
				want:   request{"POST", mode.base + "/codes", "count=1&tournamentId=5678", "application/json", paramsJSON, testKey},
				out:    []string{"BR04a1b-TOURNAMENTCODE"},
			},
			{
				name: "lobby events",
				call: func() (any, error) { return api.LobbyEvents(ctx, "BR04a1b/CODE") },
				answer: `{"eventList":[{"timestamp":"1797112800000","eventType":"PracticeGameCreatedEvent","puuid":"p1"},` +
					`{"timestamp":"1797112805000","eventType":"PlayerJoinedGameEvent","puuid":"p2"}]}`,
				want: request{"GET", mode.base + "/lobby-events/by-code/BR04a1b%2FCODE", "", "", "", testKey},
				out: []LobbyEvent{{"1797112800000", "PracticeGameCreatedEvent", "p1"},
					{"1797112805000", "PlayerJoinedGameEvent", "p2"}},
			},
		}
		if !mode.stub {
			tests = append(tests, struct {
				name   string
				call   func() (any, error)
				answer string
				want   request
				out    any
			}{
				name: "games by code",
				call: func() (any, error) { return api.GamesByCode(ctx, "BR04a1b-CODE") },
				answer: `[{"winningTeam":[{"puuid":"p1"}],"losingTeam":[{"puuid":"p2"}],"shortCode":"BR04a1b-CODE",` +
					`"metaData":"{\"series\":1,\"game\":2}","gameId":3310192592,"gameName":"x","gameType":"PRACTICE_GAME",` +
					`"gameMap":11,"gameMode":"CLASSIC","region":"BR1"}]`,
				want: request{"GET", mode.base + "/games/by-code/BR04a1b-CODE", "", "", "", testKey},
				out:  []TournamentGame{{GameID: 3310192592, ShortCode: "BR04a1b-CODE"}},
			})
		}
		for _, tt := range tests {
			t.Run(mode.base+" "+tt.name, func(t *testing.T) {
				got, answer = request{}, tt.answer
				out, err := tt.call()
				if err != nil {
					t.Fatal(err)
				}
				if got != tt.want {
					t.Errorf("request = %+v\nwant      %+v", got, tt.want)
				}
				if !reflect.DeepEqual(out, tt.out) {
					t.Errorf("result = %#v, want %#v", out, tt.out)
				}
			})
		}
	}
}

func TestStubHasNoGamesByCode(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	api := newFakeClock().use(newTestClient(srv.URL, srv.URL)).Tournament(true)
	if _, err := api.GamesByCode(context.Background(), "BR04a1b-CODE"); !errors.Is(err, ErrStubGames) {
		t.Errorf("err = %v, want %v", err, ErrStubGames)
	}
	if _, err := api.CreateCodes(context.Background(), 1, 0, CodeParams{}); err == nil {
		t.Error("count 0 accepted")
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d requests, want none", n)
	}
}

// The Tournament API spends the same app limits as every other call, and a
// POST is retried like a GET, with its body.
func TestTournamentSharesLimiterAndRetries(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		body, _ := io.ReadAll(r.Body)
		if r.Method == http.MethodPost && string(body) != `{"name":"x","providerId":1}` {
			t.Errorf("attempt %d body %q", n, body)
		}
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, `7`)
	}))
	defer srv.Close()
	clock := newFakeClock()
	c := clock.use(newTestClient(srv.URL, srv.URL))
	api := c.Tournament(false)
	if id, err := api.RegisterTournament(context.Background(), 1, "x"); err != nil || id != 7 {
		t.Fatalf("RegisterTournament = %d, %v", id, err)
	}
	if !reflect.DeepEqual(clock.slept, []time.Duration{time.Second}) {
		t.Errorf("slept %v, want one 5xx backoff", clock.slept)
	}
	// 2 requests so far; 18 more fill the 20-per-second window, whoever
	// sends them, and the 21st waits.
	for range 18 {
		if _, err := c.Match(context.Background(), "BR1_1"); err != nil {
			t.Fatal(err)
		}
	}
	clock.slept = nil
	if _, err := api.RegisterTournament(context.Background(), 1, "x"); err != nil {
		t.Fatal(err)
	}
	if len(clock.slept) == 0 {
		t.Error("the 21st request in a second did not wait: the Tournament API has its own limiter")
	}
}
