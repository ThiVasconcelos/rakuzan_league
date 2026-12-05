package mvp_test

import (
	"cmp"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/mvp"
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

var (
	round1Sat = at(2026, time.December, 12, 20) // round 1 is 2026-12-07 to 2026-12-13
	semiSun   = at(2027, time.January, 31, 20)
	finalSun  = at(2027, time.February, 7, 20)
)

type fixture struct {
	t  *testing.T
	db *sql.DB
}

// newFixture returns a fresh database seeded with the 2026/27 season.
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
	return &fixture{t: t, db: conn}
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

// play enters a played result between two teams.
func (f *fixture) play(a, b string, scoreA, scoreB int) {
	f.t.Helper()
	f.result(f.series(a, b), &league.Result{ScoreA: scoreA, ScoreB: scoreB})
}

// walkover enters a walkover won by side a.
func (f *fixture) walkover(a, b string) {
	f.t.Helper()
	f.result(f.series(a, b), &league.Result{ScoreA: 2, Walkover: true})
}

// playRound1 plays every series of round 1.
func (f *fixture) playRound1() {
	f.play("JDG", "MDP", 2, 1)
	f.play("MKOI", "KONO", 2, 0)
	f.play("GEN", "ACC", 0, 2)
}

// strength orders the teams for finishSeason: the stronger side wins.
var strength = []string{"JDG", "MKOI", "GEN", "MDP", "KONO", "ACC"}

// finishSeason enters every regular season result, the stronger team
// winning, and the semifinal's: MKOI (2nd) beats GEN (3rd), so the final is
// JDG vs MKOI.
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
	f.result(f.playoff(league.StageSemifinal), &league.Result{ScoreA: 3, ScoreB: 1})
}

// user adds a Discord user and returns their ID.
func (f *fixture) user(name string) int64 {
	f.t.Helper()
	return f.scalar(`
		INSERT INTO users (discord_id, name, created_at, last_login_at)
		VALUES (?, ?, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z') RETURNING id`, "d-"+name, name)
}

func (f *fixture) sync(now time.Time) {
	f.t.Helper()
	if err := mvp.Sync(f.t.Context(), f.db, now); err != nil {
		f.t.Fatalf("Sync(%s) = %v", now, err)
	}
}

func (f *fixture) polls(viewer int64, now time.Time) []mvp.Poll {
	f.t.Helper()
	polls, err := mvp.Polls(f.t.Context(), f.db, viewer, now)
	if err != nil {
		f.t.Fatalf("Polls(%s) = %v", now, err)
	}
	return polls
}

func (f *fixture) get(id, viewer int64, now time.Time) mvp.PollDetail {
	f.t.Helper()
	p, err := mvp.Get(f.t.Context(), f.db, id, viewer, now)
	if err != nil {
		f.t.Fatalf("Get(%d) = %v", id, err)
	}
	return p
}

func (f *fixture) vote(user, poll int64, nickname string, now time.Time) {
	f.t.Helper()
	if _, err := mvp.Vote(f.t.Context(), f.db, poll, user, f.player(nickname), now); err != nil {
		f.t.Fatalf("vote for %s in poll %d: %v", nickname, poll, err)
	}
}

