import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { reactive, ref } from 'vue'
import EnterpriseList from './EnterpriseList.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { Enterprise, EnterpriseDevice, EnterpriseMember, EnterpriseProvider, SeatLogRow, SharedCredential } from '@/types/enterprise'

const wideScreen = vi.hoisted(() => ({ value: true }))

const route = reactive<{ path: string; query: Record<string, string> }>({
  path: '/license/enterprises',
  query: {}
})

const routerMocks = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
  back: vi.fn(),
  resolve: vi.fn(),
  options: { history: { state: {} as Record<string, unknown> } }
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
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return {
    ...actual,
    useClipboard: () => ({ copy: vi.fn() }),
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
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<button type="button"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const mockedApiDelete = vi.mocked(api.delete)

function enterprise(overrides: Partial<Enterprise> = {}): Enterprise {
  return {
    organization_id: 'org-lab',
    name: '星辰工作室',
    seat_cap: 5,
    member_mode: 'shared',
    status: 'active',
    expired: false,
    expires_at: '2030-12-31T15:59:59Z',
    seats_in_use: 2,
    listed: 4,
    registered: 6,
    chain_cap: 25,
    created_at: '2026-09-01T00:00:00Z',
    ...overrides
  }
}

const lab = enterprise()
const bar = enterprise({ organization_id: 'org-bar', name: '蓝海网吧', status: 'disabled', seat_cap: 20, seats_in_use: 0, listed: 0, registered: 0, chain_cap: 100, expires_at: null })

const credentials: SharedCredential[] = [
  { end_user_id: 'eu-account-0001', mode: 'account', name: 'lab_shared', created_at: '2026-09-02T00:00:00Z', registered: 3, online: 2 },
  { end_user_id: 'eu-card-00020002', mode: 'onecard', name: '', created_at: '2026-09-03T00:00:00Z', registered: 1, online: 0 }
]

function device(overrides: Partial<EnterpriseDevice>): EnterpriseDevice {
  return {
    chain_id: 'chain-1',
    device_info: 'Front desk',
    end_user_id: 'eu-account-0001',
    credential_mode: 'account',
    credential_name: 'lab_shared',
    registered_at: '2026-09-05T02:00:00Z',
    listed: true,
    status: 'online',
    ip: '203.0.113.7',
    location: '上海',
    last_heartbeat_at: new Date(Date.now() - 30_000).toISOString(),
    session_expires_at: new Date(Date.now() + 300_000).toISOString(),
    ...overrides
  }
}

const devices: EnterpriseDevice[] = [
  device({ chain_id: 'chain-wait', device_info: '', listed: false, status: 'offline', ip: '', location: '', last_heartbeat_at: null, session_expires_at: null }),
  device({})
]

const seatLogs: SeatLogRow[] = [
  { seat_log_id: 'log-1', outcome: 'pool_full', repeat: 3, occurred_at: '2026-09-05T02:00:00Z', last_at: '2026-09-05T02:01:00Z', chain_id: 'chain-1', device_info: 'Front desk', end_user_id: 'eu-account-0001', credential_mode: 'account', credential_name: 'lab_shared' },
  { seat_log_id: 'log-2', outcome: 'granted', repeat: 1, occurred_at: '2026-09-04T02:00:00Z', last_at: '2026-09-04T02:00:00Z', chain_id: null, device_info: '', end_user_id: '', credential_mode: '', credential_name: '' }
]

const members: EnterpriseMember[] = [
  { end_user_id: 'eu-zhang-0001', source: 'idp', name: '张三', status: 'active', joined_at: '2026-09-05T02:00:00Z', online: 1, last_seen_at: new Date(Date.now() - 180_000).toISOString() },
  { end_user_id: 'eu-lisi-00002', source: 'account', name: 'lisi', status: 'active', joined_at: '2026-09-06T02:00:00Z', online: 0, last_seen_at: null },
  { end_user_id: 'eu-wang-00003', source: 'idp', name: '王五', status: 'stopped', joined_at: '2026-09-07T02:00:00Z', online: 0, last_seen_at: null },
]

const provider: EnterpriseProvider = {
  provider_id: 'opAbCdEfGhJkMnPq', kind: 'oidc', issuer_url: 'https://sso.acme.test/realms/main', client_id: 'hexlm',
  authorization_endpoint: 'https://sso.acme.test/realms/main/protocol/openid-connect/auth',
  callback_url: 'https://hexlm.test/api/oauth/callback/opAbCdEfGhJkMnPq', updated_at: '2026-10-07T02:00:00Z',
}

function mockResponses(options: { items?: Enterprise[]; enabled?: boolean; provider?: EnterpriseProvider | null } = {}) {
  const items = options.items ?? [lab, bar]
  mockedApiGet.mockImplementation(async (url: string) => {
    if (url === '/license/enterprises') return { data: { enterprise_enabled: options.enabled ?? true, items: items.map(item => ({ ...item })) } }
    const found = items.find(item => url === `/license/enterprises/${item.organization_id}`)
    if (found) return { data: { ...found } }
    if (url.endsWith('/credentials')) return { data: { items: credentials.map(item => ({ ...item })) } }
    if (url.endsWith('/export')) return { data: { credential: { user_name: 'lab_shared' } } }
    if (url.endsWith('/devices')) return { data: { summary: { ...lab }, items: devices.map(item => ({ ...item })) } }
    if (url.endsWith('/seat-logs')) return { data: { total: seatLogs.length, items: seatLogs.map(item => ({ ...item })) } }
    if (url.endsWith('/members')) return { data: { items: members.map(item => ({ ...item })) } }
    if (url.endsWith('/provider')) return { data: { provider: options.provider === undefined ? { ...provider } : options.provider } }
    if (url.endsWith('/admins')) return { data: { items: [{ id: 'admin-1', username: 'lab_admin', status: 'enabled', created_at: '2026-09-02T00:00:00Z', last_login_at: null }] } }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiPut.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(EnterpriseList, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').filter(item => item.text().trim() === text).pop()
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

async function openTab(wrapper: ReturnType<typeof mount>, tab: string) {
  route.query = { ...route.query, tab }
  await flushPromises()
  expect(wrapper.find(`[data-testid="enterprise-detail-tab-${tab}"]`).exists()).toBe(true)
}

describe('EnterpriseList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    wideScreen.value = true
    route.query = {}
    routerMocks.options.history.state = {}
    routerMocks.push.mockImplementation((to: string | { query: Record<string, string> }) => { if (typeof to !== 'string') route.query = to.query })
    routerMocks.replace.mockImplementation(({ query }: { query: Record<string, string> }) => { route.query = query })
    routerMocks.resolve.mockImplementation(({ query }: { query: Record<string, string> }) => ({ fullPath: `/license/enterprises?${new URLSearchParams(query)}` }))
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    useUserStore().setLogin('admin-token', { username: 'admin', role: 'admin' })
    useAppStore().setCurrentApp('app-1')
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
  })

  it('opens the first organization next to the list on desktops', async () => {
    const wrapper = await mountPage()

    const items = wrapper.findAll('[data-testid="enterprise-sidebar-item"]')
    expect(items).toHaveLength(2)
    expect(items[0]!.text()).toContain('在用 2/5')
    expect(items[1]!.text()).toContain('不到期')
    expect(items[1]!.get('[data-testid="enterprise-sidebar-state"]').text()).toBe('已停用')
    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { org: 'org-lab' } })
    expect(routerMocks.push).not.toHaveBeenCalled()
    expect(items[0]!.attributes('aria-current')).toBe('true')
    expect(wrapper.get('[data-testid="enterprise-detail-name"]').text()).toBe('星辰工作室')
    expect(wrapper.get('[data-testid="enterprise-detail-summary"]').text()).toContain('席位 在用 2 / 5 · 名单 4 台 · 已登记 6 / 25 台')
    expect(document.querySelector('[data-testid="enterprise-footer-count"]')?.textContent).toContain('2')

    // Another organization replaces the address and keeps the tab.
    route.query = { org: 'org-lab', tab: 'devices' }
    await flushPromises()
    await wrapper.findAll('[data-testid="enterprise-sidebar-item"]')[1]!.trigger('click')
    expect(routerMocks.replace).toHaveBeenLastCalledWith({ query: { org: 'org-bar', tab: 'devices' } })
  })

  it('gives a per-user organization members and its identity source instead of credentials and machines', async () => {
    const office = enterprise({ organization_id: 'org-office', name: '星河设计', member_mode: 'per_user', listed: 2, seats_in_use: 1 })
    mockResponses({ items: [office] })
    route.query = { org: 'org-office', tab: 'devices' }
    const wrapper = await mountPage()

    expect(wrapper.findAll('[data-testid^="enterprise-detail-tab-"]').map(tab => tab.text())).toEqual(['成员名单', '身份来源', '席位记录', '管理账号'])
    expect(wrapper.get('[data-testid="enterprise-detail-summary"]').text()).toContain('席位 在用 1 / 5 · 成员 2 人')
    // A shared tab in the address falls back to the members.
    const rows = wrapper.findAll('[data-testid="enterprise-member"]')
    expect(rows).toHaveLength(3)
    expect(rows[0]!.text()).toContain('张三')
    expect(rows[0]!.text()).toContain('企业 IdP')
    expect(rows[0]!.get('[data-testid="enterprise-member-meta"] .sm\\:inline').text()).toMatch(/^加入于 .+ · 在线 1 台 · 最近 /)
    expect(rows[0]!.get('[data-testid="enterprise-member-meta"] .sm\\:hidden').text()).toMatch(/^在线 1 台 · 最近 /)
    expect(rows[1]!.find('[data-testid="enterprise-member-reset"]').exists()).toBe(true)
    expect(rows[0]!.find('[data-testid="enterprise-member-reset"]').exists()).toBe(false)
    expect(rows[2]!.get('[data-testid="enterprise-member-status"]').text()).toBe('已停用')

    await rows[0]!.get('[data-testid="enterprise-member-stop"]').trigger('click')
    await flushPromises()
    const confirm = buttonByText(wrapper, '停用')
    await confirm.trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/enterprises/org-office/members/eu-zhang-0001/stop')
    await wrapper.findAll('[data-testid="enterprise-member"]')[2]!.get('[data-testid="enterprise-member-resume"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/enterprises/org-office/members/eu-wang-00003/resume')

    await openTab(wrapper, 'provider')
    expect(wrapper.get('[data-testid="enterprise-provider-issuer-value"]').text()).toBe(provider.issuer_url)
    expect(wrapper.get('[data-testid="enterprise-provider-copy-callback"]').text()).toContain(provider.callback_url)
    expect(wrapper.get('[data-testid="enterprise-provider-copy-provider-id"]').text()).toContain(provider.provider_id)
    expect(wrapper.get('[data-testid="enterprise-provider-copy-authorize"]').text()).toContain(provider.authorization_endpoint)
  })

  it('asks the owner for the identity source and keeps the reason a save was refused', async () => {
    const office = enterprise({ organization_id: 'org-office', name: '星河设计', member_mode: 'per_user' })
    mockResponses({ items: [office], provider: null })
    route.query = { org: 'org-office', tab: 'provider' }
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="enterprise-provider-save"]').trigger('click')
    expect(wrapper.get('[data-testid="enterprise-provider-error"]').text()).toContain('都要填')
    mockedApiPut.mockRejectedValueOnce({ response: { status: 400, data: { error: '读不到这个 Issuer 的 OIDC 配置' } } })
    await wrapper.get('[data-testid="enterprise-provider-issuer"]').setValue('https://sso.acme.test/realms/main')
    await wrapper.get('[data-testid="enterprise-provider-client"]').setValue('hexlm')
    await wrapper.get('[data-testid="enterprise-provider-secret"]').setValue('s3cret')
    await wrapper.get('[data-testid="enterprise-provider-save"]').trigger('click')
    await flushPromises()
    expect(mockedApiPut).toHaveBeenCalledWith('/license/enterprises/org-office/provider', { issuer_url: 'https://sso.acme.test/realms/main', client_id: 'hexlm', client_secret: 's3cret' })
    expect(wrapper.get('[data-testid="enterprise-provider-error"]').text()).toContain('读不到这个 Issuer')

    mockedApiPut.mockResolvedValueOnce({ data: { provider: { ...provider } } })
    await wrapper.get('[data-testid="enterprise-provider-save"]').trigger('click')
    await flushPromises()
    expect(toast.success).toHaveBeenCalledWith('已保存身份来源')
    expect(wrapper.find('[data-testid="enterprise-provider-view"]').exists()).toBe(true)
  })

  it('shows the list first on phones and steps back to it', async () => {
    wideScreen.value = false
    const wrapper = await mountPage()

    expect(routerMocks.replace).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="enterprise-detail"]').exists()).toBe(false)
    await wrapper.findAll('[data-testid="enterprise-sidebar-item"]')[0]!.trigger('click')
    await flushPromises()
    expect(routerMocks.push).toHaveBeenCalledWith({ query: { org: 'org-lab' } })
    expect(wrapper.find('[data-testid="enterprise-sidebar-pane"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="enterprise-detail-name"]').text()).toBe('星辰工作室')

    routerMocks.options.history.state = { back: '/license/enterprises?' }
    await wrapper.get('[data-testid="enterprise-detail-back"]').trigger('click')
    expect(routerMocks.back).toHaveBeenCalled()
  })

  it('points a line without enterprise authorization at its settings', async () => {
    mockResponses({ items: [], enabled: false })
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="enterprise-line-closed"]').text()).toContain('这条线还没开企业授权')
    await wrapper.get('[data-testid="enterprise-open-line-config"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/apps/info')
    expect(document.querySelector('[data-testid="enterprise-create-button"]')?.hasAttribute('disabled')).toBe(true)
  })

  it('says when there are no organizations or no matches', async () => {
    mockResponses({ items: [] })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="enterprise-empty"]').text()).toContain('还没有企业')

    await wrapper.get('[data-testid="enterprise-search-input"]').setValue('不存在')
    await flushPromises()
    expect(wrapper.get('[data-testid="enterprise-empty-filtered"]').text()).toContain('没有匹配的企业')
    const lastCall = mockedApiGet.mock.calls.filter(([url]) => url === '/license/enterprises').pop()
    expect(lastCall?.[1]).toEqual({ params: { app_id: 'app-1', keyword: '不存在' } })
  })

  it('opens an organization from the form and selects it', async () => {
    const wrapper = await mountPage()
    mockedApiPost.mockResolvedValueOnce({ data: { organization_id: 'org-new' } })

    ;(document.querySelector('[data-testid="enterprise-create-button"]') as HTMLButtonElement).click()
    await flushPromises()
    // A new organization is named only; its seats come with its first renewal.
    expect(wrapper.find('[data-testid="enterprise-form-seats"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="enterprise-form-expires"]').exists()).toBe(false)
    await wrapper.get('[data-testid="enterprise-form-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('先填企业名称')
    expect(mockedApiPost).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="enterprise-form-name"]').setValue(' 新企业 ')
    // The member mode is chosen here once; shared is the default.
    expect((wrapper.get('[data-testid="enterprise-form-mode-shared"] input').element as HTMLInputElement).checked).toBe(true)
    await wrapper.get('[data-testid="enterprise-form-mode-per_user"] input').setValue(true)
    await wrapper.get('[data-testid="enterprise-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/enterprises', { app_id: 'app-1', name: '新企业', member_mode: 'per_user' })
    expect(routerMocks.replace).toHaveBeenLastCalledWith({ query: { org: 'org-new' } })
  })

  it('says a bare organization is not opened yet and only lowers seats on edit', async () => {
    const bare = enterprise({ organization_id: 'org-bare', name: '新开的网吧', seat_cap: 0, expires_at: null, seats_in_use: 0 })
    mockResponses({ items: [lab, bare] })
    const wrapper = await mountPage()

    expect(wrapper.findAll('[data-testid="enterprise-sidebar-meta"]')[1]!.text()).toBe('未开通')
    await wrapper.get('[data-testid="enterprise-edit"]').trigger('click')
    expect(wrapper.find('[data-testid="enterprise-form-expires"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="enterprise-form-hint"]').text()).toContain('加席位开加购单')
    await wrapper.get('[data-testid="enterprise-form-seats"]').setValue('6')
    await wrapper.get('[data-testid="enterprise-form-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('这里只能调低席位，最多 5；加席位开加购单')
    expect(mockedApiPut).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="enterprise-form-seats"]').setValue('3')
    await wrapper.get('[data-testid="enterprise-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedApiPut).toHaveBeenCalledWith('/license/enterprises/org-lab', { name: '星辰工作室', seat_cap: 3 })
  })

  it('opens a seat order for the organization from its header, and none for a disabled one', async () => {
    useAppStore().apps = [{ app_id: 'app-1', name: '绘图工坊', status: 'active' }]
    const getResponses = mockedApiGet.getMockImplementation()!
    mockedApiGet.mockImplementation(async (url: string, config?: unknown) => {
      if (url === '/market/orders/items') return { data: { items: [{ item_type: 'SeatPack', item_code: 'Seat:30', amount_minor: 1000, features: [] }] } }
      return getResponses(url, config as never)
    })
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="enterprise-renew"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="order-create-dialog"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="order-create-buyer-org"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-testid="order-create-seat-action-renew"]').attributes('aria-checked')).toBe('true')
    expect((wrapper.get('[data-testid="order-create-seats"]').element as HTMLInputElement).value).toBe('5')
    expect(mockedApiGet).toHaveBeenCalledWith('/license/enterprises', { params: { app_id: 'app-1' } })
    await wrapper.get('[data-testid="order-create-dialog"]').findAll('button').filter(button => button.text() === '取消')[0]!.trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="enterprise-add-seats"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="order-create-seat-action-add"]').attributes('aria-checked')).toBe('true')

    route.query = { org: 'org-bar' }
    await flushPromises()
    expect(wrapper.find('[data-testid="enterprise-renew"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="enterprise-add-seats"]').exists()).toBe(false)
  })

  it('edits, disables and deletes only after the name is typed back', async () => {
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="enterprise-edit"]').trigger('click')
    expect((wrapper.get('[data-testid="enterprise-form-name"]').element as HTMLInputElement).value).toBe('星辰工作室')
    expect(wrapper.get('[data-testid="enterprise-form-hint"]').text()).toContain('调低席位不踢人')
    await wrapper.get('[data-testid="enterprise-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedApiPut).toHaveBeenCalledWith('/license/enterprises/org-lab', { name: '星辰工作室', seat_cap: 5 })

    await wrapper.get('[data-testid="enterprise-disable"]').trigger('click')
    expect(wrapper.get('[data-testid="enterprise-disable-panel"]').text()).toContain('在线的 2 台机器当场断开')
    await buttonByText(wrapper, '停用').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/enterprises/org-lab/disable')

    route.query = { org: 'org-bar' }
    await flushPromises()
    expect(wrapper.find('[data-testid="enterprise-disable"]').exists()).toBe(false)
    await wrapper.get('[data-testid="enterprise-delete"]').trigger('click')
    const confirm = buttonByText(wrapper, '删除')
    expect(confirm.attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="enterprise-delete-confirm"]').setValue('蓝海网吧')
    mockedApiDelete.mockRejectedValueOnce({ response: { status: 409, data: { error: '还有未到期的处置，先解除或等到期后再注销' } } })
    await buttonByText(wrapper, '删除').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="enterprise-delete-refused"]').text()).toContain('未到期的处置')

    await buttonByText(wrapper, '删除').trigger('click')
    await flushPromises()
    expect(mockedApiDelete).toHaveBeenLastCalledWith('/license/enterprises/org-bar', { data: { confirm: '蓝海网吧' } })
    expect(toast.success).toHaveBeenCalledWith('已删除')
  })

  it('makes shared credentials and shows their secrets once', async () => {
    const wrapper = await mountPage()

    const rows = wrapper.findAll('[data-testid="enterprise-credential"]')
    expect(rows).toHaveLength(2)
    expect(rows[1]!.get('[data-testid="enterprise-credential-name"]').text()).toBe('共用卡号 · eu-card-')
    expect(rows[0]!.get('[data-testid="enterprise-credential-meta"]').text()).toContain('已登记 3 台 · 在线 2 台')
    expect(rows[1]!.find('[data-testid="enterprise-credential-reset"]').exists()).toBe(false)

    mockedApiPost.mockResolvedValueOnce({ data: { end_user_id: 'eu-new', user_name: 'lab_two', password: 'Generated9Pass' } })
    await wrapper.get('[data-testid="enterprise-credential-new-account"]').trigger('click')
    await wrapper.get('[data-testid="enterprise-account-name"]').setValue('lab_two')
    await wrapper.get('[data-testid="enterprise-account-submit"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/enterprises/org-lab/accounts', { user_name: 'lab_two' })
    expect(wrapper.findAll('[data-testid="enterprise-secret-value"]').map(item => item.text())).toEqual(['lab_two', 'Generated9Pass'])
    await wrapper.get('[data-testid="enterprise-secret-close"]').trigger('click')

    mockedApiPost.mockResolvedValueOnce({ data: { end_user_id: 'eu-card', card_code: 'ABCD-EFGH' } })
    await wrapper.get('[data-testid="enterprise-credential-new-card"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="enterprise-secret-value"]').text()).toBe('ABCD-EFGH')
    await wrapper.get('[data-testid="enterprise-secret-close"]').trigger('click')

    // Exporting asks first and saves a JSON file.
    URL.createObjectURL = vi.fn(() => 'blob:export')
    URL.revokeObjectURL = vi.fn()
    await rows[0]!.get('[data-testid="enterprise-credential-export"]').trigger('click')
    expect(wrapper.get('[data-testid="enterprise-credential-export-panel"]').text()).toContain('请妥善保管')
    await buttonByText(wrapper, '导出').trigger('click')
    await flushPromises()
    expect(mockedApiGet).toHaveBeenCalledWith('/license/enterprises/org-lab/credentials/eu-account-0001/export')
    expect(toast.success).toHaveBeenCalledWith('已导出')

    // Erasing a card asks for the first eight characters of its identity.
    await rows[1]!.get('[data-testid="enterprise-credential-erase"]').trigger('click')
    expect(buttonByText(wrapper, '注销').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="enterprise-credential-erase-confirm"]').setValue('eu-card-')
    await buttonByText(wrapper, '注销').trigger('click')
    await flushPromises()
    expect(mockedApiDelete).toHaveBeenCalledWith('/license/enterprises/org-lab/credentials/eu-card-00020002', { data: { confirm: 'eu-card-' } })
  })

  it('lets waiting machines onto the list and takes them off', async () => {
    const wrapper = await mountPage()
    await openTab(wrapper, 'devices')

    const rows = wrapper.findAll('[data-testid="enterprise-device"]')
    expect(rows[0]!.get('[data-testid="enterprise-device-name"]').text()).toBe('未上报设备')
    expect(rows[0]!.get('[data-testid="enterprise-device-status"]').text()).toBe('未上名单')
    expect(rows[1]!.get('[data-testid="enterprise-device-meta"]').text()).toContain('lab_shared · 登记于')
    expect(rows[1]!.get('[data-testid="enterprise-device-meta"]').text()).toContain('203.0.113.7 · 上海')

    await rows[0]!.get('[data-testid="enterprise-device-grant"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/enterprises/org-lab/devices/chain-wait/grant')
    expect(toast.success).toHaveBeenCalledWith('已加入名单')

    await rows[1]!.get('[data-testid="enterprise-device-ungrant"]').trigger('click')
    await buttonByText(wrapper, '移出').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/enterprises/org-lab/devices/chain-1/ungrant')

    await rows[1]!.get('[data-testid="enterprise-device-drop"]').trigger('click')
    await buttonByText(wrapper, '删除').trigger('click')
    await flushPromises()
    expect(mockedApiDelete).toHaveBeenCalledWith('/license/enterprises/org-lab/devices/chain-1')
  })

  it('shows merged refusals in the seat trail', async () => {
    const wrapper = await mountPage()
    await openTab(wrapper, 'seats')

    const rows = wrapper.findAll('[data-testid="enterprise-seat-log"]')
    expect(rows[0]!.get('[data-testid="enterprise-seat-log-machine"]').text()).toBe('Front desk · lab_shared')
    expect(rows[0]!.get('[data-testid="enterprise-seat-log-meta"]').text()).toMatch(/×3 · 最后 /)
    expect(rows[0]!.get('[data-testid="enterprise-seat-log-outcome"]').text()).toBe('席位已满')
    expect(rows[1]!.get('[data-testid="enterprise-seat-log-machine"]').text()).toBe('已删除的设备')
  })

  it('creates and stops enterprise admin accounts', async () => {
    const wrapper = await mountPage()
    await openTab(wrapper, 'admins')

    expect(wrapper.get('[data-testid="enterprise-admin-meta"]').text()).toContain('从未登录')
    mockedApiPost.mockResolvedValueOnce({ data: { admin: { id: 'admin-2', username: 'lab_boss' }, password: 'Generated9Pass' } })
    await wrapper.get('[data-testid="enterprise-admin-new"]').trigger('click')
    await wrapper.get('[data-testid="enterprise-admin-username"]').setValue('lab boss')
    await wrapper.get('[data-testid="enterprise-admin-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('用户名 2 到 32 个字符，不能有空格')
    await wrapper.get('[data-testid="enterprise-admin-username"]').setValue('lab_boss')
    await wrapper.get('[data-testid="enterprise-admin-submit"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/enterprises/org-lab/admins', { username: 'lab_boss' })
    expect(wrapper.findAll('[data-testid="enterprise-secret-value"]').map(item => item.text())).toEqual(['lab_boss', 'Generated9Pass'])
    await wrapper.get('[data-testid="enterprise-secret-close"]').trigger('click')

    await wrapper.get('[data-testid="enterprise-admin-disable"]').trigger('click')
    await buttonByText(wrapper, '停用').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/enterprises/org-lab/admins/admin-1/disable')
  })
})
