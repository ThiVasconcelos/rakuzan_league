---
paths:
  - "internal/**"
  - "cmd/**"
  - "tools/**"
---

# Go backend

- Standard library first: `net/http` ServeMux patterns (`GET /api/x/{id}`),
  `database/sql` with `modernc.org/sqlite`, `log/slog`, `encoding/json`.
  A new dependency needs a reason the stdlib cannot meet.
- One route file per area in `internal/api` (`players.go`, `admin.go`, …);
  `api.go` only wires them. Handlers: `requireUser` / `requireAdmin`;
  state-changing requests must be same-origin with
  `Content-Type: application/json` (docs/auth.md). The one unauthenticated
  POST is the tournament callback, and it trusts nothing in its body.
- Errors to clients are stable codes (`{"error":"player_not_found"}`), never
  prose; the frontend maps codes to locale keys. Map domain errors in one
  place per area.
- Domain writes run in one transaction with their audit entry; the league is
  read through `league.SeasonTx` where a stale season must retry.
- Tests are table-driven; a temp database seeded from
  `seed/season-2026-27.json`; a fake Riot server, never the network; the
  clock injected. Run `gofmt -l .`, `go vet ./...`, `go test ./...`.
- Regex only when the stdlib cannot (`strings.Cut`, `strconv`, `time.Parse`,
  `url.Parse`, `mail.ParseAddress`…). When used: package-level
  `regexp.MustCompile`, raw string, anchored `^…$` (`MatchString` is
  unanchored), named groups read with `SubexpIndex`, `\p{L}`/`\p{N}` for
  accented names, and a table test with 5+ accepted and 5+ rejected cases
  for any business rule. Full guide: docs/style_guide/regex.md.
- Riot IDs are compared case-insensitively in every script through
  `riot.IDKey` and the `riot_id` SQLite collation — never NOCASE.
