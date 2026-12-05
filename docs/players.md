# Players and player pages

How the players list and a player's page work together. The player card
is the thread: the same card shows small on the list and grows into the
big flip card on the player's page. Rules for the card itself:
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

## Player page — `/jogadores/:id-:slug`

- Readable and stable URLs: the id makes it unique, the slug (nickname,
  lowercase, no accents) makes it readable; a wrong slug redirects to the
  right one.
- **Opening it from the list**, the mini card grows into the big card
  (View Transitions API, the card carries the same `view-transition-name`
  on both pages). Without support, or with reduced motion, the page just
  appears.
- Desktop: the big flip card on the left; on the right, the details:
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
- States: no Riot account → the card front with a silhouette and "no Riot
  account linked"; not enough games → the radar axes say "not enough
  data"; loading → a card skeleton.
- A "copy link" button for sharing.
- **Every number explains itself** (asked by the user, 2026-12-05): the
  overall rating, each radar axis, the front's stats and every stat in
  "Mais detalhes" carry an info tooltip (design-manual → Info tooltip)
  saying what it measures and how it is computed, in words written from
  docs/riot_data.md.

## Links into these pages

- Team names and tags in the standings, series cards and calendar link to
  the team's group on the players page.
- Player names anywhere (rosters, MVP, tavern later) link to the player
  page.

## API

- `GET /api/players` — `teams`: every team of the season in standings
  order, one with no approved player yet too; `players`: every player of
  the current season with id, slug, nickname, Riot ID, team (or free
  agent), president, `substitute`, `linked` (a Discord user has claimed
  the player), position, the card front fields (status, main champion,
  rank, KDA, CS/min, win rate) — one request for the whole list, in the
  teams' order, then the free agents.
- `GET /api/players/{id}` — the player page: slug, president, free agent,
  substitute, the full card, solo and flex rank, every champion of the
  card queue, the first game the card counts and `minGames` (the fewest
  games a queue or an axis needs, which the page's notes state). Pending
  players and players outside the season: 404 `player_not_found`.
- `GET /api/players/{id}/card` — the full card alone, under the same 404
  rule.

Shapes: `internal/api/players.go`, mirrored by `web/src/players/api.ts`.
