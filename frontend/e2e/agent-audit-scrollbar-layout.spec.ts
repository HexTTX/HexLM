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

    if (path === '/api/v1/agents/audit') {
      await route.fulfill({
        json: {
          items: [{
            record_id: 'audit-scrollbar-1',
            card_code: 'CARD-SCROLLBAR',
            agent_name: 'Agent Scrollbar',
            product_name: 'Monthly License',
            fetch_time: '2026-08-01T00:00:00Z',
            status: 'unused',
            use_user: '',
          }],
        },
      })
      return
    }

    await route.fulfill({ json: {} })
  })
})

test('aligns agent audit panels with header actions when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')

  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/agent/audit')

  const auditPage = page.getByTestId('agent-audit-page')
  const auditContent = page.getByTestId('agent-audit-content')
  const refreshButton = page.locator('#page-header-actions button').last()
  await expect(auditPage).toBeVisible()
  await expect(auditContent).toBeVisible()
  await expect(refreshButton).toBeVisible()

  await auditPage.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => auditPage.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(async () => {
    const [refreshBox, cardBox] = await Promise.all([
      refreshButton.boundingBox(),
      auditContent.boundingBox(),
    ])

    expect(refreshBox).not.toBeNull()
    expect(cardBox).not.toBeNull()
    const refreshRight = (refreshBox?.x ?? 0) + (refreshBox?.width ?? 0)
    const cardRight = (cardBox?.x ?? 0) + (cardBox?.width ?? 0)
    return Math.abs(refreshRight - cardRight)
  }).toBeLessThanOrEqual(0.5)
})
