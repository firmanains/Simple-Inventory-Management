import { defineConfig, devices } from '@playwright/test'

// Runs against the real docker-compose stack (PLAN.md Phase 13c/13d/13e) —
// no webServer entry here on purpose: the stack must already be up via
// `docker compose up --build`, this is not a dev-server smoke test.
export default defineConfig({
  testDir: './tests/e2e',
  timeout: 30_000,
  expect: { timeout: 10_000 },
  retries: 0,
  fullyParallel: false,
  // These tests share one backend + Postgres + Nuxt dev server (no
  // per-test isolated environment), so they must not run concurrently —
  // parallel workers were observed to race the shared dev server/DB and
  // produce flaky failures unrelated to the app itself.
  workers: 1,
  reporter: 'list',
  use: {
    baseURL: 'http://localhost:3000',
    trace: 'retain-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
})
