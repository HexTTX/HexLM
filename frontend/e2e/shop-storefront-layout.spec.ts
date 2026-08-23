/******************************************************************************
 *  File: frontend/e2e/shop-storefront-layout.spec.ts
 *  Description: Frontend module for shop-storefront-layout spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test, type Page } from '@playwright/test'

const shopProducts = [
  { id: 'day', name: '天卡', type: 'time', price: 8, time_value: 1440 },
  { id: 'week', name: '周卡', type: 'time', price: 18, time_value: 10080 },
  { id: 'month', name: '月卡', type: 'time', price: 38, time_value: 43200 },
  { id: 'year', name: '年卡', type: 'time', price: 168, time_value: 525600 },
  { id: 'micro', name: '微型点卡', type: 'points', price: 12, points_value: 64 },
  { id: 'standard', name: '标准点卡', type: 'points', price: 22, points_value: 128 },
  { id: 'combo', name: '基础套餐', type: 'combo', price: 58, time_value: 43200, points_value: 128 },
  { id: 'unbind', name: '换绑卡', type: 'unbind', price: 6, unbind_quota: 1 },
].map(product => ({
  ...product,
  description: '支付后自动发放卡密',
  stock: 100,
  sold: 2,
  display_amount_minor: Math.round(product.price * 100),
  currency: 'CNY',
  checkout_available: true,
}))

const consoleErrors = new WeakMap<Page, string[]>()

test.beforeEach(({ page }) => {
  const errors: string[] = []
  consoleErrors.set(page, errors)
  page.on('console', message => {
    if (message.type() === 'error') errors.push(message.text())
  })
})

test.afterEach(({ page }) => {
  expect(consoleErrors.get(page)).toEqual([])
})

async function mockShopApis(page: Page): Promise<void> {
  await page.route('**/ping', route => route.fulfill({ json: { status: 'ok' } }))
  await page.route('**/api/**', route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/shop/products') {
      return route.fulfill({ json: { checkout_available: true, products: shopProducts } })
    }
    if (path === '/api/shop/channels') {
      return route.fulfill({ json: { channels: [{ id: 'channel-a', name: '测试收款渠道', code: 'alipay' }] } })
    }
    if (path === '/api/install/status') {
      return route.fulfill({ json: { installed: true } })
    }
    return route.fulfill({ json: {} })
  })
}

const viewports = [
  { name: 'desktop-1566x709', width: 1566, height: 709, columns: 4 },
  { name: 'desktop-1440', width: 1440, height: 900, columns: 4 },
  { name: 'desktop-1280', width: 1280, height: 800, columns: 4 },
  { name: 'desktop-1366', width: 1366, height: 768, columns: 4 },
  { name: 'portrait-1080', width: 1080, height: 1920, columns: 2 },
  { name: 'portrait-990', width: 990, height: 1560, columns: 2 },
  { name: 'portrait-1280', width: 1280, height: 1600, columns: 2 },
  { name: 'compact-landscape-900', width: 900, height: 650, columns: 2 },
  { name: 'compact-700', width: 700, height: 1000, columns: 2 },
  { name: 'mobile', width: 390, height: 844, columns: 1 },
] as const

