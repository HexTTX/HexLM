/******************************************************************************
 *  File: frontend/e2e/docs-api-scrollbar-layout.spec.ts
 *  Description: Frontend module for docs-api-scrollbar-layout spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-01
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

const docsApiFixture = {
  groups: [{
    id: 'public',
    name: '公开商城',
    desc: '公开销售页接口',
    scope: 'client',
    endpoints: [{
      method: 'GET',
      path: '/api/shop/announcement/asset/:app_id/:filename',
      name: '获取商城公告客服图片',
      desc: '读取商城公告里的客服图片',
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

const portraitDocsApiFixture = {
  ...docsApiFixture,
  groups: [{
    ...docsApiFixture.groups[0],
    endpoints: Array.from({ length: 52 }, (_, index) => ({
      ...docsApiFixture.groups[0].endpoints[0],
      path: `/api/shop/endpoint-${index + 1}`,
      name: `商城接口 ${index + 1}`,
      desc: `读取第 ${index + 1} 个接口配置`,
      params: index === 0 ? overflowingFields : [],
      response_schema: index === 0 ? overflowingFields : [],
    })),
  }],
}

test.beforeEach(async ({ page }) => {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/v1/docs/api', route => route.fulfill({ json: docsApiFixture }))
})

test('matches the guide top spacing in the compact desktop reader', async ({ page }) => {
  await page.route('**/api/v1/docs/guide', route => route.fulfill({
    json: {
      steps: [{ id: 1, title: '创建应用', desc: '复制应用标识', icon: 'app' }],
      code_examples: [],
      faqs: [],
    },
  }))
  await page.setViewportSize({ width: 659, height: 900 })

  await page.goto('/docs/api')
  const apiStage = page.getByTestId('admin-route-stage')
  const apiSearch = page.locator('#docs-api-search')
  await expect(apiSearch).toBeVisible()
  const [apiStageBox, apiSearchBox] = await Promise.all([
    apiStage.boundingBox(),
    apiSearch.boundingBox(),
  ])
  expect(apiStageBox).not.toBeNull()
  expect(apiSearchBox).not.toBeNull()

  await page.goto('/docs/guide')
  const guideStage = page.getByTestId('admin-route-stage')
  const guideCard = page.getByTestId('docs-guide-content').locator('.app-content-panel').first()
  await expect(guideCard).toBeVisible()
  const [guideStageBox, guideCardBox] = await Promise.all([
    guideStage.boundingBox(),
    guideCard.boundingBox(),
  ])
  expect(guideStageBox).not.toBeNull()
  expect(guideCardBox).not.toBeNull()

  const apiTopSpacing = (apiSearchBox?.y ?? 0) - (apiStageBox?.y ?? 0)
  const guideTopSpacing = (guideCardBox?.y ?? 0) - (guideStageBox?.y ?? 0)
  expect(Math.abs(apiTopSpacing - guideTopSpacing)).toBeLessThanOrEqual(1)
})

test('matches the guide top spacing in the narrow reader', async ({ page }) => {
  await page.route('**/api/v1/docs/guide', route => route.fulfill({
    json: {
      steps: [{ id: 1, title: '创建应用', desc: '复制应用标识', icon: 'app' }],
      code_examples: [],
      faqs: [],
    },
  }))
  await page.setViewportSize({ width: 627, height: 437 })

  await page.goto('/docs/api')
  const apiStage = page.getByTestId('admin-route-stage')
  const apiSearch = page.locator('#docs-api-search')
  await expect(apiSearch).toBeVisible()
  const [apiStageBox, apiSearchBox] = await Promise.all([
    apiStage.boundingBox(),
    apiSearch.boundingBox(),
  ])
  expect(apiStageBox).not.toBeNull()
  expect(apiSearchBox).not.toBeNull()

  await page.goto('/docs/guide')
  const guideStage = page.getByTestId('admin-route-stage')
  const guideCard = page.getByTestId('docs-guide-content').locator('.app-content-panel').first()
  await expect(guideCard).toBeVisible()
  const [guideStageBox, guideCardBox] = await Promise.all([
    guideStage.boundingBox(),
    guideCard.boundingBox(),
  ])
  expect(guideStageBox).not.toBeNull()
  expect(guideCardBox).not.toBeNull()

  const apiTopSpacing = (apiSearchBox?.y ?? 0) - (apiStageBox?.y ?? 0)
  const guideTopSpacing = (guideCardBox?.y ?? 0) - (guideStageBox?.y ?? 0)
  expect(Math.abs(apiTopSpacing - guideTopSpacing)).toBeLessThanOrEqual(1)
})

