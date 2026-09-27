import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import EndUserDetail from './EndUserDetail.vue'
import api from '@/lib/axios'
import type { EndUserProfile } from '@/types/endUser'

const routerMocks = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn()
}))

const route = reactive<{ params: Record<string, string>; query: Record<string, string> }>({
  params: { id: 'eu-1' },
  query: {}
})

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
    useClipboard: () => ({ copy: vi.fn() })
  }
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

vi.mock('@/components/ui/tabs', () => ({
  Tabs: {
    name: 'Tabs',
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<div :data-active="modelValue"><slot /></div>'
  },
  TabsContent: { props: ['value'], template: '<section :data-tab="value"><slot /></section>' },
  TabsList: { template: '<div v-bind="$attrs"><slot /></div>' },
  TabsTrigger: { props: ['value'], template: '<button type="button" v-bind="$attrs"><slot /></button>' }
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<button type="button"><slot /></button>' },
  DropdownMenuSeparator: { template: '<hr />' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiDelete = vi.mocked(api.delete)

const profile: EndUserProfile = {
  id: 'eu-1',
  app_id: 'app-1',
  mode: 'account',
  user_name: 'alpha',
  email_masked: 'a***@example.com',
  phone_masked: '138****0000',
  dog_id: null,
  level: 2,
  created_at: '2026-09-01T00:00:00Z',
  last_seen_at: '2026-09-20T03:04:00Z',
  state: 'active',
  held: false,
  entitlement: {
    expires_at: '2026-12-31T00:00:00Z',
    active_tier: 'Mont',
    permanent: false,
    coin_balance: 30,
    freeze_until: null,
    trial_grant: true,
    active_edition_id: null
  },
  organization_id: null,
  has_password: true,
  contact_verified_at: null,
  level_points: 120,
  promo_opt_out: false,
  hold: null
}

const responses: Record<string, unknown> = {
  '/license/users/eu-1': profile,
  '/license/users/eu-1/redemptions': {
    items: [{ id: 'rc-1', kind: 'trial', redeemed_at: '2026-09-10T00:00:00Z', order_no: 'ORD-1', product_name: '月卡', source: 'trial_issue' }]
  },
  '/license/users/eu-1/enforcements': {
    items: [{ record_id: 'er-1', action: 'hold', triggered_by_tag: 'manual_hold', occurred_at: '2026-09-11T00:00:00Z', expires_at: null, status: 'released', released_at: '2026-09-12T00:00:00Z' }]
  },
  '/license/users/eu-1/sessions': {
    items: [
      { id: 's-1', device_id: 'dev-1', device_info: 'Windows PC', ip: '1.2.3.4', location: '上海', carrier: '', status: 'online', last_heartbeat_at: '2026-09-27T00:00:00Z', created_at: '2026-09-27T00:00:00Z' },
      { id: 's-2', device_id: 'dev-2', device_info: 'Old Laptop', ip: '5.6.7.8', location: '北京', carrier: '', status: 'offline', last_heartbeat_at: '2026-09-20T00:00:00Z', created_at: '2026-09-20T00:00:00Z' }
    ]
  }
}

function mockResponses() {
  mockedApiGet.mockImplementation(async (url: string) => {
    if (!(url in responses)) throw new Error(`Unexpected GET ${url}`)
    return { data: JSON.parse(JSON.stringify(responses[url])) }
  })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountDetail() {
  const wrapper = mount(EndUserDetail, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function getCalls() {
  return mockedApiGet.mock.calls.map(([url]) => url)
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').filter(item => item.text().trim() === text).pop()
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

describe('EndUserDetail', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
    vi.clearAllMocks()
    route.params = { id: 'eu-1' }
    route.query = {}
    routerMocks.replace.mockImplementation((target: { query?: Record<string, string> } | string) => {
      if (typeof target !== 'string') route.query = { ...(target.query || {}) }
    })
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads the profile and shows masked contacts with four-character tabs', async () => {
    const wrapper = await mountDetail()

    expect(getCalls()).toEqual(['/license/users/eu-1'])
    expect(wrapper.get('[data-testid="end-user-detail-name"]').text()).toBe('alpha')
    const profileTab = wrapper.get('[data-tab="profile"]').text()
    expect(profileTab).toContain('a***@example.com')
    expect(profileTab).toContain('138****0000')
    expect(profileTab).toContain('已设置')
    expect(profileTab).toContain('2（积分 120）')
    const rightsTab = wrapper.get('[data-tab="rights"]').text()
    expect(rightsTab).toContain('月卡')
    expect(rightsTab).toContain('试用')

    const labels = wrapper.findAll('[data-testid^="end-user-detail-tab-"]').map(item => item.text().trim())
    expect(labels).toEqual(['基本信息', '权益明细', '兑换记录', '处置记录', '在线会话'])
    expect(labels.every(label => label.length === 4)).toBe(true)
  })

  it('keeps the tab in the query and loads each list once', async () => {
    const wrapper = await mountDetail()
    const tabs = wrapper.findComponent({ name: 'Tabs' })

    tabs.vm.$emit('update:modelValue', 'redemptions')
    await flushPromises()

    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { tab: 'redemptions' } })
    expect(getCalls()).toContain('/license/users/eu-1/redemptions')
    const redemption = wrapper.get('[data-testid="end-user-redemption"]').text()
    expect(redemption).toContain('发放试用卡')
    expect(redemption).toContain('ORD-1')
    expect(redemption).toContain('试用卡')

    tabs.vm.$emit('update:modelValue', 'enforcements')
    await flushPromises()
    expect(wrapper.get('[data-testid="end-user-enforcement"]').text()).toContain('人工冻结')
    expect(wrapper.get('[data-testid="end-user-enforcement"]').text()).toContain('已解除')

    tabs.vm.$emit('update:modelValue', 'redemptions')
    await flushPromises()
    expect(getCalls().filter(url => url.endsWith('/redemptions'))).toHaveLength(1)
  })

  it('opens on the tab named in the query and kicks an online session', async () => {
    route.query = { tab: 'sessions' }
    const wrapper = await mountDetail()

    expect(getCalls()).toEqual(['/license/users/eu-1', '/license/users/eu-1/sessions'])
    const sessions = wrapper.findAll('[data-testid="end-user-session"]')
    expect(sessions).toHaveLength(2)
    const [online, offline] = sessions
    if (!online || !offline) throw new Error('Sessions not rendered')
    expect(online.text()).toContain('在线')
    expect(offline.find('[data-testid="end-user-session-kick"]').exists()).toBe(false)

    await online.get('[data-testid="end-user-session-kick"]').trigger('click')
    expect(wrapper.get('[data-testid="end-user-kick-dialog"]').text()).toContain('Windows PC')
    await buttonByText(wrapper, '踢下线').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/sessions/s-1/kick')
    expect(toast.success).toHaveBeenCalledWith('已踢下线')
    expect(getCalls().filter(url => url.endsWith('/sessions'))).toHaveLength(2)
  })

  it('shows the not-found state for another owner or an erased user', async () => {
    mockedApiGet.mockRejectedValueOnce({ response: { status: 404, data: { error: 'not found' } } })
    const wrapper = await mountDetail()

    expect(wrapper.text()).toContain('用户不存在或已注销')
    expect(wrapper.find('[data-testid="end-user-detail-header"]').exists()).toBe(false)
    await buttonByText(wrapper, '返回用户档案').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/license/users')
  })

  it('reloads the profile after a hold and leaves the page after an erase', async () => {
    const wrapper = await mountDetail()

    expect(wrapper.find('[data-testid="end-user-action-detail"]').exists()).toBe(false)
    await wrapper.get('[data-testid="end-user-action-hold"]').trigger('click')
    await buttonByText(wrapper, '冻结').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-1/hold')
    expect(getCalls().filter(url => url === '/license/users/eu-1')).toHaveLength(2)

    await wrapper.get('[data-testid="end-user-action-erase"]').trigger('click')
    await wrapper.get('[data-testid="end-user-erase-confirm"]').setValue('eu-1')
    await buttonByText(wrapper, '注销').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/license/users/eu-1', { data: { confirm: 'eu-1' } })
    expect(routerMocks.replace).toHaveBeenCalledWith('/license/users')
  })
})
