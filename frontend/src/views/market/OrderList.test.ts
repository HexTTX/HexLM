/******************************************************************************
 *  File: frontend/src/views/market/OrderList.test.ts
 *  Description: Frontend module for OrderList test, with helpers and types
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
import OrderList from './OrderList.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { Order } from '@/types/order'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  processing: vi.fn()
}

const moduleDisabled = ref(false)
const moduleLoading = ref(false)
const checkModuleStatus = vi.fn()
const goToAppConfig = vi.fn()
const routerMocks = vi.hoisted(() => ({
  push: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerMocks.push })
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn()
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

vi.mock('@vueuse/core', async importOriginal => {
  const actual = await importOriginal<typeof import('@vueuse/core')>()
  return {
    ...actual,
    useDebounceFn: (fn: () => void) => fn
  }
})

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: {
    name: 'Select',
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<div><slot /></div>'
  },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<div><slot /></div>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<button type="button"><slot /></button>' },
  DropdownMenuTrigger: { template: '<div><slot /></div>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)

const orders: Order[] = [
  {
    id: 'order-1',
    order_no: 'ORD-001',
    app_id: 'app-1',
    user_id: 'user-1',
    username: 'HexUser',
    product_id: 'product-1',
    product_name: '月卡套餐',
    product_type: 'time',
    time_value: 30,
    points_value: 0,
    quantity: 2,
    unit_price: 50,
    total_amount: 100,
    discount_amount: 10,
    amount: 90,
    discount: 10,
    payment_method: 'wechat',
    payment_no: 'WX-001',
    status: 'paid',
    source: 'shop',
    ip: '127.0.0.1',
    remark: '',
    created_at: '2026-05-18T00:00:00Z',
    updated_at: '2026-05-18T00:00:00Z',
    paid_at: '2026-05-18T00:01:00Z',
    delivered_at: null,
    completed_at: null,
    refunded_at: null,
    cancelled_at: null
  },
  {
    id: 'order-2',
    order_no: 'ORD-002',
    app_id: 'app-1',
    user_id: 'user-2',
    username: 'PendingUser',
    product_id: 'product-2',
    product_name: '点数包',
    product_type: 'points',
    time_value: 0,
    points_value: 100,
    quantity: 1,
    unit_price: 30,
    total_amount: 30,
    discount_amount: 0,
    amount: 30,
    discount: 0,
    payment_method: 'alipay',
    status: 'pending',
    source: 'agent',
    ip: '127.0.0.2',
    remark: '',
    created_at: '2026-05-18T01:00:00Z',
    updated_at: '2026-05-18T01:00:00Z',
    paid_at: null,
    delivered_at: null,
    completed_at: null,
    refunded_at: null,
    cancelled_at: null
  }
]

function setupCurrentApp(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function setupUser(role: 'admin' | 'agent' = 'admin') {
  const userStore = useUserStore()
  userStore.setLogin('token', {
    id: 'u-1',
    username: role === 'agent' ? 'agent-user' : 'admin-user',
    role
  })
}

function mockOrderResponses(items = orders, total = 42) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/market/orders' || url === '/agent/supply/orders') {
      return Promise.resolve({ data: { items: items.map(item => ({ ...item })), total } })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPost.mockResolvedValue({ data: {} })
}

async function mountOrderList() {
  const wrapper = mount(OrderList, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#order-search')
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function headerButtonByText(text: string) {
  const button = Array.from(document.querySelectorAll<HTMLButtonElement>('#page-header-actions button'))
    .find(item => item.textContent?.includes(text))
  if (!button) throw new Error(`Header button not found: ${text}`)
  return button
}

function filterActionButtonByLabel(label: string) {
  const button = document.querySelector<HTMLButtonElement>(`#app-filter-actions button[aria-label="${label}"]`)
  if (!button) throw new Error(`Filter action button not found: ${label}`)
  return button
}

function orderRow(wrapper: ReturnType<typeof mount>, orderNo: string) {
  const row = wrapper.findAll('[data-testid="order-desktop-row"]').find(item => item.text().includes(orderNo))
  if (!row) throw new Error(`Order row not found: ${orderNo}`)
  return row
}

function rowButton(row: ReturnType<typeof orderRow>, text: string) {
  const button = row.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Row button not found: ${text}`)
  return button
}

describe('OrderList', () => {
  let createObjectURL: ReturnType<typeof vi.fn>
  let revokeObjectURL: ReturnType<typeof vi.fn>
  let clickSpy: ReturnType<typeof vi.fn>

  beforeEach(() => {
    setListViewport(true)
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-filter-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    mockOrderResponses()
    setupUser('admin')
    Object.assign(navigator, {
      clipboard: {
        writeText: vi.fn()
      }
    })
    createObjectURL = vi.fn(() => 'blob:orders')
    revokeObjectURL = vi.fn()
    clickSpy = vi.fn()
    Object.defineProperty(URL, 'createObjectURL', { value: createObjectURL, writable: true })
    Object.defineProperty(URL, 'revokeObjectURL', { value: revokeObjectURL, writable: true })
    vi.spyOn(document, 'createElement').mockImplementation((tagName: string) => {
      const element = document.createElementNS('http://www.w3.org/1999/xhtml', tagName) as HTMLElement
      if (tagName === 'a') {
        Object.defineProperty(element, 'click', { value: clickSpy })
      }
      return element
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('skips order requests without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountOrderList()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalledWith('/market/orders', expect.anything())
    expect(wrapper.text()).toContain('暂无订单数据，请先创建应用')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
    expect(document.querySelector('[data-testid="order-mobile-export-button"]')).toBeNull()
  })

  it('shows market disabled and loading states', async () => {
    setupCurrentApp()
    moduleDisabled.value = true
    const wrapper = await mountOrderList()

    expect(wrapper.text()).toContain('商城功能已禁用')
    expect(wrapper.text()).toContain('当前应用的商城功能未启用')

    await buttonByText(wrapper, '前往配置').trigger('click')
    expect(goToAppConfig).toHaveBeenCalled()

    moduleDisabled.value = false
    moduleLoading.value = true
    const loadingWrapper = await mountOrderList()
    expect(loadingWrapper.find('.animate-spin').exists()).toBe(true)
  })

  it('loads admin orders with current app', async () => {
    setupCurrentApp()
    const wrapper = await mountOrderList()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/orders', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('ORD-001')
    expect(wrapper.text()).toContain('HexUser')
    expect(wrapper.text()).toContain('月卡套餐')
    expect(wrapper.text()).toContain('¥90.00')
    expect(wrapper.text()).toContain('优惠 ¥10.00')
    expect(wrapper.text()).toContain('商城')
    expect(wrapper.text()).not.toContain('shop')
    expect(wrapper.text()).toContain('微信')
    expect(wrapper.text()).toContain('已支付')
    expect(wrapper.text()).toContain('共 42 条记录')
    expect(wrapper.get('[data-testid="order-list-page"]').classes()).toEqual(expect.arrayContaining(['overflow-hidden', 'p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="order-list-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      '-mx-3',
      'overflow-y-auto',
      'px-3',
      'md:-mx-4',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="order-list-content"]').classes()).toContain('space-y-3')
    const refreshButton = headerButtonByText('刷新')
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)
    const exportButton = headerButtonByText('导出')
    expect(exportButton.classList.contains('hidden')).toBe(true)
    expect(exportButton.classList.contains('sm:inline-flex')).toBe(true)
    const mobileExportButton = filterActionButtonByLabel('导出交易订单')
    expect(mobileExportButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileExportButton.classList.contains('w-8')).toBe(true)
    expect(mobileExportButton.textContent?.trim()).toBe('')
    expect(wrapper.get('[data-testid="list-search-field"]').classes()).toEqual(expect.arrayContaining([
      'flex-1',
      'sm:min-w-[220px]'
    ]))
    expect(wrapper.get('[data-testid="list-search-field"]').classes()).not.toContain('w-full')
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).toEqual(expect.arrayContaining([
      'w-auto',
      'shrink-0',
      'sm:w-auto',
      'sm:overflow-visible'
    ]))
    expect(wrapper.get('[data-testid="order-status-filter-select"]').classes()).toEqual(expect.arrayContaining([
      'w-24',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('label[for="order-status-filter"]').text()).toContain('筛选订单状态')
    expect(wrapper.get('[data-testid="order-status-filter-select"]').attributes('id')).toBe('order-status-filter-trigger')
    expect(wrapper.get('[data-testid="order-status-filter-select"]').attributes('aria-labelledby')).toBe('order-status-filter-label')
    expect(wrapper.get('[data-testid="order-status-filter-chip-paid"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="order-status-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="order-status-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    expect(wrapper.findAll('[data-testid^="order-status-filter-chip-"]')).toHaveLength(4)
    expect(wrapper.find('[data-testid="order-status-filter-chip-pending"]').exists()).toBe(false)
    const additionalStatusFilter = wrapper.get('[data-testid="order-additional-status-filter"]')
    expect(additionalStatusFilter.attributes('id')).toBe('order-additional-status-filter')
    expect(wrapper.get('label[for="order-additional-status-filter"]').text()).toBe('更多订单状态')
    expect(additionalStatusFilter.text()).toContain('待支付')
    expect(additionalStatusFilter.text()).toContain('已取消')
    expect(wrapper.get('[data-testid="order-additional-status-filter-trigger"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'sm:flex'
    ]))
    const desktopRows = wrapper.findAll('[data-testid="order-desktop-row"]')
    expect(desktopRows).toHaveLength(2)
    expect(desktopRows[0]!.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:grid', 'sm:py-0']))
    expect(desktopRows[0]!.get('[data-testid="order-desktop-actions"]').classes()).toContain('border-l')
    expect(desktopRows[0]!.find('[data-testid="order-desktop-details"]').exists()).toBe(false)
    await desktopRows[0]!.trigger('click')
    expect(desktopRows[0]!.get('[data-testid="order-desktop-details"]').text()).toContain('来源')
    const paginationBar = wrapper.get('[data-testid="order-list-pagination-bar"]')
    expect(paginationBar.classes()).toContain('py-2')
    expect(paginationBar.classes()).not.toContain('py-3')
    expect(paginationBar.classes()).toEqual(expect.arrayContaining(['flex-col', 'sm:flex-row']))
    const paginationButtons = wrapper.findAll('[data-testid="order-list-pagination-button"]')
    expect(paginationButtons).toHaveLength(2)
    paginationButtons.forEach((button) => {
      expect(button.classes()).toContain('h-7')
      expect(button.classes()).toContain('px-2')
    })
  })

  it('renders the desktop empty state without an empty list panel', async () => {
    setupCurrentApp()
    mockOrderResponses([], 0)
    const wrapper = await mountOrderList()

    const emptyState = wrapper.findComponent(ListEmptyState)
    expect(emptyState.exists()).toBe(true)
    expect(emptyState.text()).toContain('暂无订单数据')
    expect(emptyState.element.closest('.app-content-panel')).toBeNull()
    expect(wrapper.find('[data-testid="order-desktop-grid-container"]').exists()).toBe(false)
  })

  it('uses the theme content surface for mobile order cards', async () => {
    setupCurrentApp()
    setListViewport(false)
    const wrapper = await mountOrderList()

    expect(wrapper.findAll('.app-content-panel.rounded-xl.border.border-border.p-3')).toHaveLength(2)
  })

  it('aligns desktop order dividers to their toolbar gaps', async () => {
    setupCurrentApp()
    setListViewport(true)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 121, width: 291, height: 36 }),
        'order-status-filter-tabs': DOMRect.fromRect({ x: 972, y: 123, width: 180, height: 32 }),
        'order-additional-status-filter-trigger': DOMRect.fromRect({ x: 1160, y: 121, width: 103, height: 36 }),
        'order-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountOrderList()
    await flushPromises()

    expect(wrapper.get('[data-testid="order-desktop-row"]').attributes('style')).toContain(
      'grid-template-columns: 434px 120px 130px 92px 128px 84px 104px 107px;'
    )
  })

  it('hides missing shop fulfillment and notification placeholders while keeping real states visible', async () => {
    setupCurrentApp()
    setListViewport(true)
    const fulfilledOrder: Order = {
      ...orders[0]!,
      id: 'order-fulfilled',
      order_no: 'ORD-FULFILLED',
      fulfillment: { status: 'delivered' },
      notifications: { delivery: 'sent' }
    }
    mockOrderResponses([orders[0]!, fulfilledOrder], 2)

    const wrapper = await mountOrderList()
    const statuses = wrapper.findAll('[data-testid="order-desktop-status"]')

    expect(statuses[0]!.text()).not.toContain('邮件 -')
    expect(statuses[0]!.text()).not.toContain('\n-')
    expect(statuses[1]!.text()).toContain('已发货')
    expect(statuses[1]!.text()).toContain('邮件 已发送')
  })

  it('uses agent endpoints and hides deliver action for agent user', async () => {
    setupUser('agent')
    setupCurrentApp()
    const wrapper = await mountOrderList()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/supply/orders', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1'
      }
    })
    expect(orderRow(wrapper, 'ORD-001').text()).not.toContain('立即发货')
  })

  it('filters by keyword and status', async () => {
    setupCurrentApp()
    const wrapper = await mountOrderList()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('HexUser')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/orders', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1',
        keyword: 'HexUser'
      }
    })

    mockedApiGet.mockClear()
    await wrapper.get('[data-testid="order-status-filter-chip-paid"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/orders', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1',
        status: 'paid',
        keyword: 'HexUser'
      }
    })
  })

  it('refreshes orders successfully', async () => {
    setupCurrentApp()
    await mountOrderList()
    mockedApiGet.mockClear()

    headerButtonByText('刷新').click()
    await flushPromises()

    expect(toast.success).toHaveBeenCalledWith('订单列表已刷新')
  })

  it('loads next page from pagination', async () => {
    setupCurrentApp()
    const wrapper = await mountOrderList()
    mockedApiGet.mockClear()

    const buttons = wrapper.findAll('button')
    const nextButton = buttons[buttons.length - 1]
    if (!nextButton) throw new Error('Next page button not found')
    await nextButton.trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/orders', {
      params: {
        page: 2,
        page_size: 20,
        app_id: 'app-1'
      }
    })
  })

  it('shows order detail, delivers paid order and copies order number', async () => {
    setupCurrentApp()
    const wrapper = await mountOrderList()

    await rowButton(orderRow(wrapper, 'ORD-001'), '查看详情').trigger('click')
    expect(wrapper.text()).toContain('订单详情')
    expect(wrapper.text()).toContain('订单号: ORD-001')
    const detailFieldsText = wrapper.get('[data-testid="order-detail-fields"]').text()
    expect(detailFieldsText).not.toContain('订单号')
    expect(detailFieldsText.indexOf('用户名')).toBeLessThan(detailFieldsText.indexOf('创建时间'))
    expect(detailFieldsText.indexOf('商品')).toBeLessThan(detailFieldsText.indexOf('支付方式'))
    expect(detailFieldsText.indexOf('履约状态')).toBeLessThan(detailFieldsText.indexOf('实付金额'))
    expect(detailFieldsText.indexOf('退款通知')).toBeLessThan(detailFieldsText.indexOf('发货通知'))
    expect(wrapper.text()).toContain('用户名')
    expect(wrapper.text()).toContain('HexUser')
    expect(wrapper.text()).toContain('商品')
    expect(wrapper.text()).toContain('月卡套餐 x2')
    expect(wrapper.text()).toContain('实付金额')
    expect(wrapper.text()).toContain('¥90.00')

    await rowButton(orderRow(wrapper, 'ORD-001'), '立即发货').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/market/orders/order-1/deliver')
    expect(toast.success).toHaveBeenCalledWith('发货成功')
    expect(orderRow(wrapper, 'ORD-001').text()).toContain('已发货')

    await rowButton(orderRow(wrapper, 'ORD-001'), '复制订单号').trigger('click')
    await flushPromises()

    expect(navigator.clipboard.writeText).toHaveBeenCalledWith('ORD-001')
    expect(toast.success).toHaveBeenCalledWith('已复制订单号')
  })

  it('collects a refund reason in the detail dialog before submitting', async () => {
    setupCurrentApp()
    const wrapper = await mountOrderList()
    mockedApiPost.mockClear()

    await rowButton(orderRow(wrapper, 'ORD-001'), '查看详情').trigger('click')
    const refundButton = buttonByText(wrapper, '申请退款')
    expect(wrapper.find('[data-testid="order-refund-reason-field"]').exists()).toBe(false)

    await refundButton.trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="order-refund-reason-field"]').exists()).toBe(true)
    const reasonInput = wrapper.get<HTMLInputElement>('#order-refund-reason')
    expect(reasonInput.element.value).toBe('管理员申请商城全额退款')
    expect(document.activeElement).toBe(reasonInput.element)
    expect(mockedApiPost).not.toHaveBeenCalled()

    await reasonInput.setValue('商品已下架，申请退款')
    await refundButton.trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/market/orders/order-1/refund', expect.objectContaining({
      amount: 100,
      reason: '商品已下架，申请退款'
    }))
    expect(toast.success).toHaveBeenCalledWith('退款申请已提交')
    expect(wrapper.find('[data-testid="order-refund-reason-field"]').exists()).toBe(false)
  })

  it('requires a non-empty refund reason before submitting', async () => {
    setupCurrentApp()
    const wrapper = await mountOrderList()
    mockedApiPost.mockClear()

    await rowButton(orderRow(wrapper, 'ORD-001'), '查看详情').trigger('click')
    const refundButton = buttonByText(wrapper, '申请退款')
    await refundButton.trigger('click')
    const reasonInput = wrapper.get<HTMLInputElement>('#order-refund-reason')
    await reasonInput.setValue('   ')
    await refundButton.trigger('click')

    expect(mockedApiPost).not.toHaveBeenCalled()
    expect(toast.warning).toHaveBeenCalledWith('请输入退款原因')
    expect(wrapper.find('[data-testid="order-refund-reason-field"]').exists()).toBe(true)
  })

  it('filters by an additional desktop status without changing the request contract', async () => {
    setupCurrentApp()
    const wrapper = await mountOrderList()
    mockedApiGet.mockClear()

    const selectComponents = wrapper.findAllComponents({ name: 'Select' })
    expect(selectComponents).toHaveLength(2)
    selectComponents[1]!.vm.$emit('update:modelValue', 'cancelled')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/orders', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1',
        status: 'cancelled'
      }
    })
  })

  it('runs shop delivery operations through audited endpoints', async () => {
    setupCurrentApp()
    const shopBaseOrder = orders[0]!
    const shopOrders: Order[] = [
      {
        ...shopBaseOrder,
        is_shop_order: true,
        fulfillment: { status: 'failed', card_id: 'shop-card-1' },
        receipt: { status: 'manual_review' },
        notifications: { delivery: 'failed', refund: 'failed' }
      },
      {
        ...shopBaseOrder,
        id: 'order-3',
        order_no: 'ORD-003',
        status: 'delivered',
        fulfillment: { status: 'delivered', card_id: 'shop-card-3', card_state: 'unused' },
        receipt: { status: 'verified' },
        notifications: { delivery: 'sent', refund: 'pending' }
      }
    ]
    mockOrderResponses(shopOrders)
    mockedApiPost.mockResolvedValue({ data: {} })
    const wrapper = await mountOrderList()

    const failedRow = orderRow(wrapper, 'ORD-001')
    expect(failedRow.text()).toContain('重试发货')
    await rowButton(failedRow, '重试发货').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/market/orders/order-1/deliver')

    await rowButton(orderRow(wrapper, 'ORD-003'), '重发发货通知').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/market/orders/order-3/notifications/resend', { event_type: 'order.delivered' })

    await rowButton(orderRow(wrapper, 'ORD-001'), '核对付款收据').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/market/orders/order-1/receipt/reconcile')

    const deliveredRow = orderRow(wrapper, 'ORD-003')
    expect(deliveredRow.text()).toContain('卡未兑')
    expect(deliveredRow.text()).not.toContain('查看商城卡密')
    await rowButton(deliveredRow, '查看卡密批次').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/license/cards', query: { batch: 'order-3' } })
    expect(mockedApiPost).not.toHaveBeenCalledWith(expect.stringContaining('/reveal'), expect.anything())
  })

  it('shows deliver error and keeps paid status when delivery fails', async () => {
    setupCurrentApp()
    const wrapper = await mountOrderList()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '发货失败' } } })

    await rowButton(orderRow(wrapper, 'ORD-001'), '立即发货').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/market/orders/order-1/deliver')
    expect(toast.error).toHaveBeenCalledWith('发货失败')
    expect(orderRow(wrapper, 'ORD-001').text()).toContain('已支付')
    expect(orderRow(wrapper, 'ORD-001').text()).toContain('立即发货')
  })

  it('disables paid order delivery while request is in flight', async () => {
    setupCurrentApp()
    let resolveDeliver: (value: unknown) => void = () => undefined
    mockedApiPost.mockImplementationOnce(() => new Promise(resolve => {
      resolveDeliver = resolve
    }))
    const wrapper = await mountOrderList()

    const deliverButton = rowButton(orderRow(wrapper, 'ORD-001'), '立即发货')
    await deliverButton.trigger('click')
    await flushPromises()

    expect(deliverButton.attributes('disabled')).toBeDefined()

    resolveDeliver({ data: {} })
    await flushPromises()

    expect(orderRow(wrapper, 'ORD-001').text()).toContain('已发货')
  })

  it('exports orders as csv', async () => {
    setupCurrentApp()
    await mountOrderList()
    mockedApiGet.mockClear()

    headerButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/orders', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob))
    expect(clickSpy).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:orders')
    expect(toast.success).toHaveBeenCalledWith('已导出 2 条订单数据')
  })

  it('shows export error and avoids csv download when export fails', async () => {
    setupCurrentApp()
    await mountOrderList()
    mockedApiGet.mockClear()
    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '订单导出失败' } } })

    headerButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/orders', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(toast.error).toHaveBeenCalledWith('订单导出失败')
    expect(createObjectURL).not.toHaveBeenCalled()
    expect(clickSpy).not.toHaveBeenCalled()
    expect(revokeObjectURL).not.toHaveBeenCalled()
  })

  it('shows initial load error and stale data on refresh failure', async () => {
    setupCurrentApp()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/market/orders') {
        return Promise.reject({ response: { data: { message: '订单失败' } } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountOrderList()

    expect(wrapper.text()).toContain('订单列表暂时不可用')
    expect(wrapper.text()).toContain('订单失败')
    expect(toast.error).toHaveBeenCalledWith('订单失败')
    wrapper.unmount()

    mockOrderResponses()
    const cachedWrapper = await mountOrderList()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/market/orders') {
        return Promise.reject({ response: { data: { message: '刷新失败' } } })
      }
      return Promise.resolve({ data: {} })
    })

    headerButtonByText('刷新').click()
    await flushPromises()

    expect(cachedWrapper.text()).toContain('当前显示的是上次成功加载的订单列表')
    expect(cachedWrapper.text()).toContain('刷新失败')
    expect(cachedWrapper.text()).toContain('ORD-001')
  })

  it('reloads orders when current app changes', async () => {
    setupCurrentApp()
    await mountOrderList()
    mockedApiGet.mockClear()
    checkModuleStatus.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('/market/orders', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-2'
      }
    })
  })

  it('keeps the newer app orders when an earlier app request resolves late', async () => {
    setupCurrentApp()
    const appBOrders = [{ ...orders[0], id: 'order-b', app_id: 'app-2', order_no: 'ORD-B' }]
    let resolveAppA: (value: unknown) => void = () => undefined
    mockedApiGet.mockReset()
    mockedApiGet
      .mockImplementationOnce(() => new Promise(resolve => {
        resolveAppA = resolve
      }) as never)
      .mockResolvedValueOnce({ data: { items: appBOrders, total: appBOrders.length } })

    const wrapper = mount(OrderList, { attachTo: document.body })
    await flushPromises()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()

    expect(wrapper.text()).toContain('ORD-B')

    resolveAppA({ data: { items: orders, total: orders.length } })
    await flushPromises()

    expect(wrapper.text()).toContain('ORD-B')
    expect(wrapper.text()).not.toContain('ORD-002')
  })

  it('clears cached orders when current app is cleared', async () => {
    setupCurrentApp()
    const wrapper = await mountOrderList()
    expect(wrapper.text()).toContain('ORD-001')
    mockedApiGet.mockClear()
    checkModuleStatus.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp(null)
    await flushPromises()
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无订单数据，请先创建应用')
    expect(wrapper.text()).not.toContain('ORD-001')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
    expect(headerButtonByText('刷新').disabled).toBe(true)
    expect(headerButtonByText('导出').disabled).toBe(true)
  })
})
