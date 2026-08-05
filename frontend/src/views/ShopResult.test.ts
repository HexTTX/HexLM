import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import ShopResult from './ShopResult.vue'
import { publicApi } from '@/lib/axios'

const route = reactive<{
  query: Record<string, string>
}>({
  query: { order_no: 'ORDER-1', app_id: 'shop-app' }
})
const push = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push })
}))

vi.mock('@/lib/axios', () => ({
  publicApi: {
    get: vi.fn()
  }
}))

const mockedPublicGet = vi.mocked(publicApi.get)

function mockOrder(status: 'pending' | 'paid' | 'completed' | 'cancelled' = 'paid') {
  mockedPublicGet.mockResolvedValue({
    data: {
      order_no: 'ORDER-1',
      product_name: '月卡套餐',
      total_amount: 68,
      status
    }
  })
}

async function mountShopResult() {
  const wrapper = mount(ShopResult)
  await flushPromises()
  return wrapper
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

describe('ShopResult', () => {
  let appearanceStorage: Map<string, string>

  beforeEach(() => {
    vi.spyOn(Math, 'random').mockReturnValue(0.5)
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    vi.clearAllMocks()
    route.query = { order_no: 'ORDER-1', app_id: 'shop-app' }
    appearanceStorage = new Map()
    vi.stubGlobal('localStorage', {
      getItem: vi.fn((key: string) => appearanceStorage.get(key) ?? null),
      setItem: vi.fn((key: string, value: string) => appearanceStorage.set(key, value)),
      removeItem: vi.fn((key: string) => appearanceStorage.delete(key)),
      clear: vi.fn(() => appearanceStorage.clear()),
      key: vi.fn((index: number) => Array.from(appearanceStorage.keys())[index] ?? null),
      get length() {
        return appearanceStorage.size
      }
    })
    mockOrder('paid')
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('loads paid order and renders success result with order details', async () => {
    const wrapper = await mountShopResult()

    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/orders/ORDER-1')
    expect(wrapper.text()).toContain('支付成功')
    expect(wrapper.text()).toContain('您的订单已支付成功，商品已自动发放')
    expect(wrapper.text()).toContain('商品名称')
    expect(wrapper.text()).toContain('月卡套餐')
    expect(wrapper.text()).toContain('订单金额')
    expect(wrapper.text()).toContain('¥68')
    expect(wrapper.text()).toContain('订单号')
    expect(wrapper.text()).toContain('ORDER-1')
  })

  it('applies the admin-shop appearance state to the result root', async () => {
    appearanceStorage.set('hexlm-appearance:admin-shop', JSON.stringify({ visualStyle: 'simple' }))

    const wrapper = await mountShopResult()

    expect(wrapper.get('[data-testid="shop-result-page"]').classes()).toContain('app-shell')
    expect(document.documentElement.dataset.appearanceStyle).toBe('simple')
    expect(wrapper.find('.shop-visual-backdrop').exists()).toBe(true)
    expect(wrapper.find('.shop-visual-decorations').exists()).toBe(true)
  })

  it('treats status query success as success even without completed order status', async () => {
    route.query = { order_no: 'ORDER-1', status: 'success' }
    mockOrder('pending')

    const wrapper = await mountShopResult()

    expect(wrapper.text()).toContain('支付成功')
    expect(wrapper.text()).not.toContain('等待支付')
  })

  it('keeps success result when status query is success but order request fails', async () => {
    route.query = { order_no: 'ORDER-1', status: 'success', app_id: 'shop-app' }
    mockedPublicGet.mockRejectedValueOnce(new Error('network error'))

    const wrapper = await mountShopResult()

    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/orders/ORDER-1')
    expect(console.error).toHaveBeenCalledWith('获取订单信息失败', expect.any(Error))
    expect(wrapper.text()).toContain('支付成功')
    expect(wrapper.text()).toContain('您的订单已支付成功，商品已自动发放')
    expect(wrapper.text()).not.toContain('支付失败')
    expect(wrapper.text()).not.toContain('等待支付')

    await buttonByText(wrapper, '继续购买').trigger('click')

    expect(push).toHaveBeenCalledWith('/shop')
  })

  it('renders pending result and returns to shop', async () => {
    mockOrder('pending')
    const wrapper = await mountShopResult()

    expect(wrapper.text()).toContain('等待支付')
    expect(wrapper.text()).toContain('订单已创建，请尽快完成支付')
    expect(wrapper.text()).toContain('¥68')

    await buttonByText(wrapper, '重新购买').trigger('click')

    expect(push).toHaveBeenCalledWith('/shop')
  })

  it('renders failed result for cancelled order and supports navigation buttons', async () => {
    mockOrder('cancelled')
    const wrapper = await mountShopResult()

    expect(wrapper.text()).toContain('支付失败')
    expect(wrapper.text()).toContain('支付遇到问题，请重新尝试')

    await buttonByText(wrapper, '返回首页').trigger('click')
    expect(push).toHaveBeenCalledWith('/')

    await buttonByText(wrapper, '重新购买').trigger('click')
    expect(push).toHaveBeenCalledWith('/shop')
  })

  it('does not request order without order number and falls back to failed state', async () => {
    route.query = {}

    const wrapper = await mountShopResult()

    expect(mockedPublicGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('支付失败')

    await buttonByText(wrapper, '重新购买').trigger('click')
    expect(push).toHaveBeenCalledWith('/shop')
  })

  it('falls back to failed state when order request fails', async () => {
    mockedPublicGet.mockRejectedValueOnce(new Error('network error'))

    const wrapper = await mountShopResult()

    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/orders/ORDER-1')
    expect(wrapper.text()).toContain('支付失败')
    expect(wrapper.text()).toContain('支付遇到问题，请重新尝试')
  })
})
