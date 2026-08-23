/******************************************************************************
 *  File: frontend/e2e/public-viewport.spec.ts
 *  Description: Frontend module for public-viewport spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-06
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test } from '@playwright/test'

const publicPaths = ['/', '/login', '/install?preview=1', '/not-found']

async function mockPublicApis(page: import('@playwright/test').Page) {
  await page.route('**/api/**', route => route.fulfill({ json: { installed: true } }))
}

test.describe('public viewport contract', () => {
  test.use({ viewport: { width: 390, height: 844 } })

  for (const path of publicPaths) {
    test(`${path} fits the mobile viewport without horizontal overflow`, async ({ page }) => {
      await mockPublicApis(page)
      await page.goto(path, { waitUntil: 'domcontentloaded' })

      const shell = page.locator('.public-entry-viewport').first()
      await expect(shell).toBeVisible()
      await expect.poll(() => shell.evaluate(element => getComputedStyle(element).minHeight)).not.toBe('0px')

      const geometry = await page.evaluate(() => {
        const action = document.querySelector<HTMLElement>('button, a[href]')
        const rect = action?.getBoundingClientRect()
        return {
          scrollWidth: document.documentElement.scrollWidth,
          viewportWidth: window.innerWidth,
          actionBottom: rect?.bottom ?? 0,
          documentHeight: document.documentElement.scrollHeight,
        }
      })

      expect(geometry.scrollWidth).toBeLessThanOrEqual(geometry.viewportWidth)
      expect(geometry.actionBottom).toBeLessThanOrEqual(geometry.documentHeight)
    })
  }
})
