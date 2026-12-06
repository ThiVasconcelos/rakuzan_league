package accounts

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// roster returns a valid application roster: the five starting positions,
// then n substitutes.
func roster(n int) []ApplicationPlayer {
	var out []ApplicationPlayer
	for i, pos := range []league.Position{"top", "jungle", "mid", "bot", "support"} {
		out = append(out, ApplicationPlayer{Nickname: fmt.Sprintf("Starter %d", i), RiotID: fmt.Sprintf("starter%d#NEW", i), Position: pos})
	}
	for i := range n {
		out = append(out, ApplicationPlayer{Nickname: fmt.Sprintf("Sub %d", i), RiotID: fmt.Sprintf("sub%d#NEW", i), Position: "substitute"})
	}
	return out
}

// with returns the roster with player i changed by change.
func with(players []ApplicationPlayer, i int, change func(*ApplicationPlayer)) []ApplicationPlayer {
	players = slices.Clone(players)
	change(&players[i])
	return players
}

func TestApplyTeam(t *testing.T) {
	tests := []struct {
		name             string
		setup            func(f *fixture)
		tag, team, color string
		players          []ApplicationPlayer
		want             error // a *PlayerError for an error about one player
	}{
		{name: "valid", tag: " nova ", team: " Nova Esports ", color: "#2E6AFE", players: roster(2)},
		{name: "valid, starters only", tag: "N0", team: "Nova", color: "#1fa97a", players: roster(0)},
		{name: "valid, full bench", tag: "NOVA5", team: "Nova", color: "#1fa97a", players: roster(maxRoster - 5)},
		{name: "tag too short", tag: "N", team: "Nova", color: "#1fa97a", players: roster(0), want: ErrInvalidTag},
		{name: "tag too long", tag: "NOVAXX", team: "Nova", color: "#1fa97a", players: roster(0), want: ErrInvalidTag},
		{name: "tag with a space", tag: "NO VA", team: "Nova", color: "#1fa97a", players: roster(0), want: ErrInvalidTag},
		{name: "tag with an accent", tag: "NOVÁ", team: "Nova", color: "#1fa97a", players: roster(0), want: ErrInvalidTag},
		{name: "tag with a symbol", tag: "NO-V", team: "Nova", color: "#1fa97a", players: roster(0), want: ErrInvalidTag},
		{name: "name too short", tag: "NOVA", team: " N ", color: "#1fa97a", players: roster(0), want: ErrInvalidName},
		{name: "unreadable color", tag: "NOVA", team: "Nova", color: "#777777", players: roster(0), want: ErrInvalidColor},
		{name: "not a color", tag: "NOVA", team: "Nova", color: "blue", players: roster(0), want: ErrInvalidColor},
		{name: "no players", tag: "NOVA", team: "Nova", color: "#1fa97a", players: nil, want: ErrRosterSize},
		{name: "one player, no starter", tag: "NOVA", team: "Nova", color: "#1fa97a", players: roster(1)[5:]},
		{name: "eleven players", tag: "NOVA", team: "Nova", color: "#1fa97a", players: roster(maxRoster - 4), want: ErrRosterSize},
		{name: "blank nickname", tag: "NOVA", team: "Nova", color: "#1fa97a", want: &PlayerError{2, ErrInvalidNickname},
			players: with(roster(1), 2, func(p *ApplicationPlayer) { p.Nickname = " " })},
		{name: "bad Riot ID", tag: "NOVA", team: "Nova", color: "#1fa97a", want: &PlayerError{5, ErrInvalidRiotID},
			players: with(roster(1), 5, func(p *ApplicationPlayer) { p.RiotID = "sub0" })},
		{name: "unknown position", tag: "NOVA", team: "Nova", color: "#1fa97a", want: &PlayerError{3, ErrInvalidPosition},
			players: with(roster(1), 3, func(p *ApplicationPlayer) { p.Position = "adc" })},
		{name: "duplicate nickname", tag: "NOVA", team: "Nova", color: "#1fa97a", want: &PlayerError{5, ErrDuplicateNickname},
			players: with(roster(1), 5, func(p *ApplicationPlayer) { p.Nickname = "starter 0" })},
		{name: "duplicate Riot ID", tag: "NOVA", team: "Nova", color: "#1fa97a", want: &PlayerError{5, ErrDuplicateRiotID},
			players: with(roster(1), 5, func(p *ApplicationPlayer) { p.RiotID = "STARTER1 # new" })},
		{name: "two mids", tag: "NOVA", team: "Nova", color: "#1fa97a", want: &PlayerError{5, ErrDuplicatePosition},
			players: with(roster(1), 5, func(p *ApplicationPlayer) { p.Position = "mid" })},
		{name: "no support: an incomplete team is fine", tag: "NOVA", team: "Nova", color: "#1fa97a",
			players: with(roster(1), 4, func(p *ApplicationPlayer) { p.Position = "substitute" })},
		{name: "tag of a team", tag: "gen", team: "Nova", color: "#1fa97a", players: roster(0), want: ErrTagTaken},
		{name: "tag of a pending application", tag: "NOVA", team: "Nova", color: "#1fa97a", players: roster(0), want: ErrTagTaken,
			setup: func(f *fixture) { apply(f, other, "NOVA") }},
		{name: "tag of a rejected application", tag: "NOVA", team: "Nova", color: "#1fa97a", players: roster(0),
			setup: func(f *fixture) {
				if err := f.s.RejectTeamApplication(f.t.Context(), admin, apply(f, other, "NOVA").ID); err != nil {
					f.t.Fatal(err)
				}
			}},
		{name: "pending application of the user", tag: "NOVA", team: "Nova", color: "#1fa97a", players: roster(0),
			want: ErrApplicationPending, setup: func(f *fixture) { apply(f, nelly, "OTHER") }},
		{name: "rostered player", tag: "NOVA", team: "Nova", color: "#1fa97a", want: &PlayerError{1, ErrPlayerRostered},
			players: with(roster(0), 1, func(p *ApplicationPlayer) { p.RiotID = "Pitbull#CAT" })},
		{name: "rostered player, accented Riot ID in another case", tag: "NOVA", team: "Nova", color: "#1fa97a",
			want:    &PlayerError{3, ErrPlayerRostered},
			players: with(roster(0), 3, func(p *ApplicationPlayer) { p.RiotID = "JOÃO BIGODE#GAREN" })},
		{name: "no season", tag: "NOVA", team: "Nova", color: "#1fa97a", players: roster(0), want: league.ErrNoSeason,
			setup: func(f *fixture) { f.exec(`DELETE FROM seasons`) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, true)
			if tt.setup != nil {
				tt.setup(f)
			}
			app, err := f.s.ApplyTeam(t.Context(), nelly, tt.tag, tt.team, tt.color, tt.players)
			var got, want *PlayerError
			switch {
			case errors.As(tt.want, &want):
				if !errors.As(err, &got) || *got != *want {
					t.Fatalf("ApplyTeam() = %v, want %v", err, tt.want)
				}
			case !errors.Is(err, tt.want) || errors.As(err, &got):
				t.Fatalf("ApplyTeam() = %v, want %v", err, tt.want)
			}
			if err != nil {
				return
			}
			if app.Status != StatusPending || app.User != nil || app.ID == 0 || len(app.Players) != len(tt.players) {
				t.Errorf("application = %+v", app)
			}
			if f.riot.calls != 0 {
				t.Errorf("%d Riot calls, want none", f.riot.calls)
			}
		})
	}
}

