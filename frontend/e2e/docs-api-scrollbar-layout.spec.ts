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

const overflowingFields = Array.from({ length: 36 }, (_, index) => ({
  name: `field_${index + 1}`,
  type: 'string',
  required: index % 2 === 0,
  desc: `字段说明 ${index + 1}`,
}))

const overflowingDocsApiFixture = {
  ...docsApiFixture,
  groups: [{
    ...docsApiFixture.groups[0],
    endpoints: [{
      ...docsApiFixture.groups[0].endpoints[0],
      params: overflowingFields,
      response_schema: overflowingFields,
    }],
  }],
}

test.beforeEach(async ({ page }) => {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/docs/api', route => route.fulfill({ json: docsApiFixture }))
})

test('aligns API documentation detail cards with the desktop toolbar boundary when the scrollbar consumes layout width', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1566, height: 708 })
  await page.goto('/docs/api')

  const headerActions = page.locator('#page-header-actions')
  const scrollPane = page.getByTestId('docs-api-detail-pane')
  const contentCard = page.getByTestId('docs-api-unified-detail').locator('.app-content-panel').first()
  await expect(headerActions).toBeVisible()
  await expect(scrollPane).toBeVisible()
  await expect(contentCard).toBeVisible()

  await scrollPane.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => scrollPane.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(async () => {
    const [headerBox, cardBox] = await Promise.all([
      headerActions.boundingBox(),
      contentCard.boundingBox(),
    ])

    expect(headerBox).not.toBeNull()
    expect(cardBox).not.toBeNull()
    const expectedContentRight = (headerBox?.x ?? 0) + (headerBox?.width ?? 0)
    const contentRight = (cardBox?.x ?? 0) + (cardBox?.width ?? 0)
    return Math.abs(expectedContentRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
})

test('aligns detail cards after asynchronous content creates the scrollbar', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.unroute('**/api/docs/api')
  await page.route('**/api/docs/api', async route => {
    await new Promise(resolve => setTimeout(resolve, 100))
    await route.fulfill({ json: overflowingDocsApiFixture })
  })
  await page.setViewportSize({ width: 1566, height: 708 })
  await page.goto('/docs/api')

  const headerActions = page.locator('#page-header-actions')
  const scrollPane = page.getByTestId('docs-api-detail-pane')
  const contentCard = page.getByTestId('docs-api-unified-detail').locator('.app-content-panel').first()
  await expect(headerActions).toBeVisible()
  await expect(scrollPane).toBeVisible()
  await expect(contentCard).toBeVisible()
  await expect(page.getByTestId('docs-api-unified-request-fields').locator('tbody tr')).toHaveCount(36)
  await scrollPane.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
  })
  await expect.poll(() => scrollPane.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(() => scrollPane.evaluate(element => element.scrollHeight - element.clientHeight)).toBeGreaterThan(0)

  await expect.poll(async () => {
    const [headerBox, cardBox] = await Promise.all([
      headerActions.boundingBox(),
      contentCard.boundingBox(),
    ])

    expect(headerBox).not.toBeNull()
    expect(cardBox).not.toBeNull()
    const expectedContentRight = (headerBox?.x ?? 0) + (headerBox?.width ?? 0)
    const contentRight = (cardBox?.x ?? 0) + (cardBox?.width ?? 0)
    return Math.abs(expectedContentRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
})

test('aligns the desktop scope switch with the API detail card', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1566, height: 708 })
  await page.goto('/docs/api')

  const scopeSwitch = page.locator('#page-header-actions > div.grid-cols-2')
  const lastScopeButton = scopeSwitch.locator('button').last()
  const detailCard = page.getByTestId('docs-api-unified-detail').locator('.app-content-panel').first()
  await expect(scopeSwitch).toBeVisible()
  await expect(lastScopeButton).toBeVisible()
  await expect(detailCard).toBeVisible()

  await expect.poll(async () => {
    const [scopeBox, cardBox] = await Promise.all([
      scopeSwitch.boundingBox(),
      detailCard.boundingBox(),
    ])

    expect(scopeBox).not.toBeNull()
    expect(cardBox).not.toBeNull()
    return Math.abs((scopeBox?.x ?? 0) + (scopeBox?.width ?? 0) - ((cardBox?.x ?? 0) + (cardBox?.width ?? 0)))
  }).toBeLessThanOrEqual(0.5)

  await expect.poll(async () => {
    const [buttonBox, cardBox] = await Promise.all([
      lastScopeButton.boundingBox(),
      detailCard.boundingBox(),
    ])

    expect(buttonBox).not.toBeNull()
    expect(cardBox).not.toBeNull()
    return Math.abs((buttonBox?.x ?? 0) + (buttonBox?.width ?? 0) - ((cardBox?.x ?? 0) + (cardBox?.width ?? 0)))
  }).toBeLessThanOrEqual(1)
})
