---
name: riot
description: Work with real Riot data locally — copy the league database, run a private server, call the API within limits, keep the key out of output, respect Riot policy. Use when a task needs real players, matches or ranks, or touches collection.
---

# Riot data, locally

Rules: `.claude/rules/riot-data.md`. Spec: docs/riot_data.md.

## A private server on real data

    python -c "import sqlite3; sqlite3.connect('file:data/league.db?mode=ro', uri=True).execute(\"VACUUM INTO 'tmp/copy.db'\")"
    RIOT_API= INGEST_INTERVAL=0 DISCORD_CLIENT_ID= DATABASE_PATH=tmp/copy.db \
      HTTP_ADDR=127.0.0.1:81xx ./bin/server.exe serve > tmp/copy.log 2>&1 &

Environment variables win over `.env`. Pick a free port (8100–8199, Vite
5184–5199 with `--bypass-lock`). Stop the server and delete the copy when
done. The dev servers on 8080/5173 keep running and are never written to.

## Calling the API

- Through `internal/riot` (shared limiter, retries) — a throwaway Go `main`
  importing `internal/config` and `internal/riot`, never raw `curl` loops.
  A one-off `curl` for a status code is fine; then only print the status,
  never the response that may echo the key.
- Budget: the personal key is shared with the VM's collection; keep local
  calls to a handful and `INGEST_INTERVAL=0` locally.
- Keys: the development key expires daily; the personal key runs the VM;
  neither is ever printed, logged, pasted or committed. Verify a key with a
  status code only.

## Facts that bite

- The match list reaches back to ~2026-02-22 only; league-v4 keeps no past
  seasons; custom games are invisible without the Tournament API.
- PUUIDs differ per Riot application (`/prod-ops` re-keys).
- `tournament-v5` needs a Production key; `tournament-stub-v5` answers but
  has no games-by-code.
- Timelines are ~1 MB each: only the latest 10 ranked games per player and
  the championship games are fetched.

## Policy checklist

No ranked overall or ladder; the Nota Rakuzan only from championship games,
labelled as the league's; positive highlights only; no behavior or ping
fields; anonymous players never named; no Riot logos or tier emblems; the
"not endorsed by Riot Games" notice stays in the footer.
