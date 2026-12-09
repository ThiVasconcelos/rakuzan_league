package accounts

import (
	"errors"
	"fmt"
	"testing"
)

// The tavern's access modes (docs/tavern.md, Access): closed takes no
// guests; approval seats a guest once an admin says so; open seats anyone
// on the spot. A guest who later links a league player keeps their rows.
func TestTavernGuests(t *testing.T) {
	f := newFixture(t, false)
	seat := func(user int64, name string, create bool) (*PlayerRef, TavernAccess) {
		t.Helper()
		p, access, err := f.s.TavernPlayer(t.Context(), user, name, create)
		if err != nil {
			t.Fatal(err)
		}
		return p, access
	}
	// Closed by default: no seat, and asking is refused.
	if p, access := seat(other, "Other", true); p != nil || access.Mode != AccessClosed || access.Status != SeatNone {
		t.Fatalf("closed: %+v %+v", p, access)
	}
	if _, err := f.s.RequestSeat(t.Context(), other, "Other"); !errors.Is(err, ErrTavernClosed) {
		t.Fatalf("closed request: %v, want %v", err, ErrTavernClosed)
	}
	// Approval: the request waits; approved, the guest sits with a player
	// row named after them (numbered past a taken nickname).
	if err := f.s.SetAccessMode(t.Context(), AccessApproval); err != nil {
		t.Fatal(err)
	}
	access, err := f.s.RequestSeat(t.Context(), other, "Koba")
	if err != nil || access.Status != GuestPending {
		t.Fatalf("approval request: %+v, %v", access, err)
	}
	if p, access := seat(other, "Koba", true); p != nil || access.Status != GuestPending {
		t.Fatalf("pending: %+v %+v", p, access)
	}
	guests, err := f.s.Guests(t.Context())
	if err != nil || len(guests) != 1 || guests[0].Status != GuestPending || guests[0].Nickname != "Koba 2" || guests[0].Name != "Other" {
		t.Fatalf("guests = %+v, %v", guests, err)
	}
	if err := f.s.DecideGuest(t.Context(), guests[0].PlayerID, true); err != nil {
		t.Fatal(err)
	}
	guest, access := seat(other, "Koba", false)
	if guest == nil || guest.Nickname != "Koba 2" || access.Status != SeatGuest {
		t.Fatalf("approved: %+v %+v", guest, access)
	}
	if err := f.s.DecideGuest(t.Context(), 9999, true); !errors.Is(err, ErrGuestNotFound) {
		t.Errorf("unknown guest: %v", err)
	}
	// Open: a newcomer sits on first contact, with no request.
	if err := f.s.SetAccessMode(t.Context(), AccessOpen); err != nil {
		t.Fatal(err)
	}
	if p, access := seat(admin, "  The   Admin  ", false); p != nil || access.Status != SeatNone {
		t.Fatalf("open, no create: %+v %+v", p, access)
	}
	if p, access := seat(admin, "  The   Admin  ", true); p == nil || p.Nickname != "The Admin" || access.Status != SeatGuest {
		t.Fatalf("open: %+v %+v", p, access)
	}
	// Linking a league player absorbs the guest: the rows move, the guest
	// row and its player go, one grant stays.
	season := f.value(`SELECT id FROM seasons`)
	f.exec(`INSERT INTO ledger (player_id, season_id, kind, amount, created_at) VALUES (?, ?, 'grant', 500, ?)`, guest.ID, season, instant(start))
	f.exec(`INSERT INTO ledger (player_id, season_id, kind, amount, created_at) VALUES (?, ?, 'slot_spin', -5, ?)`, guest.ID, season, instant(start))
	hugo := f.player("Hugo")
	f.exec(`INSERT INTO ledger (player_id, season_id, kind, amount, created_at) VALUES (?, ?, 'grant', 300, ?)`, hugo, season, instant(start))
	koba := f.player("Koba")
	f.exec(`INSERT INTO arena_matches (season_id, players, winner_id, pot, kills, started_at, ended_at) VALUES (?, ?, ?, 0, ?, ?, ?)`,
		season, fmt.Sprintf("[%d,%d]", guest.ID, koba), guest.ID, fmt.Sprintf(`{"%d":2,"%d":1}`, guest.ID, koba), instant(start), instant(start))
	if _, _, err := f.s.Link(t.Context(), admin, other, hugo); err != nil {
		t.Fatal(err)
	}
	if got := f.value(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id = ?`, hugo); got != int64(295) {
		t.Errorf("Hugo's ledger after absorbing = %v, want 295 (one grant of 300, the spin)", got)
	}
	if got := f.value(`SELECT COUNT(*) FROM players WHERE id = ?`, guest.ID); got != int64(0) {
		t.Errorf("guest player still there: %v", got)
	}
	// The arena's matches name Hugo now: winner, roster and kills.
	var roster, kills string
	var winner int64
	if err := f.db.QueryRowContext(t.Context(), `SELECT players, kills, winner_id FROM arena_matches`).Scan(&roster, &kills, &winner); err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("[%d,%d]", hugo, koba); roster != want || winner != hugo || kills != fmt.Sprintf(`{"%d":2,"%d":1}`, hugo, koba) {
		t.Errorf("arena match after absorbing: players %s (want %s), winner %d, kills %s", roster, want, winner, kills)
	}
	if p, access := seat(other, "Other", true); p == nil || p.ID != hugo || access.Status != SeatPlayer {
		t.Errorf("after the link: %+v %+v", p, access)
	}
}
