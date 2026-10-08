/******************************************************************************
 *  File: frontend/e2e/tabs-animation.spec.ts
 *  Description: Frontend module for tabs-animation spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-02
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { endUserFixture } from './helpers/end-user-fixtures'
import { cardBatchFixture, trialAllowanceFixture } from './helpers/card-batch-fixtures'

function collectBrowserErrors(page: Page) {
  const browserErrors: string[] = []
  page.on('console', message => {
    if (message.type() === 'error') browserErrors.push(message.text())
  })
  page.on('pageerror', error => browserErrors.push(error.message))
  return browserErrors
}

async function mockAdminApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname

    if (path === '/api/install/status') {
      await route.fulfill({ json: { installed: true } })
      return
    }

    if (path === '/api/v1/apps') {
      await route.fulfill({
        json: [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      })
      return
    }

    if (path === '/api/v1/apps/e2e-app') {
      await route.fulfill({
        json: {
          app_id: 'e2e-app',
          name: 'E2E App',
          login_mode: 'card',
          agent_enabled: true,
          cloud_enabled: true,
          market_enabled: true,
          promotion_enabled: true,
        },
      })
      return
    }

    if (path === '/api/v1/license/users') {
      await route.fulfill({
        json: {
          items: [endUserFixture()],
          total: 1,
        },
      })
      return
    }

    if (path === '/api/v1/license/cards/allowance') {
      await route.fulfill({ json: trialAllowanceFixture })
      return
    }

    if (path === '/api/v1/license/cards') {
      await route.fulfill({
        json: {
          items: [cardBatchFixture()],
          total: 1,
        },
      })
      return
    }

    await route.fulfill({ json: {} })
  })
}

type FadeContentStyle = {
  transitionDurationMs: number
  transitionProperty: string
  transform: string
}

type FadeCaptureWindow = Window & { __fadeContentStyle?: Promise<FadeContentStyle> }

// Runs the navigation and reads the content style of the fading route layer that holds the
// given page as soon as the fade class lands on it. Polling for the class and reading in a
// later step races the 150ms fade: the class can already be gone (page utilities then win)
// or the layer can already be unmounted (empty computed style).
async function captureFadingRouteContentStyle(page: Page, pageTestId: string, navigate: () => Promise<void>) {
  await page.evaluate(testId => {
    const read = (): FadeContentStyle | null => {
      const layer = Array.from(document.querySelectorAll<HTMLElement>('[data-testid="admin-route-layer"]'))
        .find(candidate => (
          (candidate.classList.contains('page-fade-enter-active') || candidate.classList.contains('page-fade-leave-active')) &&
          candidate.firstElementChild?.getAttribute('data-testid') === testId
        ))
      const content = layer?.firstElementChild
      if (!(content instanceof HTMLElement)) return null
      const computed = getComputedStyle(content)
      return {
        transitionDurationMs: Number.parseFloat(computed.transitionDuration) * 1000,
        transitionProperty: computed.transitionProperty,
        transform: computed.transform,
      }
    }
    const { promise, resolve } = Promise.withResolvers<FadeContentStyle>()
    const observer = new MutationObserver(() => {
      const style = read()
      if (!style) return
      observer.disconnect()
      resolve(style)
    })
    observer.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['class'] })
    ;(window as FadeCaptureWindow).__fadeContentStyle = promise
  }, pageTestId)
  await navigate()
  return page.evaluate(() => (window as FadeCaptureWindow).__fadeContentStyle!)
}

async function waitForRouteTransitionToFinish(page: Page) {
  await page.waitForFunction(() => {
    const layers = Array.from(document.querySelectorAll<HTMLElement>('[data-testid="admin-route-layer"]'))
    return layers.length === 1 && layers.every(layer => !Array.from(layer.classList).some(className => className.startsWith('page-')))
  })
}

async function readLayerTranslateXs(page: Page, pageTestIds: readonly string[]) {
  return page.evaluate(testIds => testIds.map(testId => {
    const layer = Array.from(document.querySelectorAll<HTMLElement>('[data-testid="admin-route-layer"]'))
      .find(candidate => candidate.querySelector(`[data-testid="${testId}"]`))
    if (!layer) throw new Error(`route layer for ${testId} is unavailable`)
    const transform = getComputedStyle(layer).transform
    return transform === 'none' ? 0 : new DOMMatrix(transform).m41
  }), pageTestIds)
}

test.beforeEach(async ({ page }) => {
  await mockAdminApi(page)
})

test('moves the shared indicator to the active desktop tab', async ({ page }) => {
  const browserErrors = collectBrowserErrors(page)
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/license/users')

  const tabs = page.locator('[data-page-tabs-list]')
  const indicator = tabs.locator('.hexlm-tabs-indicator')
  const usersTab = tabs.getByRole('tab', { name: '用户档案' })
  const cardsTab = tabs.getByRole('tab', { name: '卡密管理' })
  await expect(usersTab).toBeVisible()
  await expect(indicator).toBeVisible()

  await cardsTab.click()
  await expect(page).toHaveURL(/\/license\/cards$/)
  await expect(page.getByTestId('card-batch-page')).toBeVisible()
  await waitForRouteTransitionToFinish(page)
  await page.waitForFunction(() => {
    const indicator = document.querySelector<HTMLElement>('.hexlm-tabs-indicator')
    const active = document.querySelector<HTMLElement>('[data-page-tabs-list] [role="tab"][data-state="active"]')
    if (!indicator || !active) return false
    const indicatorBox = indicator.getBoundingClientRect()
    const activeBox = active.getBoundingClientRect()
    return Math.abs(indicatorBox.left - activeBox.left) <= 1 && Math.abs(indicatorBox.width - activeBox.width) <= 1
  })

  const indicatorBox = await indicator.boundingBox()
  const cardsTabBox = await cardsTab.boundingBox()
  expect(indicatorBox).not.toBeNull()
  expect(cardsTabBox).not.toBeNull()
  expect(Math.abs(indicatorBox!.x - cardsTabBox!.x)).toBeLessThanOrEqual(1)
  expect(Math.abs(indicatorBox!.y - cardsTabBox!.y)).toBeLessThanOrEqual(1)
  expect(Math.abs(indicatorBox!.width - cardsTabBox!.width)).toBeLessThanOrEqual(1)
  expect(Math.abs(indicatorBox!.height - cardsTabBox!.height)).toBeLessThanOrEqual(1)
  expect(await indicator.evaluate(element => getComputedStyle(element).transitionProperty)).toContain('transform')
  expect(await indicator.evaluate(element => getComputedStyle(element).transitionProperty)).toContain('width')
  expect(browserErrors).toEqual([])
})

test('keeps the desktop route fade short enough for cross-engine switching', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/license/users')

  const { transitionDurationMs } = await captureFadingRouteContentStyle(page, 'card-batch-page', () => (
    page.locator('[data-page-tabs-list]').getByRole('tab', { name: '卡密管理' }).click()
  ))
  await expect(page.getByTestId('card-batch-page')).toBeVisible()

  expect(transitionDurationMs).toBeLessThanOrEqual(150)
})

test('keeps the active indicator vertically centered in the phone tab grid', async ({ page }) => {
  await page.setViewportSize({ width: 550, height: 900 })
  await page.goto('/license/users')

  const tabs = page.locator('[data-page-tabs-list]')
  const indicator = tabs.locator('.hexlm-tabs-indicator')
  const activeTab = tabs.getByRole('tab', { name: '用户档案' })
  await expect(activeTab).toBeVisible()
  await expect(indicator).toBeVisible()

  const tabsBox = await tabs.boundingBox()
  const indicatorBox = await indicator.boundingBox()
  const activeTabBox = await activeTab.boundingBox()
  expect(tabsBox).not.toBeNull()
  expect(indicatorBox).not.toBeNull()
  expect(activeTabBox).not.toBeNull()
  const topInset = indicatorBox!.y - tabsBox!.y
  const bottomInset = tabsBox!.y + tabsBox!.height - indicatorBox!.y - indicatorBox!.height
  const activeTopInset = activeTabBox!.y - tabsBox!.y
  const activeBottomInset = tabsBox!.y + tabsBox!.height - activeTabBox!.y - activeTabBox!.height
  expect(Math.abs(topInset - bottomInset)).toBeLessThanOrEqual(0.5)
  expect(Math.abs(activeTopInset - activeBottomInset)).toBeLessThanOrEqual(0.5)
  expect(Math.abs(indicatorBox!.y - activeTabBox!.y)).toBeLessThanOrEqual(0.5)
  expect(Math.abs(indicatorBox!.height - activeTabBox!.height)).toBeLessThanOrEqual(0.5)
})

test('moves the shared indicator to the active desktop sidebar item', async ({ page }) => {
  const browserErrors = collectBrowserErrors(page)
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/license/users')

  const indicator = page.getByTestId('admin-sidebar-indicator')
  const licenseItem = page.getByRole('button', { name: '授权体系', exact: true })
  const marketItem = page.getByRole('button', { name: '营销商城', exact: true })
  await expect(indicator).toBeVisible()
  await expect(licenseItem).toBeVisible()

  await marketItem.click()
  await expect(page).toHaveURL(/\/market\/products$/)
  // 商品定价 opens the price list; this line has no rows yet.
  await expect(page.getByTestId('price-empty')).toContainText('还没有价目')
  await waitForRouteTransitionToFinish(page)
  await expect(page.getByTestId('admin-sidebar-indicator')).toBeVisible()

  await page.waitForFunction(() => {
    const indicator = document.querySelector<HTMLElement>('[data-testid="admin-sidebar-indicator"]')
    const active = document.querySelector<HTMLElement>('aside button[aria-label="营销商城"]')
    if (!indicator || !active) return false
    const indicatorBox = indicator.getBoundingClientRect()
    const activeBox = active.getBoundingClientRect()
    return Math.abs(indicatorBox.left - activeBox.left) <= 1 &&
      Math.abs(indicatorBox.top - activeBox.top) <= 1 &&
      Math.abs(indicatorBox.width - activeBox.width) <= 1 &&
      Math.abs(indicatorBox.height - activeBox.height) <= 1
  })

  const indicatorBox = await indicator.boundingBox()
  const marketItemBox = await marketItem.boundingBox()
  expect(indicatorBox).not.toBeNull()
  expect(marketItemBox).not.toBeNull()
  expect(Math.abs(indicatorBox!.x - marketItemBox!.x)).toBeLessThanOrEqual(1)
  expect(Math.abs(indicatorBox!.y - marketItemBox!.y)).toBeLessThanOrEqual(1)
  expect(Math.abs(indicatorBox!.width - marketItemBox!.width)).toBeLessThanOrEqual(1)
  expect(Math.abs(indicatorBox!.height - marketItemBox!.height)).toBeLessThanOrEqual(1)
  expect(await indicator.evaluate(element => getComputedStyle(element).transitionProperty)).toContain('transform')
  expect(browserErrors).toEqual([])
})

test('slides same-parent route layers in opposite directions on mobile', async ({ page }) => {
  const browserErrors = collectBrowserErrors(page)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/license/users')
  await expect(page.getByTestId('end-user-page')).toBeVisible()

  const tabs = page.locator('[data-page-tabs-list]')
  await tabs.getByRole('tab', { name: '卡密管理' }).click()
  await page.waitForFunction(() => {
    const layers = Array.from(document.querySelectorAll<HTMLElement>('[data-testid="admin-route-layer"]'))
    const oldLayer = layers.find(layer => layer.querySelector('[data-testid="end-user-page"]'))
    const newLayer = layers.find(layer => layer.querySelector('[data-testid="card-batch-page"]'))
    if (!oldLayer || !newLayer) return false
    const translateX = (layer: HTMLElement) => {
      const transform = getComputedStyle(layer).transform
      return transform === 'none' ? 0 : new DOMMatrix(transform).m41
    }
    return layers.length === 2 && translateX(oldLayer) < -1 && translateX(newLayer) > 1
  })

  const usersToCards = await readLayerTranslateXs(page, ['end-user-page', 'card-batch-page'])
  expect(usersToCards[0]).toBeLessThan(0)
  expect(usersToCards[1]).toBeGreaterThan(0)

  await expect(page).toHaveURL(/\/license\/cards$/)
  await expect(page.getByTestId('card-batch-page')).toBeVisible()
  await waitForRouteTransitionToFinish(page)

  await tabs.getByRole('tab', { name: '用户档案' }).click()
  await page.waitForFunction(() => {
    const layers = Array.from(document.querySelectorAll<HTMLElement>('[data-testid="admin-route-layer"]'))
    const oldLayer = layers.find(layer => layer.querySelector('[data-testid="card-batch-page"]'))
    const newLayer = layers.find(layer => layer.querySelector('[data-testid="end-user-page"]'))
    if (!oldLayer || !newLayer) return false
    const translateX = (layer: HTMLElement) => {
      const transform = getComputedStyle(layer).transform
      return transform === 'none' ? 0 : new DOMMatrix(transform).m41
    }
    return layers.length === 2 && translateX(oldLayer) > 1 && translateX(newLayer) < -1
  })

  const cardsToUsers = await readLayerTranslateXs(page, ['card-batch-page', 'end-user-page'])
  expect(cardsToUsers[0]).toBeGreaterThan(0)
  expect(cardsToUsers[1]).toBeLessThan(0)
  await expect(page).toHaveURL(/\/license\/users$/)
  await waitForRouteTransitionToFinish(page)
  expect(browserErrors).toEqual([])
})

test('uses a desktop opacity transition and disables it for reduced motion', async ({ page }) => {
  const browserErrors = collectBrowserErrors(page)
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/license/users')
  await waitForRouteTransitionToFinish(page)
  const fadeStyle = await captureFadingRouteContentStyle(page, 'card-batch-page', () => (
    page.getByRole('tab', { name: '卡密管理' }).click()
  ))
  expect(fadeStyle.transitionProperty).toContain('opacity')
  expect(fadeStyle.transitionProperty).not.toContain('transform')
  expect(fadeStyle.transform).toBe('none')
  await expect(page.getByTestId('card-batch-page')).toBeVisible()
  await waitForRouteTransitionToFinish(page)

  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto('/license/users')
  await waitForRouteTransitionToFinish(page)
  await page.getByRole('tab', { name: '卡密管理' }).click()
  await expect(page.getByTestId('card-batch-page')).toBeVisible()
  const reducedStyle = await page.getByTestId('admin-route-layer').evaluate(layer => {
    const content = layer.firstElementChild
    if (!(content instanceof HTMLElement)) throw new Error('route layer content is unavailable')
    layer.classList.add('page-fade-enter-active')
    const computed = getComputedStyle(content)
    const result = {
      transitionDuration: computed.transitionDuration,
      transform: computed.transform,
    }
    layer.classList.remove('page-fade-enter-active')
    return result
  })
  expect(reducedStyle.transitionDuration).toBe('0s')
  expect(reducedStyle.transform).toBe('none')
  const reducedSidebarTransition = await page.getByTestId('admin-sidebar-indicator').evaluate(element => getComputedStyle(element).transitionDuration)
  expect(reducedSidebarTransition).toBe('0s')
  expect(browserErrors).toEqual([])
})
