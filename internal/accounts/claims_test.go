package accounts

import (
	"errors"
	"fmt"
	"slices"
	"testing"
)

func TestCreateClaim(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *fixture) (userID, playerID int64)
		want  error
	}{
		{"rostered player", func(f *fixture) (int64, int64) { return nelly, f.player("Koba") }, nil},
		{"unknown player", func(f *fixture) (int64, int64) { return nelly, 9999 }, ErrPlayerNotFound},
		{"player on no team", func(f *fixture) (int64, int64) {
			return nelly, f.freePlayer("Loner", "loner", "BR1")
		}, ErrNotClaimable},
		{"pending roster entry", func(f *fixture) (int64, int64) {
			f.exec(`UPDATE roster_entries SET status = 'pending' WHERE player_id = ?`, f.player("Koba"))
			return nelly, f.player("Koba")
		}, ErrNotClaimable},
		{"player linked to another user", func(f *fixture) (int64, int64) {
			f.exec(`UPDATE players SET user_id = ? WHERE nickname = 'Koba'`, other)
			return nelly, f.player("Koba")
		}, ErrPlayerLinked},
		{"user linked to a player", func(f *fixture) (int64, int64) {
			f.exec(`UPDATE players SET user_id = ? WHERE nickname = 'Hugo'`, nelly)
			return nelly, f.player("Koba")
		}, ErrUserLinked},
		{"user has a pending claim", func(f *fixture) (int64, int64) {
			f.claim(nelly, "Hugo")
			return nelly, f.player("Koba")
		}, ErrClaimPending},
		{"user has a pending free agent registration", func(f *fixture) (int64, int64) {
			if _, err := f.s.RegisterFreeAgent(f.t.Context(), nelly, "Nova", "nova#br1"); err != nil {
				f.t.Fatal(err)
			}
			return nelly, f.player("Koba")
		}, ErrAlreadyRegistered},
		{"another user's pending claim on the player", func(f *fixture) (int64, int64) {
			f.claim(other, "Koba")
			return nelly, f.player("Koba")
		}, nil},
		{"claim rejected before", func(f *fixture) (int64, int64) {
			c := f.claim(nelly, "Koba")
			if err := f.s.RejectClaim(f.t.Context(), admin, c.ID); err != nil {
				f.t.Fatal(err)
			}
			return nelly, f.player("Koba")
		}, nil},
		{"no season", func(f *fixture) (int64, int64) {
			f.exec(`DELETE FROM seasons`)
			return nelly, f.player("Koba")
		}, ErrNotClaimable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, true)
			userID, playerID := tt.setup(f)
			c, err := f.s.CreateClaim(t.Context(), userID, playerID)
			if !errors.Is(err, tt.want) {
				t.Fatalf("CreateClaim() = %v, want %v", err, tt.want)
			}
			if err != nil {
				return
			}
			if c.Status != StatusPending || c.Player.ID != playerID || c.Team == nil || c.Team.Tag != "GEN" ||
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
