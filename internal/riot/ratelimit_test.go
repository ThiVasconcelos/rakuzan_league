package riot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeClock moves only when the client sleeps, so tests never wait.
type fakeClock struct {
	mu    sync.Mutex
	t     time.Time
	slept []time.Duration
}

func newFakeClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
}

func (f *fakeClock) now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *fakeClock) sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = f.t.Add(d)
	f.slept = append(f.slept, d)
	return nil
}

func (f *fakeClock) use(c *Client) *Client {
	c.now, c.sleep = f.now, f.sleep
	return c
}

func TestLimiterWindows(t *testing.T) {
	// Every window is padded by windowMargin: a slot frees Per + 1 s after
	// the request that took it.
	tests := []struct {
		name   string
		limits []limit // nil: the defaults
		n      int
		want   map[int]time.Duration // request index -> when it is let through
	}{
		{
			name:   "one window",
			limits: []limit{{Requests: 2, Per: time.Second}},
			n:      5,
			want:   map[int]time.Duration{0: 0, 1: 0, 2: 2 * time.Second, 3: 2 * time.Second, 4: 4 * time.Second},
		},
		{
			name:   "two windows",
			limits: []limit{{Requests: 2, Per: time.Second}, {Requests: 3, Per: 10 * time.Second}},
			n:      6,
			want: map[int]time.Duration{
				0: 0, 1: 0,
				2: 2 * time.Second,  // short window full
				3: 11 * time.Second, // long window full
				4: 11 * time.Second,
				5: 13 * time.Second, // both full again
			},
		},
		{
			name: "default app limits",
			n:    121,
			want: map[int]time.Duration{
				19: 0, 20: 2 * time.Second, 99: 8 * time.Second,
				100: 2*time.Minute + time.Second, // not exactly 2 min after request 0
				119: 2*time.Minute + time.Second,
				120: 2*time.Minute + 3*time.Second,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := newFakeClock()
			c := clock.use(New(testKey))
			if tt.limits != nil {
				c.limiter = newLimiter(tt.limits)
			}
			start := clock.now()
			for i := range tt.n {
				if err := c.wait(context.Background()); err != nil {
					t.Fatalf("request %d: %v", i, err)
				}
				if want, ok := tt.want[i]; ok {
					if got := clock.now().Sub(start); got != want {
						t.Errorf("request %d let through at %s, want %s", i, got, want)
					}
				}
			}
		})
	}
}

func TestLimiterBackground(t *testing.T) {
	background := Background(context.Background())
	type step struct {
		ctx  context.Context
		n    int
		want time.Duration // when the last of the n requests is let through
	}
	tests := []struct {
		name   string
		limits []limit // nil: the defaults
		steps  []step
	}{
		{
			// Background requests get 18 a second and 90 per 2 minutes.
			name: "default app limits",
			steps: []step{
				{background, 18, 0},
				{background, 1, 2 * time.Second}, // the second's share is used up
				{background, 71, 8 * time.Second},
				{context.Background(), 2, 8 * time.Second}, // users pass at once
				{background, 1, 2*time.Minute + time.Second},
			},
		},
		{
			name:   "a limit of one",
			limits: []limit{{Requests: 1, Per: time.Second}},
			steps:  []step{{background, 1, 0}, {background, 1, 2 * time.Second}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := newFakeClock()
			c := clock.use(New(testKey))
			if tt.limits != nil {
				c.limiter = newLimiter(tt.limits)
			}
			start := clock.now()
			for i, s := range tt.steps {
				for range s.n {
					if err := c.wait(s.ctx); err != nil {
						t.Fatalf("step %d: %v", i, err)
					}
				}
				if got := clock.now().Sub(start); got != s.want {
					t.Errorf("step %d let through at %s, want %s", i, got, s.want)
				}
			}
		})
	}
}

func TestLimiterWaitHonorsContext(t *testing.T) {
	tests := []struct {
		name string
		ctx  func() (context.Context, context.CancelFunc)
		want error
	}{
		{"deadline", func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 20*time.Millisecond)
		}, context.DeadlineExceeded},
		{"canceled", func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(10*time.Millisecond, cancel)
			return ctx, cancel
		}, context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				io.WriteString(w, `[]`)
			}))
			defer srv.Close()
			c := newTestClient(srv.URL, srv.URL)
			c.limiter = newLimiter([]limit{{Requests: 1, Per: time.Hour}})
			if _, err := c.LeagueEntries(context.Background(), "p1"); err != nil {
				t.Fatal(err)
			}

			ctx, cancel := tt.ctx()
			defer cancel()
			began := time.Now()
			_, err := c.LeagueEntries(ctx, "p1")
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			if elapsed := time.Since(began); elapsed > time.Second {
				t.Errorf("returned after %s, want right after the context ended", elapsed)
			}
			if n := hits.Load(); n != 1 {
				t.Errorf("server got %d requests, want 1", n)
			}
		})
	}
}

func TestNewLimiterRejectsInvalid(t *testing.T) {
	for _, l := range []limit{{0, time.Second}, {-1, time.Second}, {1, 0}, {1, -time.Second}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("newLimiter(%+v) did not panic", l)
				}
			}()
			newLimiter([]limit{l})
		}()
	}
}
