---
paths:
  - "docs/**"
  - "design-manual/README.md"
---

# Docs

- English, like the rest of the repo. Proper nouns and the user's quotes
  stay as they are.
- One source of truth per fact: a rule lives in one doc and the others link
  to it. Code follows the doc; when the implementation settles a detail,
  the doc is updated in the same change.
- A decision the user made carries its date and, where it helps, their
  words ("decided 2026-12-05 …"). Items still open are marked *(proposed)*
  or listed under "Open questions".
- Keep the structure: league_rules (domain, roles, registration, results,
  cards, teams), players (pages and API), riot_data (API, collection,
  scoring, tournament), auth (sign-in and accounts API), deploy (VM),
  tavern (the satire). A new doc is listed in CLAUDE.md → Docs.
- Never a secret, a key, a token or a private Discord id in a doc.
