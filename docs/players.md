# Players and player pages

How the players list and a player's page work together. The player card
is the thread: the same card shows small on the list and grows into the
big flip card on the player's page. Rules for the card itself:
docs/league_rules.md (Player cards); its look: design-manual (Player card).

## Players page — `/jogadores`

- Replaces "Times" in the nav: Tabela · Jogos · Calendário · Playoffs ·
  Jogadores · Regras. The home "Equipes" section becomes a short teaser
  that links here.
- Two tabs (a segmented control, in the URL so links and Back restore
  them): **Times** and **Free agents** (`?aba=free-agents`).
- **Times**: one group per team, in standings order — header with tag,
  name and president; each team group has an anchor (`#gen`) that other
  pages link to.
- **Free agents**: approved free agents only (pending ones never show), the
  public board. The first tiles are the two ways into the league, both
  pending until an admin approves: "Quero jogar" (join alone as a free
  agent) and "Inscrever meu time" (apply as a captain with your players —
  docs/league_rules.md, Team application). Pending applications never
  show on the public pages; the applicant sees their own status.
- Each player is a **mini card** — a small version of the card front: the
  main champion's art crop, the team color glow, the position number,
  nickname, solo rank, and KDA / CS/min / win rate. Free agents show a
  "Free agent" chip instead of the team tag. The whole mini card is one
  link; hover tilts it slightly (pointer devices, no reduced motion).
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

## Links into these pages

- Team names and tags in the standings, series cards and calendar link to
  the team's group on the players page.
- Player names anywhere (rosters, MVP, tavern later) link to the player
  page.

## API

- `GET /api/players` — every player of the current season with id, slug,
  nickname, Riot ID, team (or free agent), position, the card front fields
  (main champion, rank, KDA, CS/min, win rate) — one request for the whole
  list.
- `GET /api/players/{id}/card` — the full card (exists).
