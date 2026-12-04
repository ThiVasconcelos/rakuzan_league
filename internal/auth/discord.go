package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Endpoints are the Discord URLs the flow talks to.
type Endpoints struct {
	Authorize string // the consent page; the browser goes there
	Token     string
	User      string // GET /users/@me
}

var discord = Endpoints{
	Authorize: "https://discord.com/oauth2/authorize",
	Token:     "https://discord.com/api/oauth2/token",
	User:      "https://discord.com/api/users/@me",
}

// ErrDiscord marks a failed or unexpected answer from Discord.
var ErrDiscord = errors.New("discord")

// maxBody caps what we read from a Discord response.
const maxBody = 1 << 20

// exchangeTimeout bounds a whole code exchange, both calls. With the
// database's 5s busy wait, a sign-in stays under the server's 15s
// WriteTimeout: a slow Discord ends in a redirect, not a dropped response.
const exchangeTimeout = 8 * time.Second

// AuthorizeURL returns Discord's consent page for one sign-in attempt. state
// and verifier come from NewToken; only the verifier's S256 challenge is sent.
func (s *Service) AuthorizeURL(state, verifier string) string {
	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {s.cfg.ClientID},
		"scope":                 {"identify"},
		"redirect_uri":          {s.redirectURL()},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"prompt":                {"none"}, // skip the consent screen for returning users
	}
	return s.cfg.Endpoints.Authorize + "?" + q.Encode()
}

func (s *Service) redirectURL() string { return s.cfg.PublicURL + CallbackPath }

// profile is the part of Discord's user object we keep.
type profile struct {
	id     string
	name   string
	avatar string // hash; empty: Discord's default avatar
}

// fetchProfile trades the authorization code for an access token and reads
// the user with it. The token is used once and dropped.
func (s *Service) fetchProfile(ctx context.Context, code, verifier string) (profile, error) {
	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {s.redirectURL()},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.Endpoints.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return profile{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(s.cfg.ClientID), url.QueryEscape(s.cfg.ClientSecret)) // RFC 6749 §2.3.1
	var token struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	if err := s.do(req, "token exchange", &token); err != nil {
		return profile{}, err
	}
	if token.AccessToken == "" || !strings.EqualFold(token.TokenType, "Bearer") {
		return profile{}, fmt.Errorf("%w: token exchange: no bearer token", ErrDiscord)
	}

	req, err = http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.Endpoints.User, nil)
	if err != nil {
		return profile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	var user struct {
		ID         string `json:"id"`
		Username   string `json:"username"`
		GlobalName string `json:"global_name"` // display name; null for some accounts
		Avatar     string `json:"avatar"`
	}
	if err := s.do(req, "user", &user); err != nil {
		return profile{}, err
	}
	if _, err := strconv.ParseUint(user.ID, 10, 64); err != nil {
		return profile{}, fmt.Errorf("%w: user: id %q is not a snowflake", ErrDiscord, user.ID)
	}
	name := strings.TrimSpace(user.GlobalName)
	if name == "" {
		name = strings.TrimSpace(user.Username)
	}
	if name == "" {
		return profile{}, fmt.Errorf("%w: user %s: no name", ErrDiscord, user.ID)
	}
	if !isAvatarHash(user.Avatar) {
		user.Avatar = ""
	}
	return profile{id: user.ID, name: name, avatar: user.Avatar}, nil
}

// do sends req and decodes a 200 JSON answer into v. Errors carry the status
// and Discord's error code, never a body that could echo a credential.
func (s *Service) do(req *http.Request, step string, v any) error {
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrDiscord, step, err)
	}
	defer resp.Body.Close()
	body := io.LimitReader(resp.Body, maxBody)
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		json.NewDecoder(body).Decode(&e)
		return fmt.Errorf("%w: %s: status %d %.40q", ErrDiscord, step, resp.StatusCode, e.Error)
	}
	if err := json.NewDecoder(body).Decode(v); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrDiscord, step, err)
	}
	return nil
}

// isAvatarHash reports whether h is a Discord avatar hash: 32 hex digits,
// "a_" first when animated. It ends up in a URL, so nothing else passes.
func isAvatarHash(h string) bool {
	h = strings.TrimPrefix(h, "a_")
	_, err := hex.DecodeString(h)
	return len(h) == 32 && err == nil
}

// avatarURL returns the user's avatar on Discord's CDN, or the default avatar
// Discord assigns from the user ID when there is no hash.
func avatarURL(discordID, hash string) string {
	if hash != "" {
		return "https://cdn.discordapp.com/avatars/" + discordID + "/" + hash + ".png?size=128"
	}
	id, _ := strconv.ParseUint(discordID, 10, 64)
	return fmt.Sprintf("https://cdn.discordapp.com/embed/avatars/%d.png", (id>>22)%6)
}