test('keeps scope tabs after the status code control and hides refresh on mobile', async ({ page }) => {
  await page.setViewportSize({ width: 343, height: 900 })
  await page.goto('/docs/api')

  const searchInput = page.locator('#docs-api-search')
  const searchToolbar = page.getByTestId('docs-api-search-toolbar')
  const inlineScopeSwitch = page.getByTestId('docs-api-mobile-scope-switch')
  const statusCodeButton = page.getByRole('button', { name: '状态码' })
  const refreshButton = searchToolbar.locator('button').filter({ has: page.locator('svg.lucide-refresh-cw') })
  const navCard = page.getByTestId('docs-api-nav-card')
  const desktopScopeSwitch = page.getByTestId('docs-api-desktop-scope-switch')
  await expect(searchInput).toBeVisible()
  await expect(inlineScopeSwitch).toBeVisible()
  await expect(navCard).toBeVisible()
  await expect(desktopScopeSwitch).toBeHidden()

  const [searchBox, inlineBox, statusCodeBox, toolbarBox, navCardBox] = await Promise.all([
    searchInput.boundingBox(),
    inlineScopeSwitch.boundingBox(),
    statusCodeButton.boundingBox(),
    searchToolbar.boundingBox(),
    navCard.boundingBox(),
  ])
  expect(searchBox).not.toBeNull()
  expect(inlineBox).not.toBeNull()
  expect(statusCodeBox).not.toBeNull()
  expect(toolbarBox).not.toBeNull()
  expect(navCardBox).not.toBeNull()
  expect(Math.abs((searchBox?.x ?? 0) - (toolbarBox?.x ?? 0))).toBeLessThanOrEqual(1)
  expect(statusCodeBox?.x ?? 0).toBeGreaterThanOrEqual((searchBox?.x ?? 0) + (searchBox?.width ?? 0) - 1)
  expect(inlineBox?.x ?? 0).toBeGreaterThanOrEqual((statusCodeBox?.x ?? 0) + (statusCodeBox?.width ?? 0) - 1)
  expect(Math.abs((statusCodeBox?.y ?? 0) - (searchBox?.y ?? 0))).toBeLessThanOrEqual(1)
  expect(Math.abs((inlineBox?.y ?? 0) - (searchBox?.y ?? 0))).toBeLessThanOrEqual(1)
  expect((inlineBox?.x ?? 0) + (inlineBox?.width ?? 0)).toBeLessThanOrEqual((toolbarBox?.x ?? 0) + (toolbarBox?.width ?? 0))
  expect(Math.abs(((navCardBox?.x ?? 0) + (navCardBox?.width ?? 0)) - ((toolbarBox?.x ?? 0) + (toolbarBox?.width ?? 0)))).toBeLessThanOrEqual(1)
  await expect(refreshButton).toBeHidden()
  const activeScopeTrigger = inlineScopeSwitch.locator('[role="tab"][data-state="active"]')
  const scopeIndicator = inlineScopeSwitch.locator('.hexlm-tabs-indicator')
  const [activeScopeBox, scopeIndicatorBox] = await Promise.all([
    activeScopeTrigger.boundingBox(),
    scopeIndicator.boundingBox(),
  ])
  expect(activeScopeBox).not.toBeNull()
  expect(scopeIndicatorBox).not.toBeNull()
  expect(Math.abs((scopeIndicatorBox?.y ?? 0) - (activeScopeBox?.y ?? 0))).toBeLessThanOrEqual(1)
  expect(Math.abs((scopeIndicatorBox?.height ?? 0) - (activeScopeBox?.height ?? 0))).toBeLessThanOrEqual(1)
  expect(Math.abs((activeScopeBox?.y ?? 0) - (inlineBox?.y ?? 0) - 2)).toBeLessThanOrEqual(1)
  expect(Math.abs(((inlineBox?.y ?? 0) + (inlineBox?.height ?? 0)) - ((activeScopeBox?.y ?? 0) + (activeScopeBox?.height ?? 0)) - 2)).toBeLessThanOrEqual(1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
})

test('keeps long API reader sections stacked without overlap below the compact-desktop breakpoint', async ({ page }) => {
  await page.unroute('**/api/v1/docs/api')
  await page.route('**/api/v1/docs/api', route => route.fulfill({ json: portraitDocsApiFixture }))
  await page.setViewportSize({ width: 627, height: 900 })
  await page.goto('/docs/api')

  const pageRoot = page.getByTestId('docs-api-page')
  const sidebar = page.getByTestId('docs-api-sidebar')
  const detailPane = page.getByTestId('docs-api-detail-pane')
  await expect(pageRoot).toBeVisible()
  await expect(sidebar).toBeVisible()
  await expect(detailPane).toBeVisible()

  await expect.poll(async () => {
    const [sidebarBox, detailBox] = await Promise.all([
      sidebar.boundingBox(),
      detailPane.boundingBox(),
    ])

    expect(sidebarBox).not.toBeNull()
    expect(detailBox).not.toBeNull()
    expect(sidebarBox?.height ?? 0).toBeGreaterThan(0)
    return (detailBox?.y ?? 0) - ((sidebarBox?.y ?? 0) + (sidebarBox?.height ?? 0))
  }).toBeGreaterThanOrEqual(-1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
})

test('keeps the narrow API search toolbar outside the content scroll region', async ({ page }) => {
  await page.unroute('**/api/v1/docs/api')
  await page.route('**/api/v1/docs/api', route => route.fulfill({ json: overflowingDocsApiFixture }))
  await page.setViewportSize({ width: 627, height: 437 })
  await page.goto('/docs/api')

  const pageRoot = page.getByTestId('docs-api-page')
  const searchToolbar = page.getByTestId('docs-api-search-toolbar')
  const contentScroll = page.getByTestId('docs-api-content-scroll')
  await expect(pageRoot).toBeVisible()
  await expect(searchToolbar).toBeVisible()
  await expect(contentScroll).toBeVisible()

  const [pageRootBox, toolbarBox, contentBox] = await Promise.all([
    pageRoot.boundingBox(),
    searchToolbar.boundingBox(),
    contentScroll.boundingBox(),
  ])
  expect(pageRootBox).not.toBeNull()
  expect(toolbarBox).not.toBeNull()
  expect(contentBox).not.toBeNull()
  expect(contentBox?.y ?? 0).toBeGreaterThanOrEqual((toolbarBox?.y ?? 0) + (toolbarBox?.height ?? 0) - 1)
  expect(Math.abs((contentBox?.y ?? 0) - ((toolbarBox?.y ?? 0) + (toolbarBox?.height ?? 0)))).toBeLessThanOrEqual(12.5)
  expect(Math.abs(((contentBox?.x ?? 0) + (contentBox?.width ?? 0)) - ((pageRootBox?.x ?? 0) + (pageRootBox?.width ?? 0)))).toBeLessThanOrEqual(1)
  expect(await pageRoot.evaluate(element => getComputedStyle(element).overflowY)).toBe('hidden')
  expect(await contentScroll.evaluate(element => getComputedStyle(element).overflowX)).toBe('hidden')
  expect(await contentScroll.evaluate(element => getComputedStyle(element).overflowY)).toBe('auto')
  await expect.poll(() => contentScroll.evaluate(element => element.scrollHeight - element.clientHeight)).toBeGreaterThan(0)
  expect(await pageRoot.evaluate(element => element.scrollHeight - element.clientHeight)).toBeLessThanOrEqual(1)

  const toolbarTop = toolbarBox?.y ?? 0
  await contentScroll.evaluate(element => { element.scrollTop = element.scrollHeight })
  await expect.poll(async () => (await searchToolbar.boundingBox())?.y ?? 0).toBe(toolbarTop)
})

test('keeps the API reader stacked in the compact scroll layout at 659px', async ({ page }) => {
  await page.setViewportSize({ width: 659, height: 900 })
  await page.goto('/docs/api')

  const pageRoot = page.getByTestId('docs-api-page')
  const desktopScopeSwitch = page.getByTestId('docs-api-desktop-scope-switch')
  const inlineScopeSwitch = page.getByTestId('docs-api-mobile-scope-switch')
  const contentScroll = page.getByTestId('docs-api-content-scroll')
  const sidebar = page.getByTestId('docs-api-sidebar')
  const detailPane = page.getByTestId('docs-api-detail-pane')

  await expect(pageRoot).toBeVisible()
  await expect(desktopScopeSwitch).toBeHidden()
  await expect(inlineScopeSwitch).toBeVisible()
  await expect(contentScroll).toBeVisible()
  await expect(pageRoot).toHaveCSS('display', 'grid')

  await expect.poll(async () => {
    const [sidebarBox, detailBox] = await Promise.all([
      sidebar.boundingBox(),
      detailPane.boundingBox(),
    ])

    expect(sidebarBox).not.toBeNull()
    expect(detailBox).not.toBeNull()
    return {
      sidebarBottom: (sidebarBox?.y ?? 0) + (sidebarBox?.height ?? 0),
      detailTop: detailBox?.y ?? 0,
      detailWidth: detailBox?.width ?? 0,
    }
  }).toEqual(expect.objectContaining({ detailWidth: expect.any(Number) }))

  const [sidebarBox, detailBox] = await Promise.all([
    sidebar.boundingBox(),
    detailPane.boundingBox(),
  ])
  expect(sidebarBox).not.toBeNull()
  expect(detailBox).not.toBeNull()
  expect((detailBox?.y ?? 0)).toBeGreaterThanOrEqual((sidebarBox?.y ?? 0) + (sidebarBox?.height ?? 0) - 1)
  expect(detailBox?.width ?? 0).toBeGreaterThan(0)
  expect(await contentScroll.evaluate(element => getComputedStyle(element).overflowX)).toBe('hidden')
  expect(await contentScroll.evaluate(element => getComputedStyle(element).overflowY)).toBe('auto')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
})

test('does not reserve a header action row after returning to the compact API reader', async ({ page }) => {
  await page.setViewportSize({ width: 659, height: 900 })
  await page.goto('/docs/api')

  const searchToolbar = page.getByTestId('docs-api-search-toolbar')
  const routeStage = page.getByTestId('admin-route-stage')
  await expect(searchToolbar).toBeVisible()
  const [initialSearchBox, initialStageBox] = await Promise.all([
    searchToolbar.boundingBox(),
    routeStage.boundingBox(),
  ])
  expect(initialSearchBox).not.toBeNull()
  expect(initialStageBox).not.toBeNull()

  await page.getByRole('tab', { name: '接入指南' }).click()
  await expect(page).toHaveURL(/\/docs\/guide$/)
  await page.getByRole('tab', { name: '接口文档' }).click()
  await expect(page).toHaveURL(/\/docs\/api$/)
  await expect(searchToolbar).toBeVisible()

  const [returnedSearchBox, returnedStageBox] = await Promise.all([
    searchToolbar.boundingBox(),
    routeStage.boundingBox(),
  ])
  expect(returnedSearchBox).not.toBeNull()
  expect(returnedStageBox).not.toBeNull()
  expect(Math.abs((returnedSearchBox?.y ?? 0) - (returnedStageBox?.y ?? 0) - 12)).toBeLessThanOrEqual(1)
  expect(Math.abs((returnedSearchBox?.y ?? 0) - (initialSearchBox?.y ?? 0))).toBeLessThanOrEqual(1)
  await expect(page.locator('#page-header-actions')).toBeEmpty()
})

test('aligns API documentation detail cards with the desktop detail scrollbar gutter', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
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

test('aligns detail cards after asynchronous content creates the detail scrollbar', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.unroute('**/api/v1/docs/api')
  await page.route('**/api/v1/docs/api', async route => {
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
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1566, height: 708 })
  await page.goto('/docs/api')

  const scopeSwitch = page.getByTestId('docs-api-desktop-scope-tabs')
  const detailCard = page.getByTestId('docs-api-unified-detail').locator('.app-content-panel').first()
  await expect(scopeSwitch).toBeVisible()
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
})

test('aligns compact portrait API detail card with the navigation card', async ({ page }) => {
  await page.unroute('**/api/v1/docs/api')
  await page.route('**/api/v1/docs/api', route => route.fulfill({ json: portraitDocsApiFixture }))
  await page.setViewportSize({ width: 935, height: 1568 })
  await page.goto('/docs/api')

  const searchToolbar = page.getByTestId('docs-api-search-toolbar')
  const search = searchToolbar.locator('#docs-api-search')
  const statusCodeButton = page.getByRole('button', { name: '状态码' })
  const inlineScopeSwitch = page.getByTestId('docs-api-inline-scope-switch')
  const refreshButton = searchToolbar.locator('button').filter({ has: page.locator('svg.lucide-refresh-cw') })
  const sidebar = page.getByTestId('docs-api-sidebar')
  const navCard = page.getByTestId('docs-api-nav-card')
  const detailPane = page.getByTestId('docs-api-detail-pane')
  const detailCard = page.getByTestId('docs-api-unified-detail').locator('.app-content-panel').first()
  await expect(navCard).toBeVisible()
  await expect(detailCard).toBeVisible()
  const [toolbarBox, searchBox, statusCodeBox, scopeBox, refreshBox, sidebarBox, navCardBox, detailPaneBox, detailCardBox] = await Promise.all([
    searchToolbar.boundingBox(),
    search.boundingBox(),
    statusCodeButton.boundingBox(),
    inlineScopeSwitch.boundingBox(),
    refreshButton.boundingBox(),
    sidebar.boundingBox(),
    navCard.boundingBox(),
    detailPane.boundingBox(),
    detailCard.boundingBox(),
  ])
  expect(toolbarBox).not.toBeNull()
  expect(searchBox).not.toBeNull()
  expect(statusCodeBox).not.toBeNull()
  expect(scopeBox).not.toBeNull()
  expect(refreshBox).not.toBeNull()
  expect(sidebarBox).not.toBeNull()
  expect(detailPaneBox).not.toBeNull()
  expect(detailCardBox).not.toBeNull()
  expect(searchBox!.x).toBeCloseTo(toolbarBox!.x + 16, 0)
  expect(searchBox!.width).toBeGreaterThan(220)
  expect(statusCodeBox!.x).toBeGreaterThan(searchBox!.x + searchBox!.width)
  expect(refreshBox!.x).toBeGreaterThan(statusCodeBox!.x + statusCodeBox!.width)
  expect(statusCodeBox!.y).toBeCloseTo(searchBox!.y, 0)
  expect(scopeBox!.y).toBeCloseTo(statusCodeBox!.y, 0)
  expect(refreshBox!.y).toBeCloseTo(statusCodeBox!.y, 0)
  expect(scopeBox!.x + scopeBox!.width).toBeCloseTo(detailCardBox!.x + detailCardBox!.width, 0)
  expect(detailCardBox!.y).toBeCloseTo(navCardBox!.y, 0)
  expect(detailPaneBox!.y).toBeCloseTo(sidebarBox!.y, 0)
})

test('aligns wide desktop API detail card with the navigation card', async ({ page }) => {
  for (const viewport of [
    { width: 1440, height: 900 },
    { width: 1280, height: 800 },
    { width: 1366, height: 768 },
  ]) {
    await page.setViewportSize(viewport)
    await page.goto('/docs/api')

    const navCard = page.getByTestId('docs-api-nav-card')
    const detailCard = page.getByTestId('docs-api-unified-detail').locator('.app-content-panel').first()
    await expect(navCard).toBeVisible()
    await expect(detailCard).toBeVisible()

    const [navCardBox, detailCardBox] = await Promise.all([
      navCard.boundingBox(),
      detailCard.boundingBox(),
    ])
    expect(navCardBox).not.toBeNull()
    expect(detailCardBox).not.toBeNull()
    expect(detailCardBox!.y).toBeCloseTo(navCardBox!.y, 0)
  }
})
