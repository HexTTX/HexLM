import { expect, test, type Page } from '@playwright/test'
import { mockScrollbarContentAlignmentApi } from './helpers/scrollbar-content-alignment'

const securityFixture = {
  jwt: {
    version: 7,
    secret_preview: 'jwt-secret-preview',
    access_token_expire: 3600,
    refresh_token_expire: 604800,
  },
  captcha: {
    enabled: true,
    complexity: 'high',
    lock_enabled: true,
    userip_window_seconds: 300,
    userip_max_fails: 5,
    userip_lock_seconds: 900,
    ip_window_seconds: 300,
    ip_max_fails: 20,
    ip_lock_seconds: 900,
    registration_ip_daily_limit: 0,
  },
}

test.beforeEach(async ({ page }) => {
  await mockScrollbarContentAlignmentApi(page)
  await page.route('**/api/system/accounts**', route => route.fulfill({
    json: {
      total: 1,
      items: [{
        id: 'e2e-admin-account',
        username: 'E2E Admin',
        role: 'super_admin',
        status: 'enabled',
        active_sessions: 1,
        created_at: '2026-07-01T00:00:00Z',
      }],
    },
  }))
  await page.route('**/api/system/webhooks**', route => route.fulfill({ json: { total: 0, items: [] } }))
  await page.route('**/api/system/webhook-deliveries**', route => route.fulfill({ json: { total: 0, items: [] } }))
  await page.route('**/api/system/security', route => route.fulfill({ json: securityFixture }))
})

async function expectSettingsBoundary(page: Page) {
  const scrollPage = page.getByTestId('system-settings-page')
  const content = page.getByTestId('system-settings-content')
  await expect(scrollPage).toBeVisible()
  await expect(content).toBeVisible()

  await expect.poll(async () => {
    const [pageBox, contentBox, paddingRight] = await Promise.all([
      scrollPage.boundingBox(),
      content.boundingBox(),
      scrollPage.evaluate(element => Number.parseFloat(getComputedStyle(element).paddingRight)),
    ])

    expect(pageBox).not.toBeNull()
    expect(contentBox).not.toBeNull()
    const expectedContentRight = (pageBox?.x ?? 0) + (pageBox?.width ?? 0) - paddingRight
    const contentRight = (contentBox?.x ?? 0) + (contentBox?.width ?? 0)
    return Math.abs(expectedContentRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
}

test('aligns the system settings shell with the shared page boundary across tabs when the scrollbar consumes layout width', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/system/settings')

  const scrollPage = page.getByTestId('system-settings-page')
  await expect(scrollPage).toBeVisible()
  await scrollPage.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => scrollPage.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)

  for (const tab of ['account', 'webhooks', 'security'] as const) {
    await page.getByTestId(`system-settings-tab-${tab}`).click()
    await expect(page.getByTestId(`system-settings-tab-${tab}`)).toHaveAttribute('aria-pressed', 'true')
    await expectSettingsBoundary(page)
  }
})
