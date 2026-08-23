/******************************************************************************
 *  File: frontend/e2e/shop-checkout-challenge.spec.ts
 *  Description: Frontend module for shop-checkout-challenge spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-13
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test, type Page, type Route } from '@playwright/test'

const product = {
  id: 'product-e2e',
  name: '多件购买商品',
  type: 'time',
  price: 12.5,
  display_amount_minor: 1250,
  currency: 'CNY',
  description: '用于游客结账验证的测试商品',
  stock: 50,
  sold: 0,
  max_quantity_per_order: 2,
  checkout_available: true,
}

type OrderHandler = (route: Route, payload: Record<string, unknown>, attempt: number) => Promise<void> | void
type QuoteHandler = (route: Route, payload: Record<string, unknown>, attempt: number) => Promise<void> | void
type ChannelHandler = (route: Route, payload: Record<string, unknown>, attempt: number) => Promise<void> | void
type StorefrontOptions = {
  channels?: ChannelHandler
  products?: (route: Route, attempt: number) => Promise<void> | void
  quote?: QuoteHandler
}

const consoleErrors = new WeakMap<Page, string[]>()

test.beforeEach(({ page }) => {
  const errors: string[] = []
  consoleErrors.set(page, errors)
  page.on('console', message => {
    const expectedResponseError = /server responded with a status of (400|403|409|429|503)/.test(message.text())
    if (message.type() === 'error' && !expectedResponseError) errors.push(message.text())
  })
})

test.afterEach(({ page }) => {
  expect(consoleErrors.get(page)).toEqual([])
})

async function mockStorefront(page: Page, onOrder: OrderHandler, options: StorefrontOptions = {}): Promise<void> {
  let orderAttempt = 0
  let productsAttempt = 0
  let channelsAttempt = 0
  let quoteAttempt = 0
  await page.route('**/ping', route => route.fulfill({ json: { status: 'ok' } }))
  await page.route('**/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path === '/api/install/status') return route.fulfill({ json: { installed: true } })
    if (path === '/api/shop/precheck') return route.fulfill({ json: { available: true } })
    if (path === '/api/shop/products') {
      productsAttempt += 1
      if (options.products) return options.products(route, productsAttempt)
      return route.fulfill({ json: { checkout_available: true, products: [product] } })
    }
    if (path === '/api/shop/channels' && request.method() === 'POST') {
      channelsAttempt += 1
      if (options.channels) return options.channels(route, request.postDataJSON() as Record<string, unknown>, channelsAttempt)
      return route.fulfill({ json: { channels: [{ id: 'channel-e2e', name: '测试渠道', code: 'alipay' }] } })
    }
    if (path === '/api/shop/quote' && request.method() === 'POST') {
      quoteAttempt += 1
      if (options.quote) return options.quote(route, request.postDataJSON() as Record<string, unknown>, quoteAttempt)
      return route.fulfill({ status: 400, json: { code: 'promotion_code_invalid', error: '优惠代码无效或暂不可用' } })
    }
    if (path === '/api/shop/checkout-challenges') {
      return route.fulfill({
        json: {
          challenge_id: 'challenge-e2e',
          image: 'data:image/svg+xml,%3Csvg xmlns="http://www.w3.org/2000/svg" width="160" height="48"%3E%3C/svg%3E',
          expires_in: 60,
        },
      })
    }
    if (path === '/api/shop/checkout-challenges/verify') {
      expect(request.postDataJSON()).toEqual(expect.objectContaining({
        challenge_id: 'challenge-e2e',
        answer: 'ABCD',
        product_id: product.id,
        quantity: 2,
      }))
      return route.fulfill({ json: { checkout_pass: 'pass-e2e', expires_in: 60 } })
    }
    if (path === '/api/shop/orders' && request.method() === 'POST') {
      orderAttempt += 1
      return onOrder(route, request.postDataJSON() as Record<string, unknown>, orderAttempt)
    }
    if (path.startsWith('/api/shop/orders/') && request.method() === 'GET') {
      expect(request.headers().authorization).toBe('Bearer token-e2e')
      return route.fulfill({ json: { order_no: path.split('/').at(-1), status: 'pending', payment_init_status: 'pending' } })
    }
    return route.fulfill({ json: {} })
  })
}

