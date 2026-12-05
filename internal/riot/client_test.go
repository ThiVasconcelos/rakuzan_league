package riot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testKey = "test-riot-key-0000"

// newTestClient returns a client that sends platform and regional calls to
// the given test servers.
func newTestClient(platform, region string) *Client {
	c := New(testKey)
	c.platform, c.region = platform, region
	return c
}

func TestEndpoints(t *testing.T) {
	type request struct{ host, path, token string }
	var got request
	var body string
	serve := func(host string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = request{host, r.URL.EscapedPath(), r.Header.Get("X-Riot-Token")}
			io.WriteString(w, body)
		}))
	}
	platform, region := serve("platform"), serve("region")
	defer platform.Close()
	defer region.Close()
	c := newFakeClock().use(newTestClient(platform.URL, region.URL))
	ctx := context.Background()

	tests := []struct {
		name string
		call func() (any, error)
		body string
		want request
		out  any
	}{
		{
			name: "account by Riot ID",
			call: func() (any, error) { return c.AccountByRiotID(ctx, "joão bigode", "GAREN") },
			body: `{"puuid":"p1","gameName":"João Bigode","tagLine":"GAREN"}`,
			want: request{"region", "/riot/account/v1/accounts/by-riot-id/jo%C3%A3o%20bigode/GAREN", testKey},
			out:  Account{PUUID: "p1", GameName: "João Bigode", TagLine: "GAREN"},
		},
		{
			name: "region",
			call: func() (any, error) { return c.Region(ctx, "a/b?c") },
			body: `{"puuid":"a/b?c","game":"lol","region":"br1"}`,
			want: request{"region", "/riot/account/v1/region/by-game/lol/by-puuid/a%2Fb%3Fc", testKey},
			out:  Platform,
		},
		{
			name: "league entries",
			call: func() (any, error) { return c.LeagueEntries(ctx, "p1") },
			body: `[{"queueType":"RANKED_SOLO_5x5","tier":"MASTER","rank":"I","leaguePoints":46,"wins":433,"losses":440,"hotStreak":false}]`,
			want: request{"platform", "/lol/league/v4/entries/by-puuid/p1", testKey},
			out:  []LeagueEntry{{QueueType: "RANKED_SOLO_5x5", Tier: "MASTER", Rank: "I", LeaguePoints: 46, Wins: 433, Losses: 440}},
		},
		{
			name: "summoner",
			call: func() (any, error) { return c.Summoner(ctx, "p1") },
			body: `{"puuid":"p1","profileIconId":4,"revisionDate":1764849600000,"summonerLevel":512}`,
			want: request{"platform", "/lol/summoner/v4/summoners/by-puuid/p1", testKey},
			out:  Summoner{ProfileIconID: 4},
		},
		{
			name: "match IDs",
			call: func() (any, error) { return c.MatchIDs(ctx, "p1", MatchIDsQuery{Count: 2}) },
			body: `["BR1_2","BR1_1"]`,
			want: request{"region", "/lol/match/v5/matches/by-puuid/p1/ids", testKey},
			out:  []string{"BR1_2", "BR1_1"},
		},
		{
			name: "match",
			call: func() (any, error) { return c.Match(ctx, "BR1_1") },
			body: `{"metadata":{"matchId":"BR1_1"}}`,
			want: request{"region", "/lol/match/v5/matches/BR1_1", testKey},
			out:  json.RawMessage(`{"metadata":{"matchId":"BR1_1"}}`),
		},
		{
			name: "timeline",
			call: func() (any, error) { return c.Timeline(ctx, "BR1_1") },
			body: `{"info":{"frameInterval":60000,"frames":[]}}`,
			want: request{"region", "/lol/match/v5/matches/BR1_1/timeline", testKey},
			out:  json.RawMessage(`{"info":{"frameInterval":60000,"frames":[]}}`),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, body = request{}, tt.body
			out, err := tt.call()
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("request = %+v, want %+v", got, tt.want)
			}
			if !reflect.DeepEqual(out, tt.out) {
				t.Errorf("result = %#v, want %#v", out, tt.out)
			}
		})
	}
}

