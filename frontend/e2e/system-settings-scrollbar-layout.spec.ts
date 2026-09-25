/******************************************************************************
 *  File: frontend/e2e/system-settings-scrollbar-layout.spec.ts
 *  Description: Frontend module for system-settings-scrollbar-layout spec, with helpers and types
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

import { expect, test, type Page } from '@playwright/test'
import { mockScrollbarContentAlignmentApi } from './helpers/scrollbar-content-alignment'

const securityFixture = {
  jwt: {
    version: 7,
    secret_preview: 'jwt-secret-preview',
    access_token_expire: 3600,
    refresh_token_expire: 604800,
  },
  captcha: {
    enabled: true,
    complexity: 'high',
    lock_enabled: true,
    userip_window_seconds: 300,
    userip_max_fails: 5,
    userip_lock_seconds: 900,
    ip_window_seconds: 300,
    ip_max_fails: 20,
    ip_lock_seconds: 900,
    registration_ip_daily_limit: 0,
  },
}

test.beforeEach(async ({ page }) => {
  await mockScrollbarContentAlignmentApi(page)
  await page.route('**/api/system/accounts**', route => route.fulfill({
    json: {
      total: 1,
      items: [{
        id: 'e2e-admin-account',
        username: 'E2E Admin',
        role: 'super_admin',
        status: 'enabled',
        active_sessions: 1,
        created_at: '2026-07-01T00:00:00Z',
      }],
    },
  }))
  await page.route('**/api/system/webhooks**', route => route.fulfill({ json: { total: 0, items: [] } }))
  await page.route('**/api/system/webhook-deliveries**', route => route.fulfill({ json: { total: 0, items: [] } }))
  await page.route('**/api/system/security', route => route.fulfill({ json: securityFixture }))
})

async function expectSettingsBoundary(page: Page) {
  const scrollPage = page.getByTestId('system-settings-page')
  const content = page.getByTestId('system-settings-content')
  await expect(scrollPage).toBeVisible()
  await expect(content).toBeVisible()

  await expect.poll(async () => {
    const [pageBox, contentBox, paddingRight] = await Promise.all([
      scrollPage.boundingBox(),
      content.boundingBox(),
      scrollPage.evaluate(element => Number.parseFloat(getComputedStyle(element).paddingRight)),
    ])

    expect(pageBox).not.toBeNull()
    expect(contentBox).not.toBeNull()
    const expectedContentRight = (pageBox?.x ?? 0) + (pageBox?.width ?? 0) - paddingRight
    const contentRight = (contentBox?.x ?? 0) + (contentBox?.width ?? 0)
    return Math.abs(expectedContentRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
}

test('aligns the system settings shell with the shared page boundary across tabs when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/system/settings')

  const scrollPage = page.getByTestId('system-settings-page')
  await expect(scrollPage).toBeVisible()
  await scrollPage.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => scrollPage.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)

  for (const tab of ['account', 'security', 'oauth', 'payments', 'sender', 'webhooks'] as const) {
    await page.getByTestId(`system-settings-tab-${tab}`).click()
    await expect(page.getByTestId(`system-settings-tab-${tab}`)).toHaveAttribute('aria-selected', 'true')
    await expectSettingsBoundary(page)
  }
})

