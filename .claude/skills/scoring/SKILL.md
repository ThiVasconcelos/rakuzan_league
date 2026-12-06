---
name: scoring
description: Change a player-card formula, axis or anchor end to end — spec in docs, anchors and benchmarks generator, internal/cards, tests, tooltips, the manual's generated data. Use when the user adjusts how a card score or the Nota Rakuzan is computed.
---

# Card scoring change

Source of truth: docs/riot_data.md → "Card scoring v2" (axes, formulas,
anchors, shrinkage, minimums, decisions) and docs/league_rules.md → "Player
cards" (the user's binding rules: per-role farming knots, precision from
hits only, standard vs league-referenced axes, only the Nota is
league-weighted).

## Steps

1. **Write the rule first** in docs/league_rules.md (quote the user, date
   it) and the formula in docs/riot_data.md (the axes table, the per-axis
   summary and the anchors table must agree).
2. **Anchors:** hand-set knots in `tools/benchmarks/anchors.json`; the
   generator (`go run ./tools/benchmarks` on a copy of `data/league.db`)
   writes `internal/cards/benchmarks.json` — regenerate it, never edit the
   output; a second run on the same copy must produce an identical file.
3. **Code** in `internal/cards` (`metrics.go` axes and metrics,
   `scoring.go` scales, `ranked.go` / `championship.go` views,
   `roles.go` per-role, the Nota weights). Bump `formulaVersion` when
   derived rows must be rebuilt; `cards.Sync` runs at start and after each
   collection.
4. **Tests:** table-driven for the knots (the exact user values, e.g.
   10.0 → 95, 10.5 → 97 for mid/top), clamping, median vs mean, shrinkage
   with few games, minimums, every position, the Nota weights, and a check
   that a 99 is reachable on every metric.
5. **Frontend:** `web/src/players/api.ts` shapes, axis labels and the
   tooltip texts in `players.*.json` (written from the doc), the radar.
6. **Manual data:** regenerate `design-manual/data/players.js` from the card
   API on the copy (`/riot`), never by hand.
7. Checks: Go, `tsc`, `oxlint`, build, `players.spec.ts`; look at a jungler,
   a support and a player with few games at 390 and 1440.
8. Production recomputes cards from stored matches on the next start; a
   formula change ships with `/deploy` and needs no data sync.

## Watch out

- Never average ranked axes into one number; never compare ranked axes
  against league players (only the Nota is league-weighted).
- Winsorizing must never cut below an excellence knot.
- One great game never makes a 99: minimums and shrinkage stay.
