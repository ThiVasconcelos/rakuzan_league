package accounts

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// freeAgent registers user as the free agent Nova and, when approve, puts
// them on the board, which links the user; it returns Nova's id.
func freeAgent(f *fixture, user int64, approve bool) int64 {
	f.t.Helper()
	fa, err := f.s.RegisterFreeAgent(f.t.Context(), user, "Nova", "nova#br1")
	if err != nil {
		f.t.Fatal(err)
	}
	if approve {
		if err := f.s.ApproveFreeAgent(f.t.Context(), fa.Player.ID); err != nil {
			f.t.Fatal(err)
		}
	}
	return fa.Player.ID
}

func TestCreateClaim(t *testing.T) {
	tests := []struct {
		name      string
		setup     func(f *fixture) (userID, playerID int64)
		want      error
		freeAgent bool // the player is on the board: the claim has no team
	}{
		{"rostered player", func(f *fixture) (int64, int64) { return nelly, f.player("Koba") }, nil, false},
		{"free agent on the board, unlinked", func(f *fixture) (int64, int64) {
			nova := freeAgent(f, other, true)
			f.exec(`UPDATE players SET user_id = NULL WHERE id = ?`, nova)
			return nelly, nova
		}, nil, true},
		{"free agent on the board, linked", func(f *fixture) (int64, int64) {
			return nelly, freeAgent(f, other, true)
		}, ErrPlayerLinked, true},
		{"free agent waiting for an admin", func(f *fixture) (int64, int64) {
			return nelly, freeAgent(f, other, false)
		}, ErrNotClaimable, true},
		{"unknown player", func(f *fixture) (int64, int64) { return nelly, 9999 }, ErrPlayerNotFound, false},
		{"player on no team", func(f *fixture) (int64, int64) {
			return nelly, f.freePlayer("Loner", "loner", "BR1")
		}, ErrNotClaimable, false},
		{"pending roster entry", func(f *fixture) (int64, int64) {
			f.exec(`UPDATE roster_entries SET status = 'pending' WHERE player_id = ?`, f.player("Koba"))
			return nelly, f.player("Koba")
		}, ErrNotClaimable, false},
		{"player linked to another user", func(f *fixture) (int64, int64) {
			f.exec(`UPDATE players SET user_id = ? WHERE nickname = 'Koba'`, other)
			return nelly, f.player("Koba")
		}, ErrPlayerLinked, false},
		{"user linked to a player", func(f *fixture) (int64, int64) {
			f.exec(`UPDATE players SET user_id = ? WHERE nickname = 'Hugo'`, nelly)
			return nelly, f.player("Koba")
		}, ErrUserLinked, false},
		{"user has a pending claim", func(f *fixture) (int64, int64) {
			f.claim(nelly, "Hugo")
			return nelly, f.player("Koba")
		}, ErrClaimPending, false},
		{"user has a pending free agent registration", func(f *fixture) (int64, int64) {
			if _, err := f.s.RegisterFreeAgent(f.t.Context(), nelly, "Nova", "nova#br1"); err != nil {
				f.t.Fatal(err)
			}
			return nelly, f.player("Koba")
		}, ErrAlreadyRegistered, false},
		{"another user's pending claim on the player", func(f *fixture) (int64, int64) {
			f.claim(other, "Koba")
			return nelly, f.player("Koba")
		}, nil, false},
		{"claim rejected before", func(f *fixture) (int64, int64) {
			c := f.claim(nelly, "Koba")
			if err := f.s.RejectClaim(f.t.Context(), admin, c.ID); err != nil {
				f.t.Fatal(err)
			}
			return nelly, f.player("Koba")
		}, nil, false},
		{"no season", func(f *fixture) (int64, int64) {
			f.exec(`DELETE FROM seasons`)
			return nelly, f.player("Koba")
		}, ErrNotClaimable, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, true)
			userID, playerID := tt.setup(f)
			c, err := f.s.CreateClaim(t.Context(), userID, playerID, "")
			if !errors.Is(err, tt.want) {
				t.Fatalf("CreateClaim() = %v, want %v", err, tt.want)
			}
			if err != nil {
				return
			}
			teamOK := c.Team == nil
			if !tt.freeAgent {
				teamOK = c.Team != nil && c.Team.Tag == "GEN"
			}
			if c.Status != StatusPending || c.Player.ID != playerID || !teamOK ||
				c.Method != nil || c.Icon != nil || c.DecidedAt != nil || c.User != nil || c.CreatedAt != instant(start) {
				t.Errorf("claim = %+v", c)
			}
			if f.linkedTo(playerID) != 0 {
				t.Error("a claim linked the player before approval")
			}
		})
	}
}