func TestMatchIDsQuery(t *testing.T) {
	var hits atomic.Int32
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		got = r.URL.Query()
		io.WriteString(w, `[]`)
	}))
	defer srv.Close()
	c := newFakeClock().use(newTestClient(srv.URL, srv.URL))
	seasonStart := time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("BRT", -3*60*60))

	tests := []struct {
		name string
		q    MatchIDsQuery
		want url.Values // nil: rejected before any request
	}{
		{
			name: "solo queue since season start",
			q:    MatchIDsQuery{Queue: QueueRankedSolo, StartTime: seasonStart, Start: 200, Count: MaxMatchIDsPerPage},
			want: url.Values{"queue": {"420"}, "startTime": {"1767236400"}, "start": {"200"}, "count": {"100"}},
		},
		{
			name: "every queue, no lower bound",
			q:    MatchIDsQuery{Count: 1},
			want: url.Values{"start": {"0"}, "count": {"1"}},
		},
		{
			name: "flex queue",
			q:    MatchIDsQuery{Queue: QueueRankedFlex, Count: 20},
			want: url.Values{"queue": {"440"}, "start": {"0"}, "count": {"20"}},
		},
		{name: "count zero", q: MatchIDsQuery{}},
		{name: "negative count", q: MatchIDsQuery{Count: -1}},
		{name: "count over a page", q: MatchIDsQuery{Count: MaxMatchIDsPerPage + 1}},
		{name: "negative start", q: MatchIDsQuery{Start: -1, Count: 10}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hits.Store(0)
			got = nil
			_, err := c.MatchIDs(context.Background(), "p1", tt.q)
			if tt.want == nil {
				if err == nil || hits.Load() != 0 {
					t.Errorf("err = %v after %d requests, want rejected before sending", err, hits.Load())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("query = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestInvalidPathSegment(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	c := newFakeClock().use(newTestClient(srv.URL, srv.URL))
	ctx := context.Background()

	tests := []struct {
		name string
		call func() error
	}{
		{"empty game name", func() error { _, err := c.AccountByRiotID(ctx, "", "GAREN"); return err }},
		{"empty tag line", func() error { _, err := c.AccountByRiotID(ctx, "pitbull", ""); return err }},
		{"empty PUUID", func() error { _, err := c.LeagueEntries(ctx, ""); return err }},
		{"dot-dot PUUID", func() error { _, err := c.Region(ctx, ".."); return err }},
		{"empty summoner PUUID", func() error { _, err := c.Summoner(ctx, ""); return err }},
		{"dot match ID", func() error { _, err := c.Match(ctx, "."); return err }},
		{"empty timeline match ID", func() error { _, err := c.Timeline(ctx, ""); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); err == nil {
				t.Error("err = nil, want rejected")
			}
		})
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("server got %d requests, want 0", n)
	}
}

func TestStatusErrors(t *testing.T) {
	const path = "/lol/league/v4/entries/by-puuid/p1"
	sentinels := []error{ErrNotFound, ErrBadRequest, ErrKeyRejected, ErrRateLimited}
	tests := []struct {
		status int
		is     error // nil: no sentinel
	}{
		{http.StatusNotFound, ErrNotFound},
		{http.StatusBadRequest, ErrBadRequest},
		{http.StatusUnauthorized, ErrKeyRejected},
		{http.StatusForbidden, ErrKeyRejected},
		{http.StatusUnsupportedMediaType, nil},
		{http.StatusMethodNotAllowed, nil},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.status), func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				w.WriteHeader(tt.status)
				io.WriteString(w, `{"status":{"message":"error","status_code":`+strconv.Itoa(tt.status)+`}}`)
			}))
			defer srv.Close()
			clock := newFakeClock()
			c := clock.use(newTestClient(srv.URL, srv.URL))

			_, err := c.LeagueEntries(context.Background(), "p1")
			if err == nil {
				t.Fatal("err = nil")
			}
			msg := err.Error()
			if strings.Contains(msg, testKey) {
				t.Errorf("error %q leaks the API key", msg)
			}
			if tt.is != nil && !errors.Is(err, tt.is) {
				t.Errorf("err = %v, want %v", err, tt.is)
			}
			if tt.is == nil {
				if slices.ContainsFunc(sentinels, func(s error) bool { return errors.Is(err, s) }) {
					t.Errorf("err = %v, want a plain status error", err)
				}
				if !strings.Contains(msg, strconv.Itoa(tt.status)) || !strings.Contains(msg, path) {
					t.Errorf("error %q lacks the status or the path", msg)
				}
			}
			if n := hits.Load(); n != 1 || len(clock.slept) != 0 {
				t.Errorf("%d requests, slept %v; want 1 request, no retry", n, clock.slept)
			}
		})
	}
}

