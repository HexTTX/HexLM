import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { cardBatchFixture } from './helpers/card-batch-fixtures'

const batch = cardBatchFixture({
  id: 'e2e-batch',
  order_no: 'ORD-E2E-DETAIL-0001',
  counts: { total: 3, unused: 1, redeemed: 1, revoked: 1 },
})

const cards = [
  { id: 'card-1', index: 1, state: 'unused', expires_at: '2026-12-27T00:00:00Z', redeemed_at: null, revoked_at: null, redeemed_by: null },
  {
    id: 'card-2', index: 2, state: 'redeemed', expires_at: '2026-12-27T00:00:00Z', redeemed_at: '2026-09-28T08:00:00Z', revoked_at: null,
    redeemed_by: { id: 'user-1', mode: 'account', user_name: 'a-user-with-a-rather-long-name', email_masked: '', phone_masked: '', dog_id: null },
  },
  { id: 'card-3', index: 3, state: 'revoked', expires_at: '2026-12-27T00:00:00Z', redeemed_at: null, revoked_at: '2026-09-28T09:00:00Z', redeemed_by: null },
]

async function mockBatchApi(page: Page, batchResponse: unknown = batch, cardsResponse: unknown[] = cards) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account' },
      '/api/v1/license/cards/e2e-batch': batchResponse,
      '/api/v1/license/cards/e2e-batch/cards': { items: cardsResponse },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function expectNoPageHorizontalOverflow(page: Page) {
  const viewport = await page.evaluate(() => ({
    clientWidth: document.documentElement.clientWidth,
    scrollWidth: document.documentElement.scrollWidth,
  }))
  expect(viewport.scrollWidth).toBe(viewport.clientWidth)
}

async function centerY(locator: Locator) {
  const box = await locator.boundingBox()
  expect(box).not.toBeNull()
  return box!.y + box!.height / 2
}

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test(`lays out the card batch header, summary and cards at ${viewport.width}px`, async ({ page }) => {
    await mockBatchApi(page)
    await page.setViewportSize(viewport)
    await page.goto('/license/cards/e2e-batch')

    const header = page.getByTestId('card-batch-detail-header')
    await expect(page.getByTestId('card-batch-detail-order-no')).toHaveText('ORD-E2E-DETAIL-0001')
    const headerCenter = await centerY(header)
    expect(Math.abs(await centerY(header.getByTestId('card-batch-detail-back')) - headerCenter)).toBeLessThanOrEqual(1)
    const revokeId = viewport.width >= 640 ? 'card-batch-detail-revoke' : 'card-batch-detail-revoke-mobile'
    await expect(header.getByTestId(revokeId)).toBeVisible()
    expect(Math.abs(await centerY(header.getByTestId(revokeId)) - headerCenter)).toBeLessThanOrEqual(1)

    // Summary labels in one grid row start at the same top, and every row has the same lefts.
    const labels = await page.getByTestId('card-batch-summary').locator('p.text-\\[10px\\]')
      .evaluateAll(elements => elements.map(element => element.getBoundingClientRect().toJSON() as DOMRect))
    expect(labels.length).toBe(7)
    const rows = new Map<number, DOMRect[]>()
    for (const box of labels) {
      const key = Math.round(box.y)
      rows.set(key, [...(rows.get(key) ?? []), box])
    }
    const lefts = [...rows.values()].map(row => row.map(box => Math.round(box.x)).sort((a, b) => a - b))
    for (let column = 0; column < lefts[0]!.length; column += 1) {
      for (const row of lefts) {
        if (row[column] !== undefined) expect(row[column]).toBe(lefts[0]![column])
      }
    }

    const cardRows = page.getByTestId('card-batch-card')
    await expect(cardRows).toHaveCount(3)
    const cellIds = viewport.width >= 1024
      ? ['card-batch-card-index', 'card-batch-card-state', 'card-batch-card-redeemer', 'card-batch-card-redeemed-at', 'card-batch-card-revoked-at', 'card-batch-card-actions']
      : ['card-batch-card-index', 'card-batch-card-state', 'card-batch-card-actions']
    const boxes = await Promise.all([0, 1, 2].map(index => Promise.all(cellIds.map(id => cardRows.nth(index).getByTestId(id).boundingBox()))))
    for (const [column, id] of cellIds.entries()) {
      for (const row of boxes.slice(1)) {
        expect(Math.abs(row[column]!.x - boxes[0]![column]!.x), `${id} left edge`).toBeLessThanOrEqual(0.5)
        expect(Math.abs(row[column]!.width - boxes[0]![column]!.width), `${id} width`).toBeLessThanOrEqual(0.5)
      }
    }
    if (viewport.width >= 1024) {
      for (const row of boxes) {
        for (const box of row) {
          expect(Math.abs(box!.y - row[0]!.y)).toBeLessThanOrEqual(0.5)
          expect(Math.abs(box!.y + box!.height - (row[0]!.y + row[0]!.height))).toBeLessThanOrEqual(0.5)
        }
      }
    }
    await expect(cardRows.nth(2).getByTestId('card-batch-card-revoke')).toHaveCount(0)
    await expectNoPageHorizontalOverflow(page)
  })
}

const trialBatch = cardBatchFixture({
  id: 'e2e-batch',
  order_no: 'ORD-E2E-TRIAL-0001',
  source: 'trial_issue',
  kind: 'trial',
  product_name: '试用卡 Days',
  grant: { kind: 'time', tier: 'Days', minutes: 1440, permanent: false, coins: 0 },
  handler_kind: 'operator',
  handler_name: 'E2E Admin',
  counts: { total: 120, unused: 120 },
})

const manyCards = Array.from({ length: 120 }, (_, index) => ({
  id: `card-${index + 1}`, index: index + 1, state: 'unused', expires_at: '2026-12-27T00:00:00Z', redeemed_at: null, revoked_at: null, redeemed_by: null,
}))

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test(`pages a large trial batch and keeps its controls aligned at ${viewport.width}px`, async ({ page }) => {
    await mockBatchApi(page, trialBatch, manyCards)
    await page.setViewportSize(viewport)
    await page.goto('/license/cards/e2e-batch')

    await expect(page.getByTestId('card-batch-card')).toHaveCount(50)
    const summary = page.getByTestId('card-batch-summary')
    await expect(summary).not.toContainText('商品')
    await expect(summary.locator('p.text-\\[10px\\]')).toHaveCount(6)

    const pagination = page.getByTestId('card-batch-card-pagination')
    await pagination.scrollIntoViewIfNeeded()
    const previous = await pagination.getByTestId('card-batch-card-previous').boundingBox()
    const next = await pagination.getByTestId('card-batch-card-next').boundingBox()
    expect(previous).not.toBeNull()
    expect(next).not.toBeNull()
    expect(Math.abs(previous!.y - next!.y)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(previous!.height - next!.height)).toBeLessThanOrEqual(0.5)

    await pagination.getByTestId('card-batch-card-next').click()
    await expect(page.getByTestId('card-batch-card-index').first()).toHaveText('#51')
    await expect(page.getByTestId('card-batch-card-toolbar')).toBeInViewport()
    await expectNoPageHorizontalOverflow(page)
  })
}
