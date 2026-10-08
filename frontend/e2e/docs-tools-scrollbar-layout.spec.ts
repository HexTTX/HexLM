/******************************************************************************
 *  File: frontend/e2e/docs-tools-scrollbar-layout.spec.ts
 *  Description: Frontend module for docs-tools-scrollbar-layout spec, with helpers and types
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

    if (path === '/api/v1/docs/api') {
      await route.fulfill({
        json: {
          groups: [{
            id: 'public',
            scope: 'client',
            endpoints: [{ method: 'GET', path: '/api/example/items', name: '读取示例条目', auth: false }],
          }],
        },
      })
      return
    }

    if (path === '/api/v1/docs/guide') {
      await route.fulfill({
        json: {
          steps: [{ id: 1, title: '创建应用', desc: '复制应用标识', icon: 'app' }],
          code_examples: [],
          faqs: [],
        },
      })
      return
    }

    if (path === '/api/v1/docs/sdk') {
      await route.fulfill({
        json: {
          sdk_list: [{
            id: 'csharp',
            name: 'C# SDK',
            language: 'CSharp',
            icon: 'Hash',
            version: '1.0.0',
            size: '128KB',
            updated: '2026-05-18',
            features: ['授权验证'],
            download_url: 'https://example.test/csharp.zip',
            github_url: '',
            doc_url: '/docs/guide?lang=csharp',
            color: 'text-blue-500',
            bg: 'bg-blue-500/10',
          }],
          install_commands: [],
          changelog: [],
        },
      })
      return
    }

    await route.fulfill({ json: {} })
  })
})

test('matches guide top spacing for SDK downloads and tools below the small-screen breakpoint', async ({ page }) => {
  await page.setViewportSize({ width: 625, height: 900 })

  await page.goto('/docs/guide')
  const guideTabs = page.locator('[data-page-tabs-list]')
  const guideRefresh = page.locator('#page-header-actions button')
  const guideCard = page.getByTestId('docs-guide-content').locator('.app-content-panel').first()
  await expect(guideRefresh).toBeVisible()
  await expect(guideCard).toBeVisible()

  const [guideTabsBox, guideRefreshBox, guideCardBox] = await Promise.all([
    guideTabs.boundingBox(),
    guideRefresh.boundingBox(),
    guideCard.boundingBox(),
  ])

  await page.goto('/docs/sdk')
  const sdkRefresh = page.getByTestId('docs-sdk-mobile-refresh-button')
  const sdkCard = page.getByTestId('docs-sdk-content').locator('.app-content-panel').first()
  await expect(sdkRefresh).toBeVisible()
  await expect(sdkCard).toBeVisible()
  const [sdkRefreshBox, sdkCardBox] = await Promise.all([
    sdkRefresh.boundingBox(),
    sdkCard.boundingBox(),
  ])

  await page.goto('/docs/tools')
  const toolsCard = page.getByTestId('docs-tools-content').locator('.app-content-panel').first()
  await expect(toolsCard).toBeVisible()
  const toolsCardBox = await toolsCard.boundingBox()

  expect(guideTabsBox).not.toBeNull()
  expect(guideRefreshBox).not.toBeNull()
  expect(guideCardBox).not.toBeNull()
  expect(sdkRefreshBox).not.toBeNull()
  expect(sdkCardBox).not.toBeNull()
  expect(toolsCardBox).not.toBeNull()

  const guideGap = (guideCardBox?.y ?? 0) - ((guideTabsBox?.y ?? 0) + (guideTabsBox?.height ?? 0))
  const sdkGap = (sdkCardBox?.y ?? 0) - ((guideTabsBox?.y ?? 0) + (guideTabsBox?.height ?? 0))
  const toolsGap = (toolsCardBox?.y ?? 0) - ((guideTabsBox?.y ?? 0) + (guideTabsBox?.height ?? 0))
  const guideActionGap = (guideCardBox?.y ?? 0) - ((guideRefreshBox?.y ?? 0) + (guideRefreshBox?.height ?? 0))
  const sdkActionGap = (sdkCardBox?.y ?? 0) - ((sdkRefreshBox?.y ?? 0) + (sdkRefreshBox?.height ?? 0))

  expect(Math.abs(sdkGap - guideGap)).toBeLessThanOrEqual(0.5)
  expect(Math.abs(toolsGap - guideGap)).toBeLessThanOrEqual(0.5)
  expect(Math.abs(sdkActionGap - guideActionGap)).toBeLessThanOrEqual(0.5)
})

test('keeps stacked request card controls aligned at compact width', async ({ page }) => {
  await page.setViewportSize({ width: 659, height: 900 })
  await page.goto('/docs/tools')

  const quickFilter = page.locator('#docs-request-api-filter')
  const quickList = page.getByTestId('docs-request-api-list')
  const firstQuickListItem = quickList.locator(':scope > button').first()
  const pathInput = page.locator('#api-path')
  const sendButton = page.getByTestId('docs-request-send-button')
  const mobileScroll = page.getByTestId('docs-tools-mobile-scroll')
  const pageTabs = page.locator('[data-page-tabs-list]')
  const scopeTabs = page.getByTestId('docs-tools-scope-tabs')
  const cards = page.getByTestId('docs-tools-content').locator('.app-content-panel')
  await expect(quickFilter).toBeVisible()
  await expect(quickList).toBeVisible()
  await expect(firstQuickListItem).toBeVisible()
  await expect(pathInput).toBeVisible()
  await expect(sendButton).toBeVisible()
  await expect(mobileScroll).toBeVisible()
  await expect(pageTabs).toBeVisible()
  await expect(scopeTabs).toBeVisible()
  await expect(cards).toHaveCount(3)

  const [quickFilterBox, quickListBox, firstQuickListItemBox, pathBox, sendBox, mobileScrollBox, firstCardBox, pageTabsBox, scopeTabsBox, cardBoxes] = await Promise.all([
    quickFilter.boundingBox(),
    quickList.boundingBox(),
    firstQuickListItem.boundingBox(),
    pathInput.boundingBox(),
    sendButton.boundingBox(),
    mobileScroll.boundingBox(),
    cards.first().boundingBox(),
    pageTabs.boundingBox(),
    scopeTabs.boundingBox(),
    cards.evaluateAll(elements => elements.map(element => {
      const box = element.getBoundingClientRect()
      return { right: box.right, x: box.x, width: box.width }
    })),
  ])

  expect(quickFilterBox).not.toBeNull()
  expect(quickListBox).not.toBeNull()
  expect(firstQuickListItemBox).not.toBeNull()
  expect(pathBox).not.toBeNull()
  expect(sendBox).not.toBeNull()
  expect(mobileScrollBox).not.toBeNull()
  expect(firstCardBox).not.toBeNull()
  expect(pageTabsBox).not.toBeNull()
  expect(scopeTabsBox).not.toBeNull()
  expect(Math.abs((quickFilterBox?.x ?? 0) + (quickFilterBox?.width ?? 0) - ((pathBox?.x ?? 0) + (pathBox?.width ?? 0)))).toBeLessThanOrEqual(1)
  expect(Math.abs((quickFilterBox?.x ?? 0) + (quickFilterBox?.width ?? 0) - ((sendBox?.x ?? 0) + (sendBox?.width ?? 0)))).toBeLessThanOrEqual(1)
  expect(Math.abs((firstQuickListItemBox?.x ?? 0) + (firstQuickListItemBox?.width ?? 0) - ((quickFilterBox?.x ?? 0) + (quickFilterBox?.width ?? 0)))).toBeLessThanOrEqual(0.5)
  expect(Math.max(...cardBoxes.map(box => box.right)) - Math.min(...cardBoxes.map(box => box.right))).toBeLessThanOrEqual(1)
  expect(Math.abs((quickListBox?.x ?? 0) + (quickListBox?.width ?? 0) - ((pageTabsBox?.x ?? 0) + (pageTabsBox?.width ?? 0)))).toBeLessThanOrEqual(0.5)
  expect(Math.abs((scopeTabsBox?.x ?? 0) + (scopeTabsBox?.width ?? 0) - ((pageTabsBox?.x ?? 0) + (pageTabsBox?.width ?? 0)))).toBeLessThanOrEqual(1)
  expect(Math.abs((mobileScrollBox?.y ?? 0) - (firstCardBox?.y ?? 0))).toBeLessThanOrEqual(0.5)
  expect(await mobileScroll.evaluate(element => getComputedStyle(element).overflowY)).toBe('auto')
  expect(await mobileScroll.evaluate(element => getComputedStyle(element).overflowX)).toBe('hidden')
  expect(await quickList.evaluate(element => getComputedStyle(element).overflowX)).toBe('hidden')
  expect(await page.getByTestId('docs-tools-page').evaluate(element => getComputedStyle(element).overflowY)).toBe('hidden')
  expect(await mobileScroll.evaluate(element => element.scrollHeight - element.clientHeight)).toBeGreaterThan(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
})

test('aligns the mobile request history card with the main tabs boundary', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('hexlm_api_tools_history', JSON.stringify([{
      id: 1,
      method: 'GET',
      name: '获取商城公告客服图片',
      path: '/api/shop/announcement/asset/e2e-app/qr.png',
      status: 'success',
      statusCode: 200,
      time: 48,
      timestamp: '09:05:45',
      transport: 'toolApi',
    }]))
  })
  await page.setViewportSize({ width: 659, height: 900 })
  await page.goto('/docs/tools')

  const tabs = page.locator('[data-page-tabs-list]')
  const requestCard = page.getByTestId('docs-tools-content').locator('.app-content-panel').first()
  const historyCard = page.getByTestId('docs-history-card')
  await expect(tabs).toBeVisible()
  await expect(requestCard).toBeVisible()
  await expect(historyCard).toBeVisible()

  await expect.poll(async () => {
    const [tabsBox, requestBox, historyBox] = await Promise.all([
      tabs.boundingBox(),
      requestCard.boundingBox(),
      historyCard.boundingBox(),
    ])

    expect(tabsBox).not.toBeNull()
    expect(requestBox).not.toBeNull()
    expect(historyBox).not.toBeNull()
    const tabsRight = (tabsBox?.x ?? 0) + (tabsBox?.width ?? 0)
    const requestRight = (requestBox?.x ?? 0) + (requestBox?.width ?? 0)
    const historyRight = (historyBox?.x ?? 0) + (historyBox?.width ?? 0)
    return Math.max(Math.abs(tabsRight - requestRight), Math.abs(tabsRight - historyRight))
  }).toBeLessThanOrEqual(1)
})

test('aligns API debugging request cards with their scroll pane boundary when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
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

test('aligns request history content with the right scrollbar boundary', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.addInitScript(() => {
    const history = Array.from({ length: 20 }, (_, index) => ({
      id: index + 1,
      method: 'GET',
      name: '获取商城公告客服图片',
      path: `/api/shop/announcement/asset/e2e-app/${index + 1}.png`,
      status: 'success',
      statusCode: 200,
      time: index + 10,
      timestamp: '10:00:00',
      transport: 'toolApi',
    }))
    localStorage.setItem('hexlm_api_tools_history', JSON.stringify(history))
  })
  await page.setViewportSize({ width: 1566, height: 708 })
  await page.goto('/docs/tools')

  const scrollPane = page.getByTestId('docs-history-list')
  const content = page.getByTestId('docs-history-list-content')
  await expect(scrollPane).toBeVisible()
  await expect(content).toBeVisible()

  await scrollPane.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => scrollPane.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(async () => {
    const [paneBox, contentBox, paddingRight] = await Promise.all([
      scrollPane.boundingBox(),
      content.boundingBox(),
      scrollPane.evaluate(element => Number.parseFloat(getComputedStyle(element).paddingRight)),
    ])

    expect(paneBox).not.toBeNull()
    expect(contentBox).not.toBeNull()
    const expectedContentRight = (paneBox?.x ?? 0) + (paneBox?.width ?? 0) - paddingRight
    const contentRight = (contentBox?.x ?? 0) + (contentBox?.width ?? 0)
    return Math.abs(expectedContentRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
  expect(await scrollPane.evaluate(element => getComputedStyle(element).overflowX)).toBe('hidden')
  expect(await scrollPane.evaluate(element => element.scrollHeight - element.clientHeight)).toBeGreaterThan(0)
})

test('aligns the request history card with the desktop toolbar boundary', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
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
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1566, height: 708 })
  await page.goto('/docs/tools')

  const scopeSwitch = page.locator('#page-header-actions').getByTestId('docs-tools-scope-tabs')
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
