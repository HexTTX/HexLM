/******************************************************************************
 *  File: frontend/src/views/dashboard/DashboardOverview.test.ts
 *  Description: Frontend module for DashboardOverview test, with helpers and types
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

import { readFileSync } from 'node:fs'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import DashboardOverview from './DashboardOverview.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import { registerMap } from 'echarts/core'

const push = vi.fn()
const toast = {
  enabled: vi.fn(),
  disabled: vi.fn(),
  success: vi.fn(),
  error: vi.fn(),
  deleted: vi.fn(),
  processing: vi.fn()
}

vi.mock('vue-router', () => ({
  useRouter: () => ({ push })
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    put: vi.fn(),
    post: vi.fn(),
    delete: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('vue-echarts', () => ({
  default: {
    template: '<div class="echarts-mock" :data-option="JSON.stringify(option)"></div>',
    props: ['option', 'autoresize']
  }
}))

vi.mock('echarts/core', () => ({
  registerMap: vi.fn()
}))

vi.mock('echarts/lib/component/geo', () => ({}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    props: ['open'],
    template: '<div v-if="open"><slot /></div>'
  },
  DialogClose: {
    template: '<button type="button"><slot /></button>'
  },
  DialogContent: {
    template: '<div><slot /></div>'
  },
  DialogHeader: {
    template: '<div><slot /></div>'
  },
  DialogTitle: {
    template: '<div><slot /></div>'
  },
  DialogDescription: {
    template: '<div><slot /></div>'
  },
  DialogFooter: {
    template: '<div><slot /></div>'
  }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPut = vi.mocked(api.put)
const mockedApiPost = vi.mocked(api.post)
const mockedApiDelete = vi.mocked(api.delete)
const mockedRegisterMap = vi.mocked(registerMap)
const mountedWrappers: Array<ReturnType<typeof mount>> = []

const adminApps = [
  {
    name: 'Active App',
    description: 'active app',
    version: 'v2.0.0',
    app_id: 'app-active',
    status: 'active',
    created_at: '2026-01-01',
    user_count: 1200,
    online_count: 34
  },
  {
    name: 'Inactive App',
    description: 'inactive app',
    version: 'v1.0.0',
    app_id: 'app-inactive',
    status: 'inactive',
    created_at: '2026-01-02',
    user_count: 300,
    online_count: 5
  }
]

const trendData = {
  points: [
    { time: '2026-01-01T00:00:00Z', requests: 10, users: 5, ips: 3 },
    { time: '2026-01-01T01:00:00Z', requests: 20, users: 8, ips: 6 }
  ]
}

const chinaGeoData = {
  features: [
    { properties: { name: '广东省' } }
  ]
}

const provinceGeoData = {
  features: [
    { properties: { name: '广州市' } },
    { properties: { name: '深圳市' } }
  ]
}

function mountDashboard() {
  const wrapper = mount(DashboardOverview, {
    attachTo: document.body,
    global: {
      stubs: {
        DashboardEChart: {
          props: ['option', 'autoresize'],
          template: '<div class="echarts-mock" :data-option="JSON.stringify(option)"></div>'
        }
      }
    }
  })
  mountedWrappers.push(wrapper)
  return flushPromises().then(() => wrapper)
}

function setUser(role: 'admin' | 'agent') {
  const userStore = useUserStore()
  userStore.setLogin(`${role}-token`, { username: role, role })
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}


function inputByPlaceholder(wrapper: ReturnType<typeof mount>, placeholder: string) {
  const input = wrapper.find(`input[placeholder="${placeholder}"]`)
  if (!input.exists()) {
    throw new Error(`Input not found: ${placeholder}`)
  }
  return input
}

function textareaByPlaceholder(wrapper: ReturnType<typeof mount>, placeholder: string) {
  const textarea = wrapper.find(`textarea[placeholder="${placeholder}"]`)
  if (!textarea.exists()) {
    throw new Error(`Textarea not found: ${placeholder}`)
  }
  return textarea
}

function mapChartOption(wrapper: ReturnType<typeof mount>) {
  const chart = wrapper.findAll('.echarts-mock').find(item => {
    const option = item.attributes('data-option') || ''
    return option.includes('"type":"map"')
  })
  if (!chart) {
    throw new Error('Map chart not found')
  }
  return JSON.parse(chart.attributes('data-option')!)
}

function hasMapChart(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('.echarts-mock').some(item => {
    const option = item.attributes('data-option') || ''
    return option.includes('"type":"map"')
  })
}

async function waitForMapChart(wrapper: ReturnType<typeof mount>) {
  for (let i = 0; i < 10; i += 1) {
    await flushPromises()
    if (hasMapChart(wrapper)) return
  }
}

function trendChartOption(wrapper: ReturnType<typeof mount>) {
  const chart = wrapper.findAll('.echarts-mock').find(item => {
    const option = item.attributes('data-option') || ''
    return option.includes('"type":"line"') && option.includes('请求次数')
  })
  if (!chart) {
    throw new Error('Trend chart not found')
  }
  return JSON.parse(chart.attributes('data-option')!)
}

function hasTrendChart(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('.echarts-mock').some(item => {
    const option = item.attributes('data-option') || ''
    return option.includes('"type":"line"') && option.includes('请求次数')
  })
}

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>(innerResolve => {
    resolve = innerResolve
  })
  return { promise, resolve }
}

describe('DashboardOverview', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      return Promise.resolve({ data: adminApps })
    })
    mockedApiPut.mockResolvedValue({ data: {} })
    mockedApiPost.mockResolvedValue({ data: {} })
    mockedApiDelete.mockResolvedValue({ data: {} })
  })

  afterEach(() => {
    for (const wrapper of mountedWrappers.splice(0)) {
      wrapper.unmount()
    }
    vi.clearAllTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('loads admin apps and renders two-panel layout', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps', expect.objectContaining({
      signal: expect.any(AbortSignal)
    }))
    expect(wrapper.text()).toContain('请求趋势')
    expect(wrapper.text()).toContain('应用列表')
    expect(wrapper.text()).toContain('Active App')
    expect(wrapper.text()).toContain('app-active · v2.0.0')
    expect(wrapper.text()).toContain('Inactive App')
    expect(wrapper.find('[title="Active App"]').exists()).toBe(false)
    expect(wrapper.find('[title="app-active · v2.0.0"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="dashboard-app-name-tooltip-app-active"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="dashboard-app-meta-tooltip-app-active"]').exists()).toBe(true)
  })

  it('uses the dashboard app row left edge for the app icon at every viewport', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    const iconTransition = wrapper.get('[data-testid="dashboard-app-icon-transition-app-active"]')
    const appRow = iconTransition.element.parentElement?.parentElement?.parentElement

    expect(appRow?.classList).toContain('pr-2')
    expect(appRow?.classList).not.toContain('px-2')
  })

  it('keeps dashboard panels scrollable and stacked for phone portrait', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    expect(wrapper.get('[data-testid="dashboard-overview-page"]').classes()).toEqual(expect.arrayContaining([
      'overflow-hidden',
      'p-3',
      'md:p-4'
    ]))
    expect(wrapper.get('[data-testid="dashboard-overview-scroll"]').classes()).toEqual(expect.arrayContaining([
      'overflow-x-hidden',
      'overflow-y-auto',
      'px-3',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="dashboard-overview-content"]').classes()).toEqual(expect.arrayContaining([
      'flex',
      'min-h-full',
      'min-w-0',
      'flex-col',
      'xl:h-full',
      'xl:min-h-0'
    ]))
    expect(wrapper.get('[data-testid="dashboard-overview-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-1',
      'gap-3',
      'sm:gap-4',
      'xl:flex-1',
      'xl:grid-cols-10'
    ]))
    expect(wrapper.get('[data-testid="dashboard-region-map-panel"]').element.parentElement?.classList).toContain('sm:flex-row')
    expect(wrapper.get('[data-testid="dashboard-region-card"]').classes()).toEqual(expect.arrayContaining([
      'min-h-[420px]',
      'sm:h-[360px]',
      'xl:min-h-0',
      'xl:flex-1'
    ]))
    expect(wrapper.get('[data-testid="dashboard-chart-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-1',
      'gap-3',
      'sm:h-[220px]',
      'sm:grid-cols-3'
    ]))
    expect(wrapper.get('[data-testid="dashboard-app-list-card"]').classes()).toEqual(expect.arrayContaining([
      'min-h-[320px]',
      'xl:h-full'
    ]))
  })

  it('reserves the horizontal region map layout for desktop', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    const regionCard = wrapper.get('[data-testid="dashboard-region-card"]')
    expect(regionCard.classes()).toEqual(expect.arrayContaining([
      'sm:h-[360px]',
      'xl:min-h-0',
      'xl:flex-1'
    ]))

    const mapPanel = wrapper.get('[data-testid="dashboard-region-map-panel"]')
    expect(mapPanel.classes()).toEqual(expect.arrayContaining([
      'h-[250px]',
      'min-h-[240px]',
      'sm:h-full',
      'sm:min-h-[220px]'
    ]))
    expect(mapPanel.classes()).not.toContain('md:min-h-[320px]')
  })

  it('keeps the region list height-constrained with a space-saving scrollbar', async () => {
    vi.useFakeTimers()
    setUser('admin')
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/geo-map')) {
        return Promise.resolve({ data: chinaGeoData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({
          data: {
            total: 8,
            regions: [
              { name: '广东省', count: 8, percent: 100 },
              { name: '深圳市', count: 3, percent: 37.5 },
            ],
          },
        })
      }
      return Promise.resolve({ data: adminApps })
    })

    const wrapper = await mountDashboard()
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    const regionList = wrapper.get('[data-testid="dashboard-region-list"]')
    expect(regionList.classes()).toEqual(expect.arrayContaining([
      'sm:min-h-0',
      'sm:max-h-none',
      'sm:w-[30%]',
      'overflow-y-auto'
    ]))

    const content = wrapper.get('[data-testid="dashboard-region-list-content"]')
    expect(regionList.element.contains(content.element)).toBe(true)
  })

  it('keeps the admin empty state and add action local to the application list', async () => {
    setUser('admin')
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps') return Promise.resolve({ data: [] })
      if (url.includes('/dashboard/trends')) return Promise.resolve({ data: trendData })
      return Promise.resolve({ data: adminApps })
    })

    const wrapper = await mountDashboard()
    const appList = wrapper.get('[data-testid="dashboard-app-list-card"]')

    expect(appList.find('[data-testid="dashboard-app-empty-state"]').text()).toContain('暂无应用')
    expect(appList.find('[data-testid="dashboard-add-app-button"]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'mt-3'
    ]))
    expect(wrapper.find('[data-testid="dashboard-global-empty-state"]').exists()).toBe(false)
  })

  it('keeps dashboard app actions beside metadata on narrow layouts', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    expect(wrapper.get('[data-testid="dashboard-region-scope"]').classes()).toContain('flex-wrap')
    expect(wrapper.get('[data-testid="dashboard-chart-grid"]').classes()).toContain('min-h-[460px]')
    expect(wrapper.get('[data-testid="dashboard-app-row-app-active"]').classes()).toEqual(expect.arrayContaining([
      'min-h-[50px]',
      'sm:h-[50px]'
    ]))
    expect(wrapper.get('[data-testid="dashboard-app-actions-transition-app-active"]').classes()).not.toContain('max-sm:flex-wrap')
    expect(wrapper.get('[data-testid="dashboard-app-actions-transition-app-active"]').classes()).not.toContain('max-sm:w-full')
  })

  it('uses shared filter tabs for region and period controls', async () => {
    setUser('admin')
    const observerCallbacks: ResizeObserverCallback[] = []
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) {
        observerCallbacks.push(callback)
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    })

    const wrapper = await mountDashboard()
    observerCallbacks.forEach(callback => callback([], {} as ResizeObserver))
    await flushPromises()

    const regionTabs = wrapper.get('[data-testid="dashboard-region-scope"]')
    const periodTabs = wrapper.get('[data-testid="dashboard-period-tabs"]')
    expect(regionTabs.classes()).toContain('hexlm-filter-tabs-list')
    expect(periodTabs.classes()).toContain('hexlm-filter-tabs-list')
    expect(regionTabs.findAll('.hexlm-tabs-indicator')).toHaveLength(1)
    expect(periodTabs.findAll('.hexlm-tabs-indicator')).toHaveLength(1)
    expect(regionTabs.findAll('[role="tab"]')).toHaveLength(2)
    expect(periodTabs.findAll('[role="tab"]')).toHaveLength(5)
    expect(regionTabs.get('[data-testid="dashboard-region-scope-tab-domestic"]').attributes('data-state')).toBe('active')
    expect(periodTabs.get('[data-testid="dashboard-period-tab-24h"]').attributes('data-state')).toBe('active')

    await regionTabs.get('[data-testid="dashboard-region-scope-tab-international"]').trigger('click')
    await flushPromises()

    const regionCalls = mockedApiGet.mock.calls.filter(
      ([url]) => typeof url === 'string' && url.includes('/dashboard/region-distribution')
    )
    expect(regionCalls[regionCalls.length - 1]?.[1]).toEqual(expect.objectContaining({
      params: expect.objectContaining({ scope: 'international' })
    }))
  })

  it('loads the overseas map once when switching from the domestic map', async () => {
    vi.useFakeTimers()
    setUser('admin')
    mockedApiGet.mockImplementation((url: string, config?: unknown) => {
      if (typeof url === 'string' && url.includes('/dashboard/geo-map')) {
        const params = (config as { params?: { world?: boolean } } | undefined)?.params
        return Promise.resolve({ data: params?.world ? { features: [{ properties: { name: 'United States' } }] } : chinaGeoData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({ data: { regions: [], total: 0 } })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({ data: { total_users: 0, active_users: 0, new_users: 0, online_users: 0 } })
      }
      return Promise.resolve({ data: adminApps })
    })

    const wrapper = await mountDashboard()
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()
    mockedApiGet.mockClear()

    await wrapper.get('[data-testid="dashboard-region-scope-tab-international"]').trigger('click')
    await flushPromises()

    const worldMapCalls = mockedApiGet.mock.calls.filter(([url, config]) =>
      typeof url === 'string'
      && url.includes('/dashboard/geo-map')
      && (config as { params?: { world?: boolean } } | undefined)?.params?.world === true
    )
    expect(worldMapCalls).toHaveLength(1)
    expect(toast.error).not.toHaveBeenCalledWith('网络错误，请检查连接')
    vi.useRealTimers()
  })

  it('keeps all dashboard overview sections in the desktop xl grid', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    expect(wrapper.get('[data-testid="dashboard-overview-grid"]').classes()).toContain('xl:grid-cols-10')
    expect(wrapper.find('[data-testid="dashboard-region-card"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="dashboard-chart-grid"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="dashboard-app-list-card"]').classes()).toContain('xl:col-span-3')
  })

  it('marks every dashboard main surface for shared appearance effects', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    const panels = wrapper.findAll('.app-content-panel')
    expect(panels).toHaveLength(4)
    panels.forEach(panel => {
      expect(panel.classes()).toContain('app-content-panel')
    })
  })

  it('wraps app management mode row changes in transitions', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()

    const actionTransition = wrapper.find('[data-testid="dashboard-app-actions-transition-app-active"]')
    expect(actionTransition.exists()).toBe(true)
    expect(actionTransition.classes()).toContain('dashboard-app-actions-transition')
    expect(actionTransition.classes()).toContain('dashboard-app-actions-fade')

    const iconTransition = wrapper.find('[data-testid="dashboard-app-icon-transition-app-active"]')
    expect(iconTransition.exists()).toBe(true)
    expect(iconTransition.classes()).toContain('dashboard-app-icon-transition')
    expect(iconTransition.classes()).toContain('dashboard-app-icon-fade')
  })

  it('loads base map even when region distribution is empty', async () => {
    vi.useFakeTimers()
    setUser('admin')
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/geo-map')) {
        return Promise.resolve({ data: chinaGeoData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({ data: { regions: [], total: 0 } })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({ data: { total_users: 0, active_users: 0, new_users: 0, online_users: 0 } })
      }
      return Promise.resolve({ data: adminApps })
    })

    const wrapper = await mountDashboard()
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    expect(fetchMock).not.toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('/dashboard/geo-map', expect.objectContaining({
      params: {
        adcode: 100000,
        full: true
      },
      signal: expect.any(AbortSignal)
    }))
    expect(wrapper.text()).toContain('暂无数据')
    await waitForMapChart(wrapper)
    expect(hasMapChart(wrapper)).toBe(true)
    vi.useRealTimers()
  })

  it('loads dashboard geo maps through the authenticated same-origin api', async () => {
    vi.useFakeTimers()
    setUser('admin')
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/geo-map')) {
        return Promise.resolve({
          data: {
            features: [
              { properties: { name: '广东省' } }
            ]
          }
        })
      }
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({ data: { regions: [], total: 0 } })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({ data: { total_users: 0, active_users: 0, new_users: 0, online_users: 0 } })
      }
      return Promise.resolve({ data: adminApps })
    })

    await mountDashboard()
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    expect(fetchMock).not.toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('/dashboard/geo-map', expect.objectContaining({
      params: {
        adcode: 100000,
        full: true
      },
      signal: expect.any(AbortSignal)
    }))
    vi.useRealTimers()
  })

  it('does not render trend chart when trend response has no points', async () => {
    vi.useFakeTimers()
    setUser('admin')
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: { points: [] } })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({ data: { regions: [], total: 0 } })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({ data: { total_users: 0, active_users: 0, new_users: 0, online_users: 0 } })
      }
      return Promise.resolve({ data: adminApps })
    })

    const wrapper = await mountDashboard()
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    expect(hasTrendChart(wrapper)).toBe(false)
    expect(wrapper.text()).toContain('暂无数据')
    vi.useRealTimers()
  })

  it('loads china map json after region distribution has data', async () => {
    vi.useFakeTimers()
    setUser('admin')
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/geo-map')) {
        return Promise.resolve({ data: chinaGeoData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({
          data: {
            total: 8,
            regions: [{ name: '广东省', count: 8, percent: 100 }]
          }
        })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({ data: { total_users: 8, active_users: 8, new_users: 1, online_users: 2 } })
      }
      return Promise.resolve({ data: adminApps })
    })

    await mountDashboard()
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    expect(fetchMock).not.toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('/dashboard/geo-map', expect.objectContaining({
      params: {
        adcode: 100000,
        full: true
      },
      signal: expect.any(AbortSignal)
    }))
    vi.useRealTimers()
  })

  it('retries china map load when period changes with existing region data', async () => {
    vi.useFakeTimers()
    setUser('admin')
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    const geoMapMock = vi.fn()
      .mockRejectedValueOnce({ status: 404 })
      .mockRejectedValueOnce({ status: 404 })
      .mockResolvedValue({ data: chinaGeoData })
    mockedApiGet.mockImplementation((url: string, config?: unknown) => {
      if (typeof url === 'string' && url.includes('/dashboard/geo-map')) {
        return geoMapMock(url, config)
      }
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({
          data: {
            total: 8,
            regions: [{ name: '广东省', count: 8, percent: 100 }]
          }
        })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({ data: { total_users: 8, active_users: 8, new_users: 1, online_users: 2 } })
      }
      return Promise.resolve({ data: adminApps })
    })

    const wrapper = await mountDashboard()
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    expect(fetchMock).not.toHaveBeenCalled()
    expect(geoMapMock).toHaveBeenCalledTimes(2)
    expect(hasMapChart(wrapper)).toBe(false)
    expect(wrapper.text()).toContain('暂无地图')

    await buttonByText(wrapper, '30D').trigger('click')
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    expect(fetchMock).not.toHaveBeenCalled()
    expect(geoMapMock).toHaveBeenCalledTimes(3)
    await flushPromises()
    expect(hasMapChart(wrapper)).toBe(true)
    vi.useRealTimers()
  })

  it('automatically retries china map load after initial refresh failure', async () => {
    vi.useFakeTimers()
    setUser('admin')
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    const geoMapMock = vi.fn()
      .mockRejectedValueOnce({ status: 404 })
      .mockRejectedValueOnce({ status: 404 })
      .mockResolvedValue({ data: chinaGeoData })
    mockedApiGet.mockImplementation((url: string, config?: unknown) => {
      if (typeof url === 'string' && url.includes('/dashboard/geo-map')) {
        return geoMapMock(url, config)
      }
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({
          data: {
            total: 8,
            regions: [{ name: '广东省', count: 8, percent: 100 }]
          }
        })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({ data: { total_users: 8, active_users: 8, new_users: 1, online_users: 2 } })
      }
      return Promise.resolve({ data: adminApps })
    })

    const wrapper = await mountDashboard()
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    expect(hasMapChart(wrapper)).toBe(false)
    expect(wrapper.text()).toContain('暂无地图')

    await vi.advanceTimersByTimeAsync(1000)
    await flushPromises()

    expect(fetchMock).not.toHaveBeenCalled()
    expect(geoMapMock).toHaveBeenCalledTimes(2)
    expect(hasMapChart(wrapper)).toBe(false)

    await vi.advanceTimersByTimeAsync(2000)
    await flushPromises()

    expect(fetchMock).not.toHaveBeenCalled()
    expect(geoMapMock).toHaveBeenCalledTimes(3)
    await waitForMapChart(wrapper)
    expect(hasMapChart(wrapper)).toBe(true)
    vi.useRealTimers()
  })

  it('renders province city names and counts after map drilldown', async () => {
    vi.useFakeTimers()
    setUser('admin')
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    mockedApiGet.mockImplementation((url: string, config?: unknown) => {
      if (typeof url === 'string' && url.includes('/dashboard/geo-map')) {
        const params = (config as { params?: { adcode?: number } } | undefined)?.params
        return Promise.resolve({ data: params?.adcode === 440000 ? provinceGeoData : chinaGeoData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        const params = (config as { params?: { province?: string } } | undefined)?.params
        if (params?.province === '广东省') {
          return Promise.resolve({
            data: {
              total: 8,
              regions: [{ name: '深圳', count: 5, percent: 62.5 }, { name: '广州', count: 3, percent: 37.5 }]
            }
          })
        }
        return Promise.resolve({
          data: {
            total: 8,
            regions: [{ name: '广东省', count: 8, percent: 100 }]
          }
        })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({ data: { total_users: 8, active_users: 8, new_users: 1, online_users: 2 } })
      }
      return Promise.resolve({ data: adminApps })
    })

    const wrapper = await mountDashboard()
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    const guangdong = wrapper.findAll('.cursor-pointer').find(item => item.text().includes('广东省'))
    expect(guangdong).toBeTruthy()
    await guangdong!.trigger('click')
    await flushPromises()

    expect(fetchMock).not.toHaveBeenCalled()
    expect(mockedApiGet).toHaveBeenCalledWith('/dashboard/geo-map', expect.objectContaining({
      params: {
        adcode: 440000,
        full: true
      },
      signal: expect.any(AbortSignal)
    }))
    expect(mockedApiGet).toHaveBeenCalledWith('/dashboard/region-distribution', expect.objectContaining({
      params: expect.objectContaining({ province: '广东省' })
    }))
    expect(wrapper.text()).toContain('广州市')
    expect(wrapper.text()).toContain('深圳市')
    expect(wrapper.text()).toContain('5')
    vi.useRealTimers()
  })

  it('navigates to app config in normal mode and announcement in manage mode', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    const configButton = buttonByText(wrapper, '配置')
    expect(configButton.classes()).not.toContain('app-control-panel')
    await configButton.trigger('click')
    await buttonByText(wrapper, '管理').trigger('click')
    await buttonByText(wrapper, '公告').trigger('click')

    expect(push).toHaveBeenCalledWith('/apps/info?id=app-active')
    expect(push).toHaveBeenCalledWith('/apps/announcement?id=app-active')
  })

  describe('app status toggle', () => {
    beforeEach(() => {
      mockedApiGet.mockImplementation((url: string) => {
        if (typeof url === 'string' && url.includes('/dashboard/trends')) {
          return Promise.resolve({ data: trendData })
        }
        return Promise.resolve({ data: structuredClone(adminApps) })
      })
    })

    const disableDialog = (wrapper: ReturnType<typeof mount>) =>
      wrapper.find('[data-testid="dashboard-app-disable-confirm-dialog"]')

    it('asks for confirmation before disabling and shows the online count', async () => {
      setUser('admin')
      const wrapper = await mountDashboard()

      await wrapper.get('[data-testid="dashboard-app-status-toggle-app-active"]').trigger('click')
      await flushPromises()

      expect(mockedApiPut).not.toHaveBeenCalled()
      expect(disableDialog(wrapper).exists()).toBe(true)
      expect(wrapper.get('[data-testid="dashboard-app-disable-confirm-title"]').text()).toContain('确认禁用')
      expect(disableDialog(wrapper).text()).toContain('确定要对「Active App」执行禁用操作')
      expect(wrapper.get('[data-testid="dashboard-app-disable-confirm-aside"]').text()).toMatch(/当前在线\s*34\s*人/)
      expect(wrapper.get('[data-testid="dashboard-app-disable-confirm-panel"]').text()).not.toContain('当前在线')

      await buttonByText(wrapper, '确认禁用').trigger('click')
      await flushPromises()

      expect(mockedApiPut).toHaveBeenCalledWith('/apps/app-active/status', { status: 'inactive' })
      expect(toast.disabled).toHaveBeenCalledWith('Active App已禁用')
      expect(disableDialog(wrapper).exists()).toBe(false)
      expect(wrapper.get('[data-testid="dashboard-app-status-toggle-app-active"]').text()).toContain('启用')
    })

    it('keeps the app active when the disable confirmation is cancelled', async () => {
      setUser('admin')
      const wrapper = await mountDashboard()

      await wrapper.get('[data-testid="dashboard-app-status-toggle-app-active"]').trigger('click')
      await flushPromises()
      await buttonByText(wrapper, '取消').trigger('click')
      await flushPromises()

      expect(mockedApiPut).not.toHaveBeenCalled()
      expect(disableDialog(wrapper).exists()).toBe(false)
      expect(wrapper.get('[data-testid="dashboard-app-status-toggle-app-active"]').text()).toContain('禁用')
    })

    it('keeps the dialog open and the app active when disabling fails', async () => {
      setUser('admin')
      mockedApiPut.mockRejectedValueOnce({ response: { data: { error: '服务暂不可用' } } })
      const wrapper = await mountDashboard()

      await wrapper.get('[data-testid="dashboard-app-status-toggle-app-active"]').trigger('click')
      await flushPromises()
      await buttonByText(wrapper, '确认禁用').trigger('click')
      await flushPromises()

      expect(toast.error).toHaveBeenCalledWith('服务暂不可用')
      expect(disableDialog(wrapper).exists()).toBe(true)
      expect(wrapper.get('[data-testid="dashboard-app-status-toggle-app-active"]').text()).toContain('禁用')
    })

    it('enables an inactive app immediately without confirmation', async () => {
      setUser('admin')
      const wrapper = await mountDashboard()

      await wrapper.get('[data-testid="dashboard-app-status-toggle-app-inactive"]').trigger('click')
      await flushPromises()

      expect(disableDialog(wrapper).exists()).toBe(false)
      expect(mockedApiPut).toHaveBeenCalledWith('/apps/app-inactive/status', { status: 'active' })
      expect(toast.enabled).toHaveBeenCalledWith('Inactive App已启用')
    })

    it('uses theme tokens instead of palette colors for the active toggle', async () => {
      setUser('admin')
      const wrapper = await mountDashboard()

      const toggle = wrapper.get('[data-testid="dashboard-app-status-toggle-app-active"]')
      expect(toggle.classes()).toContain('text-primary')
      expect(toggle.classes().some(name => name.includes('green'))).toBe(false)
    })
  })

  it('navigates from online user status to session monitor', async () => {
    setUser('admin')
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({ data: { regions: [], total: 0 } })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({
          data: {
            total_users: 10,
            active_users: 8,
            new_users: 2,
            online_users: 3
          }
        })
      }
      return Promise.resolve({ data: adminApps })
    })

    const wrapper = await mountDashboard()
    const appStore = useAppStore()
    await new Promise(resolve => setTimeout(resolve, 300))
    await flushPromises()

    await wrapper.get('button[aria-label^="在线会话"]').trigger('click')

    expect(appStore.currentAppId).toBe('app-active')
    expect(push).toHaveBeenCalledWith({ path: '/license/monitor' })

    // Offline people have no session to list; their shortcut opens the user profiles.
    await wrapper.get('button[aria-label^="离线用户"]').trigger('click')
    expect(push).toHaveBeenLastCalledWith({ path: '/license/users' })
  })

  it('loads agent dashboard and hides admin-only controls', async () => {
    setUser('agent')
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      return Promise.resolve({ data: [adminApps[0]] })
    })
    const wrapper = await mountDashboard()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/apps', expect.objectContaining({
      signal: expect.any(AbortSignal)
    }))
    expect(wrapper.text()).toContain('Active App')
    expect(wrapper.text()).not.toContain('添加应用')
    expect(wrapper.text()).not.toContain('公告')
    expect(wrapper.html()).not.toContain('ArrowUp')
    expect(wrapper.html()).not.toContain('arrow-up')
  })

  it('keeps overview layout visible when apps request fails', async () => {
    setUser('admin')
    mockedApiGet.mockRejectedValueOnce(new Error('network error'))
    const wrapper = await mountDashboard()

    expect(wrapper.text()).toContain('地区分布')
    expect(wrapper.text()).toContain('请求趋势')
    expect(wrapper.text()).toContain('应用列表')
    expect(wrapper.text()).toContain('暂无数据')
    expect(wrapper.text()).toContain('添加应用')
    expect(wrapper.text()).not.toContain('还没有授权应用')
    expect(wrapper.text()).not.toContain('创建第一个应用')
  })

  it('creates an admin app and refreshes dashboard data', async () => {
    setUser('admin')
    mockedApiPost.mockImplementation((url: string) => {
      if (url === 'apps') {
        return Promise.resolve({ data: { app_id: 'app-new' } })
      }
      if (url === '/apps/app-new/versions') {
        return Promise.resolve({ data: { version_id: 'vr-new1-new1', version_number: '0.0.1' } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountDashboard()

    await buttonByText(wrapper, '添加应用').trigger('click')
    expect(wrapper.get('label[for="dashboard-create-app-name"]').text()).toBe('应用名称')
    expect(wrapper.find('#dashboard-create-app-name').exists()).toBe(true)
    expect(wrapper.get('[data-testid="dashboard-create-app-description-toggle"]').text()).toContain('应用描述 (可选)')
    expect(wrapper.find('#dashboard-create-app-description').exists()).toBe(false)
    await inputByPlaceholder(wrapper, '例如：我的应用').setValue('New App')
    await wrapper.get('[data-testid="dashboard-create-app-description-toggle"]').trigger('click')
    await textareaByPlaceholder(wrapper, '简单描述该应用的用途...').setValue('new app description')
    await buttonByText(wrapper, '立即创建').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('apps', {
      name: 'New App',
      description: 'new app description'
    })
    expect(mockedApiPost).toHaveBeenCalledWith('/apps/app-new/versions', {
      version_number: '0.0.1',
      version_code: 1,
      platform: 'all',
      title: '预发版本',
      notes: '创建应用时自动发布的预发版本'
    })
    expect(toast.success).toHaveBeenCalledWith('应用创建成功')
  })

  it('skips prerelease version creation when the option is disabled', async () => {
    setUser('admin')
    mockedApiPost.mockImplementation((url: string) => {
      if (url === 'apps') {
        return Promise.resolve({ data: { app_id: 'app-new' } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountDashboard()

    await buttonByText(wrapper, '添加应用').trigger('click')
    await inputByPlaceholder(wrapper, '例如：我的应用').setValue('New App')
    await buttonByText(wrapper, '预发版本').trigger('click')
    await buttonByText(wrapper, '立即创建').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('apps', {
      name: 'New App',
      description: ''
    })
    expect(mockedApiPost).not.toHaveBeenCalledWith('/apps/app-new/versions', expect.anything())
  })

  it('uses themed hover text for the prerelease version option', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    await buttonByText(wrapper, '添加应用').trigger('click')
    const prereleaseButton = buttonByText(wrapper, '预发版本')

    expect(prereleaseButton.attributes('title')).toBeUndefined()
    expect(prereleaseButton.attributes('aria-label')).toBe('自动发布 0.0.1 预发版本')

    await prereleaseButton.trigger('click')

    expect(prereleaseButton.attributes('aria-label')).toBe('不自动发布 0.0.1 预发版本')
  })

  it('uses themed hover text for user session shortcuts and delete autofill', async () => {
    setUser('admin')
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/geo-map')) {
        return Promise.resolve({ data: chinaGeoData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({ data: { regions: [], total: 0 } })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({
          data: {
            total_users: 10,
            active_users: 8,
            new_users: 2,
            online_users: 3
          }
        })
      }
      return Promise.resolve({ data: adminApps })
    })
    const wrapper = await mountDashboard()
    await new Promise(resolve => setTimeout(resolve, 300))
    await flushPromises()

    const onlineButton = wrapper.find('button[aria-label^="在线会话"]')
    const offlineButton = wrapper.find('button[aria-label^="离线用户"]')

    expect(onlineButton.exists()).toBe(true)
    expect(onlineButton.attributes('title')).toBeUndefined()
    expect(offlineButton.exists()).toBe(true)
    expect(offlineButton.attributes('title')).toBeUndefined()

    const onlineSegment = wrapper.find('[aria-label="在线: 3"]')
    const offlineSegment = wrapper.find('[aria-label="离线: 7"]')
    expect(onlineSegment.exists()).toBe(true)
    expect(onlineSegment.attributes('title')).toBeUndefined()
    expect(offlineSegment.exists()).toBe(true)
    expect(offlineSegment.attributes('title')).toBeUndefined()

    await buttonByText(wrapper, '管理').trigger('click')
    await buttonByText(wrapper, '删除').trigger('click')
    await flushPromises()

    const autofillButton = wrapper.find('button[aria-label="填入应用名称"]')
    expect(autofillButton.exists()).toBe(true)
    expect(autofillButton.attributes('title')).toBeUndefined()
  })

  it('fills delete confirmation name from the icon button before deleting an app', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    await buttonByText(wrapper, '管理').trigger('click')
    await buttonByText(wrapper, '删除').trigger('click')
    await flushPromises()

    // Same confirmation structure as the disable dialog: title, description row with aside, notice panel.
    expect(wrapper.get('[data-testid="dashboard-app-delete-confirm-title"]').text()).toContain('确认删除')
    expect(wrapper.get('[data-testid="dashboard-app-delete-confirm-description-row"]').text()).toContain('确定要对「Active App」执行删除操作')
    expect(wrapper.get('[data-testid="dashboard-app-delete-confirm-aside"]').text()).toMatch(/共\s*1200\s*名用户/)
    expect(wrapper.get('[data-testid="dashboard-app-delete-confirm-panel"]').text()).toContain('授权与用户数据一并清除，不可恢复')
    expect(wrapper.get('label[for="dashboard-delete-confirmation"]').text()).toContain('请输入')
    expect(wrapper.find('#dashboard-delete-confirmation').exists()).toBe(true)

    const confirmDeleteButton = buttonByText(wrapper, '确认删除')
    expect(confirmDeleteButton.attributes('disabled')).toBeDefined()

    const fillButton = wrapper.get('button[aria-label="填入应用名称"]')
    await fillButton.trigger('click')
    await flushPromises()

    expect((inputByPlaceholder(wrapper, '输入应用名称...').element as HTMLInputElement).value).toBe('Active App')
    expect(buttonByText(wrapper, '确认删除').attributes('disabled')).toBeUndefined()

    await buttonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/apps/app-active')
    expect(toast.deleted).toHaveBeenCalledWith('应用已删除')
    expect(wrapper.find('[data-testid="dashboard-app-delete-confirm-dialog"]').exists()).toBe(false)
  })

  it('keeps delete disabled for a mismatched name and closes cleanly on cancel', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    await buttonByText(wrapper, '管理').trigger('click')
    await buttonByText(wrapper, '删除').trigger('click')
    await flushPromises()

    await inputByPlaceholder(wrapper, '输入应用名称...').setValue('Active')
    await inputByPlaceholder(wrapper, '输入应用名称...').trigger('keyup.enter')
    await flushPromises()

    expect(buttonByText(wrapper, '确认删除').attributes('disabled')).toBeDefined()
    expect(mockedApiDelete).not.toHaveBeenCalled()

    await buttonByText(wrapper, '取消').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="dashboard-app-delete-confirm-dialog"]').exists()).toBe(false)
  })

  it('keeps the delete dialog open when deletion fails', async () => {
    setUser('admin')
    mockedApiDelete.mockRejectedValueOnce({ response: { data: { error: '应用仍有订单' } } })
    const wrapper = await mountDashboard()

    await buttonByText(wrapper, '管理').trigger('click')
    await buttonByText(wrapper, '删除').trigger('click')
    await flushPromises()
    await wrapper.get('button[aria-label="填入应用名称"]').trigger('click')
    await buttonByText(wrapper, '确认删除').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('应用仍有订单')
    expect(wrapper.find('[data-testid="dashboard-app-delete-confirm-dialog"]').exists()).toBe(true)
  })

  it('shows create error and keeps dialog open when app creation fails', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    await buttonByText(wrapper, '添加应用').trigger('click')
    await inputByPlaceholder(wrapper, '例如：我的应用').setValue('Broken App')
    await wrapper.get('[data-testid="dashboard-create-app-description-toggle"]').trigger('click')
    await textareaByPlaceholder(wrapper, '简单描述该应用的用途...').setValue('broken description')
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '创建应用失败' } } })

    await buttonByText(wrapper, '立即创建').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('apps', {
      name: 'Broken App',
      description: 'broken description'
    })
    expect(toast.error).toHaveBeenCalledWith('创建应用失败')
    expect(wrapper.text()).toContain('创建新应用')
    expect((inputByPlaceholder(wrapper, '例如：我的应用').element as HTMLInputElement).value).toBe('Broken App')
  })

  it('validates the create form before posting an app', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    await buttonByText(wrapper, '添加应用').trigger('click')
    await buttonByText(wrapper, '立即创建').trigger('click')

    expect(mockedApiPost).not.toHaveBeenCalledWith('apps', expect.anything())
  })

  it('switches period tabs and triggers trend fetch', async () => {
    vi.useFakeTimers()
    setUser('admin')
    const wrapper = await mountDashboard()
    mockedApiGet.mockClear()
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      return Promise.resolve({ data: adminApps })
    })

    await buttonByText(wrapper, '1H').trigger('click')
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    const trendCalls = mockedApiGet.mock.calls.filter(
      ([url]) => typeof url === 'string' && url.includes('/dashboard/trends')
    )
    const hasOneHourCall = trendCalls.some(([, config]) =>
      (config as { params?: { period?: string } })?.params?.period === '1h'
    )
    expect(hasOneHourCall).toBe(true)
    vi.useRealTimers()
  })

  it('ignores stale trend responses when period changes quickly', async () => {
    vi.useFakeTimers()
    setUser('admin')
    const trendResponses: Array<ReturnType<typeof deferred<{ data: typeof trendData }>>> = []
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        const response = deferred<{ data: typeof trendData }>()
        trendResponses.push(response)
        return response.promise
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({ data: { regions: [], total: 0 } })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({ data: { total_users: 0, active_users: 0, new_users: 0, online_users: 0 } })
      }
      return Promise.resolve({ data: adminApps })
    })
    const wrapper = await mountDashboard()
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    trendResponses[0]?.resolve({ data: trendData })
    await flushPromises()
    trendResponses.length = 0

    await buttonByText(wrapper, '1H').trigger('click')
    await vi.advanceTimersByTimeAsync(200)
    await flushPromises()
    await buttonByText(wrapper, '6H').trigger('click')
    await vi.advanceTimersByTimeAsync(200)
    await flushPromises()

    expect(trendResponses).toHaveLength(2)
    trendResponses[1]!.resolve({
      data: {
        points: [{ time: '2026-01-01T06:00:00Z', requests: 99, users: 33, ips: 11 }]
      }
    })
    await flushPromises()

    expect(trendChartOption(wrapper).series[0].data).toEqual([99])

    trendResponses[0]!.resolve({
      data: {
        points: [{ time: '2026-01-01T01:00:00Z', requests: 11, users: 7, ips: 3 }]
      }
    })
    await flushPromises()

    expect(trendChartOption(wrapper).series[0].data).toEqual([99])
    vi.useRealTimers()
  })

  it('clears dashboard debounce timers when unmounted', async () => {
    vi.useFakeTimers()
    setUser('admin')
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: () => Promise.resolve({ features: [] })
    }))
    const clearTimeoutSpy = vi.spyOn(globalThis, 'clearTimeout')
    const wrapper = await mountDashboard()

    expect(vi.getTimerCount()).toBeGreaterThanOrEqual(2)

    wrapper.unmount()

    expect(clearTimeoutSpy.mock.calls.length).toBeGreaterThanOrEqual(2)
  })

  it('toggles app trend selection via trend button and persists to localStorage', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    const firstRow = wrapper.findAll('div')
      .filter(item => item.text().includes('Active App') && item.findAll('button').length > 0)
      .sort((left, right) => left.text().length - right.text().length)[0]
    if (!firstRow) throw new Error('Active app row not found')

    const iconCard = wrapper.findAll('div').find(d => {
      const classes = d.attributes('class') || ''
      return classes.includes('w-[50px]') && classes.includes('h-[50px]')
    })
    if (!iconCard) throw new Error('Active app icon card not found')

    await iconCard.trigger('click')
    await flushPromises()
    expect(JSON.parse(localStorage.getItem('dashboard_checked_apps')!)).toContain('app-active')

    const trendButton = firstRow.findAll('button').find(b => b.attributes('aria-label') === '移出统计')
    if (!trendButton) throw new Error('Statistics button not found')

    await trendButton.trigger('click')
    await flushPromises()

    const stored = localStorage.getItem('dashboard_checked_apps')
    expect(stored).toBeTruthy()
    const parsed = JSON.parse(stored!)
    expect(parsed).not.toContain('app-active')
    expect(parsed).toContain('app-inactive')
  })

  it('renders uploaded app icon immediately while staying in manage mode', async () => {
    setUser('admin')
    const uploadedIcon = 'data:image/png;base64,uploaded-icon'

    class MockFileReader {
      result: string | ArrayBuffer | null = uploadedIcon
      onload: ((event: ProgressEvent<FileReader>) => void) | null = null

      readAsDataURL() {
        this.onload?.({} as ProgressEvent<FileReader>)
      }
    }

    vi.stubGlobal('FileReader', MockFileReader)

    const wrapper = await mountDashboard()
    await buttonByText(wrapper, '管理').trigger('click')

    expect(wrapper.get('label[for="dashboard-app-icon-upload"]').text()).toBe('上传应用图标')

    const iconCards = wrapper.findAll('div').filter(d => {
      const classes = d.attributes('class') || ''
      return classes.includes('w-[50px]') && classes.includes('h-[50px]')
    })

    await iconCards[0]!.trigger('click')

    const input = wrapper.get('input#dashboard-app-icon-upload')
    Object.defineProperty(input.element, 'files', {
      value: [new File(['icon'], 'icon.png', { type: 'image/png' })],
      configurable: true
    })
    await input.trigger('change')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/apps/app-active', { icon: uploadedIcon })
    expect(wrapper.find('img[alt="Active App"]').attributes('src')).toBe(uploadedIcon)
    expect(wrapper.text()).toContain('完成')
  })

  it('sorts apps via up/down buttons and calls sort API', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()

    await buttonByText(wrapper, '管理').trigger('click')
    await buttonByText(wrapper, '下移').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('apps/sort', {
      orders: [
        { id: 'app-inactive', sort_order: 0 },
        { id: 'app-active', sort_order: 1 }
      ]
    })
    expect(toast.success).toHaveBeenCalledWith('排序已保存')
  })

  it('shows sort error and refreshes apps when sort save fails', async () => {
    setUser('admin')
    const wrapper = await mountDashboard()
    mockedApiPost.mockRejectedValueOnce(new Error('sort failed'))
    mockedApiGet.mockClear()
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      return Promise.resolve({ data: adminApps })
    })

    await buttonByText(wrapper, '管理').trigger('click')
    await buttonByText(wrapper, '下移').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('保存排序失败')
    expect(mockedApiGet).toHaveBeenCalledWith('/apps', expect.objectContaining({
      signal: expect.any(AbortSignal)
    }))
  })

  it('displays no-check message when all apps unchecked', async () => {
    setUser('admin')
    localStorage.setItem('dashboard_checked_apps', '[]')
    const wrapper = await mountDashboard()

    expect(wrapper.text()).toContain('暂无数据')
  })

  it('refreshes map colors when the html theme class changes', async () => {
    vi.useFakeTimers()
    setUser('admin')
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: () => Promise.resolve({
        features: [
          { properties: { name: '广东省' } }
        ]
      })
    }))
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({
          data: {
            total: 8,
            regions: [{ name: '广东省', count: 8, percent: 100 }]
          }
        })
      }
      return Promise.resolve({ data: adminApps })
    })
    document.documentElement.style.setProperty('--muted', '210 20% 90%')
    document.documentElement.style.setProperty('--primary', '16 76% 50%')
    const wrapper = await mountDashboard()
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    expect(mapChartOption(wrapper).series[0].itemStyle.areaColor).toBe('hsl(210, 20%, 90%)')
    expect(mapChartOption(wrapper).visualMap.inRange.color).toEqual(['hsl(210, 20%, 90%)', 'hsl(16, 76%, 50%)'])
    expect(mapChartOption(wrapper).series[0].emphasis.itemStyle.areaColor).toBe('hsl(16, 76%, 50%)')

    document.documentElement.style.setProperty('--muted', '220 12% 18%')
    document.documentElement.style.setProperty('--primary', '160 84% 35%')
    document.documentElement.classList.add('dark')
    await vi.advanceTimersByTimeAsync(0)
    await flushPromises()

    expect(mapChartOption(wrapper).series[0].itemStyle.areaColor).toBe('hsl(220, 12%, 18%)')
    expect(mapChartOption(wrapper).visualMap.inRange.color).toEqual(['hsl(220, 12%, 18%)', 'hsl(160, 84%, 35%)'])
    expect(mapChartOption(wrapper).series[0].emphasis.itemStyle.areaColor).toBe('hsl(160, 84%, 35%)')
    vi.useRealTimers()
  })

  it('aborts an in-flight geo map request when the dashboard unmounts', async () => {
    vi.useFakeTimers()
    setUser('admin')
    const geoResponse = deferred<{ data: typeof chinaGeoData }>()
    mockedApiGet.mockImplementation((url: string) => {
      if (typeof url === 'string' && url.includes('/dashboard/geo-map')) {
        return geoResponse.promise
      }
      if (typeof url === 'string' && url.includes('/dashboard/trends')) {
        return Promise.resolve({ data: trendData })
      }
      if (typeof url === 'string' && url.includes('/dashboard/region-distribution')) {
        return Promise.resolve({ data: { regions: [], total: 0 } })
      }
      if (typeof url === 'string' && url.includes('/dashboard/user-stats')) {
        return Promise.resolve({ data: { total_users: 0, active_users: 0, new_users: 0, online_users: 0 } })
      }
      return Promise.resolve({ data: adminApps })
    })

    const wrapper = await mountDashboard()
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()

    const geoCall = mockedApiGet.mock.calls.find(([url]) => typeof url === 'string' && url.includes('/dashboard/geo-map'))
    const signal = (geoCall?.[1] as { signal?: AbortSignal } | undefined)?.signal
    expect(signal).toBeInstanceOf(AbortSignal)

    wrapper.unmount()
    expect(signal?.aborted).toBe(true)

    const registrationsBeforeLateResponse = mockedRegisterMap.mock.calls.length
    geoResponse.resolve({ data: chinaGeoData })
    await flushPromises()
    expect(mockedRegisterMap.mock.calls).toHaveLength(registrationsBeforeLateResponse)
    vi.useRealTimers()
  })

  it('keeps map theme colors in reactive chart state', () => {
    const source = readFileSync('src/views/dashboard/DashboardOverview.vue', 'utf8')

    expect(source).toContain('const mapThemeColors = ref<MapThemeColors>(')
    expect(source).toContain('mapThemeColors.value = getMapThemeColors();')
    expect(source).not.toContain('themeRevision.value;')
  })
})
