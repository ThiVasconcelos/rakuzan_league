package ingest

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
	"github.com/ThiVasconcelos/rakuzan_league/internal/stats"
)

// DeriveGames derives what the player cards read from the stored matches
// (cards.Sync, then the details panel's stats.Sync), so the timeline pass
// knows which games are usable and card requests need not derive. A
// one-player refresh derives that player's detail rows only, so its time
// bound goes to their timelines. It returns how many detail rows it wrote.
func (in *Ingester) DeriveGames(ctx context.Context) (int, error) {
	if _, err := cards.Sync(ctx, in.db); err != nil {
		return 0, err
	}
	var scope []string // nil: every account
	if in.only != 0 {
		var err error
		if scope, err = in.linkedPUUIDs(ctx); err != nil {
			return 0, err
		}
	}
	return stats.Sync(ctx, in.db, scope, time.Time{})
}

// linkedPUUIDs returns the PUUIDs of the linked players in scope; empty,
// never nil, when there is none.
func (in *Ingester) linkedPUUIDs(ctx context.Context) ([]string, error) {
	players, err := in.players(ctx)
	if err != nil {
		return nil, err
	}
	puuids := []string{}
	for _, p := range players {
		if p.puuid != "" {
			puuids = append(puuids, p.puuid)
		}
	}
	return puuids, nil
}

// FetchTimelines fetches the timeline of every championship game Riot holds
// that a linked player in scope played, and of each one's latest usable
// ranked games, newest first, and stores what the cards read from it
// (docs/riot_data.md, Timelines): each match once, never again once
// stored. A Riot error about one match is logged and skipped; the next run
// retries it. It returns how many timelines were stored.
func (in *Ingester) FetchTimelines(ctx context.Context) (int, error) {
	puuids, err := in.linkedPUUIDs(ctx)
	if err != nil || len(puuids) == 0 {
		return 0, err
	}
	ids, err := stats.PendingTimelines(ctx, in.db, puuids)
	if err != nil {
		return 0, err
	}
	ids = in.capIDs(ids, refreshTimelineCap)
	stored := 0
	for _, id := range ids {
		err := in.FetchTimeline(ctx, id)
		switch {
		case err == nil:
			stored++
		case errors.Is(err, stats.ErrUnreadableTimeline):
			in.logger.Error("unreadable timeline, skipped", "match_id", id, "err", err)
		case errors.Is(err, errRiot) && in.skip(ctx, err, "timeline skipped", "match_id", id):
		default:
			return stored, fmt.Errorf("timeline %s: %w", id, err)
		}
	}
	return stored, nil
}

// errRiot marks an error from the Riot API, as opposed to the database.
var errRiot = errors.New("riot request")

// FetchTimeline fetches the timeline of a stored match and stores what the
// cards read from it for every league account in the match; a match Riot
// has no timeline for is recorded as such. Attaching a championship game
// calls it once the match is stored, best effort.
func (in *Ingester) FetchTimeline(ctx context.Context, matchID string) error {
	raw, err := in.riot.Timeline(ctx, matchID)
	if errors.Is(err, riot.ErrNotFound) {
		in.logger.Warn("timeline not found", "match_id", matchID)
		raw = nil
	} else if err != nil {
		return fmt.Errorf("%w: %w", errRiot, err)
	}
	return stats.StoreTimeline(ctx, in.db, matchID, raw)
}
