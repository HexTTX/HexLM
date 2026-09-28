import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ref } from 'vue'
import AgentAudit from './AgentAudit.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { CardFetchRecord } from '@/types'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn()
}

const moduleDisabled = ref(false)
const moduleLoading = ref(false)
const checkModuleStatus = vi.fn()
const goToAppConfig = vi.fn()
const routerPush = vi.fn()

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn()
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

vi.mock('vue-router', async importOriginal => {
  const actual = await importOriginal<typeof import('vue-router')>()
  return {
    ...actual,
    useRouter: () => ({ push: routerPush })
  }
})

vi.mock('@vueuse/core', async importOriginal => {
  const actual = await importOriginal<typeof import('@vueuse/core')>()
  return {
    ...actual,
    useDebounceFn: (fn: () => void) => fn
  }
})

const mockedApiGet = vi.mocked(api.get)

const records: CardFetchRecord[] = [
  {
    id: 'fetch-1',
    created_at: '2026-05-17T02:03:04Z',
    app_id: 'app-1',
    agent_id: 'agent-1',
    agent_name: 'Gold Agent',
    supply_order_no: 'SUP-20260517-0001',
    batch_id: 'batch-1',
    product_name: '月度会员',
    count: 8
  },
  {
    id: 'fetch-2',
    created_at: '2026-05-17T01:02:03Z',
    app_id: 'app-1',
    agent_id: 'agent-2',
    agent_name: 'Silver Agent',
    supply_order_no: 'SUP-20260517-0002',
    batch_id: 'batch-2',
    product_name: '点数包-500',
    count: 3
  }
]

function mockRecords(items = records, total = items.length) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'agents/audit') {
      return Promise.resolve({ data: { items: items.map(item => ({ ...item })), total } })
    }
    return Promise.resolve({ data: {} })
  })
}

