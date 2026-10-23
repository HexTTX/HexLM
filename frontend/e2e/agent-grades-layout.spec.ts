import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// 渠道分销 › 游商档位 and 游商后台 › 我的档位: the toolbar, the note and the list share their edges,
// the grade badge and buttons keep one column, and phones keep every line unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const grade = {
  agent_id: 'ag-1', name: '星河数码科技有限公司', kind: 'Wholesaler', status: 'active', grade: 2, rate_bps: 800, steps: 3, net_minor: 12800000,
  own_minor: 9800000, next_threshold_minor: 30000000, keep_minor: 6000000, low_streak: 0, zero_streak: 0, graded_period: '2026-09-01T00:00:00+08:00',
}
const grades = [
  grade,
  { ...grade, agent_id: 'ag-2', name: '李四', kind: 'Promoter', grade: 3, rate_bps: 1250, net_minor: 15000, own_minor: 15000, next_threshold_minor: null,
    keep_minor: 20000000, low_streak: 1, zero_streak: 2 },
  { ...grade, agent_id: 'ag-3', name: '王五', kind: 'Promoter', grade: 0, rate_bps: 0, steps: 0, net_minor: 0, own_minor: 0, next_threshold_minor: null, keep_minor: null },
]
const periods = [
  { period_id: 'p-2', agent_id: 'ag-1', currency: 'CNY', net_gmv_minor: 32000000, grade: 3, next_rate_bps: 1000, low_streak: 0, zero_streak: 0,
    period_start: '2026-09-01T00:00:00+08:00', created_at: '2026-10-01T00:05:00+08:00' },
  { period_id: 'p-1', agent_id: 'ag-1', currency: 'CNY', net_gmv_minor: -2990, grade: 2, next_rate_bps: 800, low_streak: 1, zero_streak: 1,
    period_start: '2026-08-01T00:00:00+08:00', created_at: '2026-09-01T00:05:00+08:00' },
]
const card = {
  current: grade, downline_minor: 3000000, periods, period_start: '2026-10-01T00:00:00+08:00', zero_streak_limit: 3,
  ladder: [{ threshold_minor: 0, rate_bps: 500, keep_minor: 0 }, { threshold_minor: 10000000, rate_bps: 800, keep_minor: 6000000 },
    { threshold_minor: 30000000, rate_bps: 1000, keep_minor: 20000000 }],
}

async function mockOwner(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' }],
      '/api/v1/agents/grades': { items: grades, period_start: '2026-10-01T00:00:00+08:00', zero_streak_limit: 3 },
      '/api/v1/agents/grades/ag-1/periods': { items: periods },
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
      '/api/v1/agent/apps': [{ app_id: 'e2e-app', name: '绘图工坊', status: 'active' }],
      '/api/v1/agent/grade': card,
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

const near = (a: number, b: number, tolerance = 0.5) => expect(Math.abs(a - b)).toBeLessThanOrEqual(tolerance)

for (const size of [DESKTOP, PHONE]) {
  const phone = size.width < 640

  test(`the owner's grade list lines up at ${size.width}px`, async ({ page }) => {
    await mockOwner(page)
    await page.setViewportSize(size)
    await page.goto('/agent/grades')
    await expect(page.getByTestId('grade-row')).toHaveCount(grades.length)
    await expect(page.locator('[data-page-tabs-list]').getByRole('tab', { name: '游商档位' })).toHaveAttribute('data-state', 'active')

    const content = await boxOf(page.getByTestId('grades-content'))
    const card = await boxOf(page.getByTestId('grades-list').locator('xpath=ancestor::*[contains(@class,"app-content-panel")][1]'))
    const search = await boxOf(page.getByTestId('grades-search'))
    const kind = await boxOf(page.getByTestId('grades-kind-filter'))
    near(card.left, content.left)
    near(card.right, content.right)
    near(search.left, content.left)
    near(kind.right, content.right)
    await expectControlRow([page.getByTestId('grades-search'), page.getByTestId('grades-kind-filter')], 36)
    if (phone) near(kind.width, content.width / 3, 1)
    expect((await boxOf(page.getByTestId('grades-note'))).height).toBeLessThanOrEqual(17)

    // Buttons and amounts keep one column, each button on its row's center line.
    const rows = await boxesOf(page.getByTestId('grade-row'))
    const buttons = await boxesOf(page.getByTestId('grade-open'))
    const nets = await boxesOf(page.getByTestId('grade-net'))
    rows.forEach((row, index) => {
      near(buttons[index]!.right, buttons[0]!.right)
      near(nets[index]!.right, nets[0]!.right)
      expect(Math.abs(buttons[index]!.top + buttons[index]!.height / 2 - (row.top + row.height / 2))).toBeLessThanOrEqual(1)
    })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(size.width)
    if (phone) {
      await expectNoWrappedText(page.getByTestId('grades-page'))
      for (const row of rows) expect(row.height).toBeLessThanOrEqual(64)
      await expect(page.getByTestId('grades-list-header')).toBeHidden()
    } else {
      // The kind and the grade have centred columns of their own under the header.
      await expect(page.getByTestId('grades-list-header')).toBeVisible()
      for (const part of ['grade-kind-cell', 'grade-badge-cell']) {
        const cells = await boxesOf(page.getByTestId(part))
        for (const cell of cells) {
          near(cell.left, cells[0]!.left)
          near(cell.right, cells[0]!.right)
        }
      }
    }

    await page.getByTestId('grade-open').first().click()
    const dialog = page.getByTestId('grade-periods-dialog')
    await waitForDialogSettled(dialog)
    await expect(dialog.getByTestId('grade-period')).toHaveCount(periods.length)
    await expect(dialog.getByTestId('grade-period-move')).toHaveText(['升档'])
    if (phone) await expectNoWrappedText(dialog)
  })

  test(`the agent's own grade page lines up at ${size.width}px`, async ({ page }) => {
    await mockAgent(page)
    await page.setViewportSize(size)
    await page.goto('/agent-portal/grade')
    await expect(page.getByTestId('agent-grade-step')).toHaveCount(card.ladder.length)
    await expect(page.locator('#agent-app-selector')).toHaveCount(0)
    await expect(page.locator('[data-page-tabs-list]')).toContainText('我的档位')
    await expect(page.getByTestId('agent-grade-split')).toHaveText('自己 ¥98000.00 · 下级 ¥30000.00')
    await expect(page.locator('[data-current="true"]')).toHaveCount(1)

    const content = await boxOf(page.getByTestId('agent-grade-content'))
    for (const part of ['agent-grade-summary', 'agent-grade-ladder', 'grade-periods']) {
      const box = await boxOf(page.getByTestId(part))
      near(box.left, content.left)
      near(box.right, content.right)
    }
    // The summary pairs its four facts on a phone and lines them up on a desktop.
    const facts = await boxesOf(page.getByTestId('agent-grade-summary').locator(':scope > div > div'))
    expect(facts).toHaveLength(4)
    if (phone) {
      near(facts[0]!.top, facts[1]!.top)
      near(facts[2]!.top, facts[3]!.top)
      expect(facts[2]!.top).toBeGreaterThan(facts[0]!.bottom)
      await expectNoWrappedText(page.getByTestId('agent-grade-page'))
    } else {
      for (const fact of facts) near(fact.top, facts[0]!.top)
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(size.width)
  })
}
