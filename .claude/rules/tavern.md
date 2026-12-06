---
paths:
  - "web/src/tavern/**"
  - "internal/bets/**"
  - "internal/api/tavern.go"
  - "tools/tavern/**"
  - "docs/tavern.md"
---

# The tavern (betting satire)

- Paused by the user: keep it compiling and its Go tests green; do not add
  features unless the task says the tavern phase resumed.
- No money, ever: Golden Krakens are fictitious, cannot be bought, sold,
  transferred or exchanged; the app never mentions a prize, an amount or a
  brand. Raffle tickets are shown as numbers only.
- Only participants sit at the table (docs/tavern.md → Access); every
  Kraken movement is an append-only ledger row; conservation holds
  (docs/tavern.md → Engine).
- No e2e; the 3D scene is a lazy chunk with real game models rendered
  through the pixel shader; Riot game art is allowed, Riot logos are not.
- Pending ideas live in docs/tavern.md and the user's backlog, not in code.
