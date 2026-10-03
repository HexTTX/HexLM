import { expect, test, type Locator, type Page } from '@playwright/test'
import { expectNoWrappedText } from './helpers/dialog-header-row'

// 游商后台 › 财务审计: the sales ledger follows the line selector and the commissions page spans lines;
// both keep their list on the content edges and phones keep every line unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const receipt = {
  kind: 'receipt', at: '2026-10-03T04:07:00+08:00', amount_minor: 2990, currency: 'CNY', purchase_id: 'pu-1', order_code: 'tme8jf7b', app_id: 'e2e-app',
  app_name: '绘图工坊', source: 'shop', item_words: '专业版 · 月卡 · 30 天', pay_channel: '', wallet: '', merchant_name: '', offline: false, out_trade_no: '',
  platform_txn_id: '', ask_id: '', out_refund_no: '', refund_reason: '', agent_id: '', agent_name: '', payout_ref: '', payout_count: 0,
}
const ledger = {
  items: [receipt, { ...receipt, kind: 'refund', at: '2026-10-03T09:00:00+08:00', amount_minor: -2990, ask_id: 'ra1' }],
  total: 2, from: '2026-10-01', to: '2026-10-31',
  summary: { receipt_count: 1, receipt_minor: 2990, refund_count: 1, refund_minor: 2990, commission_count: 0, commission_minor: 0, net_minor: 0 },
}
const own = {
  commission_id: 'cm-1', purchase_id: 'pu-1', order_code: 'tme8jf7b', app_id: 'e2e-app', app_name: '绘图工坊', item_words: '专业版 · 月卡 · 30 天',
  order_amount_minor: 2990, agent_id: '', agent_name: '', tier: 'Seller', clawback: false, amount_minor: 151, status: 'Locked',
  accrued_at: '2026-10-03T12:00:00+08:00', settlable_at: '2026-11-02T12:00:00+08:00', settled_at: null, payout_ref: '',
}
const commissions = {
  items: [
    own,
    { ...own, commission_id: 'cm-2', purchase_id: '', order_code: '', item_words: '', order_amount_minor: 0, tier: 'Upline1', amount_minor: 89,
      status: 'Settled', settled_at: '2026-11-03T10:00:00+08:00', payout_ref: 'BANK-2026-11-03-001' },
    { ...own, commission_id: 'cm-3', clawback: true, amount_minor: -151, status: 'Settlable', accrued_at: '2026-10-20T12:00:00+08:00', settlable_at: '2026-10-20T12:00:00+08:00' },
  ],
  total: 3,
  summary: { locked_minor: 151, due_minor: 12345, paid_minor: 1234567 },
}
const payouts = { items: [{ payout_ref: 'BANK-2026-11-03-001', count: 12, amount_minor: 35880, settled_at: '2026-11-03T10:00:00+08:00' }], total: 1 }

async function mockAgent(page: Page) {
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-agent-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({ json: { id: 'e2e-agent', username: 'E2E Agent', role: 'agent', granted_cfg: [], agent_kind: 'Promoter' } }))
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/agent/apps': [{ app_id: 'e2e-app', name: '绘图工坊', status: 'active' }],
      '/api/v1/agent/ledger/sales': ledger,
      '/api/v1/agent/commissions': commissions,
      '/api/v1/agent/commissions/payouts': payouts,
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

const near = (a: number, b: number, tolerance = 0.5) => expect(Math.abs(a - b)).toBeLessThanOrEqual(tolerance)

async function expectListOnContentEdges(page: Page, list: string, content: string) {
  const card = await boxOf(page.getByTestId(list).locator('xpath=ancestor::*[contains(@class,"app-content-panel")][1]'))
  const edges = await boxOf(page.getByTestId(content))
  near(card.left, edges.left)
  near(card.right, edges.right)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width)
}

for (const size of [DESKTOP, PHONE]) {
  const phone = size.width < 640

  test(`an agent reads his own sales on the selected line at ${size.width}px`, async ({ page }) => {
    await mockAgent(page)
    await page.setViewportSize(size)
    await page.goto('/agent-portal/sales')
    await expect(page.getByTestId('ledger-row')).toHaveCount(ledger.items.length)
    await expect(page.locator('#agent-app-selector')).toBeVisible()
    await expect(page.locator('[data-page-tabs-list]')).toContainText('我的佣金')
    await expect(page.getByTestId('ledger-open')).toHaveCount(0)
    await expect(page.getByTestId('ledger-summary-commissions')).toHaveCount(0)
    await expectListOnContentEdges(page, 'agent-sales-list', 'agent-sales-content')

    // The three totals share one row, and the search and the kind segment share the toolbar's edges.
    const cells = await page.getByTestId('ledger-summary').locator(':scope > div').evaluateAll(elements => elements.map(element => element.getBoundingClientRect().top))
    expect(cells).toHaveLength(3)
    for (const top of cells) near(top, cells[0]!)
    const toolbar = await boxOf(page.getByTestId('agent-sales-toolbar'))
    const content = await boxOf(page.getByTestId('agent-sales-content'))
    near(toolbar.left, content.left)
    near(toolbar.right, content.right)
    if (phone) await expectNoWrappedText(page.getByTestId('agent-sales-page'))
  })

  test(`an agent reads his commissions and payouts across lines at ${size.width}px`, async ({ page }) => {
    await mockAgent(page)
    await page.setViewportSize(size)
    await page.goto('/agent-portal/commissions')
    await expect(page.getByTestId('commission-row')).toHaveCount(commissions.items.length)
    await expect(page.locator('#agent-app-selector')).toHaveCount(0)
    await expect(page.getByTestId('agent-commissions-paid')).toHaveText('¥12345.67')
    await expect(page.getByTestId('commission-title')).toHaveText(['本人卖出', '下级卖出', '本人卖出'])
    await expect(page.getByTestId('commission-row').nth(1).getByTestId('commission-order')).toHaveCount(0)
    await expect(page.getByTestId('commission-open')).toHaveCount(0)
    await expectListOnContentEdges(page, 'agent-commissions-list', 'agent-commissions-content')

    // Each row keeps its state badge on its center line.
    for (const index of [0, 1, 2]) {
      const row = await boxOf(page.getByTestId('commission-row').nth(index))
      const badge = await boxOf(page.getByTestId('commission-status').nth(index))
      expect(Math.abs(badge.top + badge.height / 2 - (row.top + row.height / 2))).toBeLessThanOrEqual(1)
    }
    if (phone) await expectNoWrappedText(page.getByTestId('agent-commissions-page'))

    await page.getByTestId('agent-commissions-tab-payouts').click()
    await expect(page.getByTestId('payout-record-row')).toHaveCount(1)
    await expect(page.getByTestId('payout-record-title')).toHaveText('佣金打款')
    await expect(page.getByTestId('payout-record-by')).toHaveCount(0)
    await expect(page).toHaveURL(/tab=payouts/)
    if (phone) await expectNoWrappedText(page.getByTestId('agent-commissions-page'))
  })
}

test('the old balance page leads to the commissions', async ({ page }) => {
  await mockAgent(page)
  await page.setViewportSize(DESKTOP)
  await page.goto('/agent-portal/balance')
  await expect(page).toHaveURL(/\/agent-portal\/commissions$/)
  await expect(page.getByTestId('agent-commissions-summary')).toBeVisible()
})
