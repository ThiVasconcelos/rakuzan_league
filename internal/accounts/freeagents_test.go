package accounts

import (
	"errors"
	"testing"
)

func TestRegisterFreeAgent(t *testing.T) {
	tests := []struct {
		name     string
		riotOn   bool
		setup    func(f *fixture)
		nickname string
		riotID   string
		want     error
		// What is stored when accepted. A registration stores no PUUID: it
		// keeps only one the player already had.
		wantNickname, wantRiotID, wantPUUID string
	}{
		{name: "new player, Riot on", riotOn: true, nickname: " Nova ", riotID: "nova # br1",
			wantNickname: "Nova", wantRiotID: "Nova#BR1"},
		{name: "new player, Riot off", nickname: "Nova", riotID: "nova#br1",
			wantNickname: "Nova", wantRiotID: "nova#br1"},
		{name: "invalid nickname", riotOn: true, nickname: "  ", riotID: "nova#br1", want: ErrInvalidNickname},
		{name: "invalid Riot ID", riotOn: true, nickname: "Nova", riotID: "nova", want: ErrInvalidRiotID},
		{name: "Riot ID not found", riotOn: true, nickname: "Ghost", riotID: "ghost#br1", want: ErrRiotIDNotFound},
		{name: "account not on BR", riotOn: true, nickname: "Gringo", riotID: "gringo#na1", want: ErrNotBR},
		{name: "Riot fails", riotOn: true, nickname: "Nova", riotID: "nova#br1", want: ErrRiotUnavailable,
			setup: func(f *fixture) { f.riot.fail = errors.New("riot: status 500") }},
		{name: "nickname taken", riotOn: true, nickname: "koba", riotID: "nova#br1", want: ErrNicknameTaken},
		{name: "rostered player", riotOn: true, nickname: "Pit", riotID: "pitbull#cat", want: ErrPlayerRostered},
		{name: "rostered player, Riot off", nickname: "Pit", riotID: "PITBULL#CAT", want: ErrPlayerRostered},
		{name: "rostered player, accented Riot ID in another case, Riot off", nickname: "JB", riotID: "JOÃO BIGODE#GAREN",
			want: ErrPlayerRostered},
		{name: "player linked to another user", riotOn: true, nickname: "Ret", riotID: "retired#old", want: ErrRiotIDTaken,
			setup: func(f *fixture) {
				f.exec(`UPDATE players SET user_id = ? WHERE id = ?`, other, f.freePlayer("Retired", "Retired", "OLD"))
			}},
		{name: "registered by another user", riotOn: true, nickname: "Nova2", riotID: "nova#br1", want: ErrRiotIDTaken,
			setup: func(f *fixture) { register(f, other, "Nova", "nova#br1") }},
		{name: "unlinked player of an earlier season", riotOn: true, nickname: "Someone", riotID: "retired#old",
			setup:        func(f *fixture) { f.freePlayer("Retired", "retired", "old") },
			wantNickname: "Retired", wantRiotID: "retired#old"},
		{name: "unlinked player of an earlier season, linked by ingest", riotOn: true, nickname: "Someone", riotID: "retired#old",
			setup: func(f *fixture) {
				f.exec(`UPDATE players SET puuid = 'p-retired' WHERE id = ?`, f.freePlayer("Retired", "Retired", "OLD"))
			},
			wantNickname: "Retired", wantRiotID: "Retired#OLD", wantPUUID: "p-retired"},
		{name: "same Riot ID, another account", riotOn: true, nickname: "Newcomer", riotID: "newcomer#new",
			setup: func(f *fixture) {
				f.exec(`UPDATE players SET puuid = 'p-someone-else' WHERE id = ?`, f.freePlayer("Oldtimer", "Newcomer", "NEW"))
			},
			wantNickname: "Newcomer", wantRiotID: "Newcomer#NEW"},
		{name: "rejected before", riotOn: true, nickname: "Nova", riotID: "nova#br1",
			setup: func(f *fixture) {
				register(f, nelly, "Nova", "nova#br1")
				if err := f.s.RejectFreeAgent(f.t.Context(), f.player("Nova")); err != nil {
					f.t.Fatal(err)
				}
			},
			wantNickname: "Nova", wantRiotID: "Nova#BR1"},
		{name: "nickname of a rejected registration", riotOn: true, nickname: "nova", riotID: "another#br1",
			setup: func(f *fixture) {
				register(f, other, "Nova", "nova#br1")
				if err := f.s.RejectFreeAgent(f.t.Context(), f.player("Nova")); err != nil {
					f.t.Fatal(err)
				}
			},
			wantNickname: "nova", wantRiotID: "another#BR1"},
		{name: "nickname of a pending registration", riotOn: true, nickname: "Nova", riotID: "another#br1", want: ErrNicknameTaken,
			setup: func(f *fixture) { register(f, other, "Nova", "nova#br1") }},
		{name: "user already registered", riotOn: true, nickname: "Other", riotID: "another#br1", want: ErrAlreadyRegistered,
			setup: func(f *fixture) { register(f, nelly, "Nova", "nova#br1") }},
		{name: "user linked to a player", riotOn: true, nickname: "Nova", riotID: "nova#br1", want: ErrUserLinked,
			setup: func(f *fixture) { f.exec(`UPDATE players SET user_id = ? WHERE nickname = 'Koba'`, nelly) }},
		{name: "user has a pending claim", riotOn: true, nickname: "Nova", riotID: "nova#br1", want: ErrClaimPending,
			setup: func(f *fixture) { f.claim(nelly, "Koba") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, tt.riotOn)
			if tt.setup != nil {
				tt.setup(f)
			}
			calls := f.riot.calls
			fa, err := f.s.RegisterFreeAgent(t.Context(), nelly, tt.nickname, tt.riotID)
			if !errors.Is(err, tt.want) {
				t.Fatalf("RegisterFreeAgent() = %v, want %v", err, tt.want)
			}
			if err != nil {
				if errors.Is(err, ErrUserLinked) || errors.Is(err, ErrAlreadyRegistered) || errors.Is(err, ErrClaimPending) {
					if f.riot.calls != calls {
						t.Error("called Riot for a user who cannot register")
					}
				}
				return
			}
			if fa.Status != StatusPending || fa.Player.Nickname != tt.wantNickname || fa.Player.RiotID == nil ||
				*fa.Player.RiotID != tt.wantRiotID || fa.User != nil || fa.DecidedAt != nil {
				t.Errorf("registration = %+v (Riot ID %v)", fa, fa.Player.RiotID)
			}
			if puuid, _ := f.value(`SELECT COALESCE(puuid, '') FROM players WHERE id = ?`, fa.Player.ID).(string); puuid != tt.wantPUUID {
				t.Errorf("PUUID = %q, want %q", puuid, tt.wantPUUID)
			}
			if f.linkedTo(fa.Player.ID) != 0 {
				t.Error("linked the user before approval")
			}
		})
	}
}

