/******************************************************************************
 *  File: frontend/src/views/license/SessionMonitor.test.ts
 *  Description: Frontend module for SessionMonitor test, with helpers and types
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
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setListViewport } from '@/test/listViewport'
import SessionMonitor from './SessionMonitor.vue'
import IPLocationText from '@/components/IPLocationText.vue'
import UserIdentity from '@/components/UserIdentity.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'

const push = vi.fn()
const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  processing: vi.fn()
}

vi.mock('vue-router', () => ({
  useRouter: () => ({ push }),
  useRoute: () => ({ query: {} })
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
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)

interface SessionFixture {
  id: string
  user_id: string
  username: string
  device: string
  device_type: 'mobile' | 'desktop' | 'laptop'
  ip: string
  location: string
  carrier?: string
  status: 'online' | 'offline'
  version: string
  login_at: string
  last_active: string
  duration: number
}

const sessions: SessionFixture[] = [
  {
    id: 'session-1',
    user_id: 'user-1',
    username: 'alpha',
    device: 'Windows PC',
    device_type: 'desktop',
    ip: '127.0.0.1',
    location: '上海',
    carrier: '中国电信',
    status: 'online',
    version: '1.0.0',
    login_at: '2026-01-01T00:00:00Z',
    last_active: new Date().toISOString(),
    duration: 125
  },
  {
    id: 'session-2',
    user_id: 'user-2',
    username: 'bravo',
    device: 'Android Phone',
    device_type: 'mobile',
    ip: '10.0.0.2',
    location: '北京',
    carrier: '中国移动',
    status: 'offline',
    version: '1.1.0',
    login_at: '2026-01-02T00:00:00Z',
    last_active: '2026-01-02T03:04:00Z',
    duration: 35
  }
]


async function mountSessionMonitor() {
  const wrapper = mount(SessionMonitor, {
    attachTo: document.body
  })
  await flushPromises()
  return wrapper
}

function setupCurrentApp(currentAppId: string | null) {
  const appStore = useAppStore()
  appStore.setCurrentApp(currentAppId)
}

function mockSessionResponses(items = sessions, bindDevice = true) {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/apps/app-1') {
      return Promise.resolve({ data: { bind_device: bindDevice } })
    }
    if (url === 'sessions') {
      return Promise.resolve({ data: { items } })
    }
    return Promise.resolve({ data: {} })
  })
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#session-search')
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (button) return button
  const teleportedButton = Array.from(document.body.querySelectorAll('button'))
    .find(item => item.textContent?.includes(text))
  if (!teleportedButton) throw new Error(`Button not found: ${text}`)
  return new DOMWrapper(teleportedButton)
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

describe('SessionMonitor', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    setListViewport(false)
    mockSessionResponses()
    mockedApiPost.mockResolvedValue({ data: {} })
  })

  afterEach(() => {
    vi.runOnlyPendingTimers()
    vi.useRealTimers()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('does not request session data and shows app selection empty state without current app', async () => {
    setupCurrentApp(null)
    const wrapper = await mountSessionMonitor()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('暂无会话，请先创建应用')
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
  })

  it('loads app config and sessions with current app', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountSessionMonitor()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1', expect.objectContaining({
      signal: expect.any(AbortSignal)
    }))
    expect(mockedApiGet).toHaveBeenCalledWith('sessions', expect.objectContaining({
      params: {
        app_id: 'app-1'
      },
      signal: expect.any(AbortSignal)
    }))
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('Windows PC')
    expect(wrapper.text()).toContain('上海')
    expect(wrapper.text()).not.toContain('127.0.0.1 [上海]')
    expect(wrapper.text()).toContain('1.0.0')
    expect(wrapper.text()).toContain('在线')
    expect(wrapper.get('[data-testid="session-monitor-page"]').classes()).toEqual(expect.arrayContaining([
      'overflow-hidden',
      'p-3',
      'md:p-4'
    ]))
    expect(wrapper.get('[data-testid="session-monitor-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      '-mx-3',
      'overflow-y-auto',
      'px-3',
      'md:-mx-4',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="session-monitor-content"]').classes()).toContain('space-y-3')
    expect(wrapper.get('[data-testid="session-card-list"]').classes()).toEqual(expect.arrayContaining([
      'space-y-3',
      'sm:space-y-4'
    ]))
    expect(searchInput(wrapper).attributes('placeholder')).toBe('搜索会话...')
    const refreshButton = buttonByText(wrapper, '刷新').element
    expect(refreshButton.classList.contains('hidden')).toBe(true)
    expect(refreshButton.classList.contains('sm:inline-flex')).toBe(true)
    expect(wrapper.get('[data-testid="session-status-filter-select"]').classes()).toEqual(expect.arrayContaining([
      'w-24',
      'shrink-0',
      'sm:hidden'
    ]))
    expect(wrapper.get('label[for="session-status-filter"]').text()).toBe('筛选会话状态')
    expect(wrapper.get('[data-testid="session-status-filter-select"]').attributes('aria-labelledby')).toBe('session-status-filter-label')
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
    expect(wrapper.get('[data-testid="list-search-filters"]').classes()).not.toContain('w-full')
    expect(wrapper.get('[data-testid="session-status-filter-chip-online"]').attributes('role')).toBe('tab')
    expect(wrapper.get('[data-testid="session-status-filter-tabs"]').classes()).toContain('hexlm-filter-tabs-list')
    const firstSessionCard = wrapper.findAll('[data-testid="session-card"]')[0]!
    expect(firstSessionCard.classes()).toEqual(expect.arrayContaining([
      'p-3',
      'sm:p-0'
    ]))
    expect(firstSessionCard.get('[data-testid="session-card-main"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'sm:grid',
      'sm:grid-cols-[minmax(190px,1.1fr)_minmax(130px,0.8fr)_minmax(110px,0.7fr)_minmax(100px,0.6fr)_76px_80px]',
      'xl:grid-cols-[minmax(260px,1.1fr)_minmax(180px,0.8fr)_minmax(150px,0.7fr)_minmax(132px,0.6fr)_88px_88px]',
      'sm:gap-0'
    ]))
    expect(firstSessionCard.get('[data-testid="session-card-body"]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'sm:contents'
    ]))
    expect(firstSessionCard.get('[data-testid="session-card-metrics"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-[minmax(0,1fr)_auto]',
      'sm:contents'
    ]))
    expect(firstSessionCard.get('[data-testid="session-card-desktop-health"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'sm:contents'
    ]))
    expect(firstSessionCard.get('[data-testid="session-card-device-location-row"]').classes()).toContain('sm:border-l')
    expect(firstSessionCard.get('[data-testid="session-card-duration"]').classes()).toEqual(expect.arrayContaining([
      'flex',
      'items-center',
      'justify-between',
      'gap-2',
      'sm:border-l',
      'sm:py-[5px]',
    ]))
    expect(firstSessionCard.get('[data-testid="session-card-desktop-active"]').classes()).toEqual(expect.arrayContaining([
      'w-[5.75rem]',
      'shrink-0',
      'text-left',
    ]))
    expect(firstSessionCard.get('[data-testid="session-card-desktop-active"]').classes()).not.toContain('text-right')
    expect(firstSessionCard.get('[data-testid="session-card-desktop-active"]').classes()).not.toContain('w-[7.25rem]')

    expect(firstSessionCard.get('[data-testid="session-card-version"]').classes()).toEqual(expect.arrayContaining([
      'flex',
      'items-center',
      'justify-center',
      'sm:border-l',
      'sm:py-[5px]',
    ]))
    expect(firstSessionCard.get('[data-testid="session-card-duration"]').text()).not.toContain('时长')
    expect(firstSessionCard.get('[data-testid="session-card-version"]').text()).not.toContain('客户端版本')
    expect(firstSessionCard.get('[data-testid="session-card-version"]').text()).not.toContain('版本')

    expect(firstSessionCard.get('[data-testid="session-card-actions"]').classes()).toEqual(expect.arrayContaining([
      'absolute',
      'right-2.5',
      'top-2.5',
      'flex',
      'items-center',
      'gap-0.5',
      'sm:static',
      'sm:border-l',
      'sm:justify-end',
      'sm:justify-self-stretch',
      'sm:py-[5px]',
      'sm:pr-3'
    ]))
    const viewDetailButton = firstSessionCard.get('[data-testid="session-view-detail-button"]')
    const forceOfflineButton = firstSessionCard.get('[data-testid="session-force-offline-button"]')
    expect(viewDetailButton.attributes('aria-label') || viewDetailButton.attributes('title') || viewDetailButton.attributes('label')).toMatch(/查看详情/)
    expect(forceOfflineButton.attributes('aria-label') || forceOfflineButton.attributes('title') || forceOfflineButton.attributes('label')).toMatch(/强制下线/)
    expect(viewDetailButton.classes()).toEqual(expect.arrayContaining([
      'sm:opacity-50',
      'sm:group-hover:opacity-100'
    ]))
    expect(forceOfflineButton.classes()).toEqual(expect.arrayContaining([
      'hover:text-destructive',
      'sm:opacity-50',
      'sm:group-hover:opacity-100'
    ]))
    // Keep detail before force-offline in DOM order.
    expect(
      viewDetailButton.element.compareDocumentPosition(forceOfflineButton.element)
      & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(firstSessionCard.get('[data-testid="session-card-mobile-status-badge"]').classes()).toEqual(expect.arrayContaining([
      'absolute',
      'right-24',
      'top-3',
      'sm:hidden'
    ]))
    expect(firstSessionCard.get('[data-testid="session-card-desktop-status"]').classes()).toEqual(expect.arrayContaining([
      'hidden', 'sm:flex', 'sm:border-l', 'sm:py-[5px]'
    ]))
    expect(firstSessionCard.get('[data-testid="session-card-compact-details"]').classes()).toContain('sm:hidden')
    expect(firstSessionCard.get('[data-testid="session-card-device-location-row"]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'grid-cols-[minmax(0,1fr)_max-content]',
      'sm:w-auto'
    ]))
    expect(firstSessionCard.get('[data-testid="session-card-mobile-location"]').classes()).toContain('justify-end')
    const mobileLocationClass = String(firstSessionCard.findComponent(IPLocationText).props('class') ?? '')
    expect(mobileLocationClass).toContain('px-0')
    expect(mobileLocationClass).toContain('py-0')
    expect(firstSessionCard.get('[data-testid="session-card-mobile-active"]').classes()).toContain('text-right')
    expect(firstSessionCard.get('[data-testid="session-card-compact-details"]').text()).toContain('活跃于')
    expect(firstSessionCard.get('[data-testid="session-card-compact-details"]').text()).not.toContain('版本')
    expect(firstSessionCard.find('[data-testid="session-card-expanded-details"]').exists()).toBe(false)
    await firstSessionCard.trigger('click')
    const expandedDetails = firstSessionCard.get('[data-testid="session-card-expanded-details"]')
    expect(expandedDetails.classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'rounded-md'
    ]))
    expect(expandedDetails.text()).toContain('IP')
    expect(expandedDetails.text()).toContain('版本')
    expect(expandedDetails.text()).toContain('会话')
    expect(expandedDetails.text()).toContain('设备ID')
    expect(expandedDetails.text()).not.toContain('登录')
    expect(expandedDetails.findAll('[data-testid="session-card-expanded-right"]').every(item => item.classes().includes('text-right'))).toBe(true)
    expect(expandedDetails.get('[data-testid="session-card-expanded-version"]').classes()).not.toContain('text-green-600')
    const secondSessionCard = wrapper.findAll('[data-testid="session-card"]')[1]!
    await secondSessionCard.trigger('click')
    expect(firstSessionCard.find('[data-testid="session-card-expanded-details"]').exists()).toBe(false)
    expect(secondSessionCard.find('[data-testid="session-card-expanded-details"]').exists()).toBe(true)
  })

  it('aligns the desktop status and action divider to the search and filter midpoint', async () => {
    setupCurrentApp('app-1')
    setListViewport(true)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'list-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'list-search-filters': DOMRect.fromRect({ x: 972, y: 123, width: 291, height: 32 }),
        'session-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 88 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountSessionMonitor()

    expect(wrapper.get('[data-testid="session-card-main"]').attributes('style')).toContain(
      'grid-template-columns: 281px 204px 178px 153px 88px 295px;'
    )
  })

  it('reloads sessions with keyword and status filters', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountSessionMonitor()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('alpha')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('sessions', expect.objectContaining({
      params: {
        app_id: 'app-1',
        keyword: 'alpha'
      },
      signal: expect.any(AbortSignal)
    }))

    await wrapper.get('[data-testid="session-status-filter-chip-offline"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('sessions', expect.objectContaining({
      params: {
        app_id: 'app-1',
        status: 'offline',
        keyword: 'alpha'
      },
      signal: expect.any(AbortSignal)
    }))

    mockedApiGet.mockClear()
    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('sessions', expect.objectContaining({
      params: {
        app_id: 'app-1',
        status: 'offline',
        keyword: 'alpha'
      },
      signal: expect.any(AbortSignal)
    }))
    expect(toast.success).toHaveBeenCalledWith('离线会话已刷新')
  })

  it('renders online and offline session details', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountSessionMonitor()

    expect(wrapper.text()).toContain('在线')
    expect(wrapper.text()).toContain('离线')
    expect(wrapper.text()).toContain('Android Phone')
    expect(wrapper.text()).toContain('北京')
    expect(wrapper.text()).not.toContain('10.0.0.2 [北京]')
    expect(wrapper.text()).toContain('1.1.0')
    expect(wrapper.text()).toContain('2h 5m')
    expect(wrapper.text()).toContain('35m')
    expect(wrapper.text()).not.toContain('2小时5分钟')
    expect(wrapper.text()).not.toContain('35分钟')
    expect(wrapper.text()).not.toMatch(/时长\s/)
    expect(wrapper.get('[data-testid="session-card-desktop-active"]').text()).toContain('最后活跃')
    expect(wrapper.get('[data-testid="session-card-version"]').text()).toContain('1.0.0')
    expect(wrapper.get('[data-testid="session-card-version"]').text()).not.toContain('客户端版本')

  })

  it('computes duration from backend session timestamps when duration is missing', async () => {
    vi.setSystemTime(new Date('2026-01-01T02:30:00Z'))
    setupCurrentApp('app-1')
    mockSessionResponses([
      {
        ...sessions[0]!,
        created_at: '2026-01-01T00:00:00Z',
        last_heartbeat_at: '2026-01-01T02:25:00Z',
        duration: undefined as unknown as number,
        login_at: '',
        last_active: '',
        device_info: 'Windows PC'
      } as SessionFixture
    ])

    const wrapper = await mountSessionMonitor()

    expect(wrapper.text()).toContain('2h 30m')
    expect(wrapper.text()).toContain('活跃于 5分钟前')
    expect(wrapper.text()).not.toContain('NaN')
    expect(wrapper.text()).not.toContain('2小时30分钟')
  })

  it('coarsens long last-active ages instead of printing large day counts', async () => {
    vi.setSystemTime(new Date('2026-07-01T00:00:00Z'))
    setupCurrentApp('app-1')
    mockSessionResponses([
      {
        ...sessions[0]!,
        id: 'session-days',
        last_active: '2026-06-28T00:00:00Z', // 3 days
      },
      {
        ...sessions[0]!,
        id: 'session-one-week',
        username: 'one-week',
        last_active: '2026-06-22T00:00:00Z', // 9 days
      },
      {
        ...sessions[0]!,
        id: 'session-half-month',
        username: 'half-month',
        last_active: '2026-06-11T00:00:00Z', // 20 days
      },
      {
        ...sessions[0]!,
        id: 'session-one-month',
        username: 'one-month',
        last_active: '2026-05-01T00:00:00Z', // 61 days
      },
      {
        ...sessions[0]!,
        id: 'session-half-year',
        username: 'half',
        last_active: '2025-12-01T00:00:00Z', // ~212 days
      },
      {
        ...sessions[0]!,
        id: 'session-one-year',
        username: 'year1',
        last_active: '2025-06-01T00:00:00Z', // ~395 days
      },
      {
        ...sessions[0]!,
        id: 'session-two-years',
        username: 'year2',
        last_active: '2024-06-01T00:00:00Z', // ~760 days
      },
      {
        ...sessions[0]!,
        id: 'session-three-years',
        username: 'year3',
        last_active: '2022-06-01T00:00:00Z', // ~1491 days
      },
    ])

    const wrapper = await mountSessionMonitor()
    const labels = wrapper.findAll('[data-testid="session-card-desktop-active"]').map(item => item.text())

    expect(labels.some(text => text.includes('3天前'))).toBe(true)
    expect(labels.some(text => text.includes('一周前'))).toBe(true)
    expect(labels.some(text => text.includes('半月前'))).toBe(true)
    expect(labels.some(text => text.includes('一月前'))).toBe(true)
    expect(labels.some(text => text.includes('半年前'))).toBe(true)
    expect(labels.some(text => text.includes('一年前'))).toBe(true)
    expect(labels.some(text => text.includes('两年前'))).toBe(true)
    expect(labels.some(text => text.includes('三年前'))).toBe(true)
    // Beyond one week must not keep emitting exact multi-digit day counts.
    expect(labels.every(text => !/(?:[7-9]|[1-9]\d+)天前/.test(text))).toBe(true)
  })

  it('labels missing client version instead of rendering a bare dash', async () => {
    setupCurrentApp('app-1')
    mockSessionResponses([
      {
        ...sessions[0]!,
        version: ''
      }
    ])

    const wrapper = await mountSessionMonitor()

    expect(wrapper.get('[data-testid="session-card-version"]').text()).toContain('未上报')
    expect(wrapper.get('[data-testid="session-card-version"]').text()).not.toContain('版本')
    expect(wrapper.text()).not.toContain(' - ')
  })

  it('shows bind device warning and navigates to app config', async () => {
    setupCurrentApp('app-1')
    mockSessionResponses(sessions, false)
    const wrapper = await mountSessionMonitor()

    expect(wrapper.text()).toContain('设备绑定未启用')
    expect(wrapper.text()).toContain('用户可在多设备同时登录')

    await buttonByText(wrapper, '前往配置').trigger('click')

    expect(push).toHaveBeenCalledWith({
      path: '/apps/info',
      query: { id: 'app-1', tab: 'security' }
    })
  })

  it('stacks the bind device warning controls on narrow screens', async () => {
    setupCurrentApp('app-1')
    mockSessionResponses(sessions, false)
    const wrapper = await mountSessionMonitor()

    expect(wrapper.get('[data-testid="session-bind-warning"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'sm:flex-row',
      'sm:items-center'
    ]))
    expect(wrapper.get('[data-testid="session-bind-warning-actions"]').classes()).toEqual(expect.arrayContaining([
      'w-full',
      'sm:w-auto'
    ]))
  })

  it('opens detail and kicks a session', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountSessionMonitor()
    mockedApiGet.mockClear()

    await wrapper.get('[data-testid="session-view-detail-button"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('会话详情')
    expect(wrapper.text()).toContain('用户ID')
    expect(wrapper.findAllComponents(IPLocationText).some(component => component.props('locationOnly') === true)).toBe(true)
    expect(wrapper.get('[data-testid="session-detail-scroll-area"]').classes()).toEqual(expect.arrayContaining([
      'min-h-0',
      'max-sm:overflow-y-auto'
    ]))
    expect(wrapper.get('[data-testid="session-detail-desktop-overview"]').classes()).toEqual(expect.arrayContaining([
      'hidden', 'sm:block'
    ]))
    expect(wrapper.get('[data-testid="session-detail-desktop-diagnostics"]').classes()).toEqual(expect.arrayContaining([
      'grid', 'grid-cols-2'
    ]))
    expect(wrapper.get('[data-testid="session-detail-desktop-overview-panel"]').classes()).toEqual(expect.arrayContaining([
      'sm:rounded-none', 'sm:border-0', 'sm:bg-transparent'
    ]))
    expect(wrapper.get('[data-testid="session-detail-desktop-network-panel"]').classes()).toEqual(expect.arrayContaining([
      'sm:rounded-none', 'sm:border-x-0', 'sm:border-b-0', 'sm:border-t'
    ]))
    expect(wrapper.get('[data-testid="session-detail-ip-field"]').classes()).toEqual(expect.arrayContaining([
      'flex', 'items-center', 'justify-between'
    ]))
    expect(wrapper.get('[data-testid="session-detail-login-time-field"]').classes()).toEqual(expect.arrayContaining([
      'flex', 'items-center', 'justify-between'
    ]))
    expect(wrapper.get('[data-testid="session-detail-network-fields"]').classes()).toContain('divide-y')
    expect(wrapper.get('[data-testid="session-detail-health-fields"]').classes()).toContain('divide-y')
    expect(wrapper.get('[data-testid="session-detail-user-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'max-sm:gap-y-2'
    ]))
    expect(wrapper.get('[data-testid="session-detail-user-panel"]').classes()).toContain('max-sm:pt-3')
    expect(wrapper.get('[data-testid="session-detail-user-label"]').classes()).toContain('max-sm:hidden')
    expect(wrapper.get('[data-testid="session-detail-user-grid"]').findComponent(UserIdentity).props('class') || '').not.toContain('max-sm:pr-20')
    expect(wrapper.get('[data-testid="session-detail-status-field"]').classes()).toEqual(expect.arrayContaining([
      'flex', 'items-center', 'justify-between', 'sm:block'
    ]))
    expect(wrapper.get('[data-testid="session-detail-duration-field"]').classes()).toEqual(expect.arrayContaining([
      'flex', 'items-center', 'justify-between', 'sm:block'
    ]))
    expect(wrapper.get('[data-testid="session-detail-device-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'max-sm:gap-y-2'
    ]))
    expect(wrapper.get('[data-testid="session-detail-time-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-2',
      'max-sm:gap-y-2'
    ]))
    expect(wrapper.get('[data-testid="session-detail-footer"]').classes()).toEqual(expect.arrayContaining([
      'shrink-0', 'sm:border-t', 'sm:pt-3'
    ]))

    await buttonByText(wrapper, '强制下线').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('确认强制下线')
    expect(wrapper.get('[data-testid="session-kick-risk-section"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-0', 'sm:bg-transparent'
    ]))
    expect(wrapper.get('[data-testid="session-kick-confirm-panel"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-0', 'sm:bg-transparent'
    ]))
    expect(exactButtonByText(wrapper, '确认下线').exists()).toBe(true)
    expect(wrapper.get('[data-testid="session-kick-target-field"]').classes()).toEqual(expect.arrayContaining([
      'flex', 'items-center', 'justify-between'
    ]))
    expect(wrapper.text()).toContain('会话将立即失效，用户需重新登录。')

    await exactButtonByText(wrapper, '确认下线').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/sessions/session-1/kick')
    expect(toast.success).toHaveBeenCalledWith('已踢出用户 alpha')
    expect(mockedApiGet).toHaveBeenCalledWith('sessions', expect.objectContaining({
      params: {
        app_id: 'app-1'
      },
      signal: expect.any(AbortSignal)
    }))
  })

  it('shows error and does not reload when kicking a session fails', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountSessionMonitor()

    await wrapper.get('[data-testid="session-view-detail-button"]').trigger('click')
    await flushPromises()

    await buttonByText(wrapper, '强制下线').trigger('click')
    await flushPromises()

    mockedApiGet.mockClear()
    mockedApiPost.mockRejectedValueOnce({ response: { data: { message: '下线失败' } } })

    await exactButtonByText(wrapper, '确认下线').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/sessions/session-1/kick')
    expect(toast.error).toHaveBeenCalledWith('下线失败')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('确认强制下线')
    expect(exactButtonByText(wrapper, '确认下线').attributes('disabled')).toBeUndefined()
  })

  it('disables kick confirmation while request is pending and prevents duplicate submissions', async () => {
    setupCurrentApp('app-1')
    let resolveKick: (value: { data: Record<string, never> }) => void = () => undefined
    mockedApiPost.mockReturnValue(new Promise(resolve => {
      resolveKick = resolve
    }))
    const wrapper = await mountSessionMonitor()

    await wrapper.get('[data-testid="session-view-detail-button"]').trigger('click')
    await flushPromises()
    await buttonByText(wrapper, '强制下线').trigger('click')
    await flushPromises()

    await exactButtonByText(wrapper, '确认下线').trigger('click')
    await exactButtonByText(wrapper, '确认下线').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledTimes(1)
    expect(exactButtonByText(wrapper, '取消').attributes('disabled')).toBeDefined()
    expect(exactButtonByText(wrapper, '确认下线').attributes('disabled')).toBeDefined()

    resolveKick({ data: {} })
    await flushPromises()

    expect(wrapper.text()).not.toContain('确认强制下线')
  })

  it('shows error state and toast when sessions request fails', async () => {
    setupCurrentApp('app-1')
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps/app-1') {
        return Promise.resolve({ data: { bind_device: true } })
      }
      if (url === 'sessions') {
        return Promise.reject({ response: { data: { message: '会话失败' } } })
      }
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountSessionMonitor()

    expect(wrapper.text()).toContain('会话暂时不可用')
    expect(wrapper.text()).toContain('会话失败')
    expect(toast.error).toHaveBeenCalledWith('会话失败')
  })

  it('shows empty state when sessions list is empty', async () => {
    setupCurrentApp('app-1')
    mockSessionResponses([])
    const wrapper = await mountSessionMonitor()

    expect(wrapper.text()).toContain('暂无会话')
  })

  it('refreshes sessions successfully', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountSessionMonitor()
    mockedApiGet.mockClear()

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('sessions', expect.objectContaining({
      params: {
        app_id: 'app-1'
      },
      signal: expect.any(AbortSignal)
    }))
    expect(toast.success).toHaveBeenCalledWith('会话已刷新')
  })

  it('aborts an in-flight sessions request silently when the monitor unmounts', async () => {
    setupCurrentApp('app-1')
    let rejectSessions!: (reason?: unknown) => void
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps/app-1') {
        return Promise.resolve({ data: { bind_device: true } })
      }
      if (url === 'sessions') {
        return new Promise((_, reject) => {
          rejectSessions = reject
        })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountSessionMonitor()
    const sessionsCall = mockedApiGet.mock.calls.find(([url]) => url === 'sessions')
    const signal = (sessionsCall?.[1] as { signal?: AbortSignal } | undefined)?.signal
    expect(signal).toBeInstanceOf(AbortSignal)

    wrapper.unmount()
    expect(signal?.aborted).toBe(true)

    rejectSessions({ code: 'ERR_CANCELED' })
    await flushPromises()
    expect(toast.error).not.toHaveBeenCalled()
  })

  it('keeps cached sessions and shows stale alert when refresh fails', async () => {
    setupCurrentApp('app-1')
    const wrapper = await mountSessionMonitor()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps/app-1') {
        return Promise.resolve({ data: { bind_device: true } })
      }
      if (url === 'sessions') {
        return Promise.reject({ response: { data: { message: '刷新会话失败' } } })
      }
      return Promise.resolve({ data: {} })
    })

    await buttonByText(wrapper, '刷新').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的会话')
    expect(wrapper.text()).toContain('alpha')
    expect(toast.error).toHaveBeenCalledWith('刷新会话失败')
    mockSessionResponses()
  })

  it('reloads app config and sessions when current app changes', async () => {
    setupCurrentApp('app-1')
    await mountSessionMonitor()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/apps/app-2') {
        return Promise.resolve({ data: { bind_device: true } })
      }
      if (url === 'sessions') {
        return Promise.resolve({ data: { items: sessions } })
      }
      return Promise.resolve({ data: {} })
    })
    mockedApiGet.mockClear()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-2', expect.objectContaining({
      signal: expect.any(AbortSignal)
    }))
    expect(mockedApiGet).toHaveBeenCalledWith('sessions', expect.objectContaining({
      params: {
        app_id: 'app-2'
      },
      signal: expect.any(AbortSignal)
    }))
  })

  it('auto refreshes sessions every minute', async () => {
    setupCurrentApp('app-1')
    await mountSessionMonitor()
    mockedApiGet.mockClear()

    vi.advanceTimersByTime(60000)
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('sessions', expect.objectContaining({
      params: {
        app_id: 'app-1'
      },
      signal: expect.any(AbortSignal)
    }))
  })
})
