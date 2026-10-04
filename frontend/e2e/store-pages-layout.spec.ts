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

test('a sale item keeps its card in line and the coupon field sits beside its button', async ({ page }) => {
  const onSale = { ...storeView, coupons: true, items: [
    { item_type: 'TIME', item_code: 'Week', amount_minor: 990, features: [] },
    { item_type: 'TIME', item_code: 'Mont', amount_minor: 2392, features: ['export', 'batch'], list_minor: 2990, sale_rate_bps: 8000, sale_ends_at: '2026-10-07T15:59:00Z' },
    { item_type: 'TIME', item_code: 'Year', amount_minor: 19900, features: ['export', 'batch', 'cloud'] },
    { item_type: 'ReBind', item_code: 'ReBind:3', amount_minor: 600, features: [] },
  ] }
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    if (path === `/api/store/${STORE}`) return route.fulfill({ json: onSale })
    if (path === `/api/store/${STORE}/quote`) return route.fulfill({ json: { list_minor: 600, discount_minor: 100, amount_minor: 500 } })
    return route.fulfill({ json: {} })
  })
  await page.route('**/ping', route => route.fulfill({ json: { status: 'ok' } }))
  for (const size of [DESKTOP, PHONE]) {
    await page.setViewportSize(size)
    await page.goto(`/store/${STORE}`)
    await expect(page.getByTestId('store-item')).toHaveCount(4)
    await expect(page.getByTestId('store-item-sale')).toHaveText('限时八折')
    const cards = await boxesOf(page.getByTestId('store-item'))
    near(cards[0]!.height, cards[1]!.height)
    await page.getByTestId('store-item').nth(1).click()
    await expect(page.getByTestId('store-sale-until')).toBeVisible()
    await expectNoWrappedText(page.getByTestId('store-sale-until'))
    await expectNoWrappedText(page.getByTestId('store-item').nth(1))
    await expect(page.getByTestId('store-coupon')).toHaveCount(0)

    await page.getByTestId('store-item').nth(0).click()
    await page.getByTestId('store-coupon').fill('SAVE1')
    await page.getByTestId('store-coupon-apply').click()
    await expect(page.getByTestId('store-coupon-off')).toHaveText('券已减 ¥1.00')
    const [field] = await boxesOf(page.getByTestId('store-coupon'))
    const [apply] = await boxesOf(page.getByTestId('store-coupon-apply'))
    near(field!.top, apply!.top)
    near(field!.height, apply!.height)
    await expectNoWrappedText(page.getByTestId('store-coupon-off'))
    await noSidewaysScroll(page, size.width)
  }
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

test('phones keep the refund part of the order card on unbroken lines with its button beside the window', async ({ page }) => {
  await mockApi(page, { ...orderView, refund: { status: 'Rejected', reason: '只用到两个，剩下一个想退', verdict: '卡已经兑换过了',
    submitted_at: '2026-10-03T03:00:00Z', can_ask: true, window_hours: 24 } })
  await page.setViewportSize(PHONE)
  await page.goto(`/order/${ORDER}`)
  await expect(page.getByTestId('order-refund-status')).toHaveText('卖家没有同意')
  await noSidewaysScroll(page, PHONE.width)
  await expectNoWrappedText(page.getByTestId('order-refund'))

  const [window] = await boxesOf(page.getByTestId('order-refund-window'))
  const [button] = await boxesOf(page.getByTestId('order-refund-open'))
  near(window!.top + window!.height / 2, button!.top + button!.height / 2)
  const [card] = await boxesOf(page.getByTestId('order-card'))
  expect(button!.right).toBeLessThanOrEqual(card!.right - 16 + 0.5)

  await page.getByTestId('order-refund-open').click()
  await expect(page.getByTestId('order-refund-dialog')).toBeVisible()
  await expectNoWrappedText(page.getByTestId('order-refund-dialog'))
})

const longNotice = {
  title: '售后与兑换说明',
  content: '<p>付款后卡号显示在订单页，请复制到软件里兑换。</p><ul><li>七天内未兑换的卡可以退款</li><li>已兑换的卡不退</li>'
    + '<li>换机码一单三张，按需使用</li></ul><p><strong>周末</strong>客服回复会慢一些，请耐心等待。</p><p>第五段</p><p>第六段</p><p>第七段</p><p>第八段</p>',
  contact: { mode: 'link', label: '加入群聊', value: 'https://example.com/group' },
}

