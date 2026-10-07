import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// 授权体系 › 申诉处理: the search and the stage tabs share one row that spans the list; every row keeps
// its verdict and time on the same right edge; phones trade the tabs for a select, keep each row to
// two lines and every line of the appeal dialog and its confirmation unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const user = {
  id: 'eu-1', app_id: 'Hex-5c25-e685', mode: 'account', user_name: 'alice', email_masked: '', phone_masked: '', dog_serial: null,
  level: 1, created_at: '2026-09-01T00:00:00+08:00', last_seen_at: null, state: 'active', held: false,
  entitlement: { expires_at: null, active_tier: '', permanent: false, coin_balance: 0, freeze_until: null, trial_grant: false, active_edition_id: null },
  oauth_bindings: [], account_login_open: true,
}

const base = {
  app_id: 'Hex-5c25-e685', user, action: 'restrict_device', record_at: '2026-10-01T10:00:00+08:00',
  reason: '我只是换了台新电脑，并没有多开', submitted_at: '2026-10-01T11:00:00+08:00', stage: 'resolve', verdict: '',
}

const appeals = [
  { ...base, code: 'A7K2M9QX' },
  { ...base, code: 'B3N8P4RT', user: { ...user, id: 'eu-2', user_name: 'bob_the_long_named_customer' }, action: 'throttle' },
  { ...base, code: 'C5R1T6WY', user: null, action: 'drop', record_at: null },
]

const detail = {
  ...appeals[0], score_then: 25,
  signals: [
    { signal_id: 'sig-1', type: 'concurrent_device', occurred_at: '2026-10-01T09:00:00+08:00', deducted: 10, overturned: false },
    { signal_id: 'sig-2', type: 'req_pattern', occurred_at: '2026-10-01T09:30:00+08:00', deducted: 15, overturned: false },
  ],
  accepted_at: '2026-10-02T08:00:00+08:00', accepted_by: 'admin', resolved_at: null, resolved_by: '', replied_at: null, replied_by: '',
}

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' }],
      '/api/v1/apps/Hex-5c25-e685': { app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' },
      '/api/v1/license/appeals': { items: appeals, total: appeals.length },
      '/api/v1/license/appeals/A7K2M9QX': detail,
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

const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(0.5)

async function openPage(page: Page, size: { width: number; height: number }, query = '?stage=resolve') {
  await mockApi(page)
  await page.setViewportSize(size)
  await page.goto(`/license/appeals${query}`)
  await expect(page.getByTestId('appeal-row')).toHaveCount(3)
}

test('the toolbar spans the list and every row keeps one right edge on desktop', async ({ page }) => {
  await openPage(page, DESKTOP)
  await expect(page.getByTestId('appeal-stage-select')).toBeHidden()
  await expect(page.getByTestId('appeal-stage-resolve')).toHaveAttribute('data-state', 'active')

  const search = await boxOf(page.getByTestId('appeals-search'))
  const tabs = await boxOf(page.getByTestId('appeal-stage-filter'))
  near(tabs.top + tabs.height / 2, search.top + search.height / 2)
  expect(search.height).toBe(36)
  expect(tabs.height).toBe(36)

  const list = await boxOf(page.getByTestId('appeals-list').locator('xpath=ancestor::*[contains(@class,"app-content-panel")][1]'))
  near(list.left, search.left)
  near(list.right, tabs.right)

  // Each row is two lines: the code with the user, then the enforcement and what the user said.
  const lines = await boxesOf(page.locator('[data-testid="appeal-row"] p'))
  expect(lines).toHaveLength(6)
  lines.forEach((line, index) => near(line.height, lines[index % 2]!.height))
  const codes = await boxesOf(page.getByTestId('appeal-row-code'))
  for (const code of codes) near(code.left, codes[0]!.left)
  await expect(page.getByTestId('appeal-row').nth(2)).toContainText('已注销的用户')
  await expect(page.getByTestId('appeal-row-meta').nth(2)).toHaveText('断开')
  await expect(page.getByTestId('appeals-footer-count')).toHaveText(/等待裁决\s*3\s*条/)
})

test('phones put the search above the stage select without sideways scrolling', async ({ page }) => {
  await openPage(page, PHONE)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(PHONE.width)
  await expect(page.getByTestId('appeal-stage-filter')).toBeHidden()

  const search = await boxOf(page.getByTestId('appeals-search'))
  const select = await boxOf(page.getByTestId('appeal-stage-select'))
  expect(select.top).toBeGreaterThan(search.bottom)
  near(select.left, search.left)
  near(select.right, search.right)
  expect(select.height).toBe(36)

  const lines = await boxesOf(page.locator('[data-testid="appeal-row"] p'))
  lines.forEach((line, index) => near(line.height, lines[index % 2]!.height))
  await expectNoWrappedText(page.getByTestId('appeals-list'))
})

for (const size of [DESKTOP, PHONE]) {
  const phone = size === PHONE
  test(`the appeal dialog shows its evidence and asks before approving at ${size.width}px`, async ({ page }) => {
    await openPage(page, size, '?stage=resolve&appeal=A7K2M9QX')
    const dialog = page.getByTestId('appeal-dialog')
    await waitForDialogSettled(dialog)

    await expect(dialog.getByTestId('appeal-dialog-stage')).toHaveText('等待裁决')
    await expect(dialog.getByTestId('appeal-dialog-signal')).toHaveCount(2)
    await expect(dialog.getByTestId('appeal-dialog-score')).toHaveText('25')

    // The three sections share their edges, and each step's value sits on the right edge.
    const sections = await boxesOf(dialog.locator('[data-testid="appeal-dialog-body"] > section'))
    expect(sections).toHaveLength(3)
    for (const section of sections) {
      near(section.left, sections[0]!.left)
      near(section.right, sections[0]!.right)
    }
    const steps = await boxesOf(dialog.locator('[data-testid^="appeal-dialog-step-"]'))
    for (const step of steps) near(step.right, steps[0]!.right)
    const deducted = await boxesOf(dialog.getByTestId('appeal-dialog-signal').locator('span.tabular-nums'))
    near(deducted[1]!.right, deducted[0]!.right)

    // The buttons end at the sections' right edge: approve last on desktops, reject first on phones.
    await expectControlRow([dialog.getByTestId('appeal-reject'), dialog.getByTestId('appeal-approve')], phone ? 36 : 32)
    near((await boxOf(dialog.getByTestId(phone ? 'appeal-reject' : 'appeal-approve'))).right, sections[0]!.right)
    if (phone) await expectNoWrappedText(dialog)

    await dialog.getByTestId('appeal-approve').click()
    const confirm = page.getByTestId('appeal-confirm-dialog')
    await waitForDialogSettled(confirm)
    await expect(confirm.getByTestId('appeal-confirm-title')).toContainText('通过申诉')
    if (phone) {
      await expect(confirm.getByTestId('appeal-confirm-notice-short')).toHaveText('解除处置，信号不再扣分。')
      await expectNoWrappedText(confirm)
    }
  })
}
