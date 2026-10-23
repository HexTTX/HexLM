import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// 财务审计 › 销售流水: the toolbar, the period card and the list share their edges at every width,
// amounts and buttons keep one column, the range dialog follows the form dialog rules, and phones
// keep every line unbroken.

const DESKTOP = { width: 1440, height: 900 }
const LAPTOP = { width: 1024, height: 768 }
const PHONE = { width: 390, height: 844 }

const receipt = {
  kind: 'receipt', at: '2026-10-03T15:29:44+08:00', amount_minor: 1990, currency: 'CNY', purchase_id: 'pu-direct', order_code: 'ZxCtQmGm',
  app_id: 'Hex-5c25-e685', app_name: '绘图工坊', source: 'direct', item_words: '月卡 · 30 天', pay_channel: '', wallet: '', merchant_name: '',
  offline: true, out_trade_no: '', platform_txn_id: 'BANK-2026-10-03-001', ask_id: '', out_refund_no: '', refund_reason: '',
  agent_id: '', agent_name: '', payout_ref: '', payout_count: 0,
}
const entries = [
  { ...receipt, kind: 'commission', at: '2026-10-03T16:00:00+08:00', amount_minor: -150, purchase_id: '', order_code: '', app_id: '', app_name: '',
    source: '', item_words: '', platform_txn_id: '', offline: false, agent_id: 'ag-1', agent_name: '星河数码科技有限公司',
    payout_ref: 'BANK-2026-10-03-PAY-0001', payout_count: 12 },
  { ...receipt, kind: 'refund', at: '2026-10-03T15:31:00+08:00', amount_minor: -1990, ask_id: 'ra1', refund_reason: '客户退订，钱已在线下转回原账户' },
  receipt,
  { ...receipt, at: '2026-10-03T04:07:00+08:00', amount_minor: 2990, purchase_id: 'pu-shop', order_code: 'tme8jf7b', source: 'shop',
    item_words: '专业版 · 月卡 · 30 天', pay_channel: 'Aggregator', wallet: 'WeChat', merchant_name: '主商户', offline: false,
    out_trade_no: 'ptmnSjRyX62384AcGu', platform_txn_id: '4200002931202610031234567890' },
  { ...receipt, kind: 'refund', at: '2026-10-03T05:37:00+08:00', amount_minor: -2990, purchase_id: 'pu-shop', order_code: 'tme8jf7b', source: 'shop',
    item_words: '专业版 · 月卡 · 30 天', pay_channel: 'Aggregator', wallet: 'WeChat', offline: false, out_trade_no: 'ptmnSjRyX62384AcGu',
    platform_txn_id: '4200002931202610031234567890', ask_id: 'ra2', out_refund_no: 'rfnS6gmDpqAn5ZdoZL', refund_reason: '买错版本了' },
]
const summary = { receipt_count: 2, receipt_minor: 4980, refund_count: 2, refund_minor: 4980, commission_count: 1, commission_minor: 150, net_minor: -150 }
const order = {
  purchase_id: 'pu-shop', order_code: 'tme8jf7b', app_id: 'Hex-5c25-e685', app_name: '绘图工坊', source: 'shop', item_type: 'TIME', item_code: 'Mont',
  item_words: '专业版 · 月卡 · 30 天', amount_minor: 2990, currency: 'CNY', status: 'Refunded', overdue: false,
  purchased_at: '2026-10-03T04:00:00+08:00', paid_at: '2026-10-03T04:07:00+08:00', fulfilled_at: '2026-10-03T04:07:00+08:00',
  pay_channel: 'Aggregator', wallet: 'WeChat', out_trade_no: 'ptmnSjRyX62384AcGu', platform_txn_id: '4200002931202610031234567890', buyer: null,
  advertiser: '', created_by_name: '', note: '', card_total: 1, card_redeemed: 0, refund_ask_id: 'ra2', refund_status: 'Refunded',
}

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const url = new URL(route.request().url())
    const path = url.pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' }],
      '/api/v1/apps/Hex-5c25-e685': { app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' },
      '/api/v1/ledger/sales': { items: entries, total: entries.length, summary, from: url.searchParams.get('from') ?? '2026-10-01', to: url.searchParams.get('to') ?? '2026-10-31' },
      '/api/v1/ledger/sales/merchants': { items: [{ merchant_config_id: 'mc-1', name: '主商户', pay_channel: 'Aggregator', wallet: 'WeChat' }] },
      '/api/v1/market/orders/pu-shop': order,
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

const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(0.5)

async function openPage(page: Page, size: { width: number; height: number }) {
  await mockApi(page)
  await page.setViewportSize(size)
  await page.goto('/audit/sales')
  await expect(page.getByTestId('ledger-row')).toHaveCount(entries.length)
}

async function expectEdgesLineUp(page: Page) {
  const search = await boxOf(page.locator('#ledger-search'))
  const line = await boxOf(page.getByTestId('ledger-line-filter'))
  const period = await boxOf(page.getByTestId('ledger-period-card'))
  const list = await boxOf(page.getByTestId('ledger-list').locator('xpath=ancestor::*[contains(@class,"app-content-panel")][1]'))
  for (const card of [period, list]) {
    near(card.left, search.left)
    near(card.right, line.right)
  }
  // Below lg the amount closes the title line, from lg it has its own column: measure the shown copy.
  const amounts = await boxesOf(page.locator('[data-testid="ledger-amount"]:visible'))
  const buttons = await boxesOf(page.getByTestId('ledger-open'))
  amounts.forEach(amount => near(amount.right, amounts[0]!.right))
  buttons.forEach(button => near(button.right, buttons[0]!.right))
}

test('desktop keeps one toolbar row with the kind tabs, and the period card and list on its edges', async ({ page }) => {
  await openPage(page, DESKTOP)
  await expect(page.getByTestId('ledger-kind-select')).toBeHidden()
  await expect(page.getByTestId('ledger-kind-all')).toHaveText('全部')
  await expectControlRow([
    page.locator('#ledger-search'), page.getByTestId('ledger-source-filter'), page.getByTestId('ledger-merchant-filter'), page.getByTestId('ledger-line-filter'),
  ], 36)
  await expectEdgesLineUp(page)
  await expect(page.getByTestId('ledger-period-words')).toHaveText('2026 年 10 月')
  await expect(page.locator('[data-testid="ledger-amount"]:visible')).toHaveText(['−¥1.50', '−¥19.90', '+¥19.90', '+¥29.90', '−¥29.90'])
  await expect(page.getByTestId('ledger-kind-commission')).toHaveText('佣金')
  await expect(page.getByTestId('ledger-item').first()).toHaveText('打给 星河数码科技有限公司')
  // The four totals share one row on the right of the period card.
  const cells = await boxesOf(page.getByTestId('ledger-summary').locator(':scope > div'))
  expect(cells).toHaveLength(4)
  cells.forEach(cell => near(cell.top, cells[0]!.top))
})

test('a laptop swaps the kind tabs for a select and keeps one row', async ({ page }) => {
  await openPage(page, LAPTOP)
  await expect(page.getByTestId('ledger-kind-filter')).toBeHidden()
  await expectControlRow([
    page.locator('#ledger-search'), page.getByTestId('ledger-kind-select'), page.getByTestId('ledger-source-filter'),
    page.getByTestId('ledger-merchant-filter'), page.getByTestId('ledger-line-filter'),
  ], 36)
  await expectEdgesLineUp(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(LAPTOP.width)
})

test('phones pair the four filters, keep the export beside the search and break no line', async ({ page }) => {
  await openPage(page, PHONE)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(PHONE.width)
  const search = await boxOf(page.locator('#ledger-search'))
  const exportButton = await boxOf(page.getByTestId('ledger-mobile-export-button'))
  near(exportButton.top, search.top)
  near(exportButton.height, search.height)
  await expectControlRow([page.getByTestId('ledger-kind-select'), page.getByTestId('ledger-source-filter')], 36)
  await expectControlRow([page.getByTestId('ledger-merchant-filter'), page.getByTestId('ledger-line-filter')], 36)
  const [kind, source, merchant, line] = await Promise.all([
    boxOf(page.getByTestId('ledger-kind-select')), boxOf(page.getByTestId('ledger-source-filter')),
    boxOf(page.getByTestId('ledger-merchant-filter')), boxOf(page.getByTestId('ledger-line-filter')),
  ])
  near(kind.left, merchant.left)
  near(source.right, line.right)
  near(kind.left, search.left)
  near(line.right, exportButton.right)
  await expectEdgesLineUp(page)
  // Four totals pair up in two rows of equal cells.
  const cells = await boxesOf(page.getByTestId('ledger-summary').locator(':scope > div'))
  near(cells[0]!.top, cells[1]!.top)
  near(cells[2]!.top, cells[3]!.top)
  expect(cells[2]!.top).toBeGreaterThan(cells[0]!.bottom)
  near(cells[0]!.left, cells[2]!.left)
  near(cells[0]!.width, cells[1]!.width)
  await expectNoWrappedText(page.getByTestId('ledger-page'))
  for (const row of await boxesOf(page.getByTestId('ledger-row'))) expect(row.height).toBeLessThanOrEqual(64)
})

test('the range dialog follows the form dialog rules, and a row opens its order read-only', async ({ page }) => {
  await openPage(page, DESKTOP)
  await page.getByTestId('ledger-custom-range').click()
  let dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  await expectHeaderRow(dialog, 'ledger-range', { bodyEdge: dialog.getByTestId('ledger-range-body') })
  await expect.poll(() => page.evaluate(() => document.activeElement?.id)).toBe('ledger-range-from')
  await expectControlRow([dialog.getByTestId('ledger-range-from'), dialog.getByTestId('ledger-range-to')], 32)
  await dialog.getByTestId('ledger-range-to').fill('2026-10-15')
  await dialog.getByTestId('ledger-range-apply').click()
  await expect(page.getByTestId('ledger-period-words')).toHaveText('10-01 至 10-15')
  await expect(page.getByTestId('ledger-back-to-months')).toBeVisible()

  await page.getByTestId('ledger-open').nth(3).click()
  dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  await expect(dialog.getByTestId('order-dialog-refund')).toContainText('已退')
  await expect(dialog.getByTestId('order-refund')).toHaveCount(0)
  await expect(dialog.getByTestId('order-dialog-close-button')).toBeVisible()

  await page.keyboard.press('Escape')
  await page.setViewportSize(PHONE)
  await page.getByTestId('ledger-edit-range').click()
  dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  await expectHeaderRow(dialog, 'ledger-range', { phone: true })
  await expectNoWrappedText(dialog)
})
