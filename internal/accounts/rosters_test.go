package accounts

import (
	"errors"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// The seeded season's team ids, in seed order.
const (
	teamJDG int64 = 1
	teamGEN int64 = 3
	teamMDP int64 = 6 // Kyppe plays top
)

// entry reads a player's roster entry on a team: its status and position,
// "" when there is none.
func (f *fixture) entry(teamID, playerID int64) (status, position string) {
	f.t.Helper()
	if err := f.db.QueryRowContext(f.t.Context(), `
		SELECT COALESCE(MAX(status), ''), COALESCE(MAX(position), '') FROM roster_entries WHERE team_id = ? AND player_id = ?`,
		teamID, playerID).Scan(&status, &position); err != nil {
		f.t.Fatal(err)
	}
	return status, position
}

// freeAgent registers nelly as the free agent Nova and approves her; it
// returns her player id.
func (f *fixture) freeAgent() int64 {
	f.t.Helper()
	fa := register(f, nelly, "Nova", "nova#br1")
	if err := f.s.ApproveFreeAgent(f.t.Context(), fa.Player.ID); err != nil {
		f.t.Fatal(err)
	}
	return fa.Player.ID
}

func (f *fixture) freeAgentStatus(playerID int64) Status {
	f.t.Helper()
	return Status(f.value(`SELECT status FROM free_agents WHERE player_id = ?`, playerID).(string))
}

func TestAddPlayer(t *testing.T) {
	tests := []struct {
		name     string
		riotOn   bool
		setup    func(f *fixture)
		team     int64
		nickname string
		riotID   string
		position league.Position
		want     error
		// What is stored when accepted.
		wantNickname, wantRiotID, wantPUUID string
	}{
		{name: "new player, Riot on", riotOn: true, team: teamGEN, nickname: "Newcomer", riotID: "newcomer # new",
			position: "substitute", wantNickname: "Newcomer", wantRiotID: "Newcomer#NEW", wantPUUID: "p-newcomer"},
		{name: "new player, Riot off", team: teamGEN, nickname: "Newcomer", riotID: "newcomer#new",
			wantNickname: "Newcomer", wantRiotID: "newcomer#new"},
		{name: "known player keeps their nickname", riotOn: true, team: teamGEN, nickname: "Someone", riotID: "retired#old",
			setup:        func(f *fixture) { f.freePlayer("Retired", "retired", "old") },
			wantNickname: "Retired", wantRiotID: "Retired#OLD", wantPUUID: "p-retired"},
		{name: "rostered player", riotOn: true, team: teamJDG, nickname: "Pit", riotID: "pitbull#cat", want: ErrPlayerRostered},
		{name: "rostered player, accented Riot ID in another case", team: teamJDG, nickname: "JB", riotID: "JOÃO BIGODE#GAREN",
			want: ErrPlayerRostered},
		{name: "nickname taken", riotOn: true, team: teamGEN, nickname: "KOBA", riotID: "newcomer#new", want: ErrNicknameTaken},
		{name: "invalid nickname", team: teamGEN, nickname: " ", riotID: "newcomer#new", want: ErrInvalidNickname},
		{name: "invalid Riot ID", team: teamGEN, nickname: "Newcomer", riotID: "newcomer", want: ErrInvalidRiotID},
		{name: "nickname alone, Riot on", riotOn: true, team: teamGEN, nickname: "Newcomer", wantNickname: "Newcomer"},
		{name: "nickname alone, a known player without a team", team: teamGEN, nickname: "retired",
			setup: func(f *fixture) {
				f.exec(`UPDATE players SET riot_game_name = NULL, riot_tag_line = NULL WHERE id = ?`, f.freePlayer("Retired", "", ""))
			},
			wantNickname: "Retired"},
		{name: "nickname alone, a rostered player", team: teamGEN, nickname: "koba", want: ErrPlayerRostered},
		{name: "account not on BR", riotOn: true, team: teamGEN, nickname: "Gringo", riotID: "gringo#na1", want: ErrNotBR},
		{name: "Riot ID not found", riotOn: true, team: teamGEN, nickname: "Ghost", riotID: "ghost#br1", want: ErrRiotIDNotFound},
		{name: "starting position taken", team: teamMDP, nickname: "Newcomer", riotID: "newcomer#new", position: "top",
			want: ErrDuplicatePosition},
		{name: "unknown position", team: teamGEN, nickname: "Newcomer", riotID: "newcomer#new", position: "adc",
			want: ErrInvalidPosition},
		{name: "unknown team", team: 99, nickname: "Newcomer", riotID: "newcomer#new", want: ErrTeamNotFound},
		{name: "withdrawn team", team: teamGEN, nickname: "Newcomer", riotID: "newcomer#new", want: league.ErrTeamWithdrawn,
			setup: func(f *fixture) { f.exec(`UPDATE teams SET withdrawn_at = '' WHERE id = ?`, teamGEN) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, tt.riotOn)
			if tt.setup != nil {
				tt.setup(f)
			}
			p, err := f.s.AddPlayer(t.Context(), admin, tt.team, tt.nickname, tt.riotID, tt.position)
			if !errors.Is(err, tt.want) {
				t.Fatalf("AddPlayer() = %v, want %v", err, tt.want)
			}
			if err != nil {
				if n := f.value(`SELECT COUNT(*) FROM players WHERE nickname = 'Newcomer'`); n != int64(0) {
					t.Error("a refused add left a player behind")
				}
				return
			}
			riotID := ""
			if p.RiotID != nil {
				riotID = *p.RiotID
			}
			if p.Status != StatusApproved || p.Nickname != tt.wantNickname || riotID != tt.wantRiotID ||
				p.ProposedBy != nil || p.Slug == "" {
				t.Errorf("entry = %+v (Riot ID %v)", p, p.RiotID)
			}
			if puuid, _ := f.value(`SELECT COALESCE(puuid, '') FROM players WHERE id = ?`, p.ID).(string); puuid != tt.wantPUUID {
				t.Errorf("PUUID = %q, want %q", puuid, tt.wantPUUID)
			}
			if _, position := f.entry(tt.team, p.ID); position != string(tt.position) {
				t.Errorf("position = %q, want %q", position, tt.position)
			}
		})
	}
}

