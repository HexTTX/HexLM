import { expect, test, type Locator, type Page } from '@playwright/test'
import { expectNoWrappedText } from './helpers/dialog-header-row'

// Buyer pages: the store keeps items on the left and the pay card on the right on wide screens,
// one column with the pay bar at the bottom on phones; the order page is one centered card. No
// page scrolls sideways and no notice wraps on a phone.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }
const STORE = 'stOwner7xKp2mQ9wRt'
const ORDER = 'puAbCdEfGh23456789'

const storeView = {
  store_id: STORE,
  line_name: '绘图工坊',
  line_icon: '',
  open: true,
  items: [
    { item_type: 'TIME', item_code: 'Week', amount_minor: 990, features: [] },
    { item_type: 'TIME', item_code: 'Mont', amount_minor: 2990, features: ['export', 'batch'] },
    { item_type: 'TIME', item_code: 'Year', amount_minor: 19900, features: ['export', 'batch', 'cloud'] },
    { item_type: 'ReBind', item_code: 'ReBind:3', amount_minor: 600, features: [] },
  ],
  wallets: ['WeChat', 'Alipay'],
  email_enabled: true,
}

const orderView = {
  line_name: '绘图工坊',
  line_icon: '',
  item_type: 'ReBind',
  item_code: 'ReBind:3',
  amount_minor: 600,
  display_code: 'K7M2Q9XA',
  purchased_at: '2026-10-03T02:00:00Z',
  status: 'Fulfilled',
  store_id: STORE,
  cards: [
    { state: 'unused', code: 'ABCDE-FGHJK-MNPQR-STVWX', expires_at: '2026-12-31T04:00:00Z' },
    { state: 'unused', code: 'BCDEF-GHJKM-NPQRS-TVWXY', expires_at: '2026-12-31T04:00:00Z' },
    { state: 'redeemed', expires_at: '2026-12-31T04:00:00Z' },
  ],
}

async function mockApi(page: Page, order: Record<string, unknown> = orderView) {
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    if (path === `/api/store/${STORE}`) return route.fulfill({ json: storeView })
    if (path === `/api/order/${ORDER}`) return route.fulfill({ json: order })
    return route.fulfill({ json: {} })
  })
  await page.route('**/ping', route => route.fulfill({ json: { status: 'ok' } }))
}

type Box = { left: number; right: number; top: number; bottom: number; width: number; height: number }

async function boxesOf(locator: Locator): Promise<Box[]> {
  return locator.evaluateAll(elements => elements.map(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }
  }))
}

const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(0.5)

async function noSidewaysScroll(page: Page, width: number) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
}

test('the store keeps items and the pay card side by side on a wide screen', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(DESKTOP)
  await page.goto(`/store/${STORE}`)
  await expect(page.getByTestId('store-item')).toHaveCount(4)
  await page.getByTestId('store-item').nth(1).click()

  const [items] = await boxesOf(page.getByTestId('store-items'))
  const [card] = await boxesOf(page.getByTestId('store-pay-card'))
  expect(card!.left).toBeGreaterThan(items!.right)
  near(card!.top, items!.top)
  near(card!.width, 320)

  // Every item card in a row has the same height, and rows share their column edges.
  const cards = await boxesOf(page.getByTestId('store-item'))
  near(cards[0]!.height, cards[1]!.height)
  near(cards[1]!.height, cards[2]!.height)
  near(cards[0]!.left, cards[3]!.left)
  await expect(page.getByTestId('store-pay-bar')).toBeHidden()
  await expect(page.getByTestId('store-total')).toHaveText('¥29.90')
  await noSidewaysScroll(page, DESKTOP.width)
})

test('phones show one column with the pay bar at the bottom', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(PHONE)
  await page.goto(`/store/${STORE}`)
  await expect(page.getByTestId('store-item')).toHaveCount(4)
  await noSidewaysScroll(page, PHONE.width)

  const [items] = await boxesOf(page.getByTestId('store-items'))
  const [card] = await boxesOf(page.getByTestId('store-pay-card'))
  near(card!.left, items!.left)
  near(card!.right, items!.right)
  expect(card!.top).toBeGreaterThan(items!.bottom)

  const cards = await boxesOf(page.getByTestId('store-item'))
  near(cards[0]!.width, cards[1]!.width)
  near(cards[0]!.top, cards[1]!.top)

  const [bar] = await boxesOf(page.getByTestId('store-pay-bar'))
  near(bar!.bottom, PHONE.height)
  await expect(page.getByTestId('store-pay')).toBeHidden()
  await expectNoWrappedText(page.getByTestId('store-pay-note'))
  await expect(page.getByTestId('store-pay-note').getByText('付款后卡号在订单页，请在软件里兑换', { exact: true })).toBeVisible()
})

test('the order page is one centered card that lists the cards', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(DESKTOP)
  await page.goto(`/order/${ORDER}`)
  await expect(page.getByTestId('order-card-row')).toHaveCount(3)

  const [card] = await boxesOf(page.getByTestId('order-card'))
  near(card!.left + card!.width / 2, DESKTOP.width / 2)
  expect(card!.width).toBeLessThanOrEqual(448.5)
  const rows = await boxesOf(page.getByTestId('order-card-row'))
  for (const row of rows) {
    near(row.left, rows[0]!.left)
    near(row.right, rows[0]!.right)
  }
  await expect(page.getByTestId('order-card-code')).toHaveText(['ABCDE-FGHJK-MNPQR-STVWX', 'BCDEF-GHJKM-NPQRS-TVWXY'])
  await expect(page.getByTestId('order-card-state')).toHaveText(['已兑换'])
})

test('phones keep the order card full width and every line unbroken', async ({ page }) => {
  await mockApi(page, { ...orderView, status: 'Paid', stuck: true, cards: undefined })
  await page.setViewportSize(PHONE)
  await page.goto(`/order/${ORDER}`)
  await expect(page.getByTestId('order-stuck')).toBeVisible()
  await noSidewaysScroll(page, PHONE.width)

  const [card] = await boxesOf(page.getByTestId('order-card'))
  near(card!.left, 16)
  near(card!.right, PHONE.width - 16)
  await expectNoWrappedText(page.getByTestId('order-card'))
})
