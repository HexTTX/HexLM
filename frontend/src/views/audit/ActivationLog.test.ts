/******************************************************************************
 *  File: frontend/src/views/audit/ActivationLog.test.ts
 *  Description: Frontend module for ActivationLog test, with helpers and types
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
import ActivationLog from './ActivationLog.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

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

const mockedApiGet = vi.mocked(api.get)

const records = [
  {
    log_id: 'act-1',
    created_at: '2026-05-18T08:30:00Z',
    app_id: 'app-1',
    card_id: 'card-1',
    card_code: 'CARD-001',
    card_type: 'time',
    license_user_id: 'license-user-1',
    username: 'HexUser',
    time_value: 43200,
    points_value: 0,
    before_time: 0,
    before_points: 10,
    after_time: 43200,
    after_points: 10,
    source: 'manual',
    ip: '127.0.0.1',
    location: '广西玉林',
    carrier: '中国电信',
    user_id: 'admin-1'
  },
  {
    log_id: 'act-2',
    created_at: '2026-05-18T09:00:00Z',
    app_id: 'app-1',
    card_id: 'card-2',
    card_code: 'CARD-002',
    card_type: 'points',
    license_user_id: 'license-user-2',
    username: 'PointUser',
    time_value: 0,
    points_value: 100,
    before_time: 60,
    before_points: 0,
    after_time: 60,
    after_points: 100,
    source: 'card',
    ip: '10.0.0.2',
    location: '未知地区',
    carrier: '',
    user_id: 'admin-2'
  }
]

const stats = {
  total: 2,
  total_time: 43200,
  total_points: 100,
  today_count: 2
}

function setupCurrentApp(currentAppId: string | null = 'app-1') {
  const appStore = useAppStore()
  appStore.apps = [
    { app_id: 'app-1', name: 'Main App', status: 'active' }
  ]
  appStore.setCurrentApp(currentAppId)
}

function mockActivationResponses(items = records, total = 2) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'logs/activation') {
      return Promise.resolve({
        data: {
          items: items.map(item => ({ ...item })),
          total
        }
      })
    }

    if (url === 'logs/activation/stats') {
      return Promise.resolve({ data: { ...stats } })
    }

    return Promise.resolve({ data: {} })
  })
}

async function mountActivationLog() {
  const wrapper = mount(ActivationLog, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#activation-search')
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

function recordRow(wrapper: ReturnType<typeof mount>, cardCode: string) {
  const row = wrapper.findAll('tr').find(item => item.text().includes(cardCode))
  if (!row) throw new Error(`Activation row not found: ${cardCode}`)
  return row
}

describe('ActivationLog', () => {
  let createObjectURL: ReturnType<typeof vi.fn>
  let revokeObjectURL: ReturnType<typeof vi.fn>
  let clickSpy: ReturnType<typeof vi.fn>

  beforeEach(() => {
    setListViewport(true)
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="app-filter-actions"></div>'
    vi.clearAllMocks()
    mockActivationResponses()
    createObjectURL = vi.fn(() => 'blob:activation-logs')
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

  it('skips activation requests without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountActivationLog()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无数据，请先创建应用')
    expect(wrapper.find('.shadow-none.border-muted').exists()).toBe(false)
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
    expect(teleportedButtonByText('刷新').hasAttribute('disabled')).toBe(true)
    expect(document.querySelector('[data-testid="activation-mobile-export-button"]')).toBeNull()
  })

  it('loads activation records and renders rows', async () => {
    setupCurrentApp()
    const wrapper = await mountActivationLog()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/activation', {
      params: {
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('CARD-001')
    expect(wrapper.text()).toContain('HexUser')
    expect(wrapper.text()).toContain('ID: license-user-1')
    expect(wrapper.text()).toContain('时卡')
    expect(wrapper.text()).toContain('+43200 分钟')
    expect(wrapper.text()).toContain('手动激活')
    expect(wrapper.text()).toContain('CARD-002')
    expect(wrapper.text()).toContain('PointUser')
    expect(wrapper.text()).toContain('点卡')
    expect(wrapper.text()).toContain('卡密激活')
    expect(wrapper.text()).not.toContain('暂无数据')
    expect(wrapper.text()).toContain('+100 点数')
    expect(wrapper.text()).toContain('卡密激活')
    expect(wrapper.get('label[for="activation-search"]').text()).toBe('搜索激活记录')
    expect(searchInput(wrapper).classes()).toContain('app-control-panel')
    expect(wrapper.find('#activation-source-filter').exists()).toBe(true)
    expect(wrapper.get('label[for="activation-source-filter"]').text()).toBe('筛选激活来源')
    expect(wrapper.get('[data-testid="activation-source-filter-select"]').attributes('id')).toBe('activation-source-filter-trigger')
    expect(wrapper.get('[data-testid="activation-source-filter-select"]').attributes('aria-labelledby')).toBe('activation-source-filter-label')
    expect(wrapper.get('[data-testid="activation-source-filter-select"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="activation-log-page"]').classes()).toEqual(expect.arrayContaining(['overflow-hidden', 'p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="activation-log-list-scroll"]').classes()).toEqual(
      expect.arrayContaining(['-mx-3', 'overflow-y-auto', 'px-3', 'md:-mx-4', 'md:px-4'])
    )
    expect(wrapper.get('[data-testid="activation-log-content"]').classes()).toContain('space-y-3')
    expect(wrapper.get('[data-testid="activation-log-desktop-table"]').findAll('th').slice(0, 2).map(cell => cell.text())).toEqual(['用户', '卡密'])
  })

  it('renders mobile activation cards with balance and location details on demand', async () => {
    setListViewport(false)
    setupCurrentApp()
    const wrapper = await mountActivationLog()

    const cards = wrapper.findAll('[data-testid="activation-log-mobile-card"]')
    expect(cards).toHaveLength(2)
    const firstCard = cards[0]!
    const secondCard = cards[1]!
    expect(firstCard.classes()).toContain('app-content-panel')
    expect(firstCard.classes()).toContain('xl:hidden')
    expect(firstCard.text()).toContain('CARD-001')
    expect(firstCard.text()).toContain('HexUser')
    expect(firstCard.text()).toContain('ID: license-user-1')
    expect(firstCard.text()).toContain('时长 +43200 分钟')
    expect(firstCard.get('[data-testid="activation-log-mobile-value-row"]').classes()).toEqual(expect.arrayContaining(['w-full', 'justify-between']))
    expect(firstCard.text()).not.toContain('激活前余额')

    const detailButton = firstCard.get('[data-testid="activation-log-mobile-detail-button"]')
    expect(detailButton.element.parentElement?.getAttribute('data-testid')).toBe('activation-log-mobile-user-row')
    expect(firstCard.get('[data-testid="activation-log-mobile-user-row"]').classes()).toEqual(expect.arrayContaining(['w-full', 'justify-between']))
    await detailButton.trigger('click')
    expect(wrapper.text()).toContain('激活详情')
    expect(firstCard.text()).not.toContain('激活前余额')

    await firstCard.trigger('click')
    expect(firstCard.text()).toContain('激活前余额')
    expect(firstCard.text()).toContain('时长 0 分钟')
    expect(firstCard.text()).toContain('IP 地址')
    expect(firstCard.text()).toContain('127.0.0.1')

    await secondCard.trigger('click')
    expect(firstCard.text()).not.toContain('激活前余额')
    expect(secondCard.text()).toContain('点数 0 点')
  })

  it('adapts activation toolbar actions and source filters by viewport', async () => {
    setupCurrentApp()
    const wrapper = await mountActivationLog()

    const exportButton = teleportedButtonByText('导出')
    const refreshButton = teleportedButtonByText('刷新')
    expect(exportButton.classList.contains('hidden')).toBe(true)
    expect(exportButton.classList.contains('sm:inline-flex')).toBe(true)
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)

    const mobileExportButton = filterActionButtonByLabel('导出激活日志')
    expect(mobileExportButton.classList.contains('sm:hidden')).toBe(true)
    expect(mobileExportButton.classList.contains('w-8')).toBe(true)
    expect(mobileExportButton.textContent?.trim()).toBe('')

    expect(wrapper.get('[data-testid="activation-source-filter-select"]').classes()).toEqual(expect.arrayContaining(['xl:hidden', 'w-24', 'sm:w-20']))
    expect(wrapper.get('[data-testid="activation-source-filter-select"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="activation-source-filter-chip-client"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="activation-source-filter-chip-all"]').attributes('data-state')).toBe('active')
    expect(wrapper.findAll('[data-testid^="activation-source-filter-chip-"]')).toHaveLength(4)
    expect(wrapper.find('[data-testid="activation-source-filter-chip-payment_callback"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="activation-source-filter-tabs"]').element.parentElement?.classList.contains('hidden')).toBe(true)
    expect(wrapper.get('[data-testid="activation-source-filter-tabs"]').element.parentElement?.classList.contains('xl:inline-flex')).toBe(true)
    expect(wrapper.get('[data-testid="activation-source-filter-content"]').classes()).toContain('min-w-32')
    expect(wrapper.get('[data-testid="activation-source-filter-option-payment_callback"]').classes()).toContain('whitespace-nowrap')
    const additionalSourceFilter = wrapper.get('[data-testid="activation-additional-source-filter"]')
    expect(additionalSourceFilter.attributes('id')).toBe('activation-additional-source-filter')
    expect(wrapper.get('label[for="activation-additional-source-filter"]').text()).toBe('更多激活来源')
    expect(additionalSourceFilter.text()).toContain('支付回调')
    expect(additionalSourceFilter.text()).toContain('卡密激活')
    expect(wrapper.get('[data-testid="activation-additional-source-filter-trigger"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'xl:flex'
    ]))
  })

  it('keeps search and source filter on one row for compact desktop', async () => {
    setListViewport(true, 640, 990)
    setupCurrentApp()
    const wrapper = await mountActivationLog()

    const toolbar = wrapper.get('#activation-search').element.parentElement?.parentElement
    expect(toolbar?.classList.contains('sm:flex-nowrap')).toBe(true)
    expect(wrapper.get('[data-testid="activation-source-filter-select"]').classes()).toContain('xl:hidden')
    expect(wrapper.get('[data-testid="activation-source-filter-tabs"]').element.parentElement?.classList.contains('xl:inline-flex')).toBe(true)
  })

  it('uses aligned activation cards on compact desktop while retaining the wide table', async () => {
    setListViewport(true, 640, 990)
    setupCurrentApp()
    const compactWrapper = await mountActivationLog()

    const compactCards = compactWrapper.findAll('[data-testid="activation-log-compact-card"]')
    expect(compactCards).toHaveLength(records.length)
    expect(compactCards[0]!.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:block', 'xl:hidden']))
    expect(compactCards[0]!.text()).toContain('充值')
    expect(compactWrapper.find('[data-testid="activation-log-desktop-table"]').exists()).toBe(false)
    compactWrapper.unmount()

    setListViewport(true, 640, 1280)
    setupCurrentApp()
    const wideWrapper = await mountActivationLog()

    expect(wideWrapper.findAll('[data-testid="activation-log-compact-card"]')).toHaveLength(0)
    expect(wideWrapper.find('[data-testid="activation-log-desktop-table"]').exists()).toBe(true)
  })

  it('reloads records with keyword and source filters', async () => {
    setupCurrentApp()
    const wrapper = await mountActivationLog()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('CARD')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/activation', {
      params: {
        app_id: 'app-1',
        keyword: 'CARD'
      }
    })

    await wrapper.get('[data-testid="activation-source-filter-chip-client"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/activation', {
      params: {
        app_id: 'app-1',
        keyword: 'CARD',
        source: 'client'
      }
    })
  })

  it('reloads records through the additional desktop source filter', async () => {
    setupCurrentApp()
    const wrapper = await mountActivationLog()
    mockedApiGet.mockClear()

    const selectComponents = wrapper.findAllComponents({ name: 'Select' })
    expect(selectComponents).toHaveLength(2)
    selectComponents[1]!.vm.$emit('update:modelValue', 'auto_deliver')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('logs/activation', {
      params: {
        app_id: 'app-1',
        source: 'auto_deliver'
      }
    })
  })

  it('refreshes records successfully', async () => {
    setupCurrentApp()
    await mountActivationLog()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/activation', {
      params: {
        app_id: 'app-1'
      }
    })
    expect(toast.success).toHaveBeenCalledWith('激活日志已刷新')
  })

  it('shows activation detail dialog', async () => {
    setupCurrentApp()
    const wrapper = await mountActivationLog()

    await recordRow(wrapper, 'CARD-001').find('button').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('激活详情')
    expect(wrapper.text()).toContain('CARD-001')
    expect(wrapper.text()).toContain('HexUser')
    expect(wrapper.text()).toContain('时卡')
    expect(wrapper.text()).toContain('127.0.0.1 [广西玉林]')
    expect(wrapper.text()).toContain('时长: +43200 分钟 (0 → 43200)')

    const desktopDetail = wrapper.get('[data-testid="activation-log-detail-desktop"]')
    expect(desktopDetail.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:block']))
    expect(desktopDetail.text()).toContain('时长变化')
    expect(wrapper.get('[data-testid="activation-log-detail-time-change"]').classes()).toContain('sm:col-span-2')

    await recordRow(wrapper, 'CARD-002').find('button').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('点数变化')
    const pointsChange = wrapper.get('[data-testid="activation-log-detail-points-change"]')
    expect(pointsChange.classes()).toEqual(expect.arrayContaining([
      'sm:col-span-2',
      'justify-between',
    ]))
    expect(pointsChange.get('span:last-child').classes()).toContain('text-right')
  })

  it('exports records as csv', async () => {
    setupCurrentApp()
    await mountActivationLog()
    mockedApiGet.mockClear()

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/activation', {
      params: {
        app_id: 'app-1',
        page: 1,
        page_size: 100
      }
    })
    expect(createObjectURL).toHaveBeenCalledWith(expect.any(Blob))
    expect(clickSpy).toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:activation-logs')
    expect(toast.success).toHaveBeenCalledWith('已导出 2 条激活记录')
  })

  it('shows export error and skips csv download when export request fails', async () => {
    setupCurrentApp()
    await mountActivationLog()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'logs/activation') {
        return Promise.reject({ response: { data: { message: '导出激活日志失败' } } })
      }
      if (url === 'logs/activation/stats') {
        return Promise.resolve({ data: { ...stats } })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/activation', {
      params: {
        app_id: 'app-1',
        page: 1,
        page_size: 100
      }
    })
    expect(toast.error).toHaveBeenCalledWith('导出激活日志失败')
    expect(createObjectURL).not.toHaveBeenCalled()
    expect(clickSpy).not.toHaveBeenCalled()
    expect(revokeObjectURL).not.toHaveBeenCalled()
  })

  it('shows initial load error and stale data on refresh failure', async () => {
    setupCurrentApp()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'logs/activation') {
        return Promise.reject({ response: { data: { message: '激活日志失败' } } })
      }
      if (url === 'logs/activation/stats') {
        return Promise.resolve({ data: { ...stats } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountActivationLog()

    expect(wrapper.text()).toContain('激活日志暂时不可用')
    expect(wrapper.text()).toContain('激活日志失败')
    expect(toast.error).toHaveBeenCalledWith('激活日志失败')
    wrapper.unmount()
    document.body.innerHTML = '<div id="page-header-actions"></div>'

    mockActivationResponses()
    const cachedWrapper = await mountActivationLog()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'logs/activation') {
        return Promise.reject({ response: { data: { message: '刷新失败' } } })
      }
      if (url === 'logs/activation/stats') {
        return Promise.resolve({ data: { ...stats } })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(cachedWrapper.text()).toContain('当前显示的是上次成功加载的激活日志')
    expect(cachedWrapper.text()).toContain('刷新失败')
    expect(cachedWrapper.text()).toContain('CARD-001')
  })

  it('reloads activation records when current app changes', async () => {
    setupCurrentApp()
    await mountActivationLog()
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('logs/activation', {
      params: {
        app_id: 'app-2'
      }
    })
  })

  it('clears cached activation records and stats when current app is cleared', async () => {
    setupCurrentApp()
    const wrapper = await mountActivationLog()
    expect(wrapper.text()).toContain('CARD-001')
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp(null)
    await flushPromises()
    await flushPromises()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无数据，请先创建应用')
    expect(wrapper.text()).not.toContain('CARD-001')
    expect(teleportedButtonByText('刷新').hasAttribute('disabled')).toBe(true)
  })
})
