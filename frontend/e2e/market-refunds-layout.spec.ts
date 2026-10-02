import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// 营销商城 › 退款审批: the toolbar and the list share their edges, every row keeps its state and
// button in the same column, the ask dialog uses the form dialog header row with its two fact
// panels side by side, and phones keep every line of the dialogs unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const base = {
  display_code: 'p92diiRR', origin: 'Buyer', status: 'Pending', reason: '买错版本了，想换成旗舰版', verdict: '',
  submitted_at: '2026-10-03T05:36:28+08:00', created_by_name: '', reviewed_by_name: '', reviewed_at: null, out_refund_no: '',
  fail_reason: '', resolved_at: null, reclaimed_at: null, pay_case_id: '', purchase_id: 'puMXQ', order_code: 'tme8jf7b',
  app_id: 'Hex-5c25-e685', app_name: '绘图工坊', channel: 'Store', item_type: 'TIME', item_words: '专业版 · 月卡 · 30 天', amount_minor: 2990,
  currency: 'CNY', pay_channel: 'Aggregator', wallet: 'WeChat', paid_at: '2026-10-03T04:07:00+08:00', purchase_status: 'Fulfilled',
  buyer: null, card_total: 1, card_redeemed: 0,
}

const asks = [
  { ...base, ask_id: 'ra1' },
  { ...base, ask_id: 'ra2', status: 'Failed', origin: 'Owner', created_by_name: '会长甲', reviewed_by_name: '会长甲',
    reviewed_at: '2026-10-03T05:40:00+08:00', out_refund_no: 'rfnS6gmDpqAn5ZdoZL', fail_reason: '微信支付商户不存在',
    channel: 'InApp', item_type: 'ReBind', item_words: '换机码 · 5 张', amount_minor: 1250, card_total: 5,
    buyer: { id: 'eu-1', mode: 'account', user_name: 'inapp1790972526', email_masked: '', phone_masked: '', dog_serial: null } },
  { ...base, ask_id: 'ra3', status: 'Refunded', verdict: '同意', reviewed_by_name: '会长甲', resolved_at: '2026-10-03T05:41:00+08:00',
    out_refund_no: 'rf8x2Kd9Lm3Pq7Rt5V', purchase_status: 'Refunded' },
]

const candidates = [
  { purchase_id: 'pu-1', order_code: 'HoKMgTxk', app_name: '译文助手', channel: 'Store', item_words: '月卡 · 30 天', amount_minor: 1990,
    paid_at: '2026-10-01T10:00:00+08:00', can_refund: false, block: 'not_paid_online', open_ask_id: '' },
  { purchase_id: 'pu-2', order_code: 'HoKMgTxk', app_name: '绘图工坊', channel: 'InApp', item_words: '专业版 · 月卡 · 30 天', amount_minor: 2990,
    paid_at: '2026-10-03T04:22:00+08:00', can_refund: true, block: '', open_ask_id: '' },
]

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' }],
      '/api/v1/apps/Hex-5c25-e685': { app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' },
      '/api/v1/market/refunds': { items: asks, total: asks.length, counts: { pending: 1, failed: 1 } },
      '/api/v1/market/refunds/orders': { items: candidates },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

type Box = { left: number; right: number; top: number; bottom: number; width: number; height: number }

async function boxOf(locator: Locator): Promise<Box> {
  return locator.evaluate(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }
  })
}

async function boxesOf(locator: Locator): Promise<Box[]> {
  return locator.evaluateAll(elements => elements.map(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }
  }))
}

const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(0.5)

async function openPage(page: Page, size: { width: number; height: number }) {
  await mockApi(page)
  await page.setViewportSize(size)
  await page.goto('/market/refunds')
  await expect(page.getByTestId('refund-row')).toHaveCount(3)
}