for (const viewport of viewports) {
  for (const mode of ['light', 'dark'] as const) {
    test(`${viewport.name} ${mode} keeps the storefront geometry stable`, async ({ page }, testInfo) => {
      const isWebkit = testInfo.project.name === 'webkit'
      const viewportScale = testInfo.project.name === 'webkit' ? 1.25 : 1
      await page.setViewportSize({ width: Math.round(viewport.width * viewportScale), height: Math.round(viewport.height * viewportScale) })
      await page.addInitScript(selectedMode => {
        localStorage.setItem('vueuse-color-scheme', selectedMode === 'light' ? 'dark' : 'light')
        localStorage.setItem('hexlm-color-scheme:admin-shop', selectedMode)
      }, mode)
      await mockShopApis(page)
      await page.goto('/shop/layout-test', { waitUntil: 'domcontentloaded' })

      const pageShell = page.getByTestId('shop-page')
      const productGrid = page.getByTestId('shop-products-grid')
      const productTypeAll = page.getByTestId('shop-product-type-all')
      await expect(pageShell).toBeVisible({ timeout: isWebkit ? 15000 : 5000 })
      await expect(productGrid).toBeVisible({ timeout: isWebkit ? 15000 : 5000 })
      await expect(page.getByTestId('shop-product-card').first()).toBeVisible({ timeout: isWebkit ? 15000 : 5000 })
      await expect(productTypeAll).toHaveAttribute('data-state', 'active')

      const geometry = await page.evaluate(() => {
        const rect = (testId: string) => document.querySelector<HTMLElement>(`[data-testid="${testId}"]`)!.getBoundingClientRect()
        const header = rect('shop-header-frame')
        const top = rect('shop-card-top')
        const bottom = rect('shop-card-bottom')
        const gridStyle = getComputedStyle(document.querySelector<HTMLElement>('[data-testid="shop-products-grid"]')!)
        const main = document.querySelector<HTMLElement>('.shop-main-layout')!
        const content = document.querySelector<HTMLElement>('[data-testid="shop-content"]')!
        const grid = document.querySelector<HTMLElement>('[data-testid="shop-products-grid"]')!
        return {
          documentWidth: document.documentElement.scrollWidth,
          viewportWidth: window.innerWidth,
          headerLeft: header.left + 16,
          headerRight: header.right - 16,
          contentLeft: top.left,
          contentRight: top.right,
          topHeight: top.height,
          bottomHeight: bottom.height,
          columns: gridStyle.gridTemplateColumns.split(' ').filter(Boolean).length,
          overflowX: gridStyle.overflowX,
          contentScrollbarGutter: getComputedStyle(content).scrollbarGutter,
          mainFlexGrow: getComputedStyle(main).flexGrow,
          contentOverflowY: getComputedStyle(content).overflowY,
          contentScrollHeight: content.scrollHeight,
          contentClientHeight: content.clientHeight,
          gridScrollHeight: grid.scrollHeight,
          gridClientHeight: grid.clientHeight,
          firstProductCardHeight: document.querySelector<HTMLElement>('[data-testid="shop-product-card"]')!.getBoundingClientRect().height,
        }
      })

      expect(geometry.documentWidth).toBeLessThanOrEqual(geometry.viewportWidth + (isWebkit ? 1 : 0))
      expect(Math.abs(geometry.headerLeft - geometry.contentLeft)).toBeLessThanOrEqual(1)
      expect(Math.abs(geometry.headerRight - geometry.contentRight)).toBeLessThanOrEqual(1)
      expect(geometry.columns).toBe(viewport.columns)
      expect(geometry.overflowX).toBe('hidden')
      const usesPortraitDesktopLayout = viewport.width >= 640 && viewport.height > viewport.width
      const usesCompactDesktopLayout = viewport.width >= 640 && viewport.width < 1279 && viewport.width >= viewport.height
      const usesWideDesktopLayout = viewport.width >= 1279 && viewport.width > viewport.height
      if (usesCompactDesktopLayout) {
        expect(geometry.mainFlexGrow).toBe('0')
        expect(geometry.contentOverflowY).toBe('auto')
        expect(geometry.contentScrollHeight).toBeGreaterThan(geometry.contentClientHeight)
        expect(geometry.gridScrollHeight).toBeLessThanOrEqual(geometry.gridClientHeight + 1)
      } else {
        const expectedPanelRatio = usesPortraitDesktopLayout ? 2 / 8 : 3 / 7
        expect(geometry.topHeight / geometry.bottomHeight).toBeCloseTo(expectedPanelRatio, 1)
      }

      if (usesPortraitDesktopLayout && viewport.width < 1280) {
        expect(geometry.firstProductCardHeight).toBeGreaterThanOrEqual(150)
        expect(geometry.firstProductCardHeight).toBeLessThanOrEqual(220)
      }

      const productTypeGeometry = await page.evaluate(() => {
        const trigger = document.querySelector<HTMLElement>('[data-testid="shop-product-type-all"]')!
        const indicator = document.querySelector<HTMLElement>('.hexlm-tabs-indicator')!
        const triggerRect = trigger.getBoundingClientRect()
        const indicatorRect = indicator.getBoundingClientRect()
        return {
          topOffset: indicatorRect.top - triggerRect.top,
          bottomOffset: indicatorRect.bottom - triggerRect.bottom,
        }
      })

      expect(Math.abs(productTypeGeometry.topOffset)).toBeLessThanOrEqual(1)
      expect(Math.abs(productTypeGeometry.bottomOffset)).toBeLessThanOrEqual(1)

      if (!isWebkit) {
        const logo = page.getByTestId('shop-header-logo')
        const beforeHover = await logo.boundingBox()
        await logo.hover()
        await expect.poll(() => logo.evaluate(element => element.getAnimations().some(animation => Number(animation.currentTime) >= 180))).toBe(true)
        const afterHover = await logo.boundingBox()
        expect(beforeHover).not.toBeNull()
        expect(afterHover).not.toBeNull()
        expect(Math.abs((beforeHover!.x + beforeHover!.width / 2) - (afterHover!.x + afterHover!.width / 2))).toBeLessThanOrEqual(0.5)
        expect(Math.abs((beforeHover!.y + beforeHover!.height / 2) - (afterHover!.y + afterHover!.height / 2))).toBeLessThanOrEqual(0.5)
      }

      expect(await page.evaluate(() => localStorage.getItem('vueuse-color-scheme'))).toBe(mode === 'light' ? 'dark' : 'light')
      expect(await page.evaluate(() => localStorage.getItem('hexlm-color-scheme:admin-shop'))).toBe(mode)

      await page.screenshot({ path: testInfo.outputPath(`${viewport.name}-${mode}.png`), fullPage: true })

      if (viewport.name === 'mobile') {
        const mobileProductGeometry = await page.evaluate(() => {
          const grid = document.querySelector<HTMLElement>('[data-testid="shop-products-grid"]')!
          const card = document.querySelector<HTMLElement>('[data-testid="shop-product-card"]')!
          return { cardHeight: card.getBoundingClientRect().height, scrollHeight: grid.scrollHeight, clientHeight: grid.clientHeight }
        })
        expect(mobileProductGeometry.cardHeight).toBeGreaterThanOrEqual(150)
        expect(mobileProductGeometry.scrollHeight).toBeGreaterThan(mobileProductGeometry.clientHeight)
      }

      const usesPortraitInlineCheckout = usesPortraitDesktopLayout
      const usesInlineCheckout = viewport.width >= 640
      const initialInlineGridRight = usesInlineCheckout
        ? await page.evaluate(() => document.querySelector<HTMLElement>('[data-testid="shop-products-grid"]')?.getBoundingClientRect().right ?? null)
        : null
      const initialInlineProductCard = usesInlineCheckout
        ? await page.getByTestId('shop-product-card').first().boundingBox()
        : null
      await page.getByTestId('shop-product-buy').first().click()
      if (usesInlineCheckout) {
        await expect(page).toHaveURL(/\/shop\/layout-test\?product_id=/)
        await expect(page.getByTestId('shop-checkout-card')).toBeVisible()
        await expect(page.getByTestId('shop-checkout-page')).toHaveCount(0)
        const selectedProduct = page.locator('[data-testid="shop-product-card"][data-selected="true"]')
        await expect(selectedProduct).toHaveCount(1)
        await expect(selectedProduct).toHaveAttribute('aria-current', 'true')
        await expect(selectedProduct.getByTestId('shop-product-current-overlay')).toBeVisible()
      } else {
        await expect(page).toHaveURL(/\/shop\/checkout\?/)
        await expect(page.getByTestId('shop-checkout-page')).toBeVisible()
        await expect(page.getByTestId('shop-checkout-card')).toBeVisible()
      }
      await expect(page.getByTestId('shop-checkout-form')).toBeVisible()
      await expect(page.locator('#shop-checkout-password-confirm')).toHaveCount(0)
      await expect(page.getByTestId('shop-checkout-cart-illustration')).toBeVisible()
      await expect(page.getByTestId('shop-checkout-cart-illustration')).toHaveAttribute('src', /^(?:data:image\/svg\+xml,|\/shop-shopping-cart\.svg$)/)
      await expect(page.getByTestId('shop-checkout-cart-product-name')).toHaveText('天卡')
      await expect(page.getByText('正在购买', { exact: true })).toHaveCount(0)
      await expect(page.getByTestId('shop-checkout-product-name')).toHaveCount(0)
      if (usesInlineCheckout) {
        await expect.poll(() => {
          return productGrid.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').filter(Boolean).length)
        }).toBe(2)
        const settledInlineProductCard = await page.getByTestId('shop-product-card').first().boundingBox()
        expect(initialInlineProductCard).not.toBeNull()
        expect(settledInlineProductCard).not.toBeNull()
        expect(Math.abs(settledInlineProductCard!.width - initialInlineProductCard!.width)).toBeLessThanOrEqual(1)
        expect(Math.abs(settledInlineProductCard!.height - initialInlineProductCard!.height)).toBeLessThanOrEqual(1)
        if (usesWideDesktopLayout) {
          await expect.poll(async () => {
            return page.evaluate(() => {
              const card = document.querySelector<HTMLElement>('[data-testid="shop-checkout-card"]')?.getBoundingClientRect()
              const grid = document.querySelector<HTMLElement>('[data-testid="shop-products-grid"]')?.getBoundingClientRect()
              return card && grid ? card.left - grid.right : Number.NEGATIVE_INFINITY
            })
          }).toBeGreaterThanOrEqual(8)
        }
      }
      const checkoutGeometry = await page.evaluate(() => {
        const form = document.querySelector<HTMLElement>('[data-testid="shop-checkout-form"]')!.getBoundingClientRect()
        const card = document.querySelector<HTMLElement>('[data-testid="shop-checkout-card"]')!.getBoundingClientRect()
        const cardShell = document.querySelector<HTMLElement>('.shop-inline-checkout')
        const cardSurface = document.querySelector<HTMLElement>('[data-testid="shop-checkout-card"] > div')
        const checkoutScroll = document.querySelector<HTMLElement>('[data-testid="shop-checkout-card"] .custom-scrollbar')
        const cartProduct = document.querySelector<HTMLElement>('[data-testid="shop-checkout-cart-product"]')
        const cartIllustration = document.querySelector<HTMLElement>('[data-testid="shop-checkout-cart-illustration"]')
        const gridElement = document.querySelector<HTMLElement>('[data-testid="shop-products-grid"]')
        const announcement = document.querySelector<HTMLElement>('[data-testid="shop-card-top"]')
        const grid = gridElement?.getBoundingClientRect()
        const top = document.querySelector<HTMLElement>('[data-testid="shop-card-top"]')?.getBoundingClientRect()
        const bottom = document.querySelector<HTMLElement>('[data-testid="shop-card-bottom"]')?.getBoundingClientRect()
        const announcementHeader = document.querySelector<HTMLElement>('[data-testid="shop-card-top-header"]')?.getBoundingClientRect()
        const checkoutHeader = document.querySelector<HTMLElement>('[data-testid="shop-checkout-header"]')?.getBoundingClientRect()
        const quantity = document.querySelector<HTMLElement>('#shop-checkout-quantity')!.getBoundingClientRect()
        const paymentMethod = document.querySelector<HTMLElement>('#shop-checkout-channel-trigger')!.getBoundingClientRect()
        const submit = document.querySelector<HTMLElement>('[data-testid="shop-checkout-submit"]')!.getBoundingClientRect()
        const content = document.querySelector<HTMLElement>('[data-testid="shop-content"]')!
        return {
          documentWidth: document.documentElement.scrollWidth,
          viewportWidth: window.innerWidth,
          formX: form.x,
          formY: form.y,
          cardX: card.x,
          cardY: card.y,
          cardWidth: card.width,
          cardHeight: card.height,
          cardShellPosition: cardShell ? getComputedStyle(cardShell).position : null,
          cardShellBackground: cardShell ? getComputedStyle(cardShell).backgroundColor : null,
          cardSurfaceBackground: cardSurface ? getComputedStyle(cardSurface).backgroundColor : null,
          cardSurfaceBorder: cardSurface ? getComputedStyle(cardSurface).borderTopColor : null,
          announcementBackground: announcement ? getComputedStyle(announcement).backgroundColor : null,
          announcementBorder: announcement ? getComputedStyle(announcement).borderTopColor : null,
          cardBottomLeftRadius: cardSurface ? getComputedStyle(cardSurface).borderBottomLeftRadius : null,
          cardBottomRightRadius: cardSurface ? getComputedStyle(cardSurface).borderBottomRightRadius : null,
          scrollbarGutter: checkoutScroll ? getComputedStyle(checkoutScroll).scrollbarGutter : null,
          cartProductTransform: cartProduct ? getComputedStyle(cartProduct).transform : null,
          cartProductZIndex: cartProduct ? getComputedStyle(cartProduct).zIndex : null,
          cartIllustrationZIndex: cartIllustration ? getComputedStyle(cartIllustration).zIndex : null,
          gridLeft: grid?.left ?? null,
          gridRight: grid?.right ?? null,
          gridColumns: gridElement ? getComputedStyle(gridElement).gridTemplateColumns.split(' ').filter(Boolean).length : null,
          gridScrollbarGutter: gridElement ? getComputedStyle(gridElement).scrollbarGutter : null,
          topY: top?.y ?? null,
          bottomBottom: bottom?.bottom ?? null,
          announcementHeaderHeight: announcementHeader?.height ?? null,
          checkoutHeaderHeight: checkoutHeader?.height ?? null,
          quantityHeight: quantity.height,
          paymentMethodY: paymentMethod.y,
          paymentMethodHeight: paymentMethod.height,
          submitY: submit.y,
          submitHeight: submit.height,
          contentScrollHeight: content.scrollHeight,
          contentClientHeight: content.clientHeight,
          contentScrollbarGutter: getComputedStyle(content).scrollbarGutter,
          contentScrollTop: content.scrollTop,
          cardDocumentTop: card.top + content.scrollTop,
          bottomDocumentBottom: (bottom?.bottom ?? 0) + content.scrollTop,
        }
      })
      expect(checkoutGeometry.documentWidth).toBeLessThanOrEqual(checkoutGeometry.viewportWidth + (isWebkit ? 1 : 0))
      expect(checkoutGeometry.quantityHeight).toBeGreaterThanOrEqual(36)
      if (usesInlineCheckout) {
        expect(checkoutGeometry.gridLeft).not.toBeNull()
        expect(checkoutGeometry.gridRight).not.toBeNull()
        expect(checkoutGeometry.topY).not.toBeNull()
        expect(checkoutGeometry.bottomBottom).not.toBeNull()
        expect(initialInlineGridRight).not.toBeNull()
        expect(checkoutGeometry.cardWidth).toBeGreaterThan(300)
        if (usesPortraitInlineCheckout) {
          expect(checkoutGeometry.gridScrollbarGutter).toBe('stable both-edges')
        }
        if (usesCompactDesktopLayout) {
          expect(checkoutGeometry.cardShellPosition).toBe('static')
          expect(Math.abs(checkoutGeometry.cardX - checkoutGeometry.gridLeft!)).toBeLessThanOrEqual(1)
          expect(Math.abs(checkoutGeometry.cardWidth - (checkoutGeometry.gridRight! - checkoutGeometry.gridLeft!))).toBeLessThanOrEqual(2)
          expect(checkoutGeometry.cardDocumentTop).toBeGreaterThanOrEqual(checkoutGeometry.bottomDocumentBottom + 8)
          expect(checkoutGeometry.contentScrollHeight).toBeGreaterThan(checkoutGeometry.contentClientHeight)
        } else if (usesPortraitInlineCheckout) {
          expect(checkoutGeometry.cardX).toBeGreaterThanOrEqual(checkoutGeometry.gridLeft! - 4)
          expect(checkoutGeometry.gridRight).toBeCloseTo(initialInlineGridRight!, 0)
          expect(checkoutGeometry.cardY).toBeGreaterThan(checkoutGeometry.topY! + 100)
          expect(checkoutGeometry.cardY + checkoutGeometry.cardHeight).toBeGreaterThanOrEqual(checkoutGeometry.bottomBottom! - 1)
        } else {
          expect(checkoutGeometry.cardX).toBeGreaterThan(checkoutGeometry.gridLeft! - 1)
          expect(checkoutGeometry.cardX).toBeGreaterThanOrEqual(checkoutGeometry.gridRight! + 8)
          expect(checkoutGeometry.gridColumns).toBe(2)
          expect(checkoutGeometry.gridRight).toBeLessThan(initialInlineGridRight! - 100)
          expect(checkoutGeometry.cardY).toBeLessThanOrEqual(checkoutGeometry.topY! + 1)
          expect(checkoutGeometry.cardY + checkoutGeometry.cardHeight).toBeGreaterThanOrEqual(checkoutGeometry.bottomBottom! - 1)
        }
        expect(checkoutGeometry.checkoutHeaderHeight).toBe(checkoutGeometry.announcementHeaderHeight)
        expect(checkoutGeometry.cardShellBackground).not.toBe('rgba(0, 0, 0, 0)')
        expect(checkoutGeometry.cardSurfaceBackground).toBe(checkoutGeometry.announcementBackground)
        expect(checkoutGeometry.cardSurfaceBorder).toBe(checkoutGeometry.announcementBorder)
        expect(checkoutGeometry.cardBottomLeftRadius).not.toBe('0px')
        expect(checkoutGeometry.cardBottomRightRadius).not.toBe('0px')
        expect(checkoutGeometry.scrollbarGutter).toBe('stable both-edges')
        expect(checkoutGeometry.cartProductTransform).not.toBe('none')
        expect(checkoutGeometry.cartProductZIndex).toBe('1')
        expect(checkoutGeometry.cartIllustrationZIndex).toBe('2')
        expect(checkoutGeometry.submitY).toBe(checkoutGeometry.paymentMethodY)
        expect(checkoutGeometry.submitHeight).toBe(checkoutGeometry.paymentMethodHeight)
        await expect(page.locator('[role="dialog"]')).toHaveCount(0)
      } else {
        expect(checkoutGeometry.cardY).toBeLessThan(checkoutGeometry.formY + 1)
        expect(checkoutGeometry.contentScrollbarGutter).toBe('stable both-edges')
        expect(Math.abs(checkoutGeometry.cardX + checkoutGeometry.cardWidth / 2 - checkoutGeometry.viewportWidth / 2)).toBeLessThanOrEqual(1)
        expect(checkoutGeometry.scrollbarGutter).toBe('stable both-edges')
      }
      await page.screenshot({ path: testInfo.outputPath(`${viewport.name}-${mode}-checkout.png`), fullPage: true })

    })
  }
}

