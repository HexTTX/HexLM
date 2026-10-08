/******************************************************************************
 *  File: frontend/e2e/helpers/visual-fixtures.ts
 *  Description: Frontend module for visual-fixtures, exporting AppearanceStyle, VisualViewport, VISUAL_VIEWPORTS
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

import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession, mockBackendPing } from './auth'
import { cardBatchFixture, trialAllowanceFixture } from './card-batch-fixtures'
import { endUserFixture } from './end-user-fixtures'

export type AppearanceStyle = 'simple' | 'dynamic'
export type VisualViewport = 'desktop' | 'mobile'

export const VISUAL_VIEWPORTS: Record<VisualViewport, { width: number; height: number }> = {
  desktop: { width: 1440, height: 900 },
  mobile: { width: 390, height: 844 },
}

const visualUsers = [
  endUserFixture({
    id: 'visual-user',
    app_id: 'visual-app',
    user_name: 'Visual User',
    email_masked: 'v***@example.com',
    created_at: '2026-07-23T00:00:00Z',
    last_seen_at: '2026-07-23T12:00:00Z',
    entitlement: { expires_at: '2026-08-23T00:00:00Z', coin_balance: 20 },
  }),
]

const visualCards = [
  cardBatchFixture({
    id: 'visual-batch',
    app_id: 'visual-app',
    order_no: 'ORD-VISUAL-0001',
    source: 'trial_issue',
    kind: 'trial',
    grant: { kind: 'time', tier: 'Days', minutes: 1440, permanent: false, coins: 0 },
    handler_kind: 'operator',
    handler_name: 'Visual Admin',
    remark: 'Visual fixture',
    counts: { total: 3, unused: 2, redeemed: 1 },
    expires_at: '2026-07-30T00:00:00Z',
    created_at: '2026-07-23T00:00:00Z',
  }),
]

const visualApps = [
  {
    app_id: 'visual-app',
    name: 'Visual App',
    description: 'Cross-engine visual fixture',
    version: '1.0.0',
    status: 'active',
    created_at: '2026-07-23T00:00:00Z',
  },
]

const visualTrendPoints = [
  { time: '2026-07-23T00:00:00Z', requests: 12, users: 5, ips: 4 },
  { time: '2026-07-23T06:00:00Z', requests: 24, users: 8, ips: 7 },
  { time: '2026-07-23T12:00:00Z', requests: 18, users: 7, ips: 6 },
  { time: '2026-07-23T18:00:00Z', requests: 32, users: 12, ips: 10 },
]

const visualGeoMap = {
  type: 'FeatureCollection',
  features: [],
}

export type BrowserFailureCollector = {
  consoleErrors: string[]
  pageErrors: string[]
  failedScripts: string[]
  requestFailures: string[]
}

// WebKit can compile a first-use lazy route after the page has reached DOMContentLoaded.
export const VISUAL_ASSERTION_TIMEOUT = 30_000

export type VisualScreenshotOptions = {
  animations: 'disabled' | 'allow'
  caret: 'hide' | 'initial'
  scale: 'css' | 'device'
  timeout?: number
}

function isBenignRequestFailure(errorText: string): boolean {
  return errorText.includes('ERR_ABORTED') || errorText.includes('Load request cancelled')
}

/** Keep public-page auth restoration and captcha requests deterministic. */
async function mockPublicAuthRequests(page: Page): Promise<void> {
  await page.route('**/auth/refresh', route => route.fulfill({
    json: {},
  }))
  await page.route('**/auth/me', route => route.fulfill({
    json: {},
  }))
  await page.route('**/auth/captcha-config', route => route.fulfill({
    json: { enabled: false, complexity: 'low' },
  }))
  await mockBackendPing(page)
}

/** Make random floating login shapes stable across engines and reruns. */
async function makeVisualSeedDeterministic(page: Page): Promise<void> {
  await page.addInitScript(() => {
    let seed = 0x13579bdf
    Math.random = () => {
      seed = (seed * 1664525 + 1013904223) >>> 0
      return seed / 0x100000000
    }
  })
}

function responseForPath(path: string): unknown {
  if (path === '/api/install/status') {
    return { installed: true, database_type: 'sqlite', sqlite_path: 'data/hexlm.db' }
  }
  if (path === '/api/v1/apps' || path === '/api/v1/agent/apps') {
    return visualApps
  }
  if (path === '/api/v1/apps/visual-app') {
    return {
      ...visualApps[0],
      login_mode: 'card',
      agent_enabled: true,
      cloud_enabled: true,
      market_enabled: true,
      promotion_enabled: true,
    }
  }
  if (path === '/api/v1/license/users') {
    return { items: visualUsers, total: visualUsers.length }
  }
  if (path === '/api/v1/license/cards') {
    return { items: visualCards, total: visualCards.length }
  }
  if (path === '/api/v1/license/cards/allowance') {
    return trialAllowanceFixture
  }
  if (path === '/api/v1/dashboard/trends') {
    return { points: visualTrendPoints }
  }
  if (path === '/api/v1/dashboard/region-distribution') {
    return {
      regions: [
        { name: '北京', count: 18, percent: 60 },
        { name: '上海', count: 8, percent: 27 },
        { name: '广东', count: 4, percent: 13 },
      ],
      total: 30,
    }
  }
  if (path === '/api/v1/dashboard/user-stats') {
    return { total_users: 30, active_users: 24, new_users: 5, online_users: 12 }
  }
  if (path === '/api/v1/dashboard/geo-map') {
    return visualGeoMap
  }
  if (path === '/api/v1/payment/channels') {
    return { items: [] }
  }
  return undefined
}

