# Rakuzan League

Web app for an amateur League of Legends championship among friends (Brazil,
BR1): public site (standings, schedule, calendar, playoffs, players and their
stat cards, rules), admin and president panels, Discord sign-in, Riot data
collection, MVP votes, and a betting satire (the tavern, paused).
Production: https://rakuzanleague.site.

## Architecture

- `cmd/server` — one binary: `serve | seed | ingest | backup`.
- `internal/` — `league` (domain: standings, series, teams), `db` (SQLite,
  embedded migrations), `auth` (Discord OAuth2 + PKCE, sessions, admins),
  `accounts` (claims, free agents, applications), `api` (HTTP, one route file
  per area), `riot` (client, rate limits), `ingest` (collection), `cards` +
  `stats` (player cards, details), `mvp`, `bets`, `tournament`, `config`.
- `web/` — React 19 + Vite + TS; lazy routes per area; i18next namespaces
  (pt-BR default, en). `web/e2e/` — Playwright, three projects.
- `design-manual/` — tokens, components and the living manual. UI follows it.
- `docs/` — the specs (below). `deploy/` — VM provisioning, deploy, backup.

## Commands

    go run ./cmd/server seed seed/season-2026-27.json   # once; -replace wipes the season
    go run ./cmd/server serve                           # API on HTTP_ADDR (.env)
    cd web && npm run dev                               # site on :5173, proxies /api
    gofmt -l . && go vet ./... && go test ./...         # Go checks
    cd web && npx tsc -b && npx oxlint && npm run build # web checks
    cd web && npx playwright test                       # e2e, starts its own servers
    deploy/deploy.sh                                    # ships committed HEAD (/deploy)

## Non-negotiable rules

- Everything in the repo is English. The UI is i18n'd (pt-BR + en, identical
  keys); proper nouns are data. The backend returns stable error codes.
- Secrets live in `.env` (never committed) and on the VM only; never print or
  log a key. Every variable the code reads is in `.env.example`.
- Migrations are append-only: a shipped file is never edited — add a new one.
- No redundancy: search before writing; one source of truth for domain data;
  prefer the standard library.
- UI: design-manual first (spec, then tokens and components, then the app);
  every page runs on the three Playwright projects with no horizontal overflow.
- Riot policy: no MMR/Elo or ranked-derived overall rating, no shaming, no
  Riot logos, nothing that handles money; a development key never backs the
  public site.
- Commits: Conventional Commits, header ≤ 60 chars, imperative, never an
  attribution trailer. Commit and push only when asked.
- The tavern (betting satire) is paused: keep it compiling, do not extend it.

Path-scoped rules in `.claude/rules/` load with the files they cover.

## Docs

- [docs/league_rules.md](docs/league_rules.md) — domain behavior, roles, cards, teams, decisions.
- [docs/players.md](docs/players.md) — players pages, card and stats views, API.
- [docs/riot_data.md](docs/riot_data.md) — Riot API, collection, card scoring, tournament codes.
- [docs/auth.md](docs/auth.md) — sign-in, sessions, roles, accounts API, CSRF rules.
- [docs/deploy.md](docs/deploy.md) — VM, deploys, rollbacks, backups.
- [docs/tavern.md](docs/tavern.md) — the betting satire.
- [docs/arena.md](docs/arena.md) — Gnar Fu, the arena minigame.
- [design-manual/README.md](design-manual/README.md) — visual rules and components.
- [docs/style_guide/regex.md](docs/style_guide/regex.md) — regex guide.

## Skills

`/deploy` `/prod-ops` `/commit` `/migration` `/endpoint` `/ui` `/i18n` `/e2e`
`/riot` `/scoring` — one folder each in `.claude/skills/`.
