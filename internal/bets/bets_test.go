package bets_test

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

const seedPath = "../../seed/season-2026-27.json"

var saoPaulo = func() *time.Location {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic(err)
	}
	return loc
}()

func at(year int, month time.Month, day, hour int) time.Time {
	return time.Date(year, month, day, hour, 0, 0, 0, saoPaulo)
}

// Round 1 runs Monday 2026-12-07 to Sunday 2026-12-13, round 2 the week
// after.
var (
	round1Mon = at(2026, time.December, 7, 0)
	round1Tue = at(2026, time.December, 8, 12)
	round1Sat = at(2026, time.December, 12, 0) // windows without an agreed time close
	round1Sun = at(2026, time.December, 13, 20)
	round2Mon = at(2026, time.December, 14, 0)
	round2Tue = at(2026, time.December, 15, 12)
	round2Sat = at(2026, time.December, 19, 0)
	round2Sun = at(2026, time.December, 20, 20)
)

type fixture struct {
	t  *testing.T
	db *sql.DB
	e  *bets.Engine
}

// newFixture returns an engine over a fresh database seeded with the
// 2026/27 season.
// testRules are the rules the tests were written against: a 300 starting
// balance (the league plays with 1,000 since 2026-12-06).
func testRules() bets.Rules {
	r := bets.DefaultRules()
	r.StartingBalance = 300
	r.Odds.CrowdPercent = 0 // even odds, 1.90, unless a test sets strengths or the crowd
	return r
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	seed, err := league.ReadSeedFile(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(t.Context(), conn, false); err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, db: conn, e: bets.New(conn, testRules())}
}

func (f *fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.ExecContext(f.t.Context(), query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) scalar(query string, args ...any) int64 {
	f.t.Helper()
	var n int64
	if err := f.db.QueryRowContext(f.t.Context(), query, args...).Scan(&n); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
	return n
}

func (f *fixture) player(nickname string) int64 {
	f.t.Helper()
	return f.scalar(`SELECT id FROM players WHERE nickname = ?`, nickname)
}

func (f *fixture) team(tag string) int64 {
	f.t.Helper()
	return f.scalar(`SELECT id FROM teams WHERE tag = ?`, tag)
}

// series is the regular season series between two teams, sides in order.
func (f *fixture) series(a, b string) int64 {
	f.t.Helper()
	return f.scalar(`
		SELECT se.id FROM series se
		JOIN teams ta ON ta.id = se.team_a_id JOIN teams tb ON tb.id = se.team_b_id
		WHERE ta.tag = ? AND tb.tag = ?`, a, b)
}

func (f *fixture) playoff(kind league.StageKind) int64 {
	f.t.Helper()
	return f.scalar(`SELECT se.id FROM series se JOIN stages st ON st.id = se.stage_id WHERE st.kind = ?`, kind)
}

// join adds a player to a team's roster.
func (f *fixture) join(nickname, tag, status string) {
	f.t.Helper()
	f.exec(`INSERT INTO players (nickname) VALUES (?) ON CONFLICT DO NOTHING`, nickname)
	f.exec(`INSERT INTO roster_entries (team_id, player_id, position, status) VALUES (?, ?, 'substitute', ?)`,
		f.team(tag), f.player(nickname), status)
}

// result enters, corrects or (nil) removes a series result.
func (f *fixture) result(series int64, r *league.Result) {
	f.t.Helper()
	if r == nil {
		f.exec(`UPDATE series SET score_a = NULL, score_b = NULL, walkover = 0 WHERE id = ?`, series)
		return
	}
	f.exec(`UPDATE series SET score_a = ?, score_b = ?, walkover = ? WHERE id = ?`,
		r.ScoreA, r.ScoreB, r.Walkover, series)
}

// agree records the agreed time of a series.
func (f *fixture) agree(series int64, when time.Time) {
	f.t.Helper()
	f.exec(`UPDATE series SET scheduled_at = ? WHERE id = ?`, when.UTC().Format(time.RFC3339), series)
}

func (f *fixture) sync(now time.Time) {
	f.t.Helper()
	if err := f.e.Sync(f.t.Context(), now); err != nil {
		f.t.Fatalf("Sync(%s) = %v", now, err)
	}
}

func (f *fixture) bet(nickname string, series int64, tag string, stake int64, now time.Time) {
	f.t.Helper()
	if err := f.e.PlaceBet(f.t.Context(), f.player(nickname), series, f.team(tag), stake, now); err != nil {
		f.t.Fatalf("%s bets %d on %s: %v", nickname, stake, tag, err)
	}
}

func (f *fixture) wallet(nickname string) bets.Wallet {
	f.t.Helper()
	w, err := f.e.Wallet(f.t.Context(), f.player(nickname))
	if err != nil {
		f.t.Fatal(err)
	}
	return w
}

func (f *fixture) pot() int64 {
	f.t.Helper()
	pot, err := f.e.Pot(f.t.Context())
	if err != nil {
		f.t.Fatal(err)
	}
	return pot
}

// debt is what every borrower still owes Vel'Koz.
func (f *fixture) debt() int64 {
	f.t.Helper()
	return f.scalar(`SELECT (SELECT COALESCE(SUM(owed), 0) FROM loans) +
		(SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE kind = 'loan_repayment')`)
}

func (f *fixture) leaderboard() []bets.Rich {
	f.t.Helper()
	board, err := f.e.Leaderboard(f.t.Context())
	if err != nil {
		f.t.Fatal(err)
	}
	return board
}

// flows nets a series' ledger rows of one kind by nickname, "pot" for the
// alley pot, leaving out what nets to zero.
func (f *fixture) flows(series int64, kind bets.Kind) map[string]int64 {
	f.t.Helper()
	rows, err := f.db.QueryContext(f.t.Context(), `
		SELECT COALESCE(p.nickname, 'pot'), SUM(l.amount)
		FROM ledger l LEFT JOIN players p ON p.id = l.player_id
		WHERE l.series_id = ? AND l.kind = ?
		GROUP BY l.player_id HAVING SUM(l.amount) <> 0`, series, kind)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var (
			who    string
			amount int64
		)
		if err := rows.Scan(&who, &amount); err != nil {
			f.t.Fatal(err)
		}
		out[who] = amount
	}
	return out
}

// checkConservation asserts no Kraken is made or lost: what came in
// (grants, alms, loans) is in balances, the pot, Vel'Koz's repayments or
// stakes on series not settled yet.
func (f *fixture) checkConservation() {
	f.t.Helper()
	in := f.scalar(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE kind IN ('grant', 'alms', 'loan', 'slot_win')`)
	spent := -f.scalar(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE kind IN ('slot_spin', 'slot_loss', 'ticket', 'arena_entry')`)
	in += f.scalar(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE kind = 'arena_pot'`)
	// The house pays the winners (docs/tavern.md, Bets): on settled series,
	// stakes + payouts (players' and the pot's) + refunds is what it made.
	in += f.scalar(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE kind IN ('payout', 'refund')`)
	in += f.scalar(`
		SELECT COALESCE(SUM(l.amount), 0) FROM ledger l JOIN bet_series bs ON bs.series_id = l.series_id
		WHERE l.kind = 'stake' AND bs.winner_id IS NOT NULL`)
	repaid := -f.scalar(`SELECT COALESCE(SUM(amount), 0) FROM ledger WHERE kind = 'loan_repayment'`)
	open := f.scalar(`
		SELECT COALESCE(SUM(b.stake), 0) FROM bets b
		LEFT JOIN bet_series bs ON bs.series_id = b.series_id
		WHERE bs.winner_id IS NULL
			AND b.id = (SELECT MAX(id) FROM bets WHERE player_id = b.player_id AND series_id = b.series_id)`)
	var balances int64
	for _, r := range f.leaderboard() {
		balances += r.Balance
	}
	pot := f.pot()
	in -= spent
	if in != balances+pot+repaid+open {
		f.t.Errorf("in %d != balances %d + pot %d + repaid %d + open stakes %d", in, balances, pot, repaid, open)
	}
	if pot < 0 {
		f.t.Errorf("pot = %d, want >= 0", pot)
	}
}

