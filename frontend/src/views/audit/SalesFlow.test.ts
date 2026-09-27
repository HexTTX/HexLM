/******************************************************************************
 *  File: frontend/src/views/audit/SalesFlow.test.ts
 *  Description: Frontend module for SalesFlow test, with helpers and types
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
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import SalesFlow from './SalesFlow.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn()
}

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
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
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<div><slot /></div>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<button type="button"><slot /></button>' },
  DropdownMenuSeparator: { template: '<hr />' },
  DropdownMenuTrigger: { template: '<div><slot /></div>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

const mockedApiGet = vi.mocked(api.get)

const todayStartDate = '2026-05-18'
const todayEndDate = '2026-05-18'

const adminRecords = [
  {
    record_id: 'sale-1',
    created_at: '2026-05-18T08:30:00Z',
    app_id: 'app-1',
    order_id: 'order-1',
    order_no: 'ORD-001',
    order_type: 'product',
    amount: 120,
    profit: 35,
    commission: 12,
    payment_method: 'wechat',
    payment_channel: 'wxpay',
    paid_at: '2026-05-18T08:31:00Z',
    buyer_id: 'buyer-1',
    buyer_name: 'HexBuyer',
    status: 'success',
    product_name: '月卡套餐'
  },
  {
    record_id: 'sale-2',
    created_at: '2026-05-18T09:00:00Z',
    app_id: 'app-1',
    order_id: 'order-2',
    order_no: 'ORD-002',
    order_type: 'card',
    amount: 80,
    profit: 20,
    commission: 8,
    payment_method: 'alipay',
    payment_channel: 'alipay',
    paid_at: '2026-05-18T09:01:00Z',
    buyer_id: 'buyer-2',
    buyer_name: 'CardBuyer',
    status: 'paid',
    product_name: '点数卡'
  }
]

const adminStats = {
  today_count: 2,
  today_amount: 200,
  total_count: 12,
  total_amount: 1280,
  total_profit: 360,
  total_commission: 120
}

const agentRecords = [
  {
    id: 101,
    created_at: '2026-05-18T10:00:00Z',
    order_no: 'SUP-001',
    product_name: '代理月卡',
    product_type: 'time',
    quantity: 2,
    unit_price: 40,
    total_price: 80,
    status: 'completed',
    remark: '代理采购',
    admin_remark: '已核验',
    completed_at: '2026-05-18T10:20:00Z'
  }
]

const agentStats = {
  total_sales: 80,
  total_orders: 1,
  completed_orders: 1,
  pending_orders: 0
}

function setupCurrentApp(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function setupUser(role: 'admin' | 'agent' = 'admin') {
  const userStore = useUserStore()
  userStore.setLogin(`${role}-token`, {
    id: `${role}-1`,
    username: `${role}-user`,
    role
  })
}

function mockSalesResponses() {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/sales') {
      return Promise.resolve({ data: { items: adminRecords.map(item => ({ ...item })), total: 42 } })
    }
    if (url === '/sales/stats') {
      return Promise.resolve({ data: { ...adminStats } })
    }
    if (url === '/agent/sales/records') {
      return Promise.resolve({ data: { items: agentRecords.map(item => ({ ...item })), total: 1 } })
    }
    if (url === '/agent/sales/stats') {
      return Promise.resolve({ data: { ...agentStats } })
    }
    return Promise.resolve({ data: {} })
  })
}

async function mountSalesFlow() {
  const wrapper = mount(SalesFlow, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#sales-search')
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) {
    const teleportedButton = Array.from(document.body.querySelectorAll('button'))
      .find(item => item.textContent?.includes(text))
    if (teleportedButton) return new DOMWrapper(teleportedButton)
    throw new Error(`Button not found: ${text}`)
  }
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

function recordRow(wrapper: ReturnType<typeof mount>, orderNo: string) {
  const row = wrapper.findAll('tr').find(item => item.text().includes(orderNo))
  if (!row) throw new Error(`Sales row not found: ${orderNo}`)
  return row
}

function requireWrapper<T>(item: T | undefined, message: string): T {
  if (!item) throw new Error(message)
  return item
}

describe('SalesFlow', () => {
  let createObjectURL: ReturnType<typeof vi.fn>
  let revokeObjectURL: ReturnType<typeof vi.fn>
  let clickSpy: ReturnType<typeof vi.fn>
  let writeText: ReturnType<typeof vi.fn>

  beforeEach(() => {
    setListViewport(true)
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-filter-actions"></div>'
    vi.clearAllMocks()
    mockSalesResponses()
    createObjectURL = vi.fn(() => 'blob:sales-flow')
    revokeObjectURL = vi.fn()
    clickSpy = vi.fn()
    writeText = vi.fn(() => Promise.resolve())
    Object.defineProperty(URL, 'createObjectURL', { value: createObjectURL, writable: true })
    Object.defineProperty(URL, 'revokeObjectURL', { value: revokeObjectURL, writable: true })
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    vi.spyOn(document, 'createElement').mockImplementation((tagName: string) => {
      const element = document.createElementNS('http://www.w3.org/1999/xhtml', tagName) as HTMLElement
      if (tagName === 'a') {
        Object.defineProperty(element, 'click', { value: clickSpy })
      }
      return element
    })
  })

  afterEach(() => {
    vi.runOnlyPendingTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('skips sales requests without current app', async () => {
    setupUser('admin')
    setupCurrentApp(null)
    const wrapper = await mountSalesFlow()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无销售记录，请先创建应用')
    expect(wrapper.find('.bg-card.border.border-border').exists()).toBe(false)
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
    expect(buttonByText(wrapper, '刷新').attributes('disabled')).toBeDefined()
    expect(document.querySelector('[data-testid="sales-flow-mobile-export-button"]')).toBeNull()
  })

  it('loads admin sales records and renders rows', async () => {
    setupUser('admin')
    setupCurrentApp()
    const wrapper = await mountSalesFlow()

    expect(mockedApiGet).toHaveBeenCalledWith('/sales', {
      params: {
        page: 1,
        page_size: 20,
        start_date: todayStartDate,
        end_date: todayEndDate,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('ORD-001')
    expect(wrapper.text()).toContain('HexBuyer')
    expect(wrapper.text()).toContain('buyer-1')
    expect(wrapper.text()).toContain('¥120.00')
    expect(wrapper.text()).toContain('利润 ¥35.00 / 佣金 ¥12.00')
    expect(wrapper.text()).toContain('wxpay')
    expect(wrapper.text()).toContain('成功')
    expect(wrapper.text()).toContain('共 42 条记录')
    expect(wrapper.text()).not.toContain('暂无销售记录')
    const paginationBar = wrapper.get('[data-testid="sales-flow-pagination-bar"]')
    expect(paginationBar.classes()).toContain('py-2')
    expect(paginationBar.classes()).not.toContain('py-3')
    const paginationButtons = wrapper.findAll('[data-testid="sales-flow-pagination-button"]')
    expect(paginationButtons).toHaveLength(2)
    paginationButtons.forEach((button) => {
      expect(button.classes()).toContain('h-7')
      expect(button.classes()).toContain('px-2')
    })
    expect(wrapper.get('label[for="sales-search"]').text()).toBe('搜索销售记录')
    expect(searchInput(wrapper).classes()).toContain('app-control-panel')
    expect(wrapper.find('#sales-flow-type-filter').exists()).toBe(true)
    expect(wrapper.get('label[for="sales-flow-type-filter"]').text()).toBe('筛选销售类型')
    expect(wrapper.get('[data-testid="sales-flow-type-filter-select"]').attributes('aria-labelledby')).toBe('sales-flow-type-filter-label')
    expect(wrapper.get('[data-testid="sales-flow-type-filter-select"]').classes()).toContain('app-control-panel')
    expect(wrapper.find('#sales-flow-date-filter').exists()).toBe(true)
    expect(wrapper.get('label[for="sales-flow-date-filter"]').text()).toBe('筛选销售时间')
    expect(wrapper.get('[data-testid="sales-flow-date-filter-select"]').attributes('aria-labelledby')).toBe('sales-flow-date-filter-label')
    expect(wrapper.get('[data-testid="sales-flow-date-filter-select"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="sales-flow-page"]').classes()).toEqual(expect.arrayContaining(['overflow-hidden', 'p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="sales-flow-list-scroll"]').classes()).toEqual(
      expect.arrayContaining(['-mx-3', 'overflow-y-auto', 'px-3', 'md:-mx-4', 'md:px-4'])
    )
    expect(wrapper.get('[data-testid="sales-flow-content"]').classes()).toContain('space-y-3')
  })

  it('places payment before amount in the desktop admin sales table', async () => {
    setupUser('admin')
    setupCurrentApp()
    const wrapper = await mountSalesFlow()

    const headers = wrapper.findAll('thead th').map(header => header.text())
    expect(headers.indexOf('支付')).toBe(headers.indexOf('金额') - 1)
  })

  it('uses aligned compact cards for sales records while retaining the wide table', async () => {
    setListViewport(true, 640, 990)
    setupUser('admin')
    setupCurrentApp()
    const compactAdminWrapper = await mountSalesFlow()

    const adminCards = compactAdminWrapper.findAll('[data-testid="sales-flow-compact-admin-card"]')
    expect(adminCards).toHaveLength(adminRecords.length)
    expect(adminCards[0]!.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:block', 'xl:hidden']))
    expect(adminCards[0]!.text()).toContain('买家')
    expect(compactAdminWrapper.find('[data-testid="sales-flow-desktop-table"]').exists()).toBe(false)
    compactAdminWrapper.unmount()

    setupUser('agent')
    setupCurrentApp()
    const compactAgentWrapper = await mountSalesFlow()

    expect(compactAgentWrapper.findAll('[data-testid="sales-flow-compact-agent-card"]')).toHaveLength(agentRecords.length)
    compactAgentWrapper.unmount()

    setListViewport(true, 640, 1280)
    setupUser('admin')
    setupCurrentApp()
    const wideWrapper = await mountSalesFlow()

    expect(wideWrapper.find('[data-testid="sales-flow-desktop-table"]').exists()).toBe(true)
    expect(wideWrapper.findAll('[data-testid="sales-flow-compact-admin-card"]')).toHaveLength(0)
  })

  it('renders mobile admin sales cards with transaction details on demand', async () => {
    setListViewport(false)
    setupUser('admin')
    setupCurrentApp()
    const wrapper = await mountSalesFlow()

    const cards = wrapper.findAll('[data-testid="sales-flow-mobile-card"]')
    expect(cards).toHaveLength(2)
    const firstCard = cards[0]!
    expect(firstCard.classes()).toContain('app-content-panel')
    expect(firstCard.classes()).toContain('xl:hidden')
    expect(firstCard.text()).toContain('商品')
    expect(firstCard.text()).toContain('月卡套餐')
    expect(firstCard.text()).toContain('wxpay')
    expect(firstCard.text()).toContain('利润 ¥35.00 / 佣金 ¥12.00')
    expect(firstCard.text()).not.toContain('买家 ID')

    const detailButton = firstCard.get('[data-testid="sales-flow-mobile-detail-button"]')
    expect(detailButton.element.parentElement?.getAttribute('data-testid')).toBe('sales-flow-mobile-product-row')
    expect(firstCard.get('[data-testid="sales-flow-mobile-product-row"]').classes()).toEqual(expect.arrayContaining(['w-full', 'justify-between']))
    await detailButton.trigger('click')
    expect(wrapper.text()).toContain('销售记录详情')
    expect(firstCard.text()).not.toContain('买家 ID')

    await firstCard.trigger('click')
    expect(firstCard.text()).toContain('买家 ID')
    expect(firstCard.text()).toContain('buyer-1')
  })

  it('adapts sales toolbar actions and filters for mobile only', async () => {
    setupUser('admin')
    setupCurrentApp()
    const wrapper = await mountSalesFlow()

    const exportButton = teleportedButtonByText('导出')
    const refreshButton = teleportedButtonByText('刷新')
    expect(exportButton.classList.contains('hidden')).toBe(true)
    expect(exportButton.classList.contains('sm:inline-flex')).toBe(true)
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)

    const mobileExportButton = filterActionButtonByLabel('导出销售流水')
    expect(mobileExportButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileExportButton.classList.contains('w-8')).toBe(true)
    expect(mobileExportButton.textContent?.trim()).toBe('')

    expect(wrapper.get('[data-testid="sales-flow-type-filter-select"]').classes()).toEqual(expect.arrayContaining(['sm:hidden', 'w-24']))
    expect(wrapper.get('[data-testid="sales-flow-date-filter-select"]').classes()).toEqual(expect.arrayContaining(['sm:hidden', 'w-24']))
    expect(wrapper.get('[data-testid="sales-flow-type-filter-select"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="sales-flow-date-filter-select"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="sales-flow-type-filter-chip-card"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="sales-flow-type-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="sales-flow-type-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
    expect(wrapper.get('[data-testid="sales-flow-date-filter-chip-week"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="sales-flow-date-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="sales-flow-date-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
  })

  it('reloads admin records with keyword type date and page filters', async () => {
    setupUser('admin')
    setupCurrentApp()
    const wrapper = await mountSalesFlow()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('ORD')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/sales', {
      params: {
        page: 1,
        page_size: 20,
        start_date: todayStartDate,
        end_date: todayEndDate,
        app_id: 'app-1',
        keyword: 'ORD'
      }
    })

    await wrapper.get('[data-testid="sales-flow-type-filter-chip-card"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/sales', {
      params: expect.objectContaining({
        app_id: 'app-1',
        keyword: 'ORD',
        order_type: 'card'
      })
    })

    await wrapper.get('[data-testid="sales-flow-date-filter-chip-all"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/sales', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1',
        keyword: 'ORD',
        order_type: 'card'
      }
    })

    const pageButtons = wrapper.findAll('button')
    await requireWrapper(pageButtons[pageButtons.length - 1], 'Next page button not found').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/sales', {
      params: {
        page: 2,
        page_size: 20,
        app_id: 'app-1',
        keyword: 'ORD',
        order_type: 'card'
      }
    })
  })

  it('loads agent sales records with agent endpoints and status filter', async () => {
    setupUser('agent')
    setupCurrentApp()
    const wrapper = await mountSalesFlow()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/sales/records', {
      params: {
        page: 1,
        page_size: 20,
        start_date: todayStartDate,
        end_date: todayEndDate,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('SUP-001')
    expect(wrapper.text()).toContain('代理月卡')
    expect(wrapper.text()).toContain('时长')
    expect(wrapper.text()).toContain('数量 2 / 单价 ¥40.00')
    expect(wrapper.text()).toContain('代理采购')

    mockedApiGet.mockClear()
    await wrapper.get('[data-testid="sales-flow-type-filter-chip-completed"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/agent/sales/records', {
      params: expect.objectContaining({
        app_id: 'app-1',
        status: 'completed'
      })
    })
  })

  it('renders mobile agent supply cards with purchase details on demand', async () => {
    setListViewport(false)
    setupUser('agent')
    setupCurrentApp()
    const wrapper = await mountSalesFlow()

    const cards = wrapper.findAll('[data-testid="sales-flow-mobile-card"]')
    expect(cards).toHaveLength(1)
    const firstCard = cards[0]!
    expect(firstCard.text()).toContain('数量 2 / 单价 ¥40.00')
    expect(firstCard.text()).not.toContain('备注')

    await firstCard.trigger('click')
    expect(firstCard.text()).toContain('备注')
    expect(firstCard.text()).toContain('代理采购')
    expect(firstCard.text()).toContain('完成时间')
  })

  it('refreshes records successfully', async () => {
    setupUser('admin')
    setupCurrentApp()
    const wrapper = await mountSalesFlow()
    mockedApiGet.mockClear()

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/sales', {
      params: expect.objectContaining({
        app_id: 'app-1',
        page: 1,
        page_size: 20
      })
    })
    expect(toast.success).toHaveBeenCalledWith('销售记录已刷新')
  })

  it('shows detail copies order number and exports single voucher', async () => {
    setupUser('admin')
    setupCurrentApp()
    const wrapper = await mountSalesFlow()

    await recordRow(wrapper, 'ORD-001').findAll('button').find(item => item.text().includes('查看详情'))?.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('销售记录详情')
    expect(wrapper.text()).toContain('订单号: ORD-001')
    expect(wrapper.text()).toContain('订单金额')
    expect(wrapper.text()).toContain('¥120.00')
    expect(wrapper.text()).toContain('利润 / 佣金')
    expect(wrapper.text()).toContain('¥35.00 / ¥12.00')
    expect(wrapper.get('[data-testid="sales-flow-detail-desktop"]').classes()).toEqual(expect.arrayContaining(['hidden', 'sm:block']))

    await recordRow(wrapper, 'ORD-001').findAll('button').find(item => item.text().includes('复制单号'))?.trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledWith('ORD-001')
    expect(toast.success).toHaveBeenCalledWith('订单号已复制')

    await buttonByText(wrapper, '导出凭证').trigger('click')
    await flushPromises()

    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob))
    expect(clickSpy).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:sales-flow')
    expect(toast.success).toHaveBeenCalledWith('凭证已导出')
  })

  it('exports current records as csv', async () => {
    setupUser('admin')
    setupCurrentApp()
    await mountSalesFlow()

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob))
    expect(clickSpy).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:sales-flow')
    expect(toast.success).toHaveBeenCalledWith('已导出 2 条记录')
  })

  it('shows initial load error and stale data on refresh failure', async () => {
    setupUser('admin')
    setupCurrentApp()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/sales') {
        return Promise.reject({ response: { data: { message: '销售记录失败' } } })
      }
      if (url === '/sales/stats') {
        return Promise.resolve({ data: { ...adminStats } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountSalesFlow()

    expect(wrapper.text()).toContain('销售记录加载失败')
    expect(wrapper.text()).toContain('销售记录失败')
    expect(toast.error).toHaveBeenCalledWith('销售记录失败')
    wrapper.unmount()
    document.body.innerHTML = '<div id="page-header-actions"></div>'

    mockSalesResponses()
    const cachedWrapper = await mountSalesFlow()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/sales') {
        return Promise.reject({ response: { data: { message: '刷新失败' } } })
      }
      if (url === '/sales/stats') {
        return Promise.resolve({ data: { ...adminStats } })
      }
      return Promise.resolve({ data: {} })
    })

    await buttonByText(cachedWrapper, '刷新').trigger('click')
    await flushPromises()

    expect(cachedWrapper.text()).toContain('当前显示的是上次成功加载的销售记录')
    expect(cachedWrapper.text()).toContain('刷新失败')
    expect(cachedWrapper.text()).toContain('ORD-001')
  })

  it('reloads admin sales records when current app changes', async () => {
    setupUser('admin')
    setupCurrentApp()
    await mountSalesFlow()
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/sales', {
      params: {
        page: 1,
        page_size: 20,
        start_date: todayStartDate,
        end_date: todayEndDate,
        app_id: 'app-2'
      }
    })
  })

  it('clears cached sales records and stats when current app is cleared', async () => {
    setupUser('admin')
    setupCurrentApp()
    const wrapper = await mountSalesFlow()
    expect(wrapper.text()).toContain('ORD-001')
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp(null)
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无销售记录，请先创建应用')
    expect(wrapper.text()).not.toContain('ORD-001')
    expect(buttonByText(wrapper, '刷新').attributes('disabled')).toBeDefined()
  })
})
