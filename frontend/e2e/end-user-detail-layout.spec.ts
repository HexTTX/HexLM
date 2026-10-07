import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { endUserFixture } from './helpers/end-user-fixtures'

// One identity with every optional field filled and one with every optional field empty.
const filled = {
  ...endUserFixture({
    id: 'e2e-user',
    user_name: 'E2E Detail User',
    phone_masked: '138****0000',
    level: 2,
    held: true,
    entitlement: { coin_balance: 30, trial_grant: true, freeze_until: '2026-10-10T00:00:00Z' },
  }),
  organization_id: 'org-e2e-0001',
  has_password: true,
  contact_verified_at: '2026-09-02T00:00:00Z',
  level_points: 120,
  promo_opt_out: false,
  hold: { record_id: 'er-1', occurred_at: '2026-09-25T00:00:00Z' },
  active_edition_name: '专业版',
  renew_window: { agent_id: 'ag-1', agent_name: '星河数码科技有限公司', agent_active: true, since: '2026-10-04T12:00:00Z', until: '2027-01-02T12:00:00Z' },
}

const sparse = {
  ...endUserFixture({
    id: 'e2e-sparse',
    mode: 'onecard',
    user_name: null,
    email_masked: '',
    last_seen_at: null,
    state: 'expired',
    entitlement: { expires_at: null, active_tier: '' },
  }),
  organization_id: null,
  has_password: false,
  contact_verified_at: null,
  level_points: 0,
  promo_opt_out: false,
  hold: null,
  active_edition_name: null,
}

// Enough devices that the content scrolls under the header and tabs on every screen; the rows take
// turns being online, lost and offline.
const statuses = ['online', 'lost', 'offline'] as const
const devices = {
  items: Array.from({ length: 24 }, (_, index) => {
    const status = statuses[index % statuses.length]!
    const session = status !== 'offline'
    return {
      chain_id: `c-${index + 1}`,
      device_id: `dev-${index + 1}`,
      device_info: index === 0 ? 'Windows PC' : index === 1 ? '' : `Device ${index + 1}`,
      bound_at: '2026-09-01T12:00:00Z',
      expires_at: '2026-12-30T12:00:00Z',
      status,
      ip: session ? (index === 0 ? '1.2.3.4' : '5.6.7.8') : '',
      location: index === 0 ? '上海' : '',
      carrier: '',
      last_heartbeat_at: session ? '2026-09-27T00:00:00Z' : null,
      session_expires_at: session ? '2026-09-27T00:06:00Z' : null,
    }
  }),
  summary: { bound: 24, quota: 24, free_used: 1, free_quota: 2, next_free_at: '2026-10-08T12:00:00Z' },
}

// A settled level with a running trial and a ledger whose columns have to line up.
const level = {
  enabled: true, level: 3, points: 1280, next_gap: 670, held_until: '2099-11-04T12:00:00Z',
  trials: [{ edition_name: '专业版', ends_at: '2099-10-12T12:00:00Z' }],
  ledger: [
    { day: '2026-10-05T12:00:00Z', earned: 112, deducted: 0, balance: 1280, level: 3 },
    { day: '2026-10-04T12:00:00Z', earned: 2, deducted: 0, balance: 1168, level: 3 },
    { day: '2026-10-03T12:00:00Z', earned: 0, deducted: 128, balance: 1166, level: 3 },
  ],
}

async function mockDetailApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account' },
      '/api/v1/license/users': { items: [filled, sparse], total: 2 },
      '/api/v1/license/users/e2e-user': filled,
      '/api/v1/license/users/e2e-sparse': sparse,
      '/api/v1/license/users/e2e-user/devices': devices,
      '/api/v1/license/users/e2e-sparse/devices': devices,
      '/api/v1/license/users/e2e-user/level': level,
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function expectNoPageHorizontalOverflow(page: Page) {
  const viewport = await page.evaluate(() => ({
    clientWidth: document.documentElement.clientWidth,
    scrollWidth: document.documentElement.scrollWidth,
  }))
  expect(viewport.scrollWidth).toBe(viewport.clientWidth)
}

async function box(locator: Locator) {
  const value = await locator.boundingBox()
  expect(value).not.toBeNull()
  return value!
}

async function centerY(locator: Locator) {
  const value = await box(locator)
  return value.y + value.height / 2
}

