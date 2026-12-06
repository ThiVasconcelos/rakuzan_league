---
paths:
  - "internal/db/migrations/**"
---

# Migrations

- Append-only. A file that was committed is never edited: the server records
  each file by name and would never run the change. Gaps in the numbering
  are fine (0013 → 0016 exists); the next file is the highest number + 1.
- Name: `NNNN_subject.sql`, a one-line comment on top saying what it is for
  and which doc section decided it.
- Use `IF NOT EXISTS` where a development database may already hold the
  change. Keep foreign keys explicit; `ON DELETE CASCADE` only where the doc
  says the child goes with the parent.
- Never put a custom collation (`riot_id`) into the schema: the VM's
  `sqlite3` CLI could not read the table.
- Before committing, run the server on a copy of `data/league.db`
  (`/riot` shows how) and on a fresh seeded database: both must migrate.
- `deploy/deploy.sh` refuses a deploy when a shipped migration changed;
  docs/deploy.md "Start the database over" is the only way past that.
