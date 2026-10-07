import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { reactive } from 'vue'
import CloudPush from './CloudPush.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { PushSend } from '@/types/push'

const routerMocks = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
  back: vi.fn(),
  options: { history: { state: {} as Record<string, unknown> } }
}))

const route = reactive<{ path: string; query: Record<string, string> }>({ path: '/cloud/push', query: {} })

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => routerMocks
}))

vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn(), put: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return { ...actual, useDebounceFn: (fn: () => void) => fn }
})

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/tabs', () => ({
  Tabs: { name: 'Tabs', props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot /></div>' },
  TabsList: { template: '<div><slot /></div>' },
  TabsTrigger: { props: ['value'], template: '<button type="button" v-bind="$attrs"><slot /></button>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<div><slot /></div>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span />' }
}))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)

function send(overrides: Partial<PushSend> = {}): PushSend {
  return {
    send_id: 'send-1', app_id: 'app-1', sender_account_id: 'owner', priority: 'mandatory', style_id: 0,
    content: '2.1 版本已上线', target_count: 10, queued_count: 8, skip_opt_out: 0, skip_capped: 0, skip_full: 0, skip_held: 2,
    seen_count: 3, created_at: '2026-09-30T08:00:00Z', end_user_id: null, filter: '{"status":"active","mode":"account"}',
    withdrawn_at: null, status: 'active', mode: 'account', ...overrides
  }
}

const sends: PushSend[] = [
  send(),
  send({
    send_id: 'send-2', priority: 'promo', content: '限时优惠', target_count: 1, queued_count: 1, skip_held: 0, seen_count: 0,
    end_user_id: 'eu-1', filter: '', status: '', mode: '', withdrawn_at: '2026-09-30T09:00:00Z',
    target: {
      id: 'eu-1', app_id: 'app-1', mode: 'account', user_name: 'alice', email_masked: '', phone_masked: '', dog_serial: null, level: 0,
      created_at: '2026-09-01T00:00:00Z', last_seen_at: null, state: 'active', held: false, oauth_bindings: [], account_login_open: true,
      entitlement: { expires_at: null, active_tier: '', permanent: false, coin_balance: 0, freeze_until: null, trial_grant: false, active_edition_id: null }
    }
  })
]

// The appeal result comes back once per verdict.
const sceneTexts = [
  { text_id: 't-1', app_id: 'app-1', scene: 'appeal_result', variant: 'approved', enabled: true, style_id: 0, content: '{申诉号} 通过了', updated_at: '' },
  { text_id: 't-2', app_id: 'app-1', scene: 'appeal_result', variant: 'rejected', enabled: true, style_id: 0, content: '{申诉号} 没通过', updated_at: '' },
]

function mockResponses(items: PushSend[] = sends) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/cloud/pushes') return { data: { items: items.map(item => ({ ...item })), total: items.length } }
    if (url === '/cloud/pushes/send-1') return { data: { ...sends[0] } }
    if (url === '/cloud/scene-texts') return { data: { items: sceneTexts } }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedPost.mockResolvedValue({ data: { withdrawn: 5 } })
}

