---
paths:
  - "web/e2e/**"
  - "web/playwright.config.ts"
---

# End-to-end tests

- Three projects: `mobile-chrome` (Pixel 7, Chrome channel), `mobile-safari`
  (iPhone 14, WebKit), `desktop` (1440×900, Chrome). Every page test asserts
  no horizontal overflow (`scrollWidth - clientWidth === 0`).
- The suite starts its own servers (API 8081 with a fresh `tmp/e2e.db`, a
  fake Discord app and `RIOT_API` blank; Vite 5174 with `--bypass-lock`).
  When those ports are busy (another run), use a throwaway config in a
  scratch directory with other ports and database, then delete it.
- Admin, president, tavern and sign-in states are faked with `page.route`
  on `/api/me` and the area's endpoints; the season itself comes from the
  real seeded server. Record the writes a test triggers and assert the
  request bodies.
- Assert on roles and accessible names, not on CSS classes; pt-BR strings
  as the user sees them.
- The tavern has no e2e (its rules get Go tests). Reduced-motion and
  pointer-only tests skip on the project that cannot run them.
