# Players and player pages

How the players list and a player's page work together. The player card
is the thread: the same card shows small on the list and grows into the
big card on the player's page. Rules for the card itself:
docs/league_rules.md (Player cards); its look: design-manual (Player card).

## Players page — `/jogadores`

- Replaces "Times" in the nav: Tabela · Jogos · Calendário · Playoffs ·
  Jogadores · Regras. The home "Equipes" section becomes a short teaser
  that links here, its teams in standings order like the Times tab
  (`GET /api/season` lists teams in that order too).
- Two tabs (a segmented control, in the URL so links and Back restore
  them): **Times** and **Free agents** (`?aba=free-agents`).
- **Times**: one group per team, in standings order — header with tag,
  name and president; each team group has an anchor (`#gen`) that other
  pages link to. A team with no approved player yet keeps its group and
  anchor, with a line saying so.
- **Free agents**: approved free agents only (pending ones never show), the
  public board. The first tiles are the two ways into the league, both
  pending until an admin approves: "Quero jogar" (join alone as a free
  agent) and "Inscrever meu time" (apply as a captain with your players —
  docs/league_rules.md, Team application). Pending applications never
  show on the public pages; the applicant sees their own status.
- Each player is a **mini card** — a small version of the card front: the
  main champion's art crop, the team color glow, the position number,
  nickname, solo rank, and KDA / CS/min / win rate. Free agents show a
  "Free agent" chip instead of the team tag; a substitute's position
  reads "Reserva" (the number still shows the lane they play). The whole
  mini card is one link; hover tilts it slightly (pointer devices, no
  reduced motion).
- Search by nickname or Riot ID filters both tabs as you type.

### Compare — `?comparar=<id>,<id>[&visao=campeonato][&funcao=geral|top|…]`

