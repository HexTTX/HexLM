import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// 营销商城 › 交易订单: the toolbar and the list share their edges at every width, every row keeps
// its state and button in the same column, the order dialog lines its panels up, and phones keep
// every line of the dialogs unbroken.

const DESKTOP = { width: 1440, height: 900 }
const LAPTOP = { width: 1024, height: 768 }
const PHONE = { width: 390, height: 844 }

const buyer = { id: 'eu-1', mode: 'account', user_name: 'lin_xiao', email_masked: 'li***@example.com', phone_masked: '138****0001', dog_serial: null }
const base = {
  purchase_id: 'pu-store', order_code: 'tme8jf7b', app_id: 'Hex-5c25-e685', app_name: '绘图工坊', source: 'shop', item_type: 'TIME', item_code: 'Mont',
  item_words: '专业版 · 月卡 · 30 天', amount_minor: 2990, currency: 'CNY', status: 'Fulfilled', overdue: false,
  purchased_at: '2026-10-03T04:00:00+08:00', paid_at: '2026-10-03T04:07:00+08:00', fulfilled_at: '2026-10-03T04:07:00+08:00',
  pay_channel: 'Aggregator', wallet: 'WeChat', out_trade_no: 'ptAbcDefGhJkLmNpQ', platform_txn_id: '4200002931202610031234567890', buyer: null,
  advertiser: '', created_by_name: '', note: '', card_total: 1, card_redeemed: 0, refund_ask_id: '', refund_status: '',
}

const orders = [
  { ...base, purchase_id: 'pu-direct', order_code: 'ZxCtQmGm', source: 'direct', item_words: '月卡 · 30 天', amount_minor: 1990, status: 'Created',
    overdue: true, paid_at: null, fulfilled_at: null, pay_channel: '', wallet: '', out_trade_no: '', platform_txn_id: '', buyer,
    created_by_name: '会长甲', note: '线下转账，月底前付', card_total: 0 },
  { ...base, purchase_id: 'pu-ad', order_code: 'oLvBjFVr', source: 'direct', item_type: 'BizAd', item_code: 'Ad:30', item_words: '企业广告 · 30 天',
    amount_minor: 50000, pay_channel: '', wallet: '', out_trade_no: '', platform_txn_id: 'BANK-2026-10-03-001', advertiser: '星辰传媒科技有限公司',
    created_by_name: '会长甲', note: '首页横幅，十月整月', card_total: 0 },
  { ...base, purchase_id: 'pu-inapp', order_code: 'HoKMgTxk', source: 'in_app', item_type: 'ReBind', item_code: 'ReBind:5', item_words: '换机码 · 5 张',
    amount_minor: 1250, buyer: { ...buyer, user_name: 'inapp1790972526' }, card_total: 5, card_redeemed: 2, refund_ask_id: 'ra7', refund_status: 'Pending',
    sold_by_agent_id: 'ag-1', sold_by_agent_name: '星河数码科技有限公司' },
  base,
  { ...base, purchase_id: 'pu-seat', order_code: 'SeAtOrDr', source: 'direct', item_type: 'SeatPack', item_code: 'SeatAdd:365:212',
    item_words: '席位加购 · 加 120 席 · 按剩余 212 天折算', amount_minor: 696986, pay_channel: '', wallet: '', out_trade_no: '', platform_txn_id: 'BANK-2026-10-04-SEAT',
    buyer_org_id: 'org-bar', buyer_org_name: '蓝海网吧连锁（城东店）', quantity: 120, created_by_name: '会长甲', card_total: 0 },
]

const items = [
  { item_type: 'TIME', item_code: 'Mont', amount_minor: 1990, features: [] },
  { item_type: 'ReBind', item_code: 'ReBind:5', amount_minor: 1250, features: [] },
  { item_type: 'BizAd', item_code: 'Ad:30', amount_minor: 50000, features: [] },
  { item_type: 'SeatPack', item_code: 'Seat:365', amount_minor: 10000, features: [] },
]

