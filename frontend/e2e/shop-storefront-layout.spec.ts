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

async function mockShopApis(page: Page): Promise<void> {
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
  { name: 'desktop-landscape', width: 1440, height: 900, columns: 4 },
  { name: 'desktop-portrait', width: 900, height: 1200, columns: 2 },
  { name: 'mobile', width: 390, height: 844, columns: 1 },
] as const

for (const viewport of viewports) {
  for (const mode of ['light', 'dark'] as const) {
    test(`${viewport.name} ${mode} keeps the storefront geometry stable`, async ({ page }, testInfo) => {
      await page.setViewportSize({ width: viewport.width, height: viewport.height })
      await page.addInitScript(selectedMode => {
        localStorage.setItem('vueuse-color-scheme', selectedMode === 'light' ? 'dark' : 'light')
        localStorage.setItem('hexlm-color-scheme:admin-shop', selectedMode)
      }, mode)
      await mockShopApis(page)
      await page.goto('/shop/layout-test', { waitUntil: 'domcontentloaded' })

      const pageShell = page.getByTestId('shop-page')
      const headerFrame = page.getByTestId('shop-header-frame')
      const contentFrame = page.getByTestId('shop-card-top')
      const topCard = page.getByTestId('shop-card-top')
      const bottomCard = page.getByTestId('shop-card-bottom')
      const productGrid = page.getByTestId('shop-products-grid')
      const productTypeAll = page.getByTestId('shop-product-type-all')
      await expect(pageShell).toBeVisible()
      await expect(productGrid).toBeVisible()
      await expect(productTypeAll).toHaveAttribute('data-state', 'active')

      const geometry = await page.evaluate(() => {
        const rect = (testId: string) => document.querySelector<HTMLElement>(`[data-testid="${testId}"]`)!.getBoundingClientRect()
        const header = rect('shop-header-frame')
        const top = rect('shop-card-top')
        const bottom = rect('shop-card-bottom')
        const gridStyle = getComputedStyle(document.querySelector<HTMLElement>('[data-testid="shop-products-grid"]')!)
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
        }
      })

      expect(geometry.documentWidth).toBeLessThanOrEqual(geometry.viewportWidth)
      expect(Math.abs(geometry.headerLeft - geometry.contentLeft)).toBeLessThanOrEqual(1)
      expect(Math.abs(geometry.headerRight - geometry.contentRight)).toBeLessThanOrEqual(1)
      expect(geometry.columns).toBe(viewport.columns)
      expect(geometry.topHeight / geometry.bottomHeight).toBeCloseTo(3 / 7, 1)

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

      const logo = page.getByTestId('shop-header-logo')
      const beforeHover = await logo.boundingBox()
      await logo.hover()
      await expect.poll(() => logo.evaluate(element => element.getAnimations().some(animation => Number(animation.currentTime) >= 180))).toBe(true)
      const afterHover = await logo.boundingBox()
      expect(beforeHover).not.toBeNull()
      expect(afterHover).not.toBeNull()
      expect(Math.abs((beforeHover!.x + beforeHover!.width / 2) - (afterHover!.x + afterHover!.width / 2))).toBeLessThanOrEqual(0.5)
      expect(Math.abs((beforeHover!.y + beforeHover!.height / 2) - (afterHover!.y + afterHover!.height / 2))).toBeLessThanOrEqual(0.5)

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

        await page.getByTestId('shop-product-buy').first().click()
        const dialog = page.getByTestId('shop-checkout-dialog')
        await expect(dialog).toBeVisible()
        await expect.poll(() => dialog.evaluate(element => element.getAnimations().every(animation => animation.playState !== 'running'))).toBe(true)
        const dialogGeometry = await dialog.evaluate(element => {
          const rect = element.getBoundingClientRect()
          return { bottom: rect.bottom, width: rect.width }
        })
        expect(Math.abs(dialogGeometry.bottom - viewport.height)).toBeLessThanOrEqual(1)
        expect(dialogGeometry.width).toBe(viewport.width)
        await page.screenshot({ path: testInfo.outputPath(`${viewport.name}-${mode}-checkout.png`), fullPage: true })
      }

      await expect(headerFrame).toBeVisible()
      await expect(contentFrame).toBeVisible()
      await expect(topCard).toBeVisible()
      await expect(bottomCard).toBeVisible()
    })
  }
}

for (const resultViewport of [
  { name: 'desktop-result', width: 1440, height: 900, mode: 'light' },
  { name: 'mobile-result', width: 390, height: 844, mode: 'dark' },
] as const) {
  test(`${resultViewport.name} reuses the storefront result shell`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width: resultViewport.width, height: resultViewport.height })
    await page.addInitScript(mode => {
      localStorage.setItem('hexlm-color-scheme:admin-shop', mode)
      sessionStorage.setItem('hexlm-shop-order-token:ORDER-E2E', 'result-token')
    }, resultViewport.mode)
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

    await expect(page.getByTestId('shop-result-header')).toBeVisible()
    await expect(page.getByTestId('shop-background')).toBeVisible()
    await expect(page.getByTestId('shop-card-credential')).toContainText('••••')
    await expect(page.getByTestId('shop-card-credential')).not.toContainText('SECRET-E2E-CARD')
    const geometry = await page.evaluate(() => ({
      documentWidth: document.documentElement.scrollWidth,
      viewportWidth: window.innerWidth,
      headerHeight: document.querySelector<HTMLElement>('[data-testid="shop-result-header"]')!.getBoundingClientRect().height,
    }))
    expect(geometry.documentWidth).toBeLessThanOrEqual(geometry.viewportWidth)
    expect(geometry.headerHeight).toBe(48)

    await page.screenshot({ path: testInfo.outputPath(`${resultViewport.name}.png`), fullPage: true })
  })
}
