import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { readFileSync } from 'node:fs'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import Shop from './Shop.vue'
import { publicApi } from '@/lib/axios'

const route = reactive<{
  params: Record<string, string>
  query: Record<string, string>
}>({
  params: { shopKey: 'shop-key' },
  query: {},
})

vi.mock('vue-router', () => ({
  useRoute: () => route,
}))

vi.mock('@/lib/axios', () => ({
  publicApi: {
    get: vi.fn(),
  },
}))

const mockedPublicGet = vi.mocked(publicApi.get)

function mountShop() {
  return mount(Shop)
}

describe('Shop', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    route.params = { shopKey: 'shop-key' }
    route.query = {}
    mockedPublicGet.mockResolvedValue({ data: { products: [] } })
  })

  afterEach(() => {
    localStorage.clear()
  })

  it('applies glassy default surface effects to the shop header without saved shop appearance settings', async () => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-color-scheme:admin-shop', 'light')
    const wrapper = mountShop()
    await flushPromises()
    const header = wrapper.get('[data-testid="shop-header"]')
    const headerElement = header.element as HTMLElement

    expect(wrapper.get('[data-testid="shop-card-top"]').classes()).toEqual(expect.arrayContaining(['flex-[3]', 'rounded-lg']))
    expect(wrapper.get('[data-testid="shop-card-top-body"]').classes()).toEqual(expect.arrayContaining(['items-center', 'justify-center']))
    expect(wrapper.get('[data-testid="shop-announcement-empty"]').text()).toContain('暂无公告')
    expect(wrapper.get('[data-testid="shop-card-bottom"]').classes()).toEqual(expect.arrayContaining(['flex-[7]', 'rounded-lg']))
    expect(wrapper.get('[data-testid="shop-card-top-header"]').classes()).toEqual(expect.arrayContaining(['h-10', 'border-b']))
    expect(wrapper.get('[data-testid="shop-card-top-header"]').text()).toContain('公告')
    expect(wrapper.get('[data-testid="shop-card-bottom-header"]').classes()).toEqual(expect.arrayContaining(['h-10', 'border-b']))
    expect(wrapper.get('[data-testid="shop-card-bottom-header"]').text()).toContain('商品')
    expect(wrapper.get('[data-testid="shop-card-bottom-body"]').classes()).toEqual(expect.arrayContaining(['items-center', 'justify-center']))
    expect(wrapper.get('[data-testid="shop-products-empty"]').text()).toContain('暂无商品')
    expect(wrapper.get('[data-testid="shop-page"]').classes()).toEqual(expect.arrayContaining(['h-dvh', 'overflow-hidden']))
    expect(wrapper.get('[data-testid="shop-content"]').classes()).toEqual(expect.arrayContaining(['custom-scrollbar', 'overflow-y-auto']))
    expect(wrapper.get('[data-testid="shop-header-frame"]').classes()).toEqual(expect.arrayContaining(['mx-auto', 'max-w-[1320px]', 'px-4']))
    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/products', {
      params: { shop_key: 'shop-key' },
      timeout: 15000,
    })
    expect(header.classes()).toEqual(expect.arrayContaining(['app-shell-panel', 'backdrop-blur']))
    expect(wrapper.find('[data-testid="shop-theme-toggle"]').exists()).toBe(false)
    expect(wrapper.find('button[aria-label="切换主题"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="shop-header-logo"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="shop-header-brand-zone"]').classes()).toContain('w-12')
    expect(wrapper.get('[data-testid="shop-header-brand-zone"]').classes()).not.toContain('border-r')
    expect(wrapper.get('[data-testid="shop-header-module"]').classes()).toEqual(expect.arrayContaining(['flex', 'min-w-0']))
    expect(wrapper.get('[data-testid="shop-header-content"]').classes()).toContain('pr-0')
    expect(wrapper.find('[data-testid="shop-header-module-chevron"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="shop-header-logo"]').classes()).toContain('animate-heartbeat')
    expect(wrapper.get('[data-testid="shop-header-logo"]').classes()).toEqual(expect.arrayContaining(['h-9', 'w-9']))
    expect(readFileSync('src/views/Shop.vue', 'utf8')).toContain('animation: heartbeat 2s ease-in-out infinite')
    expect(wrapper.find('[data-testid="shop-header-separator"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="shop-app-icon"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('在线商城')
    expect(wrapper.findAll('button')).toHaveLength(1)
    const colorModeButton = wrapper.get('button')
    const initialLabel = colorModeButton.attributes('aria-label')
    expect(initialLabel).toMatch(/^切换到(暗色|亮色)模式$/)

    await colorModeButton.trigger('click')
    await nextTick()

    expect(wrapper.get('button').attributes('aria-label')).not.toBe(initialLabel)
    expect(localStorage.getItem('vueuse-color-scheme')).toBe('dark')
    expect(localStorage.getItem('hexlm-color-scheme:admin-shop')).toBe('dark')
    expect(headerElement.style.getPropertyValue('--surface-opacity')).toBe('0.9')
    expect(headerElement.style.getPropertyValue('--surface-backdrop-filter')).toBe('blur(24px)')
  })

  it('renders the shop title directly after the brand mark without mounting a theme controller', async () => {
    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.text()).toContain('在线商城')
    expect(wrapper.find('svg.lucide-shopping-bag').exists()).toBe(false)
    expect(wrapper.find('[data-testid="shop-theme-toggle"]').exists()).toBe(false)
  })

  it('renders active products returned by the public shop endpoint', async () => {
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        products: [{
          id: 'product-month',
          name: '月卡套餐',
          description: '30 天授权',
          type: 'time',
          price: 68,
          original_price: 88,
          time_value: 43200,
          points_value: 0,
          stock: 100,
          sold: 12,
        }],
      },
    })

    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.find('[data-testid="shop-products-grid"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="shop-products-grid"]').classes()).toContain('lg:grid-cols-4')
    expect((wrapper.get('[data-testid="shop-products-grid"]').element as HTMLElement).style.getPropertyValue('--shop-product-grid-rows')).toBe('2')
    expect(wrapper.get('[data-testid="shop-product-card"]').text()).toContain('月卡套餐')
    expect(wrapper.get('[data-testid="shop-product-card"]').text()).toContain('30 天授权')
    expect(wrapper.get('[data-testid="shop-product-price"]').text()).toContain('¥68.00')
    expect(wrapper.get('[data-testid="shop-product-visual"]').attributes('data-product-visual-theme')).toBe('month')
    expect(wrapper.find('[data-testid="shop-products-empty"]').exists()).toBe(false)
  })

  it('renders permanent products without formatting their zero time value as exhausted', async () => {
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        products: [{
          id: 'product-permanent',
          name: '永久授权',
          type: 'time',
          price: 168,
          time_value: 0,
          points_value: 0,
          is_permanent: true,
          stock: -1,
        }],
      },
    })

    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.get('[data-testid="shop-product-card"]').text()).toContain('永久')
  })

  it('renders unbind products with their own visual theme and quota benefit', async () => {
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        products: [{
          id: 'product-unbind',
          name: '三次换绑卡',
          type: 'unbind',
          card_usage_type: 'unbind',
          unbind_quota: 3,
          price: 18,
          time_value: 0,
          points_value: 0,
        }],
      },
    })

    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.get('[data-testid="shop-product-visual"]').attributes('data-product-visual-theme')).toBe('unbind')
    expect(wrapper.get('[data-testid="shop-product-card"]').text()).toContain('3次换绑')
  })

  it('maps standard time and point benefits to stable visual themes', async () => {
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        products: [
          { id: 'time-day', name: '天卡', type: 'time', price: 1, time_value: 1440 },
          { id: 'time-week', name: '周卡', type: 'time', price: 1, time_value: 10080 },
          { id: 'time-month', name: '月卡', type: 'time', price: 1, time_value: 43200 },
          { id: 'time-quarter', name: '季卡', type: 'time', price: 1, time_value: 129600 },
          { id: 'time-year', name: '年卡', type: 'time', price: 1, time_value: 525600 },
          { id: 'time-permanent', name: '永久', type: 'time', price: 1, time_value: 0, is_permanent: true },
          { id: 'time-custom', name: '自定义时长', type: 'time', price: 1, time_value: 720 },
          { id: 'points-micro', name: '微型', type: 'points', price: 1, points_value: 64 },
          { id: 'points-standard', name: '标准', type: 'points', price: 1, points_value: 128 },
          { id: 'points-performance', name: '性能', type: 'points', price: 1, points_value: 256 },
          { id: 'points-professional', name: '专业', type: 'points', price: 1, points_value: 512 },
          { id: 'points-peak', name: '巅峰', type: 'points', price: 1, points_value: 1024 },
          { id: 'points-supreme', name: '无上', type: 'points', price: 1, points_value: 0, is_unlimited_points: true },
          { id: 'points-custom', name: '自定义点数', type: 'points', price: 1, points_value: 300 },
        ],
      },
    })

    const wrapper = mountShop()
    await flushPromises()

    const visuals = wrapper.findAll('[data-testid="shop-product-visual"]')
    expect(visuals.map(visual => visual.attributes('data-product-visual-theme'))).toEqual([
      'day', 'week', 'month', 'quarter', 'year', 'permanent', 'custom-time',
      'micro', 'standard', 'performance', 'professional', 'peak', 'supreme', 'custom-points',
    ])
    expect((visuals[2]!.element as HTMLElement).style.getPropertyValue('--shop-product-visual-background')).toContain('#E54863')
    expect((visuals[12]!.element as HTMLElement).style.getPropertyValue('--shop-product-visual-foreground')).toBe('#E9C46A')
  })

  it('caps the desktop product grid at three rows before its internal scrollbar is needed', async () => {
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        products: Array.from({ length: 13 }, (_, index) => ({
          id: `product-${index}`,
          name: `商品 ${index + 1}`,
          price: index + 1,
        })),
      },
    })

    const wrapper = mountShop()
    await flushPromises()

    const grid = wrapper.get('[data-testid="shop-products-grid"]')
    expect((grid.element as HTMLElement).style.getPropertyValue('--shop-product-grid-rows')).toBe('3')
    expect(grid.classes()).toEqual(expect.arrayContaining(['custom-scrollbar', 'overflow-y-auto']))
  })

  it('applies saved shop appearance settings without mounting a theme controller', () => {
    localStorage.setItem('hexlm-appearance:admin-shop', JSON.stringify({
      panelOpacity: 0.65,
      blurIntensity: 2,
    }))

    const wrapper = mountShop()
    const headerElement = wrapper.get('[data-testid="shop-header"]').element as HTMLElement

    expect(headerElement.style.getPropertyValue('--surface-opacity')).toBe('0.65')
    expect(headerElement.style.getPropertyValue('--surface-backdrop-filter')).toBe('blur(2px)')
    expect(wrapper.find('button[aria-label="切换主题"]').exists()).toBe(false)
    expect(wrapper.findAll('button')).toHaveLength(1)
  })
})
