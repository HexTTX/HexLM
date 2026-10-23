import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectDividerGaps, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// 渠道分销 › 游商管理: the toolbar and the list share their edges at every width, each row keeps its
// actions in one column, phones get one card per agent, and the edit and program dialogs follow the
// form dialog style with every line unbroken on phones.

const DESKTOP = { width: 1440, height: 900 }
const LAPTOP = { width: 1024, height: 768 }
const TABLET = { width: 768, height: 1024 }
const PHONE = { width: 390, height: 844 }

const base = {
  contact: '周经理', phone: '13800020001', email: '', status: 'active', kind: 'Promoter', parent_agent_id: null, parent_name: '', child_count: 0,
  rate_ladder: [], wholesale_discount_bps: null, wholesale_min_qty: null, link_lines: [], authorized_apps: [], granted_cfg: [], remark: '',
  last_active_at: null, created_at: '2026-10-01T09:00:00+08:00', updated_at: '2026-10-01T09:00:00+08:00',
}
const agents = [
  { ...base, id: 'a', name: '星河数码科技有限公司', username: 'xinghe-digital', kind: 'Wholesaler', child_count: 1,
    rate_ladder: [{ threshold_minor: 0, rate_bps: 500, keep_minor: 0 }, { threshold_minor: 500000, rate_bps: 800, keep_minor: 300000 }, { threshold_minor: 2000000, rate_bps: 1200, keep_minor: 1500000 }],
    wholesale_discount_bps: 8000, wholesale_min_qty: 10, link_lines: [{ app_id: 'Hex-5c25-e685', name: '绘图工坊' }], authorized_apps: ['Hex-5c25-e685'], granted_cfg: ['DogSwap'] },
  { ...base, id: 'b', name: '乙推广', username: 'yi', parent_agent_id: 'a', parent_name: '星河数码科技有限公司', status: 'pending' },
  { ...base, id: 'c', name: '丙推广', username: 'bing', status: 'inactive', rate_ladder: [{ threshold_minor: 0, rate_bps: 300, keep_minor: 0 }] },
]