func TestAddFreeAgentSignsThem(t *testing.T) {
	f := newFixture(t, true)
	nova := f.freeAgent()
	p, err := f.s.AddPlayer(t.Context(), admin, teamGEN, "ignored", "nova#br1", "")
	if err != nil || p.ID != nova {
		t.Fatalf("AddPlayer() = %+v, %v; want Nova's entry", p, err)
	}
	if got := f.freeAgentStatus(nova); got != StatusSigned {
		t.Errorf("free agent status = %s, want signed", got)
	}
}

func TestProposals(t *testing.T) {
	f := newFixture(t, true)
	ctx := t.Context()
	p, err := f.s.ProposePlayer(ctx, nelly, teamGEN, "Newcomer", "newcomer#new", "substitute")
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != StatusPending || p.ProposedBy == nil || p.ProposedBy.ID != nelly || p.ProposedAt == nil {
		t.Fatalf("proposal = %+v, want pending, by nelly", p)
	}
	// Not on the team yet: the public season leaves it out.
	season, err := league.LoadCurrentSeason(ctx, f.db)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range season.Teams[teamGEN-1].Roster {
		if r.PlayerID == p.ID {
			t.Error("the season's roster lists a pending player")
		}
	}
	pending, err := f.s.PendingProposals(ctx)
	if err != nil || len(pending) != 1 || pending[0].Team.ID != teamGEN || pending[0].ID != p.ID {
		t.Fatalf("PendingProposals() = %+v, %v", pending, err)
	}

	if err := f.s.ApproveProposal(ctx, teamGEN, p.ID); err != nil {
		t.Fatal(err)
	}
	if status, _ := f.entry(teamGEN, p.ID); status != "approved" {
		t.Errorf("entry status = %q, want approved", status)
	}
	if err := f.s.RejectProposal(ctx, teamGEN, p.ID); !errors.Is(err, ErrNotPending) {
		t.Errorf("RejectProposal(approved) = %v, want ErrNotPending", err)
	}

	// A rejected proposal takes the player it created with it.
	q, err := f.s.ProposePlayer(ctx, nelly, teamGEN, "Another", "another#br1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.RejectProposal(ctx, teamGEN, q.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.value(`SELECT COUNT(*) FROM players WHERE id = ?`, q.ID); n != int64(0) {
		t.Error("the rejected proposal's player is still there")
	}
	if err := f.s.RejectProposal(ctx, teamGEN, q.ID); !errors.Is(err, ErrNotOnRoster) {
		t.Errorf("RejectProposal(gone) = %v, want ErrNotOnRoster", err)
	}
	// A known player something refers to survives the rejection.
	for _, known := range []struct {
		name, gameName, tagLine string
		refer                   func(playerID int64)
	}{
		{"Riot data collected", "retired", "old", func(int64) {
			f.exec(`INSERT INTO rank_snapshots (puuid, queue_type, tier, division, league_points, wins, losses, taken_at)
				VALUES ('p-retired', 'RANKED_SOLO_5x5', 'GOLD', 'II', 10, 5, 5, '')`)
		}},
		{"on an MVP ballot", "bigode2", "gar", func(playerID int64) {
			f.exec(`INSERT INTO mvp_polls (id, season_id, scope, teams, opened_at, closes_at)
				SELECT 1, id, 'season', '[3]', '', '' FROM seasons`)
			f.exec(`INSERT INTO mvp_candidates (poll_id, player_id, team_id) VALUES (1, ?, ?)`, playerID, teamGEN)
		}},
	} {
		id := f.freePlayer(known.name, known.gameName, known.tagLine)
		known.refer(id)
		if _, err := f.s.ProposePlayer(ctx, nelly, teamGEN, "x", known.gameName+"#"+known.tagLine, ""); err != nil {
			t.Fatalf("%s: ProposePlayer() = %v", known.name, err)
		}
		if err := f.s.RejectProposal(ctx, teamGEN, id); err != nil {
			t.Fatalf("%s: RejectProposal() = %v", known.name, err)
		}
		if status, _ := f.entry(teamGEN, id); status != "" {
			t.Errorf("%s: entry still %q", known.name, status)
		}
		if n := f.value(`SELECT COUNT(*) FROM players WHERE id = ?`, id); n != int64(1) {
			t.Errorf("%s: rejecting deleted the player", known.name)
		}
	}
}

