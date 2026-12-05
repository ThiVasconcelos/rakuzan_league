package cards

import (
	"reflect"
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
		if got := fronts[p.ID]; !reflect.DeepEqual(got, want) {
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
	// Every champion, most played first: Wukong 10 games, Fiddlesticks 5.
	if len(got.Champions) != 2 || got.Champions[0].ID != "MonkeyKing" || got.Champions[1].ID != "Fiddlesticks" {
		t.Errorf("champions = %+v", got.Champions)
	}
	if !reflect.DeepEqual(got.Champions[:min(len(got.Champions), topChampions)], c.TopChampions) {
		t.Errorf("champions %+v do not start with the card's top %+v", got.Champions, c.TopChampions)
	}
	if want := time.Date(2026, 11, 1, 20, 0, 0, 0, time.UTC); got.FirstGame == nil || !got.FirstGame.Equal(want) {
		t.Errorf("first game = %v, want %v", got.FirstGame, want)
	}

	none, err := BuildExtras(t.Context(), f.db, "", nil)
	if err != nil || none.Champions == nil || len(none.Champions) != 0 || none.Ranks.Solo != nil || none.FirstGame != nil {
		t.Errorf("no account extras = %+v, %v", none, err)
	}
	// The page states the rule from here, never its own copy of it.
	if got.MinGames != minGames || none.MinGames != minGames {
		t.Errorf("minGames = %d and %d, want %d", got.MinGames, none.MinGames, minGames)
	}
}
