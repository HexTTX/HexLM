import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

// 云端服务 › 云端函数: the account card keeps its four facts on one row on desktop and two columns on
// phones; every function row keeps its actions on one right edge, and a failed trade stays readable,
// on its own line on phones; nothing scrolls sideways.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }
const LINE = 'Hex-5c25-e685'

const account = {
  provider: 'aliyun', key_id_masked: 'LTAI5t****8Q2', secret_tail: 'alue',
  role_arn: 'acs:ram::1234567890:role/hexlm-fc', updated_at: '2026-10-01T08:00:00+08:00',
}

const fn = (id: string, extra: Record<string, unknown> = {}) => ({
  id: `f-${id}`, app_id: LINE, function_id: id, region: 'cn-hangzhou', function_name: id.replace(/-/g, '_'), required_feat: '',
  last_failure: '', last_failed_at: null, created_at: '2026-10-01T08:00:00+08:00', updated_at: '2026-10-01T08:00:00+08:00', ...extra,
})

const items = [
  fn('render-pdf', { required_feat: 'pro', last_failure: 'NoPermission You are not authorized to do this action.', last_failed_at: '2026-10-06T09:05:00+08:00' }),
  fn('ocr', { region: 'cn-shanghai' }),
  fn('export-report', { required_feat: 'export' }),
]

async function mockApi(page: Page, overview: unknown) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: LINE, name: '绘图工坊', status: 'active', cloud_enabled: true }],
      [`/api/v1/apps/${LINE}`]: { app_id: LINE, name: '绘图工坊', status: 'active', cloud_enabled: true },
      '/api/v1/cloud/functions': overview,
      [`/api/v1/lines/${LINE}/feat-codes`]: { feat_codes: ['export', 'pro'] },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

type Box = { left: number; right: number; top: number; bottom: number }

async function boxesOf(locator: Locator): Promise<Box[]> {
  return locator.evaluateAll(elements => elements.map(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom }
  }))
}

const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(0.5)

async function expectNoSidewaysScroll(page: Page) {
  const { scrollWidth, clientWidth } = await page.evaluate(() => ({ scrollWidth: document.documentElement.scrollWidth, clientWidth: document.documentElement.clientWidth }))
  expect(scrollWidth).toBe(clientWidth)
}

// Text that must be read whole: nothing it holds is cut off.
async function expectWhole(locator: Locator) {
  const cut = await locator.evaluateAll(elements => elements.filter(element => element.scrollWidth > element.clientWidth + 0.5).map(element => element.textContent))
  expect(cut).toEqual([])
}

async function openPage(page: Page, size: { width: number; height: number }, overview: unknown = { account, items, max_functions: 100 }) {
  await mockApi(page, overview)
  await page.setViewportSize(size)
  await page.goto('/cloud/functions')
  await expect(page.getByTestId('func-account-card')).toBeVisible()
}

test('desktop keeps the account facts on one row and the row actions on one edge', async ({ page }) => {
  await openPage(page, DESKTOP)
  await expect(page.getByTestId('func-row')).toHaveCount(3)

  const facts = await boxesOf(page.getByTestId('func-account-facts').locator('dt'))
  expect(facts).toHaveLength(4)
  for (const fact of facts) near(fact.top, facts[0]!.top)
  await expectWhole(page.getByTestId('func-account-facts').locator('dd'))

  // The account actions and every row's actions share the right edge of the content.
  const accountActions = (await boxesOf(page.getByTestId('func-account-actions')))[0]!
  const rowActions = await boxesOf(page.getByTestId('func-row-actions'))
  for (const box of rowActions) near(box.right, rowActions[0]!.right)
  near(accountActions.right, rowActions[0]!.right)

  const failure = page.getByTestId('func-row-failure')
  await expect(failure).toHaveText('· 上次失败 NoPermission · 10-06 09:05', { useInnerText: true })
  // On desktop the failure follows the location on the same line.
  const [location] = await boxesOf(page.getByTestId('func-row').first().getByTestId('func-row-location'))
  const [failed] = await boxesOf(failure)
  near(location!.top, failed!.top)
  await expectWhole(page.getByTestId('func-row-location'))
  await expectWhole(failure)
  await expect(page.getByTestId('cloud-functions-desktop-create-button')).toBeEnabled()
  await expectNoSidewaysScroll(page)
})

test('phones fold the facts into two columns and give the failure its own line', async ({ page }) => {
  await openPage(page, PHONE)
  await expect(page.getByTestId('func-row')).toHaveCount(3)

  const facts = await boxesOf(page.getByTestId('func-account-facts').locator('dt'))
  near(facts[0]!.top, facts[1]!.top)
  expect(facts[2]!.top).toBeGreaterThan(facts[0]!.top)
  await expectWhole(page.getByTestId('func-account-facts').locator('dd'))
  await expectWhole(page.getByTestId('func-account-title'))

  const failure = page.getByTestId('func-row-failure')
  await expect(failure).toHaveText('上次失败 NoPermission · 10-06 09:05', { useInnerText: true })
  const [location] = await boxesOf(page.getByTestId('func-row').first().getByTestId('func-row-location'))
  const [failed] = await boxesOf(failure)
  expect(failed!.top).toBeGreaterThanOrEqual(location!.bottom - 0.5)
  await expectWhole(page.getByTestId('func-row-location'))
  await expectWhole(failure)
  await expectWhole(page.getByTestId('func-row-id'))

  const rowActions = await boxesOf(page.getByTestId('func-row-actions'))
  for (const box of rowActions) near(box.right, rowActions[0]!.right)
  await expectNoSidewaysScroll(page)
})

test('without an account the card is a form and adding functions waits for it', async ({ page }) => {
  for (const size of [DESKTOP, PHONE]) {
    await openPage(page, size, { account: null, items: [], max_functions: 100 })
    await expect(page.getByTestId('func-account-form')).toBeVisible()
    await expect(page.getByTestId('cloud-functions-empty-account')).toContainText('先配阿里云账号，再添加函数')
    const hint = page.getByTestId('func-account-hint')
    await expect(hint).toHaveText(size === PHONE ? '换出只能调单个函数的临时凭证' : '服务端用它扮演这个角色，换出只能调单个函数、15 分钟到期的临时凭证；角色只给调函数的权限', { useInnerText: true })
    // The hint stays on one line beside the save button.
    const [hintBox] = await boxesOf(hint)
    const [saveBox] = await boxesOf(page.getByTestId('func-account-save'))
    expect(hintBox!.bottom - hintBox!.top).toBeLessThanOrEqual(18)
    expect(hintBox!.right).toBeLessThanOrEqual(saveBox!.left)
    // Every field shares one height and, on desktop, one row.
    const fields = await boxesOf(page.getByTestId('func-account-form').locator('input'))
    for (const field of fields) near(field.bottom - field.top, size === PHONE ? 36 : 32)
    if (size === DESKTOP) for (const field of fields) near(field.top, fields[0]!.top)
    await expectNoSidewaysScroll(page)
  }
  await page.setViewportSize(DESKTOP)
  await expect(page.getByTestId('cloud-functions-desktop-create-button')).toBeDisabled()
})