func TestClaimIconCheckAvailability(t *testing.T) {
	tests := []struct {
		name     string
		riotOn   bool
		nickname string
		want     bool
	}{
		{"Riot on, Riot account linked", true, "Pitbull", true},
		{"Riot on, no Riot account", true, "Koba", false},
		{"Riot off", false, "Pitbull", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, tt.riotOn)
			if c := f.claim(nelly, tt.nickname); c.IconCheck != tt.want {
				t.Errorf("IconCheck = %v, want %v", c.IconCheck, tt.want)
			}
		})
	}
}

func TestIconCheck(t *testing.T) {
	tests := []struct {
		name string
		// act runs the steps after nelly claims Pitbull and returns the error
		// of the last one.
		act        func(f *fixture, claimID int64) error
		want       error
		wantStatus Status
	}{
		{"matching icon links the player", func(f *fixture, id int64) error {
			ch := challenge(f, id)
			f.riot.setIcon("p-pitbull", ch.IconID)
			_, err := f.s.VerifyClaim(f.t.Context(), nelly, id)
			return err
		}, nil, StatusApproved},
		{"icon not changed", func(f *fixture, id int64) error {
			challenge(f, id)
			_, err := f.s.VerifyClaim(f.t.Context(), nelly, id)
			return err
		}, ErrIconMismatch, StatusPending},
		{"verify without a challenge", func(f *fixture, id int64) error {
			_, err := f.s.VerifyClaim(f.t.Context(), nelly, id)
			return err
		}, ErrNoChallenge, StatusPending},
		{"challenge expired", func(f *fixture, id int64) error {
			ch := challenge(f, id)
			f.riot.setIcon("p-pitbull", ch.IconID)
			f.now = f.now.Add(challengeTTL)
			_, err := f.s.VerifyClaim(f.t.Context(), nelly, id)
			return err
		}, ErrChallengeExpired, StatusPending},
		{"a new challenge replaces the old one", func(f *fixture, id int64) error {
			first := challenge(f, id)
			f.now = f.now.Add(challengeTTL)
			second := challenge(f, id)
			if second.ExpiresAt == first.ExpiresAt {
				f.t.Errorf("second challenge expires at %s too", second.ExpiresAt)
			}
			f.riot.setIcon("p-pitbull", second.IconID)
			_, err := f.s.VerifyClaim(f.t.Context(), nelly, id)
			return err
		}, nil, StatusApproved},
		{"another user's claim", func(f *fixture, id int64) error {
			_, err := f.s.IconChallenge(f.t.Context(), other, id)
			return err
		}, ErrClaimNotFound, StatusPending},
		{"cancelled claim", func(f *fixture, id int64) error {
			if err := f.s.CancelClaim(f.t.Context(), nelly, id); err != nil {
				return err
			}
			_, err := f.s.IconChallenge(f.t.Context(), nelly, id)
			return err
		}, ErrNotPending, StatusCancelled},
		{"Riot fails", func(f *fixture, id int64) error {
			f.riot.fail = errors.New("riot: status 503")
			_, err := f.s.IconChallenge(f.t.Context(), nelly, id)
			return err
		}, ErrRiotUnavailable, StatusPending},
		{"player without a Riot account", func(f *fixture, id int64) error {
			f.exec(`UPDATE players SET puuid = NULL WHERE nickname = 'Pitbull'`)
			_, err := f.s.IconChallenge(f.t.Context(), nelly, id)
			return err
		}, ErrNoRiotAccount, StatusPending},
		{"too many checks", func(f *fixture, id int64) error {
			for range riotChecks {
				challenge(f, id)
			}
			_, err := f.s.VerifyClaim(f.t.Context(), nelly, id)
			return err
		}, ErrSlowDown, StatusPending},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, true)
			c := f.claim(nelly, "Pitbull")
			if err := tt.act(f, c.ID); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if got := f.claimStatus(c.ID); got != tt.wantStatus {
				t.Errorf("status = %s, want %s", got, tt.wantStatus)
			}
			wantLinked := map[bool]int64{true: nelly}[tt.wantStatus == StatusApproved]
			if got := f.linkedTo(f.player("Pitbull")); got != wantLinked {
				t.Errorf("Pitbull linked to %d, want %d", got, wantLinked)
			}
			if tt.wantStatus == StatusApproved {
				if m := f.value(`SELECT method FROM player_claims WHERE id = ?`, c.ID); m != MethodIcon {
					t.Errorf("method = %v, want icon", m)
				}
				if by := f.value(`SELECT decided_by FROM player_claims WHERE id = ?`, c.ID); by != nil {
					t.Errorf("decided_by = %v, want NULL", by)
				}
			}
		})
	}
}

