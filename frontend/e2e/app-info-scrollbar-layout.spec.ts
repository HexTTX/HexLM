/******************************************************************************
 *  File: frontend/e2e/app-info-scrollbar-layout.spec.ts
 *  Description: Frontend module for app-info-scrollbar-layout spec, with helpers and types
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
import { mockScrollbarContentAlignmentApi } from './helpers/scrollbar-content-alignment'

const appInfoFixture = {
  app_id: 'app-scrollbar',
  name: 'Scrollbar App',
  description: 'Scrollbar alignment fixture',
  encryption_mode: 'plain',
  billing_mode: 'time',
  login_mode: 'account,card',
  market_enabled: true,
  market_allow_refund: false,
  promotion_enabled: true,
  cloud_enabled: true,
  agent_enabled: true,
}

test.beforeEach(async ({ page }) => {
  await mockScrollbarContentAlignmentApi(page)
  await page.route('**/api/apps/app-scrollbar', route => route.fulfill({ json: appInfoFixture }))
  await page.route('**/api/apps/app-scrollbar/secrets', route => route.fulfill({ json: {} }))
})

test('aligns application information panels with the shared page boundary when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/apps/info?id=app-scrollbar')

  const scrollPage = page.getByTestId('app-config-scroll')
  const contentPanel = page.getByTestId('app-config-basic-layout')
  await expect(scrollPage).toBeVisible()
  await expect(contentPanel).toBeVisible()

  await scrollPage.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => scrollPage.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(async () => {
    const [pageBox, contentBox, paddingRight] = await Promise.all([
      scrollPage.boundingBox(),
      contentPanel.boundingBox(),
      scrollPage.evaluate(element => Number.parseFloat(getComputedStyle(element).paddingRight)),
    ])

    expect(pageBox).not.toBeNull()
    expect(contentBox).not.toBeNull()
    const expectedContentRight = (pageBox?.x ?? 0) + (pageBox?.width ?? 0) - paddingRight
    const contentRight = (contentBox?.x ?? 0) + (contentBox?.width ?? 0)
    return Math.abs(expectedContentRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
})
