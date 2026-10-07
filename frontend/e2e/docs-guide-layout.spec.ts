/******************************************************************************
 *  File: frontend/e2e/docs-guide-layout.spec.ts
 *  Description: Frontend module for docs-guide-layout spec, with helpers and types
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

    if (path === '/api/v1/docs/guide') {
      await route.fulfill({
        json: {
          steps: [{ id: 1, title: '创建应用', desc: '复制应用标识', icon: 'app' }],
          code_examples: [{ id: 'go', language: 'Go', title: 'Go 接入示例', code: 'client.Verify(token)' }],
          faqs: [{ question: '如何处理验签失败？', answer: '检查签名配置。' }],
        },
      })
      return
    }

    await route.fulfill({ json: {} })
  })
})

test('aligns the guide card with the full-width mobile refresh action', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/docs/guide')

  await expect(page.getByText('接入步骤', { exact: true })).toBeVisible()
  const refreshButton = page.locator('#page-header-actions button')
  const stepsCard = page.locator('.app-content-panel').first()
  await expect(refreshButton).toBeVisible()
  await expect(stepsCard).toBeVisible()

  const [refreshBox, cardBox] = await Promise.all([
    refreshButton.boundingBox(),
    stepsCard.boundingBox(),
  ])

  expect(refreshBox).not.toBeNull()
  expect(cardBox).not.toBeNull()
  const refreshRight = (refreshBox?.x ?? 0) + (refreshBox?.width ?? 0)
  const cardRight = (cardBox?.x ?? 0) + (cardBox?.width ?? 0)
  expect(Math.abs(refreshRight - cardRight)).toBeLessThanOrEqual(0.5)
})

test('aligns the guide card when the desktop scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')

  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/docs/guide')

  await expect(page.getByText('接入步骤', { exact: true })).toBeVisible()
  const guidePage = page.getByTestId('docs-guide-page')
  await guidePage.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  const content = page.getByTestId('docs-guide-content')
  await expect.poll(() => guidePage.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  const scrollbarWidth = await guidePage.evaluate(element => element.offsetWidth - element.clientWidth)
  await expect(content).toHaveAttribute('style', new RegExp(`margin-right: -${scrollbarWidth}px`))

  const refreshButton = page.locator('#page-header-actions button')
  const stepsCard = page.locator('.app-content-panel').first()
  const [refreshBox, cardBox] = await Promise.all([
    refreshButton.boundingBox(),
    stepsCard.boundingBox(),
  ])

  expect(refreshBox).not.toBeNull()
  expect(cardBox).not.toBeNull()
  const refreshRight = (refreshBox?.x ?? 0) + (refreshBox?.width ?? 0)
  const cardRight = (cardBox?.x ?? 0) + (cardBox?.width ?? 0)
  expect(Math.abs(refreshRight - cardRight)).toBeLessThanOrEqual(0.5)
})