// challenge requests an icon challenge and checks it.
func challenge(f *fixture, claimID int64) Challenge {
	f.t.Helper()
	ch, err := f.s.IconChallenge(f.t.Context(), nelly, claimID)
	if err != nil {
		f.t.Fatal(err)
	}
	if ch.IconID < 0 || ch.IconID >= starterIcons || ch.ExpiresAt != instant(f.now.Add(challengeTTL)) {
		f.t.Fatalf("challenge = %+v", ch)
	}
	return ch
}

func TestIconCheckWithoutRiot(t *testing.T) {
	f := newFixture(t, false)
	c := f.claim(nelly, "Pitbull")
	if _, err := f.s.IconChallenge(t.Context(), nelly, c.ID); !errors.Is(err, ErrRiotUnavailable) {
		t.Errorf("IconChallenge() = %v, want ErrRiotUnavailable", err)
	}
	if _, err := f.s.VerifyClaim(t.Context(), nelly, c.ID); !errors.Is(err, ErrRiotUnavailable) {
		t.Errorf("VerifyClaim() = %v, want ErrRiotUnavailable", err)
	}
	// The claim waits for an admin.
	if err := f.s.ApproveClaim(t.Context(), admin, c.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.linkedTo(f.player("Pitbull")); got != nelly {
		t.Errorf("Pitbull linked to %d, want %d", got, nelly)
	}
}

func TestPickIcon(t *testing.T) {
	every := make([]int, starterIcons)
	for i := range every {
		every[i] = i
	}
	tests := []struct {
		taken []int
		want  int // how many icons it draws; 0: none
	}{
		{nil, starterIcons},
		{[]int{0}, starterIcons - 1},
		{[]int{5, 7, 5}, starterIcons - 2},
		{[]int{starterIcons - 1}, starterIcons - 1},
		{[]int{starterIcons, 4012, -1}, starterIcons},
		{every[1:], 1},
		{every, 0},
	}
	for _, tt := range tests {
		seen := map[int]bool{}
		for range 2000 {
			icon, ok := pickIcon(tt.taken)
			if !ok {
				break
			}
			if icon < 0 || icon >= starterIcons || slices.Contains(tt.taken, icon) {
				t.Fatalf("pickIcon(%v) = %d", tt.taken, icon)
			}
			seen[icon] = true
		}
		if len(seen) != tt.want {
			t.Errorf("pickIcon(%v) drew %d icons, want %d", tt.taken, len(seen), tt.want)
		}
	}
}

// Rival claimants on one player never hold the same live icon: whoever
// verified first would take the player.
func TestRivalChallengesDiffer(t *testing.T) {
	f := newFixture(t, true)
	f.riot.setIcon("p-pitbull", 3)
	// Every starter icon but the current one goes to a rival, nelly last.
	claims := map[int64]int64{} // user → claim
	for user := admin + 1; user < admin+starterIcons; user++ {
		f.exec(`INSERT INTO users (id, discord_id, name, created_at, last_login_at) VALUES (?, ?, ?, ?, ?)`,
			user, fmt.Sprint(80351110224678900+user), fmt.Sprint("Rival ", user), instant(start), instant(start))
		claims[user] = f.claim(user, "Pitbull").ID
	}
	held := map[int]int64{} // icon → user
	for user, claimID := range claims {
		ch, err := f.s.IconChallenge(t.Context(), user, claimID)
		if err != nil {
			t.Fatalf("user %d: %v", user, err)
		}
		if rival, ok := held[ch.IconID]; ok || ch.IconID == 3 {
			t.Fatalf("user %d drew icon %d, held by %d", user, ch.IconID, rival)
		}
		held[ch.IconID] = user
	}
	mine := f.claim(nelly, "Pitbull").ID
	if _, err := f.s.IconChallenge(t.Context(), nelly, mine); !errors.Is(err, ErrSlowDown) {
		t.Fatalf("challenge with every icon held = %v, want ErrSlowDown", err)
	}
	// An expired challenge frees its icon.
	f.now = f.now.Add(challengeTTL)
	if _, err := f.s.IconChallenge(t.Context(), nelly, mine); err != nil {
		t.Errorf("challenge after the others expired = %v", err)
	}
}

func TestClaimDecisions(t *testing.T) {
	tests := []struct {
		name       string
		act        func(f *fixture, claimID int64) error // on nelly's claim on Koba
		want       error
		wantStatus Status
		wantLinked int64
	}{
		{"admin approves", func(f *fixture, id int64) error {
			return f.s.ApproveClaim(f.t.Context(), admin, id)
		}, nil, StatusApproved, nelly},
		{"admin rejects", func(f *fixture, id int64) error {
			return f.s.RejectClaim(f.t.Context(), admin, id)
		}, nil, StatusRejected, 0},
		{"user cancels", func(f *fixture, id int64) error {
			return f.s.CancelClaim(f.t.Context(), nelly, id)
		}, nil, StatusCancelled, 0},
		{"another user cancels", func(f *fixture, id int64) error {
			return f.s.CancelClaim(f.t.Context(), other, id)
		}, ErrClaimNotFound, StatusPending, 0},
		{"approve twice", func(f *fixture, id int64) error {
			if err := f.s.ApproveClaim(f.t.Context(), admin, id); err != nil {
				return err
			}
			return f.s.ApproveClaim(f.t.Context(), admin, id)
		}, ErrNotPending, StatusApproved, nelly},
		{"reject after cancel", func(f *fixture, id int64) error {
			if err := f.s.CancelClaim(f.t.Context(), nelly, id); err != nil {
				return err
			}
			return f.s.RejectClaim(f.t.Context(), admin, id)
		}, ErrNotPending, StatusCancelled, 0},
		{"unknown claim", func(f *fixture, id int64) error {
			return f.s.ApproveClaim(f.t.Context(), admin, id+100)
		}, ErrClaimNotFound, StatusPending, 0},
		{"player linked meanwhile", func(f *fixture, id int64) error {
			f.exec(`UPDATE players SET user_id = ? WHERE nickname = 'Koba'`, other)
			return f.s.ApproveClaim(f.t.Context(), admin, id)
		}, ErrPlayerLinked, StatusPending, other},
		{"user linked meanwhile", func(f *fixture, id int64) error {
			f.exec(`UPDATE players SET user_id = ? WHERE nickname = 'Hugo'`, nelly)
			return f.s.ApproveClaim(f.t.Context(), admin, id)
		}, ErrUserLinked, StatusPending, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, true)
			c := f.claim(nelly, "Koba")
			if err := tt.act(f, c.ID); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if got := f.claimStatus(c.ID); got != tt.wantStatus {
				t.Errorf("status = %s, want %s", got, tt.wantStatus)
			}
			if got := f.linkedTo(f.player("Koba")); got != tt.wantLinked {
				t.Errorf("Koba linked to %d, want %d", got, tt.wantLinked)
			}
		})
	}
}

