import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ref } from 'vue'
import SessionMonitor from './SessionMonitor.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { AdminSession } from '@/types/session'

const routerMocks = vi.hoisted(() => ({ push: vi.fn() }))
const wideScreen = vi.hoisted(() => ({ value: true }))

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  info: vi.fn()
}

vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/license/monitor', query: {} }),
  useRouter: () => routerMocks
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

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return {
    ...actual,
    useDebounceFn: (fn: () => void) => fn,
    useMediaQuery: () => ref(wideScreen.value)
  }
})

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    name: 'Dialog',
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open"><slot /></div>'
  },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: {
    name: 'Select',
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<div><slot /></div>'
  },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], template: '<button type="button" :data-value="value"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)

const now = Date.now()
const iso = (offsetMs: number) => new Date(now + offsetMs).toISOString()

function session(overrides: Partial<AdminSession>): AdminSession {
  return {
    id: 's-1',
    app_id: 'app-1',
    user: { id: 'eu-1', mode: 'account', user_name: 'lin_xiao', email_masked: '', phone_masked: '', dog_serial: null },
    version_id: 'vr-aaaa-1111',
    version_number: '1.2.0',
    device_id: 'dev-1',
    device_info: 'Windows 11',
    ip: '203.0.113.7',
    location: '上海',
    carrier: '电信',
    status: 'online',
    last_heartbeat_at: iso(-30_000),
    expires_at: iso(330_000),
    created_at: iso(-3_600_000),
    ...overrides
  }
}

const sessions: AdminSession[] = [
  session({}),
  session({
    id: 's-2',
    user: { id: 'eu-2', mode: 'onecard', user_name: null, email_masked: '', phone_masked: '', dog_serial: null },
    device_info: '',
    version_number: '',
    version_id: 'vr-gone-0000',
    location: '',
    carrier: '',
    status: 'lost',
    last_heartbeat_at: iso(-5 * 60_000),
    expires_at: iso(60_000)
  })
]

const versions = [
  { version_id: 'vr-aaaa-1111', version_number: '1.2.0', status: 'active' },
  { version_id: 'vr-bbbb-2222', version_number: '1.0.0', status: 'revoked' }
]