test('toolbar and rows line up on desktop', async ({ page }) => {
  await openPage(page, DESKTOP)
  await expect(page.getByTestId('refund-status-select')).toBeHidden()
  await expect(page.getByTestId('refund-status-pending')).toHaveText('待审 1')

  const search = await boxOf(page.locator('#refund-search'))
  await expectControlRow([page.locator('#refund-search'), page.getByTestId('refund-line-filter')], 36)
  const tabs = await boxOf(page.getByTestId('refund-status-filter'))
  near(tabs.top + tabs.height / 2, search.top + search.height / 2)
  const line = await boxOf(page.getByTestId('refund-line-filter'))
  const listCard = await boxOf(page.getByTestId('refunds-list').locator('xpath=ancestor::*[contains(@class,"app-content-panel")][1]'))
  near(listCard.left, search.left)
  near(listCard.right, line.right)

  const rows = await boxesOf(page.getByTestId('refund-row'))
  const states = await boxesOf(page.getByTestId('refund-status'))
  const buttons = await boxesOf(page.getByTestId('refund-open'))
  rows.forEach((row, index) => {
    near(buttons[index]!.right, buttons[0]!.right)
    near(states[index]!.right - states[index]!.width, states[index]!.left)
    expect(Math.abs(buttons[index]!.top + buttons[index]!.height / 2 - (row.top + row.height / 2))).toBeLessThanOrEqual(1)
  })
  await expect(page.getByTestId('refund-open')).toHaveText(['审批', '处理', '查看'])
})

test('phones keep the search with its start button and two equal filters, without sideways scrolling', async ({ page }) => {
  await openPage(page, PHONE)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(PHONE.width)

  const search = await boxOf(page.locator('#refund-search'))
  const start = await boxOf(page.getByTestId('refunds-mobile-start-button'))
  near(start.top, search.top)
  near(start.height, search.height)
  await expectControlRow([page.getByTestId('refund-status-select'), page.getByTestId('refund-line-filter')], 36)
  const status = await boxOf(page.getByTestId('refund-status-select'))
  const line = await boxOf(page.getByTestId('refund-line-filter'))
  near(search.left, status.left)
  near(start.right, line.right)
  near(status.width, line.width)
  expect(status.top).toBeGreaterThan(search.bottom)

  for (const row of await boxesOf(page.getByTestId('refund-row'))) expect(row.height).toBeLessThanOrEqual(64)
})

test('the ask dialog keeps the header row and puts the two panels side by side', async ({ page }) => {
  await openPage(page, DESKTOP)
  await page.getByTestId('refund-open').first().click()
  const dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)

  await expectHeaderRow(dialog, 'refund-dialog', { bodyEdge: dialog.getByTestId('refund-dialog-body') })
  await expect.poll(() => page.evaluate(() => document.activeElement?.id)).toBe('refund-verdict')
  const panels = await boxesOf(dialog.locator('[data-testid="refund-dialog-order-facts"], [data-testid="refund-dialog-ask-facts"]'))
  near(panels[0]!.top, panels[1]!.top)
  near(panels[0]!.height, panels[1]!.height)
  await expectControlRow([dialog.getByRole('button', { name: '驳回' }), dialog.getByRole('button', { name: '批准退款' })], 32)
  await expect(dialog.getByRole('button', { name: '驳回' })).toBeDisabled()
})

test('phones keep every line of the ask dialogs and the confirmation unbroken', async ({ page }) => {
  await openPage(page, PHONE)
  for (const index of [0, 1, 2]) {
    await page.getByTestId('refund-open').nth(index).click()
    const dialog = page.getByRole('dialog')
    await waitForDialogSettled(dialog)
    await expectHeaderRow(dialog, 'refund-dialog', { phone: true })
    await expectNoWrappedText(dialog)
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
  }

  await page.getByTestId('refund-open').first().click()
  await waitForDialogSettled(page.getByRole('dialog'))
  await page.getByTestId('refund-approve').click()
  const confirm = page.getByTestId('refund-confirm-dialog')
  await expect(confirm).toBeVisible()
  await expectNoWrappedText(confirm)
})

test('phones keep the start dialog unbroken with orders that cannot be refunded', async ({ page }) => {
  await openPage(page, PHONE)
  await page.getByTestId('refunds-mobile-start-button').click()
  const dialog = page.getByTestId('refund-start-dialog')
  await waitForDialogSettled(page.getByRole('dialog'))
  await expectHeaderRow(page.getByRole('dialog'), 'refund-start-dialog', { phone: true })
  await page.getByTestId('refund-start-order').fill('HoKMgTxk')
  await page.getByTestId('refund-start-search').click()
  await expect(page.getByTestId('refund-start-candidate')).toHaveCount(2)
  await expectNoWrappedText(dialog)
})
