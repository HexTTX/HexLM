/******************************************************************************
 *  File: frontend/src/views/audit/BalanceDetail.test.ts
 *  Description: Frontend module for BalanceDetail test, with helpers and types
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
import { createPinia, setActivePinia } from 'pinia'
import BalanceDetail from './BalanceDetail.vue'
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
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' }
}))

const mockedApiGet = vi.mocked(api.get)

const adminRecords = [
  {
    log_id: 'bal-1',
    created_at: '2026-05-18T08:30:00Z',
    app_id: 'app-1',
    license_user_id: 'license-user-1',
    username: 'HexUser',
    type: 'recharge',
    time_change: 60,
    points_change: 10,
    before_time: 0,
    before_points: 0,
    after_time: 60,
    after_points: 10,
    related_type: 'card',
    related_id: 'card-1',
    remark: '激活月卡',
    user_id: 'admin-1'
  },
  {
    log_id: 'bal-2',
    created_at: '2026-05-18T09:00:00Z',
    app_id: 'app-1',
    license_user_id: 'license-user-2',
    username: 'CostUser',
    type: 'deduct',
    time_change: -15,
    points_change: -3,
    before_time: 60,
    before_points: 10,
    after_time: 45,
    after_points: 7,
    related_type: 'admin',
    related_id: 'adjust-1',
    remark: '违规扣除',
    user_id: 'admin-1'
  }
]

const adminStats = {
  total: 2,
  time_in: 60,
  time_out: 15,
  points_in: 10,
  points_out: 3,
  balance: 0,
  total_income: 0,
  total_expense: 0
}

const agentRecords = [
  {
    id: 'agent-bal-1',
    created_at: '2026-05-18T10:00:00Z',
    type: 'expense',
    amount: 25.5,
    balance_after: 74.5,
    description: '购买月卡套餐'
  }
]

const agentStats = {
  total: 1,
  time_in: 0,
  time_out: 0,
  points_in: 0,
  points_out: 0,
  balance: 74.5,
  total_income: 100,
  total_expense: 25.5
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

function mockBalanceResponses() {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/logs/balance') {
      return Promise.resolve({ data: { items: adminRecords.map(item => ({ ...item })) } })
    }
    if (url === '/logs/balance/stats') {
      return Promise.resolve({ data: { ...adminStats } })
    }
    if (url === '/agent/balance/records') {
      return Promise.resolve({ data: { items: agentRecords.map(item => ({ ...item })) } })
    }
    if (url === '/agent/balance/stats') {
      return Promise.resolve({ data: { ...agentStats } })
    }
    return Promise.resolve({ data: {} })
  })
}

async function mountBalanceDetail() {
  const wrapper = mount(BalanceDetail, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#balance-search')
}

function teleportedButtonByText(text: string) {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.includes(text))
  if (!button) throw new Error(`Teleported button not found: ${text}`)
  return button
}

describe('BalanceDetail', () => {
  let createObjectURL: ReturnType<typeof vi.fn>
  let revokeObjectURL: ReturnType<typeof vi.fn>
  let clickSpy: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div>'
    vi.clearAllMocks()
    mockBalanceResponses()
    createObjectURL = vi.fn(() => 'blob:balance-detail')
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
    vi.runOnlyPendingTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('skips balance requests without current app', async () => {
    setupUser()
    setupCurrentApp(null)
    const wrapper = await mountBalanceDetail()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无数据，请先创建应用')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
    expect(teleportedButtonByText('刷新').hasAttribute('disabled')).toBe(true)
  })

  it('loads admin balance details and renders rows', async () => {
    setupUser('admin')
    setupCurrentApp()
    const wrapper = await mountBalanceDetail()

    expect(mockedApiGet).toHaveBeenCalledWith('/logs/balance', {
      params: {
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('充值')
    expect(wrapper.text()).toContain('HexUser')
    expect(wrapper.text()).toContain('ID: license-user-1')
    expect(wrapper.text()).toContain('+60 分钟')
    expect(wrapper.text()).toContain('+10')
    expect(wrapper.text()).toContain('激活月卡')
    expect(wrapper.text()).toContain('扣除')
    expect(wrapper.text()).toContain('CostUser')
    expect(wrapper.text()).toContain('-15 分钟')
    expect(wrapper.text()).toContain('-3')
    expect(wrapper.text()).toContain('违规扣除')
    expect(searchInput(wrapper).classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="balance-type-filter-tabs"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="balance-detail-page"]').classes()).toContain('overflow-hidden')
    expect(wrapper.get('[data-testid="balance-detail-list-scroll"]').classes()).toEqual(
      expect.arrayContaining(['-mx-3', 'overflow-y-auto', 'px-3', 'md:-mx-4', 'md:px-4'])
    )
    expect(wrapper.get('[data-testid="balance-detail-content"]').classes()).toContain('space-y-3')
    expect(wrapper.findAll('th').every(header => header.attributes('scope') === 'col')).toBe(true)
  })

  it('reloads admin records with keyword and type filters', async () => {
    setupUser('admin')
    setupCurrentApp()
    const wrapper = await mountBalanceDetail()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('月卡')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/logs/balance', {
      params: {
        app_id: 'app-1',
        keyword: '月卡'
      }
    })

    await wrapper.get('[data-testid="balance-type-filter-chip-deduct"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/logs/balance', {
      params: {
        app_id: 'app-1',
        type: 'deduct',
        keyword: '月卡'
      }
    })
  })

  it('loads agent balance records with agent endpoints', async () => {
    setupUser('agent')
    setupCurrentApp()
    const wrapper = await mountBalanceDetail()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/balance/records', {
      params: {
        app_id: 'app-1'
      }
    })
    expect(wrapper.findAll('th').every(header => header.attributes('scope') === 'col')).toBe(true)
    expect(wrapper.text()).toContain('支出')
    expect(wrapper.text()).toContain('-25.50')
    expect(wrapper.text()).toContain('购买月卡套餐')

    mockedApiGet.mockClear()
    await wrapper.get('[data-testid="balance-type-filter-chip-expense"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/agent/balance/records', {
      params: {
        app_id: 'app-1',
        type: 'expense'
      }
    })
  })

  it('refreshes records successfully', async () => {
    setupUser('admin')
    setupCurrentApp()
    await mountBalanceDetail()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/logs/balance', {
      params: {
        app_id: 'app-1'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('余额明细已刷新')
  })

  it('exports admin balance details as csv', async () => {
    setupUser('admin')
    setupCurrentApp()
    await mountBalanceDetail()
    mockedApiGet.mockClear()

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/logs/balance', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob))
    expect(clickSpy).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:balance-detail')
    expect(toast.success).toHaveBeenCalledWith('已导出 2 条余额明细')
  })

  it('shows export error and skips csv download when export request fails', async () => {
    setupUser('admin')
    setupCurrentApp()
    await mountBalanceDetail()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/logs/balance') {
        return Promise.reject({ response: { data: { message: '导出余额明细失败' } } })
      }
      if (url === '/logs/balance/stats') {
        return Promise.resolve({ data: { ...adminStats } })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/logs/balance', {
      params: {
        page: 1,
        page_size: 100,
        app_id: 'app-1'
      }
    })
    expect(toast.error).toHaveBeenCalledWith('导出余额明细失败')
    expect(createObjectURL).not.toHaveBeenCalled()
    expect(clickSpy).not.toHaveBeenCalled()
    expect(revokeObjectURL).not.toHaveBeenCalled()
  })

  it('shows initial load error and stale data on refresh failure', async () => {
    setupUser('admin')
    setupCurrentApp()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/logs/balance') {
        return Promise.reject({ response: { data: { message: '余额明细失败' } } })
      }
      if (url === '/logs/balance/stats') {
        return Promise.resolve({ data: { ...adminStats } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountBalanceDetail()

    expect(wrapper.text()).toContain('余额明细暂时不可用')
    expect(wrapper.text()).toContain('余额明细失败')
    expect(toast.error).toHaveBeenCalledWith('余额明细失败')
    wrapper.unmount()
    document.body.innerHTML = '<div id="page-header-actions"></div>'

    mockBalanceResponses()
    const cachedWrapper = await mountBalanceDetail()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/logs/balance') {
        return Promise.reject({ response: { data: { message: '刷新失败' } } })
      }
      if (url === '/logs/balance/stats') {
        return Promise.resolve({ data: { ...adminStats } })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(cachedWrapper.text()).toContain('当前显示的是上次成功加载的余额明细')
    expect(cachedWrapper.text()).toContain('刷新失败')
    expect(cachedWrapper.text()).toContain('HexUser')
  })

  it('reloads admin balance records when current app changes', async () => {
    setupUser('admin')
    setupCurrentApp()
    await mountBalanceDetail()
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/logs/balance', {
      params: {
        app_id: 'app-2'
      }
    })
  })

  it('clears cached balance records and stats when current app is cleared', async () => {
    setupUser('admin')
    setupCurrentApp()
    const wrapper = await mountBalanceDetail()
    expect(wrapper.text()).toContain('HexUser')
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp(null)
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无数据，请先创建应用')
    expect(wrapper.text()).not.toContain('HexUser')
    expect(teleportedButtonByText('刷新').hasAttribute('disabled')).toBe(true)
  })
})
