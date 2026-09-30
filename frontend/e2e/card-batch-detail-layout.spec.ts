import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { cardBatchFixture } from './helpers/card-batch-fixtures'

// One batch with every optional field filled and one with every optional field empty.
const filled = cardBatchFixture({
  id: 'e2e-batch',
  order_no: 'ORD-E2E-DETAIL-0001',
  source: 'wholesale',
  handler_kind: 'agent',
  handler_name: '老王',
  remark: '渠道补货',
  counts: { total: 4, unused: 1, redeemed: 2, revoked: 1 },
})

const sparse = cardBatchFixture({
  id: 'e2e-sparse',
  order_no: 'ORD-E2E-SPARSE-0001',
  product_name: '',
  expires_at: null,
  handler_kind: '',
  handler_name: '',
  remark: '',
  counts: { total: 4, unused: 1, redeemed: 2, revoked: 1 },
})

// A card with a revoke button, a redeemed one, one whose redeemer was erased and one already revoked.
const cards = [
  { id: 'card-1', index: 1, state: 'unused', expires_at: '2026-12-27T00:00:00Z', redeemed_at: null, revoked_at: null, redeemed_by: null },
  {
    id: 'card-2', index: 2, state: 'redeemed', expires_at: '2026-12-27T00:00:00Z', redeemed_at: '2026-09-28T08:00:00Z', revoked_at: null,
    redeemed_by: { id: 'user-1', mode: 'account', user_name: 'a-user-with-a-rather-long-name', email_masked: '', phone_masked: '', dog_serial: null },
  },
  { id: 'card-3', index: 3, state: 'redeemed', expires_at: '2026-12-27T00:00:00Z', redeemed_at: '2026-09-28T08:30:00Z', revoked_at: null, redeemed_by: null },
  { id: 'card-4', index: 4, state: 'revoked', expires_at: '2026-12-27T00:00:00Z', redeemed_at: null, revoked_at: '2026-09-28T09:00:00Z', redeemed_by: null },
]