async function isInlineCheckout(page: Page): Promise<boolean> {
  return page.evaluate(() => window.innerWidth >= 1279)
}

async function fillCheckout(page: Page, quantity: string): Promise<void> {
  await page.getByTestId('shop-product-buy').click()
  const usesInlineCheckout = await isInlineCheckout(page)
  if (usesInlineCheckout) {
    await expect(page).toHaveURL(/\/shop\/e2e-key\?product_id=/)
    await expect(page.getByTestId('shop-checkout-page')).toHaveCount(0)
  } else {
    await expect(page).toHaveURL(/\/shop\/checkout\?/)
    await expect(page.getByTestId('shop-checkout-page')).toBeVisible()
  }
  await expect(page.getByTestId('shop-checkout-card')).toBeVisible()
  await expect(page.getByTestId('shop-checkout-form')).toBeVisible()
  await page.locator('#shop-checkout-quantity').fill(quantity)
  await page.locator('#shop-checkout-email').fill('buyer@example.test')
  await page.locator('#shop-checkout-password').fill('query-password')
}

function expectCheckoutPayload(payload: Record<string, unknown>): void {
  expect(payload).toEqual(expect.objectContaining({
    product_id: product.id,
    quantity: 2,
    display_amount_minor: 2500,
  }))
}

function fulfillOrder(route: Route, orderNo: string): Promise<void> {
  return route.fulfill({ json: { order_no: orderNo, total_amount: '25.00', status: 'pending', order_token: 'token-e2e' } })
}

test('navigates to the result page after a normal multi-quantity guest checkout', async ({ page }) => {
  await mockStorefront(page, (route, payload, attempt) => {
    expect(attempt).toBe(1)
    expectCheckoutPayload(payload)
    expect(payload.checkout_pass).toBeFalsy()
    return fulfillOrder(route, 'ORDER-NORMAL')
  })
  await page.goto('/shop/e2e-key')
  await fillCheckout(page, '2')
  await page.getByTestId('shop-checkout-submit').click()
  await expect(page).toHaveURL('/shop/e2e-key/orders/ORDER-NORMAL')
  await expect(page.getByTestId('shop-result-page')).toBeVisible()
  expect(page.url()).not.toContain('buyer@example.test')
  expect(page.url()).not.toContain('query-password')
})

test('uses the standalone checkout page below the wide desktop breakpoint', async ({ page }) => {
  await page.setViewportSize({ width: 1024, height: 768 })
  await mockStorefront(page, () => {
    throw new Error('this layout test must not create an order')
  })
  await page.goto('/shop/e2e-key')
  await fillCheckout(page, '1')
  await expect(page).toHaveURL(/\/shop\/checkout\?/)
  await expect(page.getByTestId('shop-checkout-page')).toBeVisible()
  await expect(page.getByTestId('shop-checkout-card')).toBeVisible()
  await expect(page.getByTestId('shop-page')).toHaveCount(0)
})

