---
name: ui
description: Build or change a screen or component the repo's way — design manual first (README spec, tokens, components.css, living page), then the React code, i18n keys, Playwright on three projects, screenshots at 390 and 1440. Use for any visible UI work.
---

# UI work, design-manual first

Rules: `.claude/rules/web.md`, `.claude/rules/design-manual.md`,
design-manual/README.md (Principles, Components).

## Steps

1. **Spec before code.** In `design-manual/README.md`, under the right
   component group: what it is, when it shows, each state (loading, empty,
   error, small sample), keyboard and screen-reader behavior, phone and
   desktop layout. If the user decided it, quote them with the date. A new
   value → `tokens.css` first.
2. **Reference styles** in `components.css` on tokens only; a sample in
   `index.html` (it must still open from `file://`). Check contrast on the
   living page.
3. **React** in the area's directory, reusing shared pieces (`Dialog`,
   `Icon`, `Skeleton`, `DateTimePicker`, `TeamTag`, the segmented control).
   State that links and Back must restore goes in the URL.
4. **Strings** through locale keys in both languages (`/i18n`); numbers
   through `formatNumber`; dates in the season's zone.
5. **Checks:** `npx tsc -b`, `npx oxlint`, `npm run build`.
6. **E2e** for the area (`/e2e`) on all three projects, with the overflow
   assertion and faked API where real data is missing.
7. **Look at it.** Screenshot with Playwright (channel `chrome`) at 390 and
   1440 px into the scratch directory, both states and both languages where
   they differ; iterate until polished. Real data: a copy of
   `data/league.db` on your own ports (`/riot`).
8. Update the README's "Not designed yet" list if the component was there.

## Watch out

- No hex, px or font literals outside `tokens.css`; no color-only status.
- Keep phones first: 320 px wide must work, nothing scrolls sideways.
- Reduced motion turns every animation off.
- Team and champion art are never committed.