// register registers userID as a free agent.
func register(f *fixture, userID int64, nickname, riotID string) FreeAgent {
	f.t.Helper()
	fa, err := f.s.RegisterFreeAgent(f.t.Context(), userID, nickname, riotID)
	if err != nil {
		f.t.Fatal(err)
	}
	return fa
}

func TestFreeAgentDecisions(t *testing.T) {
	tests := []struct {
		name       string
		act        func(f *fixture, playerID int64) error // on nelly's registration as Nova
		want       error
		wantStatus Status
		wantLinked int64
	}{
		{"approve", func(f *fixture, id int64) error {
			return f.s.ApproveFreeAgent(f.t.Context(), id)
		}, nil, StatusApproved, nelly},
		{"reject", func(f *fixture, id int64) error {
			return f.s.RejectFreeAgent(f.t.Context(), id)
		}, nil, StatusRejected, 0},
		{"approve twice", func(f *fixture, id int64) error {
			if err := f.s.ApproveFreeAgent(f.t.Context(), id); err != nil {
				return err
			}
			return f.s.ApproveFreeAgent(f.t.Context(), id)
		}, ErrNotPending, StatusApproved, nelly},
		{"not a free agent", func(f *fixture, id int64) error {
			return f.s.ApproveFreeAgent(f.t.Context(), f.player("Koba"))
		}, ErrFreeAgentNotFound, StatusPending, 0},
		{"user linked meanwhile", func(f *fixture, id int64) error {
			f.exec(`UPDATE players SET user_id = ? WHERE nickname = 'Koba'`, nelly)
			return f.s.ApproveFreeAgent(f.t.Context(), id)
		}, ErrUserLinked, StatusPending, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, true)
			fa := register(f, nelly, "Nova", "nova#br1")
			if err := tt.act(f, fa.Player.ID); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if got := f.value(`SELECT status FROM free_agents WHERE player_id = ?`, fa.Player.ID); got != string(tt.wantStatus) {
				t.Errorf("status = %v, want %s", got, tt.wantStatus)
			}
			if got := f.linkedTo(fa.Player.ID); got != tt.wantLinked {
				t.Errorf("linked to %d, want %d", got, tt.wantLinked)
			}
		})
	}
}

