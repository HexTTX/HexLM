/******************************************************************************
 *  File: frontend/src/views/ShopResult.test.ts
 *  Description: Frontend module for ShopResult test, with helpers and types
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
import { nextTick, reactive } from 'vue'
import ShopResult from './ShopResult.vue'
import { publicApi } from '@/lib/axios'
import { toDataURL } from 'qrcode'

const route = reactive<{ path: string; params: Record<string, string>; query: Record<string, string> }>({
  path: '/shop/result', params: {}, query: { order_no: 'ORDER-1' },
})
const push = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push }),
}))

vi.mock('@/lib/axios', () => ({
  publicApi: { get: vi.fn() },
}))

vi.mock('qrcode', () => ({
  toDataURL: vi.fn(),
}))

const mockedPublicGet = vi.mocked(publicApi.get)
const mockedToDataURL = vi.mocked(toDataURL)
const mountedWrappers: ReturnType<typeof mount>[] = []

describe('ShopResult', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockedPublicGet.mockReset()
    mockedToDataURL.mockReset()
    mockedToDataURL.mockImplementation((() => Promise.resolve('data:image/png;base64,result-qr')) as typeof toDataURL)
    sessionStorage.clear()
    localStorage.clear()
    route.path = '/shop/result'
    route.params = {}
    route.query = { order_no: 'ORDER-1' }
  })

  afterEach(() => {
    mountedWrappers.splice(0).forEach(wrapper => wrapper.unmount())
    vi.useRealTimers()
    document.body.innerHTML = ''
    localStorage.clear()
  })

  function mountResult() {
    const wrapper = mount(ShopResult)
    mountedWrappers.push(wrapper)
    return wrapper
  }

  it('does not enumerate the legacy result route without a token', async () => {
    const wrapper = mountResult()
    await flushPromises()

    expect(mockedPublicGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('此订单链接已失效')
  })

  it('reuses the storefront shell, header structure, background, and independent theme state', async () => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-color-scheme:admin-shop', 'light')

    const wrapper = mountResult()
    await flushPromises()

    expect(wrapper.get('[data-testid="shop-result-page"]').classes()).toEqual(expect.arrayContaining(['h-dvh', 'overflow-hidden']))
    expect(wrapper.get('[data-testid="shop-result-header"]').classes()).toEqual(expect.arrayContaining(['app-shell-panel', 'h-12', 'border-b', 'border-border']))
    expect(wrapper.get('[data-testid="shop-header-frame"]').classes()).toEqual(expect.arrayContaining(['max-w-[1320px]', 'px-4']))
    expect(wrapper.get('[data-testid="shop-header-logo"]').classes()).toEqual(expect.arrayContaining(['h-9', 'w-9', 'animate-heartbeat']))
    expect(wrapper.get('[data-testid="shop-content"]').classes()).toEqual(expect.arrayContaining(['custom-scrollbar', 'overflow-y-auto']))
    expect(wrapper.find('[data-testid="shop-background"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="shop-background-shapes"]').exists()).toBe(true)

    const themeButton = wrapper.get('button[aria-label^="切换到"]')
    await themeButton.trigger('click')
    await nextTick()

    expect(localStorage.getItem('hexlm-color-scheme:admin-shop')).toBe('dark')
    expect(localStorage.getItem('vueuse-color-scheme')).toBe('dark')
  })

  it('loads a protected order through the session token and masks delivered cards', async () => {
    route.path = '/shop/store-a/orders/ORDER-1'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-1' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-1', 'short-lived-token')
    mockedPublicGet.mockResolvedValueOnce({ data: {
      order_no: 'ORDER-1', product_name: '月卡套餐', total_amount: 68, currency: 'CNY',
      status: 'delivered', fulfillment_status: 'delivered', card_code: 'SECRET-CARD-001',
    } })

    const wrapper = mountResult()
    await flushPromises()

    expect(mockedPublicGet).toHaveBeenCalledWith('/api/shop/orders/ORDER-1', expect.objectContaining({
      headers: expect.objectContaining({ Authorization: 'Bearer short-lived-token' }),
    }))
    expect(wrapper.text()).toContain('支付成功，商品已发放')
    expect(wrapper.get('[data-testid="shop-card-credential"]').text()).toContain('••••')
    expect(wrapper.text()).not.toContain('SECRET-CARD-001')
  })

  it('does not treat paid as delivered before fulfillment completes', async () => {
    route.path = '/shop/store-a/orders/ORDER-2'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-2' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-2', 'token-2')
    mockedPublicGet.mockResolvedValueOnce({ data: {
      order_no: 'ORDER-2', product_name: '月卡套餐', total_amount: 68,
      status: 'paid', fulfillment_status: 'pending',
    } })

    const wrapper = mountResult()
    await flushPromises()

    expect(wrapper.text()).toContain('正在发货')
    expect(wrapper.find('[data-testid="shop-card-credential"]').exists()).toBe(false)
  })

  it('stops automatic polling when paid fulfillment needs manual review', async () => {
    vi.useFakeTimers()
    route.path = '/shop/store-a/orders/ORDER-FULFILLMENT-REVIEW'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-FULFILLMENT-REVIEW' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-FULFILLMENT-REVIEW', 'token-fulfillment-review')
    mockedPublicGet.mockResolvedValue({ data: {
      order_no: 'ORDER-FULFILLMENT-REVIEW', status: 'paid', fulfillment_status: 'manual_review',
    } })

    const wrapper = mountResult()
    await flushPromises()
    expect(wrapper.text()).toContain('支付成功，发货待处理')

    await vi.advanceTimersByTimeAsync(60000)
    await flushPromises()
    expect(mockedPublicGet).toHaveBeenCalledTimes(1)

    const refreshButton = wrapper.findAll('button').find(button => button.text().includes('刷新状态'))
    expect(refreshButton).toBeDefined()
    await refreshButton!.trigger('click')
    await flushPromises()
    expect(mockedPublicGet).toHaveBeenCalledTimes(2)
  })

  it('does not report delivery success without a card credential', async () => {
    vi.useFakeTimers()
    route.path = '/shop/store-a/orders/ORDER-INCOMPLETE-DELIVERY'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-INCOMPLETE-DELIVERY' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-INCOMPLETE-DELIVERY', 'token-incomplete-delivery')
    mockedPublicGet.mockResolvedValue({ data: {
      order_no: 'ORDER-INCOMPLETE-DELIVERY', status: 'delivered', fulfillment_status: 'delivered',
    } })

    const wrapper = mountResult()
    await flushPromises()
    expect(wrapper.text()).toContain('支付成功，发货待核对')
    expect(wrapper.text()).not.toContain('支付成功，商品已发放')

    await vi.advanceTimersByTimeAsync(60000)
    await flushPromises()
    expect(mockedPublicGet).toHaveBeenCalledTimes(1)
  })

  it('renders recharging as an in-progress state instead of a payment failure', async () => {
    route.path = '/shop/store-a/orders/ORDER-RECHARGING'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-RECHARGING' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-RECHARGING', 'token-recharging')
    mockedPublicGet.mockResolvedValueOnce({ data: {
      order_no: 'ORDER-RECHARGING', status: 'recharging', payment_init_status: 'ready',
    } })

    const wrapper = mountResult()
    await flushPromises()

    expect(wrapper.text()).toContain('充值中')
    expect(wrapper.text()).toContain('系统正在处理充值')
    expect(wrapper.find('[data-testid="shop-result-progress"]').exists()).toBe(true)
  })

  it('renders a real QR image for a QR-only pending order', async () => {
    route.path = '/shop/store-a/orders/ORDER-QR'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-QR' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-QR', 'token-qr')
    mockedPublicGet.mockResolvedValueOnce({ data: {
      order_no: 'ORDER-QR', status: 'pending', payment_init_status: 'ready',
      qr_code: 'weixin://pay/order-qr',
    } })

    const wrapper = mountResult()
    await flushPromises()

    expect(wrapper.get('[data-testid="shop-result-payment-qr"]').text()).toContain('扫描二维码')
    expect(wrapper.get('[data-testid="shop-result-payment-qr"] img').attributes('src')).toBe('data:image/png;base64,result-qr')
    expect(mockedToDataURL).toHaveBeenCalledWith('weixin://pay/order-qr', expect.any(Object))
  })

  it('clears the previous credential immediately when the reused route changes orders', async () => {
    route.path = '/shop/store-a/orders/ORDER-OLD'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-OLD' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-OLD', 'token-old')
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-NEW', 'token-new')
    mockedPublicGet.mockImplementation((url) => {
      if (url.endsWith('/ORDER-OLD')) return Promise.resolve({ data: {
        order_no: 'ORDER-OLD', status: 'delivered', fulfillment_status: 'delivered', card_code: 'OLD-SECRET',
      } }) as ReturnType<typeof publicApi.get>
      return Promise.resolve({ data: { order_no: 'ORDER-NEW', status: 'paid', fulfillment_status: 'pending' } }) as ReturnType<typeof publicApi.get>
    })

    const wrapper = mountResult()
    await flushPromises()
    expect(wrapper.get('[data-testid="shop-card-credential"]').text()).toContain('••••')

    route.params = { shopKey: 'store-a', orderNo: 'ORDER-NEW' }
    await nextTick()
    expect(wrapper.find('[data-testid="shop-card-credential"]').exists()).toBe(false)
    await flushPromises()
    expect(wrapper.text()).toContain('正在发货')
    expect(wrapper.text()).not.toContain('OLD-SECRET')
  })

  it('clears stale data and the session token after an unauthorized refresh', async () => {
    route.path = '/shop/store-a/orders/ORDER-401'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-401' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-401', 'token-401')
    mockedPublicGet.mockRejectedValueOnce({ response: { status: 401 } })

    const wrapper = mountResult()
    await flushPromises()

    expect(wrapper.find('[data-testid="shop-card-credential"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('订单访问已失效')
    expect(sessionStorage.getItem('hexlm-shop-order-token:ORDER-401')).toBeNull()
  })

  it('keeps the last trusted order and card visible during a transient refresh failure', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-08-09T00:00:00Z'))
    route.path = '/shop/store-a/orders/ORDER-OFFLINE'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-OFFLINE' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-OFFLINE', 'token-offline')
    mockedPublicGet
      .mockResolvedValueOnce({ data: {
        order_no: 'ORDER-OFFLINE', status: 'delivered', fulfillment_status: 'delivered',
        card_code: 'OFFLINE-SECRET', notifications: { 'order.delivered': 'pending' },
      } })
      .mockRejectedValueOnce(new Error('network down'))

    const wrapper = mountResult()
    await flushPromises()
    expect(wrapper.find('[data-testid="shop-card-credential"]').exists()).toBe(true)

    await vi.advanceTimersByTimeAsync(10000)
    await flushPromises()

    expect(wrapper.find('[data-testid="shop-card-credential"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="shop-result-refresh-error"]').text()).toContain('暂时不可用')
    expect(wrapper.text()).not.toContain('OFFLINE-SECRET')
  })

  it('uses event-keyed delivery status and polls it every ten seconds until terminal', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-08-09T00:00:00Z'))
    route.path = '/shop/store-a/orders/ORDER-NOTIFICATION'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-NOTIFICATION' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-NOTIFICATION', 'token-notification')
    mockedPublicGet
      .mockResolvedValueOnce({ data: {
        order_no: 'ORDER-NOTIFICATION', status: 'delivered', fulfillment_status: 'delivered',
        card_code: 'NOTIFICATION-SECRET', notifications: { 'order.delivered': 'pending' },
      } })
      .mockResolvedValueOnce({ data: {
        order_no: 'ORDER-NOTIFICATION', status: 'delivered', fulfillment_status: 'delivered',
        card_code: 'NOTIFICATION-SECRET', notifications: { 'order.delivered': 'sent' },
      } })

    mountResult()
    await flushPromises()
    expect(mockedPublicGet).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(9999)
    expect(mockedPublicGet).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()
    expect(mockedPublicGet).toHaveBeenCalledTimes(2)

    await vi.advanceTimersByTimeAsync(20000)
    expect(mockedPublicGet).toHaveBeenCalledTimes(2)
  })

  it('does not apply the two-minute notification deadline while payment is still pending', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-08-09T00:00:00Z'))
    route.path = '/shop/store-a/orders/ORDER-LONG-PAYMENT'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-LONG-PAYMENT' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-LONG-PAYMENT', 'token-long-payment')
    mockedPublicGet.mockResolvedValue({ data: {
      order_no: 'ORDER-LONG-PAYMENT', status: 'pending', payment_init_status: 'ready',
      expires_at: '2026-08-09T01:00:00Z', pay_url: 'https://pay.example.test/long-payment',
    } })

    mountResult()
    await flushPromises()
    expect(mockedPublicGet).toHaveBeenCalledTimes(1)

    vi.setSystemTime(new Date('2026-08-09T00:03:00Z'))
    await vi.advanceTimersByTimeAsync(2000)
    await flushPromises()

    expect(mockedPublicGet).toHaveBeenCalledTimes(2)
  })

  it('stops notification polling two minutes after delivery is first observed', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-08-09T00:00:00Z'))
    route.path = '/shop/store-a/orders/ORDER-NOTIFICATION-TIMEOUT'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-NOTIFICATION-TIMEOUT' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-NOTIFICATION-TIMEOUT', 'token-notification-timeout')
    mockedPublicGet.mockResolvedValue({ data: {
      order_no: 'ORDER-NOTIFICATION-TIMEOUT', status: 'delivered', fulfillment_status: 'delivered',
      card_code: 'TIMEOUT-SECRET', notifications: { 'order.delivered': 'failed' },
    } })

    mountResult()
    await flushPromises()
    expect(mockedPublicGet).toHaveBeenCalledTimes(1)

    vi.setSystemTime(new Date('2026-08-09T00:02:00Z'))
    await vi.advanceTimersByTimeAsync(10000)
    await flushPromises()
    expect(mockedPublicGet).toHaveBeenCalledTimes(2)

    await vi.advanceTimersByTimeAsync(20000)
    expect(mockedPublicGet).toHaveBeenCalledTimes(2)
  })

  it('refreshes every two seconds and backs off after a network failure', async () => {
    vi.useFakeTimers()
    route.path = '/shop/store-a/orders/ORDER-POLL'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-POLL' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-POLL', 'token-poll')
    mockedPublicGet
      .mockResolvedValueOnce({ data: { order_no: 'ORDER-POLL', status: 'pending', payment_init_status: 'ready' } })
      .mockRejectedValueOnce(new Error('network down'))
      .mockResolvedValueOnce({ data: { order_no: 'ORDER-POLL', status: 'delivered', fulfillment_status: 'delivered', card_code: 'POLL-SECRET', notification_status: 'sent' } })

    const wrapper = mountResult()
    await flushPromises()
    expect(mockedPublicGet).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(1999)
    expect(mockedPublicGet).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()
    expect(mockedPublicGet).toHaveBeenCalledTimes(2)

    await vi.advanceTimersByTimeAsync(2000)
    expect(mockedPublicGet).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(2000)
    await flushPromises()
    expect(mockedPublicGet).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).toContain('支付成功，商品已发放')
  })

  it('removes the visibility listener and pending poll timer on unmount', async () => {
    const addSpy = vi.spyOn(document, 'addEventListener')
    const removeSpy = vi.spyOn(document, 'removeEventListener')
    route.path = '/shop/store-a/orders/ORDER-LIFECYCLE'
    route.params = { shopKey: 'store-a', orderNo: 'ORDER-LIFECYCLE' }
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-LIFECYCLE', 'token-life')
    mockedPublicGet.mockResolvedValueOnce({ data: { order_no: 'ORDER-LIFECYCLE', status: 'pending', payment_init_status: 'ready' } })

    const wrapper = mountResult()
    await flushPromises()
    wrapper.unmount()

    expect(addSpy).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
    expect(removeSpy).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
    addSpy.mockRestore()
    removeSpy.mockRestore()
  })
})
