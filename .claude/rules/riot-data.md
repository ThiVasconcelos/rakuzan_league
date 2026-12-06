---
paths:
  - "internal/riot/**"
  - "internal/ingest/**"
  - "internal/cards/**"
  - "internal/stats/**"
  - "internal/tournament/**"
---

# Riot data

- Spec: docs/riot_data.md (endpoints, limits, storage, card scoring v2,
  tournament codes, collection). Change the doc with the code.
- One `riot.Client` per process, shared by collection and the API's checks:
  app limits are per key, and the client stays under 90% of each. The
  personal key runs on the VM (`INGEST_INTERVAL=2h`); locally run with
  `INGEST_INTERVAL=0` unless a collection is wanted, so two processes never
  share the key's budget.
- Never print, log or copy `RIOT_API`. Real data lives in `data/league.db`:
  work on a copy (`VACUUM INTO` from a read-only connection) and your own
  port; the dev servers on 8080/5173 are not yours to stop.
- PUUIDs are encrypted per application: a key from another app changes
  every PUUID. Match ids and Riot IDs do not. Re-key, never re-collect.
- Policy (docs/riot_data.md → Riot policy constraints): per-axis scores from
  ranked games only against fixed references; the only overall is the Nota
  Rakuzan from championship games, labelled as the league's own score; no
  worst lists, no behavior flags, no ping counts; anonymous reference
  players are never named; no Riot tier emblems.
- Card formulas are the spec's tables; a change goes through `/scoring`
  (anchors, benchmarks generator, tests, `design-manual/data/players.js`).
