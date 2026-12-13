# League rules

Behavior spec for the league domain, taken from the lo-fi prototype. The
runtime source of truth for teams, pairings and dates is the season data
in the database; this document defines how the system behaves and seeds
the first season.

All times are `America/Sao_Paulo`.

## Format

- 6 teams, single round robin: 15 series in 5 rounds, 3 series per round,
  one round per week.
- Regular season series are best of 3 (BO3).
- Points: 1 per series won, 0 per series lost.
- Ranking (head-to-head ties decided 2026-12-05, default, adjustable):
  1. points;
  2. a head-to-head mini-table among all the teams level on points: its
     points, then its game difference;
  3. overall game difference;
  4. games won;
  5. an admin decision (a tiebreaker game if the calendar allows, else a
     coin flip). The site cannot record it: it orders such teams by tag
     meanwhile, and an override is built if it ever matters.
- Playoffs: 1st goes straight to the final; 2nd vs 3rd in the semifinal;
  4th–6th are eliminated. Semifinal and final are best of 5 (BO5).
- Playoff slots fill once all 15 regular season series are closed.

## Weekly cycle

Each round, and each playoff stage, is one week, Monday to Sunday. Games
are ideally played on the weekend (decided 2026-12-05).

1. Monday to Friday: the team presidents agree on a time for the series.
2. The agreed time may fall on any day of the stage week, Monday to
   Sunday; Saturday or Sunday is preferred. The series is played then.
3. Without an agreed time, the series is mandatory on Saturday or Sunday.
4. A team that does not show up on the mandatory weekend loses by
   walkover: 2–0 in a BO3, 3–0 in a BO5. A walkover counts in the game
   difference like any other result.
5. **Double no-show** (decided 2026-12-05, default, adjustable): when
   neither team shows up, both lose by walkover — no point for either,
   0–2 in a BO3 (0–3 in a BO5) in each team's game difference, and no
   head-to-head point. The site stores it as a 0–0 walkover. Regular
   season only: a playoff series needs a winner, so the admin postpones
   it (below); if both miss that date too, the better seed advances by a
   walkover against the other.
6. **Postponement** (decided 2026-12-05, default, adjustable): only an
   admin postpones a series, never past the stage that needs its result.
   A regular season series moves into the next stage week only, and a
   round 5 series is played before the semifinal: the playoff sides wait
   for every regular season result (Format). A semifinal moves into the
   final's week, ahead of the final; the final moves to the reserve day
   (08/02), which holds the postponed final and nothing else.
   The site keeps agreed times inside the stage week, so a postponed
   series has none: the admin announces the new date on Discord, the
   series shows as overdue (`walkover_overdue`) until then, and the admin
   records its result — or the walkover — when it is due.

## Playing a series

Decided 2026-12-05, defaults the league can adjust. The site records
none of this: the presidents and players keep to it, and an admin rules
on disputes.

