import { test, expect } from '@playwright/test'
import { gotoReady } from './helpers'

const API_BASE = 'http://localhost:8080'

function uniqueRef(prefix: string) {
  return `${prefix}-${Date.now()}-${Math.floor(Math.random() * 1000)}`
}

// Exercises PRD.md §9 "TC-05 di UI". Setup (draining any pre-existing
// SKU-BOLT/WH-JKT balance, then posting two fresh dated batches — 50 older,
// 30 newer) goes through the API directly rather than the seed data: the
// seed's own BOLT batches (PLAN.md Phase 12) get consumed a little more
// every time this test runs against a stack that isn't reset between runs,
// so asserting against seed's exact numbers would only pass once per fresh
// `docker compose up`. Draining + re-seeding here makes the test
// deterministic regardless of run history. The actual assertions still go
// through the real /inventory/out/create → post → detail UI flow, which is
// the part under test.
test('posting an Out across two batches shows the correct FIFO allocation split', async ({ page, request }) => {
  const warehouses = (await (await request.get(`${API_BASE}/api/warehouses`)).json()) as Array<{ id: string; code: string }>
  const items = (await (await request.get(`${API_BASE}/api/items`)).json()) as Array<{ id: string; sku: string }>
  const warehouse = warehouses.find((w) => w.code === 'WH-JKT')!
  const item = items.find((it) => it.sku === 'SKU-BOLT')!

  const stock = (await (await request.get(`${API_BASE}/api/items/${item.id}/stock`)).json()) as {
    balances: Array<{ warehouse: { id: string }; qty: number }>
  }
  const existingQty = stock.balances.find((b) => b.warehouse.id === warehouse.id)?.qty ?? 0

  if (existingQty > 0) {
    const drain = await (
      await request.post(`${API_BASE}/api/inventory-outs`, {
        data: {
          reference_number: uniqueRef('SETUP-DRAIN'),
          warehouse_id: warehouse.id,
          doc_date: '2020-01-01',
          lines: [{ item_id: item.id, quantity: existingQty }],
        },
      })
    ).json()
    await request.post(`${API_BASE}/api/inventory-outs/${drain.id}/post`)
  }

  const batchA = await (
    await request.post(`${API_BASE}/api/inventory-ins`, {
      data: {
        reference_number: uniqueRef('SETUP-IN-A'),
        warehouse_id: warehouse.id,
        doc_date: '2020-02-01',
        lines: [{ item_id: item.id, quantity: 50, unit_cost: 10 }],
      },
    })
  ).json()
  await request.post(`${API_BASE}/api/inventory-ins/${batchA.id}/post`)

  const batchB = await (
    await request.post(`${API_BASE}/api/inventory-ins`, {
      data: {
        reference_number: uniqueRef('SETUP-IN-B'),
        warehouse_id: warehouse.id,
        doc_date: '2020-02-10',
        lines: [{ item_id: item.id, quantity: 30, unit_cost: 11 }],
      },
    })
  ).json()
  await request.post(`${API_BASE}/api/inventory-ins/${batchB.id}/post`)

  const ref = uniqueRef('E2E-OUT-FIFO')

  await gotoReady(page, '/inventory/out/create')

  await page.getByLabel('Reference Number').fill(ref)
  await page.getByLabel('Warehouse').selectOption({ label: 'WH-JKT — Jakarta Warehouse' })
  await page.getByLabel('Doc Date').fill('2020-03-01')

  const firstLineRow = page.locator('table tbody tr').first()
  await firstLineRow.locator('select').selectOption({ label: 'SKU-BOLT — Steel Bolt 10mm' })
  await firstLineRow.locator('input[type="number"]').first().fill('60')

  await page.getByRole('button', { name: 'Create' }).click()

  await expect(page).toHaveURL(/\/inventory\/out\/[0-9a-f-]+$/)
  await expect(page.getByRole('heading', { name: ref })).toBeVisible()
  await expect(page.getByText('draft', { exact: true })).toBeVisible()

  await page.getByRole('button', { name: 'Post' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Post' }).click()

  await expect(page.getByText('posted', { exact: true })).toBeVisible()

  const allocationRows = page.locator('table').filter({ hasText: 'Batch Received At' }).locator('tbody tr')
  await expect(allocationRows).toHaveCount(2)

  await expect(allocationRows.nth(0)).toContainText('2020-02-01')
  await expect(allocationRows.nth(0)).toContainText('50')
  await expect(allocationRows.nth(1)).toContainText('2020-02-10')
  await expect(allocationRows.nth(1)).toContainText('10')
})
