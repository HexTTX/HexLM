/******************************************************************************
 *  File: frontend/src/views/agent/AgentSupply.test.ts
 *  Description: Frontend module for AgentSupply test, with helpers and types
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
import AgentSupply from './AgentSupply.vue'
import IdenticonAvatar from '@/components/IdenticonAvatar.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { Agent, Product, SupplyOrder } from '@/types'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  processing: vi.fn(),
  info: vi.fn()
}

const routerPush = vi.fn()

vi.mock('vue-router', async importOriginal => {
  const actual = await importOriginal<typeof import('vue-router')>()
  return {
    ...actual,
    useRouter: () => ({ push: routerPush })
  }
})

const moduleDisabled = ref(false)
const moduleLoading = ref(false)
const checkModuleStatus = vi.fn()
const goToAppConfig = vi.fn()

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
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: {
    props: ['modelValue'],
    emits: ['update:modelValue'],
    provide(this: { $emit: (event: string, value: string) => void }) {
      return {
        updateSelectValue: (value: string) => this.$emit('update:modelValue', value)
      }
    },
    template: '<div><slot /></div>'
  },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: {
    props: ['value'],
    inject: ['updateSelectValue'],
    template: '<button type="button" @click="updateSelectValue(value)"><slot /></button>'
  },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)

const orders: SupplyOrder[] = [
  {
    id: 'order-1',
    order_no: 'SUP-20260517-0001',
    app_id: 'app-1',
    agent_id: 'agent-1',
    agent_name: 'Gold Agent',
    product_id: 'product-1',
    product_name: '月度会员',
    product_type: 'time',
    quantity: 20,
    unit_price: 20.93,
    total_price: 418.6,
    status: 'pending',
    batch_id: null,
    counts: null,
    created_at: '2026-05-17T01:02:03Z',
    completed_at: null
  },
  {
    id: 'order-2',
    order_no: 'SUP-20260517-0002',
    app_id: 'app-1',
    agent_id: 'agent-2',
    agent_name: 'Silver Agent',
    product_id: 'product-2',
    product_name: '点数包-500',
    product_type: 'points',
    quantity: 5,
    unit_price: 27.93,
    total_price: 139.65,
    status: 'failed',
    batch_id: null,
    counts: null,
    created_at: '2026-05-17T02:03:04Z',
    completed_at: null
  }
]

const manualReviewOrder = {
  ...orders[0]!,
  id: 'order-manual-review',
  order_no: 'SUP-20260517-MANUAL',
  status: 'failed' as const,
  snapshot_status: 'manual_review' as const,
  snapshot_source: 'self' as const,
}

// A processed order: its cards minted into a batch, counted by state; the numbers never arrive.
const completedOrder: SupplyOrder = {
  ...orders[0]!,
  id: 'order-completed',
  order_no: 'SUP-20260517-DONE',
  status: 'completed',
  batch_id: 'batch-done',
  counts: { total: 20, unused: 14, redeemed: 4, expired: 1, revoked: 1 },
  completed_at: '2026-05-17T03:00:00Z'
}

const supplyAgents: Agent[] = [
  {
    id: 'agent-1',
    user_id: 'admin-1',
    name: 'Gold Agent',
    contact: 'Alice',
    phone: '13800000000',
    email: 'gold@example.com',
    level: 'gold',
    status: 'active',
    discount_rate: 70,
    balance: 1000,
    total_sales: 0,
    total_orders: 0,
    commission_rate: 10,
    authorized_apps: ['app-1'],
    username: 'gold-agent',
    remark: '',
    created_at: '2026-05-17T01:00:00Z',
    updated_at: '2026-05-17T01:00:00Z'
  },
  {
    id: 'agent-2',
    user_id: 'admin-1',
    name: 'Other App Agent',
    contact: 'Bob',
    phone: '13900000000',
    email: 'other@example.com',
    level: 'silver',
    status: 'active',
    discount_rate: 80,
    balance: 1000,
    total_sales: 0,
    total_orders: 0,
    commission_rate: 8,
    authorized_apps: ['app-2'],
    username: 'other-agent',
    remark: '',
    created_at: '2026-05-17T01:00:00Z',
    updated_at: '2026-05-17T01:00:00Z'
  }
]

const supplyProducts: Product[] = [
  {
    id: 'product-1',
    app_id: 'app-1',
    name: '月度会员',
    type: 'time',
    price: 29.9,
    original_price: 39.9,
    time_value: 30,
    points_value: 0,
    stock: 100,
    sold: 0,
    status: 'active',
    sort_order: 1,
    max_quantity_per_order: 1,
    created_at: '2026-05-17T01:00:00Z',
    updated_at: '2026-05-17T01:00:00Z',
    description: '月卡'
  },
  {
    id: 'product-2',
    app_id: 'app-1',
    name: '下架商品',
    type: 'points',
    price: 10,
    original_price: 10,
    time_value: 0,
    points_value: 100,
    stock: 100,
    sold: 0,
    status: 'inactive',
    sort_order: 2,
    max_quantity_per_order: 1,
    created_at: '2026-05-17T01:00:00Z',
    updated_at: '2026-05-17T01:00:00Z',
    description: '不可供货'
  }
]


async function mountAgentSupply() {
  const wrapper = mount(AgentSupply, {
    attachTo: document.body
  })
  await flushPromises()
  return wrapper
}

function signInAsAgent() {
  useUserStore().setLogin('token', { username: 'gold-agent', role: 'agent' })
}

function setupAppStore(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function mockSupplyResponses(items = orders) {
  const cloneOrders = () => items.map(item => ({
    ...item,
    counts: item.counts ? { ...item.counts } : null
  }))

  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'agents/supply' || url === '/agent/supply/orders') {
      return Promise.resolve({ data: { items: cloneOrders() } })
    }
    const detail = cloneOrders().find(item => url === `agents/supply/${item.order_no}` || url === `/agent/supply/orders/${item.order_no}`)
    if (detail) {
      return Promise.resolve({ data: detail })
    }
    if (url === '/agent/products') {
      return Promise.resolve({ data: { items: supplyProducts.map(item => ({ ...item })) } })
    }
    if (url === 'agents') {
      return Promise.resolve({ data: { items: supplyAgents.map(item => ({ ...item, authorized_apps: [...item.authorized_apps] })) } })
    }
    if (url === '/market/products') {
      return Promise.resolve({ data: { items: supplyProducts.map(item => ({ ...item })) } })
    }
    return Promise.resolve({ data: {} })
  })
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#supply-search')
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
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

describe('AgentSupply', () => {
  beforeEach(() => {
    setListViewport(true)
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="app-filter-actions"></div><div id="page-header-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockSupplyResponses()
    mockedApiPost.mockResolvedValue({ data: {} })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('shows module disabled state and skips supply requests', async () => {
    setupAppStore()
    moduleDisabled.value = true
    const wrapper = await mountAgentSupply()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).not.toHaveBeenCalledWith('agents/supply', expect.anything())
    expect(wrapper.text()).toContain('游商机构已禁用')
    expect(wrapper.text()).toContain('当前应用的游商机构未启用')
  })

  it('shows empty state and skips requests when no app is selected', async () => {
    setupAppStore(null)
    const wrapper = await mountAgentSupply()

    expect(mockedApiGet).not.toHaveBeenCalledWith('agents/supply', expect.anything())
    expect(wrapper.text()).toContain('暂无供货订单，请先创建应用')
  })

  it('loads supply orders when module is enabled', async () => {
    setupAppStore()
    const wrapper = await mountAgentSupply()

    expect(mockedApiGet).toHaveBeenCalledWith('agents/supply', { params: { app_id: 'app-1' } })
    expect(wrapper.text()).toContain('待处理')
    expect(wrapper.text()).toContain('SUP-20260517-0001')
    expect(wrapper.text()).toContain('Gold Agent')
    expect(headerButtonByText('刷新').classList.contains('hidden')).toBe(true)
    expect(headerButtonByText('刷新').classList.contains('sm:inline-flex')).toBe(true)
    expect(wrapper.get('[data-testid="list-search-field"]').classes()).toEqual(
      expect.arrayContaining(['flex-1', 'sm:min-w-[220px]'])
    )
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).toEqual(
      expect.arrayContaining(['w-auto', 'shrink-0', 'sm:w-auto', 'sm:overflow-visible'])
    )
    expect(wrapper.get('[data-testid="agent-supply-page"]').classes()).toContain('overflow-hidden')
    expect(wrapper.get('[data-testid="agent-supply-list-scroll"]').classes()).toEqual(
      expect.arrayContaining(['-mx-3', 'overflow-y-auto', 'px-3', 'md:-mx-4', 'md:px-4'])
    )
    expect(wrapper.get('[data-testid="agent-supply-content"]').classes()).toContain('space-y-3')
    expect(wrapper.get('[data-testid="agent-supply-status-filter-select"]').classes()).toEqual(
      expect.arrayContaining(['w-24', 'shrink-0', 'sm:hidden'])
    )
    expect(wrapper.get('#agent-supply-status-filter-label').attributes('for')).toBe('agent-supply-status-filter')
    expect(wrapper.get('[data-testid="agent-supply-status-filter-select"]').attributes('id')).toBe('agent-supply-status-filter-trigger')
    expect(wrapper.get('[data-testid="agent-supply-status-filter-select"]').attributes('aria-labelledby')).toBe('agent-supply-status-filter-label')
    expect(wrapper.get('[data-testid="agent-supply-status-filter-chip-failed"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="agent-supply-status-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="agent-supply-status-filter-tabs"]').element.parentElement?.classList.contains('sm:inline-flex')).toBe(true)
  })

  it('uses compact expandable rows for desktop supply management', async () => {
    setupAppStore()
    const wrapper = await mountAgentSupply()

    const desktopRows = wrapper.findAll('[data-testid="agent-supply-desktop-row"]')
    expect(desktopRows).toHaveLength(2)
    expect(desktopRows[0]!.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:grid', 'sm:py-0']))
    expect(desktopRows[0]!.get('[data-testid="agent-supply-desktop-actions"]').classes()).toContain('border-l')
    expect(desktopRows[0]!.find('[data-testid="agent-supply-desktop-details"]').exists()).toBe(false)
    expect(desktopRows[0]!.get('[data-testid="agent-supply-desktop-agent"]').getComponent(IdenticonAvatar).props('kind')).toBe('agent')
    expect(desktopRows[0]!.findAll(':scope > div').slice(0, 2).map(field => field.attributes('data-testid'))).toEqual([
      'agent-supply-desktop-agent',
      'agent-supply-desktop-order'
    ])

    await desktopRows[0]!.trigger('click')
    const details = desktopRows[0]!.get('[data-testid="agent-supply-desktop-details"]')
    const fields = details.findAll(':scope > *').slice(0, 7)
    expect(fields[2]!.text()).toContain('完成')
    expect(fields[4]!.text()).toContain('卡密')
    expect(fields[6]!.text()).toContain('单价')
    expect(fields[6]!.classes()).toContain('text-center')

    expect(wrapper.find('[data-testid="agent-supply-mobile-card"]').exists()).toBe(false)
  })

  it('aligns the desktop quantity and amount divider to the search and filter midpoint', async () => {
    setListViewport(true, 640, 1280)
    setupAppStore()
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 120, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 122, width: 291, height: 32 }),
        'agent-supply-desktop-row': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 56 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountAgentSupply()
    await flushPromises()

    expect(wrapper.get('[data-testid="agent-supply-desktop-row"]').attributes('data-grid-template')).toBe(
      '373.33px 233.33px 233.33px 64px 104px 76px 115px'
    )
  })

  it('mounts supply cards only below the desktop breakpoint', async () => {
    setListViewport(false)
    setupAppStore()
    const wrapper = await mountAgentSupply()

    expect(wrapper.find('[data-testid="agent-supply-desktop-row"]').exists()).toBe(false)
    const mobileCards = wrapper.findAll('[data-testid="agent-supply-mobile-card"]')
    expect(mobileCards).toHaveLength(2)
    expect(mobileCards[0]!.classes()).toContain('sm:hidden')
  })

  it('places an icon-only create action after the app selector on mobile', async () => {
    setupAppStore()
    const wrapper = await mountAgentSupply()

    const desktopCreateButton = document.querySelector<HTMLButtonElement>('#page-header-actions [data-testid="agent-supply-desktop-create-button"]')
    expect(desktopCreateButton).not.toBeNull()
    expect(desktopCreateButton?.classList.contains('hidden')).toBe(true)
    expect(desktopCreateButton?.classList.contains('sm:inline-flex')).toBe(true)

    const mobileCreateButton = filterActionButtonByLabel('新建')
    expect(mobileCreateButton.closest('#app-filter-actions')).not.toBeNull()
    expect(mobileCreateButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileCreateButton.textContent?.trim()).toBe('')

    mobileCreateButton.click()
    await flushPromises()

    expect(wrapper.text()).toContain('选择代理商和商品，配置供货数量')
  })

  it('reloads orders with keyword and status filters', async () => {
    setupAppStore()
    const wrapper = await mountAgentSupply()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('Gold')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('agents/supply', {
      params: {
        app_id: 'app-1',
        keyword: 'Gold'
      }
    })

    await wrapper.get('[data-testid="agent-supply-status-filter-chip-failed"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('agents/supply', {
      params: {
        app_id: 'app-1',
        status: 'failed',
        keyword: 'Gold'
      }
    })
  })

  it('renders supply order business fields', async () => {
    setupAppStore()
    const wrapper = await mountAgentSupply()

    expect(wrapper.text()).toContain('SUP-20260517-0001')
    expect(wrapper.text()).toContain('Gold Agent')
    expect(wrapper.text()).toContain('月度会员')
    expect(wrapper.text()).toContain('20')
    expect(wrapper.text()).toContain('¥418.60')
    expect(wrapper.text()).toContain('¥20.93/张')
    expect(wrapper.text()).toContain('待处理')
    expect(wrapper.text()).toContain('失败')
  })

  it('shows empty state and create supply entry', async () => {
    setupAppStore()
    mockSupplyResponses([])
    const wrapper = await mountAgentSupply()

    expect(wrapper.text()).toContain('暂无供货订单')
    expect(document.querySelector('#page-header-actions [data-testid="agent-supply-desktop-create-button"]')).not.toBeNull()
    expect(document.querySelector('#app-filter-actions [data-testid="agent-supply-mobile-create-button"]')).not.toBeNull()
    expect(wrapper.findComponent(ListEmptyState).findAll('button')).toHaveLength(0)
  })

  it('shows error state and toast when supply list fails', async () => {
    setupAppStore()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'agents/supply') {
        return Promise.reject({ response: { data: { message: '供货失败' } } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountAgentSupply()

    expect(wrapper.text()).toContain('供货订单暂时不可用')
    expect(wrapper.text()).toContain('供货失败')
    expect(toast.error).toHaveBeenCalledWith('供货失败')
  })

  it('validates and creates a supply order through backend API', async () => {
    setupAppStore()
    mockSupplyResponses([])
    const wrapper = await mountAgentSupply()

    headerButtonByText('新建').click()
    await flushPromises()

    expect(wrapper.get('label[for="agent-supply-order-agent"]').text()).toBe('选择代理商')
    expect(wrapper.find('#agent-supply-order-agent').exists()).toBe(true)
    expect(wrapper.get('label[for="agent-supply-order-product"]').text()).toBe('选择商品')
    expect(wrapper.find('#agent-supply-order-product').exists()).toBe(true)
    expect(wrapper.get('label[for="agent-supply-order-quantity"]').text()).toBe('数量')
    expect(wrapper.find('#agent-supply-order-quantity').exists()).toBe(true)
    expect(wrapper.get('label[for="agent-supply-order-remark"]').text()).toBe('备注')
    expect(wrapper.find('#agent-supply-order-remark').exists()).toBe(true)

    await exactButtonByText(wrapper, '创建订单').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('请选择代理商和商品')

    expect(mockedApiGet).toHaveBeenCalledWith('agents', { params: { status: 'active', page_size: 100 } })
    expect(mockedApiGet).toHaveBeenCalledWith('/market/products', { params: { app_id: 'app-1', status: 'active', page_size: 100 } })
    expect(wrapper.text()).toContain('Gold Agent')
    expect(wrapper.text()).not.toContain('Other App Agent')
    expect(wrapper.text()).toContain('月度会员')
    expect(wrapper.text()).not.toContain('下架商品')

    await buttonByText(wrapper, 'Gold Agent').trigger('click')
    await buttonByText(wrapper, '月度会员').trigger('click')
    await wrapper.get<HTMLInputElement>('input[type="number"]').setValue(3)
    await exactButtonByText(wrapper, '创建订单').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('agents/supply', {
      app_id: 'app-1',
      agent_id: 'agent-1',
      product_id: 'product-1',
      quantity: 3,
      remark: ''
    })
    expect(toast.success).toHaveBeenCalledWith('供货订单已创建')
    expect(mockedApiGet).toHaveBeenLastCalledWith('agents/supply', { params: { app_id: 'app-1' } })
  })

  it('loads authorized agents and products beyond the first response page', async () => {
    setupAppStore()
    const firstPageAgents = Array.from({ length: 100 }, (_, index) => ({
      ...supplyAgents[0]!,
      id: `agent-${index + 1}`,
      name: `Agent ${index + 1}`
    }))
    const secondPageAgent = { ...supplyAgents[0]!, id: 'agent-101', name: 'Agent 101' }
    const firstPageProducts = Array.from({ length: 100 }, (_, index) => ({
      ...supplyProducts[0]!,
      id: `product-${index + 1}`,
      name: `Product ${index + 1}`
    }))
    const secondPageProduct = { ...supplyProducts[0]!, id: 'product-101', name: 'Product 101' }

    mockedApiGet.mockImplementation((url, config) => {
      if (url === 'agents/supply') {
        return Promise.resolve({ data: { items: [] } })
      }
      if (url === 'agents') {
        const page = Number(config?.params?.page ?? 1)
        return Promise.resolve({
          data: {
            total: 101,
            items: page === 1 ? firstPageAgents : [secondPageAgent]
          }
        })
      }
      if (url === '/market/products') {
        const page = Number(config?.params?.page ?? 1)
        return Promise.resolve({
          data: {
            total: 101,
            items: page === 1 ? firstPageProducts : [secondPageProduct]
          }
        })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountAgentSupply()
    headerButtonByText('新建').click()
    await flushPromises()

    expect(wrapper.text()).toContain('Agent 101')
    expect(wrapper.text()).toContain('Product 101')
    expect(mockedApiGet).toHaveBeenCalledWith('agents', { params: { status: 'active', page: 2, page_size: 100 } })
    expect(mockedApiGet).toHaveBeenCalledWith('/market/products', { params: { app_id: 'app-1', status: 'active', page: 2, page_size: 100 } })
  })

  it('shows create error and keeps dialog open when backend rejects supply order', async () => {
    setupAppStore()
    const wrapper = await mountAgentSupply()

    await headerButtonByText('新建').click()
    await flushPromises()

    await buttonByText(wrapper, 'Gold Agent').trigger('click')
    await buttonByText(wrapper, '月度会员').trigger('click')
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '代理商余额不足' } } })
    mockedApiGet.mockClear()

    await exactButtonByText(wrapper, '创建订单').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('agents/supply', expect.objectContaining({
      app_id: 'app-1',
      agent_id: 'agent-1',
      product_id: 'product-1'
    }))
    expect(toast.error).toHaveBeenCalledWith('代理商余额不足')
    expect(mockedApiGet).not.toHaveBeenCalledWith('agents/supply', expect.anything())
    expect(wrapper.text()).toContain('新建供货')
  })

  it('processes pending order and retries failed order', async () => {
    setupAppStore()
    const wrapper = await mountAgentSupply()
    mockedApiPost.mockResolvedValueOnce({ data: { message: '已铸 20 张，游商在供货订单里取卡号', count: 20 } })

    await exactButtonByText(wrapper, '处理').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/agents/supply/SUP-20260517-0001/process')
    expect(toast.success).toHaveBeenCalledWith('已铸 20 张，游商在供货订单里取卡号')

    await exactButtonByText(wrapper, '重试').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/agents/supply/SUP-20260517-0002/retry')
    expect(toast.info).toHaveBeenCalledWith('订单已重置')
  })

  it('repairs or cancels manual-review snapshots without exposing normal order actions', async () => {
    setupAppStore()
    mockSupplyResponses([manualReviewOrder])
    const wrapper = await mountAgentSupply()

    const row = wrapper.get('[data-testid="agent-supply-desktop-row"]')
    const actions = row.get('[data-testid="agent-supply-desktop-actions"]')
    expect(row.text()).toContain('待处理')
    expect(actions.classes()).toContain('justify-around')
    expect(actions.findAll('button').map(button => button.attributes('aria-label'))).toEqual(['修复快照', '取消供货订单'])
    expect(actions.text()).not.toContain('处理')
    expect(actions.text()).not.toContain('重试')

    await actions.get('[aria-label="修复快照"]').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/market/products', {
      params: { app_id: 'app-1', status: 'active', page_size: 100 }
    })
    expect(wrapper.get('[data-testid="agent-supply-snapshot-repair-dialog"]').text()).toContain('修复供货快照')
    expect(wrapper.get('[data-testid="agent-supply-snapshot-repair-dialog"]').text()).not.toContain('下架商品')

    await buttonByText(wrapper, '月度会员').trigger('click')
    await exactButtonByText(wrapper, '确认修复').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/agents/supply/SUP-20260517-MANUAL/snapshot', {
      product_id: 'product-1'
    })

    await actions.get('[aria-label="取消供货订单"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/agents/supply/SUP-20260517-MANUAL/cancel')
  })

  it('shows process error and keeps pending order unchanged when process fails', async () => {
    setupAppStore()
    const wrapper = await mountAgentSupply()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '处理供货失败' } } })

    await exactButtonByText(wrapper, '处理').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/agents/supply/SUP-20260517-0001/process')
    expect(toast.error).toHaveBeenCalledWith('处理供货失败')
    expect(wrapper.text()).toContain('待处理')
    expect(exactButtonByText(wrapper, '处理')).toBeTruthy()
  })

  it('shows retry error and keeps failed order unchanged when retry fails', async () => {
    setupAppStore()
    const wrapper = await mountAgentSupply()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '重试供货失败' } } })

    await exactButtonByText(wrapper, '重试').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/agents/supply/SUP-20260517-0002/retry')
    expect(toast.error).toHaveBeenCalledWith('重试供货失败')
    expect(wrapper.text()).toContain('失败')
    expect(exactButtonByText(wrapper, '重试')).toBeTruthy()
  })

  it('opens order detail dialog from row action', async () => {
    setupAppStore()
    const wrapper = await mountAgentSupply()

    await wrapper.get('button[aria-label="查看详情"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('订单详情')
    expect(wrapper.text()).toContain('订单信息')
    expect(wrapper.text()).toContain('订单概况')
    expect(mockedApiGet).toHaveBeenCalledWith('agents/supply/SUP-20260517-0001')
    expect(wrapper.text()).toContain('未铸卡')
    expect(wrapper.find('[data-testid="supply-order-cards"]').exists()).toBe(false)
    const mobileInfo = wrapper.get('[data-testid="agent-supply-detail-mobile-info"]')
    expect(mobileInfo.classes()).toContain('sm:hidden')
    expect(mobileInfo.classes()).not.toContain('hidden')
    expect(mobileInfo.text()).toContain('Gold Agent')
    expect(mobileInfo.text()).toContain('SUP-20260517-0001')
    expect(wrapper.get('[data-testid="agent-supply-detail-mobile-summary"]').classes()).toContain('sm:hidden')
    expect(wrapper.get('[data-testid="agent-supply-detail-mobile-product"]').text()).toBe('月度会员')
    expect(wrapper.get('[data-testid="agent-supply-detail-mobile-quantity"]').text()).toContain('数量')
    expect(wrapper.get('[data-testid="agent-supply-detail-mobile-quantity"]').text()).toContain('20 张')
    expect(wrapper.get('[data-testid="agent-supply-detail-mobile-quantity"]').classes()).toContain('mt-1')
    expect(wrapper.get('[data-testid="agent-supply-detail-mobile-total"]').text()).toContain('总金额')
    expect(wrapper.get('[data-testid="agent-supply-detail-mobile-total"]').classes()).toContain('mt-1')
    expect(wrapper.get('[data-testid="agent-supply-detail-time-created"]').classes()).toContain('max-sm:pr-20')
  })

  it('shows a processed order by state counts and its batch without card numbers', async () => {
    setupAppStore()
    mockSupplyResponses([completedOrder])
    const wrapper = await mountAgentSupply()

    await wrapper.get('button[aria-label="查看详情"]').trigger('click')
    await flushPromises()

    const cards = wrapper.get('[data-testid="supply-order-cards"]')
    expect(cards.get('[data-testid="supply-order-cards-total"]').text()).toContain('20')
    expect(cards.get('[data-testid="supply-order-count-unused"]').text()).toBe('14未兑')
    expect(cards.get('[data-testid="supply-order-count-redeemed"]').text()).toBe('4已兑')
    expect(cards.get('[data-testid="supply-order-count-expired"]').text()).toBe('1过期')
    expect(cards.get('[data-testid="supply-order-count-revoked"]').text()).toBe('1吊销')
    expect(cards.find('[data-testid="supply-order-fetch-codes"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('CARD-')

    await cards.get('[data-testid="supply-order-view-batch"]').trigger('click')
    expect(routerPush).toHaveBeenCalledWith({ path: '/license/cards', query: { batch: 'batch-done' } })
  })

  it('refreshes supply orders successfully', async () => {
    setupAppStore()
    await mountAgentSupply()
    mockedApiGet.mockClear()

    headerButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('agents/supply', { params: { app_id: 'app-1' } })
    expect(toast.success).toHaveBeenCalledWith('供货订单已刷新')
  })

  it('keeps cached supply orders and shows stale alert when refresh fails', async () => {
    setupAppStore()
    const wrapper = await mountAgentSupply()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'agents/supply') {
        return Promise.reject({ response: { data: { message: '刷新供货失败' } } })
      }
      return Promise.resolve({ data: {} })
    })

    headerButtonByText('刷新').click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的供货订单')
    expect(wrapper.text()).toContain('SUP-20260517-0001')
    expect(toast.error).toHaveBeenCalledWith('刷新供货失败')
  })

  it('reloads module status and supply orders when current app changes', async () => {
    setupAppStore()
    await mountAgentSupply()
    mockedApiGet.mockClear()
    checkModuleStatus.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('agents/supply', { params: { app_id: 'app-2' } })
  })
})

describe('AgentSupply on the agent portal', () => {
  beforeEach(() => {
    setListViewport(true)
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="app-filter-actions"></div><div id="page-header-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    mockSupplyResponses([orders[0]!, manualReviewOrder, completedOrder])
    mockedApiPost.mockResolvedValue({ data: {} })
    signInAsAgent()
    setupAppStore()
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('lists only his own orders through the agent API without owner actions', async () => {
    const wrapper = await mountAgentSupply()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/supply/orders', { params: { app_id: 'app-1' } })
    expect(mockedApiGet).not.toHaveBeenCalledWith('agents/supply', expect.anything())
    const rows = wrapper.findAll('[data-testid="agent-supply-desktop-row"]')
    expect(rows).toHaveLength(3)
    for (const row of rows) {
      expect(row.get('[data-testid="agent-supply-desktop-actions"]').findAll('button').map(button => button.attributes('aria-label'))).toEqual(['查看详情'])
    }
  })

  it('fetches the redeemable card numbers of a processed order each time he asks', async () => {
    mockedApiPost.mockResolvedValue({ data: { batch_id: 'batch-done', codes: ['CARD-A', 'CARD-B'], count: 2 } })
    const wrapper = await mountAgentSupply()

    await wrapper.findAll('button[aria-label="查看详情"]')[2]!.trigger('click')
    await flushPromises()
    expect(mockedApiGet).toHaveBeenCalledWith('/agent/supply/orders/SUP-20260517-DONE')

    await wrapper.get('[data-testid="supply-order-view-batch"]').trigger('click')
    expect(routerPush).toHaveBeenCalledWith({ path: '/agent-portal/cards', query: { batch: 'batch-done' } })

    await wrapper.get('[data-testid="supply-order-fetch-codes"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledTimes(1)
    expect(mockedApiPost).toHaveBeenCalledWith('/agent/supply/orders/SUP-20260517-DONE/codes')
    const dialog = wrapper.get('[data-testid="supply-order-codes-dialog"]')
    expect(dialog.get('[data-testid="supply-order-codes-summary"]').text()).toContain('还能兑换 2 张')
    expect(dialog.findAll('[data-testid="supply-order-codes-list"] li').map(item => item.text())).toEqual(['CARD-A', 'CARD-B'])
    expect(dialog.find('[data-testid="supply-order-codes-copy"]').exists()).toBe(true)
    expect(dialog.find('[data-testid="supply-order-codes-download"]').exists()).toBe(true)

    await dialog.get('[data-testid="supply-order-codes-done"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="supply-order-codes-dialog"]').exists()).toBe(false)

    await wrapper.get('[data-testid="supply-order-fetch-codes"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledTimes(2)
  })

  it('says when no card is left to fetch and retries after an error', async () => {
    mockedApiPost
      .mockRejectedValueOnce({ response: { status: 500, data: { error: '取卡号失败，请稍后再试' } } })
      .mockResolvedValueOnce({ data: { batch_id: 'batch-done', codes: [], count: 0 } })
    const wrapper = await mountAgentSupply()

    await wrapper.findAll('button[aria-label="查看详情"]')[2]!.trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="supply-order-fetch-codes"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="supply-order-codes-error"]').text()).toContain('取卡号失败，请稍后再试')
    await wrapper.get('[data-testid="supply-order-codes-retry"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="supply-order-codes-empty"]').text()).toContain('没有还能兑换的卡')
    expect(wrapper.find('[data-testid="supply-order-codes-copy"]').exists()).toBe(false)
  })

  it('offers neither batch nor numbers before the order is processed', async () => {
    const wrapper = await mountAgentSupply()

    await wrapper.findAll('button[aria-label="查看详情"]')[0]!.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('订单详情')
    expect(wrapper.find('[data-testid="supply-order-cards"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="supply-order-fetch-codes"]').exists()).toBe(false)
  })

  it('creates his own supply order with only a product to pick', async () => {
    const wrapper = await mountAgentSupply()

    headerButtonByText('新建').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/products', { params: { app_id: 'app-1' } })
    expect(mockedApiGet).not.toHaveBeenCalledWith('agents', expect.anything())
    const dialog = wrapper.get('[data-testid="agent-supply-create-dialog"]')
    expect(dialog.find('#agent-supply-order-agent-label').exists()).toBe(false)
    expect(dialog.text()).not.toContain('下架商品')

    await buttonByText(wrapper, '月度会员').trigger('click')
    await wrapper.get('#agent-supply-order-quantity').setValue('5')
    await exactButtonByText(wrapper, '创建订单').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/agent/supply/orders', {
      app_id: 'app-1',
      product_id: 'product-1',
      quantity: 5,
      remark: ''
    })
    expect(toast.success).toHaveBeenCalledWith('供货订单已创建')
  })
})