// describe names a poll by scope (a playoff series by its stage), round
// number and team tags in alphabetical order: "series JDG MDP",
// "semifinal GEN MKOI", "round 1 ACC GEN JDG MDP".
func (f *fixture) describe(p mvp.Poll) string {
	f.t.Helper()
	words := []string{string(p.Scope)}
	switch p.Scope {
	case mvp.ScopeRound:
		words = append(words, fmt.Sprint(f.scalar(`SELECT number FROM stages WHERE id = ?`, p.StageID)))
	case mvp.ScopeSeries:
		var kind string
		if err := f.db.QueryRowContext(f.t.Context(), `SELECT kind FROM stages WHERE id = ?`, p.StageID).Scan(&kind); err != nil {
			f.t.Fatal(err)
		}
		if kind != string(league.StageRound) {
			words[0] = kind
		}
	}
	var tags []string
	for _, id := range p.TeamIDs {
		var tag string
		if err := f.db.QueryRowContext(f.t.Context(), `SELECT tag FROM teams WHERE id = ?`, id).Scan(&tag); err != nil {
			f.t.Fatal(err)
		}
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	return strings.Join(append(words, tags...), " ")
}

// find returns the live poll a description names.
func (f *fixture) find(description string, now time.Time) mvp.Poll {
	f.t.Helper()
	for _, p := range f.polls(0, now) {
		if f.describe(p) == description {
			return p
		}
	}
	f.t.Fatalf("no poll %q", description)
	return mvp.Poll{}
}

// opened describes the live polls opened at now, in list order.
func (f *fixture) opened(now time.Time) []string {
	f.t.Helper()
	out := []string{}
	for _, p := range f.polls(0, now) {
		if p.OpenedAt.Equal(now) {
			out = append(out, f.describe(p))
		}
	}
	return out
}

func nicknames(cands []mvp.Candidate) []string {
	out := []string{}
	for _, c := range cands {
		out = append(out, c.Nickname)
	}
	return out
}

func TestOpening(t *testing.T) {
	tests := []struct {
		name string
		play func(*fixture)
		want []string // the polls, in list order
	}{
		{
			name: "no results",
			play: func(*fixture) {},
			want: []string{},
		},
		{
			name: "series played",
			play: func(f *fixture) { f.play("JDG", "MDP", 2, 1) },
			want: []string{"series JDG MDP"},
		},
		{
			name: "walkover: nobody played",
			play: func(f *fixture) { f.walkover("JDG", "MDP") },
			want: []string{},
		},
		{
			name: "round not over",
			play: func(f *fixture) {
				f.play("JDG", "MDP", 2, 1)
				f.play("GEN", "ACC", 0, 2)
			},
			want: []string{"series JDG MDP", "series ACC GEN"},
		},
		{
			name: "round over",
			play: (*fixture).playRound1,
			want: []string{"series JDG MDP", "series KONO MKOI", "series ACC GEN",
				"round 1 ACC GEN JDG KONO MDP MKOI"},
		},
		{
			name: "round over with a walkover: its teams did not play",
			play: func(f *fixture) {
				f.play("JDG", "MDP", 2, 1)
				f.walkover("MKOI", "KONO")
				f.play("GEN", "ACC", 0, 2)
			},
			want: []string{"series JDG MDP", "series ACC GEN", "round 1 ACC GEN JDG MDP"},
		},
		{
			name: "round of walkovers",
			play: func(f *fixture) {
				f.walkover("JDG", "MDP")
				f.walkover("MKOI", "KONO")
				f.walkover("GEN", "ACC")
			},
			want: []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			tt.play(f)
			got := []string{}
			for _, p := range f.polls(0, round1Sat) {
				got = append(got, f.describe(p))
				if !p.OpenedAt.Equal(round1Sat) || !p.ClosesAt.Equal(round1Sat.Add(48*time.Hour)) || p.Closed {
					t.Errorf("%s: opened %s, closes %s, closed %t", f.describe(p), p.OpenedAt, p.ClosesAt, p.Closed)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("polls = %q, want %q", got, tt.want)
			}

			// Syncing again changes nothing.
			rows := f.scalar(`SELECT COUNT(*) FROM mvp_polls`)
			f.sync(round1Sat)
			f.sync(round1Sat.Add(time.Hour))
			if got := f.scalar(`SELECT COUNT(*) FROM mvp_polls`); got != rows {
				t.Errorf("syncing again: %d poll rows, want %d", got, rows)
			}
		})
	}
}

func TestSeasonPoll(t *testing.T) {
	tests := []struct {
		name  string
		final league.Result
		want  []string // the polls the final opens
	}{
		{
			name:  "final played",
			final: league.Result{ScoreA: 3, ScoreB: 1},
			want:  []string{"final JDG MKOI", "season ACC GEN JDG KONO MDP MKOI"},
		},
		{
			name:  "final by walkover",
			final: league.Result{ScoreA: 3, Walkover: true},
			want:  []string{"season ACC GEN JDG KONO MDP MKOI"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.finishSeason()
			f.sync(semiSun)
			if got := f.opened(semiSun); len(got) != 15+5+1 || got[len(got)-1] != "semifinal GEN MKOI" {
				t.Fatalf("before the final: %d polls %q, want 15 series, 5 rounds and the semifinal", len(got), got)
			}

			f.result(f.playoff(league.StageFinal), &tt.final)
			if got := f.opened(finalSun); !slices.Equal(got, tt.want) {
				t.Errorf("the final opened %q, want %q", got, tt.want)
			}
			season := f.find(tt.want[len(tt.want)-1], finalSun)
			approved := f.scalar(`SELECT COUNT(*) FROM roster_entries WHERE status = 'approved'`)
			if got := len(f.get(season.ID, 0, finalSun).Candidates); int64(got) != approved {
				t.Errorf("season poll has %d candidates, want everyone (%d)", got, approved)
			}
		})
	}
}

// TestOrder checks the list: open polls closing soonest first, then closed
// ones newest first. Round 1's results come in an hour apart, so its polls
// close an hour apart too.
func TestOrder(t *testing.T) {
	last := round1Sat.Add(2 * time.Hour) // GEN vs ACC, the last result of round 1
	tests := []struct {
		name string
		at   time.Time
		want []string
	}{
		{
			name: "all open",
			at:   last.Add(time.Hour),
			want: []string{"series JDG MDP", "series KONO MKOI", "series ACC GEN", "round 1 ACC GEN JDG KONO MDP MKOI"},
		},
		{
			name: "first closed",
			at:   round1Sat.Add(48 * time.Hour),
			want: []string{"series KONO MKOI", "series ACC GEN", "round 1 ACC GEN JDG KONO MDP MKOI", "series JDG MDP"},
		},
		{
			name: "all closed",
			at:   last.Add(48 * time.Hour),
			want: []string{"round 1 ACC GEN JDG KONO MDP MKOI", "series ACC GEN", "series KONO MKOI", "series JDG MDP"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.play("JDG", "MDP", 2, 1)
			f.sync(round1Sat)
			f.play("MKOI", "KONO", 2, 0)
			f.sync(round1Sat.Add(time.Hour))
			f.play("GEN", "ACC", 0, 2)
			f.sync(last)

			got := []string{}
			for _, p := range f.polls(0, tt.at) {
				got = append(got, f.describe(p))
				if wantClosed := !tt.at.Before(p.ClosesAt); p.Closed != wantClosed || (p.Result != nil) != wantClosed {
					t.Errorf("%s: closed %t, result %v; want closed %t", f.describe(p), p.Closed, p.Result, wantClosed)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("polls = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestBallot checks who is on a series' ballot: the approved roster entries
// of both teams when the poll opened.
func TestBallot(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO players (nickname) VALUES ('Pending'), ('Late')`)
	f.exec(`INSERT INTO roster_entries (team_id, player_id, status)
		SELECT t.id, p.id, 'pending' FROM teams t, players p WHERE t.tag = 'JDG' AND p.nickname = 'Pending'`)
	f.play("JDG", "MDP", 2, 1)
	f.sync(round1Sat)

	// Roster changes after the poll opened leave the ballot alone.
	f.exec(`INSERT INTO roster_entries (team_id, player_id)
		SELECT t.id, p.id FROM teams t, players p WHERE t.tag = 'JDG' AND p.nickname = 'Late'`)
	f.exec(`DELETE FROM roster_entries WHERE player_id = ?`, f.player("Ortale"))

	poll := f.get(f.find("series JDG MDP", round1Sat).ID, 0, round1Sat)
	want := []string{"Bsan", "Gala", "Kairuus", "Sato", "Yato", // JDG
		"Bulhões", "Cenoura Milanesa", "Kyppe", "Ortale", "Pikachu Dormindo"} // MDP
	if got := nicknames(poll.Candidates); !slices.Equal(got, want) {
		t.Errorf("ballot = %q, want %q", got, want)
	}
	for _, c := range poll.Candidates {
		var want league.Position
		if c.Nickname == "Kyppe" {
			want = "top" // the only position the seed sets
		}
		if c.Position != want {
			t.Errorf("%s position = %q, want %q", c.Nickname, c.Position, want)
		}
	}
}

func TestVote(t *testing.T) {
	closes := round1Sat.Add(48 * time.Hour)
	tests := []struct {
		name   string
		before func(f *fixture, user int64) // before voting
		poll   int64                        // 0: the JDG vs MDP poll
		player string                       // "": not a player
		at     time.Time
		want   error
	}{
		{name: "candidate", player: "Sato", at: round1Sat.Add(time.Hour)},
		{
			name:   "yourself",
			before: func(f *fixture, user int64) { f.exec(`UPDATE players SET user_id = ? WHERE nickname = 'Kyppe'`, user) },
			player: "Kyppe",
			at:     round1Sat.Add(time.Hour),
		},
		{name: "last second", player: "Sato", at: closes.Add(-time.Second)},
		{name: "closed", player: "Sato", at: closes, want: mvp.ErrPollClosed},
		{name: "closed, not a candidate", player: "Koba", at: closes, want: mvp.ErrPollClosed},
		{name: "team that did not play", player: "Koba", at: round1Sat.Add(time.Hour), want: mvp.ErrNotACandidate},
		{name: "not a player", at: round1Sat.Add(time.Hour), want: mvp.ErrNotACandidate},
		{name: "unknown poll", poll: 999, player: "Sato", at: round1Sat.Add(time.Hour), want: mvp.ErrPollNotFound},
		{
			name:   "void poll",
			before: func(f *fixture, _ int64) { f.result(f.series("JDG", "MDP"), nil) },
			player: "Sato",
			at:     round1Sat.Add(time.Hour),
			want:   mvp.ErrPollNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.play("JDG", "MDP", 2, 1)
			f.sync(round1Sat)
			user := f.user("ana")
			poll := cmp.Or(tt.poll, f.find("series JDG MDP", round1Sat).ID)
			if tt.before != nil {
				tt.before(f, user)
			}
			var player int64 = 999999
			if tt.player != "" {
				player = f.player(tt.player)
			}

			got, err := mvp.Vote(t.Context(), f.db, poll, user, player, tt.at)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Vote = %v, want %v", err, tt.want)
			}
			if err != nil {
				if n := f.scalar(`SELECT COUNT(*) FROM mvp_votes`); n != 0 {
					t.Errorf("a refused vote stored %d rows", n)
				}
				return
			}
			if got.MyVote != player || got.Result != nil {
				t.Errorf("after voting: myVote %d, result %v; want %d and hidden", got.MyVote, got.Result, player)
			}
			for _, c := range got.Candidates {
				if c.Votes != nil {
					t.Errorf("%s votes shown while open", c.Nickname)
				}
			}
		})
	}
}

func TestResults(t *testing.T) {
	tests := []struct {
		name    string
		votes   [][2]string // user, nickname: in order, a later vote replaces the user's earlier one
		total   int
		winners []string
	}{
		{name: "nobody voted", winners: []string{}},
		{
			name:    "one winner",
			votes:   [][2]string{{"ana", "Sato"}, {"bia", "Sato"}, {"caio", "Kyppe"}},
			total:   3,
			winners: []string{"Sato"},
		},
		{
			name:    "tie",
			votes:   [][2]string{{"ana", "Sato"}, {"bia", "Kyppe"}},
			total:   2,
			winners: []string{"Sato", "Kyppe"}, // by team, then nickname
		},
		{
			name:    "changed vote counts once",
			votes:   [][2]string{{"ana", "Sato"}, {"bia", "Kyppe"}, {"ana", "Kyppe"}},
			total:   2,
			winners: []string{"Kyppe"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.play("JDG", "MDP", 2, 1)
			f.sync(round1Sat)
			poll := f.find("series JDG MDP", round1Sat).ID
			users := map[string]int64{}
			counts := map[string]int{}
			last := map[string]string{}
			for i, v := range tt.votes {
				if users[v[0]] == 0 {
					users[v[0]] = f.user(v[0])
				}
				f.vote(users[v[0]], poll, v[1], round1Sat.Add(time.Duration(i+1)*time.Minute))
				last[v[0]] = v[1]
			}
			for _, nickname := range last {
				counts[nickname]++
			}

			open := round1Sat.Add(47 * time.Hour)
			if p := f.get(poll, 0, open); p.Result != nil {
				t.Errorf("result shown while open: %+v", p.Result)
			}
			for _, p := range f.polls(0, open) {
				if p.Result != nil {
					t.Errorf("list shows a result while open: %+v", p.Result)
				}
			}
			for user, nickname := range last {
				if p := f.get(poll, users[user], open); p.MyVote != f.player(nickname) {
					t.Errorf("%s's vote = %d, want %s", user, p.MyVote, nickname)
				}
			}

			closed := round1Sat.Add(48 * time.Hour)
			p := f.get(poll, 0, closed)
			if p.Result == nil || p.Result.Votes != tt.total || !slices.Equal(nicknames(p.Result.Winners), tt.winners) {
				t.Fatalf("result = %+v, want %d votes and winners %q", p.Result, tt.total, tt.winners)
			}
			for _, c := range p.Candidates {
				if c.Votes == nil || *c.Votes != counts[c.Nickname] {
					t.Errorf("%s votes = %v, want %d", c.Nickname, c.Votes, counts[c.Nickname])
				}
			}
			listed := f.polls(0, closed)
			if len(listed) != 1 || listed[0].Result == nil || !slices.Equal(nicknames(listed[0].Result.Winners), tt.winners) {
				t.Errorf("list = %+v, want the poll with winners %q", listed, tt.winners)
			}
		})
	}
}

// TestCorrections changes results under a poll someone voted in: a
// correction that keeps the poll's teams leaves it alone; any other voids
// an open poll, and its subject gets a fresh poll if it still qualifies. A
// closed poll stands, other teams included, until its subject loses its
// result.
func TestCorrections(t *testing.T) {
	jdgMdp := func(r *league.Result) func(*fixture) {
		return func(f *fixture) { f.result(f.series("JDG", "MDP"), r) }
	}
	afterOpen, afterClose := round1Sat.Add(2*time.Hour), round1Sat.Add(49*time.Hour)
	tests := []struct {
		name    string
		play    func(*fixture) // before the polls open at round1Sat
		watched string         // the poll voted in
		correct func(*fixture)
		at      time.Time
		kept    bool     // the watched poll stands, with its vote
		opened  []string // polls the correction opens
	}{
		{
			name:    "score corrected",
			watched: "series JDG MDP",
			correct: jdgMdp(&league.Result{ScoreA: 2, ScoreB: 0}),
			at:      afterOpen,
			kept:    true,
		},
		{
			name:    "winner corrected",
			watched: "series JDG MDP",
			correct: jdgMdp(&league.Result{ScoreA: 1, ScoreB: 2}),
			at:      afterOpen,
			kept:    true,
		},
		{
			name:    "result removed",
			watched: "series JDG MDP",
			correct: jdgMdp(nil),
			at:      afterOpen,
		},
		{
			name:    "result removed, then entered again",
			watched: "series JDG MDP",
			correct: func(f *fixture) {
				jdgMdp(nil)(f)
				f.sync(afterOpen.Add(-time.Hour))
				jdgMdp(&league.Result{ScoreA: 2, ScoreB: 1})(f)
			},
			at:     afterOpen,
			opened: []string{"series JDG MDP"},
		},
		{
			name:    "turned into a walkover",
			watched: "series JDG MDP",
			correct: jdgMdp(&league.Result{ScoreA: 2, Walkover: true}),
			at:      afterOpen,
		},
		{
			name:    "removed after closing",
			watched: "series JDG MDP",
			correct: jdgMdp(nil),
			at:      afterClose,
		},
		{
			// A result entered on the wrong series: its closed poll goes
			// with it, so the real series gets a poll of its own.
			name:    "removed after closing, then played",
			watched: "series JDG MDP",
			correct: func(f *fixture) {
				jdgMdp(nil)(f)
				f.sync(afterClose)
				jdgMdp(&league.Result{ScoreA: 2, ScoreB: 1})(f)
			},
			at:     afterClose.Add(7 * 24 * time.Hour),
			opened: []string{"series JDG MDP"},
		},
		{
			name:    "walkover after closing",
			watched: "series JDG MDP",
			correct: jdgMdp(&league.Result{ScoreB: 2, Walkover: true}),
			at:      afterClose,
		},
		{
			name:    "round: a series turned into a walkover after closing",
			play:    (*fixture).playRound1,
			watched: "round 1 ACC GEN JDG KONO MDP MKOI",
			correct: func(f *fixture) { f.walkover("MKOI", "KONO") },
			at:      afterClose,
			kept:    true,
		},
		{
			// Without JDG vs MDP the regular season is not over, so the
			// playoff sides are unknown, yet the semifinal keeps its result.
			name:    "semifinal: a regular season result removed after closing, then entered again",
			play:    (*fixture).finishSeason,
			watched: "semifinal GEN MKOI",
			correct: func(f *fixture) {
				jdgMdp(nil)(f)
				f.sync(afterClose)
				jdgMdp(&league.Result{ScoreA: 2})(f)
			},
			at:     afterClose.Add(7 * 24 * time.Hour),
			kept:   true,
			opened: []string{"series JDG MDP", "round 1 ACC GEN JDG KONO MDP MKOI"},
		},
		{
			name:    "round: score corrected",
			play:    (*fixture).playRound1,
			watched: "round 1 ACC GEN JDG KONO MDP MKOI",
			correct: func(f *fixture) { f.play("GEN", "ACC", 1, 2) },
			at:      afterOpen,
			kept:    true,
		},
		{
			name:    "round: a series turned into a walkover",
			play:    (*fixture).playRound1,
			watched: "round 1 ACC GEN JDG KONO MDP MKOI",
			correct: func(f *fixture) { f.walkover("MKOI", "KONO") },
			at:      afterOpen,
			opened:  []string{"round 1 ACC GEN JDG MDP"},
		},
		{
			// MDP beating GEN puts MDP third: the semifinal becomes MKOI
			// vs MDP. Round 5's teams stay, so its poll stands.
			name:    "bracket moved under the semifinal",
			play:    (*fixture).finishSeason,
			watched: "semifinal GEN MKOI",
			correct: func(f *fixture) { f.play("GEN", "MDP", 0, 2) },
			at:      afterOpen,
			opened:  []string{"semifinal MDP MKOI"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if tt.play == nil {
				tt.play = jdgMdp(&league.Result{ScoreA: 2, ScoreB: 1})
			}
			tt.play(f)
			f.sync(round1Sat)
			ana := f.user("ana")
			watched := f.get(f.find(tt.watched, round1Sat).ID, 0, round1Sat)
			f.vote(ana, watched.ID, watched.Candidates[0].Nickname, round1Sat.Add(time.Hour))
			round5 := f.scalar(`SELECT COUNT(*) FROM mvp_polls p JOIN stages st ON st.id = p.stage_id WHERE st.number = 5`)

			tt.correct(f)
			p, err := mvp.Get(t.Context(), f.db, watched.ID, ana, tt.at)
			switch {
			case tt.kept && err != nil:
				t.Fatalf("watched poll: %v, want it kept", err)
			case tt.kept && p.MyVote != watched.Candidates[0].PlayerID:
				t.Errorf("watched poll lost the vote: myVote %d", p.MyVote)
			case !tt.kept && !errors.Is(err, mvp.ErrPollNotFound):
				t.Errorf("watched poll: %v, want it void", err)
			}
			if got := f.opened(tt.at); !slices.Equal(got, tt.opened) {
				t.Errorf("the correction opened %q, want %q", got, tt.opened)
			}
			if got := f.scalar(`SELECT COUNT(*) FROM mvp_polls p JOIN stages st ON st.id = p.stage_id WHERE st.number = 5`); got != round5 {
				t.Errorf("round 5 has %d poll rows, want %d", got, round5)
			}
		})
	}
}

// TestStaleSeason opens a poll while a sync holds the season it loaded
// before the result: that sync loads the season again instead of voiding
// the new poll.
func TestStaleSeason(t *testing.T) {
	f := newFixture(t)
	entered := false
	mvp.OnSeasonLoaded(t, func() {
		if entered {
			return
		}
		entered = true
		f.play("JDG", "MDP", 2, 1)
		f.sync(round1Sat) // another request opens the poll
	})
	f.sync(round1Sat.Add(time.Hour)) // loaded the season without the result

	if !entered {
		t.Fatal("the hook never ran")
	}
	polls := f.polls(0, round1Sat.Add(time.Hour))
	if len(polls) != 1 || !polls[0].OpenedAt.Equal(round1Sat) {
		t.Errorf("polls = %+v, want the one opened at %s", polls, round1Sat)
	}
	if n := f.scalar(`SELECT COUNT(*) FROM mvp_polls WHERE voided_at IS NOT NULL`); n != 0 {
		t.Errorf("%d polls voided", n)
	}
}

func TestSeedReplaceWipesPolls(t *testing.T) {
	f := newFixture(t)
	f.finishSeason()
	f.result(f.playoff(league.StageFinal), &league.Result{ScoreA: 3})
	f.sync(finalSun)
	season := f.find("season ACC GEN JDG KONO MDP MKOI", finalSun)
	f.vote(f.user("ana"), season.ID, "Sato", finalSun)
	f.result(f.series("JDG", "MDP"), nil)
	f.sync(finalSun.Add(time.Hour)) // a void poll too

	seed, err := league.ReadSeedFile(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(t.Context(), f.db, true); err != nil {
		t.Fatalf("Apply(replace) with polls = %v", err)
	}
	for _, table := range []string{"mvp_polls", "mvp_candidates", "mvp_votes"} {
		if rows := f.scalar(`SELECT COUNT(*) FROM ` + table); rows != 0 {
			t.Errorf("%d %s rows survived the season", rows, table)
		}
	}
}
