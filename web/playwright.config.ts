import { defineConfig, devices } from '@playwright/test'

// Ports apart from the dev servers (8080 / 5173), so tests run alongside them.
const API_PORT = 8081
const WEB_PORT = 5174

export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  reporter: 'list',
  use: {
    baseURL: `http://127.0.0.1:${WEB_PORT}`,
    locale: 'pt-BR',
    trace: 'retain-on-failure',
  },
  // Chromium projects run on the installed Chrome (no browser download needed);
  // WebKit comes from `npx playwright install webkit`.
  projects: [
    { name: 'mobile-chrome', use: { ...devices['Pixel 7'], channel: 'chrome' } },
    { name: 'mobile-safari', use: { ...devices['iPhone 14'] } },
    {
      name: 'desktop',
      use: { ...devices['Desktop Chrome'], channel: 'chrome', viewport: { width: 1440, height: 900 } },
    },
  ],
  webServer: [
    {
      // A throwaway database, created afresh on every run (so a schema from
      // a migration edited before its commit never lingers) and seeded with
      // the real season. Set here, these win over .env: RIOT_API is blanked
      // so the server never calls Riot, and a fake Discord client turns
      // sign-in on (it only reaches Discord on a callback, which no test
      // makes).
      command:
        `node -e "for (const f of ['', '-wal', '-shm']) require('fs').rmSync(process.env.DATABASE_PATH + f, { force: true })"` +
        ' && go run ./cmd/server seed seed/season-2026-27.json && go run ./cmd/server serve',
      cwd: '..',
      url: `http://127.0.0.1:${API_PORT}/api/health`,
      env: {
        DATABASE_PATH: 'tmp/e2e.db',
        HTTP_ADDR: `127.0.0.1:${API_PORT}`,
        RIOT_API: '',
        PUBLIC_URL: `http://127.0.0.1:${WEB_PORT}`,
        DISCORD_CLIENT_ID: 'e2e',
        DISCORD_CLIENT_SECRET: 'e2e',
        ADMIN_DISCORD_IDS: '',
      },
      timeout: 180_000,
    },
    {
      // --bypass-lock: Vite refuses a second dev server of the same project otherwise.
      command: `npm run dev -- --host 127.0.0.1 --port ${WEB_PORT} --strictPort --bypass-lock`,
      url: `http://127.0.0.1:${WEB_PORT}`,
      env: { API_URL: `http://127.0.0.1:${API_PORT}` },
    },
  ],
})
