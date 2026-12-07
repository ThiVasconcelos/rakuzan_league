package api

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
)

const (
	testClientID     = "1234567890"
	testClientSecret = "test-secret"
	nellyID          = "80351110224678912"
	otherID          = "80351110224678913"
)

// fakeDiscord plays Discord's side of the flow: the consent step (called by
// the test, standing in for the browser), the token endpoint and /users/@me.
type fakeDiscord struct {
	t   *testing.T
	srv *httptest.Server

	mu          sync.Mutex
	user        map[string]any    // what /users/@me returns
	challenges  map[string]string // code → PKCE challenge
	redirects   map[string]string // code → redirect_uri
	tokens      map[string]bool
	tokenStatus int // non-zero: the token endpoint fails with it
	tokenCalls  int
}

func newFakeDiscord(t *testing.T) *fakeDiscord {
	f := &fakeDiscord{
		t:          t,
		user:       map[string]any{"id": nellyID, "username": "nelly", "global_name": "Nelly", "avatar": "8342729096ea3675442027381ff50dfe"},
		challenges: map[string]string{},
		redirects:  map[string]string{},
		tokens:     map[string]bool{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", f.token)
	mux.HandleFunc("GET /users/@me", f.me)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeDiscord) endpoints() auth.Endpoints {
	return auth.Endpoints{Authorize: f.srv.URL + "/authorize", Token: f.srv.URL + "/token", User: f.srv.URL + "/users/@me"}
}

// consent checks the authorize URL like Discord would and returns the code
// Discord appends to the redirect.
func (f *fakeDiscord) consent(authorize *url.URL) string {
	f.t.Helper()
	q := authorize.Query()
	for key, want := range map[string]string{
		"client_id": testClientID, "response_type": "code", "scope": "identify", "code_challenge_method": "S256",
	} {
		if q.Get(key) != want {
			f.t.Fatalf("authorize %s = %q, want %q", key, q.Get(key), want)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	code := auth.NewToken()
	f.challenges[code] = q.Get("code_challenge")
	f.redirects[code] = q.Get("redirect_uri")
	return code
}

func (f *fakeDiscord) token(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenCalls++
	if f.tokenStatus != 0 {
		w.WriteHeader(f.tokenStatus)
		io.WriteString(w, `{"error":"invalid_grant"}`)
		return
	}
	id, secret, ok := r.BasicAuth()
	code := r.PostFormValue("code")
	sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	switch {
	case !ok || id != testClientID || secret != testClientSecret:
		http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
		return
	case r.PostFormValue("grant_type") != "authorization_code" ||
		f.challenges[code] == "" ||
		f.redirects[code] != r.PostFormValue("redirect_uri") ||
		f.challenges[code] != base64.RawURLEncoding.EncodeToString(sum[:]):
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	delete(f.challenges, code) // codes work once
	token := auth.NewToken()
	f.tokens[token] = true
	json.NewEncoder(w).Encode(map[string]any{"access_token": token, "token_type": "Bearer", "expires_in": 604800, "scope": "identify"})
}

func (f *fakeDiscord) me(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !f.tokens[token] {
		http.Error(w, `{"message":"401: Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	json.NewEncoder(w).Encode(f.user)
}

// authHarness is the API with sign-in on, backed by a fake Discord and a
// fresh database. Requests go straight to the handler.
type authHarness struct {
	t       *testing.T
	db      *sql.DB
	s       *server
	h       http.Handler
	discord *fakeDiscord
}

func newAuthHarness(t *testing.T, publicURL string, admins ...string) *authHarness {
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	f := newFakeDiscord(t)
	s := newServer(conn, slog.New(slog.DiscardHandler), auth.Config{
		ClientID: testClientID, ClientSecret: testClientSecret, PublicURL: publicURL,
		Admins: admins, Endpoints: f.endpoints(),
	})
	return &authHarness{t: t, db: conn, s: s, h: s.routes(), discord: f}
}

func (h *authHarness) do(req *http.Request, cookies ...*http.Cookie) *http.Response {
	h.t.Helper()
	for _, c := range cookies {
		req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	return rec.Result()
}

func (h *authHarness) get(path string, cookies ...*http.Cookie) *http.Response {
	return h.do(httptest.NewRequest(http.MethodGet, path, nil), cookies...)
}

// login starts a sign-in; it returns Discord's authorize URL and the state cookie.
func (h *authHarness) login() (*url.URL, *http.Cookie) {
	h.t.Helper()
	resp := h.get("/api/auth/discord/login")
	if resp.StatusCode != http.StatusFound {
		h.t.Fatalf("login status = %d, want 302", resp.StatusCode)
	}
	authorize, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		h.t.Fatal(err)
	}
	return authorize, cookie(h.t, resp, h.s.cookieName(oauthCookie))
}

// callback is the browser coming back from Discord with code and state.
func (h *authHarness) callback(code, state string, cookies ...*http.Cookie) *http.Response {
	q := url.Values{"code": {code}, "state": {state}}
	return h.get(auth.CallbackPath+"?"+q.Encode(), cookies...)
}

// signIn runs the whole flow and returns the session cookie.
func (h *authHarness) signIn() *http.Cookie {
	h.t.Helper()
	authorize, oauth := h.login()
	resp := h.callback(h.discord.consent(authorize), authorize.Query().Get("state"), oauth)
	if loc := resp.Header.Get("Location"); resp.StatusCode != http.StatusFound || loc != h.s.publicURL+"/" {
		h.t.Fatalf("callback = %d to %q, want 302 to %q", resp.StatusCode, loc, h.s.publicURL+"/")
	}
	return cookie(h.t, resp, h.s.cookieName(sessionCookie))
}

func (h *authHarness) me(cookies ...*http.Cookie) (int, map[string]any) {
	h.t.Helper()
	resp := h.get("/api/me", cookies...)
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		h.t.Fatal(err)
	}
	return resp.StatusCode, body
}

func (h *authHarness) logout(contentType, fetchSite string, cookies ...*http.Cookie) *http.Response {
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if fetchSite != "" {
		req.Header.Set("Sec-Fetch-Site", fetchSite)
	}
	return h.do(req, cookies...)
}

func cookie(t *testing.T, resp *http.Response, name string) *http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no %s cookie in %q", name, resp.Header.Values("Set-Cookie"))
	return nil
}

func TestSignIn(t *testing.T) {
	h := newAuthHarness(t, "http://localhost:5173")
	authorize, oauth := h.login()
	if got := authorize.Query().Get("redirect_uri"); got != "http://localhost:5173/api/auth/discord/callback" {
		t.Errorf("redirect_uri = %q", got)
	}
	resp := h.callback(h.discord.consent(authorize), authorize.Query().Get("state"), oauth)
	if resp.Header.Get("Location") != "http://localhost:5173/" {
		t.Fatalf("callback redirects to %q", resp.Header.Get("Location"))
	}
	if c := cookie(t, resp, oauthCookie); c.MaxAge >= 0 {
		t.Errorf("state cookie kept after the callback: %v", c)
	}
	session := cookie(t, resp, sessionCookie)

	status, body := h.me(session)
	want := map[string]any{
		"user": map[string]any{
			"id": float64(1), "discordId": nellyID, "name": "Nelly",
			"avatarUrl": "https://cdn.discordapp.com/avatars/" + nellyID + "/8342729096ea3675442027381ff50dfe.png?size=128",
		},
		"roles":    []any{},
		"player":   nil,                                                // linked by a claim: accounts_test.go
		"presides": nil,                                                // a team's president: admin_test.go
		"settings": nil,                                                // the linked player's choices: accounts_test.go
		"tavern":   map[string]any{"mode": "closed", "status": "none"}, // docs/tavern.md, Access: tavern_test.go
	}
	if status != http.StatusOK || !jsonEqual(body, want) {
		t.Errorf("GET /api/me = %d %v, want 200 %v", status, body, want)
	}

	// Only the token's hash is stored.
	var stored []byte
	if err := h.db.QueryRow(`SELECT token_hash FROM sessions`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256([]byte(session.Value)); string(stored) != string(sum[:]) {
		t.Error("stored token hash is not SHA-256 of the cookie")
	}

	// Signing in again refreshes the profile and keeps one user row.
	h.discord.user = map[string]any{"id": nellyID, "username": "nelly", "global_name": nil, "avatar": nil}
	_, body = h.me(h.signIn())
	if u := body["user"].(map[string]any); u["name"] != "nelly" || u["avatarUrl"] != "https://cdn.discordapp.com/embed/avatars/5.png" {
		t.Errorf("profile not refreshed: %v", u)
	}
	var users int
	if err := h.db.QueryRow(`SELECT count(*) FROM users`).Scan(&users); err != nil || users != 1 {
		t.Errorf("users = %d (%v), want 1", users, err)
	}
	if status, _ := h.me(session); status != http.StatusOK {
		t.Errorf("first session ended by the second sign-in: %d", status)
	}
}

func TestCookieFlags(t *testing.T) {
	for _, tc := range []struct {
		publicURL string
		prefix    string
		secure    bool
	}{
		{"http://localhost:5173", "", false},
		{"https://rakuzanleague.site", "__Host-", true},
	} {
		t.Run(tc.publicURL, func(t *testing.T) {
			h := newAuthHarness(t, tc.publicURL)
			authorize, oauth := h.login()
			resp := h.callback(h.discord.consent(authorize), authorize.Query().Get("state"), oauth)
			session := cookie(t, resp, tc.prefix+sessionCookie)
			for _, c := range []struct {
				cookie *http.Cookie
				maxAge time.Duration
			}{
				{oauth, 10 * time.Minute},
				{session, 30 * 24 * time.Hour},
			} {
				if c.cookie.Name != tc.prefix+strings.TrimPrefix(c.cookie.Name, "__Host-") ||
					!c.cookie.HttpOnly || c.cookie.Secure != tc.secure ||
					c.cookie.SameSite != http.SameSiteLaxMode || c.cookie.Path != "/" || c.cookie.Domain != "" ||
					time.Duration(c.cookie.MaxAge)*time.Second != c.maxAge {
					t.Errorf("cookie %s", c.cookie)
				}
			}
			if status, _ := h.me(session); status != http.StatusOK {
				t.Errorf("GET /api/me with %s = %d, want 200", session.Name, status)
			}
		})
	}
}

func TestCallbackFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		// edit turns a good callback query and state cookie into the case's.
		edit        func(q url.Values, oauth *http.Cookie) []*http.Cookie
		tokenStatus int
		want        string
		wantDiscord bool // the token endpoint is reached
	}{
		{name: "state mismatch", want: codeInvalidState, edit: func(q url.Values, oauth *http.Cookie) []*http.Cookie {
			q.Set("state", auth.NewToken())
			return []*http.Cookie{oauth}
		}},
		{name: "no state in query", want: codeInvalidState, edit: func(q url.Values, oauth *http.Cookie) []*http.Cookie {
			q.Del("state")
			return []*http.Cookie{oauth}
		}},
		{name: "no state cookie", want: codeInvalidState, edit: func(url.Values, *http.Cookie) []*http.Cookie {
			return nil
		}},
		{name: "missing verifier", want: codeInvalidState, edit: func(q url.Values, oauth *http.Cookie) []*http.Cookie {
			state, _, _ := strings.Cut(oauth.Value, ".")
			return []*http.Cookie{{Name: oauth.Name, Value: state}}
		}},
		{name: "empty verifier", want: codeInvalidState, edit: func(q url.Values, oauth *http.Cookie) []*http.Cookie {
			state, _, _ := strings.Cut(oauth.Value, ".")
			return []*http.Cookie{{Name: oauth.Name, Value: state + "."}}
		}},
		{name: "empty state on both sides", want: codeInvalidState, edit: func(q url.Values, oauth *http.Cookie) []*http.Cookie {
			_, verifier, _ := strings.Cut(oauth.Value, ".")
			q.Set("state", "")
			return []*http.Cookie{{Name: oauth.Name, Value: "." + verifier}}
		}},
		{name: "wrong verifier", want: codeDiscordFailed, wantDiscord: true, edit: func(q url.Values, oauth *http.Cookie) []*http.Cookie {
			state, _, _ := strings.Cut(oauth.Value, ".")
			return []*http.Cookie{{Name: oauth.Name, Value: state + "." + auth.NewToken()}}
		}},
		{name: "no code", want: codeInvalidState, edit: func(q url.Values, oauth *http.Cookie) []*http.Cookie {
			q.Del("code")
			return []*http.Cookie{oauth}
		}},
		{name: "user cancelled", want: codeAccessDenied, edit: func(q url.Values, oauth *http.Cookie) []*http.Cookie {
			q.Del("code")
			q.Set("error", "access_denied")
			return []*http.Cookie{oauth}
		}},
		{name: "discord error", want: codeDiscordFailed, edit: func(q url.Values, oauth *http.Cookie) []*http.Cookie {
			q.Del("code")
			q.Set("error", "invalid_scope")
			return []*http.Cookie{oauth}
		}},
		{name: "token exchange fails", want: codeDiscordFailed, wantDiscord: true, tokenStatus: http.StatusBadRequest,
			edit: func(q url.Values, oauth *http.Cookie) []*http.Cookie { return []*http.Cookie{oauth} }},
		{name: "discord down", want: codeDiscordFailed, wantDiscord: true, tokenStatus: http.StatusBadGateway,
			edit: func(q url.Values, oauth *http.Cookie) []*http.Cookie { return []*http.Cookie{oauth} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newAuthHarness(t, "http://localhost:5173")
			h.discord.tokenStatus = tc.tokenStatus
			authorize, oauth := h.login()
			q := url.Values{"code": {h.discord.consent(authorize)}, "state": {authorize.Query().Get("state")}}
			cookies := tc.edit(q, oauth)
			resp := h.get(auth.CallbackPath+"?"+q.Encode(), cookies...)

			if want := "http://localhost:5173/?authError=" + tc.want; resp.Header.Get("Location") != want {
				t.Errorf("callback = %d to %q, want 302 to %q", resp.StatusCode, resp.Header.Get("Location"), want)
			}
			for _, c := range resp.Cookies() {
				if c.Name == sessionCookie {
					t.Errorf("session cookie set: %v", c)
				}
			}
			if reached := h.discord.tokenCalls > 0; reached != tc.wantDiscord {
				t.Errorf("token endpoint reached = %v, want %v", reached, tc.wantDiscord)
			}
			var sessions int
			if err := h.db.QueryRow(`SELECT count(*) FROM sessions`).Scan(&sessions); err != nil || sessions != 0 {
				t.Errorf("sessions = %d (%v), want 0", sessions, err)
			}
		})
	}
}

func TestCallbackReplay(t *testing.T) {
	h := newAuthHarness(t, "http://localhost:5173")
	authorize, oauth := h.login()
	code, state := h.discord.consent(authorize), authorize.Query().Get("state")
	if resp := h.callback(code, state, oauth); resp.Header.Get("Location") != "http://localhost:5173/" {
		t.Fatalf("first callback to %q", resp.Header.Get("Location"))
	}
	// The state cookie is deleted after one attempt; a browser that kept it
	// anyway still cannot reuse the code.
	resp := h.callback(code, state, oauth)
	if want := "http://localhost:5173/?authError=" + codeDiscordFailed; resp.Header.Get("Location") != want {
		t.Errorf("replayed callback to %q, want %q", resp.Header.Get("Location"), want)
	}
	var sessions int
	if err := h.db.QueryRow(`SELECT count(*) FROM sessions`).Scan(&sessions); err != nil || sessions != 1 {
		t.Errorf("sessions = %d (%v), want 1", sessions, err)
	}
}

func TestAdminAllowlist(t *testing.T) {
	h := newAuthHarness(t, "http://localhost:5173", nellyID)
	admin := h.signIn()
	h.discord.user = map[string]any{"id": otherID, "username": "other", "global_name": "Other", "avatar": nil}
	player := h.signIn()

	if _, body := h.me(admin); !jsonEqual(body["roles"], []any{"admin", "root"}) {
		t.Errorf("admin roles = %v, want [admin root] (the allowlist)", body["roles"])
	}
	if _, body := h.me(player); !jsonEqual(body["roles"], []any{}) {
		t.Errorf("player roles = %v, want []", body["roles"])
	}

	whoami := func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.UserFrom(r.Context())
		if !ok {
			t.Error("no user in the request context")
		}
		writeJSON(w, http.StatusOK, u.Name)
	}
	for _, tc := range []struct {
		name   string
		h      http.HandlerFunc
		cookie *http.Cookie
		want   int
	}{
		{"user: anonymous", h.s.requireUser(whoami), nil, http.StatusUnauthorized},
		{"user: player", h.s.requireUser(whoami), player, http.StatusOK},
		{"user: admin", h.s.requireUser(whoami), admin, http.StatusOK},
		{"admin: anonymous", h.s.requireAdmin(whoami), nil, http.StatusUnauthorized},
		{"admin: player", h.s.requireAdmin(whoami), player, http.StatusForbidden},
		{"admin: admin", h.s.requireAdmin(whoami), admin, http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.cookie != nil {
			req.AddCookie(tc.cookie)
		}
		rec := httptest.NewRecorder()
		tc.h(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s = %d %s, want %d", tc.name, rec.Code, rec.Body, tc.want)
		}
	}
}

func TestStateChangingRequestsMustBeSameOrigin(t *testing.T) {
	h := newAuthHarness(t, "http://localhost:5173")
	session := h.signIn()
	handler := h.s.requireUser(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, tc := range []struct {
		name    string
		method  string
		headers map[string]string
		want    int
	}{
		{"same origin JSON", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin", "Content-Type": "application/json"}, http.StatusNoContent},
		{"JSON with charset", http.MethodPut, map[string]string{"Content-Type": "application/json; charset=utf-8"}, http.StatusNoContent},
		{"trusted origin, Host rewritten by a proxy", http.MethodPost, map[string]string{"Origin": "http://localhost:5173", "Content-Type": "application/json"}, http.StatusNoContent},
		{"cross site", http.MethodPost, map[string]string{"Sec-Fetch-Site": "cross-site", "Content-Type": "application/json"}, http.StatusForbidden},
		{"same site, other origin", http.MethodDelete, map[string]string{"Sec-Fetch-Site": "same-site", "Content-Type": "application/json"}, http.StatusForbidden},
		{"other origin, no fetch metadata", http.MethodPost, map[string]string{"Origin": "https://evil.example", "Content-Type": "application/json"}, http.StatusForbidden},
		{"form post", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin", "Content-Type": "application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType},
		{"text/plain post", http.MethodPost, map[string]string{"Content-Type": "text/plain"}, http.StatusUnsupportedMediaType},
		{"no content type", http.MethodPatch, nil, http.StatusUnsupportedMediaType},
		{"cross-site GET is a read", http.MethodGet, map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusNoContent},
	} {
		req := httptest.NewRequest(tc.method, "/", nil)
		req.AddCookie(session)
		for k, v := range tc.headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		handler(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s = %d %s, want %d", tc.name, rec.Code, rec.Body, tc.want)
		}
	}
}

func TestLogout(t *testing.T) {
	h := newAuthHarness(t, "http://localhost:5173")
	session := h.signIn()

	for _, tc := range []struct {
		name, contentType, fetchSite string
		want                         int
		code                         string
	}{
		{"cross site", "application/json", "cross-site", http.StatusForbidden, codeCrossOrigin},
		{"not JSON", "", "same-origin", http.StatusUnsupportedMediaType, codeJSONRequired},
	} {
		resp := h.logout(tc.contentType, tc.fetchSite, session)
		if body, _ := io.ReadAll(resp.Body); resp.StatusCode != tc.want || !strings.Contains(string(body), tc.code) {
			t.Errorf("logout %s = %d %s, want %d %s", tc.name, resp.StatusCode, body, tc.want, tc.code)
		}
		if status, _ := h.me(session); status != http.StatusOK {
			t.Fatalf("session ended by a rejected logout (%s)", tc.name)
		}
	}

	resp := h.logout("application/json", "same-origin", session)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout = %d, want 204", resp.StatusCode)
	}
	if c := cookie(t, resp, sessionCookie); c.MaxAge >= 0 || c.Value != "" {
		t.Errorf("session cookie not cleared: %v", c)
	}
	if status, body := h.me(session); status != http.StatusUnauthorized || body["error"] != codeUnauthorized {
		t.Errorf("GET /api/me after logout = %d %v, want 401 unauthorized", status, body)
	}
	var sessions int
	if err := h.db.QueryRow(`SELECT count(*) FROM sessions`).Scan(&sessions); err != nil || sessions != 0 {
		t.Errorf("sessions = %d (%v), want 0", sessions, err)
	}
	if resp := h.logout("application/json", ""); resp.StatusCode != http.StatusNoContent {
		t.Errorf("logout without a session = %d, want 204", resp.StatusCode)
	}
}

func TestExpiredSession(t *testing.T) {
	h := newAuthHarness(t, "http://localhost:5173")
	start := time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)
	h.s.now = func() time.Time { return start }
	session := h.signIn()

	h.s.now = func() time.Time { return start.Add(auth.SessionTTL - time.Second) }
	if status, _ := h.me(session); status != http.StatusOK {
		t.Fatalf("GET /api/me a second before expiry = %d, want 200", status)
	}
	h.s.now = func() time.Time { return start.Add(auth.SessionTTL) }
	resp := h.get("/api/me", session)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /api/me at expiry = %d, want 401", resp.StatusCode)
	}
	if c := cookie(t, resp, sessionCookie); c.MaxAge >= 0 {
		t.Errorf("dead session cookie not cleared: %v", c)
	}
	if status, _ := h.me(&http.Cookie{Name: sessionCookie, Value: "forged"}); status != http.StatusUnauthorized {
		t.Errorf("GET /api/me with a forged token = %d, want 401", status)
	}
}

func TestAuthDisabled(t *testing.T) {
	conn, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := newServer(conn, slog.New(slog.DiscardHandler), auth.Config{PublicURL: "http://localhost:5173"})
	h := &authHarness{t: t, db: conn, s: s, h: s.routes()}

	for _, tc := range []struct {
		name string
		resp *http.Response
		want int
		code string
	}{
		{"login", h.get("/api/auth/discord/login"), http.StatusServiceUnavailable, codeAuthDisabled},
		{"callback", h.get(auth.CallbackPath + "?code=c&state=s"), http.StatusServiceUnavailable, codeAuthDisabled},
		{"me", h.get("/api/me", &http.Cookie{Name: sessionCookie, Value: "x"}), http.StatusUnauthorized, codeAuthDisabled},
		{"logout", h.logout("application/json", ""), http.StatusNoContent, ""},
	} {
		body, _ := io.ReadAll(tc.resp.Body)
		if tc.resp.StatusCode != tc.want || !strings.Contains(string(body), tc.code) {
			t.Errorf("%s = %d %s, want %d %s", tc.name, tc.resp.StatusCode, body, tc.want, tc.code)
		}
	}
	rec := httptest.NewRecorder()
	s.requireAdmin(func(http.ResponseWriter, *http.Request) { t.Error("handler ran with sign-in off") })(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("requireAdmin with sign-in off = %d, want 401", rec.Code)
	}
}

func jsonEqual(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}