func TestApprovalRejectsRivalClaims(t *testing.T) {
	f := newFixture(t, true)
	mine, rival := f.claim(nelly, "Koba"), f.claim(other, "Koba")
	pending, err := f.s.PendingClaims(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 || pending[0].ID != mine.ID || pending[0].User == nil || pending[0].User.Name != "Nelly" {
		t.Fatalf("pending claims = %+v", pending)
	}
	if err := f.s.ApproveClaim(t.Context(), admin, mine.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.claimStatus(rival.ID); got != StatusRejected {
		t.Errorf("rival claim = %s, want rejected", got)
	}
	if by := f.value(`SELECT decided_by FROM player_claims WHERE id = ?`, mine.ID); by != admin {
		t.Errorf("decided_by = %v, want %d", by, admin)
	}
	if pending, _ := f.s.PendingClaims(t.Context()); len(pending) != 0 {
		t.Errorf("pending claims after approval = %+v", pending)
	}
	p, err := f.s.LinkedPlayer(t.Context(), nelly)
	if err != nil || p == nil || p.Nickname != "Koba" {
		t.Errorf("LinkedPlayer() = %+v, %v; want Koba", p, err)
	}
	if p, err := f.s.LinkedPlayer(t.Context(), other); p != nil || err != nil {
		t.Errorf("LinkedPlayer(other) = %+v, %v; want nil", p, err)
	}
}

// linked links user to the player with nickname through an admin-approved
// claim and returns the player's id.
func linked(f *fixture, user int64, nickname string) int64 {
	f.t.Helper()
	if err := f.s.ApproveClaim(f.t.Context(), admin, f.claim(user, nickname).ID); err != nil {
		f.t.Fatal(err)
	}
	return f.player(nickname)
}

func TestUnlink(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *fixture) int64 // the player to unlink
		want  error
		// check runs once nelly, linked to the player, was unlinked.
		check func(f *fixture, playerID int64)
	}{
		{"claims another player afterwards", func(f *fixture) int64 { return linked(f, nelly, "Koba") }, nil,
			func(f *fixture, koba int64) {
				if hugo := linked(f, nelly, "Hugo"); f.linkedTo(hugo) != nelly {
					f.t.Error("nelly not linked to Hugo")
				}
				// Koba is free for anyone to claim.
				if _, err := f.s.CreateClaim(f.t.Context(), other, koba, ""); err != nil {
					f.t.Errorf("other's claim on Koba = %v", err)
				}
			}},
		{"claims the same player back", func(f *fixture) int64 { return linked(f, nelly, "Koba") }, nil,
			func(f *fixture, koba int64) {
				linked(f, nelly, "Koba")
				if f.linkedTo(koba) != nelly {
					f.t.Error("nelly not linked to Koba again")
				}
				// Both approved claims stay in the user's requests.
				r, err := f.s.MyRequests(f.t.Context(), nelly)
				if err != nil || len(r.Claims) != 2 || r.Claims[0].Status != StatusApproved || r.Claims[1].Status != StatusApproved {
					f.t.Errorf("MyRequests() = %+v, %v; want two approved claims", r.Claims, err)
				}
			}},
		{"president's player", func(f *fixture) int64 {
			koba := linked(f, nelly, "Koba")
			if err := f.s.SetPresident(f.t.Context(), gen(f), koba); err != nil {
				f.t.Fatal(err)
			}
			if team, err := league.PresidentTeam(f.t.Context(), f.db, nelly); err != nil || team != gen(f) {
				f.t.Fatalf("PresidentTeam() = %d, %v before the unlink", team, err)
			}
			return koba
		}, nil, func(f *fixture, koba int64) {
			// The role is the player's: nelly loses the panel, Koba's next user presides.
			if v := f.value(`SELECT is_president FROM roster_entries WHERE player_id = ?`, koba); v != int64(1) {
				f.t.Errorf("Koba's is_president = %v, want 1", v)
			}
			if _, err := league.PresidentTeam(f.t.Context(), f.db, nelly); !errors.Is(err, league.ErrNotPresident) {
				f.t.Errorf("PresidentTeam(nelly) = %v, want ErrNotPresident", err)
			}
			linked(f, other, "Koba")
			if team, err := league.PresidentTeam(f.t.Context(), f.db, other); err != nil || team != gen(f) {
				f.t.Errorf("PresidentTeam(other) = %d, %v; want GEN", team, err)
			}
		}},
		{"free agent's own registration", func(f *fixture) int64 { return freeAgent(f, nelly, true) }, nil,
			func(f *fixture, nova int64) {
				if st := f.value(`SELECT status FROM free_agents WHERE player_id = ?`, nova); st != string(StatusApproved) {
					f.t.Errorf("registration = %v, want still approved", st)
				}
				season, err := league.CurrentSeasonID(f.t.Context(), f.db)
				if err != nil {
					f.t.Fatal(err)
				}
				players, err := league.LoadSeasonPlayers(f.t.Context(), f.db, season)
				if err != nil {
					f.t.Fatal(err)
				}
				i := slices.IndexFunc(players, func(p league.SeasonPlayer) bool { return p.ID == nova })
				if i < 0 || players[i].Team != nil || players[i].Linked {
					f.t.Errorf("Nova on the board = %d, want there, unlinked", i)
				}
				// The same Riot account is Nova's: nelly claims it back.
				if _, err := f.s.RegisterFreeAgent(f.t.Context(), nelly, "Nova", "nova#br1"); !errors.Is(err, ErrRiotIDTaken) {
					f.t.Errorf("registering Nova again = %v, want ErrRiotIDTaken", err)
				}
				linked(f, nelly, "Nova")
				if f.linkedTo(nova) != nelly {
					f.t.Error("nelly did not claim Nova back")
				}
			}},
		{"free agent registers another account", func(f *fixture) int64 { return freeAgent(f, nelly, true) }, nil,
			func(f *fixture, nova int64) {
				fa, err := f.s.RegisterFreeAgent(f.t.Context(), nelly, "Newcomer", "newcomer#new")
				if err != nil || fa.Status != StatusPending {
					f.t.Fatalf("RegisterFreeAgent() = %+v, %v", fa, err)
				}
				if r, err := f.s.MyRequests(f.t.Context(), nelly); err != nil || r.FreeAgent == nil || r.FreeAgent.Player.Nickname != "Newcomer" {
					f.t.Errorf("MyRequests() free agent = %+v, %v; want Newcomer", r.FreeAgent, err)
				}
			}},
		{"removed from the roster", func(f *fixture) int64 {
			// Remove drops the roster entry, not the link: Unlink still reaches it.
			koba := linked(f, nelly, "Koba")
			if err := f.s.RemovePlayer(f.t.Context(), gen(f), koba); err != nil {
				f.t.Fatal(err)
			}
			if f.linkedTo(koba) != nelly {
				f.t.Fatal("Remove unlinked Koba")
			}
			return koba
		}, nil, func(f *fixture, _ int64) {
			if hugo := linked(f, nelly, "Hugo"); f.linkedTo(hugo) != nelly {
				f.t.Error("nelly not linked to Hugo")
			}
		}},
		{"unknown player", func(f *fixture) int64 { return 9999 }, ErrPlayerNotFound, nil},
		{"player linked to no one", func(f *fixture) int64 { return f.player("Koba") }, ErrNotLinked, nil},
		{"unlinked twice", func(f *fixture) int64 {
			koba := linked(f, nelly, "Koba")
			if _, _, err := f.s.Unlink(f.t.Context(), koba); err != nil {
				f.t.Fatal(err)
			}
			return koba
		}, ErrNotLinked, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, true)
			playerID := tt.setup(f)
			user, player, err := f.s.Unlink(t.Context(), playerID)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Unlink() = %v, want %v", err, tt.want)
			}
			if err != nil {
				return
			}
			if user.ID != nelly || user.Name != "Nelly" || player.ID != playerID || player.Nickname == "" {
				t.Errorf("Unlink() = %+v, %+v; want nelly and the player", user, player)
			}
			if f.linkedTo(playerID) != 0 {
				t.Error("the player is still linked")
			}
			if p, err := f.s.LinkedPlayer(t.Context(), nelly); p != nil || err != nil {
				t.Errorf("LinkedPlayer() = %+v, %v; want nil", p, err)
			}
			tt.check(f, playerID)
		})
	}
}