- **Draft:** **fearless** (the user, 2026-12-12: "ajuste nas regras: é
  fearless"; a standard tournament draft until then): bans and picks as
  in a tournament draft, and a champion picked by either team in a game of
  the series cannot be picked again, by either team, in that series' later
  games (Riot's Fearless Draft).
- **Sides:** a coin flip picks the side of game 1; from game 2 on, the
  loser of the previous game picks.
- **Remakes:** a remade game does not count and is replayed, sides and
  draft from scratch. Data collection drops remakes the same way
  ([riot_data.md](riot_data.md), Remakes). Whether a replay reuses the
  series' tournament code is settled once the Tournament API is approved.
- **Substitutes:** up to 5 per roster, 10 players in all — the team
  application's limit (Player registration). A player plays only once
  they are on the team's approved roster before the series starts
  (Tournament codes accept registered accounts only); a pending proposal
  or signing does not count. **A stand-in may fill in** ("complete"; the
  user, 2026-12-13: "um jogador de fora ou de outro time pode completar
  desde que não passe o peak elo; quem controla é o admin"): a player of
  another team or a free agent, as long as they are not above the peak
  elo — the admin judges, the site does not check. The stand-in must be
  registered on the site (a free agent for someone from outside); their
  roster does not change. The game counts for the team they filled in for
  and on their own card; the scoreboard and their games list mark it
  ("Complete", "complete pelo BIL"). A team that fields anyone else loses
  the series by walkover, which the admin records. The site caps team
  applications at 10 players but not an admin's or a president's
  additions: the admin keeps rosters within it.

## Series lifecycle

```
awaiting_schedule ──► scheduled ──► awaiting_result ──► finished
        │                                   │
        └──── weekend over, no result ──────┴──► walkover_overdue ──► walkover
```

- `awaiting_schedule`: no time agreed yet; the mandatory weekend applies.
- `scheduled`: a time was agreed.
- `awaiting_result`: the time (or weekend) has passed and there is no
  result yet. New — the prototype stayed on "scheduled" forever.
- `walkover_overdue`: the week is over and there is still no result.
- `finished` / `walkover`: closed; `walkover` includes a double one.

## Season 2026/27 calendar (seed)

| Stage | Agree on a time | Mandatory weekend |
|---|---|---|
| Round 1 | Mon 07/12 – Fri 11/12 | Sat 12/12 – Sun 13/12 |
| Round 2 | Mon 14/12 – Fri 18/12 | Sat 19/12 – Sun 20/12 |
| Break | 22/12 – 03/01 | — |
| Round 3 | Mon 04/01 – Fri 08/01 | Sat 09/01 – Sun 10/01 |
| Round 4 | Mon 11/01 – Fri 15/01 | Sat 16/01 – Sun 17/01 |
| Round 5 | Mon 18/01 – Fri 22/01 | Sat 23/01 – Sun 24/01 |
| Semifinal | Mon 25/01 – Fri 29/01 | Sat 30/01 – Sun 31/01 |
| Final | Mon 01/02 – Fri 05/02 | Sat 06/02 – Sun 07/02 |
| Reserve day | Mon 08/02 | — |

Teams, rosters and the round pairings from the prototype are the seed
data for this season.

**Changing a round's pairings** (asked by the user, 2026-12-05: "no
painel de admin deixa trocar os times da rodada que vão se enfrentar"):
an admin can change which teams face each other in a regular season
round, from the Series tab ("Editar confrontos" per round).

- Every team plays at most once in the round, and never itself; with an
  odd number of teams one team has a **bye** (shown as such); the editor
  can add or remove a series in the round, so a round always has
  ⌊teams ÷ 2⌋ series. A matchup that another round already holds is
  warned about, and the admin may still confirm it.
- Only series without a result: remove the result first. Playoff sides
  stay automatic (from the standings).
- Changing a series' teams clears its agreed time and the presidents'
  confirmations (they were about another matchup), refunds the tavern
  bets placed on it (the engine already refunds a bet on a team that no
  longer plays the series), and every change goes to the audit log.
- Settled by the implementation (2026-12-05, adjustable): a series given
  its two teams in the other order is unchanged — the order means nothing,
  sides are drawn per game. A changed series also loses its leftover
  championship games and its tournament codes (they were about another
  matchup; a code's lobby admits the old teams' players). A bet on a team
  that left is refunded when the series settles, like any bet on a team
  no longer in it, and so is a bet a player placed against their own team
  before it came in; bets on the team that stayed count against the new
  opponent. A double walkover is never settled (docs/tavern.md), so there
  every bet is lost, a bet on a team that left included. A series is
  removed only without a result and before the tavern took a bet on it
  (its Krakens cannot be undone). Audit:
  `series.pairings` (`{teamA, teamB, previousA, previousB}`),
  `series.add` and `series.remove` (`{teamA, teamB}`).
- API: `PUT /api/admin/stages/{id}/pairings` `{series: [{id, teamA,
  teamB}], confirmRepeat}` — the whole round: no `id` adds a series, a
  series left out is removed. 204; 400 `invalid_stage_id`, `not_a_round`,
  `invalid_pairings` (series count, a team twice or against itself, a
  series of another round); 404 `stage_not_found`; 409 `has_result`,
  `has_bets`, and `repeated_matchup` with `repeats: [{seriesId, teamA,
  teamB, stageId, round, heldBy}]` until `confirmRepeat` is true.

**Managing teams** (the user asked, 2026-12-05: "o admin pode remover
times do campeonato (removendo players junto ou deixando os selecionados
como free agent) ou adicionar novos times"; decided by the main session,
adjustable):

- **Create a team** (admin → Teams): tag, name, color (the team color
  rule), logo, players by Riot ID or picked from the free agent board;
  "create from application" pre-fills an approved team application. Only
  **before the first stage starts** — no team joins a season in progress.
  The season's calendar (5 rounds) fits up to 6 teams; more teams need
  more rounds, a calendar change left for the next season.
- **Remove a team:** a confirm step lists its players, each to "remove
  from the season" or "become a free agent" (with "select all"); every
  step is audited.
  - **No result yet for the team:** its series are deleted; rounds left
    with an odd number of teams get a bye, and the admin re-pairs with the
    pairings editor.
  - **Season under way (a withdrawal):** played results stand; each of its
    remaining series becomes a walkover win for the opponent, recorded at
    once; the team stays in the standings marked "withdrawn" and never
    takes a playoff slot (the next team in the standings does).
  - Tavern bets on a deleted series are refunded; a walkover settles like
    any result. MVP polls of deleted series are void.
- Settled by the implementation (2026-12-05, adjustable): a team's tag,
  name and color follow one rule for the admin and for a team application
  (`league.TeamInput`: 2–5 of A–Z and 0–9, 2–32 characters, the team color
  rule). Tag, name and color change any time (the tag only before the
  first stage started until the user, 2026-12-09: "no painel de admin não
  tá dando para mudar as siglas"; nothing keys on it). A withdrawn team is not edited or removed again. The
  season "starts" at its first stage's Monday 00:00, São Paulo.
  - Creating: the team and its free agents (each with a position, taken off
    the board as `signed`) are one write; the players by Riot ID then join
    one by one through the roster flow — Riot checks each — and the ones it
    refuses are reported, the team created all the same. The image is
    uploaded after the team exists (Team images). An application only
    pre-fills the form and is recorded in the audit; it is offered while no
    team of the season has its tag.
  - Removing: every approved player needs a disposition (pending proposals,
    pending signings and pending Riot ID requests of the team are
    cancelled); "remove" deletes the roster entry, "free agent" also puts
    the player on the board, approved. A team's series the tavern took bets
    on cannot be deleted (its ledger rows stay, as in a pairings change), so
    such a team withdraws even without a result. A withdrawal writes each
    remaining series as the opponent's walkover (the series' confirmations
    and tournament codes go as with any result) and sets `teams.withdrawn_at`
    (migration 0015). A deletion removes the series first (their words,
    games, codes, polls and tavern book go with them), then the team (its
    image, signings and Riot ID requests with it); the rounds keep
    ⌊teams ÷ 2⌋ series as the pairings editor counts them.
  - Playoffs: the team's playoff series are the ones the bracket resolves to
    it at that moment (a semifinal result locks the final's 1st, not the
    winner's side). Both sides known — the semifinal once the regular season
    is closed, the final once the semifinal is played — the series is the
    opponent's walkover like any other; a side still undecided gets no
    walkover, and the bracket fills the series without the team (the 1st
    withdrawing before the semifinal moves every slot down one). A playoff
    series is never deleted. A withdrawn semifinal winner leaves the final's
    side open rather than taking it.
  - Standings: a withdrawn team keeps its results but ranks after every
    team still playing, with qualification `withdrawn` (the chip says so,
    whatever the progress); the bracket never gives it a slot. The pairings
    editor treats a withdrawn team's series as fixed — its walkover stands
    and its opponent is paired no further — and offers only active teams.
    No roster or image write takes a withdrawn team either (`league.
    SeasonTeam` answers `team_withdrawn`): it gains no player from the
    Rosters tab, a proposal or a signing.
  - Audit: `team.create` (`{tag, name, color, applicationId}`), `team.edit`
    (`{tag, name, color, previous…}`), `team.remove` and `team.withdraw`
    (`{tag, name}`), `roster.add` (`{player, position}`) per free agent,
    `roster.remove` or `roster.release` (`{player}`) per player,
    `series.remove` (`{teamA, teamB}`) per deleted series and
    `series.result` (`{forfeit}`) per walkover.
  - API (Panels): `GET /api/admin/team-applications` — the approved
    applications still without a team; `POST /api/admin/teams` `{tag, name,
    color, players: [{nickname, riotId, position}], freeAgents: [{playerId,
    position}], applicationId}` — 201 `{id, failed: [{index, error}]}`;
    `PATCH /api/admin/teams/{id}` `{tag, name, color}` — 204;
    `POST /api/admin/teams/{id}/remove` `{players: {playerId: "remove" |
    "free_agent"}}` — 200 `{withdrawn, series}`. 400 `invalid_tag`,
    `invalid_team_name`, `invalid_color`, `invalid_position`,
    `duplicate_position`, `invalid_disposition`; 404 `team_not_found`; 409
    `tag_taken`, `not_free_agent`, `season_started`, `team_withdrawn`.

**Team images** (asked by the user, 2026-12-05: "no painel de admin ele
pode subir imagens dos times"): an admin uploads a team's image from the
Rosters tab. The browser frames it in a 256×256 square before sending:
its centered square, which the admin zooms in on, or out until the whole
image fits (design-manual → Team logo). The server accepts a PNG it can
decode, at most 512 KB, and keeps it in the database (backups carry it).
Removing it brings the tag letters back. The images are the teams' own
art: they never go into the repository.

- The server keeps the image re-encoded — its pixels, at most 512×512,
  and nothing else the file carried. Uploads and removals go to the
  audit log.
- Anyone loads it from `GET /api/teams/{id}/logo` (404 `logo_not_found`
  without one). A team of `GET /api/season` carries `logoUrl`: that URL
  with the image's version (`?v=`), which a browser keeps for good — a new
  image is a new URL — or `null` without an image; `GET /api/players`
  carries it only when there is one (docs/players.md).
- The tags show it from the default size up (design-manual → Team logo).

**Card images** (asked by the admins through the user, 2026-12-06: "deixar
o admin alterar a foto da cartinha"): an admin uploads a player's image
from the Rosters tab, under the player's row ("Imagem da carta"). The
browser frames it in 4:3 (640×480) before sending — its centered crop,
zoomed in or out until the whole image fits (design-manual → Card image).
The server accepts a PNG it can decode, at most 1 MB and 1024×768, keeps
it re-encoded in the database (backups carry it; never the repository),
and the player's card — the big one and the mini card — shows it in place
of the main champion's art; the "Main · champion" caption stays. Removing
it brings the art back. Only admins upload or remove; uploads and removals
go to the audit log (`player.image.upload|remove`). Anyone loads it from
`GET /api/players/{id}/image` (404 `image_not_found` without one); a card
front (`GET /api/players`, a player's profile) carries `imageUrl` — that
URL with the image's version — only when there is one.

**Provisional grade** (the user, 2026-12-06: "os admins no elenco colocar
nota provisória Rakuzan, só aparece enquanto não tem jogo do camp"): an
admin sets a Nota Rakuzan by hand for a roster player, **0–99** (the user,
2026-12-07: wider than the computed Nota's 55–99; table `player_grades`,
migration 0029), from the Rosters tab under the player's row. The card — the big
one and the mini card — shows it as the Nota, tagged "Provisória", **only
while the player has no championship game this season**; the first game
replaces it with the computed Nota (`cards.Overall` with status `admin`,
docs/players.md). Only the Nota: no axes, no radar. `PUT|DELETE
/api/admin/players/{id}/grade` (`{"grade": 72}`; 400 `invalid_grade`),
audit `player.grade.set|remove`; `player_grades` (migration 0025).

**Krakens by hand** (the user, 2026-12-06: "o admin pode dar Krakens… e
remover, punição por mau comportamento"; then "apenas pitbull pode"): a
**root admin** (`ADMIN_DISCORD_IDS`, role `root` in `GET /api/me`; a
granted admin cannot) gives or takes Krakens
from any participant from the same row, with a reason that goes to the
activity log (`player.krakens`: amount, reason, the balance after). A
take never goes below zero. The ledger row is a `refund` up or a `fine`
down (docs/tavern.md, Engine). `PUT /api/admin/players/{id}/krakens`
(`{"amount": -50, "reason": "…"}`, 200 `{"balance"}`; 400
`invalid_amount`, 409 `not_participant`).

## Roles

Everyone signs in with Discord. Admins are the root allowlist
(`ADMIN_DISCORD_IDS`) plus admins granted in the app: any admin grants
admin to a user who signed in at least once, and revokes a grant; the
root list changes only on the server (docs/auth.md, Roles).

| Role | Who | Can |
|---|---|---|
| Admin | Organizers: the root allowlist and the admins it grants | Everything: seasons, teams, rosters, calendar, results, walkovers, corrections, MVP polls; grant and revoke admin |
| President | One per team | Confirm their series' agreed time and results; set each player's position; register their players' Riot IDs; propose new players |
| Player | Rostered, Riot account linked | Has a profile and a stat card |
| Free agent | Any signed-in user who registers a Riot ID | Once approved: has a player card and is listed on the free-agent board for presidents to sign |
| Voter | Any signed-in user | Vote in MVP polls |

Positions: Top, Jungle, Mid, Bot, Support, Substitute.

## Player registration

1. An admin adds a player to a team directly; the player is approved. The
   Riot ID is optional (the user, 2026-12-06: "adicionar só pelo vulgo"):
   by nickname alone the player has no Riot account until the president
   registers one or the player gives theirs when claiming (Linking,
   below); a known player of that nickname not on a team this season is
   reused.
2. A president can propose a player by Riot ID (`Name#TAG`). The server
   checks the account exists on Riot; the player stays **pending**. The
   league is Brazilian: only BR accounts (platform `br1`, regional routing
   `americas`).
   - **Riot IDs of rostered players.** The seeded rosters carry only each
     player's nickname. The president enters the Riot ID of their own
     players from the president panel — the same checks — and can correct
     a wrong one. The change stays pending until an admin approves it;
     then data collection starts and the player can claim their account
     (Linking, below).
3. **Free agents:** anyone signs in with Discord and enters their Riot ID
   (BR) and the nickname the site shows — nothing else. The registration
   stays **pending** until an admin approves it. Approval links the user
   to the player, starts the Riot data collection, so the free agent gets
   a player card, and puts them on the free-agent board — public, visible
   to everyone — where presidents can sign them for their team at any
   point in the season.
   - With the Riot API on, the Riot ID must exist and play on BR at once;
     without it, ingest checks it after approval. Either way ingest links
     the account only after approval: an unproven registration never holds
     a Riot account the real owner's player may need.
   - **Proof (the user, 2026-12-06):** a pending registration runs the
     same icon check as a claim (`POST /api/free-agents/icon` and
     `/verify`, against the account the registration resolved); a match
     marks it proven for the admin, who still approves — the check never
     approves a registration by itself.
   - A known player with the same Riot account is reused, nickname
     included, unless they are on a team this season, linked to another
     user or registered by someone else this season. Otherwise a new
     player is created, and the nickname must be free.
   - One registration per user and season; a rejected one can be sent
     again. A user linked to a player, or with a pending claim, cannot
     register.
   - Rejecting a registration that created its player releases that
     player's Riot ID, and a new registration or player may take its
     nickname. While the competition is running
   (from the first stage's Monday to the end of the final's week) a
   signing stays pending until an admin approves it; before or after
   that, the president's signing is final.
4. **Team application:** a signed-in user can apply as the captain of a
   new team, bringing their players: team tag, name and color (the team
   color rule applies), and each player's Riot ID (BR) and position. The
   whole application stays **pending** until an admin approves it — any
   entry into the league needs an admin. On approval the team exists, the
   applicant is its president, and its players are approved (data
   collection starts). Players link their Discord later by claiming
   themselves.
   - Tag: 2–5 letters or digits, free this season (teams and pending or
     approved applications). Name: 2–32 characters.
   - 1 to 10 players: top, jungle, mid, bot and support at most once
     each, the rest substitutes. The team may be incomplete (the user,
     2026-12-06: "pode entrar sem o time estar completo"): the president
     completes it later, proposing players or signing free agents.
     Nicknames and Riot IDs are unique within the application, and no
     player may already be on a team this season. Riot IDs are checked
     for shape only until the team is created.
   - One pending application per user.
   - **No team joins a season in progress** (decided 2026-12-05). Approval
     records the decision; the team plays from the next season, when the
     admin creates it with that season's teams and pairings.
5. An admin approves or rejects pending players, free agents and team
   applications.
6. Riot data (rank, ranked games) is collected **only for approved
   players** — rostered players and approved free agents.
7. An admin can edit a player's data and trigger a refresh of their Riot
   data at any time.

## Linking a Discord account to a player

The join page opens with a four-step tour of the ways in (sign in with
Discord, pick a path, prove it or wait, get your card), the home hero
links to it ("Participar"), and a player's page carries "Reivindicar este
jogador" as its own highlighted block (the user, 2026-12-06: "melhorar a
UX … um tutorial simples").

A player of the season — rostered, or a free agent on the board — signs
in with Discord and claims their player ("this is me"). Two ways to
complete the claim:

1. **Admin approval** — the claim stays pending until an admin approves it.
   An admin may also link a signed-in Discord user to a player directly,
   with no claim from them (Admins tab, "Vincular a jogador"; the user,
   2026-12-06): same rules as a claim, effective at once.
2. **Profile icon check** — the site picks one of the free starter
   profile icons at random; the player sets it in the League client and
   presses "verify"; the server reads the account's current icon from
   Riot (summoner-v4). On a match, **the claim links at once only for a
   rostered player whose Riot account the league registered** (an admin
   or the president entered the Riot ID and ingest linked it; the user,
   2026-12-06: "a prova que pula o admin é só para players cadastrados em
   times com o nick do LoL"). Any other claim — a free agent on the board,
   a rostered player whose Riot ID the claimant supplied — is **proven**
   by the match (`proven`, shown to the admin as "proved the account with
   the icon") and still waits for the admin's approval. The challenge
   expires after a while and a new one can be requested.

- Claimable: a player on this season's players list — an approved roster
  entry or an approved free agent on the board — with no linked Discord
  account. A user has one pending claim at a time, none once linked to a
  player, and none while their free agent registration is pending.
  Several users may claim the same player; approving one claim, either
  way, rejects the others. The claimant can cancel a pending claim.
- The icon check draws one of the starter icons (IDs 0–28) other than the
  account's current one and the live challenges of rival claims on the
  same player — a shared icon would go to whoever verifies first; the
  challenge lasts 15 minutes. It needs the
  Riot API and the player's Riot account linked by ingest; otherwise the
  claim waits for an admin. Each user runs at most 6 Riot checks a
  minute: they share the app rate limit with data collection.
- A rostered player with no Riot ID gives theirs on "this is me"
  (`POST /api/claims` with `riotId`, checked on Riot, not another
  player's): it becomes a Riot ID request by the claimant, shown on the
  claim as `requestedRiotId` and in the admin's claims queue; approving
  the claim writes the Riot ID on the player and starts data collection.
  The icon check is not available meanwhile.
- A player whose Riot ID is missing or still pending cannot use the icon
  check: the claim page says so and points to the team's president (who
  registers it), and the claim can still wait for an admin.

**Unlinking** (decided 2026-12-05). One user per player and one player per
user: once linked, a user cannot claim another player. **Only an admin
unlinks**, after a confirm step that says what follows — in the admin
panel, from either list that shows the link: Rosters, "Unlink" on the row
that shows the user's Discord; or Admins, "Unlink" on the person's row.
Admins lists everyone who signed in with their player, so it reaches the
links no roster shows: an approved free agent on the board, or a player
an admin removed from a team (Remove drops the roster entry, never the
link). There is no self-service unlink: a user linked to the wrong
player, or who now plays on another account, asks an admin (the join
page says so), then claims the other player as usual — icon check or
admin approval.

- Only the link goes. The player keeps their roster entry and position,
  president role, free agent registration, tavern wallet, card and stats;
  the user keeps their requests and their MVP votes.
- A president's own player stays president: the role is the player's, so
  the unlinked user loses the president panel at once, and whoever links
  to the player next presides.
- A free agent's own registration stays approved: the player stays on the
  board, unlinked, and is claimable like any player of the season — the
  same user claims it back through the claim flow. Registering the same
  Riot ID again is refused (`riot_id_taken`, the player exists); the user
  may register another account as a new free agent.
- Unlink then claim the same player again: allowed, through the claim
  flow. Unlinking a player linked to no one is refused (`not_linked`).
- A Riot ID change (a new name or tag in Riot) never needs an unlink: the
  player's Riot account is its PUUID, which stays, and the Discord link is
  to the player, so it holds. An admin's Edit (or a president's Riot ID
  request) updates the name shown; the link stays.
- Every unlink lands in the audit log (admin panel, Activity): which admin
  unlinked which user from which player.

## Results

Admins enter every result by hand — score, winner, walkover — so the
league never depends on the Riot API. If the Tournament API is approved,
game data only enriches stats; it never replaces the admin's result.

Presidents can confirm their series' agreed time and result: once **both**
presidents confirm the same value, it is official at once. An admin only
steps in when they disagree, or to correct it later.

- **Scores:** a played result has the winner on the wins needed (2 in a
  BO3, 3 in a BO5) and the loser below. A walkover puts the team that did
  not show up on 0 and the other on the wins needed; a double walkover
  puts both on 0 (Weekly cycle), regular season only.
- **Agreed times** fall within the stage week, Monday 00:00 to Sunday
  24:00 in the season's timezone, the weekend preferred (Weekly cycle).
- **Corrections:** recording a result again replaces it; an admin can also
  remove it. A playoff result keeps the teams that played it: a later
  correction elsewhere never moves it to another team.
- **Late corrections** (decided 2026-12-05, default, adjustable): once a
  playoff series has a result, the bracket stands. The first playoff
  result stores the sides the standings give at that moment — the
  semifinal's 2nd and 3rd and the final's 1st; a later regular season
  correction changes the standings, never these sides, and played playoff
  results stay. The final's other side is the semifinal's winner: it
  follows a semifinal correction until the final has a result, which
  stores it, and removing the final's result releases it again. Before
  the first playoff result the sides follow the corrected standings.
  Removing the last playoff result releases the whole bracket.
- **Presidents' words:** a president confirms a time or a played score
  for their own series — never a walkover, never a series that already has
  a result. A new word replaces their earlier one. The other president's
  identical word makes it official at once and clears both; different
  words wait for an admin, and any admin decision on that time or result
  clears the words. A result, however it is recorded, clears every word
  on the series, its time's too. The words on a playoff series reach both
  sides the bracket gives it, before any result stores them.

## Panels

The admin panel (`/admin`) and the president panel (`/painel`). Code:
`internal/league/admin.go` (series, confirmations, audit),
`internal/accounts/rosters.go` (rosters, Riot IDs, signings),
`internal/api/admin.go` and `president.go`; UI: `web/src/admin`.

- **President:** the user linked to the player who holds a team's approved
  president entry this season. One per team; an admin sets it.
- **Rosters:** a player is on at most one team per season, pending entries
  included. Each starting position (top to support) is held once per
  roster; substitutes repeat. Giving a player a starting position another
  holds swaps the two in one write. An admin adds a player by Riot ID (approved
  at once) and removes one; a president proposes one (pending). A known
  player with the same Riot account is reused, nickname kept. Rejecting or
  withdrawing a proposal deletes the player too when nothing else refers
  to them (no row of another table — entry, registration, claim, ballot,
  tavern ledger —, no user, no Riot data), so the nickname is free again. Removing a signed free agent puts them back on
  the board.
- **Riot IDs:** a president's Riot ID for a player of their roster waits
  for an admin and replaces that player's earlier pending one; approving
  writes it on the player (with the PUUID when the Riot API checked it).
  An admin edits a player's nickname and Riot ID directly.
- **Signings:** a president signs a player on the free agent board, one
  pending signing per player. The signed player joins the roster with the
  position to be set, and leaves the board (`signed`).
- **Releases (the user, 2026-12-06):** a president asks an admin to drop
  a player from their own roster (`POST /api/president/releases
  {playerId}`, `DELETE /api/president/releases/{id}` to withdraw; never
  the president's own entry, one pending request per player); the admin
  approves (`/api/admin/releases/{id}/approve`: the entry goes as an
  admin's removal does, a signed free agent back on the board) or
  rejects. Audited as `release.request|cancel|approve|reject`.
- **Trades (the user, 2026-12-06):** a president offers one of their
  players for a player of another team (`POST /api/president/trades
  {playerId, toTeamId, forPlayerId}`; neither a president, each player
  in one trade at a time and in no pending release), **with Krakens on
  top if they like** (`krakens`, 0–100,000, from the offering president's
  own wallet; the user, 2026-12-09: "incluir na troca oferta de Krakens,
  de quem envia a proposta"): held as the offer goes out (409
  `not_enough_krakens` past the wallet; a `trade` ledger row), paid to the
  other team's president when an admin approves, given back on a no, a
  cancel or a rejection — each in the same transaction as the trade's
  change (migration 0030). The other
  president accepts or declines (`POST /api/president/trades/{id}/accept
  |decline`); the offering one may cancel while the admin has not
  decided. An accepted trade waits for the admin
  (`/api/admin/trades/{id}/approve|reject`): approval swaps the two
  players, each keeping their position where free on the new team, else
  with none; pending Riot ID requests for them are cancelled. Audited as
  `trade.offer|accept|decline|cancel|approve|reject`. Errors: 400
  `invalid_krakens`, 409 `not_enough_krakens`/`no_president`, 404
  `release_not_found`/`trade_not_found`/`not_on_roster`/`team_not_found`,
  409 `release_pending`/`trade_pending`/`president_entry`/`not_pending`,
  400 `same_team`.
- **Refresh (guarded, the user, 2026-12-06):** one refresh runs at a
  time (409 `refresh_busy` meanwhile), a player refreshed in the last 5
  minutes waits (429 `refresh_cooldown`, whatever the last outcome), and
  one refresh fetches at most 20 matches and 10 timelines — the rest
  comes with the next collection run (`complete: false`). The app's Riot
  budget (100 requests per 2 minutes) stays shared with the collection
  run rather than burnt by clicks.
- **Refresh:** an admin collects one approved player's Riot data at once —
  account link, rank, new matches — for up to 12 s; the next collection
  run finishes what is left. It shares the collector's Riot client and
  rate limits.
- **Admins:** the admin panel's Admins tab lists the root and granted
  admins and grants or revokes admin (Roles; API in docs/auth.md, Roles).
- **Audit:** every write from either panel is logged with who, what, when
  and the values written; the admin panel shows the latest 200.
- A result written from a panel brings the MVP polls up to date at once.

API: every route needs a signed-in user, same origin and a JSON body on
writes — the team image upload sends its PNG (docs/auth.md). Admin routes answer 403 `forbidden` to others;
president routes 403 `not_president`. Writes answer 204 unless noted.

| Endpoint | Answer |
|---|---|
| `GET /api/admin/queue` | `{claims, freeAgents, teamApplications, signings, proposals, riotIds, confirmations}`: everything pending, with who asked |
| `GET /api/admin/rosters` | `{rosters: [{team, players}]}`: every entry, pending ones included |
| `GET /api/admin/audit` | `{entries}`, newest first |
| `POST /api/admin/{claims,free-agents,team-applications,signings,riot-ids}/{id}/{approve,reject}` | decides one (a free agent by player id) |
| `PUT /api/admin/series/{id}/schedule` `{scheduledAt}` | sets the agreed time; `null` clears it |
| `PUT /api/admin/series/{id}/result` `{scoreA, scoreB}`, `{forfeit}` or `{doubleWalkover: true}` | records or corrects the result; `DELETE` removes it |
| `PUT /api/admin/stages/{id}/pairings` `{series, confirmRepeat}` | a regular season round's series: [Changing a round's pairings](#season-202627-calendar-seed) |
| `POST /api/admin/teams/{id}/players` `{nickname, riotId, position}` | 201 the roster entry |
| `DELETE /api/admin/teams/{id}/players/{player}` | removes the player from the team |
| `POST /api/admin/teams/{id}/players/{player}/{approve,reject}` | decides a president's proposal |
| `PUT /api/admin/teams/{id}/positions` `{positions: {playerId: position}}` | `""` unsets one |
| `PUT /api/admin/teams/{id}/president` `{playerId}` | `0` leaves the team without one |
| `PUT /api/admin/teams/{id}/logo`, the PNG itself as `image/png` | sets the team's image (Team images, above); `DELETE` removes it |
| `PUT /api/admin/players/{id}/image`, the PNG itself as `image/png` | sets the player's card image (Card images, above); `DELETE` removes it |
| `GET /api/admin/team-applications`, `POST /api/admin/teams`, `PATCH /api/admin/teams/{id}`, `POST /api/admin/teams/{id}/remove` | the season's teams: [Managing teams](#season-202627-calendar-seed) |
| `PATCH /api/admin/players/{id}` `{nickname, riotId}` | `""` removes the Riot ID |
| `POST /api/admin/players/{id}/refresh` | 200 `{linked, ranks, matchIds, matches, complete}` |
| `GET /api/admin/series/{id}/games`, `PUT …/games/{n}/scoreboard`, `PUT …/games/{n}/match`, `DELETE …/games/{n}`, `GET /api/admin/champions` | a series' championship games: [Championship games](#championship-games) |
| `GET /api/president` | `{team: {team, players}, confirmations, signings, competitionRunning}` |
| `PUT /api/president/series/{id}/schedule` `{scheduledAt}` | 200 `{official}` |
| `PUT /api/president/series/{id}/result` `{scoreA, scoreB}` | 200 `{official}` |
| `PUT /api/president/positions` `{positions}` | as the admin's |
| `POST /api/president/players` `{nickname, riotId, position}` | 201 the pending entry; `DELETE /api/president/players/{player}` withdraws it |
| `PUT /api/president/players/{player}/riot-id` `{riotId}` | 201 the pending request |
| `POST /api/president/signings` `{playerId}` | 201 the signing, `pending` or `approved`; `DELETE /api/president/signings/{id}` cancels a pending one |

Errors, on top of the auth and accounts ones (docs/auth.md): 400
`invalid_series_id`, `invalid_team_id`, `invalid_player_id`,
`invalid_signing_id`, `invalid_request_id`, `invalid_application_id`,
`outside_week`, `invalid_score`, `not_in_series`, `invalid_image` (not a
PNG that decodes whole, over 512 KB or over 512×512), `invalid_disposition`
(Managing teams); 403 `not_president`;
404 `series_not_found`, `team_not_found`, `not_on_roster`,
`request_not_found`, `signing_not_found`; 409 `sides_undecided`,
`result_recorded`, `needs_winner` (a double walkover on a playoff
series), `entry_pending` (a pending player can't preside),
`not_free_agent`, `signing_pending`, `not_collected` (refresh of a player
whose data is not collected), `season_started`, `team_withdrawn` (Managing
teams); 429 `slow_down`; 503 `riot_unavailable`
(refresh without the Riot API, or the key rejected).

## MVP

Results open and void the polls: admins run them (Roles) only through
the results they enter, correct or remove — there is no separate poll
control. Code: `internal/mvp`.

- Scopes, and when a poll opens:
  - **Series:** once it has a result. A walkover gets no poll — nobody
    played. The semifinal and the final are one series each, so their
    series poll is the stage's.
  - **Round** (regular season): once all its series have results, if at
    least one was played.
  - **Season:** once the final has a result. A data-driven season MVP
    needs championship game stats, so the Riot Tournament API; until it
    is approved the season MVP is a vote too.
- Polls are brought up to date before every read and vote, so a poll
  opens the first time the site looks after its subject qualifies.
  Saving a result brings them up to date too, so a removed result voids
  its poll (Corrections) before the series' real result comes in.
- **Candidates:** the players who took part. Only championship game data
  (Riot Tournament API) shows who took part; until it is approved, the
  ballot is the approved roster entries of the teams that played, as
  they stand when the poll opens: both teams of a series, the teams of a
  round's played series, every team for the season. Substitutes who sat
  out are on it too; whether to leave them out is not decided yet. Later
  roster changes leave the ballot alone.
- Any signed-in user votes, once per poll, and can change the vote while
  the poll is open. Voting for yourself is allowed.
- A poll closes 48 h after it opens. Until then nobody sees counts, only
  their own vote. Once closed, every candidate's votes show, and the
  winners: the most voted, ties included; no winner without votes.
- **Corrections:** a correction that keeps an open poll's teams — a new
  score, even another winner — leaves it alone. Any other voids it: the
  result removed or turned into a walkover, a round's played teams
  changed, playoff sides moved by a late regular season correction. A
  void poll disappears with its votes, and a new poll with a fresh 48 h
  opens if the subject still qualifies. A closed poll is final, even when
  its teams change, until its subject loses its result: a series' result
  removed or turned into a walkover, a round with a series back to no
  result or with none played, the final's result removed. Such a result
  was likely a mistake, so the closed poll is void too, and the subject
  gets a fresh poll once it qualifies again. A regular season correction
  that leaves the playoff sides unknown does not void a closed playoff
  poll: the series still has its result.

API (JSON shapes: `mvp.Poll`, `mvp.PollDetail`):

| Endpoint | Answer |
|---|---|
| `GET /api/mvp/polls` | `{polls}`: the current season's polls, open ones closing soonest first, then closed ones newest first; `myVote` when signed in, `result` once closed |
| `GET /api/mvp/polls/{id}` | the poll and its `candidates` (votes once closed); 404 `poll_not_found` for an unknown or void poll; 400 `invalid_poll_id` |
| `POST /api/mvp/polls/{id}/vote` | `{playerId}`, signed in: 200 with the poll; 409 `poll_closed`; 400 `not_a_candidate`, `invalid_body` or `invalid_poll_id`; 404 `poll_not_found` |

## Player cards

Decided on 2026-12-04; scoring v2 on 2026-12-05. Data and formulas:
docs/riot_data.md ("Card formulas", and "Card scoring v2", the spec of
every number below).

- **Front:** position, team, main champion art with the **Nota Rakuzan**
  in its corner (below), nickname, Riot ID, official solo/duo rank, KDA,
  CS/min, win rate.
- **Back:** the radar with two series on one scale — ranked ("Solo/duo")
  and championship ("Campeonato") —, top champions, positive highlights,
  and a "Mais detalhes" button to the details panel (below).
- **Games used:** ranked solo/duo in the 2026 season. The match list only
  reaches back to 2026-02-22 (and the horizon moves), so ingestion runs
  continuously and keeps everything; season wins and losses come from the
  rank endpoint, which covers the whole season.
- **Flex fallback:** below the minimum solo/duo games, the card uses ranked
  flex instead and says so.
- **League games** (revised 2026-12-05): championship games never blend
  into the ranked series. They feed their own radar series and the Nota
  Rakuzan, and enter as described in
  [Championship games](#championship-games) — a scoreboard an admin types
  now, a Riot match once tournament codes exist.
- **Radar axes (nine):** Fighting, Damage, Survival, Farming (CS per
  minute; does not apply to support), Gold (gold per minute — its own
  axis, the user 2026-12-05: "vamos adicionar um eixo de ouro e deixar
  ouro separado"), Vision, Early game, Precision (skillshots hit) and
  Evasion (skillshots dodged). A true
  skillshot hit rate is not possible: the API counts hits, not
  skillshots thrown. In v2 Precision is skillshots hit on champions per
  minute only; Early game, Precision and Evasion need Riot game data, so
  the championship series leaves them empty while its games are typed.
- **Scales in v2 — decided by the user on 2026-12-05, binding for the
  card scoring v2 spec:** every axis is 1–99 (ranked: the median of the
  player's games; championship: the mean), and each axis takes its 99
  from one of two kinds of reference, chosen per axis and written in the
  spec:
  - **Standard axes** — metrics that mean the same for everyone (farming:
    CS per minute; gold, damage and vision per minute; deaths): fixed
    anchors, 99 at the excellence reference (e.g. pro-level CS per
    minute for the position). These axes are not relative to the league's
    players, in either view.
  - **League-referenced axes** — metrics too champion- and
    role-dependent for a universal 99, starting with **Precision** and
    **Evasion**: scored against the league's own general statistics (the
    distribution of the championship's players). Precision counts **hits
    only** (skillshots that hit champions, per minute) — never abilities
    cast, because junglers spend cheap spells on camps and minions and
    casts say nothing about aim. Evasion counts skillshots dodged.
  - **The overall rating** 0–99 is the one number that weighs the player
    against the other league players at the same position (anchored so a
    weak league player still reads around 55 and 99 is the excellence
    reference). The league weighting lives only there: a standard axis
    shows the player's real level against the game's excellence, never
    lifted or lowered by how the league compares.
  - **Standard axes show the real value** beside the score (e.g. "Farm 58
    · 6.3 CS/min") on the radar and in its tooltip, so the score reads
    honestly.
  - **Most other axes are league-referenced with an excellence ceiling**
    (the user, 2026-12-05): the spec weighs the data we can collect and
    compensates for the league's level, so the low end comes from the
    league's distribution (a weak league player is not a 20) — but **99 is
    kept for the excellence target** of the metric, set per axis. The
    league's best is not a 99 just for being the best: if they are below
    the target, they score below 99. In short, per axis: floor from the
    league, 99 at max(excellence target) — clamped.
  - **One great game never makes a 99:** each axis needs a minimum of
    games to show, and the player's value is shrunk toward the position's
    league mean until their games add up (e.g. a prior worth ~5 games: one
    game weighs about 1/6, fifteen games mostly their own); while an axis
    rests on few games the card says the sample is small. The spec fixes
    the minimums and the prior per view (ranked has many games;
    championship few).
  - **Per axis, the spec states** its metrics (only what we can collect),
    whether it is standard or league-referenced, its excellence target,
    its minimum games, and the one-line explanation its tooltip shows.
  The v1 line below is superseded.
- **What a 99 is in practice — the user's anchors (2026-12-05, binding;
  the spec maps each axis between its floor and these values):**
  - **Farming (CS per minute) — calibrated per role, the user 2026-12-05
    (supersedes the earlier "99 only at 11 CS/min" lane anchors):** mixing
    roles without normalization squeezes junglers into the middle and
    supports to the bottom, so each 1–99 reads like the share of players
    of the same role you outfarmed. The user's table (ranked aggregates):

    | Score | Bot (ADC) | Mid / Top | Jungle |
    |---|---|---|---|
    | 95–99 elite | 9.5+ CS/min | 8.8–9.2+ | 7.5–8.2+ |
    | 80–94 very good | 8.5–9.4 | 7.8–8.7 | 6.8–7.4 |
    | 50–79 solid | 7.2–8.4 | 6.5–7.7 | 5.8–6.7 |
    | 25–49 below average | 5.8–7.1 | 5.2–6.4 | 4.8–5.7 |
    | 1–24 critical | < 5.8 | < 5.2 | < 4.8 |

    Knots (score ← CS/min), piecewise linear, clamped: bot 1 ← 2.9, 25 ←
    5.8, 50 ← 7.2, 80 ← 8.5, 95 ← 9.5, 99 ← 10.0; mid and top 1 ← 2.6,
    25 ← 5.2, 50 ← 6.5, 80 ← 7.8, 95 ← 8.8, 99 ← 9.2; jungle 1 ← 2.4,
    25 ← 4.8, 50 ← 5.8, 80 ← 6.8, 95 ← 7.5, 99 ← 8.2 (a jungler at 7.5
    equals a bot at 9.5: camps give fixed CS on fixed respawns). The 99
    knot of the open "9.5+" / "9.2+" / "8.2+" bands is the band's top end,
    chosen by the main session. Same knots in both views (ranked median,
    championship mean). **Support:** its farming axis is shown too (the user, 2026-12-05, reversing the earlier rule: "no caso do sup pode deixar farm, não tira não, só mostra mesmo, tem problema não ser baixo"), on the mid/top knots — low by the role's nature, and that is fine; it keeps no weight in the support's Nota Rakuzan, and a support's economy still reads best on the Gold axis.
  - **Precision ignores games without a hit** (the user, 2026-12-05: "se
    tiver 0 em um game é porque o champ não teve, então desconsidera para o
    cálculo da métrica de precisão, considere só os jogos que têm, mesmo que
    sejam poucos"): a game with zero skillshots hit is left out — the
    champion had none to land — and every game with at least one hit
    counts, however few; the shrinkage and the small-sample flag handle a
    short list. No share-of-games threshold. The league reference for
    precision counts games with hits only, too.
  - **Per-role views** (the user, 2026-12-05): the players page can group
    the cards by the role played in championship games instead of by
    team, and a player's metrics can be filtered by role — ranked: roles
    with 15+ games (the user, 2026-12-05); championship: any role — each role on its own anchors
    (docs/players.md, Per-role views).
  - **Game length:** short games (under ~18 minutes) lower everyone's
    CS/min (the first minutes have no minions, then the first clear), so
    each game's CS/min is first adjusted to a game of typical length with
    the role's reference curve (expected CS/min by game length, 5-minute
    buckets, from the reference population, kept in the benchmarks file),
    then scored on the knots above. The ideal the user cited — each
    champion's own history at that role and minute — needs far more games
    per champion than we have; it is a later refinement.
  - **Per-champion view** (the user, 2026-12-05: "deixa a pessoa ver a
    performance do jogador na ranked por champion mas aí só os que têm 10
    games ou mais, e no camp pode ver anyway, não precisa de 10 games com
    o champ"): "Mais detalhes" can be filtered to one champion, counted
    and measured at the position the player played it most at. Ranked:
    only champions with 10 or more of the player's ranked games (the card
    queue) at that position are offered. Championship: every champion the
    player played, whatever the count. The filtered view recomputes the
    groups from that champion's games at that position only, against
    that position's reference (docs/players.md, Per-champion view).
- **Scale (v1), superseded by v2:** each axis is 0–100, the player's
  percentile among league players at the same position. With ~6 players
  per position the scale is coarse by design.
- **Overall rating — "No overall rating" reversed by the user on
  2026-12-05.** v1 had none, because Riot forbids alternatives to its
  ranked system. The card now carries one, the **Nota Rakuzan**, computed
  **only from championship games** among league players, so it is the
  league's own score of its own tournament, not an alternative ladder.
  Riot allows exactly that: "Leaderboards or rankings based off of a third
  party platform's community tournaments or challenges that would not
  reasonably be interpreted as official are allowed" (Riot's developer
  policies, help-center version). It stays allowed only while it is
  labelled as the league's (never Elo, MMR, tier or rank, no Riot tier
  names or emblems, a caption saying it is not Riot's), never reads a
  ranked game, and the ranked axes are never averaged into a number of
  their own. Wording and quotes: docs/riot_data.md, Riot policy
  constraints.
- **Decisions of 2026-12-05 for v2** (each with the options it beat:
  docs/riot_data.md, Card scoring v2 → Decisions):
  - **One scale, two radar series.** Per metric and position, three knots
    — floor = 30, typical = 60, excellence = 99 (CS/min: the per-role
    knots above) — the same for the ranked and the championship series,
    so they overlay. Neither series is compared with league
    players, and neither moves when another player plays.
  - **Standard axes:** Damage, Survival, Farming, Gold and Vision — every knot
    fixed by hand. **League-referenced axes:** Fighting, Early game,
    Precision and Evasion — floor and typical from the league's
    distribution, the anonymous players of the league players' own ranked
    lobbies (league players excluded, regenerated between seasons only),
    and excellence at the metric's target.
  - **Excellence targets:** the pro average for organisation metrics
    (kill participation, CS at 10, vision), the top of solo queue for
    tempo metrics (damage, gold, deaths), the user's CS/min anchors, a
    derived rule where no outside benchmark exists.
  - **Nota Rakuzan:** from the scoreboard stats of championship games at
    the player's league position; per stat, the lowest level among the
    league's players at that position reads 55 and excellence reads 99;
    then weights per position (Early game, Precision and Evasion weigh
    0). It shows from 3 games once 3 players at the position have 3,
    tagged "provisional" until 6.
  - **Evasion stays** although players barely differ on it (weight 0 in
    the Nota Rakuzan); an Objectives axis is ready to replace it if the
    league wants.
- **Minimum and shrinkage:** a ranked axis needs 15 games per metric
  (`small` below 30); a championship axis 3 games (`small` below 6). Below
  the minimum the axis shows "not enough data". Each value leans toward
  the position's typical value (ranked) or the league's mean at the
  position (championship) with a strength measured per metric — a prior
  worth 2 to 8 games.
- **Details ("Mais detalhes"):** every collected stat, in the groups the
  user listed (combat, damage, survival, team, farm, vision, objectives,
  early game, and the timeline's gold curve, lane differences and kill /
  death map), for ranked and championship games, each beside the typical
  value at the position. The game list shows the latest ranked games and
  the championship games played; a later stats hub reuses it, on its own
  route and not inside the tavern (Riot bans betting functionality in API
  products).
- Highlights are positive only, and behavior flags are never shown.

### Championship games

Decided 2026-12-05. Riot's API does not give our key custom games, so
championship game stats come from the admin. They feed the championship
radar series and the Nota Rakuzan only; **a game never changes the series
result**, which stays the admin's and the presidents' (Results).

- **Now — a typed scoreboard:** an admin enters each game from the
  post-game screen: blue side, winner, duration, and per player
  champion, position, K/D/A, CS, gold, damage to champions and vision
  score. Kill participation and damage share are computed from the ten
  lines.
- **Game files (decided 2026-12-06, permanent):** while no key reads the
  league's custom games — and after, as the fallback when the Tournament
  API fails — the captain exports the series' games from the LoL client
  with the site's script, pasted in PowerShell with the client open
  (`irm https://rakuzanleague.site/ferramentas/exportar-partidas.txt | iex`;
  `web/public/ferramentas/exportar-partidas.txt`): it lists the custom
  games among the account's last 20 (when, how long, champion, result),
  the captain picks the series' games and it saves them as files numbered
  game 1, 2, 3 in the order played (the client's own match history, which
  has plain custom games — no tournament code needed; replay files lost
  their stats in patch 13.20; one game at a time from the repository's
  `tools/eog` until 2026-12-12) — and sends them to an admin, who drops
  each on its game in the series editor. The server reads the client's match JSON (or a match-v5
  detail), maps the ten Riot IDs (or PUUIDs) to the two approved rosters
  — case-insensitively, the lanes settled per team from what the file
  says reliably (2026-12-13: a custom game's lane and role are Riot's guess
  from where the player stood, and the first files had a Teleport top
  laner at JUNGLE): match-v5's declared teamPosition when all five have
  one; else first the role quest — the lane quest's item each player holds
  (`roleBoundItem`; "cada rota tem sua missão", the user), when one player
  alone in the team holds a lane's — then Smite is the jungle, the support role (else the fewest
  minions) the support, the file's guess for top, mid and bot where one
  player alone has it, then Teleport top, Heal or Barrier bot, the rest by
  elimination; the roster's lane, then the one the team has left, only
  for a clash. A file whose UTF-8 was read as Latin-1 and
  written back ("BulhÃµes", the export script under Windows PowerShell
  5.1 until 2026-12-13) is repaired before reading — and shows the scoreboard with any problem (a Riot ID on
  neither roster, a side with both teams, two players at one lane, not
  ten players, a bad duration) before the admin confirms; it is stored as
  a typed scoreboard and the file is never kept. The typed form stays.
- **Later — a Riot match:** once tournament codes exist (a Production key),
  an admin attaches the game's match ID (or the code's callback does). Its
  full stats then fill the card, the details panel and the game's
  timeline, and it replaces a typed scoreboard of the same number.
- **Valid game:** the series has a played result (not a walkover); the
  game number is within the games played; ten players, five per team,
  each position once per team, each on that team's approved roster this
  season (substitutes included) or a stand-in an admin marked so — a
  registered player on neither team's roster (`series_game_players.stand_in`,
  migration 0031; the game file names them as `stand_in` problems until
  the admin ticks the confirmation, `?standIns=1`); duration 10 to 90 minutes; after the
  write, no team has more game wins than its series score. A correction
  that later breaks this leaves the games, ignored by the card, until an
  admin fixes them.
- **Consent:** the join and claim pages say that championship game stats
  are public on the site.
- Every write is in the audit log (`series.game.scoreboard`,
  `series.game.file`, `series.game.match`, `series.game.delete`). Presidents typing their own
  lines, with the other president confirming, is a follow-up.

API (the first route is public; the others admin only, same origin, JSON
body; `SeriesGame` below):

| Endpoint | Answer |
|---|---|
| `GET /api/series/{id}/games` | `{games: [SeriesGame], standoutsHidden: "poll_open" \| null}`, by number — the game page (docs/players.md, Stats views); the season's `series[].games` counts them; each game adds `standouts: {win: {playerId, score}, loss: {…}} \| null`, withheld while the series' MVP poll is open |
| `GET /api/admin/series/{id}/games` | the same, for the admin panel |
| `PUT /api/admin/series/{id}/games/{n}/scoreboard` | 200 `SeriesGame`; body `{blueTeamId, winnerTeamId, duration, playedAt \| null, players: [{playerId, teamId, position, championId, kills, deaths, assists, cs, gold, damage, visionScore}]}` (10 lines); `playedAt` null takes the series' agreed time, else now |
| `PUT /api/admin/series/{id}/games/{n}/match` | 200 `SeriesGame`; body `{matchId}` — `BR1_<digits>` (prefix in any case) or the digits alone |
| `POST /api/admin/series/{id}/games/{n}/file[?preview=1][&standIns=1]` | body: the game file (the client's match JSON or a match-v5 detail, ≤ 4 MB). 200 `{game: SeriesGame, problems: [{code, riotId, nickname?, teamId?}], saved}` — a `stand_in` problem names a registered player off both rosters and the team they filled in for; `standIns=1` confirms them — with `preview=1` nothing is stored; without it the game is stored when there is no problem, else 409 `game_file_mismatch` with the problems. 400 `invalid_game_file` when the body is not a match |
| `DELETE /api/admin/series/{id}/games/{n}` | 204 |
| `GET /api/admin/champions` | `{champions: [{key: 266, id: "Aatrox", name: "Aatrox"}]}`, from the embedded Data Dragon list, for the scoreboard's picker |

`SeriesGame` = `{number, source: "manual" | "riot", matchId | null,
blueTeamId, winnerTeamId, duration, playedAt, players: [{playerId,
nickname, teamId, position, champion: {id, name}, kills, deaths, assists,
cs, gold, damage, visionScore, killParticipation | null, damageShare |
null, standIn}]}` — the two shares in percent with one decimal; `standIn`
a line that filled in for the team off its roster.

Errors: 400 `invalid_series_id`, `invalid_game_number` (outside 1 to the
series' best-of), `invalid_body`, `invalid_scoreboard`,
`invalid_match_id`, `invalid_game_file`; 404 `series_not_found`, `game_not_found` (delete),
`not_on_roster`, `match_not_found` (also what a plain custom game
answers); 409 `sides_undecided`, `series_not_played`, `game_out_of_range`,
`winner_mismatch`, `match_attached` (the match is on another game),
`match_not_custom`, `match_incomplete`, `roster_mismatch`; 429
`slow_down`; 503 `riot_unavailable` (the match route only).

## Open questions

None open. The prototype's gaps were answered on 2026-12-05, the first
by the league ("games ideally on the weekend": Weekly cycle) and the rest
as defaults the league can adjust: ranking ties (Format), double no-show
and postponement (Weekly cycle), sides, draft, remakes and substitutes
(Playing a series), late corrections (Results).
