import { expect, test } from '@playwright/test'

test.describe('shop order query recovery', () => {
  for (const viewport of [
    { name: 'desktop', width: 1280, height: 800 },
    { name: 'mobile', width: 390, height: 844 },
  ]) {
    test(`${viewport.name} opens query and recovery on a dedicated page`, async ({ page }) => {
      await page.setViewportSize({ width: viewport.width, height: viewport.height })
      await page.route('**/api/**', route => {
        const path = new URL(route.request().url()).pathname
        if (path === '/api/install/status') return route.fulfill({ json: { installed: true } })
        if (path === '/api/shop/products') return route.fulfill({ json: { checkout_available: false, products: [] } })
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
      if (viewport.name === 'desktop') {
        const geometry = await page.evaluate(() => {
          const content = document.querySelector<HTMLElement>('[data-testid="shop-content"]')!
          const card = document.querySelector<HTMLElement>('[data-testid="shop-order-query-card"]')!
          const contentRect = content.getBoundingClientRect()
          const cardRect = card.getBoundingClientRect()
          return {
            leftOffset: cardRect.left - contentRect.left,
            rightOffset: contentRect.right - cardRect.right,
            topOffset: cardRect.top - contentRect.top,
            bottomOffset: contentRect.bottom - cardRect.bottom,
          }
        })

        expect(geometry.leftOffset).toBe(16)
        expect(geometry.rightOffset).toBe(16)
        expect(geometry.topOffset).toBe(16)
        expect(geometry.bottomOffset).toBe(16)
      }
      await queryPage.getByTestId('shop-order-forgot-password').click()
      await queryPage.locator('#shop-order-recovery-no').fill('ORDER-E2E')
      await queryPage.locator('#shop-order-recovery-email').fill('buyer@example.test')
      await queryPage.locator('form').evaluate(form => (form as HTMLFormElement).requestSubmit())
      await expect(queryPage.locator('#shop-order-recovery-code')).toBeVisible()
      await expect(page).not.toHaveURL(/buyer|generation-e2e/)
    })
  }
})
