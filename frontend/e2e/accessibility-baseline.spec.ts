/******************************************************************************
 *  File: frontend/e2e/accessibility-baseline.spec.ts
 *  Description: Frontend module for accessibility-baseline spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-26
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

function contrastRatio(foreground: number[], background: number[]) {
  const luminance = (channels: number[]) => {
    const [red, green, blue] = channels.map(channel => {
      const value = channel / 255
      return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
    })
    return 0.2126 * red + 0.7152 * green + 0.0722 * blue
  }

  const [lighter, darker] = [luminance(foreground), luminance(background)].sort((left, right) => right - left)
  return (lighter + 0.05) / (darker + 0.05)
}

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
    if (path === '/api/v1/logs/operation') {
      await route.fulfill({
        json: {
          items: [{
            log_id: 'accessibility-log-1',
            operator_username: 'Accessibility Admin',
            operator_role: 'admin',
            module: 'account',
            action: 'reset_password',
            detail: 'Accessibility baseline verification',
            ip: '127.0.0.1',
            location: '广西玉林',
            carrier: '中国电信',
            success: true,
            created_at: '2026-07-26T10:00:00Z',
          }],
          total: 1,
        },
      })
      return
    }
    await route.fulfill({ json: {} })
  })
})

test('keeps operation log headers and carrier text accessible in both themes', async ({ page }) => {
  const consoleErrors: string[] = []
  page.on('console', message => {
    if (message.type() === 'error') consoleErrors.push(message.text())
  })

  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/audit/logs')

  const dataTable = page.locator('[data-testid="operation-log-table-body-scroll"] table')
  await expect(dataTable.getByText('操作日志', { exact: true })).toBeAttached()
  await expect(dataTable.locator('thead th')).toHaveCount(8)
  await expect(dataTable.locator('thead th').first()).toHaveAttribute('scope', 'col')

  const locationText = page.getByTestId('ip-location-text')
  await expect(locationText).toBeVisible()
  for (const prefersDark of [false, true]) {
    const isDark = await page.evaluate(() => document.documentElement.classList.contains('dark'))
    if (isDark !== prefersDark) await page.getByRole('button', { name: '切换主题' }).click()

    const ratio = await locationText.evaluate(element => {
      const rgb = (value: string) => value.match(/[\d.]+/g)?.slice(0, 3).map(Number) || []
      return { foreground: rgb(getComputedStyle(element).color), background: rgb(getComputedStyle(element).backgroundColor) }
    })
    expect(contrastRatio(ratio.foreground, ratio.background)).toBeGreaterThanOrEqual(4.5)
  }
  expect(consoleErrors).toEqual([])
})
