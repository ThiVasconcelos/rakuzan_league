package cards

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Fronts shows on the list what Build shows on the card.
func TestFrontsMatchBuild(t *testing.T) {
	f := newAxesFixture(t)
	koba := f.player("Koba", "", "jungle")
	flex := f.player("Flex", "flex", "")
	f.games("flex", soloQueue.id, 3, nil)
	f.games("flex", flexQueue.id, 15, nil)
	f.rank("flex", flexQueue.queueType, 9, 6)
	f.rank("flex", soloQueue.queueType, 1, 2)

	var players []league.SeasonPlayer
	for _, id := range []int64{f.low, f.mid, f.high, f.top, f.few, koba, flex} {
		p := league.SeasonPlayer{ID: id}
		if err := f.db.QueryRowContext(t.Context(),
			`SELECT COALESCE(p.puuid, ''), COALESCE(r.position, '') FROM players p JOIN roster_entries r ON r.player_id = p.id
			WHERE p.id = ?`, id).Scan(&p.PUUID, &p.Position); err != nil {
			t.Fatal(err)
		}
		players = append(players, p)
	}
	fronts, err := Fronts(t.Context(), f.db, players)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range players {
		c := f.card(p.ID)
		want := Front{Status: c.Status, Position: c.Player.Position, Queue: c.Queue, Rank: c.Rank, Stats: c.Stats,
			MainChampion: c.MainChampion, Overall: c.Overall}
		got := fronts[p.ID]
		got.Role = Role{} // the list's alone (TestFrontsRole)
		// The mini radar is the card's ranked series' scores, in radar order;
		// none when no axis has a value (a shape needs a point).
		hasValue := c.Axes.Ranked != nil && slices.ContainsFunc(Axes, func(a Axis) bool { return c.Axes.Ranked.Values[a] != nil })
		if !hasValue {
			if got.Radar != nil {
				t.Errorf("player %d radar = %+v without a ranked value", p.ID, got.Radar)
			}
		} else if got.Radar == nil || got.Radar.View != ViewRanked {
			t.Errorf("player %d radar = %+v, want the ranked series", p.ID, got.Radar)
		} else {
			for i, a := range Axes {
				v := c.Axes.Ranked.Values[a]
				if s := got.Radar.Scores[i]; (v == nil) != (s == nil) || (v != nil && *s != v.Score) {
					t.Errorf("player %d radar %s = %v, want %v", p.ID, a, s, v)
				}
			}
		}
		got.Radar = nil
		if !reflect.DeepEqual(got, want) {
			t.Errorf("player %d front = %+v, want %+v", p.ID, got, want)
		}
	}
	if got := fronts[flex]; deref(got.Queue) != "flex" || got.Rank == nil || got.Rank.Wins != 9 {
		t.Errorf("flex fallback front = %+v", got)
	}
	if got := fronts[koba]; got.Status != StatusNoRiotAccount || deref(got.Position) != "jungle" {
		t.Errorf("no account front = %+v", got)
	}
}

func TestBuildExtras(t *testing.T) {
	f := newAxesFixture(t)
	f.rank("high", soloQueue.queueType, 30, 10)
	f.rank("high", flexQueue.queueType, 2, 3)
	c := f.card(f.high)
	got, err := BuildExtras(t.Context(), f.db, "high", c.Queue)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ranks.Solo == nil || got.Ranks.Solo.Wins != 30 || got.Ranks.Flex == nil || got.Ranks.Flex.Losses != 3 {
		t.Errorf("ranks = %+v", got.Ranks)
	}
	if want := time.Date(2026, 11, 1, 20, 0, 0, 0, time.UTC); got.FirstGame == nil || !got.FirstGame.Equal(want) {
		t.Errorf("first game = %v, want %v", got.FirstGame, want)
	}
	if got.Pending != 0 {
		t.Errorf("pending = %d, want 0", got.Pending)
	}
	// A match discovered but not fetched yet counts as pending.
	f.insert(`INSERT INTO player_matches (puuid, match_id, queue_id) VALUES ('high', 'BR1_pending', 420)`)
	if again, err := BuildExtras(t.Context(), f.db, "high", c.Queue); err != nil || again.Pending != 1 {
		t.Errorf("pending after a discovered match = %d, %v; want 1", again.Pending, err)
	}

	none, err := BuildExtras(t.Context(), f.db, "", nil)
	if err != nil || none.Ranks.Solo != nil || none.FirstGame != nil {
		t.Errorf("no account extras = %+v, %v", none, err)
	}
	// The page states the rule from here, never its own copy of it.
	if got.MinGames != minGames || none.MinGames != minGames {
		t.Errorf("minGames = %d and %d, want %d", got.MinGames, none.MinGames, minGames)
	}
}