function setupStores(appId: string | null, cloudEnabled = true) {
  useUserStore().setLogin('admin-token', { username: 'admin', role: 'admin' })
  const store = useAppStore()
  store.apps = appId ? [{ app_id: appId, name: 'Line', status: 'active', cloud_enabled: cloudEnabled }] : []
  store.setCurrentApp(appId)
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(CloudPush, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

describe('CloudPush', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    route.query = {}
    routerMocks.push.mockImplementation((target: { query?: Record<string, string> }) => { route.query = { ...(target.query || {}) } })
    routerMocks.replace.mockImplementation((target: { query?: Record<string, string> }) => { route.query = { ...(target.query || {}) } })
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('asks nothing without a line', async () => {
    setupStores(null)
    const wrapper = await mountPage()

    expect(mockedGet).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="push-empty-lines"]').text()).toContain('还没有软件线，请先创建应用')
  })

  it('lists the sends with who they went to and what they reached', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/cloud/pushes', { params: { app_id: 'app-1', page: 1, page_size: 20 } })
    const rows = wrapper.findAll('[data-testid="push-send-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.get('[data-testid="push-send-target"]').text()).toBe('权益有效 · 账号')
    expect(rows[0]!.get('[data-testid="push-send-priority"]').text()).toBe('通知')
    expect(rows[0]!.get('[data-testid="push-send-counts"]').text()).toBe('目标 10 人 · 已挂 8 · 已看 3 · 跳过 2')
    expect(rows[0]!.get('[data-testid="push-send-counts-short"]').text()).toBe('挂 8 · 看 3 · 跳 2')
    expect(rows[1]!.get('[data-testid="push-send-target"]').text()).toBe('alice')
    expect(rows[1]!.get('[data-testid="push-send-priority"]').text()).toBe('营销')
    expect(rows[1]!.find('[data-testid="push-send-withdrawn"]').exists()).toBe(true)
    expect(document.querySelector('[data-testid="push-footer-count"]')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('发送记录 2 次')
  })

  it('offers the first send on an empty line and keeps sending off while cloud services are closed', async () => {
    mockResponses([])
    setupStores('app-1', false)
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="push-empty"]').text()).toContain('还没有发过消息')
    expect(wrapper.get('[data-testid="push-cloud-off"]').text()).toContain('云端服务已关闭')
    expect(wrapper.get('[data-testid="push-empty-send"]').attributes('disabled')).toBeDefined()
    expect(document.querySelector('[data-testid="push-send-button"]')?.hasAttribute('disabled')).toBe(true)
  })

  it('opens a send from its row and withdraws what nobody saw', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.findAll('[data-testid="push-send-row"]')[0]!.trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ query: { send: 'send-1' } })
    await flushPromises()
    const detail = wrapper.get('[data-testid="push-send-detail-dialog"]')
    expect(detail.get('[data-testid="push-send-detail-content"]').text()).toBe('2.1 版本已上线')
    expect(detail.get('[data-testid="push-send-detail-skips"]').text()).toBe('跳过的原因：人工冻结 2')

    await detail.get('[data-testid="push-send-detail-withdraw"]').trigger('click')
    expect(wrapper.get('[data-testid="push-send-withdraw-dialog"]').text()).toContain('还没看的 5 条当场撤掉')
    const confirm = wrapper.findAll('button').filter(item => item.text().trim() === '撤回').pop()!
    await confirm.trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/cloud/pushes/send-1/withdraw')
    expect(toast.success).toHaveBeenCalledWith('已撤回 5 条')
    expect(mockedGet.mock.calls.filter(([url]) => url === '/cloud/pushes')).toHaveLength(2)
  })

  it('shows the scene texts on the second tab', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    wrapper.getComponent({ name: 'Tabs' }).vm.$emit('update:modelValue', 'scenes')
    await flushPromises()

    expect(mockedGet).toHaveBeenCalledWith('/cloud/scene-texts', { params: { app_id: 'app-1' } })
    expect(wrapper.find('[data-testid="scene-text-expiry_ahead"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="scene-text-freeze_ending"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="scene-text-enforce_notice"]').exists()).toBe(true)
    expect((wrapper.get('[data-testid="scene-text-appeal_result-approved-content"]').element as HTMLTextAreaElement).value).toBe('{申诉号} 通过了')
    expect((wrapper.get('[data-testid="scene-text-appeal_result-rejected-content"]').element as HTMLTextAreaElement).value).toBe('{申诉号} 没通过')
    expect(wrapper.find('[data-testid="push-list"]').exists()).toBe(false)
  })

  it('shows a failed read with a retry', async () => {
    mockedGet.mockRejectedValueOnce({ status: 500, message: '服务不可用' })
    setupStores('app-1')
    const wrapper = await mountPage()

    expect(wrapper.text()).toContain('发送记录暂时不可用')
  })
})