test('keeps the vertical settings indicator aligned with the active sidebar tab', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/system/settings')

  const navList = page.getByTestId('system-settings-nav-list')
  const indicator = navList.locator('.hexlm-tabs-indicator')
  await expect(navList).toHaveAttribute('aria-orientation', 'vertical')
  await expect(indicator).toBeVisible()
  await expect.poll(() => navList.evaluate(element => {
    const indicator = element.querySelector<HTMLElement>('.hexlm-tabs-indicator')
    const active = element.querySelector<HTMLElement>('[role="tab"][data-state="active"]')
    if (!indicator || !active) return Number.POSITIVE_INFINITY

    const indicatorBox = indicator.getBoundingClientRect()
    const activeBox = active.getBoundingClientRect()
    return Math.max(
      Math.abs(indicatorBox.left - activeBox.left),
      Math.abs(indicatorBox.top - activeBox.top),
      Math.abs(indicatorBox.width - activeBox.width),
      Math.abs(indicatorBox.height - activeBox.height),
    )
  })).toBeLessThanOrEqual(1)

  for (const tab of ['account', 'security', 'oauth', 'payments', 'sender', 'webhooks'] as const) {
    const trigger = page.getByTestId(`system-settings-tab-${tab}`)
    await trigger.click()
    await expect(trigger).toHaveAttribute('aria-selected', 'true')
    await expect.poll(() => navList.evaluate(element => {
      const indicator = element.querySelector<HTMLElement>('.hexlm-tabs-indicator')
      const active = element.querySelector<HTMLElement>('[role="tab"][data-state="active"]')
      if (!indicator || !active) return Number.POSITIVE_INFINITY

      const indicatorBox = indicator.getBoundingClientRect()
      const activeBox = active.getBoundingClientRect()
      return Math.max(
        Math.abs(indicatorBox.left - activeBox.left),
        Math.abs(indicatorBox.top - activeBox.top),
        Math.abs(indicatorBox.width - activeBox.width),
        Math.abs(indicatorBox.height - activeBox.height),
      )
    })).toBeLessThanOrEqual(1)
  }
})

test('keeps a stacked shell with horizontal settings tabs at compact desktop portrait width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 990, height: 1560 })
  await page.goto('/system/settings')

  const content = page.getByTestId('system-settings-scroll-content')
  const nav = page.getByTestId('system-settings-nav')
  const navList = page.getByTestId('system-settings-nav-list')

  await expect(content).toBeVisible()
  await expect(nav).toBeVisible()
  await expect(navList).toHaveAttribute('aria-orientation', 'horizontal')
  await expect.poll(() => content.evaluate(element => getComputedStyle(element).flexDirection)).toBe('column')
  await expect.poll(() => navList.evaluate(element => getComputedStyle(element).display)).toBe('grid')
  const expectHorizontalIndicatorAlignment = async () => {
    await expect.poll(() => navList.evaluate(element => {
      const indicator = element.querySelector<HTMLElement>('.hexlm-tabs-indicator')
      const active = element.querySelector<HTMLElement>('[role="tab"][data-state="active"]')
      if (!indicator || !active) return Number.POSITIVE_INFINITY

      const indicatorBox = indicator.getBoundingClientRect()
      const activeBox = active.getBoundingClientRect()
      return Math.max(
        Math.abs(indicatorBox.left - activeBox.left),
        Math.abs(indicatorBox.top - activeBox.top),
        Math.abs(indicatorBox.width - activeBox.width),
        Math.abs(indicatorBox.height - activeBox.height),
      )
    })).toBeLessThanOrEqual(1)
  }

  for (const tab of ['account', 'security', 'oauth', 'payments', 'sender', 'webhooks'] as const) {
    const trigger = page.getByTestId(`system-settings-tab-${tab}`)
    await trigger.click()
    await expect(trigger).toHaveAttribute('aria-selected', 'true')
    await expectHorizontalIndicatorAlignment()
  }
})

test('keeps the settings shell mounted while switching its query-backed tabs', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/system/settings')
  await expect(page.getByTestId('system-settings-page')).toBeVisible()

  await page.evaluate(() => {
    const state = window as Window & { __settingsRouteLayerStates?: boolean[] }
    state.__settingsRouteLayerStates = []

    const sample = () => {
      state.__settingsRouteLayerStates?.push(Boolean(document.querySelector('[data-testid="admin-route-layer"]')))
      if ((state.__settingsRouteLayerStates?.length ?? 0) < 30) {
        window.requestAnimationFrame(sample)
      }
    }

    window.requestAnimationFrame(sample)
  })

  await page.getByTestId('system-settings-tab-webhooks').click()
  await expect.poll(() => page.evaluate(() => {
    const state = window as Window & { __settingsRouteLayerStates?: boolean[] }
    return state.__settingsRouteLayerStates?.length ?? 0
  })).toBeGreaterThanOrEqual(30)

  const routeLayerStates = await page.evaluate(() => {
    const state = window as Window & { __settingsRouteLayerStates?: boolean[] }
    return state.__settingsRouteLayerStates ?? []
  })

  expect(routeLayerStates).not.toContain(false)
})
