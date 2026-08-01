import { expect, test } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

const docsApiFixture = {
  groups: [{
    id: 'public',
    name: '客户端公开接口',
    desc: '客户端接口',
    scope: 'client',
    endpoints: [{
      method: 'GET',
      path: '/public/client/config',
      name: '客户端配置',
      desc: '读取应用配置',
      auth: false,
      params: [{ name: 'app_id', type: 'string', required: true, desc: '应用标识' }],
      response: '{"code":0}',
    }],
  }],
  error_codes: [],
  headers: [],
  sign_algorithm: null,
}

test.beforeEach(async ({ page }) => {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/docs/api', route => route.fulfill({ json: docsApiFixture }))
})

test('aligns API documentation detail cards with their scroll pane boundary when the scrollbar consumes layout width', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/docs/api')

  const scrollPane = page.getByTestId('docs-api-detail-pane')
  const contentCard = page.getByTestId('docs-api-unified-detail').locator('.app-content-panel').first()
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
