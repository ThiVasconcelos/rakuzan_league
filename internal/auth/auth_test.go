package auth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
)

func TestAuthorizeURL(t *testing.T) {
	s := New(nil, Config{ClientID: "123", PublicURL: "https://rakuzanleague.site"})
	// Verifier and challenge from RFC 7636, appendix B.
	got, err := url.Parse(s.AuthorizeURL("st", "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"))
	if err != nil {
		t.Fatal(err)
	}
	if base := got.Scheme + "://" + got.Host + got.Path; base != "https://discord.com/oauth2/authorize" {
		t.Errorf("endpoint = %s", base)
	}
	for key, want := range map[string]string{
		"response_type":         "code",
		"client_id":             "123",
		"scope":                 "identify",
		"redirect_uri":          "https://rakuzanleague.site/api/auth/discord/callback",
		"state":                 "st",
		"code_challenge":        "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
		"code_challenge_method": "S256",
	} {
		if v := got.Query().Get(key); v != want {
			t.Errorf("%s = %q, want %q", key, v, want)
		}
	}
	if got.Query().Has("code_verifier") {
		t.Error("the verifier leaked into the authorize URL")
	}
}

func TestNewToken(t *testing.T) {
	a, b := NewToken(), NewToken()
	if len(a) != 43 || a == b {
		t.Errorf("NewToken() = %q, %q: want two different 43-char tokens", a, b)
	}
}

func TestIsAvatarHash(t *testing.T) {
	for _, h := range []string{
		"8342729096ea3675442027381ff50dfe",
		"a_8342729096ea3675442027381ff50dfe",
		"00000000000000000000000000000000",
		"ABCDEF0123456789abcdef0123456789",
		"a_ffffffffffffffffffffffffffffffff",
	} {
		if !isAvatarHash(h) {
			t.Errorf("isAvatarHash(%q) = false, want true", h)
		}
	}
	for _, h := range []string{
		"",
		"a_",
		"8342729096ea3675442027381ff50df",   // 31 digits
		"8342729096ea3675442027381ff50dfe0", // 33 digits
		"8342729096ea3675442027381ff50dfg",
		"../../../8342729096ea3675442027381",
		"b_8342729096ea3675442027381ff50dfe",
	} {
		if isAvatarHash(h) {
			t.Errorf("isAvatarHash(%q) = true, want false", h)
		}
	}
}

func TestAvatarURL(t *testing.T) {
	for _, tc := range []struct{ id, hash, want string }{
		{"80351110224678912", "8342729096ea3675442027381ff50dfe",
			"https://cdn.discordapp.com/avatars/80351110224678912/8342729096ea3675442027381ff50dfe.png?size=128"},
		// Default avatar: (id >> 22) % 6.
		{"80351110224678912", "", "https://cdn.discordapp.com/embed/avatars/5.png"},
		{"4194304", "", "https://cdn.discordapp.com/embed/avatars/1.png"},
		{"0", "", "https://cdn.discordapp.com/embed/avatars/0.png"},
	} {
		if got := avatarURL(tc.id, tc.hash); got != tc.want {
			t.Errorf("avatarURL(%s, %q) = %s, want %s", tc.id, tc.hash, got, tc.want)
		}
	}
}

func TestSessions(t *testing.T) {
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := New(conn, Config{ClientID: "123", Admins: []string{"2"}})
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	// Sessions as SignIn stores them; the Discord side is covered in internal/api.
	if _, err := conn.Exec(`INSERT INTO users (id, discord_id, name, avatar, created_at, last_login_at) VALUES
		(1, '1', 'Player', NULL, 'x', 'x'),
		(2, '2', 'Organizer', '8342729096ea3675442027381ff50dfe', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	for token, userID := range map[string]int64{"player": 1, "admin": 2} {
		if _, err := conn.Exec(`INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
			hashToken(token), userID, instant(now), instant(now.Add(SessionTTL))); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name, token string
		at          time.Time
		wantID      int64
		wantRoles   []Role
		wantErr     error
	}{
		{name: "player", token: "player", at: now, wantID: 1, wantRoles: []Role{}},
		{name: "admin from the allowlist", token: "admin", at: now, wantID: 2, wantRoles: []Role{RoleAdmin}},
		{name: "last second", token: "player", at: now.Add(SessionTTL - time.Second), wantID: 1, wantRoles: []Role{}},
		{name: "expired", token: "player", at: now.Add(SessionTTL), wantErr: ErrNoSession},
		{name: "unknown token", token: "nobody", at: now, wantErr: ErrNoSession},
		{name: "hash is not a token", token: string(hashToken("player")), at: now, wantErr: ErrNoSession},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, err := s.User(t.Context(), tc.token, tc.at)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("User() error = %v, want %v", err, tc.wantErr)
			}
			if err != nil {
				return
			}
			if u.ID != tc.wantID || !slices.Equal(u.Roles, tc.wantRoles) || u.Roles == nil {
				t.Errorf("User() = id %d roles %#v, want id %d roles %#v", u.ID, u.Roles, tc.wantID, tc.wantRoles)
			}
		})
	}

	if err := s.SignOut(t.Context(), "player"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.User(t.Context(), "player", now); !errors.Is(err, ErrNoSession) {
		t.Errorf("User() after SignOut = %v, want ErrNoSession", err)
	}
	if err := s.SignOut(t.Context(), "player"); err != nil {
		t.Errorf("second SignOut() = %v, want nil", err)
	}
	if _, err := s.User(t.Context(), "admin", now); err != nil {
		t.Errorf("another user's session ended too: %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A slow Discord must fail the exchange within one deadline for both calls,
// whatever each call takes alone.
func TestExchangeTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil, Config{ClientID: "123", ClientSecret: "s", PublicURL: "https://rakuzanleague.site"})
		s.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			select {
			case <-time.After(exchangeTimeout * 3 / 4):
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			body := `{"access_token":"t","token_type":"Bearer"}`
			if r.URL.String() == discord.User {
				body = `{"id":"80351110224678912","username":"player"}`
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}

		start := time.Now()
		_, err := s.fetchProfile(t.Context(), "code", "verifier")
		if !errors.Is(err, ErrDiscord) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("fetchProfile() = %v, want ErrDiscord and DeadlineExceeded", err)
		}
		if took := time.Since(start); took != exchangeTimeout {
			t.Errorf("fetchProfile() took %v, want %v", took, exchangeTimeout)
		}
	})
}