func TestMinimumStake(t *testing.T) {
	rules := bets.DefaultRules()
	tests := []struct {
		balance, want int64
	}{
		{-20, 0}, // a correction can leave a balance below zero: broke
		{0, 0},
		{5, 5}, // capped at the balance
		{9, 9},
		{10, 10},
		{99, 10}, // 9.9 rounds up to 10
		{101, 11},
		{300, 30},
	}
	for _, tt := range tests {
		if got := rules.MinimumStake(tt.balance); got != tt.want {
			t.Errorf("MinimumStake(%d) = %d, want %d", tt.balance, got, tt.want)
		}
	}
}

func TestPlaceBet(t *testing.T) {
	agreed := func(when time.Time) func(*fixture) {
		return func(f *fixture) { f.agree(f.series("JDG", "MDP"), when) }
	}
	wednesday21 := at(2026, time.December, 9, 21)
	sunday15 := at(2026, time.December, 13, 15)
	allIn := func(f *fixture) { f.bet("Brandao", f.series("JDG", "MDP"), "MDP", 300, round1Tue) }
	tests := []struct {
		name     string
		setup    func(*fixture)
		nickname string
		series   func(*fixture) int64 // default JDG vs MDP
		team     string
		stake    int64
		now      time.Time // default round1Tue
		want     error
	}{
		{name: "outsider backs either side", nickname: "Brandao", team: "MDP", stake: 30},
		{name: "player backs own team", nickname: "Sato", team: "JDG", stake: 30},
		{name: "player backs the opponent", nickname: "Sato", team: "MDP", stake: 30, want: bets.ErrOwnTeam},
		{name: "approved substitute takes part", nickname: "Mike", team: "MDP", stake: 30,
			setup: func(f *fixture) { f.join("Mike", "MDP", "approved") }},
		{name: "pending player is left out", nickname: "Mike", team: "JDG", stake: 30, want: bets.ErrNotParticipant,
			setup: func(f *fixture) { f.join("Mike", "GEN", "pending") }},
		{name: "player off every roster", nickname: "Mike", team: "JDG", stake: 30, want: bets.ErrNotParticipant,
			setup: func(f *fixture) { f.exec(`INSERT INTO players (nickname) VALUES ('Mike')`) }},
		{name: "team not in the series", nickname: "Brandao", team: "GEN", stake: 30, want: bets.ErrNotASide},
		{name: "unknown series", nickname: "Brandao", team: "JDG", stake: 30, want: bets.ErrUnknownSeries,
			series: func(*fixture) int64 { return 1 << 40 }},
		{name: "stake below the minimum", nickname: "Brandao", team: "MDP", stake: 29, want: bets.ErrStakeTooLow},
		{name: "all in", nickname: "Brandao", team: "MDP", stake: 300},
		{name: "stake above the balance", nickname: "Brandao", team: "MDP", stake: 301, want: bets.ErrStakeTooHigh},
		{name: "broke", nickname: "Brandao", team: "MDP", stake: 10, want: bets.ErrBroke,
			setup: func(f *fixture) { f.bet("Brandao", f.series("MKOI", "KONO"), "MKOI", 300, round1Tue) }},
		{name: "before Monday 00:00", nickname: "Brandao", team: "MDP", stake: 30, want: bets.ErrWindowClosed,
			now: round1Mon.Add(-time.Second)},
		{name: "Monday 00:00", nickname: "Brandao", team: "MDP", stake: 30, now: round1Mon},
		{name: "last second before Saturday", nickname: "Brandao", team: "MDP", stake: 30,
			now: round1Sat.Add(-time.Second)},
		{name: "Saturday 00:00 without an agreed time", nickname: "Brandao", team: "MDP", stake: 30,
			now: round1Sat, want: bets.ErrWindowClosed},
		{name: "last second before the agreed time", nickname: "Brandao", team: "MDP", stake: 30,
			setup: agreed(wednesday21), now: wednesday21.Add(-time.Second)},
		{name: "at the agreed time", nickname: "Brandao", team: "MDP", stake: 30,
			setup: agreed(wednesday21), now: wednesday21, want: bets.ErrWindowClosed},
		{name: "agreed on Sunday: open on Saturday", nickname: "Brandao", team: "MDP", stake: 30,
			setup: agreed(sunday15), now: at(2026, time.December, 12, 10)},
		// A stake counts as spent, so a bet is never lowered: going all in
		// cannot claim alms, or dodge the fines of windows closing meanwhile,
		// and then take the stake back.
		{name: "lowered after claiming alms", nickname: "Brandao", team: "MDP", stake: 30, want: bets.ErrStakeTooLow,
			setup: func(f *fixture) {
				allIn(f)
				if err := f.e.TakeAlms(f.t.Context(), f.player("Brandao"), round1Tue); err != nil {
					f.t.Fatalf("alms when all in: %v", err)
				}
			}},
		{name: "lowered after the other windows closed", nickname: "Brandao", team: "MDP", stake: 30,
			want: bets.ErrStakeTooLow, now: at(2026, time.December, 12, 10),
			setup: func(f *fixture) {
				agreed(sunday15)(f)
				allIn(f)
			}},
		{name: "result already in", nickname: "Brandao", team: "MDP", stake: 30, want: bets.ErrWindowClosed,
			setup: func(f *fixture) { f.result(f.series("JDG", "MDP"), &league.Result{ScoreA: 2}) }},
		{name: "playoff sides undecided", nickname: "Brandao", team: "MKOI", stake: 10, want: bets.ErrSidesUndecided,
			series: func(f *fixture) int64 { return f.playoff(league.StageSemifinal) },
			now:    at(2027, time.January, 25, 12)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if tt.setup != nil {
				tt.setup(f)
			}
			series := f.series("JDG", "MDP")
			if tt.series != nil {
				series = tt.series(f)
			}
			now := cmp.Or(tt.now, round1Tue)
			err := f.e.PlaceBet(t.Context(), f.player(tt.nickname), series, f.team(tt.team), tt.stake, now)
			if !errors.Is(err, tt.want) {
				t.Fatalf("PlaceBet() = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestChangeBet(t *testing.T) {
	f := newFixture(t)
	series := f.series("JDG", "MDP")
	steps := []struct {
		team        string
		stake       int64
		want        error
		wantBalance int64
	}{
		{"MDP", 100, nil, 200},
		{"MDP", 99, bets.ErrStakeTooLow, 200}, // never lowered
		{"JDG", 100, nil, 200},                // moved to the other side
		{"JDG", 300, nil, 0},                  // raised
		{"MDP", 301, bets.ErrStakeTooHigh, 0},
	}
	for _, s := range steps {
		err := f.e.PlaceBet(t.Context(), f.player("Brandao"), series, f.team(s.team), s.stake, round1Tue)
		if !errors.Is(err, s.want) {
			t.Fatalf("bet %d on %s = %v, want %v", s.stake, s.team, err, s.want)
		}
		if got := f.wallet("Brandao").Balance; got != s.wantBalance {
			t.Errorf("after bet %d on %s: balance %d, want %d", s.stake, s.team, got, s.wantBalance)
		}
	}
	placed, err := f.e.Bets(t.Context(), f.player("Brandao"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []bets.Bet{{SeriesID: series, TeamID: f.team("JDG"), Stake: 300, Odds: 190, Outcome: bets.OutcomePending}}; !slices.Equal(placed, want) {
		t.Errorf("Bets() = %+v, want %+v", placed, want)
	}
}

type placed struct {
	nickname string
	team     string
	stake    int64
}

func TestSettle(t *testing.T) {
	tests := []struct {
		name   string
		bets   []placed
		result league.Result // JDG vs MDP
		want   map[string]int64
	}{
		{
			name:   "the house pays stake × 1.90; the losing stakes go to the pot",
			bets:   []placed{{"João", "JDG", 40}, {"Mike", "JDG", 60}, {"Brandao", "MDP", 250}, {"Eduzy", "MDP", 250}},
			result: league.Result{ScoreA: 2, ScoreB: 1},
			want:   map[string]int64{"João": 76, "Mike": 114, "pot": 500},
		},
		{
			name:   "the payout is floored",
			bets:   []placed{{"Brandao", "JDG", 30}, {"Eduzy", "JDG", 30}, {"Ikki", "JDG", 30}, {"Koba", "MDP", 100}},
			result: league.Result{ScoreA: 2, ScoreB: 0},
			want:   map[string]int64{"Brandao": 57, "Eduzy": 57, "Ikki": 57, "pot": 100},
		},
		{
			name:   "nobody backed the winner: the losing pool goes to the pot",
			bets:   []placed{{"Koba", "MDP", 100}, {"Brandao", "MDP", 50}},
			result: league.Result{ScoreA: 2, ScoreB: 1},
			want:   map[string]int64{"pot": 150},
		},
		{
			name:   "nobody backed the loser: the house still pays",
			bets:   []placed{{"Koba", "JDG", 50}},
			result: league.Result{ScoreA: 2, ScoreB: 0},
			want:   map[string]int64{"Koba": 95},
		},
		{
			name:   "walkover is a normal result",
			bets:   []placed{{"Brandao", "MDP", 30}, {"Sato", "JDG", 40}},
			result: league.Result{ScoreA: 0, ScoreB: 2, Walkover: true},
			want:   map[string]int64{"Brandao": 57, "pot": 40},
		},
		{
			name:   "double walkover: no winner, every bet lost, nothing paid",
			bets:   []placed{{"Brandao", "MDP", 30}, {"Sato", "JDG", 40}},
			result: league.Result{Walkover: true},
			want:   map[string]int64{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.join("João", "GEN", "approved")
			f.join("Mike", "GEN", "approved")
			series := f.series("JDG", "MDP")
			for _, b := range tt.bets {
				f.bet(b.nickname, series, b.team, b.stake, round1Tue)
			}
			f.result(series, &tt.result)
			f.sync(round1Sun)
			if got := f.flows(series, bets.KindPayout); !maps.Equal(got, tt.want) {
				t.Errorf("payouts = %v, want %v", got, tt.want)
			}
			f.checkConservation()
			// Settled once: a second sync changes nothing.
			rows := f.scalar(`SELECT COUNT(*) FROM ledger`)
			f.sync(round1Sun.Add(time.Hour))
			if n := f.scalar(`SELECT COUNT(*) FROM ledger`); n != rows {
				t.Errorf("a second sync wrote %d ledger rows", n-rows)
			}
			for _, b := range tt.bets {
				mine, err := f.e.Bets(t.Context(), f.player(b.nickname))
				if err != nil {
					t.Fatal(err)
				}
				if want := tt.want[b.nickname] > 0; len(mine) != 1 || (mine[0].Outcome == bets.OutcomeWon) != want ||
					mine[0].Outcome == bets.OutcomePending {
					t.Errorf("%s's bets = %+v, want one settled, won %v", b.nickname, mine, want)
				}
			}
		})
	}
}

func TestFines(t *testing.T) {
	f := newFixture(t)
	jdgMdp, mkoiKono, genAcc := f.series("JDG", "MDP"), f.series("MKOI", "KONO"), f.series("GEN", "ACC")
	f.bet("Brandao", jdgMdp, "MDP", 30, round1Tue)
	f.bet("Eduzy", mkoiKono, "MKOI", 300, round1Tue) // all in: broke when the other windows close
	f.sync(round1Sat)

	type fine struct {
		series, amount int64
	}
	// Windows close in series order; each fine is the minimum stake on the
	// balance left at that moment.
	tests := []struct {
		nickname string
		want     []fine
	}{
		{"Koba", []fine{{jdgMdp, 30}, {mkoiKono, 27}, {genAcc, 25}}},
		{"Brandao", []fine{{mkoiKono, 27}, {genAcc, 25}}},
		{"Eduzy", nil},
	}
	for _, tt := range tests {
		notes, err := f.e.Notifications(t.Context(), f.player(tt.nickname), round1Sat)
		if err != nil {
			t.Fatal(err)
		}
		var got []fine
		for _, n := range notes {
			if n.Kind != bets.KindFine || !n.At.Equal(round1Sat) {
				t.Errorf("%s: notification %+v, want a fine at %s", tt.nickname, n, round1Sat)
			}
			got = append(got, fine{n.SeriesID, -n.Amount})
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s fined %v, want %v", tt.nickname, got, tt.want)
		}
		again, err := f.e.Notifications(t.Context(), f.player(tt.nickname), round1Sat)
		if err != nil || len(again) != 0 {
			t.Errorf("%s: second Notifications() = %v, %v; want none", tt.nickname, again, err)
		}
	}
	fined := -f.scalar(`SELECT SUM(amount) FROM ledger WHERE kind = 'fine' AND player_id IS NOT NULL`)
	if pot := f.pot(); pot != fined {
		t.Errorf("pot = %d, want the %d fined", pot, fined)
	}
	f.checkConservation()
}

// TestFinesOfAnEarlierSeason starts a new season while Koba's round 1 fines
// are unseen: its table does not show them (their series are gone, and so
// is that balance), but marks them seen.
func TestFinesOfAnEarlierSeason(t *testing.T) {
	f := newFixture(t)
	f.sync(round1Tue)
	f.sync(round1Sat) // Koba never bet: three fines
	f.exec(`INSERT INTO seasons (slug, name, timezone) VALUES ('2027-28', 'Next', 'America/Sao_Paulo')`)
	f.exec(`INSERT INTO teams (season_id, tag, name, color) SELECT MAX(id), 'NEW', 'New', '#2f6fd0' FROM seasons`)
	f.join("Koba", "NEW", "approved")
	unseen := func() int64 {
		return f.scalar(`SELECT COUNT(*) FROM notifications n JOIN ledger l ON l.id = n.ledger_id
			WHERE l.player_id = ? AND n.seen_at IS NULL`, f.player("Koba"))
	}
	if n := unseen(); n != 3 {
		t.Fatalf("Koba has %d unseen notifications, want round 1's three fines", n)
	}
	table, err := f.e.Table(t.Context(), f.player("Koba"), round2Mon)
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Notifications) != 0 || table.Wallet.Balance != testRules().StartingBalance {
		t.Errorf("new season: notifications %+v, wallet %+v; want none and a fresh balance",
			table.Notifications, table.Wallet)
	}
	if n := unseen(); n != 0 {
		t.Errorf("%d notifications of the earlier season left unseen", n)
	}
}

// TestNoFineWithoutAWindow syncs through windows that never took bets:
// closing them fines nobody.
func TestNoFineWithoutAWindow(t *testing.T) {
	semifinal := func(f *fixture) int64 { return f.playoff(league.StageSemifinal) }
	tests := []struct {
		name   string
		series func(*fixture) int64
		play   func(*fixture, int64) // ends with the window closed
	}{
		{
			name:   "agreed time before the window opened",
			series: func(f *fixture) int64 { return f.series("JDG", "MDP") },
			play: func(f *fixture, series int64) {
				f.agree(series, round1Mon.Add(-4*time.Hour))
				f.sync(round1Mon.Add(time.Hour))
			},
		},
		{
			name:   "playoff sides undecided",
			series: semifinal,
			play: func(f *fixture, _ int64) {
				f.sync(semiTue)
				f.sync(semiSat.Add(time.Hour))
			},
		},
		{
			name:   "playoff sides decided after the window closed",
			series: semifinal,
			play: func(f *fixture, _ int64) {
				f.sync(semiTue)
				f.finishSeason()
				f.sync(semiSat.Add(time.Hour))
			},
		},
		{
			name:   "result in before the window opened",
			series: func(f *fixture) int64 { return f.series("JDG", "KONO") }, // round 2, played early
			play: func(f *fixture, series int64) {
				f.sync(round1Sun)
				f.result(series, &league.Result{ScoreA: 2})
				for _, now := range []time.Time{round2Mon, round2Tue, round2Sat} {
					f.sync(now)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			series := tt.series(f)
			tt.play(f, series)
			if closed := f.scalar(`SELECT COUNT(*) FROM bet_series WHERE series_id = ? AND closed_at IS NOT NULL`,
				series); closed != 1 {
				t.Fatalf("series not closed")
			}
			if got := f.flows(series, bets.KindFine); len(got) != 0 {
				t.Errorf("fines = %v, want none", got)
			}
		})
	}
}

func TestSyncIsIdempotent(t *testing.T) {
	f := newFixture(t)
	series := f.series("JDG", "MDP")
	steps := []struct {
		name    string
		prepare func()
		now     time.Time
	}{
		{"grant", func() {}, at(2026, time.December, 1, 12)},
		{"grant a newcomer", func() { f.join("Mike", "GEN", "approved") }, at(2026, time.December, 2, 12)},
		{"close", func() {
			f.bet("Brandao", series, "JDG", 40, round1Tue)
			f.bet("Koba", series, "MDP", 70, round1Tue)
		}, round1Sat},
		{"settle", func() { f.result(series, &league.Result{ScoreA: 2, ScoreB: 1}) }, round1Sun},
		{"re-settle", func() { f.result(series, &league.Result{ScoreA: 0, ScoreB: 2}) }, round1Sun.Add(time.Hour)},
	}
	for _, s := range steps {
		s.prepare()
		f.sync(s.now)
		rows := f.scalar(`SELECT COUNT(*) FROM ledger`)
		board := f.leaderboard()
		f.sync(s.now.Add(time.Minute))
		if again := f.scalar(`SELECT COUNT(*) FROM ledger`); again != rows {
			t.Errorf("%s: second Sync added %d ledger rows", s.name, again-rows)
		}
		if again := f.leaderboard(); !slices.Equal(again, board) {
			t.Errorf("%s: second Sync changed balances", s.name)
		}
	}
	if grants := f.scalar(`SELECT COUNT(*) FROM ledger WHERE kind = 'grant'`); grants != 30 {
		t.Errorf("%d grants, want one per participant (30)", grants)
	}
	if got := f.scalar(`SELECT amount FROM ledger WHERE kind = 'grant' AND player_id = ?`, f.player("Mike")); got != 300 {
		t.Errorf("newcomer granted %d, want 300", got)
	}
}

// TestLateAgreedTime records JDG vs MDP's agreed time, Wednesday 21:00,
// only after the match: what was bet from then on does not count.
func TestLateAgreedTime(t *testing.T) {
	wednesday := func(hour int) time.Time { return at(2026, time.December, 9, hour) }
	tests := []struct {
		name        string
		bets        func(f *fixture, series int64) // Brandao's; Koba has 30 on MDP
		afterSettle bool                           // the time is recorded after the series settled
		payouts     map[string]int64
		refunds     map[string]int64
		outcome     bets.Outcome // of Brandao's bet, which ends on JDG
	}{
		{
			name:    "placed before the agreed time",
			bets:    func(f *fixture, s int64) { f.bet("Brandao", s, "JDG", 300, wednesday(20)) },
			payouts: map[string]int64{"Brandao": 570, "pot": 30},
			outcome: bets.OutcomeWon,
		},
		{
			name:    "placed at the agreed time",
			bets:    func(f *fixture, s int64) { f.bet("Brandao", s, "JDG", 300, wednesday(21)) },
			payouts: map[string]int64{"pot": 30},
			refunds: map[string]int64{"Brandao": 300},
			outcome: bets.OutcomeRefunded,
		},
		{
			name:    "placed after the match",
			bets:    func(f *fixture, s int64) { f.bet("Brandao", s, "JDG", 300, wednesday(23)) },
			payouts: map[string]int64{"pot": 30},
			refunds: map[string]int64{"Brandao": 300},
			outcome: bets.OutcomeRefunded,
		},
		{
			name: "moved after the match: it stands as it was",
			bets: func(f *fixture, s int64) {
				f.bet("Brandao", s, "MDP", 30, round1Tue)
				f.bet("Brandao", s, "JDG", 300, wednesday(23))
			},
			payouts: map[string]int64{"pot": 30 + 30},
			refunds: map[string]int64{"Brandao": 300 - 30},
			outcome: bets.OutcomeLost, // the 30 on MDP lost; the raise came back
		},
		{
			name:        "recorded after the settlement",
			bets:        func(f *fixture, s int64) { f.bet("Brandao", s, "JDG", 300, wednesday(23)) },
			afterSettle: true,
			payouts:     map[string]int64{"pot": 30},
			refunds:     map[string]int64{"Brandao": 300},
			outcome:     bets.OutcomeRefunded,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			series := f.series("JDG", "MDP")
			f.bet("Koba", series, "MDP", 30, round1Tue)
			tt.bets(f, series)
			f.result(series, &league.Result{ScoreA: 2})
			if tt.afterSettle {
				f.sync(round1Sun) // settled with the window open until Saturday
			}
			f.agree(series, wednesday(21))
			f.sync(round1Sun.Add(time.Hour))

			if got := f.flows(series, bets.KindPayout); !maps.Equal(got, tt.payouts) {
				t.Errorf("payouts = %v, want %v", got, tt.payouts)
			}
			if got := f.flows(series, bets.KindRefund); !maps.Equal(got, tt.refunds) {
				t.Errorf("refunds = %v, want %v", got, tt.refunds)
			}
			// What came back, and what the history says about it.
			back := tt.payouts["Brandao"] + tt.refunds["Brandao"]
			for nickname, want := range map[string]bets.Bet{
				"Brandao": {SeriesID: series, TeamID: f.team("JDG"), Stake: 300, Odds: 190, Outcome: tt.outcome, Returned: back},
				"Koba":    {SeriesID: series, TeamID: f.team("MDP"), Stake: 30, Odds: 190, Outcome: bets.OutcomeLost},
			} {
				got, err := f.e.Bets(t.Context(), f.player(nickname))
				if err != nil || !slices.Equal(got, []bets.Bet{want}) {
					t.Errorf("%s's bets = %+v, %v; want %+v", nickname, got, err, want)
				}
			}
			f.checkConservation()
		})
	}
}

// TestCorrections enters corrections after the settlement and checks it
// ends where entering them before would have: same balances, debts and pot.
func TestCorrections(t *testing.T) {
	jdgMdp := func(r *league.Result) func(*fixture) {
		return func(f *fixture) { f.result(f.series("JDG", "MDP"), r) }
	}
	tests := []struct {
		name        string
		play        func(*fixture) // bets and results, not settled yet
		settle      time.Time
		corrections []func(*fixture) // entered one after the other
	}{
		{
			name:        "winner corrected",
			play:        (*fixture).betOnRound1,
			settle:      round1Sun,
			corrections: []func(*fixture){jdgMdp(&league.Result{ScoreA: 1, ScoreB: 2})},
		},
		{
			name:        "score corrected, same winner",
			play:        (*fixture).betOnRound1,
			settle:      round1Sun,
			corrections: []func(*fixture){jdgMdp(&league.Result{ScoreA: 2, ScoreB: 0})},
		},
		{
			name:   "result removed, then entered again",
			play:   (*fixture).betOnRound1,
			settle: round1Sun,
			corrections: []func(*fixture){
				jdgMdp(nil),
				jdgMdp(&league.Result{ScoreA: 0, ScoreB: 2, Walkover: true}),
			},
		},
		{
			// MDP beating GEN puts MDP third: the semifinal becomes MKOI vs
			// MDP, still won by MKOI, and Koba's bet on GEN is refunded.
			name: "bracket moved under a settled semifinal",
			play: func(f *fixture) {
				semifinal := f.playoff(league.StageSemifinal)
				f.finishSeason()
				f.result(semifinal, nil)
				f.bet("Koba", semifinal, "GEN", 51, semiTue)
				f.bet("Leo", semifinal, "MKOI", 51, semiTue)
				f.result(semifinal, &league.Result{ScoreA: 3, ScoreB: 1})
			},
			settle:      finalMon,
			corrections: []func(*fixture){func(f *fixture) { f.result(f.series("GEN", "MDP"), &league.Result{ScoreB: 2}) }},
		},
		{
			// Without round 1's payout, round 2's repays the whole 75.
			name:        "debt restored, repaid from a later payout",
			play:        (*fixture).borrow,
			settle:      round2Sun,
			corrections: []func(*fixture){jdgMdp(&league.Result{ScoreA: 1, ScoreB: 2})},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			corrected := newFixture(t)
			tt.play(corrected)
			corrected.sync(tt.settle)
			for i, c := range tt.corrections {
				c(corrected)
				corrected.sync(tt.settle.Add(time.Duration(i+1) * time.Hour))
				corrected.checkConservation()
			}

			direct := newFixture(t)
			tt.play(direct)
			for _, c := range tt.corrections {
				c(direct)
			}
			direct.sync(tt.settle)

			if got, want := corrected.leaderboard(), direct.leaderboard(); !slices.Equal(got, want) {
				t.Errorf("balances = %v, want %v", got, want)
			}
			if got, want := corrected.debt(), direct.debt(); got != want {
				t.Errorf("debt = %d, want %d", got, want)
			}
			if got, want := corrected.pot(), direct.pot(); got != want {
				t.Errorf("pot = %d, want %d", got, want)
			}
		})
	}
}

// betOnRound1 bets on JDG vs MDP, with a flooring leftover, and JDG wins.
func (f *fixture) betOnRound1() {
	f.t.Helper()
	series := f.series("JDG", "MDP")
	f.bet("Brandao", series, "JDG", 40, round1Tue)
	f.bet("Eduzy", series, "JDG", 60, round1Tue)
	f.bet("Koba", series, "MDP", 100, round1Tue)
	f.bet("Leo", series, "MDP", 33, round1Tue)
	f.result(series, &league.Result{ScoreA: 2, ScoreB: 1})
}

// strength orders the teams for finishSeason: the stronger side wins.
var strength = []string{"JDG", "MKOI", "GEN", "MDP", "KONO", "ACC"}

// finishSeason enters every regular season result and the semifinal's, the
// stronger team winning: the final is JDG vs MKOI.
func (f *fixture) finishSeason() {
	f.t.Helper()
	rows, err := f.db.QueryContext(f.t.Context(), `
		SELECT se.id, ta.tag, tb.tag FROM series se
		JOIN teams ta ON ta.id = se.team_a_id JOIN teams tb ON tb.id = se.team_b_id`)
	if err != nil {
		f.t.Fatal(err)
	}
	results := map[int64]*league.Result{}
	for rows.Next() {
		var (
			id   int64
			a, b string
		)
		if err := rows.Scan(&id, &a, &b); err != nil {
			f.t.Fatal(err)
		}
		results[id] = &league.Result{ScoreA: 2}
		if slices.Index(strength, a) > slices.Index(strength, b) {
			results[id] = &league.Result{ScoreB: 2}
		}
	}
	rows.Close()
	for id, r := range results {
		f.result(id, r)
	}
	f.result(f.playoff(league.StageSemifinal), &league.Result{ScoreA: 3, ScoreB: 1}) // MKOI (2nd) beats GEN (3rd)
}

var (
	round5Tue = at(2027, time.January, 19, 12)
	semiTue   = at(2027, time.January, 26, 12)
	semiSat   = at(2027, time.January, 30, 0)
	finalMon  = at(2027, time.February, 1, 12)
	finalSat  = at(2027, time.February, 6, 1)
	finalSun  = at(2027, time.February, 7, 20)
)

// toFinal plays the season up to the final's open window. Brandao backs ACC
// against KONO, who wins: nobody backed the winner, so the pot gets his 50.
func toFinal(t *testing.T) (f *fixture, accKono, final int64) {
	f = newFixture(t)
	accKono = f.series("ACC", "KONO")
	f.bet("Brandao", accKono, "ACC", 50, round5Tue)
	f.finishSeason()
	f.sync(finalMon)
	return f, accKono, f.playoff(league.StageFinal)
}

func TestPotAtFinal(t *testing.T) {
	tests := []struct {
		name   string
		backed [3]string // by Koba 30, Leo 60 and Vitinho 90
		result league.Result
		want   func(pot int64) (shares map[string]int64, left int64)
	}{
		{
			name:   "the final's winners share the pot by stake",
			backed: [3]string{"JDG", "JDG", "MKOI"},
			result: league.Result{ScoreA: 3, ScoreB: 1},
			want: func(pot int64) (map[string]int64, int64) {
				pot += 90 // Vitinho's losing stake went in first
				koba, leo := pot*30/90, pot*60/90
				return map[string]int64{"Koba": koba, "Leo": leo, "pot": -(koba + leo)}, pot - koba - leo
			},
		},
		{
			name:   "nobody won the final: the pot carries over",
			backed: [3]string{"JDG", "JDG", "JDG"},
			result: league.Result{ScoreA: 2, ScoreB: 3},
			want: func(pot int64) (map[string]int64, int64) {
				return map[string]int64{}, pot + 180
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, _, final := toFinal(t)
			for i, nickname := range []string{"Koba", "Leo", "Vitinho"} {
				f.bet(nickname, final, tt.backed[i], int64(30*(i+1)), finalMon)
			}
			f.sync(finalSat) // the final's window is closed: the pot holds every fine
			pot := f.pot()
			f.result(final, &tt.result)
			f.sync(finalSun)

			wantShares, wantLeft := tt.want(pot)
			if got := f.flows(final, bets.KindPotPayout); !maps.Equal(got, wantShares) {
				t.Errorf("pot payouts = %v, want %v (pot %d)", got, wantShares, pot)
			}
			if got := f.pot(); got != wantLeft {
				t.Errorf("pot left = %d, want %d", got, wantLeft)
			}
			f.checkConservation()
		})
	}
}

func TestCorrectionAfterFinal(t *testing.T) {
	f, accKono, final := toFinal(t)
	f.bet("Koba", final, "JDG", 30, finalMon)
	f.bet("Leo", final, "JDG", 60, finalMon)
	f.bet("Vitinho", final, "MKOI", 90, finalMon)
	f.sync(finalSat)
	pot := f.pot()
	f.result(final, &league.Result{ScoreA: 3, ScoreB: 0})
	f.sync(finalSun)

	// ACC actually beat KONO: Brandao's 50 leaves the pot and the house
	// pays him 95 (50 × 1.90); the final shares what is left, Vitinho's
	// 90 included. The bracket does not move.
	f.result(accKono, &league.Result{ScoreA: 2, ScoreB: 1})
	f.sync(finalSun.Add(time.Hour))

	pot += 90 - 50
	koba, leo := pot*30/90, pot*60/90
	if got, want := f.flows(accKono, bets.KindPayout), map[string]int64{"Brandao": 95}; !maps.Equal(got, want) {
		t.Errorf("ACC vs KONO payouts = %v, want %v", got, want)
	}
	if got, want := f.flows(final, bets.KindPotPayout), map[string]int64{"Koba": koba, "Leo": leo, "pot": -(koba + leo)}; !maps.Equal(got, want) {
		t.Errorf("pot payouts = %v, want %v", got, want)
	}
	if got := f.pot(); got != pot-koba-leo {
		t.Errorf("pot left = %d, want %d", got, pot-koba-leo)
	}
	f.checkConservation()
}

// borrow has Koba go all in on GEN against ACC and borrow Vel'Koz's 50,
// back JDG over MDP with 20 and, after a fine of 10 when round 1 closes, GEN
// over MKOI with his last 20; Leo and Brandao take the other sides. The
// results are in, not settled: GEN loses to ACC, JDG and GEN win.
func (f *fixture) borrow() {
	f.t.Helper()
	jdgMdp, genAcc, mkoiGen := f.series("JDG", "MDP"), f.series("GEN", "ACC"), f.series("MKOI", "GEN")
	f.bet("Koba", genAcc, "GEN", 300, round1Tue)
	f.bet("Leo", genAcc, "ACC", 30, round1Tue)
	if err := f.e.TakeLoan(f.t.Context(), f.player("Koba"), round1Tue); err != nil {
		f.t.Fatalf("loan when broke = %v", err)
	}
	f.bet("Koba", jdgMdp, "JDG", 20, round1Tue)
	f.bet("Brandao", jdgMdp, "MDP", 30, round1Tue)
	f.bet("Koba", mkoiGen, "GEN", 20, round2Tue)
	f.bet("Brandao", mkoiGen, "MKOI", 100, round2Tue)
	f.result(genAcc, &league.Result{ScoreB: 2})
	f.result(jdgMdp, &league.Result{ScoreA: 2, ScoreB: 1})
	f.result(mkoiGen, &league.Result{ScoreB: 2})
}

func TestLoan(t *testing.T) {
	f := newFixture(t)
	koba := f.player("Koba")
	if err := f.e.TakeLoan(t.Context(), koba, round1Tue); !errors.Is(err, bets.ErrNotBroke) {
		t.Fatalf("loan with 300 = %v, want ErrNotBroke", err)
	}
	f.borrow()
	if got, want := f.wallet("Koba"), (bets.Wallet{Debt: 75, Broke: true}); got != want {
		t.Errorf("wallet with the loan bet = %+v, want %+v", got, want)
	}
	if err := f.e.TakeLoan(t.Context(), koba, round2Tue); !errors.Is(err, bets.ErrLoanLimit) {
		t.Fatalf("second loan = %v, want ErrLoanLimit", err)
	}
	f.sync(round2Sun)

	// Each payout pays Vel'Koz first: all 38 of round 1's payout (20 ×
	// 1.90), then the other 37 of the 75 from round 2's 38.
	jdgMdp, mkoiGen := f.series("JDG", "MDP"), f.series("MKOI", "GEN")
	tests := []struct {
		series        int64
		payout, repay int64
	}{
		{jdgMdp, 38, 38},
		{mkoiGen, 38, 37},
	}
	for _, tt := range tests {
		if got := f.flows(tt.series, bets.KindPayout)["Koba"]; got != tt.payout {
			t.Errorf("series %d: payout %d, want %d", tt.series, got, tt.payout)
		}
		if got := -f.flows(tt.series, bets.KindLoanRepayment)["Koba"]; got != tt.repay {
			t.Errorf("series %d: repaid %d, want %d", tt.series, got, tt.repay)
		}
	}
	if got, want := f.wallet("Koba"), (bets.Wallet{Balance: 38 + 38 - 75}); got != want {
		t.Errorf("wallet = %+v, want %+v", got, want)
	}
	f.checkConservation()
}

func TestAlms(t *testing.T) {
	f := newFixture(t)
	koba := f.player("Koba")
	steps := []struct {
		name        string
		prepare     func()
		now         time.Time
		want        error
		wantBalance int64
	}{
		{"before the first stage", func() {}, at(2026, time.December, 1, 12), bets.ErrNoStage, 300},
		{"not broke", func() {}, round1Tue, bets.ErrNotBroke, 300},
		{"broke", func() { f.bet("Koba", f.series("GEN", "ACC"), "GEN", 300, round1Tue) }, round1Tue, nil, 20},
		{"broke again in the same stage", func() { f.bet("Koba", f.series("JDG", "MDP"), "JDG", 20, round1Tue) },
			round1Tue, bets.ErrAlmsTaken, 0},
		{"next stage", func() {
			f.result(f.series("GEN", "ACC"), &league.Result{ScoreA: 0, ScoreB: 2})
			f.result(f.series("JDG", "MDP"), &league.Result{ScoreA: 0, ScoreB: 2})
		}, at(2026, time.December, 14, 12), nil, 20},
		// Sivir takes the 20 when round 2 closes. Alms come once a week, so the
		// break's week (the user, 2026-12-06) has its own.
		{"same week again", func() { f.bet("Koba", f.series("MKOI", "GEN"), "GEN", 20, round2Tue) },
			round2Tue, bets.ErrAlmsTaken, 0},
		{"during the break", func() {}, at(2026, time.December, 28, 12), nil, 20},
		{"round 3, the break's alms unspent", func() {}, at(2027, time.January, 4, 12), bets.ErrNotBroke, 20},
	}
	for _, s := range steps {
		s.prepare()
		if err := f.e.TakeAlms(t.Context(), koba, s.now); !errors.Is(err, s.want) {
			t.Fatalf("%s: TakeAlms() = %v, want %v", s.name, err, s.want)
		}
		f.sync(s.now) // a refused operation rolls back whole, sync included
		if got := f.wallet("Koba").Balance; got != s.wantBalance {
			t.Errorf("%s: balance %d, want %d", s.name, got, s.wantBalance)
		}
	}
	if err := f.e.TakeAlms(t.Context(), f.player("Sato")+1000, round1Tue); !errors.Is(err, bets.ErrNotParticipant) {
		t.Errorf("TakeAlms(stranger) = %v, want ErrNotParticipant", err)
	}
	f.checkConservation()
}

func TestLeaderboard(t *testing.T) {
	f := newFixture(t)
	genAcc := f.series("GEN", "ACC")
	f.bet("Koba", genAcc, "GEN", 100, round1Tue)
	f.bet("Leo", genAcc, "ACC", 30, round1Tue)

	var names []string
	for _, r := range f.leaderboard() {
		names = append(names, r.Nickname)
	}
	// Everyone else ties at 300 and sorts by nickname; Leo has 270, Koba 200.
	head, tail := []string{"Acchetta", "Bigode", "Brandao", "Bsan", "Bulhões"}, []string{"Leo", "Koba"}
	if len(names) != 29 || !slices.Equal(names[:len(head)], head) || !slices.Equal(names[len(names)-len(tail):], tail) {
		t.Errorf("leaderboard = %v, want %v … %v", names, head, tail)
	}
}

func TestSeedReplaceWipesTheTavern(t *testing.T) {
	f, _, final := toFinal(t)
	claims := map[string]func(context.Context, int64, time.Time) error{"Vitinho": f.e.TakeAlms, "Kono": f.e.TakeLoan}
	for nickname, claim := range claims {
		f.bet(nickname, final, "JDG", f.wallet(nickname).Balance, finalMon)
		if err := claim(t.Context(), f.player(nickname), finalMon); err != nil {
			t.Fatalf("%s claims when all in: %v", nickname, err)
		}
	}
	seed, err := league.ReadSeedFile(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(t.Context(), f.db, true); err != nil {
		t.Fatalf("Apply(replace) with bets = %v", err)
	}
	for _, table := range []string{"ledger", "bets", "bet_series", "loans"} {
		if rows := f.scalar(`SELECT COUNT(*) FROM ` + table); rows != 0 {
			t.Errorf("%d %s rows survived the season", rows, table)
		}
	}
}

// TestLeagueDeletesKeepTheTavern deletes league rows the tavern still
// references: refused, since cascading would drop ledger rows or reopen
// settled books. Without the tavern's rows the same delete goes through.
func TestLeagueDeletesKeepTheTavern(t *testing.T) {
	tests := []struct {
		name   string
		delete func(*fixture) (query string, id int64) // after setting the tavern rows up
	}{
		{
			name: "series with ledger rows",
			delete: func(f *fixture) (string, int64) {
				series := f.series("JDG", "MDP")
				f.bet("Brandao", series, "MDP", 30, round1Tue)
				return `DELETE FROM series WHERE id = ?`, series
			},
		},
		{
			// Playoff sides are not stored in series: only the tavern keeps
			// MKOI there once its regular season series are gone.
			name: "team only a settled semifinal names",
			delete: func(f *fixture) (string, int64) {
				semifinal, mkoi := f.playoff(league.StageSemifinal), f.team("MKOI")
				f.finishSeason()
				f.result(semifinal, nil)
				f.bet("Leo", semifinal, "MKOI", 30, semiTue)
				f.result(semifinal, &league.Result{ScoreA: 3, ScoreB: 1})
				f.sync(finalMon)
				f.exec(`DELETE FROM series WHERE team_a_id = ?1 OR team_b_id = ?1`, mkoi) // never took bets
				return `DELETE FROM teams WHERE id = ?`, mkoi
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			query, id := tt.delete(f)
			if _, err := f.db.ExecContext(t.Context(), query, id); err == nil ||
				!strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
				t.Fatalf("delete = %v, want a foreign key error", err)
			}
			f.exec(`DELETE FROM bets`)
			f.exec(`DELETE FROM bet_series`)
			f.exec(`DELETE FROM ledger`)
			f.exec(query, id)
		})
	}
}

// TestConservation plays whole seasons at random — bets, alms, loans,
// walkovers and corrections — and checks after every step that Krakens are
// neither made nor lost.
func TestConservation(t *testing.T) {
	for _, seed := range []uint64{1, 2, 3} {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			rng := rand.New(rand.NewPCG(seed, 0))
			f := newFixture(t)
			rules := bets.DefaultRules()
			ctx := t.Context()
			type player struct{ id, team int64 }
			var players []player
			rows, err := f.db.QueryContext(ctx, `SELECT player_id, team_id FROM roster_entries ORDER BY player_id`)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var p player
				if err := rows.Scan(&p.id, &p.team); err != nil {
					t.Fatal(err)
				}
				players = append(players, p)
			}
			rows.Close()

			var settled []int64
			for stage := 0; ; stage++ {
				season, err := league.LoadCurrentSeason(ctx, f.db)
				if err != nil {
					t.Fatal(err)
				}
				if stage == len(season.Stages) {
					break
				}
				league.ResolveBracket(season.Stages, league.Standings(season.Teams, season.Stages))
				st := season.Stages[stage]
				now := st.StartsOn.Add(36 * time.Hour)

				for _, p := range players {
					var err error
					switch rng.IntN(4) {
					case 0:
						err = f.e.TakeAlms(ctx, p.id, now)
					case 1:
						err = f.e.TakeLoan(ctx, p.id, now)
					}
					if err != nil && !errors.Is(err, bets.ErrNotBroke) &&
						!errors.Is(err, bets.ErrAlmsTaken) && !errors.Is(err, bets.ErrLoanLimit) {
						t.Fatalf("stage %d: alms or loan: %v", stage, err)
					}
				}
				for _, s := range st.Series {
					for _, p := range players {
						if rng.IntN(10) < 3 {
							continue // Sivir's turn
						}
						team := []int64{s.TeamA, s.TeamB}[rng.IntN(2)]
						if p.team == s.TeamA || p.team == s.TeamB {
							team = p.team
						}
						w, err := f.e.Wallet(ctx, p.id)
						if err != nil {
							t.Fatal(err)
						}
						minimum := rules.MinimumStake(w.Balance)
						if minimum == 0 {
							continue
						}
						stake := minimum + rng.Int64N(w.Balance-minimum+1)
						if err := f.e.PlaceBet(ctx, p.id, s.ID, team, stake, now); err != nil {
							t.Fatalf("stage %d series %d: bet %d of %d: %v", stage, s.ID, stake, w.Balance, err)
						}
					}
					r := league.Result{ScoreA: st.WinsNeeded(), ScoreB: rng.IntN(st.WinsNeeded()), Walkover: rng.IntN(10) == 0}
					if r.Walkover {
						r.ScoreB = 0
					}
					if rng.IntN(2) == 0 {
						r.ScoreA, r.ScoreB = r.ScoreB, r.ScoreA
					}
					f.result(s.ID, &r)
					settled = append(settled, s.ID)
				}
				f.sync(st.WeekendEnds().Add(20 * time.Hour))
				f.checkConservation()

				for range rng.IntN(3) { // the admin corrects earlier results
					f.exec(`UPDATE series SET score_a = score_b, score_b = score_a WHERE id = ?`,
						settled[rng.IntN(len(settled))])
					f.sync(st.WeekendEnds().Add(21 * time.Hour))
					f.checkConservation()
				}
			}
			if refunds := f.scalar(`SELECT COUNT(*) FROM ledger WHERE kind = 'refund' AND reverses IS NULL`); refunds > 0 {
				t.Logf("%d bets voided by a bracket change", refunds)
			}
		})
	}
}

// TestTable reads Garen's table through a week: the next window before it
// opens, then pools, stake ranges and the own team rule, then the fines and
// what settling paid back.
func TestTable(t *testing.T) {
	f := newFixture(t)
	jdgMdp, mkoiKono, genAcc := f.series("JDG", "MDP"), f.series("MKOI", "KONO"), f.series("GEN", "ACC")
	table := func(nickname string, now time.Time) bets.Table {
		t.Helper()
		tb, err := f.e.Table(t.Context(), f.player(nickname), now)
		if err != nil {
			t.Fatalf("Table(%s) = %v", nickname, err)
		}
		return tb
	}
	side := func(tag string, pool int64, bettors int) bets.Side {
		return bets.Side{TeamID: f.team(tag), Pool: pool, Bettors: bettors, Odds: 190}
	}

	before := table("Koba", at(2026, time.December, 1, 12))
	if before.Wallet != (bets.Wallet{Balance: 300, LoansLeft: 1}) || before.AlmsReady || len(before.Series) != 0 ||
		before.NextOpens == nil || !before.NextOpens.Equal(round1Mon) || before.Rules != testRules() {
		t.Errorf("before round 1: %+v, want 300, no series, next opening %s, the default rules", before, round1Mon)
	}

	f.bet("Leo", jdgMdp, "JDG", 60, round1Tue)
	f.bet("Brandao", jdgMdp, "MDP", 40, round1Tue)
	f.bet("Koba", genAcc, "GEN", 100, round1Tue)
	f.bet("Eduzy", mkoiKono, "MKOI", 300, round1Tue) // all in
	open := table("Koba", round1Tue)
	want := []bets.OpenSeries{
		{SeriesID: jdgMdp, ClosesAt: round1Sat.UTC(), Sides: [2]bets.Side{side("JDG", 60, 1), side("MDP", 40, 1)},
			MinStake: 20, MaxStake: 200},
		{SeriesID: mkoiKono, ClosesAt: round1Sat.UTC(), Sides: [2]bets.Side{side("MKOI", 300, 1), side("KONO", 0, 0)},
			MinStake: 20, MaxStake: 200},
		{SeriesID: genAcc, ClosesAt: round1Sat.UTC(), Sides: [2]bets.Side{side("GEN", 100, 1), side("ACC", 0, 0)},
			MyBet: &bets.Bet{SeriesID: genAcc, TeamID: f.team("GEN"), Stake: 100, Odds: 190, Outcome: bets.OutcomePending}, OwnTeam: f.team("GEN"),
			MinStake: 100, MaxStake: 300}, // a change keeps at least the stake placed
	}
	if !reflect.DeepEqual(open.Series, want) || open.NextOpens != nil {
		t.Errorf("open series = %+v (next %v), want %+v", open.Series, open.NextOpens, want)
	}
	if open.Wallet.Balance != 200 || len(open.Bets) != 1 || open.Bets[0].Outcome != bets.OutcomePending {
		t.Errorf("Koba's wallet %+v and bets %+v, want 200 and one unsettled bet", open.Wallet, open.Bets)
	}
	broke := table("Eduzy", round1Tue)
	if !broke.Wallet.Broke || !broke.AlmsReady || broke.Series[0].MinStake != 0 {
		t.Errorf("Eduzy all in: wallet %+v, alms %v, min stake %d; want broke, alms ready, no stake",
			broke.Wallet, broke.AlmsReady, broke.Series[0].MinStake)
	}

	fined := table("Koba", round1Sat)
	if len(fined.Notifications) != 2 || fined.Notifications[0].Kind != bets.KindFine || len(fined.Series) != 0 {
		t.Errorf("after the windows closed: %+v, want two fines and no open series", fined)
	}
	if again := table("Koba", round1Sat); len(again.Notifications) != 0 {
		t.Errorf("notifications shown twice: %+v", again.Notifications)
	}

	f.result(jdgMdp, &league.Result{ScoreA: 2, ScoreB: 1})
	settled := table("Leo", round1Sun)
	if len(settled.Bets) != 1 || settled.Bets[0] != (bets.Bet{SeriesID: jdgMdp, TeamID: f.team("JDG"), Stake: 60, Odds: 190,
		Outcome: bets.OutcomeWon, Returned: 114}) {
		t.Errorf("Leo's bets = %+v, want 60 on JDG at 1.90 settled for 114", settled.Bets)
	}
	if len(settled.Leaderboard) == 0 || settled.Pot != f.pot() {
		t.Errorf("leaderboard %v, pot %d; want rows and the pot %d", settled.Leaderboard, settled.Pot, f.pot())
	}

	f.exec(`INSERT INTO players (nickname) VALUES ('Fan')`)
	if _, err := f.e.Table(t.Context(), f.player("Fan"), round1Sun); !errors.Is(err, bets.ErrNotParticipant) {
		t.Errorf("Table(Fan) = %v, want ErrNotParticipant", err)
	}
}

// freeAgent registers a new player as a free agent of the season, with the
// registration's status.
func (f *fixture) freeAgent(nickname, status string) {
	f.t.Helper()
	f.exec(`INSERT INTO players (nickname) VALUES (?)`, nickname)
	f.exec(`INSERT INTO free_agents (season_id, player_id, status, created_at) VALUES ((SELECT id FROM seasons), ?, ?, '')`,
		f.player(nickname), status)
}

// TestParticipants: who sits at Garen's table. A participant is on a
// roster (substitutes included) or an approved free agent; a free agent
// has no own team, so backs either side; a signed one plays for the team.
func TestParticipants(t *testing.T) {
	signed := func(f *fixture) {
		f.freeAgent("Mike", "signed")
		f.join("Mike", "MDP", "approved")
	}
	tests := []struct {
		name  string
		setup func(*fixture)
		team  string // the side Mike backs in JDG vs MDP
		want  error
	}{
		{name: "rostered", setup: func(f *fixture) { f.join("Mike", "MDP", "approved") }, team: "MDP"},
		{name: "rostered backs the opponent", setup: func(f *fixture) { f.join("Mike", "MDP", "approved") },
			team: "JDG", want: bets.ErrOwnTeam},
		{name: "substitute", setup: func(f *fixture) { f.join("Mike", "JDG", "approved") }, team: "JDG"},
		{name: "proposed, still pending", setup: func(f *fixture) { f.join("Mike", "JDG", "pending") },
			team: "JDG", want: bets.ErrNotParticipant},
		{name: "approved free agent backs one side", setup: func(f *fixture) { f.freeAgent("Mike", "approved") }, team: "JDG"},
		{name: "approved free agent backs the other", setup: func(f *fixture) { f.freeAgent("Mike", "approved") }, team: "MDP"},
		{name: "free agent waiting for an admin", setup: func(f *fixture) { f.freeAgent("Mike", "pending") },
			team: "JDG", want: bets.ErrNotParticipant},
		{name: "rejected free agent", setup: func(f *fixture) { f.freeAgent("Mike", "rejected") },
			team: "JDG", want: bets.ErrNotParticipant},
		{name: "signed free agent backs the team", setup: signed, team: "MDP"},
		{name: "signed free agent backs the opponent", setup: signed, team: "JDG", want: bets.ErrOwnTeam},
		{name: "a player of no roster", setup: func(f *fixture) { f.exec(`INSERT INTO players (nickname) VALUES ('Mike')`) },
			team: "JDG", want: bets.ErrNotParticipant},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			tt.setup(f)
			mike := f.player("Mike")
			outsider := errors.Is(tt.want, bets.ErrNotParticipant)
			if _, err := f.e.Table(t.Context(), mike, round1Tue); outsider != errors.Is(err, bets.ErrNotParticipant) ||
				!outsider && err != nil {
				t.Fatalf("Table() = %v, want a participant: %v", err, !outsider)
			}
			err := f.e.PlaceBet(t.Context(), mike, f.series("JDG", "MDP"), f.team(tt.team), 30, round1Tue)
			if !errors.Is(err, tt.want) {
				t.Fatalf("PlaceBet() = %v, want %v", err, tt.want)
			}
			want := int64(1) // the starting balance
			if outsider {
				want = 0
			}
			if n := f.scalar(`SELECT COUNT(*) FROM ledger WHERE player_id = ? AND kind = 'grant'`, mike); n != want {
				t.Errorf("%d starting balances, want %d", n, want)
			}
		})
	}
}

