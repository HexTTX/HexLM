import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { reactive } from 'vue'
import AppealList from './AppealList.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { AppealDetail, AppealView } from '@/types/appeal'

const route = reactive<{ path: string; query: Record<string, string | undefined> }>({
  path: '/license/appeals',
  query: {}
})

const routerMocks = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn()
}))

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  info: vi.fn()
}

vi.mock('vue-router', () => ({
  useRoute: () => route,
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
  return { ...actual, useDebounceFn: (fn: () => void) => fn }
})

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    name: 'Dialog',
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open"><slot /></div>'
  },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<button type="button"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)

const user = {
  id: 'eu-1',
  app_id: 'app-1',
  mode: 'account' as const,
  user_name: 'alice',
  email_masked: '',
  phone_masked: '',
  dog_serial: null,
  level: 1,
  created_at: '2026-09-01T00:00:00Z',
  last_seen_at: null,
  state: 'active' as const,
  held: false,
  entitlement: { expires_at: null, active_tier: '', permanent: false, coin_balance: 0, freeze_until: null, trial_grant: false, active_edition_id: null },
  oauth_bindings: [],
  account_login_open: true
}

function appeal(overrides: Partial<AppealView> = {}): AppealView {
  return {
    code: 'A7K2M9QX',
    app_id: 'app-1',
    user,
    action: 'restrict_device',
    record_at: '2026-10-01T02:00:00Z',
    reason: '我只是换了台新电脑',
    submitted_at: '2026-10-01T03:00:00Z',
    stage: 'accept',
    verdict: '',
    ...overrides
  }
}

function detail(overrides: Partial<AppealDetail> = {}): AppealDetail {
  return {
    ...appeal(),
    score_then: 25,
    signals: [
      { signal_id: 'sig-1', type: 'concurrent_device', occurred_at: '2026-10-01T01:00:00Z', deducted: 10, overturned: false },
      { signal_id: 'sig-2', type: 'req_pattern', occurred_at: '2026-10-01T01:30:00Z', deducted: 15, overturned: false }
    ],
    accepted_at: null,
    accepted_by: '',
    resolved_at: null,
    resolved_by: '',
    replied_at: null,
    replied_by: '',
    ...overrides
  }
}

let current: AppealDetail