async function mockApi(page: Page, saved: unknown[] = []) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'PUT' || request.method() === 'POST') {
      saved.push(request.postDataJSON())
      await route.fulfill({ json: path === '/api/v1/agents/program' ? request.postDataJSON() : agents[0] })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' }, { app_id: 'Hex-88dc-fda5', name: '译文助手', status: 'active' }],
      '/api/v1/apps/Hex-5c25-e685': { app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' },
      '/api/v1/agents': { items: agents, total: agents.length },
      '/api/v1/agents/program': { renew_window_days: 90, zero_streak_limit: 3 },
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

async function openPage(page: Page, size: { width: number; height: number }, saved: unknown[] = []) {
  await mockApi(page, saved)
  await page.setViewportSize(size)
  await page.goto('/agent/list')
  await expect(page.getByTestId('agent-row')).toHaveCount(agents.length)
}

// The list card spans the toolbar, and every row's actions sit in one column on its center line.
async function expectListLinesUp(page: Page) {
  const search = await boxOf(page.locator('#agent-search'))
  const status = await boxOf(page.getByTestId('agent-status-filter-select'))
  const card = await boxOf(page.getByTestId('agents-list').locator('xpath=ancestor::*[contains(@class,"app-content-panel")][1]'))
  near(card.left, search.left)
  near(card.right, status.right)

  const rows = await boxesOf(page.getByTestId('agent-row'))
  const edits = await boxesOf(page.getByTestId('agent-edit'))
  const mores = await boxesOf(page.getByTestId('agent-more'))
  rows.forEach((row, index) => {
    near(mores[index]!.right, mores[0]!.right)
    near(edits[index]!.left, edits[0]!.left)
    expect(Math.abs(middle(mores[index]!) - middle(row))).toBeLessThanOrEqual(1)
  })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width)
}

for (const size of [DESKTOP, LAPTOP, TABLET]) {
  test(`the toolbar keeps one row with the kind tabs and lines up with the list at ${size.width}px`, async ({ page }) => {
    await openPage(page, size)
    await expect(page.getByTestId('agent-kind-filter-select')).toBeHidden()
    await expect(page.getByTestId('agent-kind-filter')).toBeVisible()
    await expectControlRow([page.locator('#agent-search'), page.getByTestId('agent-status-filter-select')], 36)
    const search = await boxOf(page.locator('#agent-search'))
    near(middle(await boxOf(page.getByTestId('agent-kind-filter'))), middle(search))
    await expectListLinesUp(page)

    await expect(page.getByTestId('agent-kind')).toHaveText(['批发型', '推广型', '推广型'])
    await expect(page.getByTestId('agent-status')).toHaveText(['正常', '待审核', '停用'])
    // From lg the kind and the state have columns of their own under the header; below it the kind
    // stays beside the name and the state sits just before the actions.
    const statuses = await boxesOf(page.getByTestId('agent-status'))
    if (size.width >= 1024) {
      await expect(page.getByTestId('agents-list-header')).toBeVisible()
      await expect(page.getByTestId('agent-kind-inline').first()).toBeHidden()
      for (const status of statuses) near(status.left, statuses[0]!.left)
    } else {
      await expect(page.getByTestId('agents-list-header')).toBeHidden()
      await expect(page.getByTestId('agent-kind-inline').first()).toBeVisible()
      const edits = await boxesOf(page.getByTestId('agent-edit'))
      statuses.forEach((status, index) => expect(status.right).toBeLessThan(edits[index]!.left))
    }
    await expect(page.getByTestId('agent-ladder')).toHaveText(['3 档 · 5%–12%', '未设阶梯', '1 档 · 3%'])
    await expect(page.getByTestId('agent-wholesale')).toHaveText(['批发八折 · 起订 10 张'])
    await expect(page.getByTestId('agent-upline')).toHaveText(['直属', '上级 星河数码科技有限公司', '直属'])
    // Every second line stays on one line.
    for (const line of await boxesOf(page.getByTestId('agent-ladder'))) expect(line.height).toBeLessThanOrEqual(17)
  })
}

test('phones keep the search with its two buttons, split the filters and show one card per agent', async ({ page }) => {
  await openPage(page, PHONE)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(PHONE.width)

  const search = await boxOf(page.locator('#agent-search'))
  const program = await boxOf(page.getByTestId('agents-mobile-program-button'))
  const create = await boxOf(page.getByTestId('agents-mobile-create-button'))
  for (const button of [program, create]) {
    near(button.height, 36)
    near(button.top, search.top)
  }
  const kind = await boxOf(page.getByTestId('agent-kind-filter-select'))
  const status = await boxOf(page.getByTestId('agent-status-filter-select'))
  near(kind.left, search.left)
  near(status.right, create.right)
  near(kind.width, status.width)
  near(kind.top, status.top)

  const cards = await boxesOf(page.getByTestId('agent-mobile-card'))
  expect(cards).toHaveLength(agents.length)
  for (const card of cards) {
    near(card.left, search.left)
    near(card.right, create.right)
  }
  await expect(page.getByTestId('agent-upline').first()).toBeHidden()
  await expect(page.getByTestId('agent-wholesale').first()).toBeHidden()
  for (const line of await boxesOf(page.getByTestId('agent-ladder'))) expect(line.height).toBeLessThanOrEqual(17)
})

for (const size of [DESKTOP, PHONE]) {
  const phone = size.width < 640

  test(`the edit dialog follows the form dialog style at ${size.width}px`, async ({ page }) => {
    const saved: unknown[] = []
    await openPage(page, size, saved)
    await page.getByTestId('agent-edit').first().click()
    const dialog = page.getByTestId('agent-edit-dialog')
    await waitForDialogSettled(dialog)
    await expectHeaderRow(dialog, 'agent-edit', { phone, bodyEdge: dialog.getByTestId('agent-edit-body') })
    await expect(dialog.locator('#agent-edit-name')).toBeFocused()

    // The ladder's inputs keep their columns from row to row.
    const tiers = dialog.getByTestId('agent-edit-tier')
    await expect(tiers).toHaveCount(3)
    const rates = await boxesOf(dialog.getByTestId('agent-edit-tier-rate'))
    const keeps = await boxesOf(dialog.getByTestId('agent-edit-tier-keep'))
    for (const rate of rates) near(rate.left, rates[0]!.left)
    for (const keep of keeps) near(keep.left, keeps[0]!.left)
    const removes = await boxesOf(dialog.getByTestId('agent-edit-remove-tier'))
    for (const remove of removes) near(remove.right, removes[0]!.right)

    // The grants keep one height and start at the profile's left edge.
    const rowHeight = phone ? 36 : 32
    const grants = await boxesOf(dialog.locator('[data-testid^="agent-grant-row-"]'))
    for (const grant of grants) near(grant.height, rowHeight)
    near(grants[0]!.left, (await boxOf(dialog.locator('#agent-edit-name'))).left)
    near(grants[1]!.top, grants[0]!.top)
    // Four grants: one row above phones, two by two on them, every label shown whole.
    expect(grants).toHaveLength(4)
    if (phone) near(grants[2]!.left, grants[0]!.left)
    else near(grants[3]!.top, grants[0]!.top)
    const clipped = await dialog.locator('[data-testid^="agent-grant-row-"] > span').evaluateAll(spans => spans.filter(span => span.scrollWidth > span.clientWidth).map(span => span.textContent))
    expect(clipped).toEqual([])

    if (phone) {
      await expectNoWrappedText(dialog)
    } else {
      // The whole form fits without scrolling, so every divider can be measured.
      expect(await dialog.getByTestId('agent-edit-body').evaluate(element => element.scrollHeight - element.clientHeight)).toBeLessThanOrEqual(1)
      await expectDividerGaps(dialog.getByTestId('agent-edit-header'), dialog.getByTestId('agent-edit-body'), dialog.getByTestId('agent-edit-footer'))
    }

    await dialog.getByTestId('agent-edit-submit').click()
    await expect.poll(() => saved.length).toBe(1)
    expect(saved[0]).toMatchObject({
      kind: 'Wholesaler', parent_agent_id: '', password: '', granted_cfg: ['DogSwap'],
      terms: { wholesale_discount_bps: 8000, wholesale_min_qty: 10 },
    })
  })

  test(`the program dialog follows the form dialog style at ${size.width}px`, async ({ page }) => {
    const saved: unknown[] = []
    await openPage(page, size, saved)
    await page.getByTestId(phone ? 'agents-mobile-program-button' : 'agents-program-button').click()
    const dialog = page.getByTestId('agent-program-dialog')
    await waitForDialogSettled(dialog)
    await expectHeaderRow(dialog, 'agent-program', { phone, bodyEdge: dialog.getByTestId('agent-program-body') })
    await expect(dialog.getByTestId('agent-program-renew')).toHaveValue('90')
    await expect(dialog.getByTestId('agent-program-streak')).toHaveValue('3')
    await expectControlRow([dialog.getByTestId('agent-program-renew'), dialog.getByTestId('agent-program-streak')], phone ? 36 : 32)
    if (phone) await expectNoWrappedText(dialog)
    else await expectDividerGaps(dialog.getByTestId('agent-program-header'), dialog.getByTestId('agent-program-body'), dialog.getByTestId('agent-program-footer'))

    await dialog.getByTestId('agent-program-renew').fill('60')
    await dialog.getByTestId('agent-program-submit').click()
    await expect.poll(() => saved.length).toBe(1)
    expect(saved[0]).toEqual({ renew_window_days: 60, zero_streak_limit: 3 })
  })
}
