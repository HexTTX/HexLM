/******************************************************************************
 *  File: frontend/e2e/mobile-tab-swipe-navigation.spec.ts
 *  Description: Frontend module for mobile-tab-swipe-navigation spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession, mockBackendPing } from './helpers/auth'

async function mockAuthenticatedAgentSession(page: Page) {
  await page.route('**/auth/refresh', route => route.fulfill({
    json: { access_token: 'e2e-agent-token', expires_in: 3600 },
  }))
  await page.route('**/auth/me', route => route.fulfill({
    json: { id: 'e2e-agent', username: 'E2E Agent', role: 'agent' },
  }))
  await mockBackendPing(page)
}

async function mockNavigationApi(page: Page) {
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname

    if (path === '/api/install/status') {
      await route.fulfill({ json: { installed: true } })
      return
    }

    if (path === '/api/v1/apps' || path === '/api/v1/agent/apps') {
      await route.fulfill({
        json: [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      })
      return
    }

    if (path === '/api/v1/apps/e2e-app') {
      await route.fulfill({ json: { login_mode: 'card' } })
      return
    }

    if (path.endsWith('/license/users')) {
      await route.fulfill({ json: { items: [], total: 0 } })
      return
    }

    if (path.endsWith('/cards')) {
      await route.fulfill({ json: { items: [], total: 0 } })
      return
    }

    await route.fulfill({ json: { items: [], total: 0 } })
  })
}

async function dispatchTouchSwipe(target: Locator, startX: number, endX: number) {
  return target.evaluate((element, { startX, endX }) => {
    const dispatch = (type: 'touchstart' | 'touchend', x: number) => {
      const event = new Event(type, { bubbles: true, cancelable: true })
      const touch = { clientX: x, clientY: 100 }
      Object.defineProperties(event, {
        touches: { value: type === 'touchstart' ? [touch] : [] },
        changedTouches: { value: type === 'touchend' ? [touch] : [] },
      })
      element.dispatchEvent(event)
      return event.defaultPrevented
    }

    return [dispatch('touchstart', startX), dispatch('touchend', endX)]
  }, { startX, endX })
}

function collectBrowserErrors(page: Page) {
  const browserErrors: string[] = []
  page.on('console', message => {
    if (message.type() === 'error') browserErrors.push(message.text())
  })
  page.on('pageerror', error => browserErrors.push(error.message))
  return browserErrors
}

test('switches main-admin child tabs by content swipe without hijacking protected mobile interactions', async ({ page }) => {
  const browserErrors = collectBrowserErrors(page)
  await mockAuthenticatedAdminSession(page)
  await mockNavigationApi(page)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/license/users')

  const routeStage = page.getByTestId('admin-route-stage')
  await expect(routeStage).toBeVisible()
  expect(await dispatchTouchSwipe(routeStage, 260, 160)).toEqual([false, false])
  await expect(page).toHaveURL(/\/license\/cards$/)

  await page.goto('/license/users')
  await expect(routeStage).toBeVisible()
  await dispatchTouchSwipe(routeStage, 120, 220)
  await expect(page).toHaveURL(/\/license\/users$/)

  await routeStage.evaluate(stage => {
    const input = document.createElement('input')
    input.dataset.testid = 'mobile-tab-swipe-input'
    stage.append(input)
  })
  await dispatchTouchSwipe(routeStage.getByTestId('mobile-tab-swipe-input'), 260, 160)
  await expect(page).toHaveURL(/\/license\/users$/)

  await routeStage.evaluate(stage => {
    const dialog = document.createElement('dialog')
    const content = document.createElement('p')
    content.dataset.testid = 'mobile-tab-swipe-dialog-content'
    dialog.open = true
    dialog.append(content)
    stage.append(dialog)
  })
  await dispatchTouchSwipe(routeStage.getByTestId('mobile-tab-swipe-dialog-content'), 260, 160)
  await expect(page).toHaveURL(/\/license\/users$/)

  await routeStage.evaluate(stage => {
    const scroller = document.createElement('div')
    const content = document.createElement('span')
    scroller.dataset.testid = 'mobile-tab-swipe-scroller'
    scroller.style.overflowX = 'auto'
    Object.defineProperties(scroller, {
      clientWidth: { value: 120 },
      scrollWidth: { value: 240 },
    })
    scroller.append(content)
    stage.append(scroller)
  })
  await dispatchTouchSwipe(routeStage.getByTestId('mobile-tab-swipe-scroller'), 260, 160)
  await expect(page).toHaveURL(/\/license\/users$/)
  expect(browserErrors).toEqual([])
})

test('switches agent child tabs by content swipe without looping at the first tab', async ({ page }) => {
  const browserErrors = collectBrowserErrors(page)
  await mockAuthenticatedAgentSession(page)
  await mockNavigationApi(page)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/agent-portal/cards')

  const routeStage = page.getByTestId('agent-route-stage')
  await expect(routeStage).toBeVisible()
  expect(await dispatchTouchSwipe(routeStage, 120, 220)).toEqual([false, false])
  await expect(page).toHaveURL(/\/agent-portal\/users$/)

  await dispatchTouchSwipe(routeStage, 120, 220)
  await expect(page).toHaveURL(/\/agent-portal\/users$/)
  expect(browserErrors).toEqual([])
})
