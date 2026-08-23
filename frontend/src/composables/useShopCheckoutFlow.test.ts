/******************************************************************************
 *  File: frontend/src/composables/useShopCheckoutFlow.test.ts
 *  Description: Frontend module for useShopCheckoutFlow test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-19
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { reactive } from 'vue'
import { shopPathFromParams, useShopCheckoutFlow } from './useShopCheckoutFlow'
import { publicApi } from '@/lib/axios'

const route = reactive<{
  params: Record<string, string>
  query: Record<string, string>
}>({
  params: { shopKey: 'shop-key' },
  query: { product_id: 'month' },
})
const routerPush = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push: routerPush }),
}))

vi.mock('@/lib/axios', () => ({
  publicApi: { get: vi.fn(), post: vi.fn() },
}))

const mockedPublicGet = vi.mocked(publicApi.get)
const mockedPublicPost = vi.mocked(publicApi.post)

const product = {
  id: 'month',
  name: '月卡',
  type: 'time',
  price: 38,
  display_amount_minor: 3800,
  max_quantity_per_order: 3,
}

function mockCheckoutProducts(promotionEnabled = false): void {
  mockedPublicGet.mockResolvedValue({
    data: {
      checkout_available: true,
      promotion_enabled: promotionEnabled,
      products: [product],
    },
  })
}

function configureChannelResponse(): void {
  mockedPublicPost.mockImplementation(async (url) => {
    if (url === '/api/shop/channels') return { data: { channels: [{ id: 'channel-1', name: '微信支付' }] } }
    return { data: {} }
  })
}

describe('useShopCheckoutFlow promotion boundary', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    route.params = { shopKey: 'shop-key' }
    route.query = { product_id: 'month' }
    mockedPublicGet.mockResolvedValue({
      data: {
        checkout_available: true,
        promotion_enabled: false,
        products: [{ id: 'month', name: '月卡', type: 'time', price: 38, display_amount_minor: 3800 }],
      },
    })
    mockedPublicPost
      .mockResolvedValueOnce({ data: { channels: [{ id: 'channel-1', name: '微信支付' }] } })
      .mockResolvedValueOnce({ data: { order_no: 'ORD-1', shop_key: 'shop-key', order_token: 'token-1' } })
  })

  it('skips promotion quote requests and omits promotion fields from checkout payloads when disabled', async () => {
    const flow = useShopCheckoutFlow()
    await flushPromises()

    expect(flow.promotionEnabled.value).toBe(false)
    flow.updatePromotionCode('DISABLED20')
    expect(flow.promotionCode.value).toBe('')
    expect(mockedPublicPost.mock.calls.some(([url]) => url === '/api/shop/quote')).toBe(false)

    flow.email.value = 'buyer@example.com'
    flow.password.value = 'strong-pass-1'
    flow.channelID.value = 'channel-1'
    await flow.submit()

    const channelsRequest = mockedPublicPost.mock.calls.find(([url]) => url === '/api/shop/channels')
    const orderRequest = mockedPublicPost.mock.calls.find(([url]) => url === '/api/shop/orders')
    expect(channelsRequest?.[1]).not.toHaveProperty('quote_token')
    expect(orderRequest?.[1]).not.toHaveProperty('promotion_id')
    expect(orderRequest?.[1]).not.toHaveProperty('promotion_code')
    expect(routerPush).toHaveBeenCalledWith('/shop/shop-key/orders/ORD-1')
  })

  it('treats a missing promotion flag as disabled', async () => {
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        checkout_available: true,
        products: [{ id: 'month', name: '月卡', type: 'time', price: 38, display_amount_minor: 3800 }],
      },
    })

    const flow = useShopCheckoutFlow()
    await flushPromises()

    expect(flow.promotionEnabled.value).toBe(false)
    flow.updatePromotionCode('SHOULD-NOT-APPLY')
    expect(flow.promotionCode.value).toBe('')
    expect(mockedPublicPost.mock.calls.some(([url]) => url === '/api/shop/quote')).toBe(false)
  })

  it('applies a promotion quote after the first query-password character and submits it', async () => {
    mockCheckoutProducts(true)
    mockedPublicPost.mockReset()
    mockedPublicPost.mockImplementation(async (url) => {
      if (url === '/api/shop/channels') return { data: { channels: [{ id: 'channel-1', name: '微信支付' }] } }
      if (url === '/api/shop/quote') {
        return {
          data: {
            promotion_id: 'promo-1',
            quote_token: 'quote-1',
            display_amount_minor: 3000,
            price: 30,
            original_price: 38,
            has_discount: true,
            discount_rate: 0.79,
            currency: 'CNY',
          },
        }
      }
      if (url === '/api/shop/orders') return { data: { order_no: 'ORD-2', shop_key: 'shop-key', order_token: 'token-2' } }
      return { data: {} }
    })

    const flow = useShopCheckoutFlow()
    await flushPromises()
    flow.email.value = 'buyer@example.com'
    flow.channelID.value = 'channel-1'
    flow.updatePromotionCode('SAVE20')
    flow.updateQueryPassword('x')
    await flushPromises()

    expect(flow.promotionQuoteState.value).toBe('valid')
    expect(flow.product.value?.promotion_id).toBe('promo-1')
    expect(flow.checkoutDisplayAmount.value).toBe(30)
    expect(flow.promotionAmountDiscounted.value).toBe(true)
    expect(flow.promotionAmountTransitionKey.value).toBe(1)

    flow.updateQueryPassword('strong-pass')
    await flow.submit()
    expect(mockedPublicPost.mock.calls.find(([url]) => url === '/api/shop/orders')?.[1]).toMatchObject({
      promotion_id: 'promo-1',
      promotion_code: 'SAVE20',
      display_amount_minor: 3000,
    })
    expect(routerPush).toHaveBeenCalledWith('/shop/shop-key/orders/ORD-2')
  })

  it('invalidates a rejected promotion quote and restores the base product', async () => {
    mockCheckoutProducts(true)
    mockedPublicPost.mockReset()
    mockedPublicPost.mockImplementation(async (url) => {
      if (url === '/api/shop/channels') return { data: { channels: [{ id: 'channel-1', name: '微信支付' }] } }
      if (url === '/api/shop/quote') throw { response: { status: 400, data: { error: '代码不可用' } } }
      return { data: {} }
    })

    const flow = useShopCheckoutFlow()
    await flushPromises()
    flow.updatePromotionCode('BAD-CODE')
    flow.updateQueryPassword('x')
    await flushPromises()

    expect(flow.promotionQuoteState.value).toBe('invalid')
    expect(flow.promotionError.value).toBe('代码不可用')
    expect(flow.product.value?.display_amount_minor).toBe(3800)
    expect(flow.promotionCode.value).toBe('BAD-CODE')
  })

  it('requests and verifies a checkout challenge before retrying the order', async () => {
    mockCheckoutProducts()
    mockedPublicPost.mockReset()
    let orderAttempts = 0
    mockedPublicPost.mockImplementation(async (url) => {
      if (url === '/api/shop/channels') return { data: { channels: [{ id: 'channel-1', name: '微信支付' }] } }
      if (url === '/api/shop/orders') {
        orderAttempts += 1
        if (orderAttempts === 1) throw { response: { status: 403, data: { code: 'checkout_challenge_required' } } }
        return { data: { order_no: 'ORD-3', shop_key: 'shop-key', token: 'token-3' } }
      }
      if (url === '/api/shop/checkout-challenges') return { data: { challenge_id: 'challenge-1', image: 'data:image/png;base64,x', expires_in: 60 } }
      if (url === '/api/shop/checkout-challenges/verify') return { data: { checkout_pass: 'pass-1', expires_in: 120 } }
      return { data: {} }
    })

    const flow = useShopCheckoutFlow()
    await flushPromises()
    flow.email.value = 'buyer@example.com'
    flow.password.value = 'strong-pass'
    flow.channelID.value = 'channel-1'
    await flow.submit()
    await flushPromises()
    expect(flow.challenge.value?.challenge_id).toBe('challenge-1')
    expect(flow.error.value).toContain('图形验证')

    flow.challengeAnswer.value = 'ABCD'
    await flow.verifyChallenge()
    expect(flow.challenge.value).toBeNull()
    expect(routerPush).toHaveBeenCalledWith('/shop/shop-key/orders/ORD-3')
  })

  it('exposes stable shop paths and returns validation errors before submitting', async () => {
    expect(shopPathFromParams({ shop_key: 'key/one' }, 'points')).toBe('/shop/key%2Fone?filter=points')
    expect(shopPathFromParams({ app_id: 'app-1' }, 'time')).toBe('/shop?app_id=app-1&filter=time')
    expect(shopPathFromParams(null)).toBe('/shop')

    mockCheckoutProducts()
    configureChannelResponse()
    const flow = useShopCheckoutFlow()
    await flushPromises()
    flow.channelID.value = 'channel-1'
    await flow.submit()
    expect(flow.error.value).toBe('请输入有效的邮箱地址')
    expect(mockedPublicPost.mock.calls.some(([url]) => url === '/api/shop/orders')).toBe(false)
  })
})