test('quotes a promotion on the first query-password character and submits directly', async ({ page }) => {
	let quoteRequests = 0
  await mockStorefront(page, (route, payload, attempt) => {
    expect(attempt).toBe(1)
    expect(payload.promotion_code).toBe('WELCOME10')
    expect(payload.display_amount_minor).toBe(1000)
    return fulfillOrder(route, 'ORDER-COUPON')
  }, {
    quote: (route, payload, attempt) => {
		quoteRequests += 1
      expect(attempt).toBe(1)
      expect(payload).toEqual(expect.objectContaining({
        product_id: product.id,
        quantity: 1,
        promotion_code: 'WELCOME10',
      }))
      return route.fulfill({
        json: {
          promotion_id: 'promotion-e2e',
			quote_token: 'quote-token-e2e',
          display_amount_minor: 1000,
          currency: 'CNY',
          price: 10,
          original_price: 12.5,
          has_discount: true,
          discount_rate: 0.2,
        },
      })
    },
		channels: (route, payload, attempt) => {
			expect(route.request().method()).toBe('POST')
			if (attempt === 1) return route.fulfill({ json: { channels: [{ id: 'channel-e2e', name: '测试渠道', code: 'alipay' }] } })
			expect(payload).toEqual(expect.objectContaining({ product_id: product.id, quantity: 1, quote_token: 'quote-token-e2e' }))
			expect(payload.promotion_code).toBeUndefined()
			return route.fulfill({ json: { channels: [{ id: 'channel-e2e-discounted', name: '折后测试渠道', code: 'alipay' }] } })
		},
  })
  await page.goto('/shop/e2e-key')
  await fillCheckout(page, '1')
  const promotionInput = page.locator('#shop-checkout-promotion-code')
  await promotionInput.fill('WELCOME10')
  await promotionInput.press('Enter')
  expect(quoteRequests).toBe(0)
  await expect(page.getByRole('button', { name: '应用' })).toHaveCount(0)
	  await expect(page.getByRole('button', { name: '清除优惠代码' })).toHaveCount(0)
	await expect(page.getByRole('button', { name: '确认优惠并继续' })).toHaveCount(0)
	await expect(page.getByTestId('shop-checkout-submit')).toContainText('提交订单')
  expect(page.url()).not.toContain('WELCOME10')
  const persistedValues = await page.evaluate(() => [...Object.values(localStorage), ...Object.values(sessionStorage)].join('\n'))
  expect(persistedValues).not.toContain('WELCOME10')
	const passwordInput = page.locator('#shop-checkout-password')
	await passwordInput.fill('')
	await passwordInput.fill('q')
  await expect(page.getByTestId('shop-checkout-total')).toContainText('10.00')
  await expect(page.locator('.shop-promotion-progress--valid')).toBeVisible()
	await expect(page.getByTestId('shop-checkout-total')).toHaveClass(/text-orange-500/)
  await expect(page.locator('[aria-label="正在校验优惠代码"]')).toHaveCount(0)
  expect(quoteRequests).toBe(1)
	await passwordInput.fill('query-password')
	expect(quoteRequests).toBe(1)
	await page.getByTestId('shop-checkout-submit').click()
	await expect(page).toHaveURL('/shop/e2e-key/orders/ORDER-COUPON')
})

test('shows a stable progress line while the explicit promotion quote is pending', async ({ page }) => {
  let resolveQuote: (() => void) | undefined
  let startQuote: (() => void) | undefined
  const quoteStarted = new Promise<void>(resolve => { startQuote = resolve })
  const quote = new Promise<void>(resolve => { resolveQuote = resolve })

  await mockStorefront(page, () => {
    throw new Error('this checkout must not create an order')
  }, {
    quote: async route => {
      startQuote?.()
      await quote
      return route.fulfill({ json: {
        promotion_id: 'promotion-e2e',
        quote_token: 'quote-token-e2e',
        display_amount_minor: 1000,
        currency: 'CNY',
        price: 10,
        original_price: 12.5,
        has_discount: true,
        discount_rate: 0.2,
      } })
		},
  })
  await page.goto('/shop/e2e-key')
  await fillCheckout(page, '1')
  await page.locator('#shop-checkout-promotion-code').fill('WELCOME10')
	await page.locator('#shop-checkout-password').fill('')
	await page.locator('#shop-checkout-password').fill('q')
  await quoteStarted
  await expect(page.locator('.shop-promotion-progress--pending')).toBeVisible()
  await expect(page.getByTestId('shop-checkout-submit')).toBeDisabled()
  await expect(page.locator('[aria-label="正在校验优惠代码"]')).toHaveCount(0)
  resolveQuote?.()
  await expect(page.getByTestId('shop-checkout-total')).toContainText('10.00')
  await expect(page.locator('.shop-promotion-progress--valid')).toBeVisible()
})