const trialBatch = cardBatchFixture({
  id: 'e2e-trial',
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

const revokedBatch = cardBatchFixture({ id: 'e2e-revoked', order_no: 'ORD-E2E-REVOKED-0001', counts: { total: 1, unused: 0, revoked: 1 } })

async function mockBatchApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account' },
      '/api/v1/license/cards': { items: [filled, sparse, trialBatch], total: 3 },
      '/api/v1/license/cards/e2e-batch': filled,
      '/api/v1/license/cards/e2e-batch/cards': { items: cards },
      '/api/v1/license/cards/e2e-sparse': sparse,
      '/api/v1/license/cards/e2e-sparse/cards': { items: cards },
      '/api/v1/license/cards/e2e-trial': trialBatch,
      '/api/v1/license/cards/e2e-trial/cards': { items: manyCards },
      '/api/v1/license/cards/e2e-revoked': revokedBatch,
      '/api/v1/license/cards/e2e-revoked/cards': { items: [cards[3]] },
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

async function box(locator: Locator) {
  const value = await locator.boundingBox()
  expect(value).not.toBeNull()
  return value!
}

async function centerY(locator: Locator) {
  const value = await box(locator)
  return value.y + value.height / 2
}

async function openDialog(page: Page, batchId: string, orderNo: string) {
  await page.goto(`/license/cards?batch=${batchId}`)
  const dialog = page.getByTestId('card-batch-detail-dialog')
  await expect(dialog.getByTestId('card-batch-detail-order-no')).toHaveText(orderNo)
  // Let the open animation settle before measuring.
  await page.waitForTimeout(300)
  return dialog
}

test.beforeEach(async ({ page }) => {
  await mockBatchApi(page)
})

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  for (const batch of [filled, sparse]) {
    test(`lays out the batch dialog for ${batch.id} at ${viewport.width}px`, async ({ page }) => {
      await page.setViewportSize(viewport)
      const dialog = await openDialog(page, batch.id, batch.order_no)
      const header = dialog.getByTestId('card-batch-detail-header')

      // Desktop: a wide dialog no taller than 85% of the screen. Phone: the whole screen.
      const dialogBox = await box(dialog)
      if (viewport.width >= 640) {
        expect(dialogBox.width).toBeLessThanOrEqual(960)
        expect(dialogBox.width).toBeGreaterThanOrEqual(900)
        expect(dialogBox.x + dialogBox.width / 2).toBeCloseTo(viewport.width / 2, 0)
        expect(dialogBox.height).toBeLessThanOrEqual(viewport.height * 0.85 + 0.5)
      } else {
        expect(dialogBox).toEqual({ x: 0, y: 0, width: viewport.width, height: viewport.height })
      }

      // The order block, the revoke button and the close button share one center line; the two
      // buttons share one height, and the header's edges are the summary card's edges.
      const orderBlock = header.locator(':scope > *').first()
      const revoke = header.getByTestId(viewport.width >= 640 ? 'card-batch-detail-revoke' : 'card-batch-detail-revoke-mobile')
      const close = header.getByTestId('card-batch-detail-close')
      await expect(revoke).toBeVisible()
      const headerCenter = await centerY(orderBlock)
      for (const control of [revoke, close]) {
        expect(Math.abs(await centerY(control) - headerCenter)).toBeLessThanOrEqual(1)
      }
      const [revokeBox, closeBox] = [await box(revoke), await box(close)]
      expect(revokeBox.height).toBe(closeBox.height)
      if (viewport.width < 640) expect(revokeBox.width).toBe(closeBox.width)
      const summaryCard = await box(dialog.getByTestId('card-batch-summary'))
      expect(Math.abs((await box(orderBlock)).x - summaryCard.x)).toBeLessThanOrEqual(1.5)
      expect(Math.abs(closeBox.x + closeBox.width - (summaryCard.x + summaryCard.width))).toBeLessThanOrEqual(1.5)

      // Summary labels in one grid row start at the same top, and every row has the same lefts;
      // an empty optional field shows a dash.
      const labels = await dialog.getByTestId('card-batch-summary').locator('p.text-\\[10px\\]')
        .evaluateAll(elements => elements.map(element => element.getBoundingClientRect().toJSON() as DOMRect))
      expect(labels.length).toBe(7)
      const rows = new Map<number, DOMRect[]>()
      for (const label of labels) {
        const key = Math.round(label.y)
        rows.set(key, [...(rows.get(key) ?? []), label])
      }
      const lefts = [...rows.values()].map(row => row.map(item => Math.round(item.x)).sort((a, b) => a - b))
      for (let column = 0; column < lefts[0]!.length; column += 1) {
        for (const row of lefts) {
          if (row[column] !== undefined) expect(row[column]).toBe(lefts[0]![column])
        }
      }
      const summaryText = await dialog.getByTestId('card-batch-summary').innerText()
      if (batch === sparse) expect(summaryText.match(/—/g)?.length).toBe(4)
      else expect(summaryText).not.toContain('—')

      // Card columns line up across rows, whether or not a row has a revoke button.
      const cardRows = dialog.getByTestId('card-batch-card')
      await expect(cardRows).toHaveCount(4)
      const cellIds = viewport.width >= 1024
        ? ['card-batch-card-index', 'card-batch-card-state', 'card-batch-card-redeemer', 'card-batch-card-redeemed-at', 'card-batch-card-revoked-at', 'card-batch-card-actions']
        : ['card-batch-card-index', 'card-batch-card-state', 'card-batch-card-actions']
      const boxes = await Promise.all([0, 1, 2, 3].map(index => Promise.all(cellIds.map(id => cardRows.nth(index).getByTestId(id).boundingBox()))))
      for (const [column, id] of cellIds.entries()) {
        for (const row of boxes.slice(1)) {
          expect(Math.abs(row[column]!.x - boxes[0]![column]!.x), `${id} left edge`).toBeLessThanOrEqual(0.5)
          expect(Math.abs(row[column]!.width - boxes[0]![column]!.width), `${id} width`).toBeLessThanOrEqual(0.5)
        }
      }
      if (viewport.width >= 1024) {
        for (const row of boxes) {
          for (const cell of row) {
            expect(Math.abs(cell!.y - row[0]!.y)).toBeLessThanOrEqual(0.5)
            expect(Math.abs(cell!.y + cell!.height - (row[0]!.y + row[0]!.height))).toBeLessThanOrEqual(0.5)
          }
        }
        await expect(cardRows.nth(2).getByTestId('card-batch-card-redeemer')).toHaveText('已注销')
      }
      await expect(cardRows.nth(3).getByTestId('card-batch-card-revoke')).toHaveCount(0)
      await expectNoPageHorizontalOverflow(page)
    })
  }

  test(`pages a large trial batch inside the dialog and keeps its header fixed at ${viewport.width}px`, async ({ page }) => {
    await page.setViewportSize(viewport)
    const dialog = await openDialog(page, 'e2e-trial', 'ORD-E2E-TRIAL-0001')
    const header = dialog.getByTestId('card-batch-detail-header')
    const body = dialog.getByTestId('card-batch-detail-body')

    await expect(dialog.getByTestId('card-batch-card')).toHaveCount(50)
    const summary = dialog.getByTestId('card-batch-summary')
    await expect(summary).not.toContainText('商品')
    await expect(summary.locator('p.text-\\[10px\\]')).toHaveCount(6)

    // A long list fills the dialog to its cap and scrolls under the header, which stays put.
    const fullBox = await box(dialog)
    if (viewport.width >= 640) expect(fullBox.height).toBeCloseTo(viewport.height * 0.85, 0)
    else expect(fullBox.height).toBe(viewport.height)
    const headerBefore = await box(header)
    const pagination = dialog.getByTestId('card-batch-card-pagination')
    await pagination.scrollIntoViewIfNeeded()
    await expect.poll(() => body.evaluate(element => element.scrollTop)).toBeGreaterThan(0)
    expect(await box(header)).toEqual(headerBefore)

    // The rows reach the same right edge as the header while the scrollbar shows.
    const closeBox = await box(header.getByTestId('card-batch-detail-close'))
    const firstRow = await box(dialog.getByTestId('card-batch-card').first())
    expect(Math.abs(firstRow.x + firstRow.width - (closeBox.x + closeBox.width))).toBeLessThanOrEqual(1.5)

    const previous = await box(pagination.getByTestId('card-batch-card-previous'))
    const next = await box(pagination.getByTestId('card-batch-card-next'))
    expect(Math.abs(previous.y - next.y)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(previous.height - next.height)).toBeLessThanOrEqual(0.5)

    // Paging brings the card list back to the top of the dialog's scroll area.
    await pagination.getByTestId('card-batch-card-next').click()
    await expect(page).toHaveURL(/batch_page=2/)
    await expect(dialog.getByTestId('card-batch-card-index').first()).toHaveText('#51')
    const toolbar = dialog.getByTestId('card-batch-card-toolbar')
    await expect(toolbar).toBeInViewport()
    await expect.poll(async () => Math.abs((await box(toolbar)).y - (await box(body)).y)).toBeLessThanOrEqual(1)
    expect(await box(header)).toEqual(headerBefore)
    await expectNoPageHorizontalOverflow(page)
  })
}

test('drops the revoke button once the whole batch is revoked and keeps the close button in place', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  const full = await openDialog(page, 'e2e-batch', 'ORD-E2E-DETAIL-0001')
  const closeWithRevoke = await box(full.getByTestId('card-batch-detail-close'))

  const dialog = await openDialog(page, 'e2e-revoked', 'ORD-E2E-REVOKED-0001')
  await expect(dialog.getByTestId('card-batch-detail-revoke')).toHaveCount(0)
  await expect(dialog.getByTestId('card-batch-detail-revoke-mobile')).toHaveCount(0)
  expect(await box(dialog.getByTestId('card-batch-detail-close'))).toEqual(closeWithRevoke)
})