func TestRemovePlayer(t *testing.T) {
	f := newFixture(t, true)
	ctx := t.Context()
	nova := f.freeAgent()
	if _, err := f.s.AddPlayer(ctx, admin, teamGEN, "Nova", "nova#br1", ""); err != nil {
		t.Fatal(err)
	}
	if err := f.s.RemovePlayer(ctx, teamGEN, nova); err != nil {
		t.Fatal(err)
	}
	if status, _ := f.entry(teamGEN, nova); status != "" {
		t.Errorf("entry still %q", status)
	}
	if got := f.freeAgentStatus(nova); got != StatusApproved {
		t.Errorf("released free agent = %s, want back on the board (approved)", got)
	}
	if err := f.s.RemovePlayer(ctx, teamGEN, nova); !errors.Is(err, ErrNotOnRoster) {
		t.Errorf("RemovePlayer(again) = %v, want ErrNotOnRoster", err)
	}
	if n := f.value(`SELECT COUNT(*) FROM players WHERE id = ?`, nova); n != int64(1) {
		t.Error("removing deleted the player")
	}
}

func TestSetPositions(t *testing.T) {
	tests := []struct {
		name      string
		positions map[string]league.Position // by nickname, on MDP
		want      error
	}{
		{"swap two starters at once", map[string]league.Position{"Kyppe": "mid", "Ortale": "top"}, nil},
		{"unset", map[string]league.Position{"Kyppe": ""}, nil},
		{"substitutes repeat", map[string]league.Position{"Ortale": "substitute", "Bulhões": "substitute"}, nil},
		{"a starter twice", map[string]league.Position{"Ortale": "top"}, ErrDuplicatePosition},
		{"unknown position", map[string]league.Position{"Ortale": "adc"}, ErrInvalidPosition},
		{"player of another team", map[string]league.Position{"Koba": "mid"}, ErrNotOnRoster},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, false)
			positions := map[int64]league.Position{}
			for nickname, p := range tt.positions {
				positions[f.player(nickname)] = p
			}
			err := f.s.SetPositions(t.Context(), teamMDP, positions)
			if !errors.Is(err, tt.want) {
				t.Fatalf("SetPositions() = %v, want %v", err, tt.want)
			}
			for nickname, p := range tt.positions {
				_, got := f.entry(teamMDP, f.player(nickname))
				want := string(p)
				if err != nil { // nothing changed
					want = map[string]string{"Kyppe": "top"}[nickname]
				}
				if got != want {
					t.Errorf("%s plays %q, want %q", nickname, got, want)
				}
			}
		})
	}
}