function mockResponses(items = sessions, onlineUsers = 1) {
  mockedApiGet.mockImplementation(async (url: string) => {
    if (url === 'sessions') return { data: { items: items.map(item => ({ ...item })), total: items.length, online_users: onlineUsers } }
    if (url === '/apps/app-1/versions') return { data: { items: versions } }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedApiPost.mockResolvedValue({ data: { message: '已断开' } })
}

function setupStores(currentAppId: string | null) {
  useUserStore().setLogin('admin-token', { username: 'admin', role: 'admin' })
  useAppStore().setCurrentApp(currentAppId)
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(SessionMonitor, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function row(wrapper: ReturnType<typeof mount>, id: string) {
  return wrapper.get(`[data-testid="session-row"][data-session-id="${id}"]`)
}

function lastListParams() {
  const calls = mockedApiGet.mock.calls.filter(([url]) => url === 'sessions')
  return (calls[calls.length - 1]?.[1] as { params: Record<string, unknown> } | undefined)?.params
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').filter(item => item.text().trim() === text).pop()
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

describe('SessionMonitor', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    wideScreen.value = true
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('does not request sessions without a current app', async () => {
    setupStores(null)
    const wrapper = await mountPage()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('还没有软件线，请先创建应用')
  })

  it('lists one row per session as a table on wide screens', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    expect(lastListParams()).toEqual({ app_id: 'app-1', page: 1, page_size: 20 })
    expect(wrapper.get('[data-testid="session-list"]').attributes('data-layout')).toBe('table')
    expect(wrapper.get('[data-testid="session-list-head"]').text()).toContain('最近心跳')
    const first = row(wrapper, 's-1')
    expect(first.get('[data-testid="session-user"]').text()).toBe('lin_xiao')
    expect(first.get('[data-testid="session-device"]').text()).toBe('Windows 11')
    expect(first.get('[data-testid="session-version"]').text()).toBe('版本 1.2.0')
    expect(first.get('[data-testid="session-place"]').text()).toBe('上海 电信')
    expect(first.get('[data-testid="session-status"]').text()).toBe('在线')
    const second = row(wrapper, 's-2')
    expect(second.get('[data-testid="session-user"]').text()).toBe('卡密用户')
    expect(second.get('[data-testid="session-device"]').text()).toBe('未上报设备')
    expect(second.get('[data-testid="session-version"]').text()).toBe('版本 vr-gone-0000')
    expect(second.get('[data-testid="session-status"]').text()).toBe('失联')
    expect(document.querySelector('[data-testid="session-footer-count"]')?.textContent?.replace(/\s+/g, '')).toBe('在线1人·会话2个')
  })

  it('shows cards on narrow screens', async () => {
    wideScreen.value = false
    setupStores('app-1')
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="session-list"]').attributes('data-layout')).toBe('card')
    expect(wrapper.find('[data-testid="session-list-head"]').exists()).toBe(false)
    expect(row(wrapper, 's-1').get('[data-testid="session-meta"]').text()).toContain('203.0.113.7 上海 电信 · 心跳')
  })

  it('filters by version and keyword and offers every version of the line', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    const options = wrapper.get('[data-testid="session-toolbar"]').findAll('button[data-value]').map(item => item.text())
    expect(options).toEqual(['全部版本', '版本 1.2.0', '版本 1.0.0（已吊销）'])

    wrapper.getComponent({ name: 'Select' }).vm.$emit('update:modelValue', 'vr-aaaa-1111')
    await flushPromises()
    expect(lastListParams()).toEqual({ app_id: 'app-1', page: 1, page_size: 20, version_id: 'vr-aaaa-1111' })

    await wrapper.get('[data-testid="session-search-input"]').setValue(' 203.0 ')
    await flushPromises()
    expect(lastListParams()).toEqual({ app_id: 'app-1', page: 1, page_size: 20, version_id: 'vr-aaaa-1111', keyword: '203.0' })

    mockResponses([])
    wrapper.getComponent({ name: 'Select' }).vm.$emit('update:modelValue', 'vr-bbbb-2222')
    await flushPromises()
    expect(wrapper.get('[data-testid="session-empty-filtered"]').text()).toContain('没有匹配的会话')
    await wrapper.get('[data-testid="session-clear-filters"]').trigger('click')
    await flushPromises()
    expect(lastListParams()).toEqual({ app_id: 'app-1', page: 1, page_size: 20 })
    expect(wrapper.get('[data-testid="session-empty"]').text()).toContain('当前没有在线会话')
  })

  it('opens the identity profile on its sessions tab', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await row(wrapper, 's-2').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/license/users', query: { user: 'eu-2', tab: 'devices' } })
  })

  it('disconnects a device after confirmation and reloads the list', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await row(wrapper, 's-1').get('[data-testid="session-disconnect"]').trigger('click')
    expect(routerMocks.push).not.toHaveBeenCalled()
    const dialog = wrapper.get('[data-testid="session-disconnect-dialog"]')
    expect(dialog.text()).toContain('Windows 11 · lin_xiao')
    expect(dialog.text()).toContain('这个人的其他设备不受影响')
    await buttonByText(wrapper, '断开').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/sessions/s-1/disconnect')
    expect(toast.success).toHaveBeenCalledWith('已断开这台设备')
    expect(wrapper.find('[data-testid="session-disconnect-dialog"]').exists()).toBe(false)
    expect(mockedApiGet.mock.calls.filter(([url]) => url === 'sessions')).toHaveLength(2)
  })

  it('keeps the dialog open and says why when disconnecting fails', async () => {
    setupStores('app-1')
    mockedApiPost.mockRejectedValueOnce({ response: { status: 404, data: { error: '会话不存在' } } })
    const wrapper = await mountPage()

    await row(wrapper, 's-1').get('[data-testid="session-disconnect"]').trigger('click')
    await buttonByText(wrapper, '断开').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('会话不存在')
    expect(wrapper.find('[data-testid="session-disconnect-dialog"]').exists()).toBe(true)
  })

  it('shows a retryable error on the first load and a banner when a refresh fails', async () => {
    setupStores('app-1')
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === 'sessions') throw { response: { status: 500, data: { error: '获取会话列表失败' } } }
      return { data: { items: versions } }
    })
    const wrapper = await mountPage()
    expect(wrapper.text()).toContain('会话暂时不可用')
    expect(toast.error).not.toHaveBeenCalled()

    mockResponses()
    await buttonByText(wrapper, '重新加载').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="session-row"]')).toHaveLength(2)

    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === 'sessions') throw { response: { status: 500, data: { error: '获取会话列表失败' } } }
      return { data: { items: versions } }
    })
    wrapper.findComponent({ name: 'SessionMonitorToolbar' }).vm.$emit('refresh')
    await flushPromises()
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的会话')
    expect(wrapper.findAll('[data-testid="session-row"]')).toHaveLength(2)
  })
})

describe('SessionMonitor auto refresh', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    vi.useFakeTimers()
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    vi.useRealTimers()
  })

  it('refreshes the list every minute without a toast and stops when the page goes away', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()
    const listCalls = () => mockedApiGet.mock.calls.filter(([url]) => url === 'sessions').length
    expect(listCalls()).toBe(1)

    await vi.advanceTimersByTimeAsync(60_000)
    expect(listCalls()).toBe(2)
    expect(toast.success).not.toHaveBeenCalled()

    wrapper.unmount()
    mounted.splice(0)
    await vi.advanceTimersByTimeAsync(120_000)
    expect(listCalls()).toBe(2)
  })
})
