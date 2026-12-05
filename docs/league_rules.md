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
- Ranking: points → head-to-head → game difference.
- Playoffs: 1st goes straight to the final; 2nd vs 3rd in the semifinal;
  4th–6th are eliminated. Semifinal and final are best of 5 (BO5).
- Playoff slots fill once all 15 regular season series are closed.

## Weekly cycle

Each round, and each playoff stage, is one week, Monday to Sunday.

1. Monday to Friday: the team presidents agree on a time for the series.
2. If they agreed on a time, the series is played then — not on the
   weekend.
3. If they did not, the series is mandatory on Saturday or Sunday.
4. A team that does not show up on the mandatory weekend loses by
   walkover: 2–0 in a BO3, 3–0 in a BO5. A walkover counts in the game
   difference like any other result.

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
- `finished` / `walkover`: closed.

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

## Roles

Everyone signs in with Discord. Admins are an allowlist of Discord
accounts.

| Role | Who | Can |
|---|---|---|
| Admin | Organizers | Everything: seasons, teams, rosters, calendar, results, walkovers, corrections, MVP polls |
| President | One per team | Confirm their series' agreed time and results; set each player's position; register their players' Riot IDs; propose new players |
| Player | Rostered, Riot account linked | Has a profile and a stat card |
| Free agent | Any signed-in user who registers a Riot ID | Once approved: has a player card and is listed on the free-agent board for presidents to sign |
| Voter | Any signed-in user | Vote in MVP polls |

Positions: Top, Jungle, Mid, Bot, Support, Substitute.

## Player registration

1. An admin adds a player to a team directly; the player is approved.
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
   - 5 to 10 players: top, jungle, mid, bot and support once each, the
     rest substitutes. Nicknames and Riot IDs are unique within the
     application, and no player may already be on a team this season.
     Riot IDs are checked for shape only until the team is created.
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

A rostered player signs in with Discord and claims their player ("this is
me"). Two ways to complete the claim:

1. **Admin approval** — the claim stays pending until an admin approves it.
2. **Profile icon check** — no admin needed. The site picks one of the
   free starter profile icons at random; the player sets it in the League
   client and presses "verify"; the server reads the account's current
   icon from Riot (summoner-v4) and links on a match. The challenge expires
   after a while and a new one can be requested.

- Claimable: a player with an approved roster entry this season and no
  linked Discord account. A user has one pending claim at a time, none
  once linked to a player, and none while their free agent registration
  is pending. Several users may claim the same player; approving one
  claim, either way, rejects the others. The claimant can cancel a
  pending claim.
- The icon check draws one of the starter icons (IDs 0–28) other than the
  account's current one and the live challenges of rival claims on the
  same player — a shared icon would go to whoever verifies first; the
  challenge lasts 15 minutes. It needs the
  Riot API and the player's Riot account linked by ingest; otherwise the
  claim waits for an admin. Each user runs at most 6 Riot checks a
  minute: they share the app rate limit with data collection.
- A player whose Riot ID is missing or still pending cannot use the icon
  check: the claim page says so and points to the team's president (who
  registers it), and the claim can still wait for an admin.

## Results

Admins enter every result by hand — score, winner, walkover — so the
league never depends on the Riot API. If the Tournament API is approved,
game data only enriches stats; it never replaces the admin's result.

Presidents can confirm their series' agreed time and result: once **both**
presidents confirm the same value, it is official at once. An admin only
steps in when they disagree, or to correct it later.

- **Scores:** a played result has the winner on the wins needed (2 in a
  BO3, 3 in a BO5) and the loser below. A walkover puts the team that did
  not show up on 0 and the other on the wins needed.
- **Agreed times** fall within the stage week, Monday 00:00 to Sunday
  24:00 in the season's timezone (open question 1 keeps weekends allowed).
- **Corrections:** recording a result again replaces it; an admin can also
  remove it. A playoff result locks the sides the bracket gave it, so a
  later regular season correction never moves it to another team; removing
  it releases them.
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
- **Refresh:** an admin collects one approved player's Riot data at once —
  account link, rank, new matches — for up to 12 s; the next collection
  run finishes what is left. It shares the collector's Riot client and
  rate limits.
- **Audit:** every write from either panel is logged with who, what, when
  and the values written; the admin panel shows the latest 200.
- A result written from a panel brings the MVP polls up to date at once.

