/******************************************************************************
 *  File: frontend/src/views/system/SystemStatus.test.ts
 *  Description: Frontend module for SystemStatus test, with helpers and types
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
import SystemStatus from './SystemStatus.vue'
import api, { authApi } from '@/lib/axios'
import { useUserStore } from '@/stores/user'

const routerMocks = vi.hoisted(() => ({
  push: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: routerMocks.push
  })
}))

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  show: vi.fn()
}

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    put: vi.fn(),
    post: vi.fn()
  },
  authApi: {
    get: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/select', () => ({
  Select: { props: ['modelValue'], emits: ['update:modelValue'], template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>' },
  SelectContent: { inheritAttrs: false, template: '<slot />' },
  SelectItem: { props: ['value'], template: '<option :value="value"><slot /></option>' },
  SelectTrigger: { template: '<div v-bind="$attrs"><slot /></div>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/switch', () => ({
  Switch: { props: ['modelValue'], emits: ['update:modelValue'], template: '<button type="button" @click="$emit(\'update:modelValue\', !modelValue)"><slot /></button>' }
}))

vi.mock('@/components/ui/textarea', () => ({
  Textarea: { props: ['modelValue'], template: '<textarea readonly :value="modelValue"></textarea>' }
}))

vi.mock('@/components/ui/tooltip', () => ({
  Tooltip: { template: '<div><slot /></div>' },
  TooltipContent: { template: '<div><slot /></div>' },
  TooltipProvider: { template: '<div><slot /></div>' },
  TooltipTrigger: { template: '<div><slot /></div>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPut = vi.mocked(api.put)
const mockedApiPost = vi.mocked(api.post)
const mockedAuthGet = vi.mocked(authApi.get)

const metrics = [
  { id: 'cpu', name: 'CPU', value: 35, used: '35%', total: '100%', max: 100, unit: '%' },
  { id: 'memory', name: '内存', value: 68, used: '6.8GB', total: '10GB', max: 100, unit: '%' },
  { id: 'goroutine', name: '协程', value: 42, used: '42', total: '100', max: 100, unit: '' }
]

const services = [
  {
    id: 'api',
    name: 'API 服务',
    status: 'operational',
    latency: 30,
    uptime: '1h',
    uptime_seconds: 3600,
    start_time: '2026-05-18T08:00:00Z'
  },
  {
    id: 'db',
    name: '数据库',
    status: 'degraded',
    latency: 90,
    uptime: '2h',
    uptime_seconds: 7200,
    start_time: '2026-05-18T07:00:00Z'
  }
]

const incidents = [
  {
    id: 'inc-1',
    title: '数据库延迟升高',
    status: 'investigating',
    time: '10:00',
    desc: '正在排查慢查询'
  }
]

function setupUser(role: 'admin' | 'agent' = 'admin') {
  const userStore = useUserStore()
  userStore.setLogin(`${role}-token`, {
    id: `${role}-1`,
    username: `${role}-user`,
    email: `${role}@example.test`,
    role
  })
}

function mockSystemResponses() {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === '/system/metrics') {
      return Promise.resolve({ data: { metrics: metrics.map(item => ({ ...item })) } })
    }
    if (url === '/agent/system/services') {
      return Promise.resolve({
        data: {
          services: [{ id: 'agent_portal', name: '代理门户', status: 'operational' }]
        }
      })
    }
    if (url === '/system/services') {
      return Promise.resolve({
        data: {
          services: services.map(item => ({ ...item })),
          incidents: incidents.map(item => ({ ...item }))
        }
      })
    }
    return Promise.resolve({ data: {} })
  })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiPost.mockResolvedValue({ data: {} })
}

async function mountSystemStatus() {
  const wrapper = mount(SystemStatus, {
    attachTo: document.body
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function teleportedButtonByText(text: string) {
  const button = Array.from(document.body.querySelectorAll('button')).find(item => item.textContent?.includes(text))
  if (!button) throw new Error(`Teleported button not found: ${text}`)
  return button
}

describe('SystemStatus', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-05-18T10:00:00Z'))
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div>'
    vi.clearAllMocks()
    routerMocks.push.mockClear()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockSystemResponses()
    mockedAuthGet.mockReset()
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads admin system status data without security settings', async () => {
    setupUser('admin')
    const wrapper = await mountSystemStatus()

    expect(wrapper.get('[data-testid="system-status-page"]').classes()).toEqual(expect.arrayContaining(['p-3', 'md:p-4']))
    const headerActions = document.querySelector('[data-testid="system-status-header-actions"]')
    expect(Array.from(headerActions?.classList ?? [])).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-[minmax(0,1fr)_auto]',
      'md:flex',
      'md:w-full',
      'xl:w-auto',
    ]))
    const modeSelector = document.querySelector('[data-testid="system-status-mode-select"]')
    expect(Array.from(modeSelector?.classList ?? [])).toEqual(expect.arrayContaining([
      'min-w-0',
      'md:flex-1',
      'xl:flex-none',
    ]))
    const modeTrigger = modeSelector?.querySelector('.app-control-panel')
    expect(modeTrigger).not.toBeNull()
    expect(modeTrigger?.classList.contains('bg-background/50')).toBe(false)
    const refreshButton = document.querySelector('[data-testid="system-status-refresh-button"]')
    expect(Array.from(refreshButton?.classList ?? [])).toEqual(expect.arrayContaining([
      'hidden',
      'md:inline-flex',
      'md:w-auto'
    ]))
    expect(mockedApiGet).toHaveBeenCalledWith('/system/metrics', expect.objectContaining({
      signal: expect.any(AbortSignal)
    }))
    expect(mockedApiGet).toHaveBeenCalledWith('/system/services', expect.objectContaining({
      signal: expect.any(AbortSignal)
    }))
    expect(mockedApiGet).not.toHaveBeenCalledWith('system/security')
    expect(wrapper.text()).toContain('性能下降')
    expect(wrapper.text()).toContain('服务状态')
    expect(wrapper.text()).toContain('(2 个服务)')
    expect(wrapper.text()).toContain('API 服务')
    expect(wrapper.text()).toContain('数据库')
    expect(wrapper.get('[data-testid="system-services-header"]').classes()).toEqual(expect.arrayContaining([
      'flex-col',
      'md:flex-row'
    ]))
    expect(wrapper.get('[data-testid="system-services-mobile-summary"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-3',
      'gap-2',
      'md:hidden'
    ]))
    expect(wrapper.get('[data-testid="system-services-mobile-services"]').classes()).toEqual(expect.arrayContaining([
      'flex',
      'items-center',
      'justify-between'
    ]))
    expect(wrapper.get('[data-testid="system-services-mobile-latency"]').classes()).toEqual(expect.arrayContaining([
      'flex',
      'items-center',
      'justify-between'
    ]))
    expect(wrapper.get('[data-testid="system-services-mobile-uptime"]').classes()).toEqual(expect.arrayContaining([
      'flex',
      'items-center',
      'justify-between'
    ]))
    expect(wrapper.get('[data-testid="system-services-mobile-uptime-value"]').text()).toBe('1h 30m')
    expect(wrapper.get('[data-testid="system-services-desktop-summary"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'md:flex'
    ]))
    expect(wrapper.get('[data-testid="system-services-collapse"]').classes()).toContain('collapse-panel-transition')
    expect(wrapper.get('[data-testid="system-services-collapse"]').classes()).toContain('collapse-panel-fade')
    expect(wrapper.text()).toMatch(/启动时间:\s*\d{4}-\d{2}-\d{2} \d{2}:\d{2}/)
    expect(wrapper.text()).not.toContain('2026-05-18T08:00:00Z')
    expect(wrapper.text()).toContain('延迟 60ms')
    expect(wrapper.text()).toContain('CPU')
    expect(wrapper.text()).toContain('35%')
    expect(wrapper.text()).toContain('内存')
    expect(wrapper.text()).toContain('10GB / 6.8GB')
    expect(wrapper.text()).toContain('数据库延迟升高')
    expect(wrapper.text()).toContain('正在排查慢查询')
    expect(wrapper.text()).not.toContain('安全配置')
    expect(wrapper.text()).not.toContain('jwt-secret-preview')
  })

  it('says where shared state lives on the cache row and why it is not there', async () => {
    setupUser('admin')
    const cacheRow = (shared: Record<string, string>, status = 'operational') => ({
      id: 'cache', name: '缓存服务', status, latency: 1, uptime_seconds: 60, start_time: '2026-05-18T09:59:00Z', shared,
    })
    const rows = [
      cacheRow({ backend: 'redis', shape: 'multi', breaker: 'closed', breaker_since: '0001-01-01T00:00:00Z', instance_id: 'node-a' }),
    ]
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/system/services') return Promise.resolve({ data: { services: rows.map(item => structuredClone(item)), incidents: [] } })
      return Promise.resolve({ data: {} })
    })
    const wrapper = await mountSystemStatus()
    expect(wrapper.get('[data-testid="system-service-shared"]').text()).toBe('Redis · 多实例 · 本实例 node-a')
    expect(wrapper.get('[data-testid="system-service-shared"]').classes()).toEqual(expect.arrayContaining(['truncate', 'text-muted-foreground']))
    expect(wrapper.findAll('[data-testid="system-service-shared"]')).toHaveLength(1)
    wrapper.unmount()

    rows[0] = cacheRow({ backend: 'memory', shape: 'single', breaker: 'closed', instance_id: 'host:42' })
    const single = await mountSystemStatus()
    expect(single.get('[data-testid="system-service-shared"]').text()).toBe('内存 · 单机')
    single.unmount()

    rows[0] = cacheRow({ backend: 'redis', shape: 'multi', breaker: 'open', breaker_since: '2026-05-18T09:58:00Z', instance_id: 'node-a' }, 'outage')
    const open = await mountSystemStatus()
    expect(open.get('[data-testid="system-service-shared"]').text()).toMatch(/^熔断中 · \d{2}:\d{2} 起$/)
    expect(open.get('[data-testid="system-service-shared"]').classes()).toContain('text-red-500')
    expect(open.text()).toContain('暂时不可用')
    open.unmount()

    rows[0] = cacheRow({ backend: 'redis', shape: 'single', breaker: 'fallback', instance_id: 'node-a' }, 'degraded')
    const fallback = await mountSystemStatus()
    expect(fallback.get('[data-testid="system-service-shared"]').text()).toBe('已切内存，等 Redis 回来')
    expect(fallback.text()).toContain('降级')
  })

  it('keeps service and metric grids legible for compact desktop widths', async () => {
    setupUser('admin')
    const wrapper = await mountSystemStatus()

    expect(wrapper.get('[data-testid="system-services-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-1',
      'sm:grid-cols-2',
      'xl:grid-cols-4',
    ]))
    expect(wrapper.get('[data-testid="system-metrics-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid',
      'xl:grid-cols-4',
    ]))
  })

  it('shows an expandable mobile account card before service status', async () => {
    setupUser('admin')
    const wrapper = await mountSystemStatus()

    const accountCard = wrapper.get('[data-testid="mobile-status-account-card"]')
    const serviceCard = wrapper.get('[data-testid="system-services-card"]')
    expect(accountCard.classes()).toContain('md:hidden')
    expect(serviceCard.classes()).toContain('md:!mt-0')
    expect(accountCard.element.compareDocumentPosition(serviceCard.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(accountCard.text()).toContain('admin-user')
    expect(accountCard.text()).toContain('admin@example.test')
    expect(wrapper.find('[data-testid="mobile-status-account-actions"]').exists()).toBe(false)

    await wrapper.get('[data-testid="mobile-status-account-toggle"]').trigger('click')

    expect(wrapper.get('[data-testid="mobile-status-account-actions"]').text()).toContain('个人资料')
    expect(wrapper.get('[data-testid="mobile-status-account-actions"]').text()).toContain('退出登录')
  })

  it('hydrates a legacy session email for the mobile account card', async () => {
    const userStore = useUserStore()
    userStore.setLogin('legacy-token', {
      id: 'legacy-user',
      username: 'legacy-user',
      role: 'admin'
    })
    mockedAuthGet.mockResolvedValueOnce({
      data: {
        username: 'legacy-user',
        email: 'legacy@example.test'
      }
    })

    const wrapper = await mountSystemStatus()

    expect(mockedAuthGet).toHaveBeenCalledWith('/auth/me', expect.objectContaining({
      timeout: 5000,
      signal: expect.any(AbortSignal)
    }))
    expect(userStore.user?.email).toBe('legacy@example.test')
    expect(wrapper.get('[data-testid="mobile-status-account-card"]').text()).toContain('legacy@example.test')
  })

  it('aborts profile hydration and ignores its late response after unmount', async () => {
    const userStore = useUserStore()
    userStore.setLogin('legacy-token', {
      id: 'legacy-user',
      username: 'legacy-user',
      role: 'admin'
    })
    let resolveProfile!: (value: { data: { username: string; email: string } }) => void
    mockedAuthGet.mockReturnValue(new Promise(resolve => {
      resolveProfile = resolve
    }))

    const wrapper = await mountSystemStatus()
    const profileCall = mockedAuthGet.mock.calls[0]
    const signal = (profileCall?.[1] as { signal?: AbortSignal } | undefined)?.signal
    expect(signal).toBeInstanceOf(AbortSignal)

    wrapper.unmount()
    expect(signal?.aborted).toBe(true)

    resolveProfile({ data: { username: 'late-user', email: 'late@example.test' } })
    await flushPromises()
    expect(userStore.user?.email).toBeUndefined()
  })

  it('opens the current profile and clears mobile session when logout remains pending', async () => {
    setupUser('agent')
    const fetchMock = vi.fn().mockImplementation(() => new Promise(() => undefined))
    vi.stubGlobal('fetch', fetchMock)
    const wrapper = await mountSystemStatus()

    await wrapper.get('[data-testid="mobile-status-account-toggle"]').trigger('click')
    await wrapper.get('[data-testid="mobile-status-account-profile"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/agent-portal/profile')

    await wrapper.get('[data-testid="mobile-status-account-logout"]').trigger('click')
    await flushPromises()

    expect(fetchMock).toHaveBeenCalledWith('/auth/logout', expect.objectContaining({
      method: 'POST',
      headers: expect.objectContaining({ Authorization: 'Bearer agent-token' })
    }))
    expect(useUserStore().token).toBe('')
    expect(routerMocks.push).toHaveBeenCalledWith('/login')
    const { consumeExplicitLogout } = await import('@/lib/session')
    expect(consumeExplicitLogout()).toBe(true)
  })

  it('limits agents to the portal availability view', async () => {
    setupUser('agent')
    const wrapper = await mountSystemStatus()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/system/services', expect.objectContaining({
      signal: expect.any(AbortSignal)
    }))
    expect(mockedApiGet).not.toHaveBeenCalledWith('/agent/system/metrics')
    expect(mockedApiGet).not.toHaveBeenCalledWith('system/security')
    expect(wrapper.text()).toContain('服务状态')
    expect(wrapper.text()).toContain('代理门户')
    expect(wrapper.text()).not.toContain('系统指标')
    expect(wrapper.text()).not.toContain('CPU')
    expect(wrapper.text()).not.toContain('数据库延迟升高')
    expect(wrapper.text()).not.toContain('安全配置')
  })

  it('refreshes all data successfully and switches refresh mode', async () => {
    setupUser('admin')
    await mountSystemStatus()
    mockedApiGet.mockClear()

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/system/metrics', expect.objectContaining({
      signal: expect.any(AbortSignal)
    }))
    expect(mockedApiGet).toHaveBeenCalledWith('/system/services', expect.objectContaining({
      signal: expect.any(AbortSignal)
    }))
    expect(mockedApiGet).not.toHaveBeenCalledWith('system/security')
    expect(toast.show).toHaveBeenCalledWith('数据已刷新', 'blue')

    const modeSelect = document.body.querySelector('select')
    if (!modeSelect) throw new Error('Refresh mode select not found')
    modeSelect.value = 'balanced'
    modeSelect.dispatchEvent(new Event('change'))
    await flushPromises()

    expect(toast.show).toHaveBeenCalledWith('已切换至均衡模式，指标 10s / 服务 30s', 'gray')
  })

  it('shows partial refresh warning and stale data alerts', async () => {
    setupUser('admin')
    const wrapper = await mountSystemStatus()
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/system/metrics') {
        return Promise.reject(new Error('metrics failed'))
      }
      if (url === '/system/services') {
        return Promise.resolve({
          data: {
            services: services.map(item => ({ ...item })),
            incidents: incidents.map(item => ({ ...item }))
          }
        })
      }
      return Promise.resolve({ data: {} })
    })

    teleportedButtonByText('刷新').click()
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('部分数据刷新失败')
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的系统指标')
    expect(wrapper.text()).toContain('系统指标刷新失败，请稍后重试')
  })

  it('shows empty states when endpoints return no data', async () => {
    setupUser('admin')
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/system/metrics') {
        return Promise.resolve({ data: { metrics: [] } })
      }
      if (url === '/system/services') {
        return Promise.resolve({ data: { services: [], incidents: [] } })
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = await mountSystemStatus()

    expect(wrapper.text()).toContain('(0 个服务)')
    expect(wrapper.text()).toContain('暂无服务状态数据')
    expect(wrapper.text()).toContain('暂无系统指标数据')
    expect(wrapper.text()).toContain('系统运行正常，无异常事件')
    expect(wrapper.get('[data-testid="system-incidents-empty"]').classes()).toEqual(expect.arrayContaining([
      'py-3',
      'md:py-6'
    ]))
    expect(wrapper.get('[data-testid="system-incidents-empty-icon"]').classes()).toEqual(expect.arrayContaining([
      'hidden',
      'md:block'
    ]))
  })

  it('shows explicit shared loading messages while services and metrics are loading', async () => {
    setupUser('admin')
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/system/metrics' || url === '/system/services') {
        return new Promise(() => undefined)
      }
      return Promise.resolve({ data: {} })
    })

    const wrapper = mount(SystemStatus, {
      attachTo: document.body
    })
    await flushPromises()

    expect(wrapper.text()).toContain('正在加载服务状态...')
    expect(wrapper.text()).toContain('正在加载系统指标...')
  })

  it('pauses status polling while the tab is hidden and resumes on return', async () => {
    vi.useFakeTimers()
    let hidden = false
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => hidden })
    try {
      setupUser('admin')
      const wrapper = await mountSystemStatus()
      mockedApiGet.mockClear()

      hidden = true
      document.dispatchEvent(new Event('visibilitychange'))
      await vi.advanceTimersByTimeAsync(20_000)
      expect(mockedApiGet).not.toHaveBeenCalled()

      hidden = false
      document.dispatchEvent(new Event('visibilitychange'))
      await flushPromises()
      expect(mockedApiGet).toHaveBeenCalledWith('/system/services', expect.anything())
      expect(mockedApiGet).toHaveBeenCalledWith('/system/metrics', expect.anything())
      wrapper.unmount()
    } finally {
      vi.useRealTimers()
      Object.defineProperty(document, 'hidden', { configurable: true, value: false })
    }
  })
})