// TestFreeAgentSigned: a free agent bets from the board, then a team signs
// them. Still one wallet: one starting balance, the bet stands, and from
// then on they back their team.
func TestFreeAgentSigned(t *testing.T) {
	f := newFixture(t)
	f.freeAgent("Mike", "approved")
	f.bet("Mike", f.series("JDG", "MDP"), "JDG", 30, round1Tue)
	f.exec(`UPDATE free_agents SET status = 'signed' WHERE player_id = ?`, f.player("Mike"))
	f.join("Mike", "MDP", "approved")
	f.sync(round1Tue)
	if w := f.wallet("Mike"); w.Balance != 270 {
		t.Errorf("balance after the signing = %d, want 270", w.Balance)
	}
	if n := f.scalar(`SELECT COUNT(*) FROM ledger WHERE player_id = ? AND kind = 'grant'`, f.player("Mike")); n != 1 {
		t.Errorf("%d starting balances, want one", n)
	}
	err := f.e.PlaceBet(t.Context(), f.player("Mike"), f.series("JDG", "MDP"), f.team("JDG"), 30, round1Tue)
	if !errors.Is(err, bets.ErrOwnTeam) {
		t.Errorf("signed, keeping the bet on JDG = %v, want %v", err, bets.ErrOwnTeam)
	}
	f.bet("Mike", f.series("JDG", "MDP"), "MDP", 30, round1Tue)
	f.checkConservation()
}

