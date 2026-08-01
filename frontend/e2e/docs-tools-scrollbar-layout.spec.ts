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

test('aligns API debugging request cards with their scroll pane boundary when the scrollbar consumes layout width', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1566, height: 708 })
  await page.goto('/docs/tools')

  const scrollPane = page.getByTestId('docs-tools-content-scroll')
  const contentCard = scrollPane.locator('.app-content-panel').first()
  await expect(scrollPane).toBeVisible()
  await expect(contentCard).toBeVisible()

  await scrollPane.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => scrollPane.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(async () => {
    const [paneBox, cardBox, paddingRight] = await Promise.all([
      scrollPane.boundingBox(),
      contentCard.boundingBox(),
      scrollPane.evaluate(element => Number.parseFloat(getComputedStyle(element).paddingRight)),
    ])

    expect(paneBox).not.toBeNull()
    expect(cardBox).not.toBeNull()
    const expectedContentRight = (paneBox?.x ?? 0) + (paneBox?.width ?? 0) - paddingRight
    const contentRight = (cardBox?.x ?? 0) + (cardBox?.width ?? 0)
    return Math.abs(expectedContentRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
})

test('aligns the request history card with the desktop toolbar boundary', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1566, height: 708 })
  await page.goto('/docs/tools')

  const headerActions = page.locator('#page-header-actions')
  const historyCard = page.getByTestId('docs-history-card')
  await expect(headerActions).toBeVisible()
  await expect(historyCard).toBeVisible()

  await expect.poll(async () => {
    const [headerBox, cardBox] = await Promise.all([
      headerActions.boundingBox(),
      historyCard.boundingBox(),
    ])

    expect(headerBox).not.toBeNull()
    expect(cardBox).not.toBeNull()
    const headerRight = (headerBox?.x ?? 0) + (headerBox?.width ?? 0)
    const cardRight = (cardBox?.x ?? 0) + (cardBox?.width ?? 0)
    return Math.abs(headerRight - cardRight)
  }).toBeLessThanOrEqual(0.5)
})

test('aligns the desktop scope switch with the request history card', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1566, height: 708 })
  await page.goto('/docs/tools')

  const scopeSwitch = page.locator('#page-header-actions > div.grid-cols-2')
  const historyCard = page.getByTestId('docs-history-card')
  await expect(scopeSwitch).toBeVisible()
  await expect(historyCard).toBeVisible()

  await expect.poll(async () => {
    const [scopeBox, cardBox] = await Promise.all([
      scopeSwitch.boundingBox(),
      historyCard.boundingBox(),
    ])

    expect(scopeBox).not.toBeNull()
    expect(cardBox).not.toBeNull()
    return Math.abs((scopeBox?.x ?? 0) + (scopeBox?.width ?? 0) - ((cardBox?.x ?? 0) + (cardBox?.width ?? 0)))
  }).toBeLessThanOrEqual(0.5)
})
