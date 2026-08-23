/******************************************************************************
 *  File: frontend/src/views/ShopOrderQuery.test.ts
 *  Description: Frontend module for ShopOrderQuery test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-23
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
import ShopOrderQuery from './ShopOrderQuery.vue'
import { publicApi } from '@/lib/axios'

const route = reactive<{ params: Record<string, string>; query: Record<string, string> }>({
  params: { shopKey: 'demo-shop' },
  query: {},
})
const push = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push }),
}))

vi.mock('@/lib/axios', () => ({
  publicApi: { post: vi.fn(), get: vi.fn() },
}))

const mockedPost = vi.mocked(publicApi.post)
const mockedGet = vi.mocked(publicApi.get)

function mountPage() {
  return mount(ShopOrderQuery, {
    global: {
      stubs: {
        ShopShell: { template: '<div><slot :surface-style="{}" /></div>' },
      },
    },
  })
}

describe('ShopOrderQuery', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    route.params = { shopKey: 'demo-shop' }
    route.query = {}
  })

  afterEach(() => sessionStorage.clear())

  it('uses the storefront content width and fills the desktop content area', () => {
    const wrapper = mountPage()
    const queryCard = wrapper.get('section')
    const queryContainer = queryCard.element.parentElement

    expect(queryCard.classes()).toEqual(expect.arrayContaining(['w-full', 'flex', 'flex-col']))
    expect(Array.from(queryContainer?.classList ?? [])).toEqual(expect.arrayContaining(['w-full', 'max-w-[1320px]', 'flex-1', 'lg:px-4']))
  })

  it('uses the query workspace tabs and notice without the redundant description', () => {
    const wrapper = mountPage()

    expect(wrapper.get('[data-testid="shop-order-query-notice"]').text()).toContain('注意：最多只能查询近5笔订单。')
    expect(wrapper.get('[data-testid="shop-order-query-header-row"]').classes()).toEqual(expect.arrayContaining(['h-10', 'shrink-0', 'border-b', 'border-border']))
    expect(wrapper.get('[data-testid="shop-order-query-title"]').text()).toBe('查询')
    expect(wrapper.get('[data-testid="shop-order-query-title-icon"]').classes()).toEqual(expect.arrayContaining(['h-4', 'w-4', 'text-primary']))
    expect(wrapper.get('[data-testid="shop-order-query-mode-switcher"]').classes()).toEqual(expect.arrayContaining(['rounded-lg', 'border', 'p-1']))
    expect(wrapper.get('[data-testid="shop-order-query-tab-order"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-testid="shop-order-query-tab-email"]').attributes('aria-selected')).toBe('false')
    expect(wrapper.text()).not.toContain('使用订单号和查询密码查看订单状态与已发放的卡密。')
  })

  it('authorizes with a short-lived token and loads the result inline', async () => {
    mockedPost.mockResolvedValueOnce({ data: { order_no: 'ORDER-1', order_token: 'token-1' } })
    mockedGet.mockResolvedValueOnce({ data: { order_no: 'ORDER-1', status: 'pending' } })
    const wrapper = mountPage()
    await wrapper.get('#shop-order-query-no').setValue('ORDER-1')
    await wrapper.get('#shop-order-query-password').setValue('query-pass-1')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(sessionStorage.getItem('hexlm-shop-order-token:ORDER-1')).toBe('token-1')
    expect(mockedGet).toHaveBeenCalledWith('/api/shop/orders/ORDER-1', expect.any(Object))
    expect(push).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="shop-order-query-result"]').text()).toContain('ORDER-1')
  })

  it('authorizes recent orders by email and saves only the selected order token', async () => {
    mockedPost.mockResolvedValueOnce({ data: {
      orders: [{ order_no: 'ORDER-EMAIL-1', status: 'pending', created_at: '2026-08-18 13:00:00', total_amount_minor: 1990, currency: 'CNY', order_token: 'email-token-1' }],
    } })
    mockedGet
      .mockResolvedValueOnce({ data: { order_no: 'ORDER-EMAIL-1', product_name: 'Email Product', data: '100 点', status: 'pending' } })
      .mockResolvedValueOnce({ data: { order_no: 'ORDER-EMAIL-1', product_name: 'Email Product', data: '100 点', status: 'pending' } })
    const wrapper = mountPage()
    await wrapper.get('[data-testid="shop-order-query-tab-email"]').trigger('click')
    await wrapper.get('#shop-email-query-email').setValue('buyer@example.test')
    await wrapper.get('#shop-email-query-password').setValue('query-pass-1')
    await wrapper.get('[data-testid="shop-order-query-email-form"]').trigger('submit')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/api/shop/orders/email-access', {
      shop_key: 'demo-shop', email: 'buyer@example.test', query_password: 'query-pass-1',
    }, expect.any(Object))
    expect(wrapper.get('[data-testid="shop-order-query-result"]').text()).toContain('ORDER-EMAIL-1')
    expect(wrapper.get('[data-testid="shop-order-query-result"]').text()).toContain('100 点')
    await wrapper.get('[data-testid="shop-order-query-result"] button').trigger('click')
    await flushPromises()
    expect(sessionStorage.getItem('hexlm-shop-order-token:ORDER-EMAIL-1')).toBe('email-token-1')
    expect(push).not.toHaveBeenCalled()
  })

  it('loads cached order details when the query page opens', async () => {
    sessionStorage.setItem('hexlm-shop-order-token:CACHED-1', 'cached-token-1')
    mockedGet.mockResolvedValueOnce({ data: { order_no: 'CACHED-1', product_name: 'Cached Product', status: 'pending' } })

    const wrapper = mountPage()
    await flushPromises()

    expect(mockedGet).toHaveBeenCalledWith('/api/shop/orders/CACHED-1', expect.objectContaining({
      headers: { Authorization: 'Bearer cached-token-1', 'Cache-Control': 'no-store' },
    }))
    expect(wrapper.get('[data-testid="shop-order-query-result"]').text()).toContain('CACHED-1')
  })

  it('does not render an empty result area when no cached orders exist', async () => {
    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.find('[data-testid="shop-order-query-result"]').exists()).toBe(false)
  })

  it('switches between order and email query modes', async () => {
    const wrapper = mountPage()

    await wrapper.get('[data-testid="shop-order-query-tab-email"]').trigger('click')
    expect(wrapper.find('[data-testid="shop-order-query-email-form"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="shop-order-query-tab-email"]').attributes('aria-selected')).toBe('true')

    await wrapper.get('[data-testid="shop-order-query-tab-order"]').trigger('click')
    expect(wrapper.find('[data-testid="shop-order-query-authorize-form"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="shop-order-query-tab-order"]').attributes('aria-selected')).toBe('true')
  })
})
