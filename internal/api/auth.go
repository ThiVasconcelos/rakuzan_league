package api

import (
	"crypto/subtle"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/accounts"
	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Error codes for sign-in and protected endpoints. Spec: docs/auth.md.
const (
	codeAuthDisabled = "auth_disabled"
	codeUnauthorized = "unauthorized"
	codeForbidden    = "forbidden"
	codeCrossOrigin  = "cross_origin"
	codeJSONRequired = "json_required"

	// A failed sign-in sends the browser to PUBLIC_URL/?authError=<code>.
	codeAccessDenied  = "access_denied" // the user cancelled on Discord
	codeInvalidState  = "invalid_state" // state cookie missing, expired or not matching
	codeDiscordFailed = "discord_failed"
)

const (
	sessionCookie = "rl_session"
	oauthCookie   = "rl_oauth" // "<state>.<PKCE verifier>" for one sign-in attempt
	oauthTTL      = 10 * time.Minute
)

// discordLogin starts a sign-in: it keeps a fresh state and PKCE verifier in
// a short-lived cookie and sends the browser to Discord's consent page.
func (s *server) discordLogin(w http.ResponseWriter, r *http.Request) {
	if s.auth == nil {
		writeError(w, http.StatusServiceUnavailable, codeAuthDisabled)
		return
	}
	state, verifier := auth.NewToken(), auth.NewToken()
	s.setCookie(w, oauthCookie, state+"."+verifier, oauthTTL)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, s.auth.AuthorizeURL(state, verifier), http.StatusFound)
}

// discordCallback finishes a sign-in where Discord sends the browser back.
// Success and failure both land on the site; a failure carries ?authError=.
func (s *server) discordCallback(w http.ResponseWriter, r *http.Request) {
	if s.auth == nil {
		writeError(w, http.StatusServiceUnavailable, codeAuthDisabled)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	var state, verifier string
	if c, err := r.Cookie(s.cookieName(oauthCookie)); err == nil {
		state, verifier, _ = strings.Cut(c.Value, ".")
	}
	s.setCookie(w, oauthCookie, "", -1) // one attempt per cookie

	q := r.URL.Query()
	switch {
	case q.Get("error") == codeAccessDenied:
		s.signInFailed(w, r, codeAccessDenied)
		return
	case q.Get("error") != "":
		s.log.Warn("discord sign-in refused", "error", q.Get("error"))
		s.signInFailed(w, r, codeDiscordFailed)
		return
	case state == "" || verifier == "" || q.Get("code") == "" ||
		subtle.ConstantTimeCompare([]byte(state), []byte(q.Get("state"))) != 1:
		s.signInFailed(w, r, codeInvalidState)
		return
	}

	token, err := s.auth.SignIn(r.Context(), q.Get("code"), verifier, s.now())
	if errors.Is(err, auth.ErrDiscord) {
		s.log.Warn("discord sign-in failed", "err", err)
		s.signInFailed(w, r, codeDiscordFailed)
		return
	}
	if err != nil {
		s.log.Error("sign in", "err", err)
		s.signInFailed(w, r, codeInternal)
		return
	}
	s.setCookie(w, sessionCookie, token, auth.SessionTTL)
	http.Redirect(w, r, s.publicURL+"/", http.StatusFound)
}

func (s *server) signInFailed(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, s.publicURL+"/?"+url.Values{"authError": {code}}.Encode(), http.StatusFound)
}

// logout ends the session, if any, and clears its cookie.
func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(w, r) {
		return
	}
	if c, err := r.Cookie(s.cookieName(sessionCookie)); err == nil && s.auth != nil {
		if err := s.auth.SignOut(r.Context(), c.Value); err != nil {
			s.fail(w, "sign out", err)
			return
		}
	}
	s.setCookie(w, sessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// meView is GET /api/me.
type meView struct {
	User   auth.User   `json:"user"`
	Roles  []auth.Role `json:"roles"`
	Player *mePlayer   `json:"player"` // the player the user is linked to; null: none
	// Presides is the id of the team the user presides this season (the
	// president panel); null: none.
	Presides *int64 `json:"presides"`
	// Settings are the linked player's choices; null without a player.
	Settings *meSettings `json:"settings"`
	// Tavern is the season's access mode and the user's seat status
	// (docs/tavern.md, Access).
	Tavern accounts.TavernAccess `json:"tavern"`
}

// meSettings is what the player chose: PUT /api/me/settings takes the same
// body (docs/players.md, Stats views — played together).
type meSettings struct {
	SharesTeammates bool `json:"sharesTeammates"`
}

// mePlayer is the player a user is linked to, with the slug of their page
// (/jogadores/:id-:slug).
type mePlayer struct {
	accounts.PlayerRef
	Slug string `json:"slug"`
}

// me returns the signed-in user, or 401 with unauthorized — auth_disabled
// when sign-in is off, so the site can hide its sign-in button.
func (s *server) me(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	u, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	player, err := s.accounts.LinkedPlayer(r.Context(), u.ID)
	if err != nil {
		s.fail(w, "load linked player", err)
		return
	}
	view := meView{User: u, Roles: u.Roles}
	if _, view.Tavern, err = s.accounts.TavernPlayer(r.Context(), u.ID, u.Name, false); err != nil {
		s.fail(w, "load tavern access", err)
		return
	}
	if player != nil {
		view.Player = &mePlayer{PlayerRef: *player, Slug: league.Slug(player.Nickname)}
		shares, err := s.accounts.SharesTeammates(r.Context(), u.ID)
		if err != nil {
			s.fail(w, "load player settings", err)
			return
		}
		view.Settings = &meSettings{SharesTeammates: shares}
	}
	switch team, err := league.PresidentTeam(r.Context(), s.db, u.ID); {
	case err == nil:
		view.Presides = &team
	case !errors.Is(err, league.ErrNotPresident):
		s.fail(w, "load presidency", err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// requireUser runs next for a signed-in user only; next reads the user with
// auth.UserFrom. State-changing requests must also pass sameOrigin.
func (s *server) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.sameOrigin(w, r) {
			return
		}
		u, ok := s.signedIn(w, r)
		if !ok {
			return
		}
		next(w, r.WithContext(auth.WithUser(r.Context(), u)))
	}
}

// requireRoot is requireUser for the root admins only (ADMIN_DISCORD_IDS).
func (s *server) requireRoot(next http.HandlerFunc) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := auth.UserFrom(r.Context()); !u.Has(auth.RoleRoot) {
			writeError(w, http.StatusForbidden, codeForbidden)
			return
		}
		next(w, r)
	})
}

