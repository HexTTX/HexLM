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
      await route.fulfill({ json: [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }] })
      return
    }

    if (path === '/api/v1/apps/e2e-app') {
      await route.fulfill({ json: { encryption_mode: 'plain' } })
      return
    }

    if (path === '/api/v1/apps/e2e-app/versions') {
      await route.fulfill({ json: { items: [] } })
      return
    }

    if (path === '/api/docs/api') {
      await route.fulfill({
        json: {
          groups: [{
            id: 'public',
            scope: 'client',
            endpoints: [{ method: 'GET', path: '/public/client/config', name: '客户端配置', auth: false }],
          }],
        },
      })
      return
    }

    await route.fulfill({ json: {} })
  })
})

test('aligns API debugging request cards with the request section boundary when the scrollbar consumes layout width', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1566, height: 708 })
  await page.goto('/docs/tools')

  const requestSection = page.getByTestId('docs-tools-request-section')
  const scrollPane = page.getByTestId('docs-tools-content-scroll')
  const contentCard = scrollPane.locator('.app-content-panel').first()
  await expect(requestSection).toBeVisible()
  await expect(scrollPane).toBeVisible()
  await expect(contentCard).toBeVisible()

  await scrollPane.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => scrollPane.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(async () => {
    const [sectionBox, cardBox, borderRight] = await Promise.all([
      requestSection.boundingBox(),
      contentCard.boundingBox(),
      requestSection.evaluate(element => Number.parseFloat(getComputedStyle(element).borderRightWidth)),
    ])

    expect(sectionBox).not.toBeNull()
    expect(cardBox).not.toBeNull()
    const expectedContentRight = (sectionBox?.x ?? 0) + (sectionBox?.width ?? 0) - borderRight
    const contentRight = (cardBox?.x ?? 0) + (cardBox?.width ?? 0)
    return Math.abs(expectedContentRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
})