test('re-arms promotion validation only after the password is cleared for a new code', async ({ page }) => {
  let quoteRequests = 0
  await mockStorefront(page, () => {
    throw new Error('this validation test must not create an order')
  }, {
    quote: (route, payload, attempt) => {
      quoteRequests += 1
      expect(attempt).toBe(quoteRequests)
      return route.fulfill({
        json: {
          promotion_id: `promotion-e2e-${quoteRequests}`,
          quote_token: `quote-token-e2e-${quoteRequests}`,
          display_amount_minor: quoteRequests === 1 ? 1000 : 900,
          currency: 'CNY',
          price: quoteRequests === 1 ? 10 : 9,
          original_price: 12.5,
          has_discount: true,
          discount_rate: quoteRequests === 1 ? 0.2 : 0.28,
        },
      })
    },
  })
  await page.goto('/shop/e2e-key')
  await fillCheckout(page, '1')

  const promotionInput = page.locator('#shop-checkout-promotion-code')
  const passwordInput = page.locator('#shop-checkout-password')
  await promotionInput.fill('WELCOME10')
  await passwordInput.fill('')
  await passwordInput.fill('q')
  await expect(page.getByTestId('shop-checkout-total')).toContainText('10.00')
  expect(quoteRequests).toBe(1)

  await promotionInput.fill('WELCOME20')
  await expect(page.getByTestId('shop-checkout-total')).toContainText('12.50')
  expect(quoteRequests).toBe(1)
  await passwordInput.fill('')
  await passwordInput.fill('z')
  await expect(page.getByTestId('shop-checkout-total')).toContainText('9.00')
  expect(quoteRequests).toBe(2)
})

for (const scenario of [
  { name: 'invalid', code: 'NOPE', responseCode: 'promotion_quote_rejected', status: 400 },
  { name: 'rate limited', code: 'TOO-MANY', responseCode: 'promotion_quote_rate_limited', status: 429 },
] as const) {
  test(`keeps the base amount and shows a red line when a ${scenario.name} promotion quote is rejected`, async ({ page }) => {
    await mockStorefront(page, () => {
      throw new Error('an invalid coupon must not create an order')
    }, {
      quote: route => route.fulfill({
        status: scenario.status,
        json: { code: scenario.responseCode, error: '优惠代码无效或暂不可用' },
      }),
    })
    await page.goto('/shop/e2e-key')
    await fillCheckout(page, '1')
    await page.locator('#shop-checkout-promotion-code').fill(scenario.code)
	await page.locator('#shop-checkout-password').fill('')
    const promotionError = page.getByTestId('shop-checkout-promotion-error')
    const promotionInput = page.locator('#shop-checkout-promotion-code')
    await expect(promotionError).toHaveCount(0)
	await page.locator('#shop-checkout-password').fill('q')
    await expect(promotionError).toContainText('优惠代码无效或暂不可用')
    const [errorBox, inputBox] = await Promise.all([promotionError.boundingBox(), promotionInput.boundingBox()])
    if (!errorBox || !inputBox) throw new Error('expected promotion error and input bounds')
    expect(errorBox.x + errorBox.width).toBeCloseTo(inputBox.x + inputBox.width, 1)
    expect(errorBox.y + errorBox.height).toBeLessThanOrEqual(inputBox.y)
    await expect(page.getByTestId('shop-checkout-total')).toContainText('12.50')
	await expect(page.getByTestId('shop-checkout-total')).not.toHaveClass(/text-orange-500/)
    const progressLine = page.locator('.shop-promotion-progress--invalid')
    await expect(progressLine).toBeVisible()
    const progressBox = await progressLine.boundingBox()
    if (!progressBox) throw new Error('expected promotion progress line bounds')
    expect(progressBox.height).toBeLessThanOrEqual(1.5)
    expect(progressBox.x).toBeGreaterThan(inputBox.x)
    expect(progressBox.x + progressBox.width).toBeLessThan(inputBox.x + inputBox.width)
  })
}

