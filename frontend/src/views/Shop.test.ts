import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import Shop from './Shop.vue'
import { publicApi } from '@/lib/axios'

const route = reactive<{
  query: Record<string, string>
  params: Record<string, string>
}>({
  query: { app_id: 'shop-app' },
  params: {}
})
const push = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push })
}))

vi.mock('@/lib/axios', () => ({
  publicApi: {
    get: vi.fn(),
    post: vi.fn()
  }
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

const mockedPublicGet = vi.mocked(publicApi.get)
const mockedPublicPost = vi.mocked(publicApi.post)

const products = [
  {
    id: 'prod-month',
    name: '月卡套餐',
    description: '30 天授权',
    price: 68,
    original_price: 88,
    time_value: 30,
    points_value: 0,
    sold: 120,
    has_discount: true
  },
  {
    id: 'prod-points',
    name: '积分包',
    description: '可用于接口调用',
    price: 30,
    original_price: 30,
    time_value: 0,
    points_value: 300,
    sold: 36
  }
]

const channels = [
  { id: 'pay-alipay', code: 'alipay', name: '支付宝', latency_ms: 88, min_amount: '1.00', max_amount: '500.00', daily_limit: '100000.00' },
  { id: 'pay-wechat', code: 'wechat', name: '微信支付', latency_ms: 66, min_amount: '10.00', max_amount: '不限', daily_limit: '不限' }
]

const promotions = [
  {
    id: 'promo-1',
    name: '限时优惠',
    description: '满 50 可用',
    min_purchase: 50,
    discount_type: 'amount',
    discount_value: 10,
    end_at: '2026-05-18T11:30:00Z'
  }
]

function mockShopResponses() {
  mockedPublicGet.mockImplementation((url: string) => {
    if (url === '/shop/products?app_id=shop-app') {
      return Promise.resolve({ data: { app_name: 'HexLM 商城', products: structuredClone(products) } })
    }
    if (url === '/shop/channels?app_id=shop-app') {
      return Promise.resolve({ data: { channels: structuredClone(channels) } })
    }
    if (url === '/shop/promotions?app_id=shop-app') {
      return Promise.resolve({ data: { promotions: structuredClone(promotions) } })
    }
    if (url === '/shop/orders/ORDER-1') {
      return Promise.resolve({ data: { order_no: 'ORDER-1', status: 'paid', total_amount: 58 } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedPublicPost.mockResolvedValue({
    data: {
      order_no: 'ORDER-1',
      status: 'pending',
      total_amount: 58,
      qr_code: 'data:image/png;base64,QR'
    }
  })
}

async function mountShop() {
  const wrapper = mount(Shop, {
    attachTo: document.body
  })
  await flushPromises()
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

function cardByText(wrapper: ReturnType<typeof mount>, text: string) {
  const card = wrapper.findAll('[class*="cursor-pointer"]').find(item => item.text().includes(text))
  if (!card) {
    throw new Error(`Card not found: ${text}`)
  }
  return card
}

describe('Shop', () => {
  let locationHref = ''
  let alertSpy: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    vi.spyOn(Math, 'random').mockReturnValue(0.5)
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    vi.clearAllMocks()
    route.query = { app_id: 'shop-app' }
    route.params = {}
    locationHref = ''
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: {
        origin: 'https://HexLM.test',
        get href() {
          return locationHref
        },
        set href(value: string) {
          locationHref = value
        }
      }
    })
    alertSpy = vi.fn()
    vi.stubGlobal('alert', alertSpy)
    mockShopResponses()
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    document.body.innerHTML = ''
  })

  it('loads products channels promotions and selects defaults', async () => {
    const wrapper = await mountShop()

    expect(mockedPublicGet).toHaveBeenCalledWith('/shop/products?app_id=shop-app', { timeout: 15000 })
    expect(mockedPublicGet).toHaveBeenCalledWith('/shop/channels?app_id=shop-app', { timeout: 15000 })
    expect(mockedPublicGet).toHaveBeenCalledWith('/shop/promotions?app_id=shop-app', { timeout: 15000 })
    expect(wrapper.text()).toContain('HexLM 商城')
    expect(wrapper.text()).toContain('月卡套餐')
    expect(wrapper.text()).toContain('30 天授权')
    expect(wrapper.text()).toContain('¥68.00')
    expect(wrapper.text()).toContain('¥88.00')
    expect(wrapper.text()).toContain('30天')
    expect(wrapper.text()).toContain('已售 120 件')
    expect(wrapper.text()).toContain('积分包')
    expect(wrapper.text()).toContain('300积分')
    expect(wrapper.text()).toContain('限时优惠')
    expect(wrapper.text()).toContain('-¥10')
    expect(wrapper.text()).toContain('支付宝')
    expect(wrapper.text()).toContain('88ms')
    expect(wrapper.text()).toContain('单笔 1.00 - 500.00')
    expect(wrapper.text()).toContain('每日 100000.00')
    expect(wrapper.text()).toContain('微信支付')
    expect(buttonByText(wrapper, '立即购买').attributes('disabled')).toBeUndefined()

    await vi.advanceTimersByTimeAsync(1000)
    await flushPromises()

    expect(wrapper.text()).toContain('剩余 1时29分59秒')
  })

  it('clears countdown timer when unmounted', async () => {
    const wrapper = await mountShop()

    expect(vi.getTimerCount()).toBeGreaterThan(0)

    wrapper.unmount()

    expect(vi.getTimerCount()).toBe(0)
  })

  it('changes selected product and removes promotion when threshold does not match', async () => {
    const wrapper = await mountShop()

    await cardByText(wrapper, '积分包').trigger('click')

    expect(wrapper.text()).not.toContain('限时优惠')
  })

  it('shows missing app and empty product states', async () => {
    route.query = {}
    route.params = {}
    const missingWrapper = await mountShop()

    expect(mockedPublicGet).not.toHaveBeenCalled()
    expect(missingWrapper.text()).toContain('页面不存在')

    missingWrapper.unmount()
    mockShopResponses()
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/shop/products?app_id=shop-app') {
        return Promise.resolve({ data: { app_name: 'HexLM 商城', products: [] } })
      }
      if (url === '/shop/channels?app_id=shop-app') {
        return Promise.resolve({ data: { channels: [] } })
      }
      if (url === '/shop/promotions?app_id=shop-app') {
        return Promise.resolve({ data: { promotions: [] } })
      }
      return Promise.resolve({ data: {} })
    })
    route.query = { app_id: 'shop-app' }
    const emptyWrapper = await mountShop()

    expect(emptyWrapper.text()).toContain('暂无可购买的商品')
  })

  it('shows not found state when shop data request fails', async () => {
    mockedPublicGet.mockRejectedValueOnce({ response: { status: 404 } })

    const wrapper = await mountShop()

    expect(wrapper.text()).toContain('404')
    expect(wrapper.text()).toContain('页面不存在')
  })

  it('creates QR order opens dialog and routes after polling paid status', async () => {
    const wrapper = await mountShop()

    await buttonByText(wrapper, '立即购买').trigger('click')
    await flushPromises()

    expect(mockedPublicPost).toHaveBeenCalledWith('/shop/orders', {
      app_id: 'shop-app',
      product_id: 'prod-month',
      payment_code: 'pay-alipay',
      promotion_id: 'promo-1',
      return_url: 'https://HexLM.test/shop/result'
    }, { timeout: 15000 })
    expect(wrapper.text()).toContain('扫码支付')
    expect(wrapper.text()).toContain('订单金额:')
    expect(wrapper.get('img[alt="支付二维码"]').attributes('src')).toBe('data:image/png;base64,QR')

    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    expect(mockedPublicGet).toHaveBeenCalledWith('/shop/orders/ORDER-1', { timeout: 15000 })
    expect(push).toHaveBeenCalledWith({
      path: '/shop/result',
      query: { order_no: 'ORDER-1', status: 'success' }
    })
  })

  it('closes payment dialog and stops polling when order is cancelled', async () => {
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/shop/products?app_id=shop-app') {
        return Promise.resolve({ data: { app_name: 'HexLM 商城', products: structuredClone(products) } })
      }
      if (url === '/shop/channels?app_id=shop-app') {
        return Promise.resolve({ data: { channels: structuredClone(channels) } })
      }
      if (url === '/shop/promotions?app_id=shop-app') {
        return Promise.resolve({ data: { promotions: structuredClone(promotions) } })
      }
      if (url === '/shop/orders/ORDER-1') {
        return Promise.resolve({ data: { order_no: 'ORDER-1', status: 'cancelled', total_amount: 58 } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountShop()

    await buttonByText(wrapper, '立即购买').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('扫码支付')

    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    expect(mockedPublicGet).toHaveBeenCalledWith('/shop/orders/ORDER-1', { timeout: 15000 })
    expect(wrapper.text()).not.toContain('扫码支付')
    expect(push).not.toHaveBeenCalled()

    mockedPublicGet.mockClear()
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    expect(mockedPublicGet).not.toHaveBeenCalledWith('/shop/orders/ORDER-1', expect.anything())
  })

  it('keeps payment dialog open and continues polling when status query fails once', async () => {
    let orderPolls = 0
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/shop/products?app_id=shop-app') {
        return Promise.resolve({ data: { app_name: 'HexLM 商城', products: structuredClone(products) } })
      }
      if (url === '/shop/channels?app_id=shop-app') {
        return Promise.resolve({ data: { channels: structuredClone(channels) } })
      }
      if (url === '/shop/promotions?app_id=shop-app') {
        return Promise.resolve({ data: { promotions: structuredClone(promotions) } })
      }
      if (url === '/shop/orders/ORDER-1') {
        orderPolls += 1
        if (orderPolls === 1) {
          return Promise.reject(new Error('poll failed'))
        }
        return Promise.resolve({ data: { order_no: 'ORDER-1', status: 'paid', total_amount: 58 } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountShop()

    await buttonByText(wrapper, '立即购买').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('扫码支付')

    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    expect(console.error).toHaveBeenCalledWith('查询订单状态失败', expect.any(Error))
    expect(wrapper.text()).toContain('扫码支付')
    expect(push).not.toHaveBeenCalled()

    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    expect(push).toHaveBeenCalledWith({
      path: '/shop/result',
      query: { order_no: 'ORDER-1', status: 'success' }
    })
    expect(wrapper.text()).not.toContain('扫码支付')
  })

  it('redirects to h5 pay url when order returns pay_url', async () => {
    mockedPublicPost.mockResolvedValueOnce({
      data: {
        order_no: 'ORDER-H5',
        total_amount: 68,
        pay_url: 'https://pay.example.com/order'
      }
    })
    const wrapper = await mountShop()

    await buttonByText(wrapper, '立即购买').trigger('click')
    await flushPromises()

    expect(locationHref).toBe('https://pay.example.com/order')
  })

  it('alerts when order creation fails', async () => {
    mockedPublicPost.mockRejectedValueOnce({ response: { data: { message: '商品已下架' } } })
    const wrapper = await mountShop()

    await buttonByText(wrapper, '立即购买').trigger('click')
    await flushPromises()

    expect(alertSpy).toHaveBeenCalledWith('商品已下架')
    expect(wrapper.text()).not.toContain('扫码支付')
  })
})
