# Auth

Sign-in with Discord only. Code: `internal/auth` (OAuth flow, users,
sessions), `internal/api/auth.go` (cookies, endpoints, middleware),
`web/src/auth` (nav control, `useMe`).

## Decision: no Better Auth port

The plan was Better Auth with a Go port on the server. Time-boxed review of
the community ports (2026-12-04):

| Port | Verdict |
|---|---|
| `nimi-io/better-auth-go` | No license, so all rights reserved: unusable. 6 commits, one author. |
| `jeromesth/go-better-auth` | MIT, no releases, idle since 2026-04. SQLite only through cgo (`mattn/go-sqlite3`); we build pure Go for `linux/arm64`. Discord without PKCE. |
| `eadwinCode/better-auth-go` | The strongest: MIT, tagged `v1.1.0`, tested against the TypeScript implementation, pure-Go SQLite adapter, hashed session tokens. But one maintainer, four months old, 3 stars: no track record for our one security-critical dependency. Its user model requires a unique email, which scope `identify` does not give (its Discord preset asks for `email` and skips PKCE). It also adds account and verification tables and a provider-token cipher key we would never use. |

Decision: the Discord OAuth2 authorization-code flow with PKCE on the
standard library, no new dependency. The SPA does not use
`better-auth/react`; `useMe` reads `GET /api/me`. Revisit if we ever need
more providers or passwords.

## Flow

1. "Entrar com Discord" links to `GET /api/auth/discord/login`. The server
   draws a random state and PKCE verifier, keeps both in the `rl_oauth`
   cookie for 10 minutes, and redirects to Discord: scope `identify`, S256
   challenge, `prompt=none` (a returning user skips the consent screen).
2. Discord sends the browser to `PUBLIC_URL/api/auth/discord/callback`. The
   server deletes `rl_oauth` (one attempt per cookie), checks the state,
   trades the code for an access token (client secret over HTTP Basic, plus
   the verifier), reads `GET /users/@me` and drops the token: Discord tokens
   are never stored.
3. It upserts the user by Discord ID (name: `global_name`, else
   `username`; avatar hash), starts a session and redirects to
   `PUBLIC_URL/`.
4. A failure redirects to `PUBLIC_URL/?authError=<code>`: `access_denied`
   (cancelled on Discord), `invalid_state` (cookie missing, expired or not
   matching), `discord_failed`, `internal`. The site shows the message and
   drops the parameter.

## Sessions

- Cookie `rl_session`: 32 random bytes, base64url. HttpOnly,
  `SameSite=Lax`, `Path=/`, 30 days from sign-in, no renewal. When
  `PUBLIC_URL` is https the cookies are also `Secure` and `__Host-`
  prefixed (`__Host-rl_session`, `__Host-rl_oauth`).
- The database keeps only the token's SHA-256 (`sessions.token_hash`). An
  expired session reads as signed out; expired rows are deleted on the next
  sign-in. Every sign-in starts a new session; logout deletes it.
- `players.user_id` (nullable, unique) links a player to the Discord
  account that claimed it, or that registered it as a free agent
  ([league_rules.md](league_rules.md), Linking a Discord account to a
  player). See Accounts API below.

## Endpoints

