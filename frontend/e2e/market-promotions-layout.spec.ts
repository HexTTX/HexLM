import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectDividerGaps, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// The promotions page lists a line's coupons and limited-time sales under two tabs with every
// column on the same edges; both are made in form dialogs, and phones keep every line unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const at = { created_at: '2026-09-30T08:00:00Z', updated_at: '2026-09-30T08:00:00Z' }

const coupons = [
  { coupon_id: 'c-1', app_id: 'e2e-app', code: 'NATIONAL10', name: '国庆满减', kind: 'Amount', off_minor: 1000, rate_bps: null, cap_minor: null, min_spend_minor: 5000,
    total_limit: 100, per_user_limit: 1, used_count: 12, status: 'Active', start_at: '2026-10-01T00:00:00Z', end_at: '2026-10-07T15:59:00Z', price_ids: [], state: 'active', ...at },
  { coupon_id: 'c-2', app_id: 'e2e-app', code: 'VIPEIGHTYPERCENTOFFFORLIFE2026', name: '老用户回馈专用折扣券，限时领取', kind: 'Rate', off_minor: null, rate_bps: 8000, cap_minor: 2000,
    min_spend_minor: null, total_limit: null, per_user_limit: null, used_count: 0, status: 'Paused', start_at: '2026-10-01T00:00:00Z', end_at: '2026-12-31T15:59:00Z',
    price_ids: ['p-1', 'p-2'], state: 'paused', ...at },
  { coupon_id: 'c-3', app_id: 'e2e-app', code: 'SPRING', name: '春季', kind: 'Amount', off_minor: 500, rate_bps: null, cap_minor: null, min_spend_minor: null,
    total_limit: 20, per_user_limit: null, used_count: 20, status: 'Active', start_at: '2026-03-01T00:00:00Z', end_at: '2026-03-31T15:59:00Z', price_ids: [], state: 'ended', ...at },
]

const sales = [
  { sale_id: 's-1', app_id: 'e2e-app', name: '国庆八折', rate_bps: 8000, start_at: '2026-10-01T00:00:00Z', end_at: '2026-10-07T15:59:00Z', price_ids: [], state: 'active', ...at },
  { sale_id: 's-2', app_id: 'e2e-app', name: '双十一年卡八五折限时特惠活动', rate_bps: 8550, start_at: '2026-11-10T16:00:00Z', end_at: '2026-11-11T15:59:00Z', price_ids: ['p-2'], state: 'upcoming', ...at },
]

const prices = [
  { price_id: 'p-1', item_type: 'TIME', item_code: 'Mont', edition_id: '', amount_minor: 3000, currency: 'CNY', channels: ['Store', 'InApp'], updated_at: at.updated_at },
  { price_id: 'p-2', item_type: 'TIME', item_code: 'Year', edition_id: 'ed-flagship', amount_minor: 29900, currency: 'CNY', channels: ['Store'], updated_at: at.updated_at },
  { price_id: 'p-3', item_type: 'ReBind', item_code: 'ReBind:10', edition_id: '', amount_minor: 1990, currency: 'CNY', channels: ['InApp'], updated_at: at.updated_at },
  { price_id: 'p-4', item_type: 'BizAd', item_code: 'BizAd:30', edition_id: '', amount_minor: 9900, currency: 'CNY', channels: ['Direct'], updated_at: at.updated_at },
]

