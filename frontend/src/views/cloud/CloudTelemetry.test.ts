import type { AxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import CloudTelemetry from './CloudTelemetry.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { TelemetryEvent } from '@/types/telemetry'

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }

vi.mock('@/lib/axios', () => ({ default: { get: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return { ...actual, useDebounceFn: (fn: () => void) => fn }
})

vi.mock('@/components/ui/select', () => ({
  Select: { name: 'Select', props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], template: '<div><slot /></div>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span />' }
}))

const mockedGet = vi.mocked(api.get)

function event(overrides: Partial<TelemetryEvent> = {}): TelemetryEvent {
  return {
    event_id: 'e-1', event_type: 'export', feat_code: 'pro', extra: { pages: '12', format: 'pdf' },
    occurred_at: '2026-10-01T08:30:15Z', ingested_at: '2026-10-01T08:30:16Z', end_user_id: 'eu-alice-0001', user_label: 'alice', shared: false,
    ...overrides
  }
}

function mockResponses(options: { types?: Array<{ event_type: string; events: number; users: number }>; pages?: TelemetryEvent[][] } = {}) {
  const types = options.types ?? [{ event_type: 'export', events: 1204, users: 318 }, { event_type: 'crash', events: 17, users: 9 }]
  const pages = options.pages ?? [[event(), event({ event_id: 'e-2', event_type: 'crash', feat_code: '', extra: {}, end_user_id: 'eu-shared', user_label: 'front_desk', shared: true })], [event({ event_id: 'e-3' })]]
  mockedGet.mockImplementation(async (url: string, config?: AxiosRequestConfig) => {
    if (url === '/cloud/telemetry/summary') return { data: { total: types.reduce((sum, item) => sum + item.events, 0), items: types } }
    if (url === '/cloud/telemetry/events') {
      const page = config?.params?.cursor ? 1 : 0
      return { data: { items: pages[page] ?? [], next_cursor: page === 0 && pages.length > 1 ? 'next-page' : '' } }
    }
    throw new Error(`Unexpected GET ${url}`)
  })
}

function setupStores(appId: string | null, cloudEnabled = true) {
  useUserStore().setLogin('admin-token', { username: 'admin', role: 'admin' })
  const store = useAppStore()
  store.apps = appId ? [{ app_id: appId, name: 'Line', status: 'active', cloud_enabled: cloudEnabled }] : []
  store.setCurrentApp(appId)
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(CloudTelemetry, {
    attachTo: document.body,
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="`${to.path}?user=${to.query.user}`"><slot /></a>' } } }
  })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function lastEventsParams() {
  const call = mockedGet.mock.calls.filter(([url]) => url === '/cloud/telemetry/events').pop()
  return (call?.[1] as { params: Record<string, unknown> }).params
}

describe('CloudTelemetry', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('summarizes the last seven days by type and lists the newest events', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/cloud/telemetry/summary', { params: { app_id: 'app-1', days: 7 } })
    expect(lastEventsParams()).toEqual({ app_id: 'app-1', days: 7, limit: 50 })
    const types = wrapper.findAll('[data-testid="telemetry-type-row"]')
    expect(types.map(row => row.text())).toEqual(['export1,204318', 'crash179'])
    expect(document.querySelector('[data-testid="telemetry-footer-count"]')?.textContent).toContain('共 1,221 条事件')

    const rows = wrapper.findAll('[data-testid="telemetry-event-row"]')
    expect(rows[0]!.get('[data-testid="telemetry-event-feat"]').text()).toBe('pro')
    expect(rows[0]!.get('[data-testid="telemetry-event-extra"]').text()).toBe('format=pdf pages=12')
    expect(rows[0]!.get('[data-testid="telemetry-event-user"]').attributes('href')).toBe('/license/users?user=eu-alice-0001')
    expect(rows[1]!.get('[data-testid="telemetry-event-user"]').element.tagName).toBe('SPAN')
    expect(rows[1]!.text()).toContain('front_desk')
  })

  it('narrows the events by a summary row, a search and the range', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.findAll('[data-testid="telemetry-type-row"]')[1]!.trigger('click')
    await flushPromises()
    expect(lastEventsParams()).toMatchObject({ event_type: 'crash' })
    expect(wrapper.findAll('[data-testid="telemetry-type-row"]')[1]!.attributes('aria-pressed')).toBe('true')
    await wrapper.findAll('[data-testid="telemetry-type-row"]')[1]!.trigger('click')
    await flushPromises()
    expect(lastEventsParams().event_type).toBeUndefined()

    await wrapper.get('#telemetry-search').setValue('alice')
    await flushPromises()
    expect(lastEventsParams()).toMatchObject({ q: 'alice' })

    // The phone range select and the desktop tabs share one value.
    await wrapper.findAllComponents({ name: 'Select' })[1]!.vm.$emit('update:modelValue', '30')
    await flushPromises()
    expect(mockedGet).toHaveBeenCalledWith('/cloud/telemetry/summary', { params: { app_id: 'app-1', days: 30 } })
  })

  it('loads the next page after the last event', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="telemetry-load-more"]').trigger('click')
    await flushPromises()
    expect(lastEventsParams()).toMatchObject({ cursor: 'next-page' })
    expect(wrapper.findAll('[data-testid="telemetry-event-row"]')).toHaveLength(3)
    expect(wrapper.find('[data-testid="telemetry-load-more"]').exists()).toBe(false)
  })

  it('says when nothing was reported and when the cloud switch is off', async () => {
    setupStores('app-1', false)
    mockResponses({ types: [], pages: [[]] })
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="telemetry-empty"]').text()).toContain('这段时间还没有埋点')
    expect(wrapper.get('[data-testid="telemetry-cloud-off"]').text()).toContain('云端服务已关闭')
  })
})
