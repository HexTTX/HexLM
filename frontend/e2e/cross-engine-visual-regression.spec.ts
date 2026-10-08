/******************************************************************************
 *  File: frontend/e2e/cross-engine-visual-regression.spec.ts
 *  Description: Frontend module for cross-engine-visual-regression spec, with helpers and types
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
import {
  expectNoBrowserFailures,
  expectNoHorizontalOverflow,
  expectPrimaryActionVisible,
  expectSingleRouteLayer,
  captureVisualScreenshot,
  collectBrowserFailures,
  setupAdminVisualPage,
  setupPublicVisualPage,
  VISUAL_VIEWPORTS,
  waitForVisualReady,
  VISUAL_ASSERTION_TIMEOUT,
  type AppearanceStyle,
  type VisualViewport,
} from './helpers/visual-fixtures'

const styles: AppearanceStyle[] = ['simple', 'dynamic']
const viewportNames: VisualViewport[] = ['desktop', 'mobile']

const themedPublicRoutes = [
  { path: '/login', name: 'login', primaryAction: 'form[aria-label="管理员登录"] button[type="submit"]' },
] as const

const screenshotOptions = {
  animations: 'disabled' as const,
  caret: 'hide' as const,
  scale: 'css' as const,
  timeout: 15_000,
}

test.setTimeout(120_000)

test.describe('public entry appearance', () => {
  for (const style of styles) {
    for (const route of themedPublicRoutes) {
      test(`${route.name} keeps ${style} appearance at both viewport floors`, async ({ page }) => {
        const failures = collectBrowserFailures(page)
        await setupPublicVisualPage(page, style)

        for (const viewportName of viewportNames) {
          await page.setViewportSize(VISUAL_VIEWPORTS[viewportName])
          await page.goto(route.path, { waitUntil: 'domcontentloaded' })
          await waitForVisualReady(page)

          const shell = page.locator('.public-entry-viewport').first()
          await expect(shell).toBeVisible({ timeout: VISUAL_ASSERTION_TIMEOUT })
          await expect(page.locator('[data-testid$="-brand-icon"]').first()).toBeVisible({ timeout: VISUAL_ASSERTION_TIMEOUT })
          // Narrow layouts show the short copyright line, the desktop footer the full sentence.
          await expect(page.getByText(/^© 2025 HexLM/).filter({ visible: true }).first()).toBeVisible({ timeout: VISUAL_ASSERTION_TIMEOUT })
          await expectNoHorizontalOverflow(page)
          await expectPrimaryActionVisible(page, route.primaryAction)

          await expect(page.locator('html')).toHaveAttribute('data-appearance-style', style, { timeout: VISUAL_ASSERTION_TIMEOUT })

          await captureVisualScreenshot(
            page,
            shell,
            `public-${route.name}-${style}-${viewportName}.png`,
            screenshotOptions,
          )
        }

        expectNoBrowserFailures(failures)
      })
    }
  }
})

test('install keeps the default HexLM palette regardless of the selected admin palette', async ({ page }) => {
  const failures = collectBrowserFailures(page)
  await setupPublicVisualPage(page, 'dynamic')
  await page.addInitScript(() => {
    localStorage.setItem('hexlm-theme-palette:admin', 'ember')
  })

  for (const viewportName of viewportNames) {
    await page.setViewportSize(VISUAL_VIEWPORTS[viewportName])
    await page.goto('/install?preview=1', { waitUntil: 'domcontentloaded' })
    await waitForVisualReady(page)

    const shell = page.locator('.public-entry-viewport').first()
    await expect(shell).toBeVisible({ timeout: VISUAL_ASSERTION_TIMEOUT })
    await expect(page.locator('[data-testid$="-brand-icon"]').first()).toBeVisible({ timeout: VISUAL_ASSERTION_TIMEOUT })
    await expect(page.getByText('© 2025 HexLM', { exact: true }).first()).toBeVisible({ timeout: VISUAL_ASSERTION_TIMEOUT })
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'default', { timeout: VISUAL_ASSERTION_TIMEOUT })
    await expectNoHorizontalOverflow(page)
    await expectPrimaryActionVisible(page, '[data-testid="install-submit-button"]')
    await captureVisualScreenshot(
      page,
      shell,
      `public-install-default-${viewportName}.png`,
      screenshotOptions,
    )
  }

  expectNoBrowserFailures(failures)
})

for (const style of styles) {
  test(`license users and cards remain stable through desktop and mobile route switching (${style})`, async ({ page }) => {
    const failures = collectBrowserFailures(page)
    await setupAdminVisualPage(page, style)

    await page.setViewportSize(VISUAL_VIEWPORTS.desktop)
    await page.goto('/license/users', { waitUntil: 'domcontentloaded' })
    await waitForVisualReady(page)
    await expect(page.getByTestId('end-user-page')).toBeVisible({ timeout: 15_000 })
    await expect(page.getByTestId('end-user-row')).toBeVisible({ timeout: 15_000 })
    await expectSingleRouteLayer(page)
    await expectNoHorizontalOverflow(page)
    await expectPrimaryActionVisible(page, '#page-header-actions button:visible')
    await captureVisualScreenshot(
      page,
      page.getByTestId('admin-route-stage'),
      `license-users-${style}-desktop.png`,
      screenshotOptions,
    )

    await page.getByRole('tab', { name: '卡密管理' }).click()
    await expect(page.getByTestId('card-batch-page')).toBeVisible({ timeout: 15_000 })
    await expect(page.getByTestId('card-batch-row')).toBeVisible({ timeout: 15_000 })
    await expectSingleRouteLayer(page)
    await expectNoHorizontalOverflow(page)
    await expectPrimaryActionVisible(page, '#page-header-actions button:visible')
    await captureVisualScreenshot(
      page,
      page.getByTestId('admin-route-stage'),
      `license-cards-${style}-desktop.png`,
      screenshotOptions,
    )

    await page.setViewportSize(VISUAL_VIEWPORTS.mobile)
    await page.goto('/license/users', { waitUntil: 'domcontentloaded' })
    await waitForVisualReady(page)
    await expect(page.getByTestId('end-user-page')).toBeVisible({ timeout: 15_000 })
    await expect(page.getByTestId('end-user-row')).toBeVisible({ timeout: 15_000 })
    await expectSingleRouteLayer(page)
    await expectNoHorizontalOverflow(page)
    await expectPrimaryActionVisible(page, '[data-testid="end-user-actions-cell"] button:visible')
    await captureVisualScreenshot(
      page,
      page.getByTestId('admin-route-stage'),
      `license-users-${style}-mobile.png`,
      screenshotOptions,
    )

    await page.getByRole('tab', { name: '卡密管理' }).click()
    await expect(page.getByTestId('card-batch-page')).toBeVisible({ timeout: 15_000 })
    await expect(page.getByTestId('card-batch-row')).toBeVisible({ timeout: 15_000 })
    await expectSingleRouteLayer(page)
    await expectNoHorizontalOverflow(page)
    await expectPrimaryActionVisible(page, '[data-testid="card-batch-actions-cell"] button:visible')
    await captureVisualScreenshot(
      page,
      page.getByTestId('admin-route-stage'),
      `license-cards-${style}-mobile.png`,
      screenshotOptions,
    )

    expectNoBrowserFailures(failures)
  })
}

test('reduced motion keeps the card route visible without overlapping layers', async ({ page }) => {
  const failures = collectBrowserFailures(page)
  await setupAdminVisualPage(page, 'dynamic')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.setViewportSize(VISUAL_VIEWPORTS.desktop)
  await page.goto('/license/users', { waitUntil: 'domcontentloaded' })
  await waitForVisualReady(page)
  const reducedMotionStyles = await page.evaluate(() => {
    const fade = document.createElement('div')
    fade.className = 'page-fade-enter-active'
    const fadeChild = document.createElement('div')
    fade.append(fadeChild)
    const slide = document.createElement('div')
    slide.className = 'page-slide-left-enter-active'
    document.body.append(fade, slide)
    const result = {
      mediaMatches: window.matchMedia('(prefers-reduced-motion: reduce)').matches,
      fadeDuration: getComputedStyle(fadeChild).transitionDuration,
      slideDuration: getComputedStyle(slide).transitionDuration,
    }
    fade.remove()
    slide.remove()
    return result
  })
  expect(reducedMotionStyles.mediaMatches).toBe(true)
  expect(reducedMotionStyles.fadeDuration).toBe('0s')
  expect(reducedMotionStyles.slideDuration).toBe('0s')
  await page.getByRole('tab', { name: '卡密管理' }).click()
  await expect(page.getByTestId('card-batch-page')).toBeVisible({ timeout: 15_000 })
  await expectSingleRouteLayer(page)
  await expectNoHorizontalOverflow(page)
  await expectPrimaryActionVisible(page, '#page-header-actions button:visible')
  await captureVisualScreenshot(
    page,
    page.getByTestId('admin-route-stage'),
    'license-cards-reduced-motion-desktop.png',
    screenshotOptions,
  )
  expectNoBrowserFailures(failures)
})

for (const viewportName of viewportNames) {
  test(`dashboard chart and shell remain usable at ${viewportName}`, async ({ page }) => {
    const failures = collectBrowserFailures(page)
    await setupAdminVisualPage(page, 'dynamic')
    await page.setViewportSize(VISUAL_VIEWPORTS[viewportName])
    await page.goto('/dashboard/overview', { waitUntil: 'domcontentloaded' })
    await waitForVisualReady(page)

    await expect(page.getByTestId('dashboard-overview-page')).toBeVisible({ timeout: 15_000 })
    await expect(page.getByTestId('dashboard-region-card')).toBeVisible({ timeout: 15_000 })
    await expect(page.getByTestId('dashboard-chart-grid')).toBeVisible({ timeout: 15_000 })
    await expect.poll(
      () => page.getByTestId('dashboard-chart-grid').locator('canvas').count(),
      { timeout: VISUAL_ASSERTION_TIMEOUT },
    ).toBeGreaterThan(0)
    const chartCanvas = page.getByTestId('dashboard-chart-grid').locator('canvas').first()
    await chartCanvas.scrollIntoViewIfNeeded()
    await expect(chartCanvas).toBeVisible({ timeout: VISUAL_ASSERTION_TIMEOUT })
    const chartGeometry = await chartCanvas.evaluate(element => {
      const rect = element.getBoundingClientRect()
      return {
        width: rect.width,
        height: rect.height,
        intersectsViewport: rect.bottom > 0 && rect.right > 0 && rect.top < window.innerHeight && rect.left < window.innerWidth,
        pixelSample: (() => {
          const canvas = element as HTMLCanvasElement
          const context = canvas.getContext('2d')
          if (!context || canvas.width === 0 || canvas.height === 0) return false
          const pixels = context.getImageData(0, 0, canvas.width, canvas.height).data
          return pixels.some((channel, index) => index % 4 === 3 && channel > 0)
        })(),
      }
    })
    expect(chartGeometry.width).toBeGreaterThan(0)
    expect(chartGeometry.height).toBeGreaterThan(0)
    expect(chartGeometry.intersectsViewport).toBe(true)
    expect(chartGeometry.pixelSample).toBe(true)
    await expectSingleRouteLayer(page)
    await expectNoHorizontalOverflow(page)
    await expectPrimaryActionVisible(page, '[data-testid="dashboard-app-list-card"] button:has-text("管理")')
    await captureVisualScreenshot(
      page,
      page.getByTestId('admin-route-stage'),
      `dashboard-${viewportName}.png`,
      screenshotOptions,
    )

    expectNoBrowserFailures(failures)
  })
}