test('updates the inline checkout card when a different product is selected', async ({ page }) => {
  await page.setViewportSize({ width: 1600, height: 900 })
  const secondProduct = { ...product, id: 'product-e2e-second', name: '第二个商品', price: 20, display_amount_minor: 2000 }
  await mockStorefront(page, () => {
    throw new Error('switching products must not create an order')
  }, {
    products: route => route.fulfill({ json: { checkout_available: true, products: [product, secondProduct] } }),
  })
  await page.goto('/shop/e2e-key')
  await expect(page.getByTestId('shop-products-grid')).toBeVisible({ timeout: 15000 })
  await expect(page.getByTestId('shop-product-buy')).toHaveCount(2)
  await page.getByTestId('shop-product-buy').nth(0).click()
  await expect(page.getByTestId('shop-checkout-cart-product-name')).toHaveText(product.name)
  await page.evaluate(() => {
    const total = document.querySelector<HTMLElement>('[data-testid="shop-checkout-total"]')
    if (!total) throw new Error('checkout total is unavailable')
    document.documentElement.dataset.shopCheckoutAmountRolled = 'false'
    const marksAmountRoll = (element: Element): boolean => element.classList.contains('shop-total-roll-enter-active')
    const observer = new MutationObserver(records => {
      for (const record of records) {
        if (record.type === 'attributes' && marksAmountRoll(record.target)) document.documentElement.dataset.shopCheckoutAmountRolled = 'true'
        for (const node of record.addedNodes) {
          if (node instanceof Element && marksAmountRoll(node)) document.documentElement.dataset.shopCheckoutAmountRolled = 'true'
        }
      }
    })
    observer.observe(total, { attributes: true, attributeFilter: ['class'], childList: true, subtree: true })
  })
  await page.getByTestId('shop-product-buy').nth(1).click()
  await expect(page).toHaveURL(/product_id=product-e2e-second/)
  await expect(page.getByTestId('shop-checkout-cart-product-name')).toHaveText(secondProduct.name)
  await expect(page.getByTestId('shop-checkout-total')).toContainText('20.00')
  await expect(page.locator('html')).toHaveAttribute('data-shop-checkout-amount-rolled', 'true')
})

test('enforces the per-order quantity maximum before creating an order', async ({ page }) => {
  await mockStorefront(page, () => {
    throw new Error('an invalid client quantity must not reach the order API')
  })
  await page.goto('/shop/e2e-key')
  await fillCheckout(page, '3')
  const quantityInput = page.locator('#shop-checkout-quantity')
  await expect(quantityInput).toHaveAttribute('max', '2')
  await page.getByTestId('shop-checkout-submit').click()
  await expect(page.getByTestId('shop-checkout-error')).toContainText('购买数量超过商品单笔上限')
})

test('surfaces a recoverable rate-limit response without showing a challenge', async ({ page }) => {
  await mockStorefront(page, (route, payload, attempt) => {
    expect(attempt).toBe(1)
    expectCheckoutPayload(payload)
    return route.fulfill({
      status: 429,
      headers: { 'Retry-After': '30' },
      json: { code: 'checkout_rate_limited', error: '下单请求过于频繁，请稍后重试' },
    })
  })
  await page.goto('/shop/e2e-key')
  await fillCheckout(page, '2')
  await page.getByTestId('shop-checkout-submit').click()
  await expect(page.getByTestId('shop-checkout-error')).toContainText('下单请求过于频繁，请稍后重试')
  await expect(page.getByTestId('shop-checkout-challenge')).toHaveCount(0)
  await expect(page.locator('#shop-checkout-email')).toHaveValue('buyer@example.test')
})

