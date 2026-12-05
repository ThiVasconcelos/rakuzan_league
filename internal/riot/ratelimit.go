package riot

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"
)

// limit allows Requests per sliding window of length Per.
type limit struct {
	Requests int
	Per      time.Duration
}

// windowMargin pads every window. Riot opens its window when our first
// request arrives, which can be later than we sent it, so a slot freed
// exactly Per after that send could still land inside Riot's window.
const windowMargin = time.Second

// backgroundShare is the part of every limit, in tenths, that background
// requests may take: a data collection run fills a 2-minute window in
// seconds, and a user waiting on a Riot check would then queue behind it.
const backgroundShare = 9

type backgroundKey struct{}

// Background marks the requests made with ctx as background work, such as
// data collection: they leave a tenth of every rate limit to the requests
// users wait on.
func Background(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundKey{}, true)
}

// limiter applies several sliding-window limits at once.
type limiter struct {
	mu     sync.Mutex
	limits []limit
	sent   [][]time.Time // per limit: send times still inside its padded window, oldest first
}

func newLimiter(limits []limit) *limiter {
	for _, l := range limits {
		if l.Requests < 1 || l.Per <= 0 {
			panic(fmt.Sprintf("riot: invalid limit %d per %s", l.Requests, l.Per))
		}
	}
	return &limiter{limits: slices.Clone(limits), sent: make([][]time.Time, len(limits))}
}

// reserve takes a slot in every window at now and returns 0, or takes nothing
// and returns how long until every window has room. A background request
// sees only backgroundShare of each limit.
func (l *limiter) reserve(now time.Time, background bool) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	var wait time.Duration
	for i, lim := range l.limits {
		window := lim.Per + windowMargin
		sent := l.sent[i]
		for len(sent) > 0 && !sent[0].Add(window).After(now) {
			sent = sent[1:]
		}
		l.sent[i] = sent
		allowed := lim.Requests
		if background {
			allowed = max(1, lim.Requests*backgroundShare/10)
		}
		if over := len(sent) - allowed; over >= 0 {
			// Room once the oldest over+1 sends leave the window.
			wait = max(wait, sent[over].Add(window).Sub(now))
		}
	}
	if wait > 0 {
		return wait
	}
	for i := range l.sent {
		l.sent[i] = append(l.sent[i], now)
	}
	return 0
}

// wait blocks until the rate limits allow one more request or ctx ends.
func (c *Client) wait(ctx context.Context) error {
	background := ctx.Value(backgroundKey{}) != nil
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		d := c.limiter.reserve(c.now(), background)
		if d == 0 {
			return nil
		}
		if err := c.sleep(ctx, d); err != nil {
			return err
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
