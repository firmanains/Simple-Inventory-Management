import { test, expect } from '@playwright/test'
import { gotoReady } from './helpers'

function uniqueRef(prefix: string) {
  return `${prefix}-${Date.now()}-${Math.floor(Math.random() * 1000)}`
}

test('create Inventory In via UI, it appears in the list, and posting flips the status badge', async ({ page }) => {
  const ref = uniqueRef('E2E-IN')

  await gotoReady(page, '/inventory/in/create')

  await page.getByLabel('Reference Number').fill(ref)
  await page.getByLabel('Warehouse').selectOption({ index: 1 })
  await page.getByLabel('Doc Date').fill('2026-06-01')

  const firstLineRow = page.locator('table tbody tr').first()
  await firstLineRow.locator('select').selectOption({ index: 1 })
  await firstLineRow.locator('input[type="number"]').nth(0).fill('10')
  await firstLineRow.locator('input[type="number"]').nth(1).fill('5')

  await page.getByRole('button', { name: 'Create' }).click()

  // create.vue navigates to the detail page on success.
  await expect(page).toHaveURL(/\/inventory\/in\/[0-9a-f-]+$/)
  await expect(page.getByRole('heading', { name: ref })).toBeVisible()
  await expect(page.getByText('draft', { exact: true })).toBeVisible()

  // "muncul di list"
  await gotoReady(page, '/inventory/in')
  const row = page.getByRole('row', { name: new RegExp(ref) })
  await expect(row).toBeVisible()

  // "buka detail"
  await row.getByRole('link', { name: 'View' }).click()
  await expect(page).toHaveURL(/\/inventory\/in\/[0-9a-f-]+$/)
  await expect(page.getByRole('heading', { name: ref })).toBeVisible()

  // "post → status badge berubah jadi posted"
  await page.getByRole('button', { name: 'Post' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Post' }).click()

  await expect(page.getByText('posted', { exact: true })).toBeVisible()
})
