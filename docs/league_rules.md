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
| President | One per team | Confirm their series' agreed time and results; set each player's position; propose new players |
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
3. **Free agents:** anyone signs in with Discord and enters their Riot ID
   (BR) — nothing else. The registration stays **pending** until an admin
   approves it. Approval starts the Riot data collection, so the free
   agent gets a player card, and puts them on the free-agent board —
   public, visible to everyone — where presidents can sign them for their
   team at any point in the season. While the competition is running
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

## Results

Admins enter every result by hand — score, winner, walkover — so the
league never depends on the Riot API. If the Tournament API is approved,
game data only enriches stats; it never replaces the admin's result.

Presidents can confirm their series' agreed time and result: once **both**
presidents confirm the same value, it is official at once. An admin only
steps in when they disagree, or to correct it later.

## MVP

- Polls run at several scopes: series, round and season.
- One vote per user per poll. Candidates are the players who took part.
  Voting for yourself is allowed.
- A poll opens when its series or round ends and closes 48 h later.
  Partial results stay hidden; the result shows when the poll closes.
- Season MVP is data-driven, from championship game stats — if the Riot
  Tournament API is approved. Otherwise it falls back to a vote.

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
10. **New teams mid-season:** an approved team application during a running
    season — does the team join the current season (new pairings) or wait
    for the next one?
