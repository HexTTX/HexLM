/******************************************************************************
 *  File: frontend/e2e/system-changelog-layout.spec.ts
 *  Description: Frontend module for system-changelog-layout spec, with helpers and types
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

    if (path.endsWith('/system/changelog')) {
      await route.fulfill({
        json: {
          items: [{
            version: '3.6.5',
            date: '2026-08-01',
            tag: 'latest',
            changes: [{ type: 'fix', desc: '修复更新日志布局。' }],
          }],
        },
      })
      return
    }

    await route.fulfill({ json: {} })
  })
})

test('aligns changelog panels with the desktop refresh action when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')

  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/system/changelog')

  const changelogPage = page.getByTestId('system-changelog-page')
  const refreshButton = page.getByTestId('system-changelog-refresh')
  const versionCard = page.getByTestId('changelog-version-card-3.6.5')
  await expect(versionCard).toBeVisible()
  await expect(refreshButton).toBeVisible()

  await changelogPage.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => changelogPage.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)

  const [refreshBox, cardBox] = await Promise.all([
    refreshButton.boundingBox(),
    versionCard.boundingBox(),
  ])

  expect(refreshBox).not.toBeNull()
  expect(cardBox).not.toBeNull()
  const refreshRight = (refreshBox?.x ?? 0) + (refreshBox?.width ?? 0)
  const cardRight = (cardBox?.x ?? 0) + (cardBox?.width ?? 0)
  expect(Math.abs(refreshRight - cardRight)).toBeLessThanOrEqual(0.5)
})