func TestRetries(t *testing.T) {
	type answer struct {
		status     int
		retryAfter string
	}
	ok := answer{status: http.StatusOK}
	tests := []struct {
		name        string
		answers     []answer // served in order; the last one repeats
		ok          bool
		rateLimited bool // gave up with ErrRateLimited
		attempts    int
		slept       []time.Duration
	}{
		{
			name:     "429 waits Retry-After",
			answers:  []answer{{429, "3"}, ok},
			ok:       true,
			attempts: 2,
			slept:    []time.Duration{3 * time.Second},
		},
		{
			name:     "429 without Retry-After waits 1s",
			answers:  []answer{{429, ""}, ok},
			ok:       true,
			attempts: 2,
			slept:    []time.Duration{time.Second},
		},
		{
			name:     "429 with invalid Retry-After waits 1s",
			answers:  []answer{{429, "soon"}, {429, "-2"}, ok},
			ok:       true,
			attempts: 3,
			slept:    []time.Duration{time.Second, time.Second},
		},
		{
			name:     "5xx backs off",
			answers:  []answer{{500, ""}, {503, ""}, ok},
			ok:       true,
			attempts: 3,
			slept:    []time.Duration{time.Second, 2 * time.Second},
		},
		{
			name:     "5xx gives up after 3 retries",
			answers:  []answer{{502, ""}},
			attempts: 4,
			slept:    []time.Duration{time.Second, 2 * time.Second, 4 * time.Second},
		},
		{
			name:        "429 gives up after 5 attempts",
			answers:     []answer{{429, "2"}},
			rateLimited: true,
			attempts:    5,
			slept:       []time.Duration{2 * time.Second, 2 * time.Second, 2 * time.Second, 2 * time.Second},
		},
		{
			name:     "429 and 5xx share the attempt cap",
			answers:  []answer{{500, ""}, {429, "1"}, {500, ""}, {429, "1"}, {500, ""}},
			attempts: 5,
			slept:    []time.Duration{time.Second, time.Second, 2 * time.Second, time.Second},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				i := int(hits.Add(1)) - 1
				if r.Header.Get("X-Riot-Token") != testKey {
					t.Errorf("attempt %d sent without X-Riot-Token", i+1)
				}
				a := tt.answers[min(i, len(tt.answers)-1)]
				if a.retryAfter != "" {
					w.Header().Set("Retry-After", a.retryAfter)
				}
				w.WriteHeader(a.status)
				io.WriteString(w, `[]`)
			}))
			defer srv.Close()
			clock := newFakeClock()
			c := clock.use(newTestClient(srv.URL, srv.URL))

			_, err := c.LeagueEntries(context.Background(), "p1")
			if (err == nil) != tt.ok {
				t.Errorf("err = %v, want ok=%v", err, tt.ok)
			}
			if errors.Is(err, ErrRateLimited) != tt.rateLimited {
				t.Errorf("err = %v, want rate limited=%v", err, tt.rateLimited)
			}
			if err != nil && strings.Contains(err.Error(), testKey) {
				t.Errorf("error %q leaks the API key", err)
			}
			if n := int(hits.Load()); n != tt.attempts {
				t.Errorf("%d attempts, want %d", n, tt.attempts)
			}
			if !reflect.DeepEqual(clock.slept, tt.slept) {
				t.Errorf("slept %v, want %v", clock.slept, tt.slept)
			}
		})
	}
}

func TestRetryWaitHonorsContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c := newTestClient(srv.URL, srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := c.Match(ctx, "BR1_1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want %v", err, context.DeadlineExceeded)
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	var leaked atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked.Store(true)
	}))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer srv.Close()
	c := newFakeClock().use(newTestClient(srv.URL, srv.URL))

	if _, err := c.Match(context.Background(), "BR1_1"); err == nil || !strings.Contains(err.Error(), "307") {
		t.Errorf("err = %v, want status 307", err)
	}
	if leaked.Load() {
		t.Error("redirect followed: the API key reached another host")
	}
}

func TestDecodeErrors(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, body)
	}))
	defer srv.Close()
	c := newFakeClock().use(newTestClient(srv.URL, srv.URL))
	ctx := context.Background()

	tests := []struct {
		name string
		body string
		call func() error
		path string
	}{
		{
			name: "account not JSON",
			body: `<html>`,
			call: func() error { _, err := c.AccountByRiotID(ctx, "pitbull", "cat"); return err },
			path: "/riot/account/v1/accounts/by-riot-id/pitbull/cat",
		},
		{
			name: "match IDs not an array",
			body: `{"ids":[]}`,
			call: func() error { _, err := c.MatchIDs(ctx, "p1", MatchIDsQuery{Count: 1}); return err },
			path: "/lol/match/v5/matches/by-puuid/p1/ids",
		},
		{
			name: "match truncated",
			body: `{"metadata":`,
			call: func() error { _, err := c.Match(ctx, "BR1_1"); return err },
			path: "/lol/match/v5/matches/BR1_1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body = tt.body
			err := tt.call()
			if err == nil || !strings.Contains(err.Error(), "decode "+tt.path) {
				t.Errorf("err = %v, want a decode error for %s", err, tt.path)
			}
		})
	}
}

func TestBodyLimit(t *testing.T) {
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	}))
	defer srv.Close()
	c := newFakeClock().use(newTestClient(srv.URL, srv.URL))

	// A JSON string of exactly n bytes.
	jsonString := func(n int) []byte {
		b := bytes.Repeat([]byte("a"), n)
		b[0], b[n-1] = '"', '"'
		return b
	}
	tests := []struct {
		size int
		ok   bool
	}{
		{maxBodyBytes, true},
		{maxBodyBytes + 1, false},
	}
	for _, tt := range tests {
		body = jsonString(tt.size)
		raw, err := c.Match(context.Background(), "BR1_1")
		if (err == nil) != tt.ok || (tt.ok && len(raw) != tt.size) {
			t.Errorf("%d bytes: got %d bytes, err = %v; want ok=%v", tt.size, len(raw), err, tt.ok)
		}
	}
}