async function mockNotice(page: Page, notice: Record<string, unknown>) {
  await page.route(`**/api/store/${STORE}/notice`, route => route.fulfill({ json: notice }))
}

test('the notice sits under the line name, folds past six lines and keeps its contact top right', async ({ page }) => {
  await mockApi(page)
  await mockNotice(page, longNotice)
  await page.setViewportSize(DESKTOP)
  await page.goto(`/store/${STORE}`)
  await expect(page.getByTestId('store-notice')).toBeVisible()

  const [notice] = await boxesOf(page.getByTestId('store-notice'))
  const [layout] = await boxesOf(page.getByTestId('store-layout'))
  near(notice!.left, layout!.left)
  near(notice!.right, layout!.right)
  expect(notice!.bottom).toBeLessThan(layout!.top)

  const [body] = await boxesOf(page.getByTestId('store-notice-body'))
  near(body!.height, 132)
  await expect(page.getByTestId('store-notice-toggle')).toHaveText(/展开全部/)
  await page.getByTestId('store-notice-toggle').click()
  const [open] = await boxesOf(page.getByTestId('store-notice-body'))
  expect(open!.height).toBeGreaterThan(132)

  const [contact] = await boxesOf(page.getByTestId('store-notice-contact-wide'))
  const [title] = await boxesOf(page.getByTestId('store-notice-title'))
  near(contact!.right, notice!.right - 17)
  expect(Math.abs(contact!.top + contact!.height / 2 - (title!.top + title!.height / 2))).toBeLessThanOrEqual(2)
  await expect(page.getByTestId('store-notice-contact-phone')).toBeHidden()
})

test('phones put the notice contact at the bottom and the picture check fits', async ({ page }) => {
  await mockApi(page)
  await mockNotice(page, { ...longNotice, contact: { mode: 'upload', label: '', value: '/api/store/notice-image/aa.png' } })
  await page.route(`**/api/store/${STORE}/orders`, route => route.fulfill({
    status: 429, json: { code: 66, message: '请先输入图中的字符', detail: { humanId: 'q1', humanImage: 'iVBORw0KGgo=' } },
  }))
  await page.setViewportSize(PHONE)
  await page.goto(`/store/${STORE}`)
  await expect(page.getByTestId('store-notice')).toBeVisible()
  await noSidewaysScroll(page, PHONE.width)

  await expect(page.getByTestId('store-notice-contact-wide')).toBeHidden()
  const [notice] = await boxesOf(page.getByTestId('store-notice'))
  const [contact] = await boxesOf(page.getByTestId('store-notice-contact-phone'))
  expect(contact!.bottom).toBeLessThanOrEqual(notice!.bottom)
  near(contact!.left, notice!.left + 17)

  await page.getByTestId('store-item').first().click()
  await page.getByTestId('store-pay-phone').click()
  const dialog = page.getByTestId('store-human-dialog')
  await expect(dialog).toBeVisible()
  await expect(dialog.getByTestId('store-human-image')).toBeVisible()
  const [box] = await boxesOf(dialog)
  expect(box!.left).toBeGreaterThanOrEqual(0)
  expect(box!.right).toBeLessThanOrEqual(PHONE.width)
  await expectNoWrappedText(dialog.getByRole('heading'))
})

test('the order page puts the seller contact right under the card', async ({ page }) => {
  await mockApi(page)
  await mockNotice(page, longNotice)
  await page.setViewportSize(PHONE)
  await page.goto(`/order/${ORDER}`)
  await expect(page.getByTestId('order-contact')).toBeVisible()

  const [card] = await boxesOf(page.getByTestId('order-card'))
  const [contact] = await boxesOf(page.getByTestId('order-contact'))
  near(contact!.left, card!.left)
  near(contact!.right, card!.right)
  expect(contact!.top).toBeGreaterThan(card!.bottom)
  await expectNoWrappedText(page.getByTestId('order-contact'))
})