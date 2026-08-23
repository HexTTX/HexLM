/******************************************************************************
 *  File: frontend/e2e/appearance-font.spec.ts
 *  Description: Frontend module for appearance-font spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-04
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test } from '@playwright/test'

test('uses the selected appearance font through the app shell font utility', async ({ page }) => {
  await page.goto('/')

  const fontFamily = await page.evaluate(() => {
    document.documentElement.style.setProperty(
      '--appearance-font-family',
      '"MiSans-VF", system-ui, sans-serif',
    )

    const shell = document.createElement('div')
    shell.className = 'app-shell font-sans'
    document.body.append(shell)
    const computed = window.getComputedStyle(shell).fontFamily
    shell.remove()
    return computed
  })

  expect(fontFamily).toContain('MiSans-VF')
})