| Endpoint | Answer |
|---|---|
| `GET /api/auth/discord/login` | 302 to Discord; 503 `auth_disabled` when sign-in is off |
| `GET /api/auth/discord/callback` | 302 to the site (above) |
| `POST /api/auth/logout` | 204 and clears the cookie, with or without a session |
| `GET /api/me` | 200 `{user: {id, discordId, name, avatarUrl}, roles: [...], player, presides}` (`roles`: `admin` for any admin, plus `root` for one from `ADMIN_DISCORD_IDS` — the only ones who move Krakens by hand, docs/league_rules.md), `player` being `{id, nickname, riotId, slug}` once linked (`slug`: the player page's, `/jogadores/:id-:slug`), else `null`, and `presides` the id of the team the user presides this season, else `null`, and `tavern` `{mode, status}` (docs/tavern.md, Access: the season's mode `closed`/`approval`/`open` and the viewer's seat `player`/`guest`/`pending`/`rejected`/`none`); 401 `unauthorized` when signed out or the session is unknown or expired (the cookie is cleared); 401 `auth_disabled` when sign-in is off, so the site hides its button |

| `PUT /api/me/settings` | 204; body `{sharesTeammates: bool}` — the linked player's choice to show who they queue ranked games with (docs/players.md, Stats views — played together); `GET /api/me` returns it as `settings`, null without a player; 409 `not_linked` without a player; 401 signed out |

`discordId` is a string: snowflakes overflow JavaScript numbers.

## Roles

`admin` comes from two places, both read on every request:

- **Root admins:** the Discord user IDs in `ADMIN_DISCORD_IDS`. Only the
  server changes the list (it takes effect on restart); the app shows
  them as such and never grants or revokes them.
- **Granted admins** (`admin_grants`, migration 0010): any admin —
  root or granted — makes a user who signed in at least once an admin
  from the admin panel's Admins tab, and revokes a grant there. A user
  who never signed in has no account yet: they sign in once, then an
  admin grants them. A revoke takes effect on the user's next request.
  Nobody revokes their own grant (another admin does), so an admin cannot
  lock themselves out by mistake. Every grant and revoke goes to the
  audit log (`admin.grant`, `admin.revoke`, subject `user:<id>`).

President, player and voter come from league data
([league_rules.md](league_rules.md), Roles): a president is the user
linked to a team's approved president entry this season, checked per
request by the president panel's routes (403 `not_president`;
[league_rules.md](league_rules.md), Panels).

| Endpoint (admins only) | Answer |
|---|---|
| `GET /api/admin/admins` | `{users}`: everyone who ever signed in, by name — `{id, discordId, name, avatarUrl, lastLoginAt, admin, grant, player}`; `admin` is `root`, `granted` or absent, `grant` `{by: {id, name}, at}` for a granted admin (else `null`), `player` the linked player `{id, nickname, slug}` or `null` |
| `PUT /api/admin/admins/{userId}` | 204: the user is now an admin |
| `DELETE /api/admin/admins/{userId}` | 204: the grant is gone |

Errors, on top of the ones below: 400 `invalid_user_id`; 404
`user_not_found` (never signed in); 409 `root_admin` (granting or
revoking a root admin), `already_admin`, `not_granted` (revoking
someone with no grant), `own_grant`.

## Protecting endpoints

In `internal/api`, wrap a handler in `s.requireUser` or `s.requireAdmin`
and read the user with `auth.UserFrom(r.Context())`. They answer 401
`unauthorized` (or `auth_disabled`) and, for non-admins, 403 `forbidden`.

State-changing requests (any method but GET, HEAD and OPTIONS) pass two
checks on top of the `SameSite=Lax` cookie; logout runs them too:

1. **Same origin.** `Sec-Fetch-Site` must be `same-origin`; a browser that
   sends no fetch metadata must send an `Origin` matching the host or
   `PUBLIC_URL` (`http.CrossOriginProtection`). Otherwise 403
   `cross_origin`.
2. **JSON body.** `Content-Type: application/json` (parameters allowed),
   otherwise 415 `json_required`. A cross-site page cannot send it without
   a CORS preflight, and the API grants no CORS. One write is not JSON:
   a team image upload (`PUT /api/admin/teams/{id}/logo`,
   [league_rules.md](league_rules.md), Team images) sends the PNG itself
   as `Content-Type: image/png`, which the check also takes — as with
   JSON, a cross-site form cannot send it without a preflight. The
   same-origin check (1) applies to it unchanged.

