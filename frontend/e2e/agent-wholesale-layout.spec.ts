import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectDividerGaps, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// 渠道分销 › 批发进卡: both tabs keep the toolbar and the list on the same edges at every width, rows
// keep their state and button in one column, and the create dialog follows the form dialog style
// with every line unbroken on phones.

const DESKTOP = { width: 1440, height: 900 }
const LAPTOP = { width: 1024, height: 768 }
const TABLET = { width: 768, height: 1024 }
const PHONE = { width: 390, height: 844 }

const counts = { total: 0, unused: 0, redeemed: 0, expired: 0, revoked: 0 }
const base = {
  app_id: 'Hex-5c25-e685', app_name: '绘图工坊', source: 'wholesale', currency: 'CNY', pay_channel: '', wallet: '', out_trade_no: '', buyer: null,
  advertiser: '', buyer_agent_id: 'ws-1', buyer_agent_name: '星河数码科技有限公司', buyer_org_id: '', buyer_org_name: '', discount_minor: 0, coupon_code: '', sale_name: '', created_by_name: '会长甲', note: '', refund_ask_id: '', refund_status: '',
}
const orders = [
  { ...base, purchase_id: 'pu-1', order_code: 'PzVkWNDY', item_type: 'ReBind', item_code: 'ReBind:5', item_words: '换机码 · 5 张', amount_minor: 2000,
    status: 'Created', overdue: true, purchased_at: '2026-10-04T04:18:00+08:00', paid_at: null, fulfilled_at: null, platform_txn_id: '', quantity: 2,
    card_total: 0, card_redeemed: 0, packs: 2, pack_cards: 5, cards: 10, counts, expires_at: null },
  { ...base, purchase_id: 'pu-2', order_code: '8DRSCdPh', item_type: 'TIME', item_code: 'Mont', item_words: '专业版 · 月卡 · 30 天', amount_minor: 31840,
    status: 'Fulfilled', overdue: false, purchased_at: '2026-10-04T04:12:00+08:00', paid_at: '2026-10-04T05:00:00+08:00', fulfilled_at: '2026-10-04T05:00:00+08:00',
    platform_txn_id: 'BANK-2026-10-04-001', quantity: 20, card_total: 20, card_redeemed: 8, packs: 20, pack_cards: 1, cards: 20,
    counts: { total: 20, unused: 11, redeemed: 8, expired: 0, revoked: 1 }, expires_at: '2027-01-02T05:00:00+08:00' },
  { ...base, purchase_id: 'pu-3', order_code: 'oLvBjFVr', item_type: 'COIN', item_code: 'King:1000', item_words: '王者 · 1000 点', amount_minor: 8000,
    status: 'Closed', overdue: false, purchased_at: '2026-10-03T10:00:00+08:00', paid_at: null, fulfilled_at: null, platform_txn_id: '', quantity: 10,
    card_total: 0, card_redeemed: 0, packs: 10, pack_cards: 1, cards: 10, counts, expires_at: null },
]
const fetches = [
  { id: 'f-1', agent_id: 'ws-1', agent_name: '星河数码科技有限公司', purchase_id: 'pu-2', order_code: '8DRSCdPh', app_id: 'Hex-5c25-e685', app_name: '绘图工坊',
    item_words: '专业版 · 月卡 · 30 天', count: 11, ip: '203.0.113.7', created_at: '2026-10-04T06:00:00+08:00' },
  { id: 'f-2', agent_id: 'ws-1', agent_name: '星河数码科技有限公司', purchase_id: 'pu-2', order_code: '8DRSCdPh', app_id: 'Hex-5c25-e685', app_name: '绘图工坊',
    item_words: '专业版 · 月卡 · 30 天', count: 20, ip: '2001:db8::1', created_at: '2026-10-04T05:30:00+08:00' },
]
const buyers = [{ id: 'ws-1', name: '星河数码科技有限公司', discount_bps: 8000, min_qty: 10, lines: [{ app_id: 'Hex-5c25-e685', name: '绘图工坊' }] }]
const items = [
  { item_type: 'TIME', item_code: 'Mont', pack_cards: 1, list_minor: 1990, unit_minor: 1592 },
  { item_type: 'ReBind', item_code: 'ReBind:5', pack_cards: 5, list_minor: 1250, unit_minor: 1000 },
]

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' }, { app_id: 'Hex-88dc-fda5', name: '译文助手', status: 'active' }],
      '/api/v1/apps/Hex-5c25-e685': { app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' },
      '/api/v1/agents/wholesale': { items: orders, total: orders.length },
      '/api/v1/agents/wholesale/fetches': { items: fetches, total: fetches.length },
      '/api/v1/agents/wholesale/buyers': { items: buyers },
      '/api/v1/agents/wholesale/items': { items },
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

const near = (a: number, b: number, tolerance = 0.5) => expect(Math.abs(a - b)).toBeLessThanOrEqual(tolerance)
const middle = (box: Box) => box.top + box.height / 2

async function openPage(page: Page, size: { width: number; height: number }, path = '/agent/wholesale') {
  await mockApi(page)
  await page.setViewportSize(size)
  await page.goto(path)
}

async function expectNoSidewaysScroll(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width)
}