// requireAdmin is requireUser for admins only.
func (s *server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := auth.UserFrom(r.Context()); !u.Has(auth.RoleAdmin) {
			writeError(w, http.StatusForbidden, codeForbidden)
			return
		}
		next(w, r)
	})
}

// signedIn returns the session cookie's user. When ok is false it has
// already written the error response.
func (s *server) signedIn(w http.ResponseWriter, r *http.Request) (u auth.User, ok bool) {
	if s.auth == nil {
		writeError(w, http.StatusUnauthorized, codeAuthDisabled)
		return u, false
	}
	u, err := s.sessionUser(w, r)
	switch {
	case errors.Is(err, auth.ErrNoSession):
		writeError(w, http.StatusUnauthorized, codeUnauthorized)
	case err != nil:
		s.fail(w, "load session", err)
	default:
		return u, true
	}
	return u, false
}

// sessionUser returns the owner of the request's session cookie, or
// auth.ErrNoSession without a cookie or a live session; a stale cookie is
// cleared. Sign-in must be on (s.auth set).
func (s *server) sessionUser(w http.ResponseWriter, r *http.Request) (auth.User, error) {
	c, err := r.Cookie(s.cookieName(sessionCookie))
	if err != nil {
		return auth.User{}, auth.ErrNoSession
	}
	u, err := s.auth.User(r.Context(), c.Value, s.now())
	if errors.Is(err, auth.ErrNoSession) {
		s.setCookie(w, sessionCookie, "", -1)
	}
	return u, err
}

// sameOrigin rejects a state-changing request (any method but GET, HEAD and
// OPTIONS) that a browser sent from another site, on top of the SameSite=Lax
// session cookie: Fetch metadata (Sec-Fetch-Site, else Origin) must say same
// origin, and the body must be declared JSON, or a PNG for a team image
// (teamlogos.go) — neither of which a cross-site form can send without a
// CORS preflight we never grant. When ok is false it has already written the
// error response.
func (s *server) sameOrigin(w http.ResponseWriter, r *http.Request) (ok bool) {
	if err := s.origins.Check(r); err != nil {
		writeError(w, http.StatusForbidden, codeCrossOrigin)
		return false
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); media != "application/json" && media != "image/png" {
		writeError(w, http.StatusUnsupportedMediaType, codeJSONRequired)
		return false
	}
	return true
}

// cookieName adds the __Host- prefix over https: the browser then accepts the
// cookie only with Secure, Path=/ and no Domain, so no other host can plant it.
func (s *server) cookieName(name string) string {
	if s.secure {
		return "__Host-" + name
	}
	return name
}

// setCookie sets an HttpOnly, SameSite=Lax cookie for the whole site; a
// negative ttl deletes it.
func (s *server) setCookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	maxAge := int(ttl / time.Second)
	if ttl < 0 {
		maxAge = -1 // Max-Age=0 on the wire
	}
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName(name),
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   s.secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// setSettings records the linked player's choices: 204; 409 not_linked
// without a player.
func (s *server) setSettings(w http.ResponseWriter, r *http.Request) {
	var body meSettings
	if !readJSON(w, r, &body) {
		return
	}
	u, _ := auth.UserFrom(r.Context())
	err := s.accounts.SetSharesTeammates(r.Context(), u.ID, body.SharesTeammates)
	if errors.Is(err, accounts.ErrNotLinked) {
		writeError(w, http.StatusConflict, "not_linked")
		return
	}
	if err != nil {
		s.fail(w, "set player settings", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