function mockResponses(items: AppealView[] = [appeal()]) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url.endsWith('/appeals')) return { data: { items: items.map(item => ({ ...item })), total: items.length } }
    if (url.endsWith('/appeals/A7K2M9QX')) return { data: { ...current } }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(AppealList, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

describe('AppealList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    route.path = '/license/appeals'
    route.query = {}
    routerMocks.push.mockImplementation(({ query }: { query: Record<string, string> }) => { route.query = query })
    routerMocks.replace.mockImplementation(({ query }: { query: Record<string, string> }) => { route.query = query })
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    useUserStore().setLogin('admin-token', { username: 'admin', role: 'admin' })
    useAppStore().setCurrentApp('app-1')
    current = detail()
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
  })

  it('lists the line\'s appeals waiting to be accepted and counts them in the footer', async () => {
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/license/appeals', { params: { app_id: 'app-1', stage: 'accept', keyword: undefined, page: 1, page_size: 20 } })
    const rows = wrapper.findAll('[data-testid="appeal-row"]')
    expect(rows).toHaveLength(1)
    expect(rows[0]!.text()).toContain('alice')
    expect(wrapper.get('[data-testid="appeal-row-meta"]').text()).toMatch(/^限制换机 · \d{4}-\d{2}-\d{2} \d{2}:\d{2}$/)
    expect(document.querySelector('[data-testid="appeals-footer-count"]')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('等待受理 1 条')
  })

  it('keeps the stage in the address and reads that stage', async () => {
    route.query = { stage: 'done' }
    mockResponses([appeal({ stage: 'done', verdict: 'approved' })])
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenLastCalledWith('/license/appeals', expect.objectContaining({ params: expect.objectContaining({ stage: 'done' }) }))
    expect(wrapper.get('[data-testid="appeal-row-verdict"]').text()).toBe('通过')

    await wrapper.get('[data-testid="appeal-stage-resolve"]').trigger('click')
    await flushPromises()
    expect(route.query.stage).toBe('resolve')
    expect(mockedGet).toHaveBeenLastCalledWith('/license/appeals', expect.objectContaining({ params: expect.objectContaining({ stage: 'resolve' }) }))
  })

  it('opens an appeal with what it was judged on and accepts it', async () => {
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="appeal-row"]').trigger('click')
    await flushPromises()

    expect(route.query.appeal).toBe('A7K2M9QX')
    expect(wrapper.get('[data-testid="appeal-dialog-reason"]').text()).toBe('我只是换了台新电脑')
    expect(wrapper.get('[data-testid="appeal-dialog-score"]').text()).toBe('25')
    expect(wrapper.findAll('[data-testid="appeal-dialog-signal"]').map(item => item.text())).toEqual([
      expect.stringMatching(/^并发设备 · .+-10$/),
      expect.stringMatching(/^请求节律 · .+-15$/)
    ])

    mockedPost.mockResolvedValue({ data: detail({ stage: 'resolve', accepted_at: '2026-10-02T00:00:00Z', accepted_by: 'admin' }) })
    await wrapper.get('[data-testid="appeal-accept"]').trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/license/appeals/A7K2M9QX/accept', {})
    expect(toast.success).toHaveBeenCalledWith('已受理')
    expect(wrapper.get('[data-testid="appeal-dialog-step-accept"]').text()).toMatch(/ · admin$/)
    expect(wrapper.find('[data-testid="appeal-approve"]').exists()).toBe(true)
  })

  it('lets the owner approve after confirming', async () => {
    current = detail({ stage: 'resolve', accepted_at: '2026-10-02T00:00:00Z', accepted_by: 'admin' })
    route.query = { stage: 'resolve', appeal: 'A7K2M9QX' }
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="appeal-approve"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="appeal-confirm-title"]').text()).toContain('通过申诉')

    mockedPost.mockResolvedValue({ data: detail({ stage: 'reply', verdict: 'approved', resolved_at: '2026-10-02T01:00:00Z', resolved_by: 'admin' }) })
    const confirm = wrapper.get('[data-testid="appeal-confirm-actions"]').findAll('button').pop()!
    await confirm.trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/license/appeals/A7K2M9QX/resolve', { verdict: 'approved' })
    expect(wrapper.get('[data-testid="appeal-dialog-step-resolve"]').text()).toMatch(/^通过 · /)
    expect(wrapper.find('[data-testid="appeal-reply"]').exists()).toBe(true)
  })

  it('reads an appeal again when somebody else just moved it', async () => {
    route.query = { appeal: 'A7K2M9QX' }
    const wrapper = await mountPage()

    mockedPost.mockRejectedValue({ status: 409, message: '这条申诉已经受理过了' })
    current = detail({ stage: 'resolve', accepted_at: '2026-10-02T00:00:00Z', accepted_by: 'agent' })
    await wrapper.get('[data-testid="appeal-accept"]').trigger('click')
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('这条申诉已经受理过了')
    expect(wrapper.get('[data-testid="appeal-dialog-stage"]').text()).toBe('等待裁决')
  })

  it('has agents accept and reply on their own portal and wait for the owner to decide', async () => {
    useUserStore().setLogin('agent-token', { username: 'agent', role: 'agent', granted_cfg: ['AppealIntake'] })
    current = detail({ stage: 'resolve', accepted_at: '2026-10-02T00:00:00Z', accepted_by: 'agent' })
    route.query = { stage: 'resolve', appeal: 'A7K2M9QX' }
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/agent/license/appeals', expect.anything())
    expect(mockedGet).toHaveBeenCalledWith('/agent/license/appeals/A7K2M9QX')
    expect(wrapper.find('[data-testid="appeal-approve"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="appeal-waiting-owner"]').text()).toBe('等会长裁决')

    await wrapper.get('[data-testid="appeal-dialog-user"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/agent-portal/users', query: { user: 'eu-1' } })
  })

  it('says when there is nothing to handle', async () => {
    mockResponses([])
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="appeals-empty"]').exists()).toBe(true)
  })
})