async function mockApi(page: Page, options: { promotionEnabled?: boolean } = {}) {
  const promotionEnabled = options.promotionEnabled ?? true
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', status: 'active' },
      '/api/v1/market/coupons': { items: coupons, promotion_enabled: promotionEnabled },
      '/api/v1/market/sales': { items: sales, promotion_enabled: promotionEnabled },
      '/api/v1/market/prices': {
        items: prices, max_rows: 100, billing_mode: 'time', item_types: ['TIME', 'ReBind', 'BizAd'],
        editions: [{ edition_id: 'ed-flagship', code: 'flagship', name: '旗舰专业版', rank: 2 }], feat_codes: [],
      },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function openDialog(page: Page, trigger: () => Promise<void>) {
  await trigger()
  const dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  return dialog
}

async function edges(locator: Locator) {
  return locator.evaluateAll(elements => elements.map(element => {
    const box = element.getBoundingClientRect()
    return { left: Math.round(box.left), right: Math.round(box.right), top: box.top, height: box.height }
  }))
}

async function noSidewaysScroll(page: Page) {
  const viewport = await page.evaluate(() => ({ clientWidth: document.documentElement.clientWidth, scrollWidth: document.documentElement.scrollWidth }))
  expect(viewport.scrollWidth).toBe(viewport.clientWidth)
}

async function textInsideRows(rows: Locator) {
  return rows.evaluateAll(elements => elements.filter(row => {
    const box = row.getBoundingClientRect()
    return Array.from(row.querySelectorAll('p, span')).some(element => element.getBoundingClientRect().right > box.right + 0.5)
  }).length)
}

test('the toolbar and every row line up and both dialogs follow the form dialog rules on desktop', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(DESKTOP)
  await page.goto('/market/promotions')
  await expect(page.getByTestId('coupon-row')).toHaveCount(3)
  await expect(page.getByTestId('promotions-tab-coupons')).toHaveText('优惠券码')
  await expect(page.getByTestId('promotions-tab-sales')).toHaveText('限时折扣')
  await expect(page.getByTestId('coupon-state')).toHaveText(['生效中', '已暂停', '已结束'])
  await expect(page.getByTestId('coupon-uses')).toHaveText(['已用 12 / 100', '已用 0', '已用 20 / 20'])
  await expect(page.getByTestId('promotions-footer-count')).toHaveText('共 3 张', { useInnerText: true })
  await expect(page.getByTestId('promotions-off')).toHaveCount(0)
  // The page opens inside the market tab bar and follows the line switcher.
  const tabs = page.locator('[data-page-tabs-list]')
  await expect(tabs.getByRole('tab')).toHaveText(['商品定价', '商城公告', '优惠活动', '交易订单', '退款审批'])
  await expect(tabs.getByRole('tab', { name: '优惠活动' })).toHaveAttribute('data-state', 'active')
  await expect(page.locator('[data-app-filter-row]')).toHaveCount(1)

  // The tabs, search, state filter and create button share one row; the list spans the toolbar.
  await expectControlRow([page.getByTestId('promotions-tabs'), page.getByTestId('promotions-search'), page.getByTestId('promotions-state-filter'), page.getByTestId('promotions-create')], 36)
  const [toolbar] = await edges(page.getByTestId('promotions-toolbar'))
  const [list] = await edges(page.getByTestId('promotions-coupon-list'))
  expect(list!.left).toBe(toolbar!.left + 1)
  expect(list!.right).toBe(toolbar!.right - 1)

  // Uses end on one edge and the action buttons share their columns; long codes and names stay inside.
  const uses = await edges(page.getByTestId('coupon-uses'))
  for (const use of uses) expect(use.right).toBe(uses[0]!.right)
  for (const testId of ['coupon-edit', 'coupon-toggle', 'coupon-delete']) {
    const buttons = await edges(page.getByTestId(testId))
    expect(buttons.length).toBeGreaterThan(0)
    for (const button of buttons) expect(button.left).toBe(buttons[0]!.left)
  }
  // Rows below the first carry the divider, so compare the height inside the borders.
  const rowHeights = await page.getByTestId('coupon-row').evaluateAll(rows => rows.map(row => row.clientHeight))
  for (const height of rowHeights) expect(height).toBe(rowHeights[0])
  expect(await textInsideRows(page.getByTestId('coupon-row'))).toBe(0)
  // A coupon that has been used keeps its delete button away.
  await expect(page.getByTestId('coupon-row').nth(0).getByTestId('coupon-delete')).toHaveCount(0)

  // The coupon dialog: header row, two controls a row, the three limits in one row.
  let dialog = await openDialog(page, () => page.getByTestId('promotions-create').click())
  await expectHeaderRow(dialog, 'coupon-form', { bodyEdge: dialog.getByTestId('coupon-form-name') })
  await expect(dialog.getByTestId('coupon-form-description')).toHaveText('券码只在网店与端内下单时认')
  await expectControlRow([dialog.getByTestId('coupon-form-code'), dialog.getByTestId('coupon-form-name')], 32)
  await expectControlRow([dialog.getByTestId('coupon-form-kind'), dialog.getByTestId('coupon-form-off')], 32)
  await expectControlRow([dialog.getByTestId('coupon-form-min-spend'), dialog.getByTestId('coupon-form-total'), dialog.getByTestId('coupon-form-per-user')], 32)
  await expectControlRow([dialog.getByTestId('coupon-form-start'), dialog.getByTestId('coupon-form-end')], 32)
  await expectControlRow([dialog.getByTestId('coupon-form-rows')], 32)
  const footer = dialog.getByTestId('coupon-form-submit').locator('..')
  await expectControlRow([footer.getByRole('button', { name: '取消' }), dialog.getByTestId('coupon-form-submit')], 32)
  await expectDividerGaps(dialog.getByTestId('coupon-form-header'), dialog.getByTestId('coupon-form-body'), footer)
  // A rate coupon splits the second half into the rate and its cap.
  await dialog.getByTestId('coupon-form-kind-Rate').click()
  await expectControlRow([dialog.getByTestId('coupon-form-kind'), dialog.getByTestId('coupon-form-rate'), dialog.getByTestId('coupon-form-cap')], 32)
  // Picking rows lists only what the store or the app sells.
  await dialog.getByTestId('coupon-form-rows-some').click()
  await expect(dialog.getByTestId('coupon-form-rows-row')).toHaveCount(3)
  await expect(dialog.getByTestId('coupon-form-rows-row').nth(1)).toContainText('旗舰专业版')
  await expectNoWrappedText(dialog)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)

  // Editing keeps the code read-only.
  dialog = await openDialog(page, () => page.getByTestId('coupon-edit').nth(1).click())
  await expect(dialog.getByTestId('coupon-form-code')).toBeDisabled()
  await expect(dialog.getByTestId('coupon-form-rows-row').filter({ has: page.locator('input:checked') })).toHaveCount(2)
  await page.keyboard.press('Escape')

  // The sales tab drops the search and filter and keeps the create button on the right edge.
  const [create] = await edges(page.getByTestId('promotions-create'))
  await page.getByTestId('promotions-tab-sales').click()
  await expect(page.getByTestId('sale-row')).toHaveCount(2)
  await expect(page).toHaveURL(/tab=sales/)
  await expect(page.getByTestId('promotions-search')).toHaveCount(0)
  await expect(page.getByTestId('sale-state')).toHaveText(['进行中', '未开始'])
  await expect(page.getByTestId('promotions-footer-count')).toHaveText('共 2 个', { useInnerText: true })
  const [saleCreate] = await edges(page.getByTestId('promotions-create'))
  expect(saleCreate!.right).toBe(create!.right)
  expect(Math.abs(saleCreate!.top - create!.top)).toBeLessThanOrEqual(0.5)
  // A running sale ends early, one yet to start is edited or deleted; the last button shares its column.
  await expect(page.getByTestId('sale-row').nth(0).getByTestId('sale-end')).toBeVisible()
  await expect(page.getByTestId('sale-row').nth(1).getByTestId('sale-delete')).toBeVisible()
  const [end] = await edges(page.getByTestId('sale-end'))
  const [remove] = await edges(page.getByTestId('sale-delete'))
  expect(end!.left).toBe(remove!.left)
  expect(await textInsideRows(page.getByTestId('sale-row'))).toBe(0)

  dialog = await openDialog(page, () => page.getByTestId('promotions-create').click())
  await expectHeaderRow(dialog, 'sale-form', { bodyEdge: dialog.getByTestId('sale-form-rate') })
  await expectControlRow([dialog.getByTestId('sale-form-name'), dialog.getByTestId('sale-form-rate')], 32)
  await expectControlRow([dialog.getByTestId('sale-form-start'), dialog.getByTestId('sale-form-end')], 32)
  await expectControlRow([dialog.getByTestId('sale-form-rows')], 32)
  const saleFooter = dialog.getByTestId('sale-form-submit').locator('..')
  await expectDividerGaps(dialog.getByTestId('sale-form-header'), dialog.getByTestId('sale-form-body'), saleFooter)
  await expectNoWrappedText(dialog)
  await noSidewaysScroll(page)
})

