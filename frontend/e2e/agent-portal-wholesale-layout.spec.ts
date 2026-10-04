import { expect, test, type Locator, type Page } from '@playwright/test'
import { expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// 游商后台 › 营销商城: a wholesaler reads his wholesale orders and prices on the selected line, fetches
// card numbers in a dialog, and phones keep every line unbroken; a promoter sees no price list.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const counts = { total: 0, unused: 0, redeemed: 0, expired: 0, revoked: 0 }
const base = {
  app_id: 'e2e-app', app_name: '绘图工坊', source: 'wholesale', currency: 'CNY', pay_channel: '', wallet: '', out_trade_no: '', buyer: null, advertiser: '',
  buyer_agent_id: 'e2e-agent', buyer_agent_name: '星河数码', buyer_org_id: '', buyer_org_name: '', discount_minor: 0, coupon_code: '', sale_name: '', created_by_name: '会长甲', note: '', refund_ask_id: '', refund_status: '',
}
const orders = [
  { ...base, purchase_id: 'pu-1', order_code: 'PzVkWNDY', item_type: 'ReBind', item_code: 'ReBind:5', item_words: '换机码 · 5 张', amount_minor: 2000,
    status: 'Created', overdue: false, purchased_at: '2026-10-04T04:18:00+08:00', paid_at: null, fulfilled_at: null, platform_txn_id: '', quantity: 2,
    card_total: 0, card_redeemed: 0, packs: 2, pack_cards: 5, cards: 10, counts, expires_at: null },
  { ...base, purchase_id: 'pu-2', order_code: '8DRSCdPh', item_type: 'TIME', item_code: 'Mont', item_words: '专业版 · 月卡 · 30 天', amount_minor: 31840,
    status: 'Fulfilled', overdue: false, purchased_at: '2026-10-04T04:12:00+08:00', paid_at: '2026-10-04T05:00:00+08:00', fulfilled_at: '2026-10-04T05:00:00+08:00',
    platform_txn_id: 'BANK-1', quantity: 20, card_total: 20, card_redeemed: 8, packs: 20, pack_cards: 1, cards: 20,
    counts: { total: 20, unused: 11, redeemed: 8, expired: 0, revoked: 1 }, expires_at: '2027-01-02T05:00:00+08:00' },
]
const codes = Array.from({ length: 11 }, (_, index) => `ABCDE-FGHJK-MNPQR-${String(index).padStart(5, '0')}`)
const prices = {
  discount_bps: 8000, min_qty: 10,
  items: [
    { item_type: 'TIME', item_code: 'Mont', edition: 'pro', edition_name: '专业版', pack_cards: 1, list_minor: 1990, unit_minor: 1592 },
    { item_type: 'ReBind', item_code: 'ReBind:5', pack_cards: 5, list_minor: 1250, unit_minor: 1000 },
  ],
}

async function mockAgent(page: Page, kind: 'Wholesaler' | 'Promoter') {
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-agent-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({ json: { id: 'e2e-agent', username: 'E2E Agent', role: 'agent', granted_cfg: [], agent_kind: kind } }))
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/agent/apps': [{ app_id: 'e2e-app', name: '绘图工坊', status: 'active' }],
      '/api/v1/agent/wholesale/orders': { items: orders, total: orders.length },
      '/api/v1/agent/wholesale/orders/pu-2/codes': { codes },
      '/api/v1/agent/wholesale/prices': prices,
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function boxOf(locator: Locator) {
  return locator.evaluate(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, height: r.height }
  })
}

async function expectNoSidewaysScroll(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width)
}

for (const size of [DESKTOP, PHONE]) {
  const phone = size.width < 640

  test(`a wholesaler reads his orders and fetches card numbers at ${size.width}px`, async ({ page }) => {
    await mockAgent(page, 'Wholesaler')
    await page.setViewportSize(size)
    await page.goto('/agent-portal/wholesale')
    await expect(page.getByTestId('wholesale-row')).toHaveCount(orders.length)
    await expect(page.locator('#agent-app-selector')).toBeVisible()
    await expect(page.getByTestId('wholesale-agent')).toHaveCount(0)
    await expect(page.getByTestId('agent-wholesale-fetch')).toHaveCount(1)
    await expectNoSidewaysScroll(page)

    // The list card spans the content edges, and the fetch button sits on its row's center line.
    const card = await boxOf(page.getByTestId('agent-wholesale-list').locator('xpath=ancestor::*[contains(@class,"app-content-panel")][1]'))
    const content = await boxOf(page.getByTestId('agent-wholesale-content'))
    expect(Math.abs(card.left - content.left)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(card.right - content.right)).toBeLessThanOrEqual(0.5)
    const row = await boxOf(page.getByTestId('wholesale-row').nth(1))
    const button = await boxOf(page.getByTestId('agent-wholesale-fetch'))
    expect(Math.abs(button.top + button.height / 2 - (row.top + row.height / 2))).toBeLessThanOrEqual(1)

    await page.getByTestId('agent-wholesale-fetch').click()
    const dialog = page.getByTestId('wholesale-codes-dialog')
    await waitForDialogSettled(dialog)
    await expect(dialog.getByTestId('wholesale-codes').locator('li')).toHaveCount(codes.length)
    await expect(dialog.getByTestId('wholesale-codes-count')).toContainText('还能兑换的 11 张')
    if (phone) await expectNoWrappedText(dialog)
  })

  test(`a wholesaler reads his prices at ${size.width}px`, async ({ page }) => {
    await mockAgent(page, 'Wholesaler')
    await page.setViewportSize(size)
    await page.goto('/agent-portal/wholesale-prices')
    await expect(page.getByTestId('agent-price-row')).toHaveCount(prices.items.length)
    await expect(page.getByTestId('agent-prices-terms')).toContainText('批发八折 · 起订 10 张')
    await expect(page.getByTestId('agent-price-unit')).toHaveText(['¥15.92', '¥10.00'])
    await expect(page.locator('[data-page-tabs-list]')).toContainText('批发价目')
    await expectNoSidewaysScroll(page)
    for (const line of await page.getByTestId('agent-price-item').evaluateAll(elements => elements.map(element => element.getBoundingClientRect().height))) {
      expect(line).toBeLessThanOrEqual(21)
    }
  })
}

test('a promoter sees no price list, and keeps the line selector on his wholesale orders', async ({ page }) => {
  await mockAgent(page, 'Promoter')
  await page.setViewportSize(DESKTOP)
  await page.goto('/agent-portal/wholesale')
  await expect(page.getByTestId('wholesale-row')).toHaveCount(orders.length)
  await expect(page.locator('#agent-app-selector')).toBeVisible()
  await expect(page.locator('[data-page-tabs-list]')).toHaveCount(0)

  await page.goto('/agent-portal/wholesale-prices')
  await expect(page.getByTestId('agent-prices-promoter')).toContainText('推广型游商没有批发价目')
})
