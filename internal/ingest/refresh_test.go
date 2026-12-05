package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// stalledMatches is a Riot whose match details never come before the
// context ends.
type stalledMatches struct{ *fakeRiot }

func (s stalledMatches) Match(ctx context.Context, _ string) (json.RawMessage, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRefresh(t *testing.T) {
	start := time.Date(2026, 11, 30, 22, 15, 0, 0, time.UTC)
	tests := []struct {
		name    string
		player  string // nickname
		setup   string // SQL run before the refresh
		stall   bool   // match details hang until the deadline
		fail    map[string]error
		want    Refreshed
		wantErr error
	}{
		{
			name: "every pass, one player", player: "Pitbull",
			want: Refreshed{Linked: true, Ranks: 1, MatchIDs: 2, Matches: 2, Complete: true},
		},
		{
			name: "deadline keeps what was stored", player: "Pitbull", stall: true,
			want: Refreshed{Linked: true, Ranks: 1, MatchIDs: 2, Complete: false},
		},
		{
			name: "unknown Riot ID stays unlinked", player: "Gala",
			want: Refreshed{Complete: true},
		},
		{
			name: "pending player is not collected", player: "Pitbull",
			setup:   `UPDATE roster_entries SET status = 'pending' WHERE player_id = (SELECT id FROM players WHERE nickname = 'Pitbull')`,
			wantErr: ErrNotCollected,
		},
		{
			name: "rejected key fails", player: "Pitbull",
			fail:    map[string]error{"LeagueEntries p-pitbull": errRejected},
			wantErr: riot.ErrKeyRejected,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeRiot{
				accounts: map[string]riot.Account{
					"pitbull#cat": {PUUID: "p-pitbull", GameName: "pitbull", TagLine: "cat"},
					"jovi#peep":   {PUUID: "p-jovi", GameName: "jovi", TagLine: "peep"},
				},
				entries: map[string][]riot.LeagueEntry{"p-pitbull": {
					{QueueType: "RANKED_SOLO_5x5", Tier: "MASTER", Rank: "I", LeaguePoints: 46, Wins: 433, Losses: 440},
				}},
				ids: map[string][]string{"p-pitbull/420": {"BR1_2", "BR1_1"}},
				matches: map[string]json.RawMessage{
					"BR1_2": matchJSON(t, "BR1_2", riot.QueueRankedSolo, start, 1814, false),
					"BR1_1": matchJSON(t, "BR1_1", riot.QueueRankedSolo, start.Add(-time.Hour), 1500, false),
				},
				fail: tt.fail,
			}
			in, conn := newIngester(t, f)
			if tt.stall {
				in.riot = stalledMatches{f}
			}
			if tt.setup != "" {
				exec(t, conn, tt.setup)
			}
			var id int64
			if err := conn.QueryRow(`SELECT id FROM players WHERE nickname = ?`, tt.player).Scan(&id); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()

			got, err := in.Refresh(ctx, id)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Refresh() error = %v, want %v", err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Errorf("Refresh() = %+v, want %+v", got, tt.want)
			}
			// Only the refreshed player's account is ever asked about.
			if slices.ContainsFunc(f.calls, func(c string) bool { return strings.Contains(c, "jovi") }) {
				t.Errorf("calls %q reach another player", f.calls)
			}
		})
	}
}