The user, 2026-12-07 (a player's feedback): "um CTA para comparar
cartinhas, no topo". A wide call right under the page's title ("Comparar
cartinhas", two card backs and a VS badge) opens the comparison in place
of the tabs; the state is in the URL, so a link shares it and Back walks
it (`web/src/players/Compare.tsx`). Two **slots** with a VS between them
(each shows the chosen player's thumbnail, name as a link to their page,
team, and "Trocar"); the active slot is filled by tapping a **thumbnail**
(ringed in the team's colour: the card image an admin uploaded, else
the main champion's icon, else the initials; then the nickname) in
a picker with a name search, a **team filter** (the team badges, "Todos"
and free agents) and a **role filter** (five role icons and "Todas": the
player's championship role as the list shows it, `role.position`; the user, 2026-12-07: "escolher pela miniatura",
"filtro por logo do time"); after one pick the picker moves to the empty
slot and closes once both are filled. Then the **role switch** (seven
icon tiles: each one's main role ★, Geral = every role together, or one
lane — `GET /api/players/{id}?position=`; "escolher a role que quer
comparar ou se é overall"), a Ranked / Championship switch, one radar
with both players
(player one in the first series' colour with circles, player two in the
second's with squares; neither drawn behind the other; each label shows
"A·B"), and a table: the role each was measured at, Solo/Duo rank as text, the Nota Rakuzan, the
view's games, and the nine axes, the higher number of each row in bold.
No new API: the list and each player's `GET /api/players/{id}` (the
card's `axes.ranked` / `axes.league`, `ranks.solo`). Neutral wording only
(Riot policy): nothing says who is worse, the note says each score is
the player's own against fixed references.

## Player page — `/jogadores/:id-:slug`

The big card has one face, no flip, the radar on its front (the user,
2026-12-05; design-manual → Player card).

- **Championship first** (the user, 2026-12-13: "deixar essa aba primeiro
  no card quando tiver dados"): a player with championship games opens on
  the championship view (`?visao=` empty), the series switch reads
  Campeonato | Ranqueadas, and `?visao=ranqueadas` keeps the ranked one; a
  player with none opens on ranked as before.
- **Riot-only axes leave the radar** (2026-12-13: "esconder esses eixos
  enquanto não temos API de torneio", "do gráfico da ranked que compara
  camp × ranked também"): Early game, Precision and Evasion come only from
  Riot's own games, which no championship game is until tournament codes;
  while the championship series has none of them, the card's radar — the
  ranked series beside it included — and the championship compare show
  the other six axes (`RIOT_ONLY_AXES`, `radarAxes`). A card with no
  championship series keeps all nine.

- Readable and stable URLs: the id makes it unique, the slug (nickname,
  lowercase, no accents) makes it readable; a wrong slug redirects to the
  right one.
- **Opening it from the list**, the mini card grows into the big card
  (View Transitions API, the card carries the same `view-transition-name`
  on both pages). Without support, or with reduced motion, the page just
  appears.
- Desktop: the big card on the left; on the right, the details:
  team (links back to its group on the players page) or the free agent
  status, solo and flex rank, season record, the full champion list
  (beyond the card's top 3), highlights, and the data note (ranked games
  from the API horizon to today). Phone: the card on top, details below.
- **Moving between players**: previous / next buttons on both sides of the
  card walk through the list the visitor came from (the same team, or the
  free agents), carried in the URL (`?de=gen`). Keyboard ← / →; swipe on
  phones.
- **Back to the list** returns to the same tab, team and scroll position
  (browser history when the visitor came from the list, a link
  otherwise).
- An admin's **provisional grade** (docs/league_rules.md) shows as the
  Nota with the "Provisória" tag while the player has no championship
  game (`overall.status` `admin`, `value` the grade, `position` the
  roster's); the first game replaces it.
- The details column also holds the **Nota Rakuzan** block (the value or
  "–", captioned "Calculada só com jogos da Rakuzan League. Não é ranking
  da Riot nem MMR.") and the "Mais detalhes" button. The data note names
  the fixed references (the benchmark version).
- "Mais detalhes" is linkable: `?detalhes=ranqueadas|campeonato`. Opening
  it pushes a history entry, switching views replaces the URL, closing
  goes back (or drops the parameter when the page opened on it).
- States: no Riot account → the card front with a silhouette and "no Riot
  account linked" (the card still flips to its championship series once
  championship games exist); not enough games → the radar axes say "not
  enough data"; loading → a card skeleton.
- A "copy link" button for sharing.
- **The championship view keeps the column to the championship** (the
  user, 2026-12-06: "quando clica em Camp, não queremos ver nada da
  ranked"): with "Camp" chosen, the ranks, the ranked records, "played
  together", the ranked highlights and the ranked data note are not
  shown; the role strip, tiles, champion table and championship
  highlights stay.
- **Every number explains itself** (asked by the user, 2026-12-05): the
  overall rating, each radar axis, the front's stats and every stat in
  "Mais detalhes" carry an info tooltip (design-manual → Info tooltip)
  saying what it measures and how it is computed, in words written from
  docs/riot_data.md.

## Per-champion view

The ranked and championship views are kept clearly apart (the user,
2026-12-05): an always-visible switch, each view in its radar series
color and named in its summary line, its own champion filter, never one
grid for both — design-manual → Details panel.

"Mais detalhes" takes a champion filter (the user, 2026-12-05: "deixa a
pessoa ver a performance do jogador na ranked por champion mas aí só os
que têm 10 games ou mais, e no camp pode ver anyway").

- **What is offered:** each champion is counted at the position the
  player played it most at (a tie: the first in roster order), among the
  view's games at any position — ranked: the card queue's games;
  championship: this season's games. Ranked offers a champion with 10 or
  more games there, so a picked champion always has 10+ games behind its
  medians and never mixes roles (Vel'Koz with 30 games at mid and 15
  spread over other lanes is offered at mid with 30; 6 at mid and 6 at top
  is not offered); championship offers every champion played, any count.
  A game without a position is left out.
- **What it changes:** the same groups, recomputed from that champion's
  games at that position only, beside that position's reference (ranked:
  the lobby's typical value at the position; championship: the league's
  average there, over every player's lines) — the panel's position
  becomes the champion's. The timeline block: ranked, that champion's
  games at that position among those with a timeline (timelines are
  collected for the latest 10 ranked games, so often none — the block
  says so by name); championship, its attached games. The game list: that
  champion's latest games at that position (ranked: solo and flex, like
  the unfiltered list).
- **UI** (design-manual → Details panel, Champion filter): "Todos" with
  the view's game count, then the champions with icon, name and games,
  most played first — a champion measured at another position than the
  view's says it ("Mid · 30"); an info tip says which champions the view
  offers and why (ranked: under 10 games at one position are left out). In the URL (`?campeao=Velkoz`,
  the Data Dragon id), replaced like the view switch, so a link opens it
  and Back closes the panel; kept when switching views, back to "Todos"
  when the other view does not offer it. The summary line and the game
  list's title name the champion and its position.
- **API:** `GET /api/players/{id}/details` and `…/games` take
  `champion={id}` (Data Dragon id, exact). The details answer adds
  `champion` (`{id, name}` of the filter, null for every champion),
  `champions` (`[{id, name, position, games}]`, the champions offered with
  the position they are measured at and their games there, most played
  first, then by name; always the unfiltered list, `[]` when the view has
  no games) and `minChampionGames` (ranked 10, championship 1); with a
  champion, `games` is its games at its position and `position` that
  position. A champion the view does not offer —
  under its minimum, never played there, or unknown — answers 400
  `too_few_champion_games` on both endpoints.

## Per-role views

Asked by the user, 2026-12-05: "podemos colocar filtro de role nos
jogadores (para ver as cartinhas por role jogada no camp e não por time) e
também podemos filtrar no jogador a role para ver as métricas". After a
look at u.gg, dpm.lol, League of Graphs, OP.GG and Mobalytics the user
picked the ideas below ("pode ser 15, … pode implementar tudo menos o 7"
— the champion-specific reference was left out).

- **Role strip on the player page** (`?funcao=mid`): five fixed rows, top
  to support, each with the role icon, a share bar and "48 jogos · 27V-21D
  · 56%" for the current view. The selected row is outlined; the default
  is the main role. A sixth row, **Geral** (`?funcao=geral`, the API's
  `position=all`; the user, 2026-12-06: "não teria como ter um eixo
  overall?"), is every lane together: each lane with enough games scored
  on its own anchors, the lanes' series combined weighted by games (no
  position, so no anchors in the tips); the Nota Rakuzan, the tiles,
  recent form and Mais detalhes stay per lane (the main one under
  Geral), the champion table reads every lane. A ranked role is offered from
  **15 games** (`minGames`, the same minimum every ranked metric needs —
  no empty radar); a championship role from any game. Rows under the
  minimum are dimmed, not clickable, with an info tooltip (count and
  rule); a role with no games shows 0. On phones it is a five-segment
  strip that never overflows 390px. One control drives the page: the
  radar and the Nota Rakuzan, the headline tiles, Mais detalhes, the
  games list and the champion table all follow `?funcao=`. Inside a
  role the champion filter counts only that role's games (ranked: 10+
  games with the champion there).
- **Funções tab on the players page** (`?aba=funcoes`, anchors `#top`
  `#jungle` `#mid` `#bot` `#support`): mini cards grouped by the role
  played most in championship games this season — else the roster
  position ("by the roster"), else for a free agent the main ranked role
  ("by ranked"); "No role yet" last. Each mini card shows the games, win
  rate and main champion's art **at that role** and a share chip ("Mid ·
  80% do camp", "pelo elenco", "por ranked"); a muted "também: Top 30%"
  line for a second role with a 20%+ share. The card links to the player
  page at `?funcao=<that role>`. Sort "Nome | Nota Rakuzan", Nome by
  default (neutral). The search works here too.
- **Sample size everywhere:** every rate shows its n; the existing
  `small` flag gets a muted low-sample glyph with a tooltip (a design
  manual component).
- **Headline tiles:** four numbers chosen by the role, between the card
  and Mais detalhes, each with the role's typical value as a tick and its
  n — top: laningLead, csPerMin, damageShare, maxCsLead; jungle:
  killParticipation, epicShare, gankKills, csPerMin; mid: damagePerMin,
  laningLead, csPerMin, killParticipation; bot: csPerMin, damageShare,
  goldPerMin, damagePerMin; support: visionPerMin, controlWardsPerMin,
  killParticipation, wardsKilledPerMin. The championship view uses typed
  stats only (killParticipation, damageShare, csPerMin, goldPerMin,
  visionPerMin, deathsPerMin). The list lives once in internal/cards,
  beside the position weights, and the API returns it.
- **References as ticks:** in Mais detalhes each stat's reference is a
  tick on a bar; tapping a radar axis opens its metrics with the floor,
  typical and excellence ticks — from benchmarks.json only. Never draw the
  Nota Rakuzan's league-lowest anchor (with ~6 players per position it
  points at one person).
- **Champion table:** sortable — champion, games, W-L, WR, KDA, CS/min,
  damage/min, KP, % of games leaving lane ahead; it follows the role; a
  row with 10+ ranked games (any count in the championship view) sets the
  champion filter, the others show without a link. No "max deaths".
- **Recent form:** ranked only, the last 20 games at the role against the
  whole season at the role, a neutral delta (no red/green verdict), shown
  from 40+ games at the role; blocks WR, KDA, KP and the role's first
  headline tile.
- **By game length:** ranked only, the same 40+ games; four length bands
  with games, win rate and the role's first headline tile (Stats views,
  item 7).
- **Kept out:** no "Top X%" or position among the role's players from
  ranked data, no autofill or off-role labels, no "worst role" wording,
  no per-champion reference (the user dropped it).
- **API:**
  - `GET /api/players`: each player's `role` = `{position, source:
    "league" | "roster" | "ranked" | null, games, wins, share, champion,
    also}`. `games`, `wins` and `champion` (the most played, `{id, name}`)
    are at that role, in this season's championship games (`league`) or
    the card queue's ranked games (`roster`, `ranked`); `share` is the
    role's percent of those games (null without any); `also` =
    `{position, share}`, the other role with the most of them, from 20%,
    else null. A substitute without championship games takes the ranked
    role, like a free agent. Every field null (games 0): no role yet.
  - `position=` (a lane) on `GET /api/players/{id}`, `…/card`,
    `…/details`, `…/games` and `…/champions`; any other value answers 400
    `invalid_position`. Without it, each view sits at its own position, as
    before (ranked: the axes position; championship: the league
    position): that is the role strip's default row in that view. The
    champion highlights and pentakills read the ranked series' games
    there (every game when no lane has 15); `topChampions` always reads
    every role.
  - The card at a role: both radar series, the highlights and the Nota
    Rakuzan read only that role's games, on that role's anchors (the
    ranked series under 15 games there has every axis
    `not_enough_games`; the championship series at a role without a line
    has 0 games); the Nota's peers are every player with 3+ championship
    games at the position. The card never refuses a role. It adds `roles:
    {ranked: [{position, games, wins}], league: […]}` (five rows, top to
    support, whatever the card's role; ranked counts the card queue),
    `headlines: {ranked: [Headline], league: [Headline]}` (`[]` where the
    view has no game there) and `form: Form | null`. Each radar metric
    also carries `anchors: {floor, typical, excellence}` (the values that
    score 30, 60 and 99 at the series' position, benchmarks.json only).
  - `Headline` = `{key, value | null, unit, agg, games, reference | null,
    small}`: the tile's stat as Mais detalhes computes it over the
    series' games (`key` as listed above; `laningLead` is the details'
    `aheadAfterLaning`, `controlWardsPerMin` a new details stat); `value`
    null under the view's minimum known games (ranked 15, championship
    1); `reference` the details' (lobby typical, or the league's mean
    from 3 players); `small` ranked under 30, championship under 6.
  - `Form` = `{recent: 20, games, blocks: [{key, unit, agg, recent,
    season}]}`, from 40 card-queue games at the role, null below: blocks
    `winRate`, `kda`, `killParticipation`, then the role's first ranked
    tile not among them (jungle: `epicShare`).
  - Details, games and champions at a role: only that role's games; the
    details add `roles` (the view's five rows) and their champion filter
    counts only the role's games. A view with nothing answers its status
    as before (`no_riot_account`, `no_games`), whatever the role; one with
    games but under its minimum at the role — ranked 15, championship 1 —
    answers 400 `too_few_role_games`.
  - `GET /api/players/{id}/champions?view=ranked|league&position=mid`:
    `{view, status, queue, position, games, minChampionGames, champions:
    [{id, name, games, wins, kda, csPerMin, damagePerMin,
    killParticipation, laningLead}]}` — the view's champions at the role
    (or the view's own position), most played first, then by name; values
    as Mais detalhes computes them (null when unknown; `laningLead`: % of
    games leaving lane ahead). A row with `minChampionGames` games (ranked
    10, championship 1) sets the champion filter: the details with the
    table's own `position=` — none in the default view, where the filter
    measures the champion at its most played position — and `champion=`
    (passing the default table's `position` instead answers 400 when that
    lane is under 15 ranked games). Errors as the details.

## Stats views, phase 4

Approved by the user on 2026-12-05 from the references research ("só não
traz build mais usada e gráfico de elo, não preciso, mas pode trazer
gráfico de elos dos últimos 10 anos, tipo por temporada o pico dele,
concordo com o que falou de traria"). Built after the per-role views;
each follows the role strip and the ranked × championship split.

1. **Championship game page** `/jogos/{seriesId}?jogo=n` — **built
   2026-12-06** (design-manual → Game page): the series header (its
   card: teams, score, status, the MVP poll once it exists), one tab per
   game, the game number in the URL; mirrored rows by lane (top vs top
   …): champion, player, K/D/A, KP, damage with a bar, CS, gold, vision;
   team totals, duration, winner, the source (typed or Riot). Fields a
   typed scoreboard lacks read "não registrado", never 0. Each lane row
   shows the end-of-game gold, CS and damage difference against the
   named league opponent (league players in championship games only —
   the one exception to "no other participant's data"). Linked from
   series cards ("Ver os 2 jogos", when `series.games > 0` in
   `/api/season`) and from championship rows in the games list. The
   public read is `GET /api/series/{id}/games` (league_rules.md,
   Championship games).
2. **Records** — **built 2026-12-06** (design-manual → Records): the
   player's ranked records on the player page (most kills, assists,
   damage to champions, gold, best CS/min, highest vision score,
   pentakills — each with the game it was set in: champion, queue, date,
   win or loss; "nas N ranqueadas desde fev/2026") and the league's on
   the players page's Recordes tab (`?aba=recordes`; championship games
   that count only, with the player, team, champion and a link to the
   game page). Positive records only; a tie goes to the latest game.
   APIs: `GET /api/players/{id}/records`, `GET /api/records` (below). A
   record linking to its row in the player's games list waits for the
   games list's pagination (item 8).
3. **Positive badges** — **built 2026-12-06** (design-manual → Badges)
   with the number in the tooltip: on the profile ("Farmador: 8,9
   CS/min · típico 7,1" — a headline tile 15% past the position's typical
   value, 15% under for deaths per minute, never on a small sample; the
   names live in the `badge.tile` locale keys) and per game from what the
   match keeps (`badges` on a game row: Sem mortes, Pentakill, Jogo
   perfeito, Roubo de objetivo, Primeiro sangue; a typed scoreboard knows
   deaths only). No "comeback" badge (needs team gold per minute we do
   not keep).
4. **Lane gold at game end, per game** — **built 2026-12-06**: "+1,2 mil
   vs rota · time +4 mil" under a game row's meta line (`endGold` on the
   row: ranked from the detail stats `laneGoldDiff` / `teamGoldDiff`,
   derived from the match's participants — detailsVersion 2 —, each
   known only when the gold on both sides is; championship from the typed
   lines). Per game only, never averaged across games to compare
   players.
5. **Win and loss standout per championship game** — **built
   2026-12-06**: each line scored against the league's mean at its
   position (kill participation, damage share, CS, gold and vision per
   minute as ratios to the mean, deaths per minute inverted, each capped
   at 3; the score is their mean, 1 = the league's mean there; means need
   3 players with counting lines at the position), the best line of the
   winning side and of the losing side; a gold chip on the lane row and a
   line above the lanes on the game page. Withheld while the series' MVP
   poll is open (`standoutsHidden: "poll_open"`), so the vote is not led;
   shown once it closes, or when the series has no poll.
6. **Played together** — **built 2026-12-06**: league players who queued
   ranked games together on the same team (the stored solo and flex games
   both accounts are in, the latest 400 per pair), on the player page as
   "Jogaram juntos" — shown only when both players opted in (it reveals
   who someone queues with): `players.shares_teammates` (migration 0017),
   set by the player on their own page (`PUT /api/me/settings`
   `{sharesTeammates}`, shown on `GET /api/me` as `settings`), read by
   `GET /api/players/{id}/together`. Never called "duo".
7. **Performance by game length** — **built 2026-12-06** (ranked only,
   from 40 games at the role, like the recent form): `byLength` on the
   card — four bands (under 25, 25–30, 30–35, 35+ minutes) with the
   games, the win rate and the role's first ranked headline tile over
   each, a table under the recent form (design-manual → Role views, By
   game length).
8. **Games list** — **built 2026-12-06**: grouped by day (a day row in the
   season's time zone heads each day's games, the rows show the time),
   compact rows below `md`, and "Mostrar mais (10 de 312)" under the
   list appending the next ten (`offset` and `total` on
   `GET /api/players/{id}/games`).
9. **Series preview lane by lane** — **built 2026-12-06** on the game
   page, above the games (design-manual → Game page): the two rosters'
   starters paired by position, from `GET /api/players` — the Nota
   Rakuzan, the championship games and wins at the role and the main
   champion there (the list's `role` when its source is the
   championship), the official rank as text; never ranked numbers. Never
   on or linked from the tavern's bet screen (the tavern links no series
   page).
10. **Championship stats by role and the championship champion meta** —
    **built 2026-12-06** (design-manual → Championship stats): the
    players page's Campeonato tab (`?aba=campeonato`), `GET
    /api/championship/stats` → `{games, byRole: [{position, lines,
    players, kills, deaths, assists, csPerMin, damagePerMin, goldPerMin,
    visionPerMin, killParticipation}], champions: [{champion, games,
    wins, players, positions: [{position, games}]}]}` over the counting
    lines of the season (the records' games): kills, deaths and assists
    per game, the rates over the lane's total minutes, kill participation
    the mean where known; champions most games first, then by name — the
    page's switch offers by games or by name, never by win rate.
11. **Minute control on the kills/deaths map** — **built 2026-12-06**: a
    minute range (two sliders, from and to) narrowing the map's marks,
    the legend's counts and the zone table (design-manual → Data viz,
    Rift map); the points already carried their minute. Plus a heat map
    switch (the user, 2026-12-06): kills, deaths and assists as blurred
    density cells in their own colors, following the legend's toggles and
    the minute range.
12. **Ranked lane matchups by champion** — **built 2026-12-06**: `GET
    /api/players/{id}/matchups?position=` → `{position, games, minGames,
    matchups: [{champion, games, wins}]}` over the ranked view's games at
    the role (400 `too_few_role_games` as the details), from the lane
    opponent's championId each game keeps (`card_game_details`
    `opponentChampionId`, detailsVersion 3: the other team's player at
    the same position); champions with 5+ games, most games first, then
    by name — never by win rate (an explicit exception to showing an
    opponent's champion; no opponent names). On the player page, ranked
    view, under the champion table.
Not built (the user): the most-used build, an LP/elo chart. **Moved after
the tavern phase** (the user, 2026-12-05 — it needs the production API
key first): a ten-season peak rank history (pre-2026 seasons entered by
the player, 2026 on measured from our rank snapshots, no Riot emblems).

## Links into these pages

- Team names and tags in the standings, series cards and calendar link to
  the team's group on the players page.
- Player names anywhere (rosters, MVP, tavern later) link to the player
  page.

## API

Public, no sign-in. Every number's formula: docs/riot_data.md ("Card
formulas", "Card scoring v2"). Pending players and players outside the
current season answer 404 `player_not_found`; a malformed id 400
`invalid_player_id`; no current season 404 `season_not_found` (the list).
Numbers: percentages 0–100 with one decimal; other real values rounded to
two decimals; scores are integers 1–99; `null` means unknown or not
enough data, never 0. Shapes live in `internal/cards` and
`internal/api/players.go`, mirrored by `web/src/players/api.ts`.

### `GET /api/players`

The players list: `{teams, players}`.

- `teams`: every team of the season in standings order, one with no
  approved player yet too — `{id, tag, name, color, textColor, logoUrl?}`;
  `logoUrl` only when the team has an image (league_rules.md, Team
  images), on these teams, on each player's `team` and on a card's own
  team.
- `players`: every player of the current season, in the teams' order,
  then the free agents: `{id, slug, nickname, riotId | null, team | null,
  president, freeAgent, substitute, linked}` plus the card front —
  `status`, `position`, `queue`, `rank`, `stats`, `mainChampion` (as in
  the card), `overall`, the same `Overall` object as the card's, and
  `radar` — `{view, scores}` for the mini card's small radar: the series
  the big card focuses first (ranked with a value, else the
  championship), its scores in radar order with `null` where the axis
  shows nothing, or `null` when no axis has a value. One request for the
  whole list.

### `GET /api/players/{id}`

The player page: `{slug, president, freeAgent, substitute, card, ranks,
firstGame, minGames}` — `card` is the full card (below); `ranks` `{solo:
Rank | null, flex: Rank | null}`; `firstGame` the oldest game the card
counts (RFC 3339) or null; `minGames` 15, the fewest games a ranked queue
or a ranked metric needs. The champion list moved to
`GET /api/players/{id}/champions` (the champion table).

### `GET /api/players/{id}/card`

The full card alone (`cards.Card`, v2):

```jsonc
{
  "status": "ok" | "no_riot_account" | "not_enough_data",   // about ranked data only
  "player": {"id": 13, "nickname": "Pitbull", "riotId": "pitbull#cat" | null,
             "position": "top" | "jungle" | "mid" | "bot" | "support" | null,
             "team": {"id": 3, "tag": "GEN", "name": "…", "color": "#b8892f", "textColor": "#0c0c0e",
                      "logoUrl": "/api/teams/3/logo?v=…"} | null},   // logoUrl only with an image
  "queue": "solo" | "flex" | null,
  "games": 559,                                    // usable games of the card queue
  "rank": {"tier": "MASTER", "division": "I", "lp": 46, "wins": 433, "losses": 440} | null,
  "stats": {"kda": 2.08 | null, "csPerMin": 6.3 | null, "winRate": 49.6 | null},
  "mainChampion": {"id": "MonkeyKing", "name": "Wukong"} | null,
  "overall": Overall,
  "axes": {
    "benchmark": "2026.1",                         // benchmarks.json version behind both series
    "ranked": AxisSeries | null,                   // null without a Riot account
    "league": AxisSeries | null                    // null with no championship game this season
  },
  "topChampions": [{"id": "Velkoz", "name": "Vel'Koz", "games": 44, "winRate": 45.5, "kda": 2.22}],
  "highlights": [
    {"kind": "axis", "view": "ranked" | "league", "axis": "vision", "value": 92} |
    {"kind": "champion", "champion": {"id", "name"}, "games": 20, "winRate": 65} |
    {"kind": "pentakills", "count": 3}
  ]
}
```

`Overall` — the Nota Rakuzan; championship games only:

```jsonc
{
  "value": 71 | null,          // 55–99; set only when status is provisional or ok
  "status": "no_games" | "few_games" | "few_peers" | "provisional" | "ok",
  "position": "mid" | null,    // the league position: most championship lines this season
  "games": 4,                  // championship games at that position
  "peers": 6                   // players with 3+ games there, self included
}
```

`AxisSeries` — one radar series; every axis key is present, in radar
order (`fighting`, `damage`, `survival`, `farming`, `gold`, `vision`,
`earlyGame`, `precision`, `evasion`) — nine axes, support included (its
farming is scored on the mid/top knots — the user, 2026-12-05):

```jsonc
{
  "games": 200,                // ranked: the axes games; league: games at the league position
  "position": "mid" | null,    // whose anchors score it (ranked: the axes position)
  "values": {
    "farming": {
      "score": 74,                       // 1–99
      "kind": "standard" | "league",     // fixed anchors, or league-referenced low end
      "games": 200,                      // most known games among its counting metrics
      "small": false,                    // ranked: games < 30; league: games < 6
      "metrics": [                       // headline first; real values, before shrinkage
        {"key": "csPerMin", "value": 8.3, "unit": "perMin", "agg": "median", "score": 74}
      ]
    },
    "precision": null
  },
  "missing": {"precision": "few_skillshots"}   // one reason per null axis
}
```

- Metric keys: `killParticipation`, `takedownsPerMin`, `damagePerMin`,
  `damageShare`, `deathsPerMin`, `deadShare`, `csPerMin`, `goldPerMin`,
  `visionPerMin`, `controlWardsPerMin`, `wardsKilledPerMin`, `csAt10`,
  `maxCsLead`, `laningLead`, `skillshotsHitPerMin`,
  `skillshotsDodgedPerMin`, `quickDodgesPerMin`. Units: `perMin`,
  `percent` (shares, and `laningLead` as % of games), `count`. `agg`:
  `median` or `mean`. A metric that does not count (too few games, or not
  scored at the position, like support CS) is left out of `metrics`.
- `missing` reasons: `not_enough_games` (no metric has the minimum),
  `few_skillshots` (precision: no game with a hit — games without a hit are left out, the user 2026-12-05), `no_data`
  (the games hold no such stat — early game, precision and evasion in
  typed championship games), `not_applicable` (the axis does not apply at
  the position — farming for support).
- A `no_riot_account` card still carries `overall` and `axes.league`.
- Axis highlights: 80+ in either series; a league one only on an axis
  that is not `small`.
- Removed from v1: `axesGames`, `axesPeers`, and `axes.ranked` as a plain
  `{axis: number}` map.

### `GET /api/players/{id}/details?view=ranked|league&champion=Velkoz`

The "Mais detalhes" panel. `view` defaults to `ranked`; `champion` (a
Data Dragon id, optional) filters it to one champion — rules:
[Per-champion view](#per-champion-view).

```jsonc
{
  "view": "ranked",
  "status": "ok" | "no_riot_account" | "no_games",  // no_riot_account: ranked view only
  "queue": "solo" | "flex" | null,                  // null on league
  "position": "mid" | null,                         // with a champion: the position it is measured at
  "champion": {"id": "Velkoz", "name": "Vel'Koz"} | null,  // the filter; null: every champion
  "games": 200,                                     // ranked: the axes games; league: games at the league position; with a champion: its games there
  "benchmark": "2026.1",
  "groups": [
    {"key": "combat", "stats": [
      {"key": "killParticipation", "agg": "median", "unit": "percent", "value": 52.1,
       "perGame": null, "games": 198, "reference": 42.9, "axis": "fighting"},
      {"key": "pentaKills", "agg": "total", "unit": "count", "value": 2,
       "perGame": 0.01, "games": 200, "reference": 0.002, "axis": null}
    ]}
  ],
  "timeline": {
    "games": 10,                                     // games with a timeline behind this block
    "goldAt": [{"minute": 5, "value": 1586, "games": 10}],          // minutes 5, 10, 15, 20, 25, 30
    "laneDiff": [{"minute": 10, "gold": -120, "cs": 3.1, "xp": -40, "level": 0.2, "games": 9},
                 {"minute": 15, "gold": 310, "cs": 5.0, "xp": 120, "level": 0.3, "games": 8}],
    "earlyTakedowns": 1.4,                           // per game, before 10:00
    "points": {"kills": [[0.42, 0.61, 7]], "deaths": [[0.55, 0.38, 12]], "assists": []}
  } | null,
  "champions": [{"id": "Velkoz", "name": "Vel'Koz", "position": "mid", "games": 30}],  // offered; never filtered
  "minChampionGames": 10                            // ranked 10, league 1
}
```

- Group keys, in order: `combat`, `damage`, `survival`, `team`, `farm`,
  `vision`, `objectives`, `early`; stat keys and formulas:
  docs/riot_data.md, Details. A stat with no known game and a group with
  no stat are left out.
- `agg`: `median` (ranked) or `mean` (league) for typical values, `mean`,
  `rate` (% of games), `total` (with `perGame`), `ratio`. `unit`:
  `count`, `perMin`, `percent`, `seconds`, `ratio`.
- `reference`: ranked — the lobby's typical value at the position;
  league — the league's mean at the position this season, null with fewer
  than 3 players there; null for casts.
- `axis`: the radar axis the stat feeds, or null.
- `timeline`: ranked — the player's latest 10 ranked games that have one
  (solo and flex); league — the attached championship games; null when
  none (always, without a Riot key). Points are `[x, y, minute]`, x and y
  0–1 in image space (origin top-left, the minimap's orientation).
- Errors: 400 `invalid_player_id`, `invalid_view`,
  `too_few_champion_games` (a champion the view does not offer); 404
  `player_not_found`.

### `GET /api/players/{id}/records`

The player's ranked records since the API horizon (their usable solo and
flex games, derived first like the details). Keys in a fixed order; a key
with no game yet is absent; `pentakills` is the total, its game the last
one. No Riot account: `games` 0 and no record, not an error.

```jsonc
{"since": "2026-02-22T21:40:00Z", "games": 200, "records": [{
  "key": "kills" | "assists" | "damage" | "gold" | "csPerMin" | "visionScore" | "pentakills",
  "value": 17,
  "game": {"matchId": "BR1_3310192592", "queue": "solo" | "flex", "playedAt": "…", "duration": 1964,
           "position": "jungle" | null, "champion": {"id": "Jinx", "name": "Jinx"}, "win": true}
}]}
```

Errors: 400 `invalid_player_id`; 404 `player_not_found`.

### `GET /api/players/{id}/together`

Who the player queued ranked games with, on the same team, among the
league players who also chose to show it. `shown` false while the player
has not chosen it: no partner is told.

```jsonc
{"shown": true, "players": [{
  "id": 7, "slug": "gala", "nickname": "Gala",
  "team": {"id": 2, "tag": "GEN", "name": "…", "color": "#…", "textColor": "#…"} | null,
  "games": 12, "wins": 8
}]}
```

Errors: 400 `invalid_player_id`; 404 `player_not_found`.

### `GET /api/records`

The season's championship records, from the games that count (a played
series, not a walkover, game numbers within the score), one per key with
a holder; a tie goes to the latest game. No season or no game: an empty
list.

```jsonc
{"records": [{
  "key": "kills", "value": 12,
  "player": {"id": 13, "slug": "pitbull", "nickname": "Pitbull"},
  "team": {"id": 2, "tag": "GEN", "name": "…", "color": "#…", "textColor": "#…"},
  "champion": {"id": "Jinx", "name": "Jinx"}, "position": "bot",
  "series": {"id": 12, "game": 2, "opponent": {"id": 4, "tag": "JDG", "name": "…", "color": "#…", "textColor": "#…"}},
  "playedAt": "2026-12-12T21:40:00Z", "duration": 1964
}]}
```

### `GET /api/players/{id}/games?view=ranked|league&limit=10&offset=0&champion=Velkoz`

The player's games, newest first: `ranked` = usable solo and flex games;
`league` = this season's championship games at any position; with
`champion`, that champion's games at the position its details are
measured at ([Per-champion view](#per-champion-view)). `limit` 1–20,
default 10; `offset` 0 or more, default 0 — the page of `total` games
(the filter's count) from there.

```jsonc
{"view": "league", "offset": 0, "total": 312, "games": [{
  "matchId": "BR1_3310192592" | null,              // null: a typed scoreboard
  "source": "riot" | "manual",
  "queue": "solo" | "flex" | "league",
  "series": {"id": 12, "game": 2,
             "opponent": {"id": 4, "tag": "JDG", "name": "…", "color": "#…", "textColor": "#…"}} | null,
  "playedAt": "2026-12-12T21:40:00Z",
  "duration": 1964,                                // seconds
  "position": "mid" | null,
  "champion": {"id": "Viego", "name": "Viego"},
  "win": true,
  "kills": 5, "deaths": 2, "assists": 9, "cs": 245, "gold": 13002,
  "damage": 24311, "visionScore": 31,
  "killParticipation": 52.0 | null, "damageShare": 24.1 | null, "csAt10": 78 | null,
  "badges": [{"key": "deathless" | "pentakill" | "perfectGame" | "objectiveSteal" | "firstBlood", "value": 1}],
  "endGold": {"lane": -1200 | null, "team": 4000 | null} | null,   // gold at the end against the lane opponent and the other team
  "timeline": {"goldDiff10": -534, "csDiff10": 2, "xpDiff10": -86,
               "goldDiff15": null, "csDiff15": null, "xpDiff15": null} | null
}]}
```

- No Riot ID from a stored match and no other participant's data.
- `no_riot_account` is not an error here: `ranked` answers an empty list.
- Errors: 400 `invalid_player_id`, `invalid_view`, `invalid_limit`,
  `invalid_offset`, `too_few_champion_games`; 404 `player_not_found`.