// The list card spans the toolbar, which opens with the tabs, and every row keeps its button in one
// column on its center line.
async function expectListLinesUp(page: Page, list: string, row: string, button: string, rightEdge: Locator) {
  const tabs = await boxOf(page.getByTestId('wholesale-tabs'))
  const search = await boxOf(page.locator('#wholesale-search'))
  const right = await boxOf(rightEdge)
  const card = await boxOf(page.getByTestId(list).locator('xpath=ancestor::*[contains(@class,"app-content-panel")][1]'))
  near(card.left, tabs.left)
  // Phones put the tabs on a row of their own above the search.
  if (page.viewportSize()!.width >= 640) near(tabs.top, search.top)
  else expect(tabs.bottom).toBeLessThanOrEqual(search.top)
  near(card.right, right.right)
  const rows = await boxesOf(page.getByTestId(row))
  const buttons = await boxesOf(page.getByTestId(button))
  rows.forEach((box, index) => {
    near(buttons[index]!.right, buttons[0]!.right)
    expect(Math.abs(middle(buttons[index]!) - middle(box))).toBeLessThanOrEqual(1)
  })
}

for (const size of [DESKTOP, LAPTOP, TABLET]) {
  test(`the order tab keeps one toolbar row and lines up with the list at ${size.width}px`, async ({ page }) => {
    await openPage(page, size)
    await expect(page.getByTestId('wholesale-row')).toHaveCount(orders.length)
    await expectControlRow([page.locator('#wholesale-search'), page.getByTestId('wholesale-status-filter'), page.getByTestId('wholesale-line-filter')], 36)
    await expectListLinesUp(page, 'wholesale-list', 'wholesale-row', 'wholesale-open', page.getByTestId('wholesale-line-filter'))
    await expect(page.getByTestId('wholesale-status')).toHaveText(['该催收', '已履约', '已关闭'])
    await expect(page.getByTestId('wholesale-open')).toHaveText(['处理', '查看', '查看'])
    await expect(page.getByTestId('wholesale-amount-words')).toHaveText(['× 2 份', '× 20 张', '× 10 张'])
    // From lg the amount and the state have columns of their own under the header.
    if (size.width >= 1024) {
      await expect(page.getByTestId('wholesale-list-header')).toBeVisible()
      const amounts = await boxesOf(page.getByTestId('wholesale-amount'))
      const states = await boxesOf(page.getByTestId('wholesale-status'))
      amounts.forEach(amount => near(amount.right, amounts[0]!.right))
      states.forEach(state => near(state.left, states[0]!.left))
    }
    await expectNoSidewaysScroll(page)
  })

  test(`the fetch tab keeps one toolbar row and lines up with the list at ${size.width}px`, async ({ page }) => {
    await openPage(page, size, '/agent/wholesale?tab=fetches')
    await expect(page.getByTestId('wholesale-fetch-row')).toHaveCount(fetches.length)
    await expect(page.getByTestId('wholesale-status-filter')).toHaveCount(0)
    await expectControlRow([page.locator('#wholesale-search'), page.getByTestId('wholesale-line-filter')], 36)
    await expectListLinesUp(page, 'wholesale-fetch-list', 'wholesale-fetch-row', 'wholesale-fetch-open', page.getByTestId('wholesale-line-filter'))
    await expectNoSidewaysScroll(page)
  })
}