async function mockVisualApi(page: Page): Promise<void> {
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const response = responseForPath(path)
    if (response === undefined) {
      await route.abort('failed')
      return
    }
    await route.fulfill({ json: response })
  })
}

export async function setupPublicVisualPage(page: Page, style: AppearanceStyle): Promise<void> {
  await makeVisualSeedDeterministic(page)
  await page.addInitScript(({ style: appearanceStyle }) => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: appearanceStyle }))
    localStorage.removeItem('dashboard_checked_apps')
    localStorage.removeItem('dashboard_selected_period')
  }, { style })
  await mockPublicAuthRequests(page)
  await mockVisualApi(page)
}

export async function setupAdminVisualPage(page: Page, style: AppearanceStyle): Promise<void> {
  await makeVisualSeedDeterministic(page)
  await page.addInitScript(({ style: appearanceStyle }) => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: appearanceStyle }))
    localStorage.removeItem('dashboard_checked_apps')
    localStorage.removeItem('dashboard_selected_period')
  }, { style })
  await mockAuthenticatedAdminSession(page)
  await page.route('**/auth/captcha-config', route => route.fulfill({
    json: { enabled: false, complexity: 'low' },
  }))
  await mockVisualApi(page)
}

export function collectBrowserFailures(page: Page): BrowserFailureCollector {
  const failures: BrowserFailureCollector = {
    consoleErrors: [],
    pageErrors: [],
    failedScripts: [],
    requestFailures: [],
  }

  page.on('console', message => {
    if (message.type() === 'error') failures.consoleErrors.push(message.text())
  })
  page.on('pageerror', error => failures.pageErrors.push(error.message))
  page.on('response', response => {
    if (response.request().resourceType() === 'script' && response.status() >= 400) {
      failures.failedScripts.push(`${response.status()} ${response.url()}`)
    }
  })
  page.on('requestfailed', request => {
    const errorText = request.failure()?.errorText ?? 'unknown'
    if (!isBenignRequestFailure(errorText)) {
      failures.requestFailures.push(`${request.url()} ${errorText}`)
    }
  })

  return failures
}

export function expectNoBrowserFailures(failures: BrowserFailureCollector): void {
  expect(failures.consoleErrors).toEqual([])
  expect(failures.pageErrors).toEqual([])
  expect(failures.failedScripts).toEqual([])
  expect(failures.requestFailures).toEqual([])
}

export async function waitForVisualReady(page: Page): Promise<void> {
  await page.waitForLoadState('domcontentloaded')
  await page.evaluate(async () => {
    await document.fonts?.ready
  })
  await page.waitForTimeout(120)
}

export async function captureVisualScreenshot(
  page: Page,
  locator: Locator,
  name: string,
  options: VisualScreenshotOptions,
): Promise<void> {
  const freezeStyle = await page.addStyleTag({
    content: `
      *, *::before, *::after {
        animation: none !important;
        transition: none !important;
        caret-color: transparent !important;
      }
    `,
  })

  try {
    await locator.screenshot({
      path: test.info().outputPath('visual', name),
      animations: options.animations,
      caret: options.caret,
      scale: options.scale,
      timeout: options.timeout,
    })
  } finally {
    await freezeStyle.evaluate(element => element.remove()).catch(() => undefined)
  }
}

export async function expectNoHorizontalOverflow(page: Page): Promise<void> {
  const geometry = await page.evaluate(() => ({
    clientWidth: document.documentElement.clientWidth,
    scrollWidth: document.documentElement.scrollWidth,
  }))
  expect(geometry.scrollWidth).toBeLessThanOrEqual(geometry.clientWidth + 1)
}

export async function expectSingleRouteLayer(page: Page): Promise<void> {
  await expect(page.getByTestId('admin-route-layer')).toHaveCount(1, { timeout: VISUAL_ASSERTION_TIMEOUT })
}

export async function expectPrimaryActionVisible(page: Page, action: string): Promise<void> {
  const locator = page.locator(action).first()
  await expect(locator).toBeVisible({ timeout: VISUAL_ASSERTION_TIMEOUT })
  const box = await locator.boundingBox()
  expect(box).not.toBeNull()
  if (!box) return
  const viewport = page.viewportSize()
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.y).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual((viewport?.width ?? 0) + 1)
}
