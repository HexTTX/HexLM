/******************************************************************************
 *  File: frontend/e2e/shop-order-query.spec.ts
 *  Description: Frontend module for shop-order-query spec, with helpers and types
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

import { expect, test } from '@playwright/test'

test.describe('shop order query recovery', () => {
  for (const viewport of [
    { name: 'desktop', width: 1280, height: 800 },
    { name: 'wide desktop', width: 1440, height: 900 },
    { name: 'mobile', width: 390, height: 844 },
  ]) {
    test(`${viewport.name} opens query and supports inline order lookup`, async ({ page }) => {
      await page.setViewportSize({ width: viewport.width, height: viewport.height })
      await page.route('**/api/**', route => {
        const path = new URL(route.request().url()).pathname
        if (path === '/api/install/status') return route.fulfill({ json: { installed: true } })
        if (path === '/api/shop/products') return route.fulfill({ json: { checkout_available: false, products: [] } })
        if (path.endsWith('/email-access')) return route.fulfill({ json: { orders: [{ order_no: 'ORDER-EMAIL-E2E', status: 'pending', created_at: '2026-08-18 13:00:00', total_amount_minor: 1990, currency: 'CNY', order_token: 'email-token-e2e' }] } })
        if (path.endsWith('/recover')) return route.fulfill({ status: 202, json: { message: '如订单信息匹配，验证码将发送至预留邮箱。', recovery_id: 'generation-e2e' } })
        if (path.endsWith('/reset-query-password')) return route.fulfill({ json: { message: '查询密码已更新' } })
        return route.fulfill({ json: {} })
      })

      await page.goto('/shop/query-test', { waitUntil: 'domcontentloaded' })
      const queryEntry = page.getByTestId('shop-order-query-entry')
      await expect(queryEntry).toBeVisible()
      if (viewport.name === 'mobile') {
        await expect(queryEntry).toHaveCSS('width', '44px')
      } else {
        await expect(queryEntry).toContainText('查询订单')
      }

      await queryEntry.click()
      await expect(page).toHaveURL('/shop/query?shop_key=query-test')
      const queryPage = page.getByTestId('shop-order-query-page')
      await expect(queryPage).toBeVisible()
      await expect(page.getByTestId('shop-order-query-authorize-form')).toBeVisible()
      await expect(page.getByTestId('shop-order-query-notice')).toContainText('注意：最多只能查询近5笔订单。')
      await expect(page.getByTestId('shop-order-query-header-row')).toHaveCSS('height', '40px')
      await expect(page.getByTestId('shop-order-query-scroll')).toHaveCSS('scrollbar-gutter', /stable/)
      await expect(page.getByTestId('shop-order-query-title')).toHaveText('查询')
      await expect(page.getByTestId('shop-order-query-title-icon')).toBeVisible()
      await expect(page.getByTestId('shop-order-query-mode-switcher')).toBeVisible()
      await expect(page.getByTestId('shop-order-query-tab-order')).toHaveAttribute('aria-selected', 'true')
      await expect(page.getByTestId('shop-order-query-tab-email')).toHaveAttribute('aria-selected', 'false')
      await expect(page.getByText('使用订单号和查询密码查看订单状态与已发放的卡密。', { exact: true })).toHaveCount(0)
      await queryPage.getByTestId('shop-order-query-tab-email').click()
      await queryPage.locator('#shop-email-query-email').fill('buyer@example.test')
      await queryPage.locator('#shop-email-query-password').fill('query-pass-1')
      await queryPage.locator('[data-testid="shop-order-query-email-form"]').evaluate(form => (form as HTMLFormElement).requestSubmit())
      await expect(queryPage.getByTestId('shop-order-query-result')).toContainText('ORDER-EMAIL-E2E')
      await queryPage.getByTestId('shop-order-query-tab-order').click()
      const modeAlignment = await page.evaluate(() => {
        const switcher = document.querySelector<HTMLElement>('[data-testid="shop-order-query-mode-switcher"]')!
        const input = document.querySelector<HTMLElement>('#shop-order-query-no')!
        const switcherRect = switcher.getBoundingClientRect()
        const inputRect = input.getBoundingClientRect()
        return { rightGap: Math.abs(switcherRect.right - inputRect.right), isAboveInput: switcherRect.bottom <= inputRect.top }
      })
      expect(modeAlignment.rightGap).toBeLessThanOrEqual(1)
      expect(modeAlignment.isAboveInput).toBe(true)
      if (viewport.name !== 'mobile') {
        const geometry = await page.evaluate(() => {
          const content = document.querySelector<HTMLElement>('[data-testid="shop-content"]')!
          const card = document.querySelector<HTMLElement>('[data-testid="shop-order-query-card"]')!
          const contentRect = content.getBoundingClientRect()
          const cardRect = card.getBoundingClientRect()
          const noticeRect = document.querySelector<HTMLElement>('[data-testid="shop-order-query-notice"]')!.getBoundingClientRect()
          const storefrontOuterWidth = Math.min(window.innerWidth, 1320)
          return {
            width: cardRect.width,
            expectedWidth: storefrontOuterWidth - 32,
            noticeGap: cardRect.top - noticeRect.bottom,
            bottomOffset: contentRect.bottom - cardRect.bottom,
            contentTopOffset: noticeRect.top - contentRect.top,
          }
        })

        expect(geometry.width).toBe(geometry.expectedWidth)
        expect(geometry.contentTopOffset).toBe(16)
        expect(geometry.noticeGap).toBe(16)
        expect(geometry.bottomOffset).toBe(16)
      }
      await expect(queryPage.getByTestId('shop-order-query-result')).toHaveCount(0)
    })
  }
})

test('query page restores cached orders from the browser session', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.addInitScript(() => sessionStorage.setItem('hexlm-shop-order-token:CACHED-ORDER-E2E', 'cached-token-e2e'))
  await page.route('**/api/**', route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/shop/precheck') return route.fulfill({ json: { ok: true } })
    if (path === '/api/install/status') return route.fulfill({ json: { installed: true } })
    if (path === '/api/shop/orders/CACHED-ORDER-E2E') {
      return route.fulfill({ json: { order_no: 'CACHED-ORDER-E2E', product_name: '缓存商品', data: '100 点', total_amount: '19.90', currency: 'CNY', status: 'pending' } })
    }
    return route.fulfill({ json: {} })
  })

  await page.goto('/shop/query?shop_key=query-test', { waitUntil: 'domcontentloaded' })
  const queryPage = page.getByTestId('shop-order-query-page')
  await expect(queryPage.getByTestId('shop-order-query-result')).toContainText('CACHED-ORDER-E2E')
  await expect(queryPage.getByTestId('shop-order-query-result')).toContainText('缓存商品')
})
