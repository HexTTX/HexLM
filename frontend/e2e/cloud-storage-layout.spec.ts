import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { waitForDialogSettled } from './helpers/dialog-header-row'

// 云端服务 › 云端存档: the quota card keeps its five facts on one row on desktop and two columns on
// phones; every person's usage and button share one right edge with the card's buttons; the file
// list dialog keeps each file to two unbroken lines; nothing scrolls sideways.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }
const LINE = 'Hex-5c25-e685'
const MB = 1024 * 1024

const user = (id: string, name: string) => ({
  id, app_id: LINE, mode: 'account', user_name: name, email_masked: '', phone_masked: '', dog_serial: null, level: 1,
  created_at: '2026-09-01T00:00:00+08:00', last_seen_at: null, state: 'active', held: false,
  entitlement: { expires_at: null, active_tier: '', permanent: false, coin_balance: 0, freeze_until: null, trial_grant: false, active_edition_id: null },
  oauth_bindings: [], account_login_open: true,
})

const users = [
  { end_user_id: 'u-1', user: user('u-1', 'painter_long_account_name'), used_bytes: 52.4 * MB, object_count: 37, last_uploaded_at: '2026-10-06T09:05:00+08:00' },
  { end_user_id: 'u-2', user: user('u-2', 'alice'), used_bytes: 12.3 * MB, object_count: 4, last_uploaded_at: '2026-10-05T21:40:00+08:00' },
  { end_user_id: 'u-3', user: null, used_bytes: 512 * 1024, object_count: 1, last_uploaded_at: '2026-10-01T08:00:00+08:00' },
]

const overview = (quota: number | null) => ({
  config: quota === null ? null : { per_user_bytes: quota, updated_at: '2026-10-07T08:00:00+08:00' },
  limits: { max_file_bytes: 10 * MB, max_user_bytes: 50 * MB, max_user_objects: 100, max_line_bytes: 2048 * MB },
  used_bytes: users.reduce((sum, item) => sum + item.used_bytes, 0),
  object_count: 42,
  user_count: users.length,
  users,
})

const objects = [
  { object_id: 'o-1', app_id: LINE, end_user_id: 'u-1', key: 'projects/2026/autumn-poster/layers/background-final-v3.psd', size_bytes: 9.8 * MB, uploaded_at: '2026-10-06T09:05:00+08:00' },
  { object_id: 'o-2', app_id: LINE, end_user_id: 'u-1', key: 'settings.json', size_bytes: 2048, uploaded_at: '2026-10-05T09:05:00+08:00' },
]

async function mockApi(page: Page, quota: number | null) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: LINE, name: '绘图工坊', status: 'active', cloud_enabled: true }],
      [`/api/v1/apps/${LINE}`]: { app_id: LINE, name: '绘图工坊', status: 'active', cloud_enabled: true },
      '/api/v1/cloud/storage': overview(quota),
      '/api/v1/cloud/storage/users/u-1/objects': { items: objects },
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

async function openPage(page: Page, size: { width: number; height: number }, quota: number | null = 50 * MB) {
  await mockApi(page, quota)
  await page.setViewportSize(size)
  await page.goto('/cloud/storage')
  await expect(page.getByTestId('data-host-quota-card')).toBeVisible()
}

test('desktop keeps the quota facts on one row and every usage on one right edge', async ({ page }) => {
  await openPage(page, DESKTOP, 40 * MB)
  await expect(page.getByTestId('data-host-user-row')).toHaveCount(3)

  const facts = await boxesOf(page.getByTestId('data-host-quota-facts').locator('dt'))
  expect(facts).toHaveLength(5)
  for (const fact of facts) near(fact.top, facts[0]!.top)
  await expectWhole(page.getByTestId('data-host-quota-facts').locator('dd > span:first-child, dd[data-testid]'))

  const [cardActions] = await boxesOf(page.getByTestId('data-host-quota-actions'))
  const buttons = await boxesOf(page.getByTestId('data-host-user-open'))
  for (const box of buttons) near(box.right, cardActions!.right)
  const usages = await boxesOf(page.getByTestId('data-host-user-usage'))
  for (const box of usages) near(box.right, usages[0]!.right)

  // The first person went past a lowered quota.
  await expect(page.getByTestId('data-host-user-used').first()).toHaveText('52.4 MB / 40 MB')
  await expect(page.getByTestId('data-host-user-used').first()).toHaveClass(/text-warning/)
  await expect(page.getByTestId('data-host-user-meta').first()).toHaveText('37 个文件 · 最近上传 10-06 09:05', { useInnerText: true })
  await expectWhole(page.getByTestId('data-host-user-used'))
  await expectWhole(page.getByTestId('data-host-user-meta'))
  await expectNoSidewaysScroll(page)
})

