---
name: e2e
description: Run or write Playwright tests for this repo — a spec or project, free ports when the default servers are busy, faked API responses, the overflow assertion. Use when checking a page end to end or when the suite must pass before a deploy.
---

# Playwright

Rules: `.claude/rules/e2e.md`. Config: `web/playwright.config.ts` starts
the API on 8081 (fresh `tmp/e2e.db`, fake Discord, no Riot key) and Vite on
5174 (`--bypass-lock`).

## Run

    cd web && npx playwright test                       # all specs, 3 projects
    cd web && npx playwright test e2e/players.spec.ts   # one spec
    cd web && npx playwright test --project=desktop     # one project
    cd web && npx playwright test -g "flips"            # one test by title

Ports 8081/5174 busy (another run on the machine): copy the config to the
scratch directory with other ports (`API_PORT`, `WEB_PORT`, another
`DATABASE_PATH` under `tmp/`), run with `--config <path>`, delete it and the
database after. Never stop the dev servers on 8080/5173.

A flaky WebKit failure under load: rerun the spec with `--repeat-each=3`
before calling it flaky; fix the assertion if a lost click can pass on the
wrong page.

## Write

- One spec per area in `web/e2e/`; helpers in `web/e2e/harness/`
  (`cards.ts` has card and details fixtures).
- Fake sessions and area endpoints with `page.route('**/api/me', …)`; take
  the season from the real server; record writes and assert their bodies.
- Every page test ends with the overflow check:
  `expect(await overflow(page)).toBe(0)`.
- Query by role and accessible name in pt-BR; cover keyboard paths;
  `afterEach` unroutes everything.
- Tavern: no e2e. Touch-only or pointer-only tests skip where they cannot
  run.

## Screenshots

For a visual check, a throwaway script with
`import { chromium } from 'file:///D:/Dev/rakuzan_league/web/node_modules/playwright/index.mjs'`,
`chromium.launch({ channel: 'chrome' })`, viewports 390 and 1440, saved in
the scratch directory — then look at them.
