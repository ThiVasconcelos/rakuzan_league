package accounts

import (
	"errors"
	"testing"
)

// A release: the president asks, the admin drops the player (a signed free
// agent goes back on the board); the president's own entry is refused, as
// is a second request for the same player.
func TestReleases(t *testing.T) {
	f := newFixture(t, false)
	koba, hugo := f.player("Koba"), f.player("Hugo")
	f.exec(`UPDATE roster_entries SET is_president = 0 WHERE team_id = ?`, teamGEN)
	f.exec(`UPDATE roster_entries SET is_president = 1 WHERE team_id = ? AND player_id = ?`, teamGEN, hugo)

	if _, err := f.s.RequestRelease(t.Context(), nelly, teamGEN, hugo); !errors.Is(err, ErrPresidentEntry) {
		t.Errorf("the president's entry: %v, want ErrPresidentEntry", err)
	}
	if _, err := f.s.RequestRelease(t.Context(), nelly, teamGEN, f.player("Sato")); !errors.Is(err, ErrNotOnRoster) {
		t.Errorf("another team's player: %v, want ErrNotOnRoster", err)
	}
	l, err := f.s.RequestRelease(t.Context(), nelly, teamGEN, koba)
	if err != nil || l.Status != StatusPending || l.Player.Nickname != "Koba" || l.Team.ID != teamGEN || l.User != nil {
		t.Fatalf("release = %+v, %v", l, err)
	}
	if _, err := f.s.RequestRelease(t.Context(), nelly, teamGEN, koba); !errors.Is(err, ErrReleasePending) {
		t.Errorf("twice: %v, want ErrReleasePending", err)
	}
	pending, err := f.s.PendingReleases(t.Context())
	if err != nil || len(pending) != 1 || pending[0].ID != l.ID || pending[0].User == nil {
		t.Fatalf("pending = %+v, %v", pending, err)
	}
	if err := f.s.CancelRelease(t.Context(), nelly, teamJDG, l.ID); !errors.Is(err, ErrReleaseNotFound) {
		t.Errorf("another team cancelling: %v", err)
	}
	if err := f.s.ApproveRelease(t.Context(), admin, l.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.value(`SELECT COUNT(*) FROM roster_entries WHERE team_id = ? AND player_id = ?`, teamGEN, koba); n != int64(0) {
		t.Errorf("Koba still on GEN: %v entries", n)
	}
	if err := f.s.ApproveRelease(t.Context(), admin, l.ID); !errors.Is(err, ErrNotPending) {
		t.Errorf("approving twice: %v", err)
	}
	mine, err := f.s.TeamReleases(t.Context(), teamGEN)
	if err != nil || len(mine) != 1 || mine[0].Status != StatusApproved || mine[0].DecidedAt == nil {
		t.Errorf("team releases = %+v, %v", mine, err)
	}
	// A second request is rejected, then one cancelled by the president.
	l, err = f.s.RequestRelease(t.Context(), nelly, teamGEN, f.player("Pitbull"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.RejectRelease(t.Context(), admin, l.ID); err != nil {
		t.Fatal(err)
	}
	l, err = f.s.RequestRelease(t.Context(), nelly, teamGEN, f.player("Pitbull"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.CancelRelease(t.Context(), nelly, teamGEN, l.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.value(`SELECT COUNT(*) FROM roster_entries WHERE team_id = ? AND status = 'approved'`, teamGEN); n.(int64) < 1 {
		t.Errorf("GEN lost players it should not: %v", n)
	}
}

// A trade: offered by one president, answered by the other, decided by the
// admin, who swaps the two players; positions follow where free.
func TestTrades(t *testing.T) {
	f := newFixture(t, false)
	koba, sato := f.player("Koba"), f.player("Sato")
	f.exec(`UPDATE roster_entries SET is_president = 0 WHERE team_id IN (?, ?)`, teamGEN, teamJDG)
	f.exec(`UPDATE roster_entries SET position = 'mid' WHERE team_id = ? AND player_id = ?`, teamGEN, koba)
	f.exec(`UPDATE roster_entries SET position = 'top' WHERE team_id = ? AND player_id = ?`, teamJDG, sato)
	f.exec(`UPDATE roster_entries SET position = NULL WHERE team_id = ? AND player_id <> ? AND position = 'top'`, teamGEN, koba)
	f.exec(`UPDATE roster_entries SET position = 'mid' WHERE team_id = ? AND player_id = ?`, teamJDG, f.player("Gala"))

	if _, err := f.s.OfferTrade(t.Context(), nelly, teamGEN, koba, teamGEN, sato, 0); !errors.Is(err, ErrSameTeam) {
		t.Errorf("same team: %v", err)
	}
	if _, err := f.s.OfferTrade(t.Context(), nelly, teamGEN, sato, teamJDG, koba, 0); !errors.Is(err, ErrNotOnRoster) {
		t.Errorf("offering another team's player: %v", err)
	}
	d, err := f.s.OfferTrade(t.Context(), nelly, teamGEN, koba, teamJDG, sato, 0)
	if err != nil || d.Status != StatusPending || d.From.ID != teamGEN || d.To.ID != teamJDG ||
		d.Offered.Nickname != "Koba" || d.Wanted.Nickname != "Sato" || d.User != nil {
		t.Fatalf("trade = %+v, %v", d, err)
	}
	if _, err := f.s.OfferTrade(t.Context(), nelly, teamGEN, koba, teamJDG, f.player("Gala"), 0); !errors.Is(err, ErrTradePending) {
		t.Errorf("Koba in two trades: %v", err)
	}
	if _, err := f.s.RequestRelease(t.Context(), nelly, teamGEN, koba); !errors.Is(err, ErrTradePending) {
		t.Errorf("releasing a traded player: %v", err)
	}
	// Nobody but JDG's president answers; the admin cannot decide before.
	if err := f.s.AnswerTrade(t.Context(), nelly, teamGEN, d.ID, true); !errors.Is(err, ErrTradeNotFound) {
		t.Errorf("the offering team answering: %v", err)
	}
	if err := f.s.ApproveTrade(t.Context(), admin, d.ID); !errors.Is(err, ErrNotPending) {
		t.Errorf("approving before the answer: %v", err)
	}
	if pending, err := f.s.PendingTrades(t.Context()); err != nil || len(pending) != 0 {
		t.Errorf("admin's pending trades before the answer = %+v, %v", pending, err)
	}
	if err := f.s.AnswerTrade(t.Context(), other, teamJDG, d.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := f.s.AnswerTrade(t.Context(), other, teamJDG, d.ID, false); !errors.Is(err, ErrNotPending) {
		t.Errorf("answering twice: %v", err)
	}
	pending, err := f.s.PendingTrades(t.Context())
	if err != nil || len(pending) != 1 || pending[0].Status != StatusAccepted || pending[0].AnsweredAt == nil || pending[0].User == nil {
		t.Fatalf("admin's pending trades = %+v, %v", pending, err)
	}
	if err := f.s.ApproveTrade(t.Context(), admin, d.ID); err != nil {
		t.Fatal(err)
	}
	// Koba is on JDG as a mid — taken by Gala, so with no position; Sato on
	// GEN keeps top, free there.
	if got := f.value(`SELECT COALESCE(position, '') || '@' || team_id FROM roster_entries WHERE player_id = ?`, koba); got != "@1" {
		t.Errorf("Koba after the trade: %v, want @1 (JDG, no position)", got)
	}
	if got := f.value(`SELECT COALESCE(position, '') || '@' || team_id FROM roster_entries WHERE player_id = ?`, sato); got != "top@3" {
		t.Errorf("Sato after the trade: %v, want top@3", got)
	}
	mine, err := f.s.TeamTrades(t.Context(), teamJDG)
	if err != nil || len(mine) != 1 || mine[0].Status != StatusApproved || mine[0].DecidedAt == nil {
		t.Errorf("JDG's trades = %+v, %v", mine, err)
	}
	// The other side sees it too (a team id other than the season's: JDG's
	// is 1, the season's too, which hid a query that matched the season).
	if theirs, err := f.s.TeamTrades(t.Context(), teamGEN); err != nil || len(theirs) != 1 {
		t.Errorf("GEN's trades = %+v, %v", theirs, err)
	}

	// Declined, cancelled and rejected trades.
	hugo, gala := f.player("Hugo"), f.player("Gala")
	d, err = f.s.OfferTrade(t.Context(), nelly, teamGEN, hugo, teamJDG, gala, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.AnswerTrade(t.Context(), other, teamJDG, d.ID, false); err != nil {
		t.Fatal(err)
	}
	if got := f.value(`SELECT status FROM trades WHERE id = ?`, d.ID); got != "declined" {
		t.Errorf("declined trade = %v", got)
	}
	d, err = f.s.OfferTrade(t.Context(), nelly, teamGEN, hugo, teamJDG, gala, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.CancelTrade(t.Context(), other, teamJDG, d.ID); !errors.Is(err, ErrTradeNotFound) {
		t.Errorf("the other team cancelling: %v", err)
	}
	if err := f.s.CancelTrade(t.Context(), nelly, teamGEN, d.ID); err != nil {
		t.Fatal(err)
	}
	d, err = f.s.OfferTrade(t.Context(), nelly, teamGEN, hugo, teamJDG, gala, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.RejectTrade(t.Context(), admin, d.ID); !errors.Is(err, ErrNotPending) {
		t.Errorf("rejecting before the answer: %v", err)
	}
	if err := f.s.AnswerTrade(t.Context(), other, teamJDG, d.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := f.s.RejectTrade(t.Context(), admin, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.s.RejectTrade(t.Context(), admin, 999); !errors.Is(err, ErrTradeNotFound) {
		t.Errorf("rejecting an unknown trade: %v", err)
	}
	if got := f.value(`SELECT team_id FROM roster_entries WHERE player_id = ?`, hugo); got != int64(teamGEN) {
		t.Errorf("Hugo after a rejected trade: team %v", got)
	}
}

// TestTradeKrakens: the offering president's Krakens are held as the offer
// goes out, back on a no, a cancel or a rejection, paid to the other
// president when an admin approves; never more than the wallet holds.
func TestTradeKrakens(t *testing.T) {
	f := newFixture(t, false)
	season := f.value(`SELECT id FROM seasons`)
	pick := func(team int64, not ...any) int64 {
		args := append([]any{team}, not...)
		return f.value(`SELECT player_id FROM roster_entries WHERE team_id = ? AND status = 'approved' AND player_id NOT IN (?, ?) ORDER BY player_id LIMIT 1`, args...).(int64)
	}
	koba, sato := f.player("Koba"), f.player("Sato")
	f.exec(`UPDATE roster_entries SET is_president = 0 WHERE team_id IN (?, ?)`, teamGEN, teamJDG)
	genPres, jdgPres := pick(teamGEN, koba, f.player("Hugo")), pick(teamJDG, sato, f.player("Gala"))
	f.exec(`UPDATE roster_entries SET is_president = 1 WHERE team_id = ? AND player_id = ?`, teamGEN, genPres)
	f.exec(`UPDATE roster_entries SET is_president = 1 WHERE team_id = ? AND player_id = ?`, teamJDG, jdgPres)
	f.exec(`INSERT INTO ledger (player_id, season_id, kind, amount, created_at) VALUES (?, ?, 'grant', 300, ?)`, genPres, season, instant(start))
	wallet := func(p int64) int64 {
		return f.value(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE player_id = ?`, p).(int64)
	}
	if _, err := f.s.OfferTrade(t.Context(), nelly, teamGEN, koba, teamJDG, sato, 500); !errors.Is(err, ErrNotEnoughKrakens) {
		t.Errorf("more than the wallet: %v", err)
	}
	if _, err := f.s.OfferTrade(t.Context(), nelly, teamGEN, koba, teamJDG, sato, -1); !errors.Is(err, ErrInvalidKrakens) {
		t.Errorf("negative Krakens: %v", err)
	}
	// Held, then back on a no.
	d, err := f.s.OfferTrade(t.Context(), nelly, teamGEN, koba, teamJDG, sato, 100)
	if err != nil || d.Krakens != 100 || wallet(genPres) != 200 {
		t.Fatalf("offer with 100: %+v, %v; wallet %d, want 200", d, err, wallet(genPres))
	}
	if err := f.s.AnswerTrade(t.Context(), other, teamJDG, d.ID, false); err != nil || wallet(genPres) != 300 {
		t.Fatalf("declined: %v; wallet %d, want 300", err, wallet(genPres))
	}
	// Held, then back on a cancel.
	d, _ = f.s.OfferTrade(t.Context(), nelly, teamGEN, koba, teamJDG, sato, 50)
	if err := f.s.CancelTrade(t.Context(), nelly, teamGEN, d.ID); err != nil || wallet(genPres) != 300 {
		t.Fatalf("cancelled: %v; wallet %d, want 300", err, wallet(genPres))
	}
	// Held, accepted, rejected by the admin: back.
	d, _ = f.s.OfferTrade(t.Context(), nelly, teamGEN, koba, teamJDG, sato, 70)
	_ = f.s.AnswerTrade(t.Context(), other, teamJDG, d.ID, true)
	if err := f.s.RejectTrade(t.Context(), admin, d.ID); err != nil || wallet(genPres) != 300 {
		t.Fatalf("rejected: %v; wallet %d, want 300", err, wallet(genPres))
	}
	// Held, accepted, approved: paid to JDG's president.
	before := wallet(jdgPres)
	d, _ = f.s.OfferTrade(t.Context(), nelly, teamGEN, koba, teamJDG, sato, 120)
	_ = f.s.AnswerTrade(t.Context(), other, teamJDG, d.ID, true)
	if err := f.s.ApproveTrade(t.Context(), admin, d.ID); err != nil {
		t.Fatal(err)
	}
	if wallet(genPres) != 180 || wallet(jdgPres)-before != 120 {
		t.Errorf("approved: GEN's president %d (want 180), JDG's +%d (want +120)", wallet(genPres), wallet(jdgPres)-before)
	}
	if mine, _ := f.s.TeamTrades(t.Context(), teamGEN); len(mine) == 0 || mine[0].Krakens != 120 {
		t.Errorf("GEN's latest trade = %+v, want 120 Krakens", mine)
	}
}
