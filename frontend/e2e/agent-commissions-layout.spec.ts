import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// 渠道分销 › 佣金结算: the three tabs, the toolbar and the list share their edges at every width, badges
// and buttons keep one column, the payout dialog follows the form dialog rules, and phones keep
// every line unbroken.

const DESKTOP = { width: 1440, height: 900 }
const LAPTOP = { width: 1024, height: 768 }
const PHONE = { width: 390, height: 844 }

const dues = [
  { agent_id: 'ag-1', agent_name: '星河数码科技有限公司', agent_kind: 'Wholesaler', count: 12, amount_minor: 35880, clawback_count: 1, clawback_minor: -1495,
    earliest_at: '2026-08-20T10:00:00+08:00' },
  { agent_id: 'ag-2', agent_name: '李四', agent_kind: 'Promoter', count: 3, amount_minor: 890, clawback_count: 0, clawback_minor: 0,
    earliest_at: '2026-09-01T10:00:00+08:00' },
]
const commission = {
  commission_id: 'cm-1', purchase_id: 'pu-1', order_code: 'tme8jf7b', app_id: 'Hex-5c25-e685', app_name: '绘图工坊', item_words: '专业版 · 月卡 · 30 天',
  order_amount_minor: 2990, agent_id: 'ag-1', agent_name: '星河数码科技有限公司', tier: 'Seller', clawback: false, amount_minor: 151, status: 'Locked',
  accrued_at: '2026-10-03T12:00:00+08:00', settlable_at: '2026-11-02T12:00:00+08:00', settled_at: null, payout_ref: '',
}
const commissions = [
  commission,
  { ...commission, commission_id: 'cm-2', agent_id: 'ag-2', agent_name: '李四', tier: 'Upline1', amount_minor: 89, status: 'Settlable' },
  { ...commission, commission_id: 'cm-3', clawback: true, amount_minor: -151, status: 'Settled', settled_at: '2026-11-03T10:00:00+08:00',
    payout_ref: 'BANK-2026-11-03-0001' },
  { ...commission, commission_id: 'cm-4', status: 'Revoked' },
]
const payouts = [
  { agent_id: 'ag-1', agent_name: '星河数码科技有限公司', payout_ref: 'BANK-2026-11-03-0001', count: 12, amount_minor: 35880,
    settled_at: '2026-11-03T10:00:00+08:00', settled_by: 'owner-1', settled_by_name: '会长甲' },
]

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' }],
      '/api/v1/apps/Hex-5c25-e685': { app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' },
      '/api/v1/agents': { items: [{ id: 'ag-1', name: '星河数码科技有限公司' }, { id: 'ag-2', name: '李四' }], total: 2 },
      '/api/v1/agents/commissions/queue': { items: dues, cutoff: '2026-11-01T00:00:00+08:00' },
      '/api/v1/agents/commissions': { items: commissions, total: commissions.length },
      '/api/v1/agents/commissions/payouts': { items: payouts, total: payouts.length },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function boxOf(locator: Locator) {
  return locator.evaluate(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }
  })
}

async function boxesOf(locator: Locator) {
  return locator.evaluateAll(elements => elements.map(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }
  }))
}

const near = (a: number, b: number, tolerance = 0.5) => expect(Math.abs(a - b)).toBeLessThanOrEqual(tolerance)

async function openPage(page: Page, size: { width: number; height: number }, tab = '') {
  await mockApi(page)
  await page.setViewportSize(size)
  await page.goto(`/agent/ledger${tab ? `?tab=${tab}` : ''}`)
}

// Every row keeps its parts on the row's center line and in one column. Buttons share their right
// edge; a part listed with 'left' starts its column, as the state badges do under the wide header.
async function expectRowsLineUp(page: Page, row: string, parts: (string | [string, 'left' | 'right'])[]) {
  const rows = await boxesOf(page.getByTestId(row))
  for (const entry of parts) {
    const [part, edge] = typeof entry === 'string' ? [entry, 'right' as const] : entry
    const boxes = await boxesOf(page.getByTestId(part))
    expect(boxes).toHaveLength(rows.length)
    boxes.forEach((box, index) => {
      near(box[edge], boxes[0]![edge])
      expect(Math.abs(box.top + box.height / 2 - (rows[index]!.top + rows[index]!.height / 2))).toBeLessThanOrEqual(1)
    })
  }
}

async function expectListOnContent(page: Page, list: string) {
  const card = await boxOf(page.getByTestId(list).locator('xpath=ancestor::*[contains(@class,"app-content-panel")][1]'))
  const content = await boxOf(page.getByTestId('commissions-content'))
  near(card.left, content.left)
  near(card.right, content.right)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width)
}

