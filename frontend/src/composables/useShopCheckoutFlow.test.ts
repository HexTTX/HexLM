import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { reactive } from 'vue'
import { useShopCheckoutFlow } from './useShopCheckoutFlow'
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
})
