/******************************************************************************
 *  File: frontend/src/views/market/PaymentChannel.test.ts
 *  Description: Frontend module for PaymentChannel test, with helpers and types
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
import { setListViewport } from '@/test/listViewport'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ref } from 'vue'
import PaymentChannel from './PaymentChannel.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

const push = vi.fn()
const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  info: vi.fn(),
  enabled: vi.fn(),
  disabled: vi.fn(),
  deleted: vi.fn(),
  processing: vi.fn()
}

const moduleDisabled = ref(false)
const moduleLoading = ref(false)
const checkModuleStatus = vi.fn()
const goToAppConfig = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push })
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/composables/useModuleGate', () => ({
  useModuleGate: () => ({
    moduleDisabled,
    moduleLoading,
    checkModuleStatus,
    goToAppConfig
  })
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const mockedApiDelete = vi.mocked(api.delete)

const channels = [
  {
    id: 'pay-1',
    name: '微信主渠道',
    code: 'wechat',
    icon: 'wechat',
    status: 'active',
    fee_rate: 0.6,
    min_amount: 1,
    max_amount: 50000,
    config: JSON.stringify({ channel_daily_limit: 100000 }),
    remark: '主通道',
    health_status: 'healthy',
    latency_ms: 88,
    stats: {
      today_count: 12,
      today_amount: 3680,
      total_count: 1200,
      total_amount: 258000,
      success_rate: 98.5
    }
  },
  {
    id: 'pay-2',
    name: '人工收款',
    code: 'manual',
    icon: 'manual',
    status: 'inactive',
    fee_rate: 0,
    min_amount: 10,
    max_amount: 20000,
    daily_limit: 0,
    remark: '备用',
    config: {},
    health_status: 'unknown',
    latency_ms: 0,
    stats: {
      today_count: 0,
      today_amount: 0,
      total_count: 10,
      total_amount: 1600,
      success_rate: 90
    }
  }
]

function setupCurrentApp(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function mockChannelResponses(items = channels) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'payment/channels') {
      return Promise.resolve({ data: { items: items.map(item => ({ ...item })) } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

async function mountPaymentChannel() {
  const wrapper = mount(PaymentChannel, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function teleportedButtonByText(text: string) {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.includes(text))
  if (!button) throw new Error(`Teleported button not found: ${text}`)
  return button
}

function filterActionButtonByLabel(label: string) {
  const button = document.querySelector<HTMLButtonElement>(`#app-filter-actions button[aria-label="${label}"]`)
  if (!button) throw new Error(`Filter action button not found: ${label}`)
  return button
}

function channelCard(wrapper: ReturnType<typeof mount>, text: string) {
  const card = wrapper.findAll('[data-testid="payment-channel-mobile-card"]')
    .find(item => item.text().includes(text))
  if (!card) throw new Error(`Channel card not found: ${text}`)
  return card
}

describe('PaymentChannel', () => {
  beforeEach(() => {
    setListViewport(true)
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="app-filter-actions"></div><div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockChannelResponses()
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('skips channel request and shows empty state without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountPaymentChannel()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalledWith('payment/channels', expect.anything())
    expect(wrapper.text()).toContain('暂无收款渠道，请先创建应用')
  })

  it('shows module disabled and loading states', async () => {
    setupCurrentApp()
    moduleDisabled.value = true
    const wrapper = await mountPaymentChannel()

    expect(wrapper.text()).toContain('商城功能已禁用')
    expect(wrapper.text()).toContain('当前应用的商城功能未启用')

    await buttonByText(wrapper, '前往配置').trigger('click')
    expect(goToAppConfig).toHaveBeenCalled()

    moduleDisabled.value = false
    moduleLoading.value = true
    const loadingWrapper = await mountPaymentChannel()
    expect(loadingWrapper.find('.animate-spin').exists()).toBe(true)
  })

  it('loads channels with current app and renders channel data', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountPaymentChannel()

    expect(wrapper.get('[data-testid="payment-channel-page"]').classes()).toEqual(expect.arrayContaining(['p-3', 'md:p-4']))
    const refreshButton = teleportedButtonByText('刷新')
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)
    expect(mockedApiGet).toHaveBeenCalledWith('payment/channels', {
      params: { app_id: 'app-1' }
    })
    expect(wrapper.text()).toContain('微信主渠道')
    expect(wrapper.text()).toContain('已启用')
    expect(wrapper.text()).toContain('手续费 0.6%')
    expect(wrapper.text()).toContain('单笔 ¥1-¥50,000')
    expect(wrapper.text()).toContain('每日 ¥100,000')
    expect(wrapper.text()).toContain('98.5%')
    expect(wrapper.text()).toContain('人工收款')
    expect(wrapper.text()).toContain('已禁用')
    expect(wrapper.find('[title="健康 · 88ms"]').exists()).toBe(false)
    expect(wrapper.find('[title="主通道"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="payment-channel-health-tooltip-pay-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="payment-channel-remark-tooltip-pay-1"]').exists()).toBe(true)
    const firstChannel = wrapper.get('[data-testid="payment-channel-mobile-card"]')
    expect(channelCard(wrapper, '微信主渠道').attributes('data-testid')).toBe('payment-channel-mobile-card')
    expect(firstChannel.get('[data-testid="payment-channel-mobile-remark"]').classes()).toContain('hidden')
    expect(firstChannel.get('[data-testid="payment-channel-mobile-stats"]').classes()).toContain('grid-cols-[minmax(0,1fr)_minmax(0,1fr)]')
    expect(firstChannel.get('[data-testid="payment-channel-delete-button"]').classes()).toContain('w-8')
    expect(firstChannel.get('[data-testid="payment-channel-delete-button"]').classes()).toContain('justify-center')
    expect(wrapper.find('[data-testid="payment-channel-desktop-row"]').exists()).toBe(false)
  })

  it('keeps desktop row action icons muted until the row is hovered', async () => {
    setupCurrentApp()
    const wrapper = await mountPaymentChannel()

    const desktopRow = wrapper.get('[data-testid="payment-channel-desktop-row"]')
    expect(desktopRow.classes()).toContain('group')
    const actionButtons = desktopRow.get('[data-testid="payment-channel-desktop-actions"]').findAll('button')
    expect(actionButtons).toHaveLength(3)
    for (const button of actionButtons) {
      expect(button.classes()).toEqual(expect.arrayContaining([
        'text-muted-foreground',
        'sm:opacity-50',
        'sm:group-hover:opacity-100',
      ]))
      expect(button.classes()).not.toContain('text-destructive')
    }
    expect(actionButtons[2]!.classes()).toContain('hover:text-destructive')
  })

  it('places an icon-only add action after the app selector on mobile', async () => {
    setListViewport(false)
    setupCurrentApp()
    await mountPaymentChannel()

    const desktopAddButton = document.querySelector<HTMLButtonElement>('#page-header-actions [data-testid="payment-channel-desktop-add-button"]')
    expect(desktopAddButton).not.toBeNull()
    expect(desktopAddButton?.classList.contains('hidden')).toBe(true)
    expect(desktopAddButton?.classList.contains('sm:inline-flex')).toBe(true)

    const mobileAddButton = filterActionButtonByLabel('新建')
    expect(mobileAddButton.closest('#app-filter-actions')).not.toBeNull()
    expect(mobileAddButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileAddButton.textContent?.trim()).toBe('')

    mobileAddButton.click()

    expect(push).toHaveBeenCalledWith('/market/payment/add')
  })

  it('keeps channel add actions when the filtered result is empty', async () => {
    setupCurrentApp()
    mockChannelResponses([])
    const wrapper = await mountPaymentChannel()

    expect(document.querySelector('#page-header-actions [data-testid="payment-channel-desktop-add-button"]')).not.toBeNull()
    expect(document.querySelector('#app-filter-actions [data-testid="payment-channel-mobile-add-button"]')).not.toBeNull()
    const emptyStateOffset = wrapper.get('[data-testid="payment-channel-empty-state-offset"]')
    expect(emptyStateOffset.classes()).toContain('h-9')
    expect(emptyStateOffset.attributes('aria-hidden')).toBe('true')
    expect(wrapper.findComponent(ListEmptyState).findAll('button')).toHaveLength(0)
  })

  it('refreshes channels from header action', async () => {
    setupCurrentApp()
    await mountPaymentChannel()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('payment/channels', {
      params: { app_id: 'app-1' }
    })
    expect(toast.success).toHaveBeenCalledWith('收款渠道已刷新')
  })

  it('toggles a channel status optimistically and syncs backend', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountPaymentChannel()

    await channelCard(wrapper, '微信主渠道').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/payment/channels/pay-1', { status: 'inactive' })
    expect(toast.disabled).toHaveBeenCalledWith('微信主渠道已禁用')
    expect(wrapper.text()).toContain('已禁用')
  })

  it('rolls back channel status when backend sync fails', async () => {
    setListViewport(false)
    setupCurrentApp()
    mockedApiPut.mockRejectedValueOnce({ response: { data: { message: '同步失败' } } })
    const wrapper = await mountPaymentChannel()

    await channelCard(wrapper, '微信主渠道').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/payment/channels/pay-1', { status: 'inactive' })
    expect(toast.error).toHaveBeenCalledWith('同步失败')
    expect(channelCard(wrapper, '微信主渠道').text()).toContain('已启用')
  })

  it('handles channel test and route actions', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountPaymentChannel()

    await channelCard(wrapper, '微信主渠道').findAll('button').find(button => button.text().includes('测试渠道'))!.trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/payment/channels/pay-1/test')
    expect(toast.success).toHaveBeenCalledWith('测试成功：支付通道正常')

    await channelCard(wrapper, '微信主渠道').findAll('button').find(button => button.text().includes('渠道配置'))!.trigger('click')
    expect(push).toHaveBeenCalledWith('/market/payment/edit/pay-1')

    teleportedButtonByText('新建').click()
    expect(push).toHaveBeenCalledWith('/market/payment/add')
  })

  it('disables channel test action while request is in flight', async () => {
    setListViewport(false)
    setupCurrentApp()
    let resolveTest: (value: unknown) => void = () => undefined
    mockedApiPost.mockImplementationOnce(() => new Promise(resolve => {
      resolveTest = resolve
    }))
    const wrapper = await mountPaymentChannel()

    const testButton = channelCard(wrapper, '微信主渠道').findAll('button').find(button => button.text().includes('测试渠道'))!
    await testButton.trigger('click')
    await flushPromises()

    expect(testButton.attributes('disabled')).toBeDefined()

    resolveTest({ data: {} })
    await flushPromises()

    expect(testButton.attributes('disabled')).toBeUndefined()
  })

  it('confirms channel deletion with impact text and disables confirm while deleting', async () => {
    setListViewport(false)
    setupCurrentApp()
    let resolveDelete: (value: unknown) => void = () => undefined
    mockedApiDelete.mockImplementationOnce(() => new Promise(resolve => {
      resolveDelete = resolve
    }))
    const wrapper = await mountPaymentChannel()

    await channelCard(wrapper, '微信主渠道').findAll('button').find(button => button.text().includes('删除'))!.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确定要对 微信主渠道 渠道执行删除操作')
    expect(wrapper.text()).toContain('删除后将无法恢复')

    const confirmButton = buttonByText(wrapper, '确认删除')
    await confirmButton.trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/payment/channels/pay-1')
    expect(confirmButton.attributes('disabled')).toBeDefined()

    resolveDelete({ data: {} })
    await flushPromises()

    expect(wrapper.text()).not.toContain('微信主渠道')
    expect(toast.deleted).toHaveBeenCalledWith('微信主渠道已删除')
  })

  it('shows channel test error when backend test request fails', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountPaymentChannel()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '渠道测试失败' } } })

    await channelCard(wrapper, '微信主渠道').findAll('button').find(button => button.text().includes('测试渠道'))!.trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/payment/channels/pay-1/test')
    expect(toast.processing).toHaveBeenCalledWith('正在测试 微信主渠道...')
    expect(toast.error).toHaveBeenCalledWith('渠道测试失败')
    expect(toast.success).not.toHaveBeenCalledWith('测试成功：支付通道正常')
  })

  it('shows channel test failure when backend returns success false', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountPaymentChannel()
    mockedApiPost.mockResolvedValueOnce({ data: { success: false, message: '配置格式错误' } })

    await channelCard(wrapper, '微信主渠道').findAll('button').find(button => button.text().includes('测试渠道'))!.trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('配置格式错误')
    expect(toast.success).not.toHaveBeenCalledWith('测试成功：支付通道正常')
  })


  it('shows error state and stale data on refresh failure', async () => {
    setupCurrentApp()
    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '加载失败' } } })

    const wrapper = await mountPaymentChannel()

    expect(wrapper.text()).toContain('收款渠道暂时不可用')
    expect(wrapper.text()).toContain('加载失败')
    expect(toast.error).toHaveBeenCalledWith('加载失败')
    wrapper.unmount()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'

    mockChannelResponses()
    const cachedWrapper = await mountPaymentChannel()
    mockedApiGet.mockRejectedValue({ response: { data: { message: '刷新失败' } } })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(cachedWrapper.text()).toContain('当前显示的是上次成功加载的收款渠道')
    expect(cachedWrapper.text()).toContain('刷新失败')
    expect(cachedWrapper.text()).toContain('微信主渠道')
  })

  it('reloads channels when current app changes', async () => {
    setupCurrentApp()
    await mountPaymentChannel()
    mockedApiGet.mockClear()
    checkModuleStatus.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('payment/channels', {
      params: { app_id: 'app-2' }
    })
  })

  it('clears cached channels when current app is cleared', async () => {
    setupCurrentApp()
    const wrapper = await mountPaymentChannel()
    expect(wrapper.text()).toContain('微信主渠道')
    mockedApiGet.mockClear()
    checkModuleStatus.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp(null)
    await flushPromises()
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无收款渠道，请先创建应用')
    expect(wrapper.text()).not.toContain('微信主渠道')
    expect(teleportedButtonByText('刷新').hasAttribute('disabled')).toBe(true)
  })
})
