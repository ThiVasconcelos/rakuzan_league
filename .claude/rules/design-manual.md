---
paths:
  - "design-manual/**"
---

# Design manual

- `README.md` holds rules, never values; `tokens.css` holds every value and
  nothing else; `components.css` is built on tokens only; `index.html` is the
  living page that renders each component and computes contrast live.
- A new component or state is written into the README (what it is, when it
  is used, its accessibility) and added to `index.html` before the app uses
  it. A rule the user decided carries the date.
- Dark theme only; status is never color-only; text ≥ 4.5:1, borders and
  meaningful graphics ≥ 3:1; team colors are data, never tokens.
- `data/players.js` is generated from the real card API on a copy of the
  league database, never edited by hand; regenerate it when a card shape
  changes (`/scoring`).
- `index.html` must keep working from `file://`.
- Team art and champion images are never committed; the manual links Data
  Dragon and the basketball drawing is our own.