test('phones keep the search with its create button, split the filters and keep each row on two lines', async ({ page }) => {
  await openPage(page, PHONE)
  await expect(page.getByTestId('wholesale-row')).toHaveCount(orders.length)
  await expectNoSidewaysScroll(page)
  const search = await boxOf(page.locator('#wholesale-search'))
  const create = await boxOf(page.getByTestId('wholesale-mobile-create-button'))
  near(create.top, search.top)
  near(create.height, 36)
  const status = await boxOf(page.getByTestId('wholesale-status-filter'))
  const line = await boxOf(page.getByTestId('wholesale-line-filter'))
  near(status.left, search.left)
  near(line.right, create.right)
  near(status.width, line.width)
  near(status.top, line.top)
  await expectListLinesUp(page, 'wholesale-list', 'wholesale-row', 'wholesale-open', page.getByTestId('wholesale-line-filter'))
  for (const line2 of await boxesOf(page.getByTestId('wholesale-code').locator('xpath=..'))) expect(line2.height).toBeLessThanOrEqual(17)
  await expect(page.getByTestId('wholesale-purchased').first()).toBeHidden()

  await page.getByTestId('wholesale-tab-fetches').click()
  await expect(page.getByTestId('wholesale-fetch-row')).toHaveCount(fetches.length)
  await expectNoSidewaysScroll(page)
  for (const line2 of await boxesOf(page.getByTestId('wholesale-fetch-code').locator('xpath=..'))) expect(line2.height).toBeLessThanOrEqual(17)
})

for (const size of [DESKTOP, PHONE]) {
  const phone = size.width < 640

  test(`the create dialog follows the form dialog style at ${size.width}px`, async ({ page }) => {
    await openPage(page, size)
    await page.getByTestId(phone ? 'wholesale-mobile-create-button' : 'wholesale-create-button').click()
    const dialog = page.getByTestId('wholesale-create-dialog')
    await waitForDialogSettled(dialog)
    await expectHeaderRow(dialog, 'wholesale-create', { phone, bodyEdge: dialog.getByTestId('wholesale-create-body') })
    // The only wholesaler is picked, and with him his only line.
    await expect(dialog.getByTestId('wholesale-create-app')).toContainText('绘图工坊')
    // Side by side on desktop; stacked on phones, each at the phone height.
    if (phone) {
      for (const control of [dialog.getByTestId('wholesale-create-agent'), dialog.getByTestId('wholesale-create-app')]) near((await boxOf(control)).height, 36)
    } else {
      await expectControlRow([dialog.getByTestId('wholesale-create-agent'), dialog.getByTestId('wholesale-create-app')], 32)
    }

    await dialog.getByTestId('wholesale-create-item').click()
    await page.getByRole('option', { name: /换机码/ }).click()
    await dialog.getByTestId('wholesale-create-packs').fill('1')
    await expect(dialog.getByTestId('wholesale-create-total')).toHaveText('不到他的起订量 10 张')
    await dialog.getByTestId('wholesale-create-packs').fill('2')
    await expect(dialog.getByTestId('wholesale-create-total')).toHaveText('共 10 张 · ¥20.00')
    if (phone) await expectNoWrappedText(dialog)
    else await expectDividerGaps(dialog.getByTestId('wholesale-create-header'), dialog.getByTestId('wholesale-create-body'), dialog.getByTestId('wholesale-create-footer'))
  })

  test(`a wholesale order opens in the order dialog with its quantity and buyer at ${size.width}px`, async ({ page }) => {
    await openPage(page, size)
    await page.getByTestId('wholesale-open').first().click()
    const dialog = page.getByTestId('order-dialog')
    await waitForDialogSettled(dialog)
    await expect(dialog.getByTestId('order-dialog-quantity')).toHaveText('2 份 · 10 张')
    await expect(dialog.getByTestId('order-dialog-agent')).toHaveText('星河数码科技有限公司')
    await expect(dialog.getByTestId('order-mark-paid')).toBeVisible()
    if (phone) await expectNoWrappedText(dialog)
  })
}
