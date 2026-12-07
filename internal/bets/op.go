package bets

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// op is one engine operation: a transaction over the current season at an
// instant.
type op struct {
	ctx     context.Context
	tx      *sql.Tx
	rules   Rules
	season  league.Season // playoff sides resolved
	now     time.Time
	at      string // now, as stored
	players []participant
	books   map[int64]book
	// strength is each team's strength for the odds; nil: all even.
	strength map[int64]float64
}

// book is a series' betting state, as bet_series stores it.
type book struct {
	opened, closed bool
	settled        settlement // zero while unsettled
}

// settlement is what a series is settled for. When any part of it changes
// — a corrected result, a bracket that moved, an agreed time recorded late —
// the series is settled again.
type settlement struct {
	winner, teamA, teamB int64
	until                string // the window close bets count until, as stored
}

// participant is a player with an approved roster entry in the season,
// substitutes included, or an approved free agent of the season. One
// player, one wallet: a free agent a team signs keeps theirs.
type participant struct {
	id    int64
	teams []int64 // empty for a free agent: no own team to back
}

// bet is a player's bet on a series as it stood before the window closed:
// team and stake are zero if it was only placed afterwards. late is what
// changes placed afterwards raised the stake by.
type bet struct {
	player, team, stake, late int64
	odds                      int64 // the bet's, as placed (hundredths)
}

// odds of a series now, for a player about to bet: the strengths and the
// crowd so far, their own earlier bet left out of the counts.
func (o *op) odds(s league.Series, player int64) (Odds, error) {
	placed, err := o.bets(s.ID, "~") // every bet as it stands
	if err != nil {
		return Odds{}, err
	}
	var a, b int
	for _, p := range placed {
		switch {
		case p.player == player || p.stake == 0:
		case p.team == s.TeamA:
			a++
		case p.team == s.TeamB:
			b++
		}
	}
	var sa, sb *float64
	if v, ok := o.strength[s.TeamA]; ok {
		sa = &v
	}
	if v, ok := o.strength[s.TeamB]; ok {
		sb = &v
	}
	return o.rules.Odds.Odds(sa, sb, a, b), nil
}

// entry is a ledger row to add. A zero player is the alley pot; a zero
// amount adds nothing.
type entry struct {
	player, stage, series int64
	kind                  Kind
	amount                int64
}

// run syncs the current season and applies fn in one transaction
// (league.SeasonTx: the season is loaded just before it, and again if the
// league changed in between).
func (e *Engine) run(ctx context.Context, now time.Time, fn func(*op) error) error {
	// The strengths are read before the transaction: their source queries
	// the database too, and the one connection is the transaction's.
	strength := e.strengths(ctx)
	return league.SeasonTx(ctx, e.db, func(tx *sql.Tx, season league.Season) error {
		league.ResolveBracket(season.Stages, league.Standings(season.Teams, season.Stages))
		o := &op{ctx: ctx, tx: tx, rules: e.rules, season: season, now: now, at: stamp(now), strength: strength}
		if err := o.sync(); err != nil {
			return err
		}
		if fn == nil {
			return nil
		}
		return fn(o)
	})
}

// stamp is an instant as stored.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func (o *op) sync() error {
	if err := o.loadParticipants(); err != nil {
		return err
	}
	if err := o.grant(); err != nil {
		return err
	}
	if err := o.loadBooks(); err != nil {
		return err
	}
	for _, st := range o.season.Stages {
		for _, s := range st.Series {
			b := o.books[s.ID]
			_, closes := Window(st, s)
			switch {
			case b.closed:
			case !o.now.Before(closes):
				if err := o.close(st, s); err != nil {
					return fmt.Errorf("close series %d: %w", s.ID, err)
				}
			case !b.opened && o.takesBets(st, s) == nil:
				if _, err := o.tx.ExecContext(o.ctx,
					`INSERT INTO bet_series (series_id, opened_at) VALUES (?, ?)`, s.ID, o.at); err != nil {
					return fmt.Errorf("open series %d: %w", s.ID, err)
				}
				o.books[s.ID] = book{opened: true}
			}
		}
	}
	return o.settle()
}