test('zoomed narrow checkout keeps the cart and purchase controls in two columns', async ({ page }) => {
  await page.setViewportSize({ width: 500, height: 884 })
  await page.addInitScript(() => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-color-scheme:admin-shop', 'light')
  })
  await mockShopApis(page)
  await page.goto('/shop/layout-test', { waitUntil: 'domcontentloaded' })
  await expect(page.getByTestId('shop-product-buy').first()).toBeVisible()
  await page.getByTestId('shop-product-buy').first().click()
  await expect(page).toHaveURL(/\/shop\/checkout\?/)

  const summaryGeometry = await page.evaluate(() => {
    const summaryContent = document.querySelector<HTMLElement>('.shop-checkout-summary-content')!
    const content = document.querySelector<HTMLElement>('[data-testid="shop-content"]')!.getBoundingClientRect()
    const card = document.querySelector<HTMLElement>('[data-testid="shop-checkout-card"]')!.getBoundingClientRect()
    const cartStage = document.querySelector<HTMLElement>('[data-testid="shop-checkout-cart-stage"]')!.getBoundingClientRect()
    const totalField = document.querySelector<HTMLElement>('.shop-checkout-total-field')!.getBoundingClientRect()
    const quantityPanel = summaryContent.children[1].getBoundingClientRect()
    return {
      columns: getComputedStyle(summaryContent).gridTemplateColumns.split(' ').filter(Boolean).length,
      leftInset: card.left - content.left,
      rightInset: content.right - card.right,
      cartRight: cartStage.right,
      totalLeft: totalField.left,
      quantityLeft: quantityPanel.left,
    }
  })

  expect(summaryGeometry.columns).toBe(2)
  expect(summaryGeometry.leftInset).toBeCloseTo(16, 0)
  expect(summaryGeometry.rightInset).toBeCloseTo(16, 0)
  expect(Math.abs(summaryGeometry.leftInset - summaryGeometry.rightInset)).toBeLessThanOrEqual(1)
  expect(summaryGeometry.totalLeft).toBeGreaterThanOrEqual(summaryGeometry.cartRight - 1)
  expect(summaryGeometry.quantityLeft).toBeGreaterThanOrEqual(summaryGeometry.cartRight - 1)
})

