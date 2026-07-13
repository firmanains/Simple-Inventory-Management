import type { Page } from '@playwright/test'

// The frontend container runs `npm run dev` (hot-reload, intentional for
// local dev ergonomics — PLAN.md never asked for a production frontend
// image). Nuxt's dev server compiles each route on first request, so a
// bare `page.goto` can hand control back to Playwright before Vue finishes
// hydrating; interacting with a <select> in that window gets silently
// discarded when hydration reconciles the DOM against the (still-empty)
// v-model state right after. Waiting for network activity to settle
// covers the on-demand compile + hydration without a fixed sleep.
export async function gotoReady(page: Page, path: string) {
  await page.goto(path)
  await page.waitForLoadState('networkidle')
}