// takesBets says whether s takes bets now: nil, ErrWindowClosed or
// ErrSidesUndecided. A result shuts the window early.
func (o *op) takesBets(st league.Stage, s league.Series) error {
	opens, closes := Window(st, s)
	switch {
	case o.books[s.ID].closed, s.Result != nil, o.now.Before(opens), !o.now.Before(closes):
		return ErrWindowClosed
	case s.TeamA == 0 || s.TeamB == 0:
		return ErrSidesUndecided
	}
	return nil
}

// loadParticipants reads the season's participants: the players with an
// approved roster entry, then the approved free agents and the approved
// tavern guests (docs/tavern.md, Access), who have no team (team 0 in
// the query). A free agent a team signed is on its roster.
func (o *op) loadParticipants() error {
	rows, err := o.tx.QueryContext(o.ctx, `
		SELECT r.player_id, r.team_id
		FROM roster_entries r JOIN teams t ON t.id = r.team_id
		WHERE t.season_id = ?1 AND r.status = 'approved'
		UNION
		SELECT player_id, 0 FROM free_agents WHERE season_id = ?1 AND status = 'approved'
		UNION
		SELECT player_id, 0 FROM tavern_guests WHERE season_id = ?1 AND status = 'approved'
		ORDER BY 1, 2`, o.season.ID)
	if err != nil {
		return fmt.Errorf("load participants: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var player, team int64
		if err := rows.Scan(&player, &team); err != nil {
			return err
		}
		if n := len(o.players); n == 0 || o.players[n-1].id != player {
			o.players = append(o.players, participant{id: player})
		}
		if team != 0 {
			p := &o.players[len(o.players)-1]
			p.teams = append(p.teams, team)
		}
	}
	return rows.Err()
}

// against reports whether backing team breaks p's rule in the series
// between teamA and teamB: a player in the series backs their own team.
func (p participant) against(teamA, teamB, team int64) bool {
	return slices.ContainsFunc(p.teams, func(own int64) bool { return (own == teamA || own == teamB) && own != team })
}

func (o *op) participant(id int64) (participant, bool) {
	i := slices.IndexFunc(o.players, func(p participant) bool { return p.id == id })
	if i < 0 {
		return participant{}, false
	}
	return o.players[i], true
}

// grant gives the starting balance to participants who have not had it this
// season.
func (o *op) grant() error {
	rows, err := o.tx.QueryContext(o.ctx,
		`SELECT player_id FROM ledger WHERE season_id = ? AND kind = ?`, o.season.ID, KindGrant)
	if err != nil {
		return fmt.Errorf("load grants: %w", err)
	}
	granted := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		granted[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range o.players {
		if granted[p.id] {
			continue
		}
		if _, err := o.add(entry{player: p.id, kind: KindGrant, amount: o.rules.StartingBalance}); err != nil {
			return err
		}
	}
	return nil
}

func (o *op) loadBooks() error {
	rows, err := o.tx.QueryContext(o.ctx, `
		SELECT b.series_id, b.opened_at IS NOT NULL, b.closed_at IS NOT NULL, COALESCE(b.winner_id, 0),
			COALESCE(b.team_a_id, 0), COALESCE(b.team_b_id, 0), COALESCE(b.bets_until, '')
		FROM bet_series b JOIN series se ON se.id = b.series_id JOIN stages st ON st.id = se.stage_id
		WHERE st.season_id = ?`, o.season.ID)
	if err != nil {
		return fmt.Errorf("load books: %w", err)
	}
	defer rows.Close()
	o.books = map[int64]book{}
	for rows.Next() {
		var (
			series int64
			b      book
		)
		if err := rows.Scan(&series, &b.opened, &b.closed, &b.settled.winner,
			&b.settled.teamA, &b.settled.teamB, &b.settled.until); err != nil {
			return err
		}
		o.books[series] = b
	}
	return rows.Err()
}

func (o *op) series(id int64) (league.Stage, league.Series, bool) {
	for _, st := range o.season.Stages {
		for _, s := range st.Series {
			if s.ID == id {
				return st, s, true
			}
		}
	}
	return league.Stage{}, league.Series{}, false
}

// close shuts the window of s. If s ever took bets, Sivir fines every
// participant with Krakens who did not bet before the window closed: the
// minimum stake, into the pot, with a notification. A series that never
// took bets — sides undecided, an agreed time before Monday, a result in
// before the window opened — fines nobody.
func (o *op) close(st league.Stage, s league.Series) error {
	if _, err := o.tx.ExecContext(o.ctx, `
		INSERT INTO bet_series (series_id, closed_at) VALUES (?, ?)
		ON CONFLICT (series_id) DO UPDATE SET closed_at = excluded.closed_at`, s.ID, o.at); err != nil {
		return err
	}
	opened := o.books[s.ID].opened
	o.books[s.ID] = book{opened: opened, closed: true}
	if !opened {
		return nil
	}
	_, closes := Window(st, s)
	placed, err := o.bets(s.ID, stamp(closes))
	if err != nil {
		return err
	}
	for _, p := range o.players {
		if slices.ContainsFunc(placed, func(b bet) bool { return b.player == p.id && b.stake > 0 }) {
			continue
		}
		balance, err := o.balance(p.id)
		if err != nil {
			return err
		}
		fine := o.rules.MinimumStake(balance)
		if fine == 0 {
			continue
		}
		id, err := o.add(entry{player: p.id, series: s.ID, kind: KindFine, amount: -fine})
		if err != nil {
			return err
		}
		if _, err := o.add(entry{series: s.ID, kind: KindFine, amount: fine}); err != nil {
			return err
		}
		if _, err := o.tx.ExecContext(o.ctx, `INSERT INTO notifications (ledger_id) VALUES (?)`, id); err != nil {
			return err
		}
	}
	return nil
}

// settlementOf is what s is to be settled for now; zero while it cannot be
// settled. Walkovers count as normal results. A double walkover has no
// winner, so it is never settled: both teams lost, and so did every bet on
// them.
func settlementOf(st league.Stage, s league.Series) settlement {
	if s.TeamA == 0 || s.TeamB == 0 || s.Winner() == 0 {
		return settlement{}
	}
	_, closes := Window(st, s)
	return settlement{winner: s.Winner(), teamA: s.TeamA, teamB: s.TeamB, until: stamp(closes)}
}

// settle brings every closed series in line with its current settlement:
// unsettled ones with a result are paid; ones settled for something else,
// or whose result was removed, are reversed and paid again, along with the
// series that reaches (see cascade). Series settle in calendar order.
func (o *op) settle() error {
	jobs := map[int64]bool{}
	for _, st := range o.season.Stages {
		for _, s := range st.Series {
			if b := o.books[s.ID]; b.closed && b.settled != settlementOf(st, s) {
				jobs[s.ID] = true
			}
		}
	}
	if len(jobs) == 0 {
		return nil
	}
	if err := o.cascade(jobs); err != nil {
		return err
	}
	for _, st := range o.season.Stages {
		for _, s := range st.Series {
			if !jobs[s.ID] {
				continue
			}
			if o.books[s.ID].settled != (settlement{}) {
				if err := o.reverse(s.ID); err != nil {
					return fmt.Errorf("reverse series %d: %w", s.ID, err)
				}
			}
			if want := settlementOf(st, s); want.winner != 0 {
				if err := o.pay(st, s, want); err != nil {
					return fmt.Errorf("settle series %d: %w", s.ID, err)
				}
			}
		}
	}
	return nil
}

// cascade adds to jobs the settled series a re-settlement reaches, until
// none is left:
//   - the final, once anything before it is a job: the pot it paid changed;
//   - for each borrower whose repayment a job gives back, every series that
//     credited the borrower after their first loan, so the restored debt is
//     repaid from those payouts as if the correction had come first.
func (o *op) cascade(jobs map[int64]bool) error {
	repaid, credited, err := o.loanFlows()
	if err != nil {
		return err
	}
	for n := -1; n != len(jobs); {
		n = len(jobs)
		changed := false
		for _, st := range o.season.Stages {
			for _, s := range st.Series {
				if !jobs[s.ID] {
					continue
				}
				changed = changed || st.Kind != league.StageFinal
				for _, player := range repaid[s.ID] {
					for _, id := range credited[player] {
						jobs[id] = true
					}
				}
			}
		}
		for _, st := range o.season.Stages {
			for _, s := range st.Series {
				if changed && st.Kind == league.StageFinal && o.books[s.ID].settled != (settlement{}) {
					jobs[s.ID] = true
				}
			}
		}
	}
	return nil
}

// loanFlows reads the season's standing loan flows: the borrowers each
// series repaid, and the series that credited each borrower after their
// first loan.
func (o *op) loanFlows() (repaid, credited map[int64][]int64, err error) {
	rows, err := o.tx.QueryContext(o.ctx, `
		SELECT l.player_id, l.series_id, l.kind = ?2
		FROM ledger l
		JOIN (SELECT player_id, MIN(id) AS first FROM ledger WHERE season_id = ?1 AND kind = ?3 GROUP BY player_id) loan
			ON loan.player_id = l.player_id AND l.id > loan.first
		WHERE l.season_id = ?1 AND l.kind IN (?2, ?4, ?5) AND l.reverses IS NULL
			AND NOT EXISTS (SELECT 1 FROM ledger r WHERE r.reverses = l.id)`,
		o.season.ID, KindLoanRepayment, KindLoan, KindPayout, KindPotPayout)
	if err != nil {
		return nil, nil, fmt.Errorf("load loan flows: %w", err)
	}
	defer rows.Close()
	repaid, credited = map[int64][]int64{}, map[int64][]int64{}
	for rows.Next() {
		var (
			player, series int64
			repayment      bool
		)
		if err := rows.Scan(&player, &series, &repayment); err != nil {
			return nil, nil, err
		}
		if repayment {
			repaid[series] = append(repaid[series], player)
		} else {
			credited[player] = append(credited[player], series)
		}
	}
	return repaid, credited, rows.Err()
}

// reverse cancels the settlement of a series with compensating rows: every
// payout, refund, repayment and pot payout it made, negated and linked to
// the row it reverses. Stakes and fines stand.
func (o *op) reverse(series int64) error {
	if _, err := o.tx.ExecContext(o.ctx, `
		INSERT INTO ledger (player_id, season_id, stage_id, series_id, kind, amount, reverses, created_at)
		SELECT player_id, season_id, stage_id, series_id, kind, -amount, id, ?
		FROM ledger l
		WHERE series_id = ? AND kind IN (?, ?, ?, ?) AND reverses IS NULL
		  AND NOT EXISTS (SELECT 1 FROM ledger r WHERE r.reverses = l.id)`,
		o.at, series, KindPayout, KindRefund, KindLoanRepayment, KindPotPayout); err != nil {
		return err
	}
	_, err := o.tx.ExecContext(o.ctx, `
		UPDATE bet_series SET winner_id = NULL, team_a_id = NULL, team_b_id = NULL, bets_until = NULL,
			settled_at = NULL
		WHERE series_id = ?`, series)
	return err
}

// pay settles s for want, pari-mutuel, counting each bet as it stood before
// the window closed: each winning bet gets its stake back plus a share of
// the house: stake × the odds locked on the bet, floored (odds.go). The
// losing stakes go to the pot. Refunded: what bets rose by after the
// close, bets on a team no longer in the series, and bets against the
// player's own team, which a pairings change brought into the series after
// the bet (docs/league_rules.md, Changing a round's pairings). The final
// then shares the pot among its winners.
func (o *op) pay(st league.Stage, s league.Series, want settlement) error {
	placed, err := o.bets(s.ID, want.until)
	if err != nil {
		return err
	}
	var (
		winners []bet
		stakes  []int64
		pool    int64
	)
	for _, b := range placed {
		refund := b.late
		p, _ := o.participant(b.player)
		switch {
		case b.team != want.teamA && b.team != want.teamB, p.against(want.teamA, want.teamB, b.team):
			refund += b.stake
		case b.team == want.winner:
			winners = append(winners, b)
			stakes = append(stakes, b.stake)
		default:
			pool += b.stake
		}
		if _, err := o.add(entry{player: b.player, series: s.ID, kind: KindRefund, amount: refund}); err != nil {
			return err
		}
	}
	for _, b := range winners {
		odds := b.odds
		if odds == 0 {
			odds = 100 // never placed with odds: the stake back
		}
		if err := o.credit(b.player, s.ID, KindPayout, pays(b.stake, odds)); err != nil {
			return err
		}
	}
	if _, err := o.add(entry{series: s.ID, kind: KindPayout, amount: pool}); err != nil {
		return err
	}
	if st.Kind == league.StageFinal {
		if err := o.payPot(s.ID, winners, stakes); err != nil {
			return err
		}
	}
	_, err = o.tx.ExecContext(o.ctx, `
		UPDATE bet_series SET winner_id = ?, team_a_id = ?, team_b_id = ?, bets_until = ?, settled_at = ?
		WHERE series_id = ?`, want.winner, want.teamA, want.teamB, want.until, o.at, s.ID)
	return err
}

// payPot shares the whole pot among the final's winners in proportion to
// their stakes, floored; the leftover stays in the pot. Without winners the
// pot carries over.
func (o *op) payPot(series int64, winners []bet, stakes []int64) error {
	pot, err := o.scalar(potSQL)
	if err != nil || pot <= 0 {
		return err
	}
	shares, rest := split(pot, stakes)
	if _, err := o.add(entry{series: series, kind: KindPotPayout, amount: rest - pot}); err != nil {
		return err
	}
	for i, b := range winners {
		if err := o.credit(b.player, series, KindPotPayout, shares[i]); err != nil {
			return err
		}
	}
	return nil
}

// credit pays a player's winnings; Vel'Koz takes what he is owed first.
func (o *op) credit(player, series int64, kind Kind, amount int64) error {
	if _, err := o.add(entry{player: player, series: series, kind: kind, amount: amount}); err != nil {
		return err
	}
	debt, err := o.scalar("SELECT "+debtSQL, player, o.season.ID)
	if err != nil {
		return err
	}
	if repaid := min(amount, debt); repaid > 0 {
		_, err = o.add(entry{player: player, series: series, kind: KindLoanRepayment, amount: -repaid})
	}
	return err
}

// broke checks the player may ask Samira or Vel'Koz: a participant with
// nothing left. Stakes count as spent, since a bet is never lowered. A
// corrected result can leave a balance below zero; that is broke too.
func (o *op) broke(player int64) error {
	if _, ok := o.participant(player); !ok {
		return ErrNotParticipant
	}
	balance, err := o.balance(player)
	if err != nil {
		return err
	}
	if balance > 0 {
		return ErrNotBroke
	}
	return nil
}

// poor refuses a player with AlmsBelow Krakens or more: Samira's alms are
// for the ones under it.
func (o *op) poor(player int64) error {
	if _, ok := o.participant(player); !ok {
		return ErrNotParticipant
	}
	balance, err := o.balance(player)
	if err != nil {
		return err
	}
	if balance >= o.rules.AlmsBelow {
		return ErrNotBroke
	}
	return nil
}

// startedStage is the latest stage that started, 0 before the first: the
// one Samira's alms count for, so a break counts as the stage before it.
func (o *op) startedStage() int64 {
	var stage int64
	for _, st := range o.season.Stages {
		if !o.now.Before(st.StartsOn) {
			stage = st.ID
		}
	}
	return stage
}

// almsTaken reports that the player took alms within the last
// AlmsEveryDays.
func (o *op) almsTaken(player int64) (bool, error) {
	var taken bool
	since := o.now.Add(-time.Duration(o.rules.AlmsEveryDays) * 24 * time.Hour).UTC().Format(time.RFC3339)
	err := o.tx.QueryRowContext(o.ctx,
		`SELECT EXISTS (SELECT 1 FROM ledger WHERE player_id = ? AND season_id = ? AND kind = ? AND created_at >= ?)`,
		player, o.season.ID, KindAlms, since).Scan(&taken)
	return taken, err
}

// notifications returns the player's unseen notifications this season,
// oldest first, and marks them seen, along with any an earlier season left
// unseen: their series and balance are gone.
func (o *op) notifications(player int64) ([]Notification, error) {
	rows, err := o.tx.QueryContext(o.ctx, `
		SELECT l.kind, l.amount, COALESCE(l.series_id, 0), l.created_at
		FROM notifications n JOIN ledger l ON l.id = n.ledger_id
		WHERE l.player_id = ? AND l.season_id = ? AND n.seen_at IS NULL
		ORDER BY l.id`, player, o.season.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Notification{}
	for rows.Next() {
		var (
			n  Notification
			at string
		)
		if err := rows.Scan(&n.Kind, &n.Amount, &n.SeriesID, &at); err != nil {
			return nil, err
		}
		if n.At, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_, err = o.tx.ExecContext(o.ctx, `
		UPDATE notifications SET seen_at = ?
		WHERE seen_at IS NULL AND ledger_id IN (SELECT id FROM ledger WHERE player_id = ?)`, o.at, player)
	return out, err
}

// bets returns the bets on series as they stood before until, by player.
func (o *op) bets(series int64, until string) ([]bet, error) {
	rows, err := o.tx.QueryContext(o.ctx,
		`SELECT player_id, team_id, stake, odds, placed_at FROM bets WHERE series_id = ? ORDER BY player_id, id`, series)
	if err != nil {
		return nil, fmt.Errorf("load bets: %w", err)
	}
	defer rows.Close()
	var out []bet
	for rows.Next() {
		var (
			player, team, stake, odds int64
			placed                    string
		)
		if err := rows.Scan(&player, &team, &stake, &odds, &placed); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].player != player {
			out = append(out, bet{player: player})
		}
		b := &out[len(out)-1]
		if placed < until {
			b.team, b.stake, b.odds = team, stake, odds
		}
		b.late = stake - b.stake
	}
	return out, rows.Err()
}

func (o *op) balance(player int64) (int64, error) {
	return o.scalar("SELECT "+balanceSQL, player, o.season.ID)
}

func (o *op) scalar(query string, args ...any) (int64, error) {
	var n int64
	err := o.tx.QueryRowContext(o.ctx, query, args...).Scan(&n)
	return n, err
}

// add inserts a ledger row in the season and returns its id.
func (o *op) add(e entry) (int64, error) {
	if e.amount == 0 {
		return 0, nil
	}
	var id int64
	if err := o.tx.QueryRowContext(o.ctx, `
		INSERT INTO ledger (player_id, season_id, stage_id, series_id, kind, amount, created_at)
		VALUES (NULLIF(?, 0), ?, NULLIF(?, 0), NULLIF(?, 0), ?, ?, ?) RETURNING id`,
		e.player, o.season.ID, e.stage, e.series, e.kind, e.amount, o.at).Scan(&id); err != nil {
		return 0, fmt.Errorf("add %s: %w", e.kind, err)
	}
	return id, nil
}