API: every route needs a signed-in user, same origin and a JSON body on
writes (docs/auth.md). Admin routes answer 403 `forbidden` to others;
president routes 403 `not_president`. Writes answer 204 unless noted.

| Endpoint | Answer |
|---|---|
| `GET /api/admin/queue` | `{claims, freeAgents, teamApplications, signings, proposals, riotIds, confirmations}`: everything pending, with who asked |
| `GET /api/admin/rosters` | `{rosters: [{team, players}]}`: every entry, pending ones included |
| `GET /api/admin/audit` | `{entries}`, newest first |
| `POST /api/admin/{claims,free-agents,team-applications,signings,riot-ids}/{id}/{approve,reject}` | decides one (a free agent by player id) |
| `PUT /api/admin/series/{id}/schedule` `{scheduledAt}` | sets the agreed time; `null` clears it |
| `PUT /api/admin/series/{id}/result` `{scoreA, scoreB}` or `{forfeit}` | records or corrects the result; `DELETE` removes it |
| `POST /api/admin/teams/{id}/players` `{nickname, riotId, position}` | 201 the roster entry |
| `DELETE /api/admin/teams/{id}/players/{player}` | removes the player from the team |
| `POST /api/admin/teams/{id}/players/{player}/{approve,reject}` | decides a president's proposal |
| `PUT /api/admin/teams/{id}/positions` `{positions: {playerId: position}}` | `""` unsets one |
| `PUT /api/admin/teams/{id}/president` `{playerId}` | `0` leaves the team without one |
| `PATCH /api/admin/players/{id}` `{nickname, riotId}` | `""` removes the Riot ID |
| `POST /api/admin/players/{id}/refresh` | 200 `{linked, ranks, matchIds, matches, complete}` |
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
`outside_week`, `invalid_score`, `not_in_series`; 403 `not_president`;
404 `series_not_found`, `team_not_found`, `not_on_roster`,
`request_not_found`, `signing_not_found`; 409 `sides_undecided`,
`result_recorded`, `entry_pending` (a pending player can't preside),
`not_free_agent`, `signing_pending`, `not_collected` (refresh of a player
whose data is not collected); 429 `slow_down`; 503 `riot_unavailable`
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

Decided on 2026-12-04. Data and formulas: docs/riot_data.md.

- **Front:** position, team, main champion art, nickname, Riot ID, official
  solo/duo rank, KDA, CS/min, win rate.
- **Back:** radar of attributes, top champions, positive highlights.
- **Games used:** ranked solo/duo in the 2026 season. The match list only
  reaches back to 2026-02-22 (and the horizon moves), so ingestion runs
  continuously and keeps everything; season wins and losses come from the
  rank endpoint, which covers the whole season.
- **Flex fallback:** below the minimum solo/duo games, the card uses ranked
  flex instead and says so.
- **League games:** if the Tournament API is approved, championship games
  blend into the attributes. Otherwise the card is ranked only.
- **Radar axes:** Fighting, Damage, Survival, Farming, Vision, Early game,
  Precision (skillshots hit) and Evasion (skillshots dodged). A true
  skillshot hit rate is not possible: the API counts hits, not
  skillshots thrown.
- **Scale:** each axis is 0–100, the player's percentile among league
  players at the same position. With ~6 players per position the scale is
  coarse by design.
- **No overall rating.** Riot forbids alternatives to its ranked system;
  the only rank shown is the official one.
- **Minimum:** an axis with fewer than 15 games shows "not enough data".
- Highlights are positive only, and behavior flags are never shown.

## Open questions

The prototype is ambiguous or silent on these. Each one needs an answer
before the matching feature is built.

1. **Weekday play:** does "Monday to Friday" mean agreeing on a time or
   playing? Can an agreed time fall on the weekend?
2. **Three-way tie:** is head-to-head a mini-table among all tied teams?
   What breaks a tie that is still level after game difference?
3. **Double no-show:** both teams lose? What score goes into the game
   difference?
4. **Postponement:** who approves it, and what is the reserve day (08/02)
   used for exactly?
5. **Side selection:** who picks blue/red in each game of a series?
6. **Late correction:** if a regular season result changes after the
   playoffs start, what happens to the bracket?
7. **Substitutes:** how many per roster, and must they be registered
   before the series? (Tournament codes accept only registered accounts.)
8. **Remakes:** does a remade game count, and does it reuse the same
   tournament code?
9. **Draft:** standard tournament draft, or fearless?
