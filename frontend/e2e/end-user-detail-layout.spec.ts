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

// Enough sessions that the content scrolls under the header and tabs on every screen.
const sessions = Array.from({ length: 24 }, (_, index) => ({
  id: `s-${index + 1}`,
  device_id: `dev-${index + 1}`,
  device_info: index === 0 ? 'Windows PC' : index === 1 ? '' : `Device ${index + 1}`,
  ip: index === 0 ? '1.2.3.4' : '5.6.7.8',
  location: index === 0 ? '上海' : '',
  carrier: '',
  status: index % 2 === 0 ? 'online' : 'lost',
  last_heartbeat_at: '2026-09-27T00:00:00Z',
  expires_at: '2026-09-27T00:06:00Z',
  created_at: '2026-09-27T00:00:00Z',
}))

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
      '/api/v1/license/users/e2e-user/sessions': { items: sessions },
      '/api/v1/license/users/e2e-sparse/sessions': { items: sessions },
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
      expect(fieldBoxes.length).toBe(12)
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

      await expectNoPageHorizontalOverflow(page)

      await tabs.nth(4).click()
      await expect(page).toHaveURL(/tab=sessions/)
      const sessionRows = dialog.getByTestId('end-user-session')
      await expect(sessionRows).toHaveCount(sessions.length)
      await expect(sessionRows.first().getByTestId('end-user-session-disconnect')).toBeVisible()
      if (viewport.width >= 640) await expect(sessionRows.nth(1).getByTestId('end-user-session-meta')).toHaveText(/^5\.6\.7\.8 · 最近心跳 /)
      // Online and lost rows keep their status on the right, one above the other.
      const statusRights = await Promise.all([0, 1].map(async index => {
        const status = await box(sessionRows.nth(index).getByTestId('end-user-session-status'))
        const row = await box(sessionRows.nth(index))
        return { right: status.x + status.width, centerOffset: status.y + status.height / 2 - (row.y + row.height / 2) }
      }))
      expect(Math.abs(statusRights[0]!.right - statusRights[1]!.right)).toBeLessThanOrEqual(0.5)
      expect(Math.abs(statusRights[0]!.centerOffset)).toBeLessThanOrEqual(1)
      expect(Math.abs(statusRights[1]!.centerOffset)).toBeLessThanOrEqual(1)
      if (viewport.width < 640) {
        // The phone line is shortened rather than cut off.
        for (let index = 0; index < 2; index += 1) {
          const short = sessionRows.nth(index).getByTestId('end-user-session-meta-short')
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
      const sessionCard = await box(dialog.getByTestId('end-user-detail-content').locator('[data-testid="end-user-session"]').first())
      expect(Math.abs(sessionCard.x + sessionCard.width - (closeBox.x + closeBox.width))).toBeLessThanOrEqual(1.5)
      expect(Math.abs(sessionCard.x - avatar.x)).toBeLessThanOrEqual(1.5)
      const lastRow = await box(sessionRows.last())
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