func TestSetPresident(t *testing.T) {
	f := newFixture(t, true)
	ctx := t.Context()
	president := func() any {
		return f.value(`SELECT COALESCE(MAX(player_id), 0) FROM roster_entries WHERE team_id = ? AND is_president = 1`, teamGEN)
	}
	koba, pitbull := f.player("Koba"), f.player("Pitbull")
	if err := f.s.SetPresident(ctx, teamGEN, koba); err != nil || president() != koba {
		t.Fatalf("SetPresident(Koba) = %v, president %v", err, president())
	}
	if err := f.s.SetPresident(ctx, teamGEN, pitbull); err != nil || president() != pitbull {
		t.Fatalf("SetPresident(Pitbull) = %v, president %v; want only Pitbull", err, president())
	}
	p, err := f.s.ProposePlayer(ctx, nelly, teamGEN, "Newcomer", "newcomer#new", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetPresident(ctx, teamGEN, p.ID); !errors.Is(err, ErrEntryPending) {
		t.Errorf("SetPresident(pending) = %v, want ErrEntryPending", err)
	}
	if err := f.s.SetPresident(ctx, teamGEN, f.player("Sato")); !errors.Is(err, ErrNotOnRoster) {
		t.Errorf("SetPresident(another team's) = %v, want ErrNotOnRoster", err)
	}
	if err := f.s.SetPresident(ctx, teamGEN, 0); err != nil || president() != int64(0) {
		t.Errorf("SetPresident(0) = %v, president %v; want none", err, president())
	}
}

func TestEditPlayer(t *testing.T) {
	tests := []struct {
		name     string
		nickname string
		riotID   string
		want     error
		// Stored when accepted: nickname, Riot ID and PUUID.
		wantNickname, wantRiotID, wantPUUID string
	}{
		{name: "rename keeps the account", nickname: "Pit Bull", riotID: "PITBULL#CAT",
			wantNickname: "Pit Bull", wantRiotID: "pitbull#cat", wantPUUID: "p-pitbull"},
		{name: "new Riot ID", nickname: "Pitbull", riotID: "newcomer#new",
			wantNickname: "Pitbull", wantRiotID: "Newcomer#NEW", wantPUUID: "p-newcomer"},
		{name: "Riot ID removed", nickname: "Pitbull", riotID: "", wantNickname: "Pitbull"},
		{name: "nickname taken", nickname: "koba", riotID: "pitbull#cat", want: ErrNicknameTaken},
		{name: "Riot account of another player", nickname: "Pitbull", riotID: "bigode2#gar", want: ErrRiotIDTaken},
		{name: "invalid Riot ID", nickname: "Pitbull", riotID: "nope", want: ErrInvalidRiotID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, true)
			f.exec(`UPDATE players SET puuid = 'p-bigode2' WHERE nickname = 'Bigode'`) // ingest linked Bigode2#GAR
			id := f.player("Pitbull")
			err := f.s.EditPlayer(t.Context(), admin, id, tt.nickname, tt.riotID)
			if !errors.Is(err, tt.want) {
				t.Fatalf("EditPlayer() = %v, want %v", err, tt.want)
			}
			if err != nil {
				return
			}
			var nickname, riotID, puuid string
			if err := f.db.QueryRow(`SELECT nickname, COALESCE(riot_game_name || '#' || riot_tag_line, ''), COALESCE(puuid, '')
				FROM players WHERE id = ?`, id).Scan(&nickname, &riotID, &puuid); err != nil {
				t.Fatal(err)
			}
			if nickname != tt.wantNickname || riotID != tt.wantRiotID || puuid != tt.wantPUUID {
				t.Errorf("stored %q %q %q, want %q %q %q", nickname, riotID, puuid, tt.wantNickname, tt.wantRiotID, tt.wantPUUID)
			}
		})
	}
}

