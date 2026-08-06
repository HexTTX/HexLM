import { readFileSync } from 'node:fs'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import Shop from './Shop.vue'
import { publicApi } from '@/lib/axios'

const route = reactive<{
  query: Record<string, string>
  params: Record<string, string>
}>({
  query: {},
  params: { shopKey: 'shop-key' }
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
    if (url === '/api/shop/products?shop_key=shop-key') {
      return Promise.resolve({ data: { app_name: 'HexLM 商城', products: structuredClone(products) } })
    }
    if (url === '/api/shop/channels?shop_key=shop-key') {
      return Promise.resolve({ data: { channels: structuredClone(channels) } })
    }
    if (url === '/api/shop/promotions?shop_key=shop-key') {
      return Promise.resolve({ data: { promotions: structuredClone(promotions) } })
    }
    if (url === '/api/shop/orders/ORDER-1') {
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
  let appearanceStorage: Map<string, string>

  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    vi.spyOn(Math, 'random').mockReturnValue(0.5)
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    vi.clearAllMocks()
    route.query = {}
    route.params = { shopKey: 'shop-key' }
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

    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/products?shop_key=shop-key', { timeout: 15000 })
    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/channels?shop_key=shop-key', { timeout: 15000 })
    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/promotions?shop_key=shop-key', { timeout: 15000 })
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

  it('uses compact product and payment selection layouts on mobile', async () => {
    const wrapper = await mountShop()

    expect(wrapper.get('[data-testid="shop-products"]').classes()).toEqual(expect.arrayContaining(['grid-cols-1', 'md:grid-cols-3']))
    expect(wrapper.get('[data-testid="shop-product-card"]').classes()).toContain('min-w-0')
    expect(wrapper.get('[data-testid="shop-product-card-content"]').classes()).toEqual(expect.arrayContaining(['p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="shop-product-summary-row"]').classes()).toEqual(expect.arrayContaining(['flex', 'justify-between', 'md:block']))
    expect(wrapper.get('[data-testid="shop-product-description"]').classes()).toEqual(expect.arrayContaining(['line-clamp-1', 'md:line-clamp-2']))
    expect(wrapper.get('[data-testid="shop-product-meta-row"]').classes()).toEqual(expect.arrayContaining(['flex', 'justify-between']))

    expect(wrapper.get('[data-testid="shop-payment-channels"]').classes()).toEqual(expect.arrayContaining(['grid', 'grid-cols-2', 'md:flex']))
    expect(wrapper.get('[data-testid="shop-payment-channel-card"]').classes()).toEqual(expect.arrayContaining(['min-w-0', 'md:min-w-[140px]']))
  })

  it('applies the admin-shop appearance state to the shop root', async () => {
    appearanceStorage.set('hexlm-appearance:admin-shop', JSON.stringify({ visualStyle: 'simple' }))

    const wrapper = await mountShop()

    expect(wrapper.get('[data-testid="shop-page"]').classes()).toContain('app-shell')
    expect(document.documentElement.dataset.appearanceStyle).toBe('simple')
    expect(wrapper.find('.shop-visual-backdrop').exists()).toBe(true)
    expect(wrapper.find('.shop-visual-decorations').exists()).toBe(true)
  })

  it('uses bounded deterministic visual decorations beneath shop content', async () => {
    const wrapper = await mountShop()
    const backdrop = wrapper.get('.shop-visual-backdrop')
    const decorations = wrapper.get('.shop-visual-decorations')
    const source = readFileSync('src/views/Shop.vue', 'utf8')

    expect(backdrop.attributes('aria-hidden')).toBe('true')
    expect(backdrop.classes()).toEqual(expect.arrayContaining([
      'absolute',
      'inset-0',
      'z-0',
      'pointer-events-none',
    ]))
    expect(decorations.attributes('aria-hidden')).toBe('true')
    expect(decorations.classes()).toEqual(expect.arrayContaining([
      'absolute',
      'inset-0',
      'z-0',
      'pointer-events-none',
    ]))
    expect(decorations.findAll('[data-testid="shop-visual-mark"]')).toHaveLength(3)
    expect(decorations.findAll('svg')).toHaveLength(0)
    expect(wrapper.find('[data-testid="shop-page"] > .relative.z-10').exists()).toBe(true)
    expect(source).not.toContain('Math.random')
    expect(source).not.toContain('v-for="shape in shapes"')
    expect(source).toContain('@media (prefers-reduced-motion: reduce)')
    const reducedMotionSource = source.slice(source.indexOf('@media (prefers-reduced-motion: reduce)'))
    expect(reducedMotionSource).toContain('.shop-visual-decorations,')
    expect(source).toContain('animation: none;')
    expect(reducedMotionSource).toContain('transition: none;')
  })

  it('uses a full-width mobile payment option when only one channel is available', async () => {
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/api/shop/products?shop_key=shop-key') {
        return Promise.resolve({ data: { app_name: 'HexLM 商城', products: structuredClone(products) } })
      }
      if (url === '/api/shop/channels?shop_key=shop-key') {
        return Promise.resolve({ data: { channels: [structuredClone(channels[0])] } })
      }
      if (url === '/api/shop/promotions?shop_key=shop-key') {
        return Promise.resolve({ data: { promotions: [] } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountShop()

    const paymentChannels = wrapper.get('[data-testid="shop-payment-channels"]')
    expect(paymentChannels.classes()).toContain('grid-cols-1')
    expect(paymentChannels.classes()).not.toContain('grid-cols-2')
  })

  it('renders products returned for a newly created shop key', async () => {
    route.params = { shopKey: 'new-shop-key' }
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/api/shop/products?shop_key=new-shop-key') {
        return Promise.resolve({ data: { app_name: 'Demo', products: [{ ...products[0], id: 'prod-new', name: 'xxxx' }] } })
      }
      if (url === '/api/shop/channels?shop_key=new-shop-key') {
        return Promise.resolve({ data: { channels: [] } })
      }
      if (url === '/api/shop/promotions?shop_key=new-shop-key') {
        return Promise.resolve({ data: { promotions: [] } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountShop()

    expect(wrapper.text()).toContain('xxxx')
    expect(wrapper.text()).not.toContain('暂无可购买的商品')
    expect(wrapper.text()).toContain('暂无可用支付方式')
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
      if (url === '/api/shop/products?shop_key=shop-key') {
        return Promise.resolve({ data: { app_name: 'HexLM 商城', products: [] } })
      }
      if (url === '/api/shop/channels?shop_key=shop-key') {
        return Promise.resolve({ data: { channels: [] } })
      }
      if (url === '/api/shop/promotions?shop_key=shop-key') {
        return Promise.resolve({ data: { promotions: [] } })
      }
      return Promise.resolve({ data: {} })
    })
    route.params = { shopKey: 'shop-key' }
    const emptyWrapper = await mountShop()

    expect(emptyWrapper.text()).toContain('暂无可购买的商品')
  })

  it('keeps products visible and disables purchase when no payment channel is available', async () => {
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/api/shop/products?shop_key=shop-key') {
        return Promise.resolve({ data: { app_name: 'HexLM 商城', products: structuredClone(products) } })
      }
      if (url === '/api/shop/channels?shop_key=shop-key') {
        return Promise.resolve({ data: { channels: [] } })
      }
      if (url === '/api/shop/promotions?shop_key=shop-key') {
        return Promise.resolve({ data: { promotions: [] } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountShop()

    expect(wrapper.text()).toContain('月卡套餐')
    expect(wrapper.text()).toContain('暂无可用支付方式')
    expect(wrapper.text()).toContain('请联系管理员启用支付渠道后再购买。')
    expect(buttonByText(wrapper, '暂无可用支付方式').attributes('disabled')).toBeDefined()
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

    expect(mockedPublicPost).toHaveBeenCalledWith('/api/shop/orders', {
      shop_key: 'shop-key',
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

    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/orders/ORDER-1', { timeout: 15000 })
    expect(push).toHaveBeenCalledWith({
      path: '/shop/result',
      query: { order_no: 'ORDER-1', status: 'success' }
    })
  })

  it('closes payment dialog and stops polling when order is cancelled', async () => {
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/api/shop/products?shop_key=shop-key') {
        return Promise.resolve({ data: { app_name: 'HexLM 商城', products: structuredClone(products) } })
      }
      if (url === '/api/shop/channels?shop_key=shop-key') {
        return Promise.resolve({ data: { channels: structuredClone(channels) } })
      }
      if (url === '/api/shop/promotions?shop_key=shop-key') {
        return Promise.resolve({ data: { promotions: structuredClone(promotions) } })
      }
      if (url === '/api/shop/orders/ORDER-1') {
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

    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/orders/ORDER-1', { timeout: 15000 })
    expect(wrapper.text()).not.toContain('扫码支付')
    expect(push).not.toHaveBeenCalled()

    mockedPublicGet.mockClear()
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    expect(mockedPublicGet).not.toHaveBeenCalledWith('/api/shop/orders/ORDER-1', expect.anything())
  })

  it('keeps payment dialog open and continues polling when status query fails once', async () => {
    let orderPolls = 0
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/api/shop/products?shop_key=shop-key') {
        return Promise.resolve({ data: { app_name: 'HexLM 商城', products: structuredClone(products) } })
      }
      if (url === '/api/shop/channels?shop_key=shop-key') {
        return Promise.resolve({ data: { channels: structuredClone(channels) } })
      }
      if (url === '/api/shop/promotions?shop_key=shop-key') {
        return Promise.resolve({ data: { promotions: structuredClone(promotions) } })
      }
      if (url === '/api/shop/orders/ORDER-1') {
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
