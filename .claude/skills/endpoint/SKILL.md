---
name: endpoint
description: Add or change an HTTP endpoint in internal/api — route file per area, requireUser/requireAdmin, same-origin + JSON rules, stable error codes, httptest table tests, docs. Use when a feature needs a new API route or changes one.
---

# API endpoint

Conventions: `.claude/rules/go.md`, docs/auth.md (sessions, roles, CSRF,
the Accounts API table as the model for documenting codes).

## Steps

1. **Place it** in the area's route file (`internal/api/players.go`,
   `admin.go`, `president.go`, `accounts.go`, `mvp.go`, `tavern.go`,
   `details.go`, `tournament.go`, …): a `xxxRoutes(mux)` function registers
   `mux.HandleFunc("METHOD /api/path/{id}", s.requireAdmin(s.handler))`.
   `api.go` only calls the route functions.
2. **Guard:** public reads need nothing; user writes `requireUser`; admin
   `requireAdmin`; presidents through the president helpers. State-changing
   requests are already checked for same-origin and
   `Content-Type: application/json` by the helpers — keep them. A GET never
   changes state (the one documented exception: the tavern's notifications).
3. **Body and ids:** `readJSON(w, r, &body)` with a size limit, `pathID(w,
   r, code)` for ids; validate shape in the handler, rules in the domain
   package.
4. **Domain call** in `internal/<area>` returns typed errors; the handler
   maps them in one place to status + stable code
   (`{"error":"series_not_found"}`), e.g. `writeAccounts`. New codes are
   lowercase snake_case nouns.
5. **Audit** admin and president writes through the existing audit helper
   (who, action, subject, detail) inside the same transaction.
6. **Tests** (`<area>_test.go`): table-driven over httptest with a signed-in
   user, an admin, signed out, cross-site and `text/plain` cases; assert the
   code and that refused requests changed nothing.
7. **Docs:** the endpoint and its codes in the area's API section
   (docs/auth.md "Accounts API", docs/players.md "API", docs/tavern.md
   "API", docs/riot_data.md "Tournament codes"). The frontend mirrors the
   shape in the area's `api.ts` and maps codes to locale keys (`/i18n`).
8. `gofmt -l .`, `go vet ./...`, `go test ./internal/api/...`.