test('narrow mobile checkout separates its summary and keeps controls in bounds', async ({ page }, testInfo) => {
  const isWebkit = testInfo.project.name === 'webkit'
  const viewportScale = isWebkit ? 1.25 : 1
  await page.setViewportSize({ width: Math.round(279 * viewportScale), height: Math.round(603 * viewportScale) })
  await page.addInitScript(() => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-color-scheme:admin-shop', 'light')
  })
  await mockShopApis(page)
  await page.goto('/shop/layout-test', { waitUntil: 'domcontentloaded' })
  await expect(page.getByTestId('shop-product-buy').first()).toBeVisible()
  await page.getByTestId('shop-product-buy').first().click()
  await expect(page).toHaveURL(/\/shop\/checkout\?/)
  await expect(page.getByTestId('shop-checkout-form')).toBeVisible()

  const geometry = await page.evaluate(() => {
    const rect = (selector: string) => document.querySelector<HTMLElement>(selector)!.getBoundingClientRect()
    const card = rect('[data-testid="shop-checkout-card"]')
    const total = rect('.shop-checkout-total-field')
    const cart = rect('[data-testid="shop-checkout-cart-stage"]')
    const cartIllustration = rect('[data-testid="shop-checkout-cart-illustration"]')
    const quantity = document.querySelector<HTMLElement>('.shop-checkout-summary-content')!.children[1].getBoundingClientRect()
    const channel = rect('#shop-checkout-channel-trigger')
    const submit = rect('[data-testid="shop-checkout-submit"]')
    return {
      documentWidth: document.documentElement.scrollWidth,
      viewportWidth: window.innerWidth,
      cardLeft: card.left,
      cardRight: card.right,
      cartRight: cart.right,
      cartIllustrationRight: cartIllustration.right,
      totalLeft: total.left,
      totalBottom: total.bottom,
      quantityTop: quantity.top,
      channelLeft: channel.left,
      channelRight: channel.right,
      channelBottom: channel.bottom,
      submitLeft: submit.left,
      submitRight: submit.right,
      submitTop: submit.top,
    }
  })

  expect(geometry.documentWidth).toBeLessThanOrEqual(geometry.viewportWidth + (isWebkit ? 1 : 0))
  expect(geometry.cardLeft).toBeGreaterThanOrEqual(0)
  expect(geometry.cardRight).toBeLessThanOrEqual(geometry.viewportWidth)
  expect(geometry.totalLeft).toBeGreaterThanOrEqual(geometry.cartRight)
  expect(geometry.totalLeft).toBeGreaterThanOrEqual(geometry.cartIllustrationRight)
  expect(geometry.quantityTop).toBeGreaterThanOrEqual(geometry.totalBottom)
  expect(geometry.channelLeft).toBeGreaterThanOrEqual(geometry.cardLeft)
  expect(geometry.channelRight).toBeLessThanOrEqual(geometry.cardRight)
  expect(geometry.submitLeft).toBeGreaterThanOrEqual(geometry.cardLeft)
  expect(geometry.submitRight).toBeLessThanOrEqual(geometry.cardRight)
  expect(geometry.submitTop).toBeGreaterThanOrEqual(geometry.channelBottom + 8)
  await page.screenshot({ path: testInfo.outputPath('narrow-mobile-checkout.png'), fullPage: true })
})