// gen returns GEN's team id.
func gen(f *fixture) int64 {
	f.t.Helper()
	return f.value(`SELECT id FROM teams WHERE tag = 'GEN'`).(int64)
}

// A claim on a rostered player with no Riot account carries the Riot ID the
// player gives: a request pending the admin, written on the player when the
// claim is approved; ignored for a player who has one.
func TestClaimWithRiotID(t *testing.T) {
	f := newFixture(t, true)
	koba := f.player("Koba")
	f.exec(`UPDATE players SET riot_game_name = NULL, riot_tag_line = NULL, puuid = NULL WHERE id = ?`, koba)
	if _, err := f.s.CreateClaim(t.Context(), nelly, koba, "koba"); !errors.Is(err, ErrInvalidRiotID) {
		t.Fatalf("bad Riot ID: %v", err)
	}
	if _, err := f.s.CreateClaim(t.Context(), nelly, koba, "pitbull#cat"); !errors.Is(err, ErrRiotIDTaken) {
		t.Fatalf("another player's account: %v", err)
	}
	c, err := f.s.CreateClaim(t.Context(), nelly, koba, "newcomer # new")
	// The icon check can run on the requested account; a pass proves, never links.
	if err != nil || c.RequestedRiotID == nil || *c.RequestedRiotID != "Newcomer#NEW" || c.Player.RiotID != nil || !c.IconCheck || c.IconLinks {
		t.Fatalf("claim = %+v, %v", c, err)
	}
	if n := f.value(`SELECT COUNT(*) FROM riot_id_requests WHERE player_id = ? AND user_id = ? AND status = 'pending'`, koba, nelly); n != int64(1) {
		t.Errorf("%d pending requests, want 1", n)
	}
	if err := f.s.ApproveClaim(t.Context(), admin, c.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.value(`SELECT riot_game_name || '#' || riot_tag_line || '/' || COALESCE(puuid, '') || '/' || user_id FROM players WHERE id = ?`, koba); got != "Newcomer#NEW/p-newcomer/"+fmt.Sprint(nelly) {
		t.Errorf("after approval: %v", got)
	}
	if n := f.value(`SELECT COUNT(*) FROM riot_id_requests WHERE player_id = ? AND status = 'approved'`, koba); n != int64(1) {
		t.Errorf("%d approved requests, want 1", n)
	}
	// A player with an account: the Riot ID given is ignored.
	hugo := f.player("Hugo")
	f.exec(`UPDATE players SET riot_game_name = 'Hugo', riot_tag_line = 'BR1' WHERE id = ?`, hugo)
	if c, err := f.s.CreateClaim(t.Context(), other, hugo, "other#tag"); err != nil || c.RequestedRiotID != nil {
		t.Errorf("with an account: %+v, %v", c, err)
	}
}

// An admin links a user to a player with no claim: the user's own pending
// claim on the player is approved, rivals and the user's other claims
// rejected; a linked player or user, an unknown user and a player off the
// season's list are refused.
func TestLink(t *testing.T) {
	f := newFixture(t, true)
	koba, hugo := f.player("Koba"), f.player("Hugo")
	rival, err := f.s.CreateClaim(t.Context(), other, koba, "")
	if err != nil {
		t.Fatal(err)
	}
	own, err := f.s.CreateClaim(t.Context(), nelly, koba, "")
	if err != nil {
		t.Fatal(err)
	}
	u, p, err := f.s.Link(t.Context(), admin, nelly, koba)
	if err != nil || u.Name != "Nelly" || p.Nickname != "Koba" || f.linkedTo(koba) != nelly {
		t.Fatalf("Link() = %+v, %+v, %v", u, p, err)
	}
	if got := f.value(`SELECT status || '/' || method FROM player_claims WHERE id = ?`, own.ID); got != "approved/admin" {
		t.Errorf("own claim = %v", got)
	}
	if got := f.value(`SELECT status FROM player_claims WHERE id = ?`, rival.ID); got != "rejected" {
		t.Errorf("rival claim = %v", got)
	}
	for _, tt := range []struct {
		name           string
		userID, player int64
		want           error
	}{
		{"player linked", other, koba, ErrPlayerLinked},
		{"user linked", nelly, hugo, ErrUserLinked},
		{"unknown user", 99, hugo, ErrUserNotFound},
		{"unknown player", other, 9999, ErrPlayerNotFound},
	} {
		if _, _, err := f.s.Link(t.Context(), admin, tt.userID, tt.player); !errors.Is(err, tt.want) {
			t.Errorf("%s: Link() = %v, want %v", tt.name, err, tt.want)
		}
	}
	retired := f.freePlayer("Retired", "retired", "old")
	if _, _, err := f.s.Link(t.Context(), admin, other, retired); !errors.Is(err, ErrNotClaimable) {
		t.Errorf("off the season: Link() = %v, want %v", err, ErrNotClaimable)
	}
}

// The icon check links at once only a rostered player whose Riot account
// the league registered; a free agent's claim, or a claim bringing the Riot
// ID, is proven by it and still waits for the admin (the user, 2026-12-06).
func TestIconCheckProvesWithoutLinking(t *testing.T) {
	f := newFixture(t, true)
	// A free agent on the board, with a Riot account: proof only.
	nova := f.freePlayer("Nova", "Nova", "BR1")
	f.exec(`UPDATE players SET puuid = 'p-nova' WHERE id = ?`, nova)
	f.exec(`INSERT INTO free_agents (season_id, player_id, status, created_at) VALUES (1, ?, 'approved', '2026-01-01T00:00:00Z')`, nova)
	f.riot.setIcon("p-nova", 1) // the account's current icon
	f.riot.setIcon("p-newcomer", 1)
	c, err := f.s.CreateClaim(t.Context(), nelly, nova, "")
	if err != nil || !c.IconCheck || c.IconLinks || c.Proven {
		t.Fatalf("claim on a free agent = %+v, %v", c, err)
	}
	ch := challenge(f, c.ID)
	f.riot.setIcon("p-nova", ch.IconID)
	c, err = f.s.VerifyClaim(t.Context(), nelly, c.ID)
	if err != nil || c.Status != StatusPending || !c.Proven || f.linkedTo(nova) != 0 {
		t.Fatalf("after the icon: %+v, %v (linked to %d)", c, err, f.linkedTo(nova))
	}
	if err := f.s.ApproveClaim(t.Context(), admin, c.ID); err != nil || f.linkedTo(nova) != nelly {
		t.Fatalf("admin approval: %v, linked to %d", err, f.linkedTo(nova))
	}

	// A rostered player without a Riot ID, the claimant bringing theirs:
	// the check reads the requested account; a pass proves, the admin links.
	koba := f.player("Koba")
	f.exec(`UPDATE players SET riot_game_name = NULL, riot_tag_line = NULL, puuid = NULL WHERE id = ?`, koba)
	c, err = f.s.CreateClaim(t.Context(), other, koba, "newcomer#new")
	if err != nil || !c.IconCheck || c.IconLinks {
		t.Fatalf("claim with a Riot ID = %+v, %v", c, err)
	}
	ch, err = f.s.IconChallenge(t.Context(), other, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.riot.setIcon("p-newcomer", ch.IconID)
	if c, err = f.s.VerifyClaim(t.Context(), other, c.ID); err != nil || c.Status != StatusPending || !c.Proven {
		t.Fatalf("after the icon (requested account): %+v, %v", c, err)
	}
	if err := f.s.ApproveClaim(t.Context(), admin, c.ID); err != nil || f.linkedTo(koba) != other {
		t.Fatalf("admin approval: %v, linked to %d", err, f.linkedTo(koba))
	}
	if got := f.value(`SELECT riot_game_name || '#' || riot_tag_line FROM players WHERE id = ?`, koba); got != "Newcomer#NEW" {
		t.Errorf("Koba's Riot ID after approval = %v", got)
	}
}

// A free agent registration proves its account with the icon check and
// still waits for the admin.
func TestFreeAgentIconCheck(t *testing.T) {
	f := newFixture(t, true)
	if _, err := f.s.FreeAgentIconChallenge(t.Context(), nelly); !errors.Is(err, ErrNotPending) {
		t.Fatalf("without a registration: %v, want ErrNotPending", err)
	}
	f.riot.setIcon("p-nova", 1) // the account's current icon
	fa, err := f.s.RegisterFreeAgent(t.Context(), nelly, "Nova", "nova#br1")
	if err != nil || !fa.IconCheck || fa.Proven || fa.Icon != nil {
		t.Fatalf("registration = %+v, %v", fa, err)
	}
	if _, err := f.s.VerifyFreeAgent(t.Context(), nelly); !errors.Is(err, ErrNoChallenge) {
		t.Fatalf("verify before a challenge: %v", err)
	}
	ch, err := f.s.FreeAgentIconChallenge(t.Context(), nelly)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.VerifyFreeAgent(t.Context(), nelly); !errors.Is(err, ErrIconMismatch) {
		t.Fatalf("verify with the old icon: %v", err)
	}
	f.riot.setIcon("p-nova", ch.IconID)
	fa, err = f.s.VerifyFreeAgent(t.Context(), nelly)
	if err != nil || fa.Status != StatusPending || !fa.Proven {
		t.Fatalf("after the icon: %+v, %v", fa, err)
	}
	// The player holds no account until the admin approves.
	if got := f.value(`SELECT puuid FROM players WHERE id = ?`, fa.Player.ID); got != nil {
		t.Errorf("player puuid before approval = %v", got)
	}
	r, err := f.s.MyRequests(t.Context(), nelly)
	if err != nil || r.FreeAgent == nil || !r.FreeAgent.Proven || r.FreeAgent.Icon == nil {
		t.Fatalf("my requests = %+v, %v", r.FreeAgent, err)
	}
}