function setupAppStore(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [{ app_id: 'app-1', name: 'Main App', status: 'active' }]
  appStore.setCurrentApp(currentAppId)
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountAudit() {
  const wrapper = mount(AgentAudit, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

describe('AgentAudit', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="app-header-actions"></div><div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    moduleDisabled.value = false
    moduleLoading.value = false
    vi.clearAllMocks()
    mockRecords()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
  })

  it('shows the module disabled state without asking for records', async () => {
    setupAppStore()
    moduleDisabled.value = true
    const wrapper = await mountAudit()

    expect(wrapper.text()).toContain('游商机构已禁用')
    expect(mockedApiGet).not.toHaveBeenCalled()
  })

  it('asks for a line first when there is none', async () => {
    setupAppStore(null)
    const wrapper = await mountAudit()

    expect(wrapper.get('[data-testid="agent-audit-empty-lines"]').text()).toContain('还没有软件线，请先创建应用')
    expect(mockedApiGet).not.toHaveBeenCalled()
  })

  it('lists one row per fetch with agent, supply order, product, count and time', async () => {
    setupAppStore()
    const wrapper = await mountAudit()

    expect(mockedApiGet).toHaveBeenCalledWith('agents/audit', { params: { app_id: 'app-1', page: 1, page_size: 20 } })
    const rows = wrapper.findAll('[data-testid="card-fetch-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.get('[data-testid="card-fetch-agent-name"]').text()).toBe('Gold Agent')
    expect(rows[0]!.get('[data-testid="card-fetch-order-cell"]').text()).toBe('SUP-20260517-0001')
    expect(rows[0]!.get('[data-testid="card-fetch-product-cell"]').text()).toBe('月度会员')
    expect(rows[0]!.get('[data-testid="card-fetch-count-cell"]').text()).toBe('8 张')
    expect(rows[0]!.get('[data-testid="card-fetch-time-cell"]').text()).toMatch(/^2026-05-17 \d{2}:\d{2}$/)
    expect(document.querySelector('[data-testid="agent-audit-footer-count"]')?.textContent).toContain('2')
  })

  it('has no status filter, card column, export or per-card dialog', async () => {
    setupAppStore()
    const wrapper = await mountAudit()

    expect(wrapper.find('[data-testid="agent-audit-status-filter-tabs"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('卡密详情')
    expect(wrapper.text()).not.toContain('导出')
    expect(document.body.textContent).not.toContain('导出')
    expect(wrapper.get('#agent-audit-search').attributes('placeholder')).toBe('搜索代理商或供货单号')
  })

  it('opens the batch of the supply order on the card page', async () => {
    setupAppStore()
    const wrapper = await mountAudit()

    await wrapper.findAll('[data-testid="card-fetch-row"]')[1]!.trigger('click')
    expect(routerPush).toHaveBeenCalledWith({ path: '/license/cards', query: { batch: 'batch-2' } })

    await wrapper.findAll('[data-testid="card-fetch-row"]')[0]!.trigger('keydown', { key: 'Enter' })
    expect(routerPush).toHaveBeenCalledWith({ path: '/license/cards', query: { batch: 'batch-1' } })
  })

  it('searches by agent or supply order and clears the search from the empty result', async () => {
    setupAppStore()
    const wrapper = await mountAudit()
    mockRecords([])

    await wrapper.get('#agent-audit-search').setValue('  SUP-9  ')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('agents/audit', { params: { app_id: 'app-1', page: 1, page_size: 20, keyword: 'SUP-9' } })
    expect(wrapper.get('[data-testid="agent-audit-empty-filtered"]').text()).toContain('没有匹配的提卡记录')

    await wrapper.get('[data-testid="agent-audit-clear-filters"]').trigger('click')
    await flushPromises()
    expect(mockedApiGet).toHaveBeenLastCalledWith('agents/audit', { params: { app_id: 'app-1', page: 1, page_size: 20 } })
  })

  it('says where records come from when there are none yet', async () => {
    setupAppStore()
    mockRecords([])
    const wrapper = await mountAudit()

    const empty = wrapper.get('[data-testid="agent-audit-empty"]')
    expect(empty.text()).toContain('还没有提卡记录')
    expect(empty.get('[data-testid="list-empty-description"]').text()).toBe('游商在供货订单里取卡号后，会记在这里')
  })

  it('shows an error card with a reload when the first load fails', async () => {
    setupAppStore()
    mockedApiGet.mockRejectedValueOnce({ response: { status: 500, data: { error: '提卡审计暂时不可用，请稍后再试' } } })
    const wrapper = await mountAudit()

    expect(wrapper.text()).toContain('提卡审计暂时不可用')
    expect(toast.error).not.toHaveBeenCalled()
    const reload = wrapper.findAll('button').find(button => button.text() === '重新加载')
    expect(reload).toBeTruthy()

    await reload!.trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="card-fetch-row"]')).toHaveLength(2)
  })

  it('keeps the last rows with a stale banner when a refresh fails', async () => {
    setupAppStore()
    const wrapper = await mountAudit()
    mockedApiGet.mockRejectedValueOnce({ response: { status: 500, data: { error: '提卡审计暂时不可用，请稍后再试' } } })

    const refresh = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find(button => button.textContent?.includes('刷新'))
    refresh!.click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的提卡记录')
    expect(wrapper.findAll('[data-testid="card-fetch-row"]')).toHaveLength(2)
  })

  it('pages through the records', async () => {
    setupAppStore()
    mockRecords(records, 45)
    const wrapper = await mountAudit()

    await wrapper.get('[data-testid="agent-audit-pagination-next"]').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('agents/audit', { params: { app_id: 'app-1', page: 2, page_size: 20 } })
    expect(wrapper.text()).toContain('2 / 3')
  })

  it('checks the module and reloads from the first page when the line changes', async () => {
    setupAppStore()
    await mountAudit()
    checkModuleStatus.mockClear()
    mockedApiGet.mockClear()

    useAppStore().setCurrentApp('app-2')
    await flushPromises()

    expect(checkModuleStatus).toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('agents/audit', { params: { app_id: 'app-2', page: 1, page_size: 20 } })
  })
})