// TestPairingsChanged: an admin changes round 1's pairings mid-week
// (docs/league_rules.md, Changing a round's pairings). The bet on a team
// that left the series comes back whole when it settles, and so does the
// bet a KONO player placed on JDG before KONO came in: a player in the
// series backs their own team. The bets on the team that stayed count
// against the new opponent.
func TestPairingsChanged(t *testing.T) {
	f := newFixture(t)
	series := f.series("JDG", "MDP")
	f.bet("Koba", series, "MDP", 50, round1Tue)
	f.bet("Leo", series, "JDG", 40, round1Tue)
	f.bet("Sato", series, "JDG", 30, round1Tue)
	f.bet("Vitinho", series, "JDG", 30, round1Tue) // KONO's, not in the series yet

	f.exec(`INSERT INTO users (id, discord_id, name, created_at, last_login_at) VALUES (1, '1', 'Admin', '', '')`)
	swap := []league.Pairing{
		{SeriesID: series, TeamA: f.team("JDG"), TeamB: f.team("KONO")},
		{SeriesID: f.series("MKOI", "KONO"), TeamA: f.team("MKOI"), TeamB: f.team("MDP")},
		{SeriesID: f.series("GEN", "ACC"), TeamA: f.team("GEN"), TeamB: f.team("ACC")},
	}
	if err := league.SetPairings(t.Context(), f.db, 1, 1, swap, true, round1Tue.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	f.sync(round1Tue.Add(time.Hour))
	if got := f.flows(series, bets.KindRefund); len(got) != 0 {
		t.Errorf("refunds before the series settles = %v, want none", got)
	}

	f.result(series, &league.Result{ScoreA: 2, ScoreB: 1}) // JDG beats KONO
	f.sync(round1Sun)
	if got, want := f.flows(series, bets.KindRefund), map[string]int64{"Koba": 50, "Vitinho": 30}; !maps.Equal(got, want) {
		t.Errorf("refunds = %v, want %v", got, want)
	}
	// Nobody backed KONO: the house still pays the stakes on JDG × 1.90.
	if got, want := f.flows(series, bets.KindPayout), map[string]int64{"Leo": 76, "Sato": 57}; !maps.Equal(got, want) {
		t.Errorf("payouts = %v, want %v", got, want)
	}
	for nickname, stake := range map[string]int64{"Koba": 50, "Vitinho": 30} {
		mine, err := f.e.Bets(t.Context(), f.player(nickname))
		if err != nil {
			t.Fatal(err)
		}
		if len(mine) != 1 || mine[0].Outcome != bets.OutcomeRefunded || mine[0].Returned != stake {
			t.Errorf("%s's bets = %+v, want the one placed refunded", nickname, mine)
		}
	}
	f.checkConservation()
}

// TestOdds: the house's odds — even at 1.90 without strengths, the
// favourite shorter and the underdog longer by the strengths, nudged by
// the crowd, bounded; and the odds locked on a bet pay it.
func TestOdds(t *testing.T) {
	r := bets.DefaultOddsRules()
	if got := r.Odds(nil, nil, 0, 0); got != (bets.Odds{190, 190}) {
		t.Errorf("even: %v", got)
	}
	a, b := 70.0, 60.0 // a 10-point edge: ~76% for A
	if got := r.Odds(&a, &b, 0, 0); got != (bets.Odds{125, 395}) {
		t.Errorf("favourite: %v, want {125 395}", got)
	}
	if got := r.Odds(&a, &b, 10, 0); got[0] != 115 || got[1] != 455 {
		t.Errorf("crowd on A: %v, want A at the floor 1.15, B longer (4.55)", got)
	}
	big := 99.0
	small := 1.0
	if got := r.Odds(&big, &small, 0, 0); got != (bets.Odds{115, 600}) {
		t.Errorf("bounds: %v", got)
	}

	// Placed at the strengths' odds, the crowd then moves the next bet's.
	f := newFixture(t)
	f.e.Strength = func(context.Context) (map[int64]float64, error) {
		return map[int64]float64{f.team("JDG"): 70, f.team("MDP"): 60}, nil
	}
	series := f.series("JDG", "MDP")
	table, err := f.e.Table(t.Context(), f.player("Koba"), round1Tue)
	if err != nil {
		t.Fatal(err)
	}
	if got := table.Series[0].Sides; got[0].Odds != 125 || got[1].Odds != 395 {
		t.Fatalf("odds shown = %+v, want 1.25 and 3.95", got)
	}
	f.bet("Koba", series, "MDP", 100, round1Tue)
	f.result(series, &league.Result{ScoreA: 0, ScoreB: 2})
	f.sync(round1Sun)
	if got := f.flows(series, bets.KindPayout); got["Koba"] != 395 {
		t.Errorf("Koba's payout = %v, want 395 (100 × 3.95)", got)
	}
	mine, _ := f.e.Bets(t.Context(), f.player("Koba"))
	if len(mine) != 1 || mine[0].Odds != 395 || mine[0].Returned != 395 {
		t.Errorf("Koba's bet = %+v, want odds 395 returned 395", mine)
	}
	f.checkConservation()
}
