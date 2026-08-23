/******************************************************************************
 *  File: frontend/src/views/Shop.test.ts
 *  Description: Frontend module for Shop test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import Shop from './Shop.vue'
import { publicApi } from '@/lib/axios'

const route = reactive<{
  params: Record<string, string>
  query: Record<string, string>
}>({
  params: { shopKey: 'shop-key' },
  query: {},
})
const push = vi.fn()
const defaultInnerWidth = window.innerWidth

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push }),
}))

vi.mock('@/lib/axios', () => ({
  publicApi: { get: vi.fn(), post: vi.fn() },
}))

const mockedPublicGet = vi.mocked(publicApi.get)
const mountedWrappers: ReturnType<typeof mount>[] = []

function mountShop() {
  const wrapper = mount(Shop)
  mountedWrappers.push(wrapper)
  return wrapper
}

describe('Shop', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 390 })
    push.mockResolvedValue(undefined)
    route.params = { shopKey: 'shop-key' }
    route.query = {}
    mockedPublicGet.mockResolvedValue({ data: { checkout_available: true, products: [] } })
  })

  afterEach(() => {
    mountedWrappers.splice(0).forEach(wrapper => wrapper.unmount())
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: defaultInnerWidth })
    localStorage.clear()
    sessionStorage.clear()
  })

  it('renders products returned by the public shop endpoint', async () => {
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        checkout_available: true,
        products: [{ id: 'month', name: '月卡', type: 'time', price: 38, time_value: 43200, stock: 10 }],
      },
    })
    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.get('[data-testid="shop-product-name"]').text()).toBe('月卡')
    expect(wrapper.get('[data-testid="shop-product-price"]').text()).toContain('¥38.00')
    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/products', {
      params: { shop_key: 'shop-key' },
      timeout: 15000,
      headers: { 'Cache-Control': 'no-store' },
    })
  })

  it('keeps browsing available while the checkout release gate disables purchases', async () => {
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        checkout_available: false,
        products: [{ id: 'gated', name: '月卡', type: 'time', price: 38, time_value: 43200 }],
      },
    })
    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.get('[data-testid="shop-checkout-unavailable"]').text()).toContain('商城购买功能暂未开放')
    expect((wrapper.get('[data-testid="shop-product-buy"]').element as HTMLButtonElement).disabled).toBe(true)
  })

  it('shows the active promotion label returned for a product', async () => {
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/api/shop/products') {
        return Promise.resolve({
          data: {
            checkout_available: true,
            promotion_enabled: true,
            products: [{ id: 'month', name: '月卡', type: 'time', price: 38, promotion_id: 'promo-gift' }],
          },
        })
      }
      if (url === '/api/shop/promotions') {
        return Promise.resolve({
          data: {
            promotions: [{ id: 'promo-gift', name: '首购赠送', type: 'gift', description: '赠送 30 分钟' }],
          },
        })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.get('[data-testid="shop-promotion"]').text()).toContain('赠送 30 分钟')
    expect(wrapper.get('[data-testid="shop-promotion"]').classes()).toContain('text-blue-500')
    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/promotions', {
      params: { shop_key: 'shop-key' },
      timeout: 15000,
    })
  })

  it('does not load or render promotions when the application disables them', async () => {
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        checkout_available: true,
        promotion_enabled: false,
        products: [{ id: 'month', name: '月卡', type: 'time', price: 38, promotion_id: 'promo-disabled' }],
      },
    })
    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.find('[data-testid="shop-promotion"]').exists()).toBe(false)
    expect(mockedPublicGet.mock.calls.some(([url]) => url === '/api/shop/promotions')).toBe(false)
  })

  it('fails closed when the promotion state is missing', async () => {
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        checkout_available: true,
        products: [{ id: 'month', name: '月卡', type: 'time', price: 38, promotion_id: 'promo-unknown' }],
      },
    })
    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.find('[data-testid="shop-promotion"]').exists()).toBe(false)
    expect(mockedPublicGet.mock.calls.some(([url]) => url === '/api/shop/promotions')).toBe(false)
  })

  it('filters products without changing the purchase gate', async () => {
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        checkout_available: true,
        products: [
          { id: 'time', name: '月卡', type: 'time', price: 38 },
          { id: 'points', name: '点卡', type: 'points', price: 18 },
        ],
      },
    })
    const wrapper = mountShop()
    await flushPromises()
    await wrapper.get('[data-testid="shop-product-type-points"]').trigger('click')

    expect(wrapper.findAll('[data-testid="shop-product-card"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="shop-product-name"]').text()).toBe('点卡')
    expect((wrapper.get('[data-testid="shop-product-buy"]').element as HTMLButtonElement).disabled).toBe(false)
  })

  it('navigates to a dedicated checkout route with only non-sensitive context', async () => {
    route.query = { filter: 'time' }
    mockedPublicGet.mockResolvedValueOnce({
      data: {
        checkout_available: true,
        products: [{ id: 'time', name: '月卡', type: 'time', price: 38 }],
      },
    })
    const wrapper = mountShop()
    await flushPromises()
    await wrapper.get('[data-testid="shop-product-buy"]').trigger('click')

    expect(push).toHaveBeenCalledWith({
      path: '/shop/checkout',
      query: { product_id: 'time', shop_key: 'shop-key', filter: 'time' },
    })
  })

  it('renders the enabled announcement with content and link contact', async () => {
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/api/shop/announcement') {
        return Promise.resolve({
          data: {
            enabled: true,
            title: '店铺公告',
            content: '今晚 22:00 例行维护',
            contact_enabled: true,
            contact_mode: 'link',
            contact_label: '在线客服',
            contact_value: 'https://example.com/support',
          },
        })
      }
      return Promise.resolve({ data: { checkout_available: true, products: [] } })
    })
    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.get('[data-testid="shop-announcement-title"]').text()).toBe('店铺公告')
    expect(wrapper.get('[data-testid="shop-announcement-body"]').text()).toContain('今晚 22:00 例行维护')
    expect(wrapper.get('[data-testid="shop-announcement-contact-button"]').text()).toContain('在线客服')
    expect(wrapper.find('[data-testid="shop-announcement-empty"]').exists()).toBe(false)
  })

  it('renders contact-only announcement with QR image and no content', async () => {
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/api/shop/announcement') {
        return Promise.resolve({
          data: {
            enabled: true,
            title: '',
            content: '',
            contact_enabled: true,
            contact_mode: 'upload',
            contact_label: '扫码联系',
            contact_value: '/api/shop/announcement/asset/app-1/qr_1.png',
          },
        })
      }
      return Promise.resolve({ data: { checkout_available: true, products: [] } })
    })
    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.find('[data-testid="shop-announcement-body"]').exists()).toBe(false)
    const image = wrapper.get('[data-testid="shop-announcement-contact-image"]')
    expect(image.attributes('src')).toBe('/api/shop/announcement/asset/app-1/qr_1.png')
    expect(image.attributes('alt')).toBe('扫码联系')
    expect(wrapper.find('[data-testid="shop-announcement-empty"]').exists()).toBe(false)
  })

  it('keeps the empty announcement state when disabled or invalid', async () => {
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/api/shop/announcement') {
        return Promise.resolve({
          data: { enabled: false, title: '草稿', content: '游客不可见的草稿', contact_enabled: false, contact_mode: 'link', contact_label: '', contact_value: '' },
        })
      }
      return Promise.resolve({ data: { checkout_available: true, products: [] } })
    })
    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.get('[data-testid="shop-announcement-empty"]').text()).toContain('暂无公告')
    expect(wrapper.find('[data-testid="shop-announcement-body"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('游客不可见的草稿')
  })

  it('renders no link contact button when the href is not http(s)', async () => {
    mockedPublicGet.mockImplementation((url: string) => {
      if (url === '/api/shop/announcement') {
        return Promise.resolve({
          data: {
            enabled: true,
            title: '',
            content: '公告正文',
            contact_enabled: true,
            contact_mode: 'link',
            contact_label: '联系客服',
            contact_value: 'javascript:alert(1)',
          },
        })
      }
      return Promise.resolve({ data: { checkout_available: true, products: [] } })
    })
    const wrapper = mountShop()
    await flushPromises()

    expect(wrapper.get('[data-testid="shop-announcement-body"]').text()).toContain('公告正文')
    expect(wrapper.find('[data-testid="shop-announcement-contact-button"]').exists()).toBe(false)
  })
})
