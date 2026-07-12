import { test, expect } from '@playwright/test'
import { execSync } from 'node:child_process'
import { gotoReady } from './helpers'

const API_BASE = 'http://localhost:8080'
// tests/e2e -> frontend -> repo root, where docker-compose.yml lives.
const REPO_ROOT = process.cwd() + '/..'

function uniqueRef(prefix: string) {
  return `${prefix}-${Date.now()}-${Math.floor(Math.random() * 1000)}`
}

// PRD.md §9 TC-10: two separate browser contexts (not just tabs — contexts
// give each its own WebSocket connection, proving the update travels
// through the server's broadcast hub rather than same-tab client state).
// Posting in context A must update context B's /stock row with no reload
// and trigger the flash highlight, matched on (item_id, warehouse_id)
// together per PRD.md §8.
test('posting a document in one browser context updates /stock in another without reload, with row highlight', async ({ browser, request }) => {
  const warehouses = (await (await request.get(`${API_BASE}/api/warehouses`)).json()) as Array<{ id: string; code: string; name: string }>
  const items = (await (await request.get(`${API_BASE}/api/items`)).json()) as Array<{ id: string; sku: string; name: string }>
  const warehouse = warehouses.find((w) => w.code === 'WH-JKT')!
  const item = items.find((it) => it.sku === 'SKU-WASH')!

  const stockBefore = (await (await request.get(`${API_BASE}/api/items/${item.id}/stock`)).json()) as {
    balances: Array<{ warehouse: { id: string }; qty: number }>
  }
  const qtyBefore = stockBefore.balances.find((b) => b.warehouse.id === warehouse.id)?.qty ?? 0
  const qtyAfter = qtyBefore + 7

  const contextA = await browser.newContext()
  const contextB = await browser.newContext()
  const pageA = await contextA.newPage()
  const pageB = await contextB.newPage()

  await gotoReady(pageB, '/stock')
  await pageB.getByLabel('Warehouse').selectOption({ label: `${warehouse.code} — ${warehouse.name}` })

  const row = pageB.locator('tr').filter({ hasText: item.sku })
  await expect(row).toContainText(String(qtyBefore))

  await gotoReady(pageA, '/inventory/in/create')
  const ref = uniqueRef('E2E-WS')
  await pageA.getByLabel('Reference Number').fill(ref)
  await pageA.getByLabel('Warehouse').selectOption({ label: `${warehouse.code} — ${warehouse.name}` })
  await pageA.getByLabel('Doc Date').fill('2020-04-01')
  const firstLineRow = pageA.locator('table tbody tr').first()
  await firstLineRow.locator('select').selectOption({ label: `${item.sku} — ${item.name}` })
  await firstLineRow.locator('input[type="number"]').nth(0).fill('7')
  await firstLineRow.locator('input[type="number"]').nth(1).fill('1')
  await pageA.getByRole('button', { name: 'Create' }).click()
  await expect(pageA).toHaveURL(/\/inventory\/in\/[0-9a-f-]+$/)

  await pageA.getByRole('button', { name: 'Post' }).click()
  const dialog = pageA.getByRole('dialog')
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Post' }).click()
  await expect(pageA.getByText('posted', { exact: true })).toBeVisible()

  // pageB was never reloaded — this must come purely from the WS event.
  await expect(row).toContainText(String(qtyAfter))
  await expect(row).toHaveClass(/bg-yellow-100/)

  await contextA.close()
  await contextB.close()
})

// PRD.md §8 "UX wajib (TC-10)": connection indicator + auto-reconnect with
// backoff. Tried `context.setOffline(true)` first — confirmed via
// Playwright's page.on('websocket') tracking that it does NOT close an
// already-established WebSocket in this Chromium/Playwright combination
// (the connection just sits there, indicator stays "Connected", no close
// event ever fires). Stopping the backend container is the real thing
// this UX is meant to survive anyway: graceful shutdown (PRD.md §3 "Production
// practices") closes WS connections server-side, which is what actually
// drives the frontend's close handler → reconnecting state → backoff retry.
test('dropping the connection shows a reconnecting indicator and auto-reconnects', async ({ browser }) => {
  const context = await browser.newContext()
  const page = await context.newPage()
  await gotoReady(page, '/stock')

  const indicator = page.getByTestId('connection-indicator')
  await expect(indicator).toHaveText(/Connected/)

  execSync('docker compose stop backend', { cwd: REPO_ROOT })
  await expect(indicator).toHaveText(/Reconnecting/, { timeout: 15_000 })

  execSync('docker compose start backend', { cwd: REPO_ROOT })
  await expect(indicator).toHaveText(/Connected/, { timeout: 30_000 })

  await context.close()
})
