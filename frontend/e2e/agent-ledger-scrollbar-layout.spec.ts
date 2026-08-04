import { expect, test } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

test.beforeEach(async ({ page }) => {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname

    if (path === '/api/install/status') {
      await route.fulfill({ json: { installed: true } })
      return
    }

    if (path === '/api/v1/apps') {
      await route.fulfill({ json: [{ app_id: 'app-scrollbar', name: 'Scrollbar App', status: 'active' }] })
      return
    }

    if (path === '/api/v1/apps/app-scrollbar') {
      await route.fulfill({ json: { app_id: 'app-scrollbar', agent_enabled: true } })
      return
    }

    if (path === '/api/v1/agents/ledger') {
      await route.fulfill({
        json: {
          total: 1,
          items: [{
            log_id: 'ledger-scrollbar-1',
            created_at: '2026-08-01T00:00:00Z',
            license_user_id: 'license-user-scrollbar',
            username: 'Ledger User',
            type: 'recharge',
            money_change: 10,
            before_money: 0,
            after_money: 10,
          }],
        },
      })
      return
    }

    await route.fulfill({ json: {} })
  })
})

test('aligns agent ledger panels with header actions when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')

  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/agent/ledger')

  const ledgerPage = page.getByTestId('agent-ledger-page')
  const ledgerContent = page.getByTestId('agent-ledger-content')
  const refreshButton = page.locator('#page-header-actions button').last()
  await expect(ledgerPage).toBeVisible()
  await expect(ledgerContent).toBeVisible()
  await expect(refreshButton).toBeVisible()

  await ledgerPage.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => ledgerPage.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(async () => {
    const [refreshBox, contentBox] = await Promise.all([
      refreshButton.boundingBox(),
      ledgerContent.boundingBox(),
    ])

    expect(refreshBox).not.toBeNull()
    expect(contentBox).not.toBeNull()
    const refreshRight = (refreshBox?.x ?? 0) + (refreshBox?.width ?? 0)
    const contentRight = (contentBox?.x ?? 0) + (contentBox?.width ?? 0)
    return Math.abs(refreshRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
})