func TestApplyTeamNormalizes(t *testing.T) {
	f := newFixture(t, true)
	players := with(roster(0), 0, func(p *ApplicationPlayer) { p.Nickname, p.RiotID = "  Ana ", " ana  #  BR1 " })
	app, err := f.s.ApplyTeam(t.Context(), nelly, " nova ", "  Nova Esports ", "#2E6AFE", players)
	if err != nil {
		t.Fatal(err)
	}
	want := ApplicationPlayer{Nickname: "Ana", RiotID: "ana#BR1", Position: "top"}
	if app.Tag != "NOVA" || app.Name != "Nova Esports" || app.Color != "#2e6afe" || app.Players[0] != want {
		t.Errorf("application = %+v", app)
	}
}

// apply submits a valid application as userID.
func apply(f *fixture, userID int64, tag string) TeamApplication {
	f.t.Helper()
	app, err := f.s.ApplyTeam(f.t.Context(), userID, tag, "Team "+tag, "#1fa97a", roster(0))
	if err != nil {
		f.t.Fatal(err)
	}
	return app
}

func TestTeamApplicationDecisions(t *testing.T) {
	tests := []struct {
		name       string
		act        func(f *fixture, id int64) error // on nelly's application NOVA
		want       error
		wantStatus Status
	}{
		{"approve", func(f *fixture, id int64) error {
			return f.s.ApproveTeamApplication(f.t.Context(), admin, id)
		}, nil, StatusApproved},
		{"reject", func(f *fixture, id int64) error {
			return f.s.RejectTeamApplication(f.t.Context(), admin, id)
		}, nil, StatusRejected},
		{"reject after approval", func(f *fixture, id int64) error {
			if err := f.s.ApproveTeamApplication(f.t.Context(), admin, id); err != nil {
				return err
			}
			return f.s.RejectTeamApplication(f.t.Context(), admin, id)
		}, ErrNotPending, StatusApproved},
		{"unknown application", func(f *fixture, id int64) error {
			return f.s.ApproveTeamApplication(f.t.Context(), admin, id+1)
		}, ErrApplicationNotFound, StatusPending},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, true)
			app := apply(f, nelly, "NOVA")
			teams := f.value(`SELECT count(*) FROM teams`)
			if err := tt.act(f, app.ID); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if got := f.value(`SELECT status FROM team_applications WHERE id = ?`, app.ID); got != string(tt.wantStatus) {
				t.Errorf("status = %v, want %s", got, tt.wantStatus)
			}
			if got := f.value(`SELECT count(*) FROM teams`); got != teams {
				t.Errorf("teams = %v, want %v: approval only records the decision", got, teams)
			}
		})
	}
}

