package bets_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
)

// TestTickets: closed until an admin opens the sale; once it opened,
// whoever played a championship game picks their free ticket's number;
// buying takes 100 a ticket, numbers are unique, and the table lists them.
func TestTickets(t *testing.T) {
	f := newFixture(t)
	f.e.Seed(11)
	koba, leo := f.player("Koba"), f.player("Leo")
	now := at(2026, time.December, 8, 12)
	if _, err := f.e.BuyTickets(t.Context(), koba, 1, now); !errors.Is(err, bets.ErrSaleClosed) {
		t.Fatalf("buy while closed: %v, want %v", err, bets.ErrSaleClosed)
	}
	// Koba played a championship game (a series game with a line of his).
	f.result(f.series("JDG", "MDP"), nil)
	f.exec(`INSERT INTO series_games (series_id, number, match_id, blue_team_id, winner_team_id, duration, played_at)
		VALUES (?1, 1, 'BR1_t1', ?2, ?2, 1800, '2026-12-09T23:00:00Z')`, f.series("JDG", "MDP"), f.team("JDG"))
	f.exec(`INSERT INTO series_game_players (game_id, player_id, team_id, position, champion_id, kills, deaths, assists, cs, gold, damage, vision_score, kill_participation)
		VALUES ((SELECT MAX(id) FROM series_games), ?, ?, 'mid', 103, 5, 2, 9, 240, 13002, 24311, 31, 0.52)`, koba, f.team("JDG"))
	if _, err := f.e.PickFree(t.Context(), koba, 4821, now); !errors.Is(err, bets.ErrNoFreeTicket) {
		t.Fatalf("pick before the sale opened: %v, want %v", err, bets.ErrNoFreeTicket)
	}
	pending, err := f.e.SetSale(t.Context(), true, now)
	if err != nil || pending != 1 {
		t.Fatalf("open: pending %d, %v; want 1 (Koba played)", pending, err)
	}
	if _, err := f.e.PickFree(t.Context(), leo, 4821, now); !errors.Is(err, bets.ErrNoFreeTicket) {
		t.Errorf("Leo never played: %v, want %v", err, bets.ErrNoFreeTicket)
	}
	if _, err := f.e.PickFree(t.Context(), koba, 999, now); !errors.Is(err, bets.ErrBadNumber) {
		t.Errorf("999: %v, want %v", err, bets.ErrBadNumber)
	}
	if kt, _ := f.e.Table(t.Context(), koba, now); !kt.Tickets.FreeToPick {
		t.Errorf("Koba's free ticket should be his to pick: %+v", kt.Tickets)
	}
	if tk, err := f.e.PickFree(t.Context(), koba, 4821, now); err != nil || tk.Number != 4821 || !tk.Guaranteed {
		t.Fatalf("pick 4821 = %+v, %v", tk, err)
	}
	if _, err := f.e.PickFree(t.Context(), koba, 4822, now); !errors.Is(err, bets.ErrNoFreeTicket) {
		t.Errorf("pick twice: %v, want %v", err, bets.ErrNoFreeTicket)
	}
	// Nobody is left to pick, and a bought ticket never lands on 4821.
	if pending, err := f.e.SetSale(t.Context(), true, now.Add(time.Minute)); err != nil || pending != 0 {
		t.Errorf("open again: pending %d, %v; want 0", pending, err)
	}
	for _, bad := range []int{0, 21} {
		if _, err := f.e.BuyTickets(t.Context(), leo, bad, now); !errors.Is(err, bets.ErrBadTicketCount) {
			t.Errorf("%d tickets: %v, want %v", bad, err, bets.ErrBadTicketCount)
		}
	}
	if _, err := f.e.BuyTickets(t.Context(), leo, 4, now); !errors.Is(err, bets.ErrBroke) {
		t.Errorf("400 of 300: %v, want %v", err, bets.ErrBroke)
	}
	bought, err := f.e.BuyTickets(t.Context(), leo, 2, now)
	if err != nil || len(bought) != 2 || bought[0].Number == bought[1].Number {
		t.Fatalf("buy 2 = %+v, %v", bought, err)
	}
	if got := f.wallet("Leo").Balance; got != 100 {
		t.Errorf("Leo's balance = %d, want 100", got)
	}
	table, err := f.e.Table(t.Context(), leo, now)
	if err != nil || !table.Tickets.SaleOpen || len(table.Tickets.Mine) != 2 || table.Tickets.Sold != 3 || table.Tickets.Holders != 2 {
		t.Errorf("Leo's tickets = %+v, %v; want 2 of 3, 2 holders, open", table.Tickets, err)
	}
	kt, _ := f.e.Table(t.Context(), koba, now)
	if len(kt.Tickets.Mine) != 1 || !kt.Tickets.Mine[0].Guaranteed || kt.Tickets.Mine[0].Number != 4821 || kt.Tickets.FreeToPick {
		t.Errorf("Koba's tickets = %+v, want the picked 4821 and nothing left to pick", kt.Tickets)
	}
	holders, err := f.e.Holders(t.Context(), now)
	if err != nil || len(holders) != 3 {
		t.Errorf("holders = %+v, %v; want 3", holders, err)
	}
	// The rich table counts tickets at their price: Leo, 100 Krakens and
	// two tickets, totals 300 and ranks with the untouched 300s by name;
	// Koba, 300 and the free ticket, totals 400 and leads alone.
	board := f.leaderboard()
	if board[0].Nickname != "Koba" || board[0].Tickets != 1 || board[0].Total != 400 {
		t.Errorf("richest = %+v, want Koba with 1 ticket, total 400", board[0])
	}
	for _, r := range board {
		if r.Nickname == "Leo" && (r.Balance != 100 || r.Tickets != 2 || r.Total != 300) {
			t.Errorf("Leo = %+v, want 100 + 2 tickets = 300", r)
		}
	}
	for _, h := range holders {
		if h.Number == 4821 && h.PlayerID != koba {
			t.Errorf("4821 handed out twice: %+v", holders)
		}
	}
	for i := 1; i < len(holders); i++ {
		if holders[i].Number <= holders[i-1].Number {
			t.Errorf("holders not by number: %+v", holders)
		}
	}
	if _, err := f.e.SetSale(t.Context(), false, now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.e.BuyTickets(t.Context(), leo, 1, now); !errors.Is(err, bets.ErrSaleClosed) {
		t.Errorf("buy after closing: %v, want %v", err, bets.ErrSaleClosed)
	}
	f.checkConservation()
}