test('obtains a scoped pass after a challenge and retries the original quantity once', async ({ page }) => {
  await mockStorefront(page, (route, payload, attempt) => {
    expectCheckoutPayload(payload)
    if (attempt === 1) return route.fulfill({ status: 403, json: { code: 'checkout_challenge_required', message: '请完成验证' } })
    expect(attempt).toBe(2)
    expect(payload.checkout_pass).toBe('pass-e2e')
    return fulfillOrder(route, 'ORDER-CHALLENGE')
  })
  await page.goto('/shop/e2e-key')
  await fillCheckout(page, '2')
  await page.getByTestId('shop-checkout-submit').click()
  const challenge = page.getByTestId('shop-checkout-challenge')
  await expect(challenge).toBeVisible()
  await expect(page.getByTestId('shop-checkout-error')).toContainText('请完成图形验证后继续下单')
  await challenge.locator('#shop-checkout-challenge-answer').fill('ABCD')
  await challenge.getByRole('button', { name: '验证并继续' }).click()
  await expect(page).toHaveURL('/shop/e2e-key/orders/ORDER-CHALLENGE')
})

test('refreshes the server quote in place and preserves completed fields', async ({ page }) => {
  await mockStorefront(page, (route, _payload, attempt) => {
    expect(attempt).toBe(1)
    return route.fulfill({ status: 409, json: { code: 'price_changed', display_amount_minor: 1400, currency: 'CNY' } })
  }, {
    products: (route, attempt) => route.fulfill({
      json: {
        checkout_available: true,
        products: [{ ...product, price: attempt >= 3 ? 14 : product.price, display_amount_minor: attempt >= 3 ? 1400 : product.display_amount_minor }],
      },
    }),
  })
  await page.goto('/shop/e2e-key')
  await fillCheckout(page, '2')
  await page.getByTestId('shop-checkout-submit').click()
  await expect(page.getByTestId('shop-checkout-error')).toContainText('商品价格已变化，已刷新最新报价')
  await expect(page.getByTestId('shop-checkout-total')).toContainText('28.00')
  await expect(page.locator('#shop-checkout-email')).toHaveValue('buyer@example.test')
})

test('keeps the visitor on the checkout page when channels are unavailable', async ({ page }) => {
  await mockStorefront(page, () => {
    throw new Error('an unavailable channel must prevent order creation')
  }, {
    channels: route => route.fulfill({ status: 503, json: { error: '渠道服务不可用' } }),
  })
  await page.goto('/shop/e2e-key')
  await page.getByTestId('shop-product-buy').click()
  await expect(page.getByTestId('shop-checkout-channels-error')).toContainText('支付方式暂时不可用')
  await page.locator('#shop-checkout-email').fill('buyer@example.test')
  await expect(page.locator('#shop-checkout-email')).toHaveValue('buyer@example.test')
  if (await isInlineCheckout(page)) {
    await expect(page).toHaveURL(/\/shop\/e2e-key\?product_id=/)
  } else {
    await expect(page).toHaveURL(/\/shop\/checkout/)
  }
})

test('rebuilds checkout context after refresh and returns to the storefront with browser back', async ({ page }) => {
  await mockStorefront(page, () => {
    throw new Error('refresh must not create an order')
  })
  await page.goto('/shop/e2e-key')
  await fillCheckout(page, '1')
  const persistedValues = await page.evaluate(() => [
    ...Object.values(localStorage),
    ...Object.values(sessionStorage),
  ].join('\n'))
  expect(persistedValues).not.toContain('buyer@example.test')
  expect(persistedValues).not.toContain('query-password')
  await page.reload()
  const usesInlineCheckout = await isInlineCheckout(page)
  if (usesInlineCheckout) {
    await expect(page.getByTestId('shop-checkout-page')).toHaveCount(0)
  } else {
    await expect(page.getByTestId('shop-checkout-page')).toBeVisible()
  }
  await expect(page.getByTestId('shop-checkout-card')).toBeVisible()
  await expect(page.locator('#shop-checkout-email')).toHaveValue('')
  await expect(page.locator('#shop-checkout-password')).toHaveValue('')
  await page.goBack()
  await expect(page.getByTestId('shop-page')).toBeVisible()
  await expect(page.getByTestId('shop-products-grid')).toBeVisible()
})