test('narrow mobile storefront keeps the buy button fully visible', async ({ page }, testInfo) => {
  const isWebkit = testInfo.project.name === 'webkit'
  const viewportScale = isWebkit ? 1.25 : 1
  await page.setViewportSize({ width: Math.round(279 * viewportScale), height: Math.round(603 * viewportScale) })
  await page.addInitScript(() => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-color-scheme:admin-shop', 'light')
  })
  await mockShopApis(page)
  await page.goto('/shop/layout-test', { waitUntil: 'domcontentloaded' })
  await expect(page.getByTestId('shop-product-buy').first()).toBeVisible()

  const geometry = await page.evaluate(() => {
    const card = document.querySelector<HTMLElement>('[data-testid="shop-product-card"]')!.getBoundingClientRect()
    const button = document.querySelector<HTMLElement>('[data-testid="shop-product-buy"]')!
    const buttonRect = button.getBoundingClientRect()
    return {
      documentWidth: document.documentElement.scrollWidth,
      viewportWidth: window.innerWidth,
      cardRight: card.right,
      cardBottom: card.bottom,
      buttonRight: buttonRect.right,
      buttonBottom: buttonRect.bottom,
      buttonClientWidth: button.clientWidth,
      buttonScrollWidth: button.scrollWidth,
      buttonClientHeight: button.clientHeight,
      buttonScrollHeight: button.scrollHeight,
    }
  })

  expect(geometry.documentWidth).toBeLessThanOrEqual(geometry.viewportWidth + (isWebkit ? 1 : 0))
  expect(geometry.buttonRight).toBeLessThanOrEqual(geometry.cardRight)
  expect(geometry.buttonBottom).toBeLessThanOrEqual(geometry.cardBottom)
  expect(geometry.buttonScrollWidth).toBeLessThanOrEqual(geometry.buttonClientWidth)
  expect(geometry.buttonScrollHeight).toBeLessThanOrEqual(geometry.buttonClientHeight)
  await page.screenshot({ path: testInfo.outputPath('narrow-mobile-storefront.png'), fullPage: true })
})

