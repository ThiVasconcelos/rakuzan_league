---
paths:
  - "web/src/**"
---

# Frontend

- Every user-facing string goes through a locale key. Namespaces live in
  `web/src/locales/`: `pt-BR.json`/`en.json` (default) and
  `<ns>.pt-BR.json`/`<ns>.en.json` for `admin`, `auth`, `join`, `mvp`,
  `players`, `tavern`. pt-BR and en carry identical keys and `{{vars}}`
  (`/i18n` checks); keys are typed against pt-BR. Plurals need `_zero` in
  pt-BR (CLDR treats 0 as "one").
- Styling uses design-manual tokens only (`var(--…)`); a value that is not in
  `design-manual/tokens.css` is added there first. New components are
  specified in `design-manual/README.md` and built in `components.css`
  before the app uses them (`/ui`).
- Numbers go through `formatNumber` (`web/src/format.ts`); dates through the
  helpers in `web/src/dates.ts`, shown in the season's time zone.
- One directory per area (`players/`, `admin/`, `join/`, `mvp/`, `tavern/`)
  with its own CSS; routes are lazy (`web/src/App.tsx`, paths in
  `web/src/routes.ts`); API shapes mirrored in each area's `api.ts`, never
  duplicated. Share helpers (`apiClient`, `Dialog`, `Icon`) instead of
  copying them.
- UI state that links and Back must restore lives in the URL
  (`?aba=`, `?funcao=`, `?detalhes=`, `?mvp=`).
- No horizontal overflow at any width ≥ 320px; reduced motion turns every
  animation off; every control is keyboard- and screen-reader-usable.
- Checks: `npx tsc -b`, `npx oxlint`, `npm run build`, then the Playwright
  spec of the area on all three projects (`/e2e`).