test.beforeEach(async ({ page }) => {
  await mockDetailApi(page)
})

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  for (const user of [filled, sparse]) {
    test(`lays out the end user detail dialog for ${user.id} at ${viewport.width}px`, async ({ page }) => {
      await page.setViewportSize(viewport)
      await page.goto(`/license/users?user=${user.id}`)

      const dialog = page.getByTestId('end-user-detail-dialog')
      const header = dialog.getByTestId('end-user-detail-header')
      await expect(dialog.getByTestId('end-user-detail-name')).toHaveText(user.user_name ?? '卡密用户')
      // Let the open animation settle before measuring.
      await page.waitForTimeout(300)

      // Desktop: a wide dialog no taller than 85% of the screen. Phone: the whole screen.
      const dialogBox = await box(dialog)
      if (viewport.width >= 640) {
        expect(dialogBox.width).toBeLessThanOrEqual(960)
        expect(dialogBox.width).toBeGreaterThanOrEqual(900)
        expect(dialogBox.x + dialogBox.width / 2).toBeCloseTo(viewport.width / 2, 0)
        expect(dialogBox.height).toBeLessThanOrEqual(viewport.height * 0.85 + 0.5)
      } else {
        expect(dialogBox).toEqual({ x: 0, y: 0, width: viewport.width, height: viewport.height })
      }

      // The avatar, the name block, the action trigger and the close button share one center line,
      // and the two icon buttons share one size.
      const trigger = header.getByTestId('end-user-action-trigger')
      const close = header.getByTestId('end-user-detail-close')
      const [avatarCell, nameBlock] = [header.locator(':scope > *').nth(0), header.locator(':scope > *').nth(1)]
      const headerCenter = await centerY(avatarCell)
      for (const control of [nameBlock, trigger, close]) {
        expect(Math.abs(await centerY(control) - headerCenter)).toBeLessThanOrEqual(1)
      }
      const [triggerBox, closeBox] = [await box(trigger), await box(close)]
      expect(triggerBox.height).toBe(closeBox.height)
      expect(triggerBox.width).toBe(closeBox.width)

      // Every tab label is four characters and all triggers share one top and height; the tab row
      // and the content line up on the same left and right edges.
      const tabs = dialog.getByTestId('end-user-detail-tabs').getByRole('tab')
      await expect(tabs).toHaveCount(5)
      const tabBoxes = []
      for (let index = 0; index < 5; index += 1) {
        const tab = tabs.nth(index)
        expect((await tab.innerText()).trim()).toHaveLength(4)
        tabBoxes.push(await box(tab))
      }
      for (const tabBox of tabBoxes) {
        expect(Math.abs(tabBox.y - tabBoxes[0]!.y)).toBeLessThanOrEqual(0.5)
        expect(Math.abs(tabBox.height - tabBoxes[0]!.height)).toBeLessThanOrEqual(0.5)
        // Every tab stays inside the dialog; on a phone the icons give way so all five fit.
        expect(tabBox.x + tabBox.width).toBeLessThanOrEqual(dialogBox.x + dialogBox.width)
      }
      const tabList = await box(dialog.getByTestId('end-user-detail-tabs'))
      const profileCard = await box(dialog.getByTestId('end-user-detail-profile'))
      expect(Math.abs(tabList.x - profileCard.x)).toBeLessThanOrEqual(0.5)
      if (viewport.width < 1280) expect(Math.abs(tabList.x + tabList.width - (profileCard.x + profileCard.width))).toBeLessThanOrEqual(0.5)
      const avatar = await box(avatarCell)
      expect(Math.abs(avatar.x - profileCard.x)).toBeLessThanOrEqual(0.5)
      expect(Math.abs(closeBox.x + closeBox.width - (profileCard.x + profileCard.width))).toBeLessThanOrEqual(0.5)

      // Field labels in one grid row start at the same top.
      const fields = dialog.getByTestId('end-user-detail-profile').locator('p.text-\\[10px\\]')
      const fieldBoxes = await fields.evaluateAll(elements => elements.map(element => element.getBoundingClientRect().toJSON() as DOMRect))
      expect(fieldBoxes.length).toBe(16)
      const rows = new Map<number, DOMRect[]>()
      for (const fieldBox of fieldBoxes) {
        const key = Math.round(fieldBox.y)
        rows.set(key, [...(rows.get(key) ?? []), fieldBox])
      }
      // Three columns on wide screens, two on phones where the identity ID takes a row of its own.
      const columns = viewport.width >= 1280 ? 3 : 2
      const rowLefts = [...rows.values()].map(row => row.map(item => Math.round(item.x)).sort((a, b) => a - b))
      const fullLefts = rowLefts.find(lefts => lefts.length === columns)
      expect(fullLefts, 'a full row exists').toBeDefined()
      for (const lefts of rowLefts) {
        expect(lefts.length).toBeLessThanOrEqual(columns)
        expect(lefts).toEqual(fullLefts!.slice(0, lefts.length))
      }
      if (columns === 2) expect(rowLefts[0]).toHaveLength(1)

      // The renewal window comes last on a row of its own and stays on one line; the invite rows
      // before it fill theirs.
      const renew = dialog.getByTestId('end-user-detail-renew-window')
      await expect(renew).toHaveText(user === filled ? '游商 星河数码科技有限公司，到 2027-01-02' : '无')
      expect((await box(renew)).height).toBeLessThanOrEqual(21)
      await expect(dialog.getByTestId('end-user-detail-invited-by')).toHaveText('无')
      expect(rowLefts.slice(-1)[0]).toHaveLength(1)
      expect(rowLefts.slice(-2)[0]).toHaveLength(columns)
      const lastLabel = fieldBoxes.slice(-1)[0]!
      expect(Math.round(lastLabel.x)).toBe(fullLefts![0])

      await expectNoPageHorizontalOverflow(page)

      await tabs.nth(4).click()
      await expect(page).toHaveURL(/tab=devices/)
      const deviceRows = dialog.getByTestId('end-user-device')
      await expect(deviceRows).toHaveCount(devices.items.length)
      await expect(deviceRows.first().getByTestId('end-user-device-unbind')).toBeVisible()
      await expect(deviceRows.first().getByTestId('end-user-device-earliest')).toHaveText('最早绑定')
      await expect(dialog.getByTestId('end-user-device-earliest')).toHaveCount(1)
      await expect(deviceRows.nth(1)).toContainText('未上报设备')
      if (viewport.width >= 640) {
        await expect(deviceRows.nth(1).getByTestId('end-user-device-meta')).toHaveText(/^绑定于 (\d{4}-)?09-0\d \d\d:\d\d · 到期 (\d{4}-)?12-\d\d · 5\.6\.7\.8 · 心跳 /)
        await expect(deviceRows.nth(2).getByTestId('end-user-device-meta')).toHaveText(/^绑定于 (\d{4}-)?09-0\d \d\d:\d\d · 到期 (\d{4}-)?12-\d\d$/)
      }
      // Online, lost and offline rows keep their status on the right, one above the other, and the
      // unbind buttons line up the same way.
      const rights = await Promise.all([0, 1, 2].map(async index => {
        const row = await box(deviceRows.nth(index))
        const status = await box(deviceRows.nth(index).getByTestId('end-user-device-status'))
        const unbind = await box(deviceRows.nth(index).getByTestId('end-user-device-unbind'))
        return {
          status: status.x + status.width,
          unbind: unbind.x + unbind.width,
          centerOffset: status.y + status.height / 2 - (row.y + row.height / 2),
        }
      }))
      for (const right of rights) {
        expect(Math.abs(right.status - rights[0]!.status)).toBeLessThanOrEqual(0.5)
        expect(Math.abs(right.unbind - rights[0]!.unbind)).toBeLessThanOrEqual(0.5)
        expect(Math.abs(right.centerOffset)).toBeLessThanOrEqual(1)
      }
      // The summary and, on phones, each row's line are shortened rather than cut off.
      const summary = dialog.getByTestId(viewport.width < 640 ? 'end-user-device-summary-short' : 'end-user-device-summary-full')
      await expect(summary).toBeVisible()
      expect(await summary.evaluate(element => element.parentElement!.scrollWidth <= element.parentElement!.clientWidth)).toBe(true)
      if (viewport.width < 640) {
        for (let index = 0; index < 3; index += 1) {
          const short = deviceRows.nth(index).getByTestId('end-user-device-meta-short')
          await expect(short).toBeVisible()
          expect(await short.evaluate(element => element.parentElement!.scrollWidth <= element.parentElement!.clientWidth)).toBe(true)
        }
      }

      // A long tab fills the dialog to its cap and scrolls under the header and tabs, which stay put.
      const body = dialog.getByTestId('end-user-detail-body')
      const fullBox = await box(dialog)
      if (viewport.width >= 640) expect(fullBox.height).toBeCloseTo(viewport.height * 0.85, 0)
      else expect(fullBox.height).toBe(viewport.height)
      const before = { header: await box(header), tabs: await box(dialog.getByTestId('end-user-detail-tabs')) }
      expect(await body.evaluate(element => element.scrollHeight > element.clientHeight)).toBe(true)
      await body.evaluate(element => { element.scrollTop = element.scrollHeight })
      await expect.poll(() => body.evaluate(element => element.scrollTop)).toBeGreaterThan(0)
      expect(await box(header)).toEqual(before.header)
      expect(await box(dialog.getByTestId('end-user-detail-tabs'))).toEqual(before.tabs)
      // The scrollbar does not pull the rows in from the header's and tabs' right edge.
      const deviceCard = await box(dialog.getByTestId('end-user-detail-content').locator('[data-testid="end-user-device"]').first())
      expect(Math.abs(deviceCard.x + deviceCard.width - (closeBox.x + closeBox.width))).toBeLessThanOrEqual(1.5)
      expect(Math.abs(deviceCard.x - avatar.x)).toBeLessThanOrEqual(1.5)
      const lastRow = await box(deviceRows.last())
      const bodyBox = await box(body)
      expect(lastRow.y + lastRow.height).toBeLessThanOrEqual(bodyBox.y + bodyBox.height)
      expect(lastRow.y).toBeGreaterThanOrEqual(before.tabs.y + before.tabs.height)

      // Switching back to a short tab moves only the bottom edge on desktop, never the header.
      await tabs.nth(0).click()
      await expect(page).toHaveURL(/tab=profile/)
      expect(await box(header)).toEqual(before.header)

      await expectNoPageHorizontalOverflow(page)
    })
  }
}

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test(`lines the level block up with the rights at ${viewport.width}px`, async ({ page }) => {
    await page.setViewportSize(viewport)
    await page.goto('/license/users?user=e2e-user&tab=rights')
    const dialog = page.getByTestId('end-user-detail-dialog')
    const grid = dialog.getByTestId('end-user-level-grid')
    await expect(grid).toContainText('还差 670 分')
    await page.waitForTimeout(300)

    // The rights, the level summary and the ledger share their left and right edges.
    const rights = await box(dialog.getByTestId('end-user-detail-rights'))
    for (const card of [await box(dialog.getByTestId('end-user-level-summary')), await box(dialog.getByTestId('end-user-level-ledger'))]) {
      expect(Math.abs(card.x - rights.x)).toBeLessThanOrEqual(0.5)
      expect(Math.abs(card.x + card.width - (rights.x + rights.width))).toBeLessThanOrEqual(0.5)
    }

    // The level fields start on the rights' columns. The trial takes two cells: beside the hold on
    // three columns, a row of its own on two, so the last row is full either way.
    const lefts = async (testId: string) => (await dialog.getByTestId(testId).locator('p.text-\\[10px\\]')
      .evaluateAll(elements => elements.map(element => Math.round(element.getBoundingClientRect().x))))
    const rightColumns = [...new Set(await lefts('end-user-detail-rights-grid'))].sort((a, b) => a - b)
    const levelLefts = await lefts('end-user-level-grid')
    for (const left of levelLefts) expect(rightColumns).toContain(left)
    expect(levelLefts.slice(-1)[0]).toBe(rightColumns[viewport.width >= 1280 ? 1 : 0])
    await expect(grid).toContainText(/专业版，到 (\d{4}-)?10-12/)

    // Every ledger column lines up with its heading: the date on the left, the numbers on the right.
    const cells = async (row: Locator) => row.locator('span').evaluateAll(elements => elements.map((element) => {
      const rect = element.getBoundingClientRect()
      return { left: rect.left, right: rect.right, top: rect.top }
    }))
    const head = await cells(dialog.getByTestId('end-user-level-head'))
    const days = dialog.getByTestId('end-user-level-day')
    await expect(days).toHaveCount(3)
    for (let index = 0; index < 3; index += 1) {
      const row = await cells(days.nth(index))
      expect(row).toHaveLength(5)
      expect(Math.abs(row[0]!.left - head[0]!.left)).toBeLessThanOrEqual(0.5)
      for (let column = 1; column < 5; column += 1) {
        expect(Math.abs(row[column]!.right - head[column]!.right)).toBeLessThanOrEqual(0.5)
      }
      for (const cell of row) expect(Math.abs(cell.top - row[0]!.top)).toBeLessThanOrEqual(1)
    }
    await expect(days.nth(2)).toContainText('-128')

    await expectNoPageHorizontalOverflow(page)
  })
}