So the frontend sends `Content-Type: application/json` on every POST, PUT,
PATCH and DELETE, even with an empty body — `image/png` on the team image
upload. GET handlers never change state,
but one: `GET /api/tavern` marks the tavern's notifications seen, so it
answers only the site's own fetch — a navigation or another site's request
gets 403 `cross_origin` ([tavern.md](tavern.md), API).

One POST takes no session and neither check: Riot's tournament callback,
`POST /api/riot/tournament/callback`
([riot_data.md](riot_data.md#tournament-codes)). Riot's servers call it,
with no cookie, no fetch metadata and no promise of a content type. It is
safe because nothing in it is trusted:

- the body, at most 16 KiB, only names a tournament code; an unknown code
  or a body it cannot read changes nothing (200, logged);
- a stored code only gets a 20-minute watch, restarted by a later
  callback but not by one within a minute of the last, so a flood costs a
  lookup per request; the handler itself asks Riot nothing;
- the game is then read from Riot — the code's games, and a match-v5
  detail that must carry the code — so a forged callback cannot attach a
  game, set a score or a winner, or spend more than one check per code
  and minute of the key's rate limits, however long it keeps a watch
  open. At worst it makes the server look at a real code sooner and
  longer.

## Configuration

`DISCORD_CLIENT_ID`, `DISCORD_CLIENT_SECRET`, `PUBLIC_URL` and
`ADMIN_DISCORD_IDS`, described in [.env.example](../.env.example). Without
a client ID sign-in is off. Browse the site at exactly `PUBLIC_URL` — in
dev `http://localhost:5173`, not `127.0.0.1:5173` — since the state cookie
belongs to that host.

## Discord application

Once, at <https://discord.com/developers/applications>:

1. New Application.
2. OAuth2: copy the Client ID and reset the Client Secret into
   `DISCORD_CLIENT_ID` and `DISCORD_CLIENT_SECRET` — `.env` locally,
   `/etc/rakuzan/env` on the VM. The secret goes nowhere else.
3. OAuth2 → Redirects: add both
   - `http://localhost:5173/api/auth/discord/callback`
   - `https://rakuzanleague.site/api/auth/discord/callback`
4. Leave Public Client off: the server keeps the secret. No bot, no other
   scopes.
5. Root admin IDs (`ADMIN_DISCORD_IDS`): in Discord, Settings → Advanced →
   Developer Mode, then right-click a user → Copy User ID. Other admins
   need no ID: they sign in once and an admin grants them (Roles).

## Accounts API

The ways into the league and onto a player
([league_rules.md](league_rules.md), Player registration and Linking a
Discord account to a player). Code: `internal/accounts`,
`internal/api/accounts.go`. Every route needs a signed-in user; the admin
decides from the admin panel, which calls `internal/accounts` directly,
and alone unlinks a user from their player — there is no self-service
unlink. The public free agent board is the players list
(`GET /api/players`, [players.md](players.md)).

| Endpoint | Answer |
|---|---|
| `POST /api/claims` `{playerId, riotId?}` | 201 the claim: `{id, player: {id, nickname, riotId}, team: {id, tag, name, color}, status, method, iconCheck, icon, createdAt, decidedAt, requestedRiotId, iconLinks, proven}`. `iconCheck` says whether the icon check can run, `iconLinks` whether a pass links at once (else it proves and the admin approves); `icon` is the live challenge `{iconId, expiresAt}`. `riotId` is for a rostered player without one: checked on Riot (`invalid_riot_id`, `riot_id_taken`, 422s), it becomes `requestedRiotId`, a Riot ID request the admin's approval of the claim writes on the player; ignored for a player with an account |
| `DELETE /api/claims/{id}` | 204: the user's pending claim is cancelled |
| `POST /api/claims/{id}/icon` | 200 `{iconId, expiresAt}`, a new challenge replacing the last one, never an icon a rival claim on the player holds |
| `POST /api/claims/{id}/verify` | 200 the claim: approved with the user linked when `iconLinks` (a rostered player with a registered Riot account), else still pending with `proven: true` for the admin; 409 `icon_mismatch` while the account shows another icon |
| `POST /api/free-agents/icon` | 200 `{iconId, expiresAt}` for the user's pending registration (409 `not_pending` without one, `no_riot_account` when it holds none) |
| `POST /api/free-agents/verify` | 200 the registration, still pending, with `proven: true`; 409 `icon_mismatch`, `icon_challenge_expired`, `no_icon_challenge` |
| `POST /api/free-agents` `{nickname, riotId}` | 201 the registration: `{player: {id, nickname, riotId}, status, createdAt, decidedAt, iconCheck, icon, proven}` |
| `POST /api/team-applications` `{tag, name, color, players: [{nickname, riotId, position}]}` | 201 the application: `{id, tag, name, color, players, status, createdAt, decidedAt}`, normalized (tag upper case, color lower case, Riot IDs trimmed) |
| `GET /api/me/requests` | 200 `{claims, freeAgent, teamApplications, timezone}`: the user's claims (newest first), and this season's free agent registration (or `null`) and team applications; `timezone` is the season's, which the join page shows request times in (empty without a season) |
| `PUT /api/admin/players/{id}/link` `{userId}` | Admin only. 204: the Discord user is linked to the player with no claim from them (the user, 2026-12-06): their pending claim on that player, if any, becomes approved (`method: admin`), every other pending claim on the player and the user's on other players is rejected. The player must be on the season's players list (roster or free agent board) and claimed by no one; the user linked to no one. Audited as `player.link` on `user:{id}`, detail `{name, player, nickname}`. 400 `invalid_player_id`/`invalid_body`, 404 `player_not_found`/`user_not_found`, 409 `player_linked`/`user_linked`/`not_claimable` |
| `DELETE /api/admin/players/{id}/link` | Admin only (403 `forbidden` otherwise, the linked user included). 204: the player's Discord user is unlinked — their `GET /api/me` `player` (and `presides`) turn `null` and they may claim or register again; nothing else changes. Audited as `player.unlink` on `user:{id}`, detail `{name, player, nickname}`. 400 `invalid_player_id`, 404 `player_not_found`, 409 `not_linked` (linked to no one) |

`POST /api/claims` takes a player of the season's players list: an
approved roster entry, or an approved free agent on the board (`team` is
then `null`).

Statuses: `pending`, `approved`, `rejected`, `cancelled` (by the user),
and `signed` for a free agent a team signed. Times are RFC 3339 UTC.

Errors, on top of the auth ones (above). An error about one player of a
team application names it: `{"error": "invalid_riot_id", "player": 2}`,
the index in `players`.

| Status | Codes |
|---|---|
| 400 | `invalid_body` (not the JSON expected), `invalid_claim_id`, `invalid_player_id`, `invalid_nickname`, `invalid_riot_id` (not `Name#TAG`: up to 16 and 5 characters, any script), `invalid_tag`, `invalid_team_name`, `invalid_color` (the team color rule), `roster_size`, `invalid_position`, `duplicate_nickname`, `duplicate_riot_id`, `duplicate_position` |
| 404 | `claim_not_found` (another user's claim too), `player_not_found`, `season_not_found` |
| 409 | `not_pending` (already decided or cancelled), `not_claimable` (neither on a team nor on the free agent board this season), `player_linked`, `not_linked`, `user_linked`, `claim_pending`, `already_registered`, `no_riot_account` (the player has no Riot account linked: no icon check), `no_icon_challenge`, `icon_challenge_expired`, `icon_mismatch`, `nickname_taken`, `riot_id_taken`, `player_rostered`, `tag_taken`, `application_pending` |
| 422 | `riot_id_not_found`, `riot_account_not_br` |
| 429 | `slow_down`: more than 6 Riot checks in a minute, or every starter icon is held by a rival claim's live challenge |
| 503 | `riot_unavailable`: `RIOT_API` is not set (the claim waits for an admin) or Riot did not answer in time |
