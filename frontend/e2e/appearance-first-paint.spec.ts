/******************************************************************************
 *  File: frontend/e2e/appearance-first-paint.spec.ts
 *  Description: Frontend module for appearance-first-paint spec, with helpers and types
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

const delayedWallpaperUrl = 'http://127.0.0.1:5180/e2e-delayed-wallpaper.svg'

test('keeps the configured wallpaper on the document canvas while it is still loading', async ({ page }) => {
  let imageRequestSeen!: () => void
  let releaseImage!: () => void
  const imageRequest = new Promise<void>(resolve => {
    imageRequestSeen = resolve
  })
  const imageRelease = new Promise<void>(resolve => {
    releaseImage = resolve
  })

  await page.addInitScript(url => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({
      background: { kind: 'url', url },
    }))
  }, delayedWallpaperUrl)
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', route => route.fulfill({ json: {} }))
  await page.route('**/e2e-delayed-wallpaper.svg', async route => {
    imageRequestSeen()
    await imageRelease
    await route.fulfill({
      contentType: 'image/svg+xml',
      body: '<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><rect width="32" height="32" fill="#ef4444"/></svg>',
    })
  })

  await page.goto('/dashboard/overview', { waitUntil: 'domcontentloaded' })
  await imageRequest

  await expect(page.locator('html')).toHaveAttribute('data-appearance-background', 'pending')
  const documentBackground = await page.evaluate(() => ({
    html: getComputedStyle(document.documentElement).backgroundImage,
    body: getComputedStyle(document.body).backgroundImage,
  }))
  expect(documentBackground.html).toContain('e2e-delayed-wallpaper.svg')
  expect(documentBackground.body).toContain('e2e-delayed-wallpaper.svg')

  releaseImage()
  await expect(page.locator('html')).toHaveAttribute('data-appearance-background', 'ready')
})

test('restores the selected visual style before Vue mounts', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: 'simple' }))
  })
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/install/status') {
      return route.fulfill({ json: { installed: true } })
    }
    return route.fulfill({ json: {} })
  })

  await page.goto('/dashboard/overview', { waitUntil: 'domcontentloaded' })

  await expect(page.locator('html')).toHaveAttribute('data-appearance-style', 'simple')
})