test('phones fold the facts into two columns and keep each person to two lines', async ({ page }) => {
  await openPage(page, PHONE)
  await expect(page.getByTestId('data-host-user-row')).toHaveCount(3)

  const facts = await boxesOf(page.getByTestId('data-host-quota-facts').locator('dt'))
  near(facts[0]!.top, facts[1]!.top)
  expect(facts[2]!.top).toBeGreaterThan(facts[0]!.top)
  await expectWhole(page.getByTestId('data-host-quota-title'))

  await expect(page.getByTestId('data-host-user-meta').first()).toHaveText('37 个文件', { useInnerText: true })
  await expectWhole(page.getByTestId('data-host-user-used'))
  await expectWhole(page.getByTestId('data-host-user-meta'))
  const [cardActions] = await boxesOf(page.getByTestId('data-host-quota-actions'))
  for (const box of await boxesOf(page.getByTestId('data-host-user-open'))) near(box.right, cardActions!.right)
  await expectNoSidewaysScroll(page)
})

test('the file list keeps every file to two unbroken lines on desktop and phone', async ({ page }) => {
  for (const size of [DESKTOP, PHONE]) {
    await openPage(page, size)
    await page.getByTestId('data-host-user-open').first().click()
    const dialog = page.getByTestId('data-host-files-dialog')
    await waitForDialogSettled(dialog)
    await expect(dialog.getByTestId('data-host-file-row')).toHaveCount(2)
    await expect(dialog.getByTestId('data-host-files-title')).toHaveText('painter_long_account_name')
    for (const row of await dialog.getByTestId('data-host-file-row').all()) {
      const [box] = await boxesOf(row)
      expect(box!.bottom - box!.top).toBeLessThanOrEqual(size === PHONE ? 60 : 56)
    }
    await expectWhole(dialog.getByTestId('data-host-file-meta'))
    const deletes = await boxesOf(dialog.getByTestId('data-host-file-delete'))
    for (const box of deletes) near(box.right, deletes[0]!.right)
    await page.keyboard.press('Escape')
  }
})

test('without a quota the card is a one-row form on desktop', async ({ page }) => {
  for (const size of [DESKTOP, PHONE]) {
    await openPage(page, size, null)
    await expect(page.getByTestId('data-host-quota-form')).toBeVisible()
    await expect(page.getByTestId('data-host-quota-kept')).toContainText('已存的文件留着')
    const hint = page.getByTestId('data-host-quota-hint')
    await expect(hint).toHaveText(size === PHONE ? '单文件 10 MB，每人 100 个' : '单文件最大 10 MB，每人最多 100 个文件，全线合计 2 GB；文件加密存在本机', { useInnerText: true })
    const [hintBox] = await boxesOf(hint)
    const [saveBox] = await boxesOf(page.getByTestId('data-host-quota-save'))
    const [inputBox] = await boxesOf(page.getByTestId('data-host-quota-input'))
    expect(hintBox!.bottom - hintBox!.top).toBeLessThanOrEqual(18)
    expect(hintBox!.right).toBeLessThanOrEqual(saveBox!.left)
    near(inputBox!.bottom - inputBox!.top, size === PHONE ? 36 : 32)
    if (size === DESKTOP) near(inputBox!.bottom, saveBox!.bottom)
    await expect(page.getByTestId('data-host-quota-save')).toHaveText('开启')
    await expect(page.getByTestId('data-host-quota-save').locator('svg')).toHaveCount(0)
    await expectNoSidewaysScroll(page)
  }
})
