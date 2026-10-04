import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectNoWrappedText } from './helpers/dialog-header-row'

// 数据概况 › 经营看板 and 游商后台 › 经营看板: the revenue break keeps its amounts, shares and line
// picker on one right edge, the two summaries sit side by side on desktop, and phones keep every
// line unbroken without sideways scrolling.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const item = (app_id: string, app_name: string, item_type: string, words: string, receipts: number, receipt_minor: number, refunds = 0, refund_minor = 0) => ({
  app_id, app_name, item_type, item_code: words, edition_name: '', words, receipt_count: receipts, receipt_minor, refund_count: refunds, refund_minor,
  net_minor: receipt_minor - refund_minor,
})
const groups = [
  { item_type: 'TIME', items: [
    item('Hex-5c25-e685', '绘图工坊', 'TIME', '专业版 · 年卡 · 365 天', 128, 3826720, 3, 89700),
    item('Hex-88dc-fda5', '译文助手专业翻译工作站', 'TIME', '月卡 · 30 天', 64, 191360, 2, 5980),
    item('Hex-5c25-e685', '绘图工坊', 'TIME', '季卡 · 90 天', 1, 6900, 1, 6900),
  ] },
  { item_type: 'ReBind', items: [item('Hex-5c25-e685', '绘图工坊', 'ReBind', '换机码 · 10 张', 12, 30000)] },
  { item_type: 'SeatPack', items: [item('Hex-5c25-e685', '绘图工坊', 'SeatPack', '席位包 · 365 天', 3, 2500000)] },
].map(group => ({ ...group, net_minor: group.items.reduce((sum, row) => sum + row.net_minor, 0) }))
const all = groups.flatMap(group => group.items)
const revenue = {
  from: '2026-10-01', to: '2026-10-31', groups,
  summary: {
    receipt_count: all.reduce((sum, row) => sum + row.receipt_count, 0), receipt_minor: all.reduce((sum, row) => sum + row.receipt_minor, 0),
    refund_count: all.reduce((sum, row) => sum + row.refund_count, 0), refund_minor: all.reduce((sum, row) => sum + row.refund_minor, 0),
    net_minor: all.reduce((sum, row) => sum + row.net_minor, 0),
  },
}
const lines = [{ app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' }, { app_id: 'Hex-88dc-fda5', name: '译文助手专业翻译工作站', status: 'active' }]
const dues = [
  { agent_id: 'ag-1', agent_name: '星河数码科技有限公司', agent_kind: 'Promoter', count: 128, amount_minor: 3588000, clawback_count: 2, clawback_minor: -14950, earliest_at: '2026-08-20T10:00:00Z' },
  { agent_id: 'ag-2', agent_name: '李四', agent_kind: 'Promoter', count: 3, amount_minor: 1200, clawback_count: 0, clawback_minor: 0, earliest_at: '2026-08-20T10:00:00Z' },
]
const grade = (agent_id: string, name: string, net_minor: number, level: number) => ({
  agent_id, name, kind: 'Promoter', status: 'active', grade: level, rate_bps: level * 400 + 50, steps: level ? 3 : 0, net_minor, own_minor: net_minor,
  next_threshold_minor: null, keep_minor: null, low_streak: 0, zero_streak: 0, graded_period: null,
})
const grades = [grade('ag-1', '星河数码科技有限公司', 12800000, 2), grade('ag-2', '李四', 15000, 3), grade('ag-3', '王五', 0, 0)]

async function mockOwner(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': lines,
      '/api/v1/ledger/revenue': revenue,
      '/api/v1/agents/commissions/queue': { items: dues, cutoff: '2026-09-30T16:00:00Z' },
      '/api/v1/agents/commissions/summary': { locked_minor: 1280000, paid_count: 12, paid_minor: 9876500 },
      '/api/v1/agents/grades': { items: grades, period_start: '2026-10-01T00:00:00+08:00', zero_streak_limit: 3 },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function mockAgent(page: Page) {
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-agent-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({ json: { id: 'e2e-agent', username: 'E2E Agent', role: 'agent', granted_cfg: [], agent_kind: 'Promoter' } }))
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/agent/apps': lines,
      '/api/v1/agent/ledger/revenue': revenue,
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

type Box = { left: number; right: number; top: number; bottom: number; width: number; height: number }

async function boxesOf(locator: Locator): Promise<Box[]> {
  return locator.evaluateAll(elements => elements.map(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }
  }))
}

const near = (a: number, b: number, tolerance = 0.5) => expect(Math.abs(a - b)).toBeLessThanOrEqual(tolerance)

async function expectBreakLinesUp(page: Page) {
  const [picker] = await boxesOf(page.getByTestId('revenue-line-select'))
  const [period] = await boxesOf(page.getByTestId('revenue-period-row'))
  near(period!.right, picker!.right)
  for (const box of [...await boxesOf(page.getByTestId('revenue-item-net')), ...await boxesOf(page.getByTestId('revenue-group-net'))]) near(box.right, picker!.right)
  const words = await boxesOf(page.getByTestId('revenue-item-words'))
  for (const box of words) near(box.left, words[0]!.left)
  const shares = await boxesOf(page.getByTestId('revenue-item-share'))
  for (const box of shares) {
    near(box.left, shares[0]!.left)
    near(box.right, shares[0]!.right)
  }
}

test('the owner\'s board keeps the break on one right edge and the summaries side by side', async ({ page }) => {
  await mockOwner(page)
  await page.setViewportSize(DESKTOP)
  await page.goto('/dashboard/business')
  await expect(page.getByTestId('revenue-item')).toHaveCount(5)
  await expect(page.locator('[data-app-filter-row]')).toHaveCount(0)

  await expectBreakLinesUp(page)
  await expect(page.getByTestId('revenue-item-share')).toHaveCount(4, { timeout: 1000 })
  const [payouts] = await boxesOf(page.getByTestId('business-panel-payouts'))
  const [gradesPanel] = await boxesOf(page.getByTestId('business-panel-grades'))
  near(payouts!.top, gradesPanel!.top)
  near(payouts!.height, gradesPanel!.height)
  const [revenuePanel] = await boxesOf(page.getByTestId('revenue-panel'))
  near(payouts!.left, revenuePanel!.left)
  near(gradesPanel!.right, revenuePanel!.right)
  await expect(page.getByTestId('business-payout-row')).toHaveCount(2)
  await expect(page.getByTestId('business-grade-row')).toHaveCount(3)
  await expectNoWrappedText(page.getByTestId('business-dashboard'))
})

test('phones stack the board and keep every line of it unbroken', async ({ page }) => {
  await mockOwner(page)
  await page.setViewportSize(PHONE)
  await page.goto('/dashboard/business')
  await expect(page.getByTestId('revenue-item')).toHaveCount(5)

  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(PHONE.width)
  await expectBreakLinesUp(page)
  // The share drops under the item and runs the width of the row.
  const [row] = await boxesOf(page.getByTestId('revenue-item').first())
  const [share] = await boxesOf(page.getByTestId('revenue-item-share').first())
  near(share!.left, row!.left)
  near(share!.right, row!.right)
  const [payouts] = await boxesOf(page.getByTestId('business-panel-payouts'))
  const [gradesPanel] = await boxesOf(page.getByTestId('business-panel-grades'))
  expect(gradesPanel!.top).toBeGreaterThan(payouts!.bottom)
  await expectNoWrappedText(page.getByTestId('business-dashboard'))
  // The small line of an item keeps its refunds even under a long line name.
  const cut = await page.getByTestId('revenue-item-meta').evaluateAll(elements => elements.filter(element => element.scrollWidth > element.clientWidth + 1).length)
  expect(cut).toBe(0)
})

test('an agent\'s board holds only his break, a month at a time', async ({ page }) => {
  await mockAgent(page)
  for (const size of [DESKTOP, PHONE]) {
    await page.setViewportSize(size)
    await page.goto('/agent-portal/business')
    await expect(page.getByTestId('revenue-item')).toHaveCount(5)
    await expect(page.getByTestId('revenue-custom-range')).toHaveCount(0)
    await expect(page.getByTestId('business-panel-payouts')).toHaveCount(0)
    await expectBreakLinesUp(page)
    await expectNoWrappedText(page.getByTestId('agent-business-dashboard'))
  }
})
