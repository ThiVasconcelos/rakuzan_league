package riot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

var (
	// ErrKeyRejected is returned when Riot answers 401 or 403.
	ErrKeyRejected = errors.New("riot: API key rejected (invalid or expired)")
	// ErrBadRequest is returned when Riot answers 400, e.g. for a PUUID
	// encrypted by another application's key.
	ErrBadRequest = errors.New("riot: bad request")
	// ErrRateLimited is returned when Riot still answers 429 after every retry.
	ErrRateLimited = errors.New("riot: rate limited")
)

// Platform is the shard the league plays on; Region reports it as "br1".
const Platform = "br1"

const (
	maxAttempts  = 5       // per request, 429 and 5xx retries included
	maxBodyBytes = 8 << 20 // a match detail is ~105 KB, a timeline ~1.6 MB
)

// serverBackoff is the wait before each retry of a 5xx answer.
var serverBackoff = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

// Client calls the Riot API within the app rate limits. Safe for concurrent use.
type Client struct {
	key      string
	http     *http.Client
	platform string // br1: league-v4, summoner-v4
	region   string // americas: account-v1, match-v5
	limiter  *limiter
	now      func() time.Time
	sleep    func(context.Context, time.Duration) error
}

// New returns a client for the BR shard. It stays within the app limits of a
// development or personal key: 20 requests per second and 100 per 2 minutes.
func New(apiKey string) *Client {
	return &Client{
		key: apiKey,
		http: &http.Client{
			Timeout: 30 * time.Second,
			// A followed redirect would carry X-Riot-Token to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		platform: "https://" + Platform + ".api.riotgames.com",
		region:   "https://americas.api.riotgames.com",
		limiter: newLimiter([]limit{
			{Requests: 20, Per: time.Second},
			{Requests: 100, Per: 2 * time.Minute},
		}),
		now:   time.Now,
		sleep: sleepCtx,
	}
}

// AccountByRiotID looks up a Riot ID; Riot matches it case-insensitively.
func (c *Client) AccountByRiotID(ctx context.Context, gameName, tagLine string) (Account, error) {
	var a Account
	err := c.get(ctx, c.region, nil, &a, "/riot/account/v1/accounts/by-riot-id/%s/%s", gameName, tagLine)
	return a, err
}

// Region returns the League of Legends shard an account plays on, such as
// Platform. The Riot ID lookup is global, so this is the BR-only check.
func (c *Client) Region(ctx context.Context, puuid string) (string, error) {
	var r struct {
		Region string `json:"region"`
	}
	err := c.get(ctx, c.region, nil, &r, "/riot/account/v1/region/by-game/lol/by-puuid/%s", puuid)
	return r.Region, err
}

// LeagueEntries returns the current season's ranked entries, one per queue
// played; no entry means unranked.
func (c *Client) LeagueEntries(ctx context.Context, puuid string) ([]LeagueEntry, error) {
	var entries []LeagueEntry
	err := c.get(ctx, c.platform, nil, &entries, "/lol/league/v4/entries/by-puuid/%s", puuid)
	return entries, err
}

// Summoner returns the account's League profile: its current profile icon.
func (c *Client) Summoner(ctx context.Context, puuid string) (Summoner, error) {
	var s Summoner
	err := c.get(ctx, c.platform, nil, &s, "/lol/summoner/v4/summoners/by-puuid/%s", puuid)
	return s, err
}

// MatchIDs returns one page of match IDs, newest first.
func (c *Client) MatchIDs(ctx context.Context, puuid string, q MatchIDsQuery) ([]string, error) {
	if q.Count < 1 || q.Count > MaxMatchIDsPerPage {
		return nil, fmt.Errorf("riot: match ID count %d outside 1..%d", q.Count, MaxMatchIDsPerPage)
	}
	if q.Start < 0 {
		return nil, fmt.Errorf("riot: negative match ID start %d", q.Start)
	}
	query := url.Values{}
	if q.Queue != 0 {
		query.Set("queue", strconv.Itoa(q.Queue))
	}
	if !q.StartTime.IsZero() {
		query.Set("startTime", strconv.FormatInt(q.StartTime.Unix(), 10))
	}
	query.Set("start", strconv.Itoa(q.Start))
	query.Set("count", strconv.Itoa(q.Count))
	var ids []string
	err := c.get(ctx, c.region, query, &ids, "/lol/match/v5/matches/by-puuid/%s/ids", puuid)
	return ids, err
}

// Match returns the raw match-v5 detail.
func (c *Client) Match(ctx context.Context, matchID string) (json.RawMessage, error) {
	var raw json.RawMessage
	err := c.get(ctx, c.region, nil, &raw, "/lol/match/v5/matches/%s", matchID)
	return raw, err
}

// Timeline returns the raw match-v5 timeline: per-minute frames and events,
// about 1 MB.
func (c *Client) Timeline(ctx context.Context, matchID string) (json.RawMessage, error) {
	var raw json.RawMessage
	err := c.get(ctx, c.region, nil, &raw, "/lol/match/v5/matches/%s/timeline", matchID)
	return raw, err
}

// get fills pattern's %s verbs with the path-escaped segments, GETs it from
// base and decodes the JSON answer into v.
func (c *Client) get(ctx context.Context, base string, query url.Values, v any, pattern string, segments ...string) error {
	return c.call(ctx, http.MethodGet, nil, base, query, v, pattern, segments...)
}

// post is get for a POST of in as JSON: the Tournament API's writes.
func (c *Client) post(ctx context.Context, in any, base string, query url.Values, v any, pattern string, segments ...string) error {
	body, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("riot: encode %s: %w", pattern, err)
	}
	return c.call(ctx, http.MethodPost, body, base, query, v, pattern, segments...)
}

