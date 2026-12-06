---
name: migration
description: Add a SQLite migration the right way (append-only, next number, IF NOT EXISTS, tested on a copy and on a fresh database). Use when a feature needs a schema change.
---

# New migration

Rules: `.claude/rules/migrations.md`. Migrations are embedded from
`internal/db/migrations/*.sql`, applied by file name once, in a transaction
(`internal/db/db.go`).

## Steps

1. **Number:** `ls internal/db/migrations | tail -1` → highest + 1 (gaps are
   fine). Never reuse or edit a committed file; if a committed migration is
   wrong, write a new one that corrects it.
2. **Write** `NNNN_subject.sql`: a top comment (purpose, the doc section
   that decided it), `CREATE TABLE IF NOT EXISTS` / `CREATE INDEX IF NOT
   EXISTS`, explicit foreign keys, `CHECK` constraints for enums, partial
   unique indexes for "one pending per X". Append-only ledgers get the
   update-refusing trigger pattern from `0005_bets.sql`.
3. **Code:** the Go reads and writes, with table-driven tests on a temp
   database seeded from `seed/season-2026-27.json`.
4. **Prove it migrates twice:**
   - fresh: `go test ./internal/db/...` and a seed into a temp path;
   - existing data: a copy of `data/league.db` served on your own port
     (`/riot` shows the copy), check the log has no migration error.
5. **Docs:** the doc section that owns the data names the table; the
   `Engine`/`API` section of the area lists what changed.
6. **Ship:** the migration goes in the same commit as the code that needs it
   (`/commit`), then `/deploy` with a backup first.

## Watch out

- The production database already ran every committed file: a changed one
  makes `deploy.sh` refuse the deploy.
- `seed -replace` wipes the season, not the schema: a stale dev database
  with a draft migration needs the file deleted (the e2e harness does that).
- Custom collations (`riot_id`) stay out of the schema.
