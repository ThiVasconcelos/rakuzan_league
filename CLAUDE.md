# Rakuzan League

Web app for an amateur League of Legends championship:

- Public site: standings, series schedule, results, playoffs, rosters,
  rules.
- Admin panel to run the championship.
- Riot API ingestion: games played through Tournament API codes, stats
  linked to each player.
- Community MVP voting.
- Player stat cards built from season data.

`rakuzan-league (3).html` is a throwaway lo-fi prototype. Use it only as a
reference for rules, calendar and team data. Never extend or port its code.

## Stack

- Backend: Go — API, Riot API workers, auth.
- Frontend: React SPA (Vite), i18n `pt-BR` / `en`.
- Auth: Discord OAuth2 (authorization code + PKCE) on the standard library,
  sessions in SQLite. No Better Auth port was trustworthy enough — why:
  [docs/auth.md](docs/auth.md). Sign-in with Discord only.
- Database: SQLite via `modernc.org/sqlite` (pure Go, no cgo).
- E2E: Playwright.
- Hosting: one OCI VM (Ubuntu 22.04, ARM64), domain `rakuzanleague.site`.

## Run locally

```
go run ./cmd/server seed seed/season-2026-27.json   # once; -replace wipes the season
go run ./cmd/server serve                           # API on HTTP_ADDR
cd web && npm run dev                               # site on :5173, proxies /api
cd web && npm run test:e2e                          # Playwright, starts its own servers
```

## Deploy

Manual, over SSH (`ssh oci-1ocpu6gb`), with `deploy/deploy.sh`. No CI.
It ships the committed HEAD only (a dirty tree is refused), runs the
tests, cross-compiles to `linux/arm64`, and refuses a migration that
changed since it shipped. Backups are manual: `deploy/backup.sh` pulls a
snapshot of the production database into `backups/`. Details:
[docs/deploy.md](docs/deploy.md).

## Environment

- Every variable the code reads is listed in `.env.example` with a
  one-line comment. Adding, renaming or removing a variable updates
  `.env.example` in the same change.
- `.env` is never committed. Secrets (Riot API key, OAuth secrets) stay
  server-side — never in the frontend bundle.

## Docs

- [docs/league_rules.md](docs/league_rules.md) — domain behavior, roles,
  MVP, player cards, season seed, open questions.
- [design-manual/](design-manual/README.md) — tokens and components, with a
  living page (`design-manual/index.html`). UI work follows it; a new
  value is added to `tokens.css` before it is used.
- [docs/riot_data.md](docs/riot_data.md) — what the Riot API returns, its
  limits, and how we collect it.
- [docs/tavern.md](docs/tavern.md) — the betting satire: rules and scene.
- [docs/players.md](docs/players.md) — the players list and player page.
- [docs/auth.md](docs/auth.md) — Discord sign-in, sessions, roles.
- [docs/deploy.md](docs/deploy.md) — the VM, deploys, rollbacks, resets.
- [docs/style_guide/regex.md](docs/style_guide/regex.md).

## Testing

- Go: table-driven tests, `go test ./...`.
- E2E: Playwright, run locally against the full stack. Every page runs on
  three projects — `mobile-chrome` (Pixel 7), `mobile-safari`
  (iPhone 14) and `desktop` (1440×900) — and asserts there is no
  horizontal overflow. Exception: the betting satire (the tavern) has no
  E2E tests; its rules still get Go unit tests.

## Language

- Everything in the repo is English: code, identifiers, comments, docs,
  commit messages, branch names.
- The frontend is i18n'd: `pt-BR` (default) and `en`. No hardcoded
  user-facing strings — every UI text goes through a locale key.
- Proper nouns are data, not translations: team names, player nicks.
- The backend returns stable error codes, not human messages; the
  frontend maps codes to locale keys.

## Commits

- Conventional Commits: `type(scope): subject`.
  Types: `feat`, `fix`, `refactor`, `perf`, `test`, `docs`, `build`,
  `ci`, `chore`, `style`, `revert`.
- Header ≤ 60 chars, imperative mood, no trailing period. Direct and
  objective.
- Never add `Co-Authored-By` or any other attribution trailer.

```
feat(standings): add head-to-head tiebreaker   # good
Added some stuff to the standings and fixed bugs.   # bad
```

## Code

- No redundancy. Search before writing a function; reuse what exists.
  No duplicate helpers, no wrappers that only forward arguments, no
  abstractions for a single caller.
- One source of truth for domain data (calendar, formats, rules).
  Derive everything else from it — never repeat a date or a rule in two
  places.
- Prefer the standard library over a new dependency.
- Migrations are append-only: never edit a migration that is committed —
  databases that already ran it will not run it again. Add a new numbered
  migration instead (use `IF NOT EXISTS` where a dev database may already
  have the change).

## Regex

Full guide: [docs/style_guide/regex.md](docs/style_guide/regex.md).

Reach for the standard library first — `strings.HasPrefix`,
`strings.Contains`, `strings.ReplaceAll`, `strings.Cut`, `strconv`,
`time.Parse`, `url.Parse`, `netip.ParseAddr`, `mail.ParseAddress`,
`encoding/json`. Never parse nested structure (HTML, XML, JSON) with
regex — use a parser.

When regex is genuinely the answer:

```go
// Good — package level, raw string, anchored, named groups, commented
// Day range in one month: "01-04/03/2026", "1-4/3/26", "01-04/03".
var reDayRange = regexp.MustCompile(
	`^(?P<from>\d{1,2})-(?P<to>\d{1,2})/(?P<month>\d{1,2})(?:/(?P<year>\d{2,4}))?$`,
)

// Bad — compiled per call, unanchored, unnamed groups, panics on miss
func parse(s string) string {
	return regexp.MustCompile(`(\d+)/(\d+)/?(\d+)?`).FindStringSubmatch(s)[1]
}
```

- Go's `MatchString` / `Find*` are **unanchored** — always `^…$` when
  validating a whole string.
- Read groups with `SubexpIndex("name")`, never a magic index.
- `\d`, `\w`, `\b` are ASCII-only in Go; use `\p{L}` / `\p{N}` for names
  with accents.
- Frontend (JS/TS) regex backtracks: no ambiguous nested quantifiers —
  `(a+)+`, `(\w+\s*)+`, `(a|aa)*` (ReDoS).
- Any regex encoding a business rule ships with a table-driven test:
  5+ accepted, 5+ rejected.