// call sends method to pattern, its %s verbs filled with the path-escaped
// segments, with body as JSON when not nil, and decodes the JSON answer
// into v.
func (c *Client) call(ctx context.Context, method string, body []byte, base string, query url.Values, v any, pattern string, segments ...string) error {
	args := make([]any, len(segments))
	for i, s := range segments {
		if s == "" || s == "." || s == ".." {
			return fmt.Errorf("riot: invalid path segment %q for %s", s, pattern)
		}
		args[i] = url.PathEscape(s) // Riot IDs carry spaces and accents
	}
	path := fmt.Sprintf(pattern, args...)
	target := base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	answer, err := c.fetch(ctx, method, target, path, body)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(answer, v); err != nil {
		return fmt.Errorf("riot: decode %s: %w", path, err)
	}
	return nil
}

// fetch sends method to target until Riot gives a final answer, retrying
// 429 and 5xx, and returns the body of a 2xx. A retried POST may have
// reached Riot already: the Tournament API's writes only create ids and
// codes, so a duplicate is an unused one.
func (c *Client) fetch(ctx context.Context, method, target, path string, body []byte) ([]byte, error) {
	backoff := serverBackoff
	for attempt := 1; ; attempt++ {
		if err := c.wait(ctx); err != nil {
			return nil, fmt.Errorf("riot: %s: %w", path, err)
		}
		resp, answer, err := c.roundTrip(ctx, method, target, path, body)
		if err != nil {
			return nil, err
		}
		var delay time.Duration
		switch status := resp.StatusCode; {
		case status >= 200 && status <= 299:
			return answer, nil
		case status == http.StatusNotFound:
			return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
		case status == http.StatusBadRequest:
			return nil, fmt.Errorf("%w: %s", ErrBadRequest, path)
		case status == http.StatusUnauthorized || status == http.StatusForbidden:
			return nil, fmt.Errorf("%w: status %d on %s", ErrKeyRejected, status, path)
		case status == http.StatusTooManyRequests && attempt < maxAttempts:
			delay = retryAfter(resp.Header)
		case status >= 500 && len(backoff) > 0 && attempt < maxAttempts:
			delay, backoff = backoff[0], backoff[1:]
		case status == http.StatusTooManyRequests:
			return nil, fmt.Errorf("%w: %s: gave up after %d attempts", ErrRateLimited, path, attempt)
		case status >= 500:
			return nil, fmt.Errorf("riot: %s: status %d, gave up after %d attempts", path, status, attempt)
		default:
			return nil, fmt.Errorf("riot: %s: status %d", path, status)
		}
		if err := c.sleep(ctx, delay); err != nil {
			return nil, fmt.Errorf("riot: %s: %w", path, err)
		}
	}
}

// roundTrip sends one request, with body as JSON when not nil, and reads
// the body of a 2xx answer.
func (c *Client) roundTrip(ctx context.Context, method, target, path string, body []byte) (*http.Response, []byte, error) {
	var content io.Reader
	if body != nil {
		content = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, content)
	if err != nil {
		return nil, nil, fmt.Errorf("riot: %s: %w", path, err)
	}
	req.Header.Set("X-Riot-Token", c.key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("riot: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10)) // lets the connection be reused
		return resp, nil, nil
	}
	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("riot: read %s: %w", path, err)
	}
	if len(answer) > maxBodyBytes {
		return nil, nil, fmt.Errorf("riot: %s: answer larger than %d bytes", path, maxBodyBytes)
	}
	return resp, answer, nil
}

// retryAfter reads Retry-After in seconds. Riot omits it on 429s from the
// underlying service rather than from our app limits.
func retryAfter(h http.Header) time.Duration {
	if s, err := strconv.Atoi(h.Get("Retry-After")); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return time.Second
}
