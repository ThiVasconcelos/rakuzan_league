package bets_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
)

// TestArenaMoney: the queue is free and the winner gets 10; Kleptomancy
// stakes 25 for 50, loses the 25, and gets it back on a draw; the stakes
// are all or none; conservation holds.
func TestArenaMoney(t *testing.T) {
	f := newFixture(t)
	koba, leo := f.player("Koba"), f.player("Leo")
	now := at(2026, time.December, 8, 12)
	free := []bets.Entrant{{Player: koba}, {Player: leo}}
	if err := f.e.Charge(t.Context(), free[:1], now); !errors.Is(err, bets.ErrArenaPlayers) {
		t.Errorf("one player: %v, want %v", err, bets.ErrArenaPlayers)
	}
	if err := f.e.Charge(t.Context(), []bets.Entrant{{Player: koba}, {Player: 0}}, now); !errors.Is(err, bets.ErrNotParticipant) {
		t.Errorf("a stranger: %v, want %v", err, bets.ErrNotParticipant)
	}
	// Free: nothing leaves, the winner gets 10.
	if err := f.e.Charge(t.Context(), free, now); err != nil {
		t.Fatal(err)
	}
	if got := f.wallet("Koba").Balance; got != 300 {
		t.Errorf("Koba charged for a free queue: %d", got)
	}
	if won, err := f.e.Settle(t.Context(), free, koba, nil, now, now.Add(time.Minute)); err != nil || won != 10 {
		t.Fatalf("free win: %d, %v; want 10", won, err)
	}
	if got := f.wallet("Koba").Balance; got != 310 {
		t.Errorf("Koba after the free win: %d, want 310", got)
	}
	// Kleptomancy: Koba stakes 25, Leo plays free. Koba wins 50.
	mixed := []bets.Entrant{{Player: koba, Klepto: true}, {Player: leo}}
	if err := f.e.Charge(t.Context(), mixed, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := f.wallet("Koba").Balance; got != 285 {
		t.Errorf("Koba after staking: %d, want 285", got)
	}
	if won, err := f.e.Settle(t.Context(), mixed, koba, nil, now, now.Add(3*time.Minute)); err != nil || won != 50 {
		t.Fatalf("klepto win: %d, %v; want 50", won, err)
	}
	if got := f.wallet("Koba").Balance; got != 335 {
		t.Errorf("Koba after the klepto win: %d, want 335", got)
	}
	// Koba stakes and loses: the 25 are gone; Leo gets the free 10.
	_ = f.e.Charge(t.Context(), mixed, now.Add(4*time.Minute))
	if won, err := f.e.Settle(t.Context(), mixed, leo, nil, now, now.Add(5*time.Minute)); err != nil || won != 10 {
		t.Fatalf("Leo's free win: %d, %v; want 10", won, err)
	}
	if k, l := f.wallet("Koba").Balance, f.wallet("Leo").Balance; k != 310 || l != 310 {
		t.Errorf("after Koba's loss: Koba %d, Leo %d; want 310, 310", k, l)
	}
	// A draw gives the stake back.
	_ = f.e.Charge(t.Context(), mixed, now.Add(6*time.Minute))
	if won, err := f.e.Settle(t.Context(), mixed, 0, nil, now, now.Add(7*time.Minute)); err != nil || won != 0 {
		t.Fatalf("draw: %d, %v; want 0", won, err)
	}
	if got := f.wallet("Koba").Balance; got != 310 {
		t.Errorf("Koba after a draw: %d, want 310", got)
	}
	// Leo all in: a klepto entry is refused for everyone.
	f.bet("Leo", f.series("JDG", "MDP"), "JDG", 310, now)
	both := []bets.Entrant{{Player: koba, Klepto: true}, {Player: leo, Klepto: true}}
	if err := f.e.Charge(t.Context(), both, now.Add(8*time.Minute)); !errors.Is(err, bets.ErrBroke) {
		t.Errorf("Leo broke: %v, want %v", err, bets.ErrBroke)
	}
	if got := f.wallet("Koba").Balance; got != 310 {
		t.Errorf("Koba charged although the match never started: %d", got)
	}
	if n := f.scalar(`SELECT COUNT(*) FROM arena_matches`); n != 4 {
		t.Errorf("matches recorded = %d, want 4", n)
	}
	f.checkConservation()
}

// TestArenaRengar: Rengar's passive stakes 10 and pays 15 per kill to
// whoever took it, winner or not, never the stake back; it stacks with
// Kleptomancy (35 in, 50 + 15 out on a win with a kill).
func TestArenaRengar(t *testing.T) {
	f := newFixture(t)
	koba, leo := f.player("Koba"), f.player("Leo")
	now := at(2026, time.December, 8, 12)
	hunt := []bets.Entrant{{Player: koba, Klepto: true, Rengar: true}, {Player: leo, Rengar: true}}
	if err := f.e.Charge(t.Context(), hunt, now); err != nil {
		t.Fatal(err)
	}
	if k, l := f.wallet("Koba").Balance, f.wallet("Leo").Balance; k != 265 || l != 290 {
		t.Fatalf("after the stakes: Koba %d, Leo %d; want 265, 290", k, l)
	}
	if won, err := f.e.Settle(t.Context(), hunt, koba, map[int64]int{koba: 1}, now, now.Add(time.Minute)); err != nil || won != 65 {
		t.Fatalf("klepto + rengar win with a kill: %d, %v; want 65", won, err)
	}
	if k, l := f.wallet("Koba").Balance, f.wallet("Leo").Balance; k != 330 || l != 290 {
		t.Errorf("after the win: Koba %d, Leo %d; want 330, 290", k, l)
	}
	// A draw with Leo's kill: Koba's Kleptomancy stake comes back, the
	// Rengar stakes do not, Leo's kill pays 15.
	_ = f.e.Charge(t.Context(), hunt, now.Add(2*time.Minute))
	if won, err := f.e.Settle(t.Context(), hunt, 0, map[int64]int{leo: 1}, now, now.Add(3*time.Minute)); err != nil || won != 0 {
		t.Fatalf("draw: %d, %v; want 0", won, err)
	}
	if k, l := f.wallet("Koba").Balance, f.wallet("Leo").Balance; k != 320 || l != 295 {
		t.Errorf("after the draw: Koba %d, Leo %d; want 320, 295", k, l)
	}
}

// TestArenaRanking: wins, losses, kills and the Krakens won and lost per
// player, from the matches recorded; the order is wins, kills, net.
func TestArenaRanking(t *testing.T) {
	f := newFixture(t)
	koba, leo := f.player("Koba"), f.player("Leo")
	now := at(2026, time.December, 8, 12)
	if board, err := f.e.ArenaRanking(t.Context()); err != nil || len(board) != 0 {
		t.Fatalf("empty ranking = %+v, %v", board, err)
	}
	hunt := []bets.Entrant{{Player: koba, Klepto: true, Rengar: true}, {Player: leo}}
	_ = f.e.Charge(t.Context(), hunt, now)
	if _, err := f.e.Settle(t.Context(), hunt, koba, map[int64]int{koba: 1}, now, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	_ = f.e.Charge(t.Context(), hunt, now.Add(2*time.Minute))
	if _, err := f.e.Settle(t.Context(), hunt, leo, map[int64]int{leo: 1}, now, now.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	board, err := f.e.ArenaRanking(t.Context())
	if err != nil || len(board) != 2 {
		t.Fatalf("ranking = %+v, %v", board, err)
	}
	// Both have one win and one kill; Koba netted 65 - 70, Leo +10.
	if board[0].Nickname != "Leo" || board[0].Wins != 1 || board[0].Losses != 1 || board[0].Kills != 1 || board[0].Won != 10 || board[0].Lost != 0 {
		t.Errorf("first = %+v, want Leo 1-1, 1 kill, +10", board[0])
	}
	if board[1].Nickname != "Koba" || board[1].Won != 65 || board[1].Lost != 70 || board[1].Matches != 2 {
		t.Errorf("second = %+v, want Koba won 65, lost 70 over 2 matches", board[1])
	}
	if balance, err := f.e.Balance(t.Context(), koba); err != nil || balance != 295 {
		t.Errorf("Koba's balance = %d, %v; want 295", balance, err)
	}
}

// TestArenaLoot: Krakens picked up on the map (Águas de Sentina's
// treasure) are paid at the end, to the loser too.
func TestArenaLoot(t *testing.T) {
	f := newFixture(t)
	koba, leo := f.player("Koba"), f.player("Leo")
	now := at(2026, time.December, 8, 12)
	party := []bets.Entrant{{Player: koba}, {Player: leo, Loot: 5}}
	if err := f.e.Charge(t.Context(), party, now); err != nil {
		t.Fatal(err)
	}
	k0, l0 := f.wallet("Koba").Balance, f.wallet("Leo").Balance
	if _, err := f.e.Settle(t.Context(), party, koba, nil, now, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if k, l := f.wallet("Koba").Balance-k0, f.wallet("Leo").Balance-l0; k != 10 || l != 5 {
		t.Errorf("paid: Koba +%d, Leo +%d; want +10, +5", k, l)
	}
}

// TestArenaRankingName: a player with no nickname shows on the ranking by
// the Discord name of the account that claimed them.
func TestArenaRankingName(t *testing.T) {
	f := newFixture(t)
	koba, leo := f.player("Koba"), f.player("Leo")
	if _, err := f.db.ExecContext(t.Context(), `INSERT INTO users (id, discord_id, name, created_at, last_login_at) VALUES (90, 'd90', 'leo.discord', '2026-12-01', '2026-12-01')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(t.Context(), `UPDATE players SET nickname = '', user_id = 90 WHERE id = ?`, leo); err != nil {
		t.Fatal(err)
	}
	now := at(2026, time.December, 9, 12)
	party := []bets.Entrant{{Player: koba}, {Player: leo}}
	_ = f.e.Charge(t.Context(), party, now)
	if _, err := f.e.Settle(t.Context(), party, leo, nil, now, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	board, err := f.e.ArenaRanking(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	names := map[int64]string{}
	for _, r := range board {
		names[r.Player] = r.Nickname
	}
	if names[leo] != "leo.discord" || names[koba] != "Koba" {
		t.Errorf("names = %v; want Leo as leo.discord, Koba as Koba", names)
	}
}
