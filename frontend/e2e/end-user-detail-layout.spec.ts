import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { endUserFixture } from './helpers/end-user-fixtures'

const profile = {
  ...endUserFixture({
    id: 'e2e-user',
    user_name: 'E2E Detail User',
    phone_masked: '138****0000',
    level: 2,
    entitlement: { coin_balance: 30, trial_grant: true },
  }),
  organization_id: null,
  has_password: true,
  contact_verified_at: null,
  level_points: 120,
  promo_opt_out: false,
  hold: null,
}

async function mockDetailApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account' },
      '/api/v1/license/users/e2e-user': profile,
      '/api/v1/license/users/e2e-user/sessions': {
        items: [{
          id: 's-1',
          device_id: 'dev-1',
          device_info: 'Windows PC',
          ip: '1.2.3.4',
          location: '上海',
          carrier: '',
          status: 'online',
          last_heartbeat_at: '2026-09-27T00:00:00Z',
          created_at: '2026-09-27T00:00:00Z',
        }, {
          id: 's-2',
          device_id: 'dev-2',
          device_info: '',
          ip: '5.6.7.8',
          location: '',
          carrier: '',
          status: 'offline',
          last_heartbeat_at: '2026-09-20T00:00:00Z',
          created_at: '2026-09-20T00:00:00Z',
        }],
      },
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

async function centerY(locator: Locator) {
  const box = await locator.boundingBox()
  expect(box).not.toBeNull()
  return box!.y + box!.height / 2
}

test.beforeEach(async ({ page }) => {
  await mockDetailApi(page)
})

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test(`lays out the end user detail header, tabs and fields at ${viewport.width}px`, async ({ page }) => {
    await page.setViewportSize(viewport)
    await page.goto('/license/users/e2e-user')

    const header = page.getByTestId('end-user-detail-header')
    await expect(page.getByTestId('end-user-detail-name')).toHaveText('E2E Detail User')

    // The back button, the name block and the action trigger share one center line.
    const back = header.getByTestId('end-user-detail-back')
    const trigger = header.getByTestId('end-user-action-trigger')
    const headerCenter = await centerY(header)
    expect(Math.abs(await centerY(back) - headerCenter)).toBeLessThanOrEqual(1)
    expect(Math.abs(await centerY(trigger) - headerCenter)).toBeLessThanOrEqual(1)

    // Every tab label is four characters and all triggers share one top and height.
    const tabs = page.getByTestId('end-user-detail-tabs').getByRole('tab')
    await expect(tabs).toHaveCount(5)
    const tabBoxes = []
    for (let index = 0; index < 5; index += 1) {
      const tab = tabs.nth(index)
      expect((await tab.innerText()).trim()).toHaveLength(4)
      tabBoxes.push(await tab.boundingBox())
    }
    for (const box of tabBoxes) {
      expect(box).not.toBeNull()
      expect(Math.abs(box!.y - tabBoxes[0]!.y)).toBeLessThanOrEqual(0.5)
      expect(Math.abs(box!.height - tabBoxes[0]!.height)).toBeLessThanOrEqual(0.5)
      // Every tab stays on screen; on a phone the icons give way so all five fit.
      expect(box!.x + box!.width).toBeLessThanOrEqual(viewport.width)
    }

    // Field labels in one grid row start at the same top.
    const fields = page.getByTestId('end-user-detail-profile').locator('p.text-\\[10px\\]')
    const fieldBoxes = await fields.evaluateAll(elements => elements.map(element => element.getBoundingClientRect().toJSON() as DOMRect))
    expect(fieldBoxes.length).toBe(12)
    const rows = new Map<number, DOMRect[]>()
    for (const box of fieldBoxes) {
      const key = Math.round(box.y)
      rows.set(key, [...(rows.get(key) ?? []), box])
    }
    // Three columns on wide screens, two on phones where the identity ID takes a row of its own.
    const columns = viewport.width >= 1280 ? 3 : 2
    const rowLefts = [...rows.values()].map(row => row.map(box => Math.round(box.x)).sort((a, b) => a - b))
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
    const sessions = page.getByTestId('end-user-session')
    await expect(sessions).toHaveCount(2)
    await expect(sessions.first().getByTestId('end-user-session-kick')).toBeVisible()
    await expect(sessions.nth(1).getByTestId('end-user-session-meta')).toHaveText(/^5\.6\.7\.8 · 最近心跳 /)
    // Online and offline rows keep their status on the right, one above the other.
    const statusRights = await Promise.all([0, 1].map(async index => {
      const box = await sessions.nth(index).getByTestId('end-user-session-status').boundingBox()
      const row = await sessions.nth(index).boundingBox()
      return { right: box!.x + box!.width, centerOffset: box!.y + box!.height / 2 - (row!.y + row!.height / 2) }
    }))
    expect(Math.abs(statusRights[0]!.right - statusRights[1]!.right)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(statusRights[0]!.centerOffset)).toBeLessThanOrEqual(1)
    expect(Math.abs(statusRights[1]!.centerOffset)).toBeLessThanOrEqual(1)
    if (viewport.width < 640) {
      // The phone line is shortened rather than cut off.
      for (let index = 0; index < 2; index += 1) {
        const short = sessions.nth(index).getByTestId('end-user-session-meta-short')
        await expect(short).toBeVisible()
        expect(await short.evaluate(element => element.parentElement!.scrollWidth <= element.parentElement!.clientWidth)).toBe(true)
      }
    }
    await expectNoPageHorizontalOverflow(page)
  })
}