func TestRiotIDRequests(t *testing.T) {
	f := newFixture(t, true)
	ctx := t.Context()
	koba := f.player("Koba")
	first, err := f.s.RequestRiotID(ctx, nelly, teamGEN, koba, "another#br1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.s.RequestRiotID(ctx, nelly, teamGEN, koba, "newcomer # new")
	if err != nil {
		t.Fatal(err)
	}
	if second.Status != StatusPending || second.RiotID != "Newcomer#NEW" || second.Player.RiotID != nil || second.User != nil {
		t.Errorf("request = %+v, want pending Newcomer#NEW for a player with no Riot ID", second)
	}
	pending, err := f.s.PendingRiotIDs(ctx)
	if err != nil || len(pending) != 1 || pending[0].ID != second.ID || pending[0].User == nil {
		t.Fatalf("PendingRiotIDs() = %+v, %v; want only the second, with its president", pending, err)
	}
	rosters, err := f.s.Rosters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range rosters[teamGEN-1].Players {
		if p.ID == koba && (p.PendingRiotID == nil || *p.PendingRiotID != "Newcomer#NEW") {
			t.Errorf("Koba's roster row shows pending Riot ID %v", p.PendingRiotID)
		}
	}
	if err := f.s.ApproveRiotID(ctx, admin, first.ID); !errors.Is(err, ErrNotPending) {
		t.Errorf("ApproveRiotID(replaced) = %v, want ErrNotPending", err)
	}
	if err := f.s.ApproveRiotID(ctx, admin, second.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.value(`SELECT riot_game_name || '#' || riot_tag_line || ' ' || puuid FROM players WHERE id = ?`, koba); got != "Newcomer#NEW p-newcomer" {
		t.Errorf("Koba's account = %v", got)
	}

	tests := []struct {
		name   string
		player string
		team   int64
		riotID string
		want   error
	}{
		{"held by another player", "Hugo", teamGEN, "pitbull#cat", ErrRiotIDTaken},
		{"held by another player, accented in another case", "Hugo", teamGEN, "JOÃO BIGODE#GAREN", ErrRiotIDTaken},
		{"player of another team", "Sato", teamGEN, "another#br1", ErrNotOnRoster},
		{"invalid Riot ID", "Hugo", teamGEN, "hugo", ErrInvalidRiotID},
		{"not on BR", "Hugo", teamGEN, "gringo#na1", ErrNotBR},
	}
	for _, tt := range tests {
		if _, err := f.s.RequestRiotID(ctx, nelly, tt.team, f.player(tt.player), tt.riotID); !errors.Is(err, tt.want) {
			t.Errorf("%s: RequestRiotID() = %v, want %v", tt.name, err, tt.want)
		}
	}
	r, err := f.s.RequestRiotID(ctx, nelly, teamGEN, f.player("Hugo"), "another#br1")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.RejectRiotID(ctx, admin, r.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.value(`SELECT COALESCE(riot_game_name, '') FROM players WHERE nickname = 'Hugo'`); got != "" {
		t.Errorf("a rejected request set Hugo's Riot ID to %v", got)
	}
}

func TestSignings(t *testing.T) {
	during := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) // round 1's week
	tests := []struct {
		name       string
		now        time.Time
		act        func(f *fixture, nova int64) error
		want       error
		wantEntry  string // Nova's entry on GEN afterwards
		wantStatus Status // her free agent status afterwards
	}{
		{"before the competition: final at once", start, func(f *fixture, nova int64) error {
			g, err := f.s.SignFreeAgent(f.t.Context(), other, teamGEN, nova)
			if err == nil && g.Status != StatusApproved {
				f.t.Errorf("signing = %+v, want approved", g)
			}
			return err
		}, nil, "approved", StatusSigned},
		{"during the competition: pending", during, func(f *fixture, nova int64) error {
			g, err := f.s.SignFreeAgent(f.t.Context(), other, teamGEN, nova)
			if err == nil && g.Status != StatusPending {
				f.t.Errorf("signing = %+v, want pending", g)
			}
			return err
		}, nil, "", StatusApproved},
		{"approved by an admin", during, func(f *fixture, nova int64) error {
			g, err := f.s.SignFreeAgent(f.t.Context(), other, teamGEN, nova)
			if err != nil {
				return err
			}
			return f.s.ApproveSigning(f.t.Context(), admin, g.ID)
		}, nil, "approved", StatusSigned},
		{"rejected by an admin", during, func(f *fixture, nova int64) error {
			g, err := f.s.SignFreeAgent(f.t.Context(), other, teamGEN, nova)
			if err != nil {
				return err
			}
			return f.s.RejectSigning(f.t.Context(), admin, g.ID)
		}, nil, "", StatusApproved},
		{"cancelled by the president", during, func(f *fixture, nova int64) error {
			g, err := f.s.SignFreeAgent(f.t.Context(), other, teamGEN, nova)
			if err != nil {
				return err
			}
			if err := f.s.CancelSigning(f.t.Context(), other, teamJDG, g.ID); !errors.Is(err, ErrSigningNotFound) {
				f.t.Errorf("another team's CancelSigning() = %v, want ErrSigningNotFound", err)
			}
			return f.s.CancelSigning(f.t.Context(), other, teamGEN, g.ID)
		}, nil, "", StatusApproved},
		{"signed twice", during, func(f *fixture, nova int64) error {
			if _, err := f.s.SignFreeAgent(f.t.Context(), other, teamGEN, nova); err != nil {
				return err
			}
			_, err := f.s.SignFreeAgent(f.t.Context(), other, teamJDG, nova)
			return err
		}, ErrSigningPending, "", StatusApproved},
		{"already on a team", start, func(f *fixture, nova int64) error {
			if _, err := f.s.SignFreeAgent(f.t.Context(), other, teamGEN, nova); err != nil {
				return err
			}
			_, err := f.s.SignFreeAgent(f.t.Context(), other, teamJDG, nova)
			return err
		}, ErrPlayerRostered, "approved", StatusSigned},
		{"not on the board", start, func(f *fixture, _ int64) error {
			_, err := f.s.SignFreeAgent(f.t.Context(), other, teamGEN, f.freePlayer("Retired", "retired", "old"))
			return err
		}, ErrNotFreeAgent, "", StatusApproved},
		{"approved after she was signed elsewhere", during, func(f *fixture, nova int64) error {
			g, err := f.s.SignFreeAgent(f.t.Context(), other, teamGEN, nova)
			if err != nil {
				return err
			}
			f.exec(`INSERT INTO roster_entries (team_id, player_id) VALUES (?, ?)`, teamJDG, nova)
			return f.s.ApproveSigning(f.t.Context(), admin, g.ID)
		}, ErrPlayerRostered, "", StatusApproved},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, true)
			nova := f.freeAgent()
			f.now = tt.now
			if err := tt.act(f, nova); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if status, _ := f.entry(teamGEN, nova); status != tt.wantEntry {
				t.Errorf("entry on GEN = %q, want %q", status, tt.wantEntry)
			}
			if got := f.freeAgentStatus(nova); got != tt.wantStatus {
				t.Errorf("free agent status = %s, want %s", got, tt.wantStatus)
			}
		})
	}
}

func TestSigningLists(t *testing.T) {
	f := newFixture(t, true)
	ctx := t.Context()
	nova := f.freeAgent()
	f.now = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	g, err := f.s.SignFreeAgent(ctx, other, teamGEN, nova)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := f.s.PendingSignings(ctx)
	if err != nil || len(pending) != 1 || pending[0].ID != g.ID || pending[0].User == nil || pending[0].Team.ID != teamGEN {
		t.Fatalf("PendingSignings() = %+v, %v", pending, err)
	}
	mine, err := f.s.TeamSignings(ctx, teamGEN)
	if err != nil || len(mine) != 1 || mine[0].User != nil || mine[0].Player.Nickname != "Nova" {
		t.Fatalf("TeamSignings() = %+v, %v", mine, err)
	}
	if others, _ := f.s.TeamSignings(ctx, teamJDG); len(others) != 0 {
		t.Errorf("JDG sees %+v", others)
	}
}