test('phones keep every line of the page and its dialogs on one line', async ({ page }) => {
  await mockApi(page, { promotionEnabled: false })
  await page.setViewportSize(PHONE)
  await page.goto('/market/promotions')
  await expect(page.getByTestId('coupon-row')).toHaveCount(3)
  // A line with promotions off says so in one line with the way to its config.
  await expect(page.getByTestId('promotions-off')).toContainText('这条线关着促销')
  await expect(page.getByTestId('promotions-open-config')).toBeVisible()
  await expectNoWrappedText(page.getByTestId('promotions-page'))
  await expectNoWrappedText(page.getByTestId('promotions-footer-count'))
  await noSidewaysScroll(page)
  expect(await textInsideRows(page.getByTestId('coupon-row'))).toBe(0)
  // The tabs take their own row; search, filter and create share the next one.
  await expectControlRow([page.getByTestId('promotions-search'), page.getByTestId('promotions-state-filter'), page.getByTestId('promotions-create')], 36)
  await expect(page.getByTestId('coupon-actions').first()).toBeHidden()

  let dialog = await openDialog(page, () => page.getByTestId('promotions-create').click())
  await expectHeaderRow(dialog, 'coupon-form', { phone: true, bodyEdge: dialog.getByTestId('coupon-form-name') })
  await expectControlRow([dialog.getByTestId('coupon-form-code')], 36)
  await expectControlRow([dialog.getByTestId('coupon-form-min-spend'), dialog.getByTestId('coupon-form-total'), dialog.getByTestId('coupon-form-per-user')], 36)
  await expectNoWrappedText(dialog)
  await dialog.getByTestId('coupon-form-kind-Rate').click()
  await dialog.getByTestId('coupon-form-rows-some').click()
  await expectControlRow([dialog.getByTestId('coupon-form-rate'), dialog.getByTestId('coupon-form-cap')], 36)
  await expectNoWrappedText(dialog)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)

  await page.getByTestId('coupon-mobile-menu').nth(1).click()
  await expect(page.getByTestId('coupon-mobile-toggle')).toContainText('启用')
  await page.keyboard.press('Escape')

  await page.getByTestId('promotions-tab-sales').click()
  await expect(page.getByTestId('sale-row')).toHaveCount(2)
  await expectNoWrappedText(page.getByTestId('promotions-page'))
  expect(await textInsideRows(page.getByTestId('sale-row'))).toBe(0)
  await noSidewaysScroll(page)
  dialog = await openDialog(page, () => page.getByTestId('promotions-create').click())
  await expectHeaderRow(dialog, 'sale-form', { phone: true, bodyEdge: dialog.getByTestId('sale-form-rate') })
  await expectControlRow([dialog.getByTestId('sale-form-name')], 36)
  await dialog.getByTestId('sale-form-rows-some').click()
  await expectNoWrappedText(dialog)
})