const organization = {
  organization_id: 'org-bar', name: '蓝海网吧连锁（城东店）', seat_cap: 50, member_mode: 'shared', status: 'active', expired: false,
  expires_at: new Date(Date.now() + 211.5 * 86_400_000).toISOString(), seats_in_use: 12, listed: 20, registered: 30, chain_cap: 250, created_at: '2026-09-01T00:00:00Z',
}

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const url = new URL(route.request().url())
    const path = url.pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' }, { app_id: 'Hex-88dc-fda5', name: '译文助手', status: 'active' }],
      '/api/v1/apps/Hex-5c25-e685': { app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' },
      '/api/v1/market/orders': { items: orders, total: orders.length },
      '/api/v1/market/orders/items': { items },
      '/api/v1/market/orders/buyers': { items: url.searchParams.get('q') ? [buyer] : [] },
      '/api/v1/license/enterprises': url.searchParams.get('app_id') === 'Hex-5c25-e685' ? { enterprise_enabled: true, items: [organization] } : { enterprise_enabled: false, items: [] },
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

// The inner edges of a panel, inside its border and padding.
async function innerOf(locator: Locator) {
  return locator.evaluate(element => {
    const r = element.getBoundingClientRect()
    const style = getComputedStyle(element)
    const left = r.left + parseFloat(style.borderLeftWidth) + parseFloat(style.paddingLeft)
    const right = r.right - parseFloat(style.borderRightWidth) - parseFloat(style.paddingRight)
    return { left, right }
  })
}

const near = (a: number, b: number, tolerance = 0.5) => expect(Math.abs(a - b)).toBeLessThanOrEqual(tolerance)

async function openPage(page: Page, size: { width: number; height: number }) {
  await mockApi(page)
  await page.setViewportSize(size)
  await page.goto('/market/orders')
  await expect(page.getByTestId('order-row')).toHaveCount(orders.length)
}

async function expectListLinesUp(page: Page) {
  const search = await boxOf(page.locator('#order-search'))
  const line = await boxOf(page.getByTestId('order-line-filter'))
  const listCard = await boxOf(page.getByTestId('orders-list').locator('xpath=ancestor::*[contains(@class,"app-content-panel")][1]'))
  near(listCard.left, search.left)
  near(listCard.right, line.right)

  const rows = await boxesOf(page.getByTestId('order-row'))
  const states = await boxesOf(page.getByTestId('order-status'))
  const buttons = await boxesOf(page.getByTestId('order-open'))
  rows.forEach((row, index) => {
    near(buttons[index]!.right, buttons[0]!.right)
    expect(Math.abs(buttons[index]!.top + buttons[index]!.height / 2 - (row.top + row.height / 2))).toBeLessThanOrEqual(1)
    expect(Math.abs(states[index]!.top + states[index]!.height / 2 - (row.top + row.height / 2))).toBeLessThanOrEqual(1)
  })
}

test('the toolbar keeps one row with status tabs on desktop and lines up with the list', async ({ page }) => {
  await openPage(page, DESKTOP)
  await expect(page.getByTestId('order-status-select')).toBeHidden()
  for (const [value, label] of [['all', '全部'], ['created', '待支付'], ['paid', '已收款'], ['fulfilled', '已履约'], ['closed', '已关闭'], ['refunded', '已退款']]) {
    await expect(page.getByTestId(`order-status-${value}`)).toHaveText(label!)
  }

  await expectControlRow([page.locator('#order-search'), page.getByTestId('order-source-filter'), page.getByTestId('order-line-filter')], 36)
  const search = await boxOf(page.locator('#order-search'))
  const tabs = await boxOf(page.getByTestId('order-status-filter'))
  near(tabs.top + tabs.height / 2, search.top + search.height / 2)
  await expectListLinesUp(page)
  await expect(page.getByTestId('order-status')).toHaveText(['该催收', '已履约', '已履约', '已履约', '已履约'])
  await expect(page.getByTestId('order-open')).toHaveText(['处理', '查看', '查看', '查看', '查看'])
  await expect(page.getByTestId('order-buyer').last()).toHaveText('蓝海网吧连锁（城东店）')
})

test('a laptop swaps the status tabs for a select and keeps everything on one row', async ({ page }) => {
  await openPage(page, LAPTOP)
  await expect(page.getByTestId('order-status-filter')).toBeHidden()
  await expectControlRow([
    page.locator('#order-search'), page.getByTestId('order-status-select'), page.getByTestId('order-source-filter'), page.getByTestId('order-line-filter'),
  ], 36)
  await expectListLinesUp(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(LAPTOP.width)
})

test('phones keep the search with its create button and three equal filters, without sideways scrolling', async ({ page }) => {
  await openPage(page, PHONE)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(PHONE.width)

  const search = await boxOf(page.locator('#order-search'))
  const create = await boxOf(page.getByTestId('orders-mobile-create-button'))
  near(create.top, search.top)
  near(create.height, search.height)
  const filters = [page.getByTestId('order-status-select'), page.getByTestId('order-source-filter'), page.getByTestId('order-line-filter')]
  await expectControlRow(filters, 36)
  const [status, source, line] = await Promise.all(filters.map(boxOf))
  near(search.left, status!.left)
  near(create.right, line!.right)
  near(status!.width, source!.width)
  near(source!.width, line!.width)
  expect(status!.top).toBeGreaterThan(search.bottom)

  for (const row of await boxesOf(page.getByTestId('order-row'))) expect(row.height).toBeLessThanOrEqual(64)
  await expect(page.getByTestId('order-source').first()).toBeHidden()
  // The agent an order is recorded for shares the second line with the buyer.
  const inApp = page.getByTestId('order-row').nth(2)
  await expect(inApp.getByTestId('order-sold-by')).toHaveText('游商 星河数码科技有限公司')
  near((await boxOf(inApp.getByTestId('order-sold-by'))).top, (await boxOf(inApp.getByTestId('order-buyer'))).top)
  expect((await boxOf(inApp.getByTestId('order-sold-by'))).right).toBeLessThanOrEqual((await boxOf(inApp.getByTestId('order-status'))).left)
})

test('the order dialog keeps the header row, puts the panels side by side and lines the buyer up with them', async ({ page }) => {
  await openPage(page, DESKTOP)
  await page.getByTestId('order-open').first().click()
  const dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)

  await expectHeaderRow(dialog, 'order-dialog', { bodyEdge: dialog.getByTestId('order-dialog-body') })
  await expect.poll(() => page.evaluate(() => document.activeElement?.id)).toBe('order-offline-ref')
  const [orderPanel, payPanel] = await boxesOf(dialog.locator('[data-testid="order-dialog-order-facts"], [data-testid="order-dialog-pay-facts"]'))
  near(orderPanel!.top, payPanel!.top)
  near(orderPanel!.height, payPanel!.height)
  const orderInner = await innerOf(dialog.getByTestId('order-dialog-order-facts'))
  const payInner = await innerOf(dialog.getByTestId('order-dialog-pay-facts'))
  const columns = await boxesOf(dialog.getByTestId('order-dialog-buyer-list').locator(':scope > div'))
  near(columns[0]!.right, orderInner.right, 1)
  near(columns[1]!.left, payInner.left, 1)
  await expectControlRow([dialog.getByRole('button', { name: '作废' }), dialog.getByRole('button', { name: '登记收款' })], 32)
  await expect(dialog.getByRole('button', { name: '登记收款' })).toBeDisabled()
})

test('phones keep every line of the order dialogs and their confirmations unbroken', async ({ page }) => {
  await openPage(page, PHONE)
  for (const index of [0, 1, 2, 3, 4]) {
    await page.getByTestId('order-open').nth(index).click()
    const dialog = page.getByRole('dialog')
    await waitForDialogSettled(dialog)
    await expectHeaderRow(dialog, 'order-dialog', { phone: true })
    await expectNoWrappedText(dialog)
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
  }

  await page.getByTestId('order-open').first().click()
  await waitForDialogSettled(page.getByRole('dialog'))
  await page.getByTestId('order-void').click()
  const voiding = page.getByTestId('order-void-confirm-dialog')
  await expect(voiding).toBeVisible()
  await expectNoWrappedText(voiding)
  await voiding.getByRole('button', { name: '取消' }).click()
  await expect(voiding).toBeHidden()

  await page.getByTestId('order-offline-ref').fill('BANK-2026-10-03-002')
  await page.getByTestId('order-mark-paid').click()
  const paying = page.getByTestId('order-paid-confirm-dialog')
  await expect(paying).toBeVisible()
  await expectNoWrappedText(paying)
})

test('the create dialog keeps the header row on desktop and its lines unbroken on phones', async ({ page }) => {
  await openPage(page, DESKTOP)
  await page.getByTestId('orders-create-button').click()
  let dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  await expectHeaderRow(dialog, 'order-create', { bodyEdge: dialog.getByTestId('order-create-body') })
  await expectControlRow([dialog.getByTestId('order-create-app'), dialog.getByTestId('order-create-buyer')], 32)
  // A seat order puts its action and seats on one row, with the amount under them.
  await dialog.getByTestId('order-create-buyer-org').click()
  await dialog.getByTestId('order-create-org').click()
  await page.getByRole('option', { name: /蓝海网吧/ }).click()
  await expect(dialog.getByTestId('order-create-seats')).toHaveValue('50')
  await expectControlRow([dialog.getByTestId('order-create-seat-action'), dialog.getByTestId('order-create-seats')], 32)
  await dialog.getByTestId('order-create-item').click()
  await page.getByRole('option', { name: /席位包/ }).click()
  await expect(dialog.getByTestId('order-create-seat-quote')).toContainText('¥100.00 × 50 席')
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()

  await page.setViewportSize(PHONE)
  await page.getByTestId('orders-mobile-create-button').click()
  dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  await expectHeaderRow(dialog, 'order-create', { phone: true })
  await page.getByTestId('order-create-keyword').fill('lin')
  await expect(page.getByTestId('order-create-buyer-option')).toHaveCount(1)
  await expectNoWrappedText(dialog)
  await page.getByTestId('order-create-buyer-ad').click()
  await expectNoWrappedText(dialog)
  await page.getByTestId('order-create-buyer-org').click()
  await dialog.getByTestId('order-create-org').click()
  await page.getByRole('option', { name: /蓝海网吧/ }).click()
  await page.getByTestId('order-create-seat-action-add').click()
  await dialog.getByTestId('order-create-item').click()
  await page.getByRole('option', { name: /席位包/ }).click()
  await page.getByTestId('order-create-seats').fill('120')
  await expect(dialog.getByTestId('order-create-seat-quote')).toContainText('剩余 212 天')
  await expectNoWrappedText(dialog)
})