func TestFreeAgentLists(t *testing.T) {
	f := newFixture(t, true)
	nova := register(f, nelly, "Nova", "nova#br1")
	another := register(f, other, "Another", "another#br1")

	pending, err := f.s.PendingFreeAgents(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 || pending[0].Player.ID != nova.Player.ID || pending[0].User == nil || pending[0].User.ID != nelly {
		t.Fatalf("pending = %+v", pending)
	}
	if board, err := f.s.FreeAgents(t.Context()); err != nil || len(board) != 0 {
		t.Fatalf("board before approval = %+v, %v; want empty", board, err)
	}

	if err := f.s.ApproveFreeAgent(t.Context(), another.Player.ID); err != nil {
		t.Fatal(err)
	}
	board, err := f.s.FreeAgents(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(board) != 1 || board[0].Player.Nickname != "Another" || board[0].User != nil ||
		board[0].DecidedAt == nil || *board[0].DecidedAt != instant(start) {
		t.Errorf("board = %+v", board)
	}
	if pending, _ := f.s.PendingFreeAgents(t.Context()); len(pending) != 1 || pending[0].Player.ID != nova.Player.ID {
		t.Errorf("pending after approval = %+v", pending)
	}

	f.exec(`DELETE FROM seasons`)
	if board, err := f.s.FreeAgents(t.Context()); err != nil || board == nil || len(board) != 0 {
		t.Errorf("board without a season = %#v, %v; want empty", board, err)
	}
	if pending, err := f.s.PendingFreeAgents(t.Context()); err != nil || pending == nil || len(pending) != 0 {
		t.Errorf("pending without a season = %#v, %v; want empty", pending, err)
	}
}

// A rejected registration holds nothing another player needs: not the Riot
// account, so the real owner's player can take it, nor the nickname.
func TestRejectedFreeAgentReleases(t *testing.T) {
	f := newFixture(t, true)
	koba := f.player("Koba") // rostered, no Riot ID on file
	fa := register(f, nelly, "Koba2", "nova#br1")
	if err := f.s.RejectFreeAgent(t.Context(), fa.Player.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.value(`SELECT COALESCE(riot_game_name, riot_tag_line, puuid) FROM players WHERE id = ?`, fa.Player.ID); got != nil {
		t.Errorf("rejected player keeps Riot account %v", got)
	}
	if taken := f.value(`SELECT EXISTS (SELECT 1 FROM players p WHERE p.id <> ?1 AND `+sameRiotAccount+`)`,
		koba, "p-nova", "Nova", "BR1"); taken != int64(0) {
		t.Error("the Riot account is still taken")
	}
	f.exec(`UPDATE players SET riot_game_name = 'Nova', riot_tag_line = 'BR1', puuid = 'p-nova' WHERE id = ?`, koba)
	if r, err := f.s.MyRequests(t.Context(), nelly); err != nil || r.FreeAgent == nil || r.FreeAgent.Status != StatusRejected {
		t.Errorf("nelly's registration = %+v, %v; want rejected", r.FreeAgent, err)
	}

	// The same registration again: Nova's account is Koba's now.
	if _, err := f.s.RegisterFreeAgent(t.Context(), nelly, "Koba2", "nova#br1"); !errors.Is(err, ErrPlayerRostered) {
		t.Errorf("registration with Koba's account = %v, want ErrPlayerRostered", err)
	}
	again := register(f, nelly, "Koba2", "another#br1")
	if again.Player.ID != fa.Player.ID || again.Status != StatusPending {
		t.Errorf("registration under the released nickname = %+v, want player %d pending", again, fa.Player.ID)
	}

	// A player with a roster behind it keeps its account.
	f.exec(`INSERT INTO seasons (slug, name, timezone) VALUES ('2027-28', '2027/28', 'America/Sao_Paulo')`)
	pitbull := register(f, other, "Pit", "pitbull#cat")
	if err := f.s.RejectFreeAgent(t.Context(), pitbull.Player.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.value(`SELECT puuid FROM players WHERE id = ?`, pitbull.Player.ID); got != "p-pitbull" {
		t.Errorf("Pitbull's PUUID = %v, want p-pitbull", got)
	}
}