test('desktop checkout retracts before restoring the full product grid', async ({ page }, testInfo) => {
  const viewportScale = testInfo.project.name === 'webkit' ? 1.25 : 1
  await page.setViewportSize({ width: Math.round(1440 * viewportScale), height: Math.round(900 * viewportScale) })
  await page.addInitScript(() => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-color-scheme:admin-shop', 'light')
  })
  await mockShopApis(page)
  await page.goto('/shop/layout-test', { waitUntil: 'domcontentloaded' })

  const grid = page.getByTestId('shop-products-grid')
  await expect(grid).toBeVisible({ timeout: testInfo.project.name === 'webkit' ? 15000 : 5000 })
  await page.getByTestId('shop-product-buy').first().click()
  const checkout = page.getByTestId('shop-checkout-card')
  await expect(checkout).toBeVisible()
  await expect.poll(() => grid.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').filter(Boolean).length)).toBe(2)
  const compactProductCard = await grid.getByTestId('shop-product-card').first().boundingBox()

  await checkout.getByRole('button', { name: '返回商城' }).first().click()
  await expect.poll(() => grid.evaluate(element => element.classList.contains('shop-products-grid--frozen'))).toBe(true)
  const frozenProductCard = await grid.getByTestId('shop-product-card').first().boundingBox()
  expect(compactProductCard).not.toBeNull()
  expect(frozenProductCard).not.toBeNull()
  expect(Math.abs(frozenProductCard!.width - compactProductCard!.width)).toBeLessThanOrEqual(1)
  expect(Math.abs(frozenProductCard!.height - compactProductCard!.height)).toBeLessThanOrEqual(1)
  await expect.poll(() => grid.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').filter(Boolean).length)).toBe(2)
  await expect(checkout).toHaveCount(0, { timeout: 1500 })
  await expect.poll(() => grid.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').filter(Boolean).length)).toBe(4)
})

for (const resultViewport of [
  { name: 'desktop-result', width: 1440, height: 900, mode: 'light' },
  { name: 'mobile-result', width: 390, height: 844, mode: 'dark' },
] as const) {
  test(`${resultViewport.name} reuses the storefront result shell`, async ({ page }, testInfo) => {
    const isWebkit = testInfo.project.name === 'webkit'
    const viewportScale = isWebkit ? 1.25 : 1
    await page.setViewportSize({ width: Math.round(resultViewport.width * viewportScale), height: Math.round(resultViewport.height * viewportScale) })
    await page.addInitScript(mode => {
      localStorage.setItem('hexlm-color-scheme:admin-shop', mode)
      sessionStorage.setItem('hexlm-shop-order-token:ORDER-E2E', 'result-token')
    }, resultViewport.mode)
    await page.route('**/ping', route => route.fulfill({ json: { status: 'ok' } }))
    await page.route('**/api/**', route => {
      const path = new URL(route.request().url()).pathname
      if (path === '/api/shop/orders/ORDER-E2E') {
        return route.fulfill({
          json: {
            order_no: 'ORDER-E2E',
            product_name: '月卡',
            total_amount: '38.00',
            currency: 'CNY',
            status: 'delivered',
            fulfillment_status: 'delivered',
            notification_status: 'sent',
            card_code: 'SECRET-E2E-CARD',
          },
        })
      }
      if (path === '/api/install/status') return route.fulfill({ json: { installed: true } })
      return route.fulfill({ json: {} })
    })

    await page.goto('/shop/layout-test/orders/ORDER-E2E', { waitUntil: 'domcontentloaded' })

    await expect(page.getByTestId('shop-result-header')).toBeVisible({ timeout: isWebkit ? 15000 : 5000 })
    await expect(page.getByTestId('shop-background')).toBeVisible({ timeout: isWebkit ? 15000 : 5000 })
    await expect(page.getByTestId('shop-card-credential')).toContainText('••••')
    await expect(page.getByTestId('shop-card-credential')).not.toContainText('SECRET-E2E-CARD')
    const geometry = await page.evaluate(() => ({
      documentWidth: document.documentElement.scrollWidth,
      viewportWidth: window.innerWidth,
      headerHeight: document.querySelector<HTMLElement>('[data-testid="shop-result-header"]')!.getBoundingClientRect().height,
    }))
    expect(geometry.documentWidth).toBeLessThanOrEqual(geometry.viewportWidth + (isWebkit ? 1 : 0))
    expect(geometry.headerHeight).toBe(48)

    await page.screenshot({ path: testInfo.outputPath(`${resultViewport.name}.png`), fullPage: true })
  })
}