for (const size of [DESKTOP, PHONE]) {
  const phone = size.width < 640

  test(`the payout queue lines up and its dialog follows the form rules at ${size.width}px`, async ({ page }) => {
    await openPage(page, size)
    await expect(page.getByTestId('payout-due-row')).toHaveCount(dues.length)
    await expect(page.getByTestId('commissions-tabs').getByRole('tab')).toHaveText(['打款队列', '佣金明细', '打款记录'])
    await expect(page.getByTestId('commissions-footer-count')).toContainText('合计 ¥367.70')
    await expectListOnContent(page, 'commissions-queue-list')
    await expectRowsLineUp(page, 'payout-due-row', ['payout-due-amount', 'payout-due-mark'])
    // The queue has no toolbar, so its tabs keep a row of their own and the kind gets a column.
    const content = await boxOf(page.getByTestId('commissions-content'))
    near((await boxOf(page.getByTestId('commissions-tabs'))).left, content.left)
    if (!phone) await expect(page.getByTestId('payout-due-kind')).toHaveText(['批发型', '推广型'])
    const cutoff = await boxOf(page.getByTestId('commissions-cutoff'))
    expect(cutoff.height).toBeLessThanOrEqual(17)
    if (phone) await expectNoWrappedText(page.getByTestId('commissions-page'))

    await page.getByTestId('payout-due-mark').first().click()
    const dialog = page.getByRole('dialog')
    await waitForDialogSettled(dialog)
    if (phone) {
      await expectHeaderRow(dialog, 'payout-mark', { phone: true })
      await expectNoWrappedText(dialog)
    } else {
      await expectHeaderRow(dialog, 'payout-mark', { bodyEdge: dialog.getByTestId('payout-mark-body') })
    }
    await expect.poll(() => page.evaluate(() => document.activeElement?.id)).toBe('payout-mark-ref')
    await expect(dialog.getByTestId('payout-mark-amount')).toHaveText('¥358.80（含扣回 −¥14.95）')
    await expect(dialog.getByTestId('payout-mark-submit')).toBeDisabled()
  })

  test(`the commission list keeps its toolbar on the list's edges at ${size.width}px`, async ({ page }) => {
    await openPage(page, size, 'commissions')
    await expect(page.getByTestId('commission-row')).toHaveCount(commissions.length)
    await expect(page.getByTestId('commission-status')).toHaveText(['锁定', '可结', '已结', '已冲销'])
    await expectListOnContent(page, 'commissions-list')
    // Phones keep the state at the far right of each card; the wide list gives it a column of its own.
    await expectRowsLineUp(page, 'commission-row', [['commission-status', phone ? 'right' : 'left'], 'commission-open'])
    if (!phone) await expectRowsLineUp(page, 'commission-row', ['commission-amount'])
    if (!phone) await expect(page.getByTestId('commissions-list-header')).toBeVisible()

    const tabs = await boxOf(page.getByTestId('commissions-tabs'))
    const search = await boxOf(page.getByTestId('commissions-search'))
    const lineFilter = await boxOf(page.getByTestId('commissions-line-filter'))
    const content = await boxOf(page.getByTestId('commissions-content'))
    // The tabs open the toolbar row on wide screens and take a row of their own above it on phones.
    near(phone ? search.left : tabs.left, content.left)
    if (!phone) near(tabs.top + tabs.height / 2, search.top + search.height / 2)
    near(lineFilter.right, content.right)
    if (phone) {
      // The search takes a row; the three selects share the next one in equal thirds.
      const selects = [page.getByTestId('commissions-status-select'), page.getByTestId('commissions-agent-filter'), page.getByTestId('commissions-line-filter')]
      await expectControlRow(selects, 36)
      const [status, agent, line] = await Promise.all(selects.map(boxOf))
      near(status!.width, agent!.width)
      near(agent!.width, line!.width)
      expect(status!.top).toBeGreaterThan(search.bottom)
      await expectNoWrappedText(page.getByTestId('commissions-page'))
      for (const row of await boxesOf(page.getByTestId('commission-row'))) expect(row.height).toBeLessThanOrEqual(64)
    } else {
      await expect(page.getByTestId('commissions-status-select')).toBeHidden()
      await expectControlRow([page.getByTestId('commissions-search'), page.getByTestId('commissions-agent-filter'), page.getByTestId('commissions-line-filter')], 36)
      const tabs = await boxOf(page.getByTestId('commissions-status-filter'))
      near(tabs.top + tabs.height / 2, search.top + search.height / 2)
    }
  })

  test(`the payout records lead to the commissions they settled at ${size.width}px`, async ({ page }) => {
    await openPage(page, size, 'payouts')
    await expect(page.getByTestId('payout-record-row')).toHaveCount(payouts.length)
    await expectListOnContent(page, 'commissions-payout-list')
    await expectRowsLineUp(page, 'payout-record-row', ['payout-record-open'])
    if (phone) await expectNoWrappedText(page.getByTestId('commissions-page'))
    await page.getByTestId('payout-record-open').click()
    await expect(page).toHaveURL(/tab=commissions&q=BANK-2026-11-03-0001/)
    await expect(page.getByTestId('commissions-search')).toHaveValue('BANK-2026-11-03-0001')
  })
}

test('a laptop swaps the status tabs for a select and keeps one toolbar row', async ({ page }) => {
  await openPage(page, LAPTOP, 'commissions')
  await expect(page.getByTestId('commission-row')).toHaveCount(commissions.length)
  await expect(page.getByTestId('commissions-status-filter')).toBeHidden()
  await expectControlRow([
    page.getByTestId('commissions-search'), page.getByTestId('commissions-status-select'), page.getByTestId('commissions-agent-filter'),
    page.getByTestId('commissions-line-filter'),
  ], 36)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(LAPTOP.width)
})
