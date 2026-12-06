package ingest

import (
	"context"
	"errors"
)

// ErrNotCollected means Riot data is not collected for the player: they are
// not an approved player of the current season (docs/league_rules.md,
// Player registration).
var ErrNotCollected = errors.New("ingest: player not collected")

// Refreshed reports what Refresh stored for one player.
type Refreshed struct {
	Linked   bool `json:"linked"`   // the Riot account is linked: its PUUID is known
	Ranks    int  `json:"ranks"`    // rank snapshots stored (only changes are)
	MatchIDs int  `json:"matchIds"` // match IDs discovered
	Matches  int  `json:"matches"`  // match details fetched
	// Complete is false when ctx's deadline cut the refresh short: what was
	// stored stays, and the next collection run goes on from there.
	Complete bool `json:"complete"`
}

// The most matches and timelines one refresh fetches (the user,
// 2026-12-06: the button must not burn the app's Riot budget — 100
// requests per 2 minutes, shared with the collection run); the rest comes
// with the next run, and Complete says so.
const (
	refreshMatchCap    = 20
	refreshTimelineCap = 10
)

// Refresh runs every collection pass (Run) for one player now, on an
// admin's request, fetching at most refreshMatchCap matches and
// refreshTimelineCap timelines. A deadline on ctx ends it early without an
// error, with Complete false; other errors are Run's.
func (in *Ingester) Refresh(ctx context.Context, playerID int64) (Refreshed, error) {
	one := *in
	one.only = playerID
	one.capped = new(bool)
	players, err := one.players(ctx)
	if err != nil {
		return Refreshed{}, err
	}
	if len(players) == 0 {
		return Refreshed{}, ErrNotCollected
	}
	var (
		r      = Refreshed{Complete: true}
		counts = []*int{nil, &r.Ranks, &r.MatchIDs, &r.Matches, nil, nil} // by pass, in passes' order
	)
	for i, p := range one.passes() {
		n, err := p.run(ctx)
		if counts[i] != nil {
			*counts[i] = n
		}
		if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			r.Complete = false
			break
		}
		if err != nil {
			return r, err
		}
	}
	if *one.capped {
		r.Complete = false
	}
	// A fresh context: the refresh's may be over, and this read is cheap.
	err = in.db.QueryRowContext(context.WithoutCancel(ctx),
		`SELECT puuid IS NOT NULL FROM players WHERE id = ?`, playerID).Scan(&r.Linked)
	return r, err
}