func TestPendingTeamApplications(t *testing.T) {
	f := newFixture(t, true)
	first, second := apply(f, nelly, "NOVA"), apply(f, other, "VELHA")
	if err := f.s.RejectTeamApplication(t.Context(), admin, second.ID); err != nil {
		t.Fatal(err)
	}
	pending, err := f.s.PendingTeamApplications(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].ID != first.ID || pending[0].User == nil || pending[0].User.Name != "Nelly" ||
		len(pending[0].Players) != 5 || pending[0].Players[4].Position != "support" {
		t.Errorf("pending = %+v", pending)
	}
}

func TestMyRequests(t *testing.T) {
	f := newFixture(t, true)
	empty, err := f.s.MyRequests(t.Context(), nelly)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Claims == nil || empty.FreeAgent != nil || empty.TeamApplications == nil || empty.Timezone != "America/Sao_Paulo" {
		t.Errorf("requests of a new user = %#v, want empty lists in the season's timezone", empty)
	}

	cancelled := f.claim(nelly, "Hugo")
	if err := f.s.CancelClaim(t.Context(), nelly, cancelled.ID); err != nil {
		t.Fatal(err)
	}
	pending := f.claim(nelly, "Pitbull")
	challenge(f, pending.ID)
	f.claim(admin, "Koba")
	app := apply(f, nelly, "NOVA")
	register(f, other, "Nova", "nova#br1")

	r, err := f.s.MyRequests(t.Context(), nelly)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Claims) != 2 || r.Claims[0].ID != pending.ID || r.Claims[0].Icon == nil || !r.Claims[0].IconCheck ||
		r.Claims[1].Status != StatusCancelled || r.Claims[1].Icon != nil || r.Claims[0].User != nil {
		t.Errorf("claims = %+v", r.Claims)
	}
	if r.FreeAgent != nil {
		t.Errorf("free agent = %+v, want none", r.FreeAgent)
	}
	if len(r.TeamApplications) != 1 || r.TeamApplications[0].ID != app.ID || r.TeamApplications[0].User != nil {
		t.Errorf("team applications = %+v", r.TeamApplications)
	}

	r, err = f.s.MyRequests(t.Context(), other)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Claims) != 0 || r.FreeAgent == nil || r.FreeAgent.Player.Nickname != "Nova" ||
		r.FreeAgent.Status != StatusPending || r.FreeAgent.User != nil || len(r.TeamApplications) != 0 {
		t.Errorf("other's requests = %+v", r)
	}
}
