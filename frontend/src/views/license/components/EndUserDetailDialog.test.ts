import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import EndUserDetailDialog from './EndUserDetailDialog.vue'
import { agentEndUserPortal, type EndUserPortal } from './endUserPortal'
import api from '@/lib/axios'
import type { EndUserProfile } from '@/types/endUser'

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

const clipboard = vi.hoisted(() => ({ copy: vi.fn() }))

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return {
    ...actual,
    useClipboard: () => clipboard
  }
})

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<div><slot /></div>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span />' }
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    name: 'Dialog',
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open"><slot /></div>'
  },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { name: 'DialogContent', template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<h2><slot /></h2>' },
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
  dog_serial: null,
  dog_id: null,
  dog_key_ver: null,
  level: 2,
  created_at: '2026-09-01T00:00:00Z',
  last_seen_at: '2026-09-20T03:04:00Z',
  state: 'active',
  held: false, oauth_bindings: [], account_login_open: true,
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
  hold: null,
  active_edition_name: '专业版'
}

const responses: Record<string, unknown> = {
  '/license/users/eu-1': profile,
  '/license/users/eu-2': { ...profile, id: 'eu-2', user_name: 'bravo' },
  '/license/users/eu-3': {
    ...profile, id: 'eu-3', user_name: 'charlie',
    renew_window: { agent_id: 'ag-1', agent_name: '星河数码', agent_active: true, since: '2026-10-04T12:00:00Z', until: '2027-01-02T12:00:00Z' }
  },
  '/license/users/eu-1/redemptions': {
    items: [{
      id: 'rc-1', purchase_id: 'order-1', kind: 'trial', redeemed_at: '2026-09-10T00:00:00Z', order_no: 'A7K2M9QX', item_type: 'TIME', item_code: 'Days', source: 'trial_issue',
      grant: { kind: 'time', tier: 'Days', minutes: 1440, permanent: false, coins: 0 }
    }, {
      id: 'rc-2', purchase_id: 'order-2', kind: 'paid', redeemed_at: '2026-09-12T00:00:00Z', order_no: 'B3N8P4RT', item_type: 'FeatCode', item_code: 'King:1000', source: 'direct',
      grant: null
    }]
  },
  '/license/users/eu-1/level': {
    enabled: true, level: 2, points: 400, next_gap: 660, held_until: '2026-10-20T12:00:00Z',
    trials: [{ edition_name: '专业版', ends_at: '2026-10-05T12:00:00Z' }, { edition_name: '', ends_at: '2026-09-01T12:00:00Z' }],
    ledger: [
      { day: '2026-09-28T12:00:00Z', earned: 12, deducted: 0, balance: 400, level: 2 },
      { day: '2026-09-27T12:00:00Z', earned: 0, deducted: 3, balance: 388, level: 2 },
    ]
  },
  '/license/users/eu-1/enforcements': {
    items: [{ record_id: 'er-1', action: 'hold', triggered_by_tag: 'manual_hold', occurred_at: '2026-09-11T00:00:00Z', expires_at: null, status: 'released', released_at: '2026-09-12T00:00:00Z' }],
    score: { score: 75, tag: 'quota_abuse', signals: [{ signal_id: 'sig-1', type: 'concurrent_device', occurred_at: '2026-09-26T00:00:00Z', deducted: 10 }, { signal_id: 'sig-2', type: 'payment_risk', occurred_at: '2026-09-25T00:00:00Z', deducted: 15 }] }
  },
  '/license/users/eu-1/devices': {
    items: [
      {
        chain_id: 'c-1', device_id: 'dev-1', device_info: 'Windows PC', bound_at: '2026-09-01T12:00:00Z', expires_at: '2027-01-05T12:00:00Z', status: 'online',
        ip: '1.2.3.4', location: '上海', carrier: '', last_heartbeat_at: '2026-09-27T00:00:00Z', session_expires_at: '2026-09-27T00:06:00Z'
      },
      {
        chain_id: 'c-2', device_id: 'dev-2', device_info: 'Old Laptop', bound_at: '2026-09-10T12:00:00Z', expires_at: '2026-12-09T12:00:00Z', status: 'lost',
        ip: '5.6.7.8', location: '', carrier: '', last_heartbeat_at: '2026-09-20T00:00:00Z', session_expires_at: '2026-09-20T00:06:00Z'
      },
      {
        chain_id: 'c-3', device_id: 'dev-3', device_info: '', bound_at: '2026-09-20T12:00:00Z', expires_at: '2026-12-19T12:00:00Z', status: 'offline',
        ip: '', location: '', carrier: '', last_heartbeat_at: null, session_expires_at: null
      }
    ],
    summary: { bound: 3, quota: 3, free_used: 1, free_quota: 2, next_free_at: '2026-10-08T12:00:00Z' }
  }
}

// Pins today inside 2026, so dates of this year show without their year.
function pinToday() {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(new Date('2026-09-30T12:00:00Z'))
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

async function mountDialog(props: { userId?: string; tab?: string; portal?: EndUserPortal } = {}) {
  const wrapper = mount(EndUserDetailDialog, { props: { userId: 'eu-1', ...props }, attachTo: document.body })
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

describe('EndUserDetailDialog', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
    vi.useRealTimers()
  })

  it('stays closed and reads nothing without an identity', async () => {
    const wrapper = await mountDialog({ userId: '' })

    expect(wrapper.find('[data-testid="end-user-detail-dialog"]').exists()).toBe(false)
    expect(mockedApiGet).not.toHaveBeenCalled()
  })

  it('loads the profile and shows masked contacts with four-character tabs', async () => {
    const wrapper = await mountDialog()

    expect(getCalls()).toEqual(['/license/users/eu-1'])
    const dialog = wrapper.getComponent({ name: 'DialogContent' })
    expect(dialog.attributes('show-close')).toBe('false')
    expect(wrapper.get('[data-testid="end-user-detail-name"]').text()).toBe('alpha')
    const headerText = wrapper.get('[data-testid="end-user-detail-header"]').text()
    expect(wrapper.get('[data-testid="end-user-detail-header-level"]').text()).toBe('V2')
    expect(wrapper.get('[data-testid="end-user-detail-header-phone"]').text()).toBe('138****0000')
    expect(headerText.indexOf('V2')).toBeLessThan(headerText.indexOf('138****0000'))
    const profileTab = wrapper.get('[data-tab="profile"]').text()
    expect(profileTab).toContain('a***@example.com')
    expect(profileTab).toContain('已设置')
    const rightsTab = wrapper.get('[data-tab="rights"]').text()
    expect(rightsTab).toContain('月卡')
    expect(rightsTab).toContain('试用')

    const labels = wrapper.findAll('[data-testid^="end-user-detail-tab-"]').map(item => item.text().trim())
    expect(labels).toEqual(['基本信息', '权益明细', '兑换记录', '处置记录', '绑定设备'])
    expect(labels.every(label => label.length === 4)).toBe(true)
  })

  it('names the agent and end of the renewal window, and says none when there is none', async () => {
    const wrapper = await mountDialog()
    expect(wrapper.get('[data-testid="end-user-detail-renew-window"]').text()).toBe('无')

    await wrapper.setProps({ userId: 'eu-3' })
    await flushPromises()
    expect(wrapper.get('[data-testid="end-user-detail-renew-window"]').text()).toBe('游商 星河数码，到 2027-01-02')
  })

  it('names who invited the identity and counts whom it invited, saying none when there is none', async () => {
    const wrapper = await mountDialog()
    expect(wrapper.get('[data-testid="end-user-detail-invited-by"]').text()).toBe('无')
    expect(wrapper.get('[data-testid="end-user-detail-invites"]').text()).toBe('无')

    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/users/eu-1') {
        return { data: { ...profile, invites: { invited_by: { ...profile, id: 'eu-9', user_name: 'zed' }, invited: 3, rewarded: 2 } } }
      }
      return { data: JSON.parse(JSON.stringify(responses[url])) }
    })
    mounted.splice(0).forEach(item => item.unmount())
    const invited = await mountDialog()
    expect(invited.get('[data-testid="end-user-detail-invited-by"]').text()).toBe('zed')
    expect(invited.get('[data-testid="end-user-detail-invites"]').text()).toBe('3 人 · 发了 2 份')
  })

  it('shows the dog under its serial, copies the whole key and swaps it from the menu', async () => {
    const dogKey = `46df47${'0'.repeat(54)}9fdd`
    const hardkey = { ...profile, mode: 'hardkey' as const, user_name: null, email_masked: '', phone_masked: '', dog_serial: 'HK-0001', dog_id: dogKey, dog_key_ver: 'sm2' as const }
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/users/eu-1') return { data: hardkey }
      throw new Error(`Unexpected GET ${url}`)
    })
    mockedApiPost.mockResolvedValue({ data: { message: '已换绑', serial: 'HK-0002' } })
    const wrapper = await mountDialog()

    expect(wrapper.get('[data-testid="end-user-detail-id"]').text()).toBe('eu-1')
    expect(wrapper.get('[data-tab="profile"]').text()).toContain('账户资料')
    expect(wrapper.get('[data-tab="profile"]').text()).toContain('安全与凭据')
    expect(wrapper.get('[data-tab="profile"]').text()).toContain('活跃与归属')
    expect(wrapper.get('[data-tab="profile"]').text()).toContain('HK-0001')
    expect(wrapper.get('[data-testid="end-user-detail-dog-key"]').text()).toBe('SM2 · 46df47…9fdd')
    await wrapper.get('[data-testid="end-user-detail-dog-key-copy"]').trigger('click')
    expect(clipboard.copy).toHaveBeenCalledWith(dogKey)
    expect(toast.success).toHaveBeenCalledWith('已复制公钥')

    await wrapper.get('[data-testid="end-user-action-swap-dog"]').trigger('click')
    await wrapper.get('[data-testid="end-user-dog-swap-serial"]').setValue('HK-0002')
    await wrapper.get('[data-testid="end-user-dog-swap-public-key"]').setValue('b'.repeat(64))
    await wrapper.get('[data-testid="end-user-dog-swap-submit"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-1/swap-dog', { serial: 'HK-0002', key_ver: 'ed25519', public_key: 'b'.repeat(64) })
    expect(getCalls().filter(url => url === '/license/users/eu-1')).toHaveLength(2)
    expect(wrapper.emitted('changed')).toEqual([['eu-1']])
  })

  it('leaves the key line out for an identity without a dog', async () => {
    const wrapper = await mountDialog()

    expect(wrapper.find('[data-testid="end-user-detail-dog-key"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="end-user-action-swap-dog"]').exists()).toBe(false)
  })

  it('asks the list to change the tab and loads each list once', async () => {
    const wrapper = await mountDialog()
    const tabs = wrapper.findComponent({ name: 'Tabs' })

    tabs.vm.$emit('update:modelValue', 'redemptions')
    expect(wrapper.emitted('update:tab')).toEqual([['redemptions']])
    await wrapper.setProps({ tab: 'redemptions' })
    await flushPromises()

    expect(getCalls()).toContain('/license/users/eu-1/redemptions')
    const redemption = wrapper.get('[data-testid="end-user-redemption"]')
    expect(redemption.get('[data-testid="end-user-redemption-grant"]').text()).toBe('天卡')
    expect(redemption.text()).not.toContain('Days')
    expect(redemption.text()).toContain('发放试用卡')
    expect(redemption.text()).toContain('A7K2M9QX')
    // A batch opened in the back office has no structured grant, so its raw item code stands in.
    const direct = wrapper.findAll('[data-testid="end-user-redemption"]')[1]!
    expect(direct.get('[data-testid="end-user-redemption-grant"]').text()).toBe('King:1000')
    expect(direct.text()).toContain('后台开单 · B3N8P4RT')
    await redemption.trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/license/cards', query: { batch: 'order-1' } })

    await wrapper.setProps({ tab: 'enforcements' })
    await flushPromises()
    expect(wrapper.get('[data-testid="end-user-enforcement"]').text()).toContain('人工冻结')
    expect(wrapper.get('[data-testid="end-user-enforcement"]').text()).toContain('已解除')
    // The trust score sits above the records, with the signals that took it down on hover.
    expect(wrapper.get('[data-testid="end-user-trust-score"]').text().replace(/\s+/g, ' ')).toBe('信誉分 75 · 配额滥用')
    const scoreTip = wrapper.findAllComponents({ name: 'HoverTooltip' }).find(tip => String(tip.props('content')).startsWith('并发设备'))!
    expect(String(scoreTip.props('content')).split('\n')).toEqual([expect.stringMatching(/^并发设备 · .+ · -10$/), expect.stringMatching(/^付款风险 · .+ · -15$/)])

    await wrapper.setProps({ tab: 'redemptions' })
    await flushPromises()
    expect(getCalls().filter(url => url.endsWith('/redemptions'))).toHaveLength(1)
  })

  it('shows when each enforcement ends and releases a running risk record', async () => {
    pinToday()
    const records = [
      { record_id: 'er-a', action: 'restrict_device', triggered_by_tag: 'protocol_anomaly', occurred_at: '2026-09-30T01:00:00Z', expires_at: '2026-10-01T01:00:00Z', status: 'active', released_at: null },
      { record_id: 'er-b', action: 'restrict_device', triggered_by_tag: 'card_revoke', occurred_at: '2026-09-29T01:00:00Z', expires_at: null, status: 'active', released_at: null },
      { record_id: 'er-c', action: 'hold', triggered_by_tag: 'manual_hold', occurred_at: '2026-09-28T01:00:00Z', expires_at: null, status: 'active', released_at: null },
      { record_id: 'er-d', action: 'revoke', triggered_by_tag: 'protocol_anomaly', occurred_at: '2026-09-20T01:00:00Z', expires_at: null, status: 'released', released_at: '2026-09-21T01:00:00Z' },
    ]
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/users/eu-1/enforcements') return { data: { items: JSON.parse(JSON.stringify(records)) } }
      return { data: JSON.parse(JSON.stringify(responses[url])) }
    })
    const wrapper = await mountDialog({ tab: 'enforcements' })

    const rows = wrapper.findAll('[data-testid="end-user-enforcement"]')
    expect(rows).toHaveLength(4)
    expect(rows[0]!.text()).toContain('限制换机')
    expect(rows[0]!.get('[data-testid="end-user-enforcement-meta"]').text()).toMatch(/^协议异常 · 2026-09-30 \d{2}:\d{2} · 到期 2026-10-01 \d{2}:\d{2}$/)
    expect(rows[1]!.get('[data-testid="end-user-enforcement-meta"]').text()).toMatch(/^吊销卡密 · .* · 不到期$/)
    expect(rows[3]!.get('[data-testid="end-user-enforcement-meta-short"]').text()).toBe('协议异常 · 09-20 · 解除 09-21')
    // Only running risk records and card restrictions are released here; a hold is thawed instead.
    expect(rows.map(row => row.find('[data-testid="end-user-enforcement-release"]').exists())).toEqual([true, true, false, false])

    await rows[0]!.get('[data-testid="end-user-enforcement-release"]').trigger('click')
    const dialog = wrapper.get('[data-testid="end-user-enforcement-release-dialog"]')
    expect(dialog.text()).toContain('限制换机 · alpha')
    expect(dialog.text()).toContain('已经收回的设备不会恢复')
    await buttonByText(wrapper, '解除').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-1/enforcements/er-a/release')
    expect(toast.success).toHaveBeenCalledWith('已解除这条处置')
    expect(getCalls().filter(url => url.endsWith('/enforcements'))).toHaveLength(2)
    expect(wrapper.emitted('changed')).toEqual([['eu-1']])
    expect(wrapper.find('[data-testid="end-user-enforcement-release-dialog"]').exists()).toBe(false)
  })

  it('opens on the tab it is given and unbinds a device', async () => {
    pinToday()
    const wrapper = await mountDialog({ tab: 'devices' })

    expect(getCalls()).toEqual(['/license/users/eu-1', '/license/users/eu-1/devices'])
    expect(wrapper.get('[data-testid="end-user-device-summary-full"]').text()).toBe('已绑 3 / 名额 3 台 · 本期免费换机已用 1 / 2 次 · 下次最早 10-08')
    expect(wrapper.get('[data-testid="end-user-device-summary-short"]').text()).toBe('已绑 3/3 台 · 免费换机 1/2')
    const devices = wrapper.findAll('[data-testid="end-user-device"]')
    expect(devices).toHaveLength(3)
    const [online, lost, offline] = devices
    if (!online || !lost || !offline) throw new Error('Devices not rendered')
    expect(online.get('[data-testid="end-user-device-status"]').text()).toBe('在线')
    expect(lost.get('[data-testid="end-user-device-status"]').text()).toBe('失联')
    expect(offline.get('[data-testid="end-user-device-status"]').text()).toBe('离线')
    expect(offline.text()).toContain('未上报设备')
    // The earliest device is the one a switch replaces, so only it carries the tag.
    expect(online.find('[data-testid="end-user-device-earliest"]').text()).toBe('最早绑定')
    expect(wrapper.findAll('[data-testid="end-user-device-earliest"]')).toHaveLength(1)
    // An offline device still holds a slot, so it can be unbound too.
    expect(offline.find('[data-testid="end-user-device-unbind"]').exists()).toBe(true)

    await online.get('[data-testid="end-user-device-unbind"]').trigger('click')
    const dialog = wrapper.get('[data-testid="end-user-device-unbind-dialog"]')
    expect(dialog.text()).toContain('Windows PC · alpha')
    expect(dialog.text()).toContain('不占这个人的免费换机次数')
    await buttonByText(wrapper, '解绑').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-1/devices/c-1/unbind')
    expect(toast.success).toHaveBeenCalledWith('已解绑这台设备')
    expect(getCalls().filter(url => url.endsWith('/devices'))).toHaveLength(2)
    expect(wrapper.find('[data-testid="end-user-device-unbind-dialog"]').exists()).toBe(false)
  })

  it('reloads the devices when the one to unbind is already gone', async () => {
    mockedApiPost.mockRejectedValueOnce({ status: 404, code: 'not_found', message: '这台设备已经不在绑定列表里' })
    const wrapper = await mountDialog({ tab: 'devices' })

    await wrapper.get('[data-testid="end-user-device-unbind"]').trigger('click')
    await buttonByText(wrapper, '解绑').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('这台设备已经不在绑定列表里')
    expect(getCalls().filter(url => url.endsWith('/devices'))).toHaveLength(2)
    expect(wrapper.find('[data-testid="end-user-device-unbind-dialog"]').exists()).toBe(false)
  })

  it('summarizes paid-only lines and enterprise identities, and shows no devices', async () => {
    const summaries = [
      [{ bound: 1, quota: 1, free_used: null, free_quota: null, next_free_at: null }, '已绑 1 / 名额 1 台', '已绑 1/1 台'],
      [{ bound: 0, quota: null, free_used: null, free_quota: null, next_free_at: null }, '企业身份不受设备名额限制', '企业身份不受设备名额限制'],
    ] as const
    for (const [summary, full, short] of summaries) {
      mounted.splice(0).forEach(item => item.unmount())
      mockedApiGet.mockImplementation(async (url: string) => {
        if (url === '/license/users/eu-1/devices') return { data: { items: [], summary } }
        return { data: JSON.parse(JSON.stringify(responses[url])) }
      })
      const wrapper = await mountDialog({ tab: 'devices' })
      expect(wrapper.get('[data-testid="end-user-device-summary-full"]').text()).toBe(full)
      expect(wrapper.get('[data-testid="end-user-device-summary-short"]').text()).toBe(short)
      expect(wrapper.get('[data-tab="devices"]').text()).toContain('还没有绑定设备')
    }
  })

  it('shows a failed devices read with a retry', async () => {
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/users/eu-1/devices') throw { status: 500, code: 'internal', message: '服务不可用' }
      return { data: JSON.parse(JSON.stringify(responses[url])) }
    })
    const wrapper = await mountDialog({ tab: 'devices' })

    expect(wrapper.get('[data-tab="devices"]').text()).toContain('绑定设备暂时不可用')
    mockResponses()
    await buttonByText(wrapper, '重新加载').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="end-user-device"]')).toHaveLength(3)
  })

  it('falls back to the first tab for an unknown tab', async () => {
    const wrapper = await mountDialog({ tab: 'nonsense' })

    expect(wrapper.getComponent({ name: 'Tabs' }).props('modelValue')).toBe('profile')
    expect(getCalls()).toEqual(['/license/users/eu-1'])
  })

  it('names the edition and where the rights came from, and hides tab icons on phones', async () => {
    const wrapper = await mountDialog()

    const rights = wrapper.get('[data-tab="rights"]').text()
    expect(rights).toContain('专业版')
    expect(rights).toContain('试用')
    expect(rights).not.toContain('付费或未开通')
    const icons = wrapper.get('[data-testid="end-user-detail-tab-profile"]').find('svg')
    expect(icons.classes()).toEqual(expect.arrayContaining(['hidden', 'sm:inline']))
    expect(wrapper.get('[data-testid="end-user-detail-id"]').text()).toBe('eu-1')
    await wrapper.get('[data-testid="end-user-detail-id-copy"]').trigger('click')
    expect(clipboard.copy).toHaveBeenCalledWith('eu-1')
    expect(wrapper.get('[data-testid="end-user-detail-profile-grid"]').classes()).toContain('md:grid-cols-2')

    for (const [entitlement, source] of [
      [{ ...profile.entitlement, trial_grant: false }, '付费'],
      [{ ...profile.entitlement, trial_grant: false, expires_at: null, coin_balance: 0 }, '未开通'],
    ] as const) {
      mounted.splice(0).forEach(item => item.unmount())
      mockedApiGet.mockImplementation(async (url: string) => {
        if (url === '/license/users/eu-1') return { data: { ...profile, entitlement, active_edition_name: null } }
        return { data: JSON.parse(JSON.stringify(responses[url])) }
      })
      const other = await mountDialog()
      const text = other.get('[data-tab="rights"]').text()
      expect(text).toContain(source)
      expect(text).not.toContain('专业版')
    }
  })

  it('skips empty parts of a device line and keeps phones to the bind date and heartbeat', async () => {
    pinToday()
    const wrapper = await mountDialog({ tab: 'devices' })

    const metas = wrapper.findAll('[data-testid="end-user-device-meta"]').map(item => item.text())
    // Dates of this year leave the year out; a date in another year keeps it.
    expect(metas[0]).toMatch(/^绑定于 09-0\d \d\d:\d\d · 到期 2027-01-0\d · 1\.2\.3\.4 · 上海 · 心跳 /)
    expect(metas[1]).toMatch(/^绑定于 09-1\d \d\d:\d\d · 到期 12-\d\d · 5\.6\.7\.8 · 心跳 /)
    expect(metas[2]).toMatch(/^绑定于 09-2\d \d\d:\d\d · 到期 12-\d\d$/)
    const shorts = wrapper.findAll('[data-testid="end-user-device-meta-short"]').map(item => item.text())
    expect(shorts[0]).toMatch(/^绑定于 09-0\d · 心跳 /)
    expect(shorts[2]).toMatch(/^绑定于 09-2\d$/)
  })

  it('shows the not-found state for another owner or an erased user and closes from it', async () => {
    mockedApiGet.mockRejectedValueOnce({ status: 404, code: 'not_found', message: 'not found' })
    const wrapper = await mountDialog({ tab: 'devices' })

    expect(wrapper.text()).toContain('用户不存在或已注销')
    expect(wrapper.find('[data-testid="end-user-detail-name"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="end-user-action-trigger"]').exists()).toBe(false)
    expect(getCalls()).toEqual(['/license/users/eu-1'])
    await buttonByText(wrapper, '关闭').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('shows a failed profile read with a retry that also loads the tab', async () => {
    mockedApiGet.mockRejectedValueOnce({ status: 500, code: 'internal', message: '服务不可用' })
    const wrapper = await mountDialog({ tab: 'devices' })

    expect(wrapper.text()).toContain('用户档案暂时不可用')
    await buttonByText(wrapper, '重新加载').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="end-user-detail-name"]').text()).toBe('alpha')
    expect(getCalls()).toEqual(['/license/users/eu-1', '/license/users/eu-1', '/license/users/eu-1/devices'])
  })

  it('closes from its own button and from the dialog', async () => {
    const wrapper = await mountDialog()

    await wrapper.get('[data-testid="end-user-detail-close"]').trigger('click')
    wrapper.getComponent({ name: 'Dialog' }).vm.$emit('update:open', false)
    expect(wrapper.emitted('close')).toHaveLength(2)
  })

  it('reloads the profile after a hold and reports the erase to the list', async () => {
    const wrapper = await mountDialog()

    expect(wrapper.find('[data-testid="end-user-action-detail"]').exists()).toBe(false)
    await wrapper.get('[data-testid="end-user-action-hold"]').trigger('click')
    await buttonByText(wrapper, '冻结').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-1/hold')
    expect(getCalls().filter(url => url === '/license/users/eu-1')).toHaveLength(2)
    expect(wrapper.emitted('changed')).toEqual([['eu-1']])

    await wrapper.get('[data-testid="end-user-action-erase"]').trigger('click')
    await wrapper.get('[data-testid="end-user-erase-confirm"]').setValue('eu-1')
    await buttonByText(wrapper, '注销').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/license/users/eu-1', { data: { confirm: 'eu-1' } })
    expect(wrapper.emitted('erased')).toEqual([['eu-1']])
  })

  it('takes an open confirm with it when the list closes the dialog', async () => {
    const wrapper = await mountDialog({ tab: 'devices' })

    await wrapper.get('[data-testid="end-user-action-hold"]').trigger('click')
    expect(wrapper.find('[data-testid="end-user-action-dialog"]').exists()).toBe(true)
    await wrapper.setProps({ userId: '', tab: '' })
    expect(wrapper.find('[data-testid="end-user-action-dialog"]').exists()).toBe(false)

    await wrapper.setProps({ userId: 'eu-1', tab: 'devices' })
    await flushPromises()
    await wrapper.get('[data-testid="end-user-device-unbind"]').trigger('click')
    expect(wrapper.find('[data-testid="end-user-device-unbind-dialog"]').exists()).toBe(true)
    await wrapper.setProps({ userId: '', tab: '' })
    expect(wrapper.find('[data-testid="end-user-device-unbind-dialog"]').exists()).toBe(false)
  })

  it('reads fresh data on every open and ignores a late answer for an identity no longer shown', async () => {
    const wrapper = await mountDialog({ tab: 'devices' })
    await wrapper.setProps({ userId: '', tab: '' })
    await wrapper.setProps({ userId: 'eu-1', tab: 'devices' })
    await flushPromises()
    expect(getCalls().filter(url => url === '/license/users/eu-1')).toHaveLength(2)
    expect(getCalls().filter(url => url.endsWith('/devices'))).toHaveLength(2)

    let answerFirst: (value: unknown) => void = () => undefined
    mockedApiGet.mockImplementationOnce(() => new Promise(resolve => { answerFirst = resolve }))
    await wrapper.setProps({ userId: '', tab: '' })
    await wrapper.setProps({ userId: 'eu-late', tab: '' })
    expect(wrapper.find('[data-testid="end-user-detail-name"]').exists()).toBe(false)
    await wrapper.setProps({ userId: '', tab: '' })
    await wrapper.setProps({ userId: 'eu-2', tab: '' })
    await flushPromises()
    answerFirst({ data: { ...profile, id: 'eu-late', user_name: 'late' } })
    await flushPromises()

    expect(wrapper.get('[data-testid="end-user-detail-name"]').text()).toBe('bravo')
  })

  it('shows the level, the gap, the hold, the trials and the latest points under the rights', async () => {
    pinToday()
    const wrapper = await mountDialog({ tab: 'rights' })

    expect(getCalls()).toEqual(['/license/users/eu-1', '/license/users/eu-1/level'])
    const grid = wrapper.get('[data-testid="end-user-level-grid"]').text()
    expect(grid).toContain('V2')
    expect(grid).toContain('400')
    expect(grid).toContain('还差 660 分')
    expect(grid).toContain('2026-10-20')
    expect(grid).toContain('专业版，到 10-05；已删除的版本，已结束')
    const days = wrapper.findAll('[data-testid="end-user-level-day"]').map(row => row.findAll('span').map(cell => cell.text()))
    expect(days).toEqual([['09-28', '+12', '0', '400', 'V2'], ['09-27', '0', '-3', '388', 'V2']])
    expect(wrapper.get('[data-testid="end-user-level-head"]').text()).toBe('日期加分扣分积分等级')

    // Switching away and back reads the level once.
    await wrapper.setProps({ tab: 'redemptions' })
    await wrapper.setProps({ tab: 'rights' })
    await flushPromises()
    expect(getCalls().filter(url => url.endsWith('/level'))).toHaveLength(1)
  })

  it('says why there is no level, and when nothing was settled yet', async () => {
    const cases = [
      [{ enabled: false, level: 0, points: 0, trials: [], ledger: [] }, null, '这条线没开用户等级'],
      [{ enabled: false, level: 0, points: 0, trials: [], ledger: [] }, 'org-1', '企业身份不参与等级'],
    ] as const
    for (const [level, organization, text] of cases) {
      mounted.splice(0).forEach(item => item.unmount())
      mockedApiGet.mockImplementation(async (url: string) => {
        if (url === '/license/users/eu-1/level') return { data: level }
        if (url === '/license/users/eu-1') return { data: { ...profile, organization_id: organization } }
        return { data: JSON.parse(JSON.stringify(responses[url])) }
      })
      const wrapper = await mountDialog({ tab: 'rights' })
      expect(wrapper.get('[data-testid="end-user-level-off"]').text()).toBe(text)
      expect(wrapper.find('[data-testid="end-user-level-grid"]').exists()).toBe(false)
    }

    mounted.splice(0).forEach(item => item.unmount())
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/users/eu-1/level') return { data: { enabled: true, level: 5, points: 3000, trials: [], ledger: [] } }
      return { data: JSON.parse(JSON.stringify(responses[url])) }
    })
    const top = await mountDialog({ tab: 'rights' })
    expect(top.get('[data-testid="end-user-level-grid"]').text()).toContain('已到最高级')
    expect(top.get('[data-testid="end-user-level-empty"]').text()).toBe('还没有积分记录')
  })

  it('keeps the rights on screen when the level cannot be read, and retries it', async () => {
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/users/eu-1/level') throw { status: 500, code: 'internal', message: '服务不可用' }
      return { data: JSON.parse(JSON.stringify(responses[url])) }
    })
    const wrapper = await mountDialog({ tab: 'rights' })

    expect(wrapper.get('[data-tab="rights"]').text()).toContain('专业版')
    expect(wrapper.get('[data-testid="end-user-level"]').text()).toContain('等级与积分暂时不可用')
    mockResponses()
    await buttonByText(wrapper, '重新加载').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="end-user-level-day"]')).toHaveLength(2)
  })

  describe('in the agent portal', () => {
    // The agent's API answers under its own prefix with the same shapes.
    function mockAgentResponses() {
      mockedApiGet.mockImplementation(async (url: string) => {
        const ownerUrl = url.replace(/^\/agent\/license\/users/, '/license/users')
        if (!url.startsWith('/agent/') || !(ownerUrl in responses)) throw new Error(`Unexpected GET ${url}`)
        return { data: JSON.parse(JSON.stringify(responses[ownerUrl])) }
      })
    }

    it('shows only the three agent tabs and reads the agent API', async () => {
      mockAgentResponses()
      const wrapper = await mountDialog({ portal: agentEndUserPortal() })

      expect(getCalls()).toEqual(['/agent/license/users/eu-1'])
      const labels = wrapper.findAll('[data-testid^="end-user-detail-tab-"]').map(item => item.text().trim())
      expect(labels).toEqual(['基本信息', '权益明细', '兑换记录'])
      expect(wrapper.find('[data-tab="enforcements"]').exists()).toBe(true)
      expect(wrapper.get('[data-tab="profile"]').text()).toContain('a***@example.com')
      expect(wrapper.find('[data-testid="end-user-detail-renew-window"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="end-user-detail-invited-by"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="end-user-detail-invites"]').exists()).toBe(false)
    })

    it('reads the level from the agent API', async () => {
      mockAgentResponses()
      const wrapper = await mountDialog({ tab: 'rights', portal: agentEndUserPortal() })

      expect(getCalls()).toEqual(['/agent/license/users/eu-1', '/agent/license/users/eu-1/level'])
      expect(wrapper.findAll('[data-testid="end-user-level-day"]')).toHaveLength(2)
    })

    it('falls back to the first tab for a tab the agent does not have', async () => {
      mockAgentResponses()
      const wrapper = await mountDialog({ tab: 'devices', portal: agentEndUserPortal() })

      expect(wrapper.getComponent({ name: 'Tabs' }).props('modelValue')).toBe('profile')
      expect(getCalls()).toEqual(['/agent/license/users/eu-1'])
      wrapper.getComponent({ name: 'Tabs' }).vm.$emit('update:modelValue', 'enforcements')
      expect(wrapper.emitted('update:tab')).toBeUndefined()
    })

    it('opens a redemption on the agent card page', async () => {
      mockAgentResponses()
      const wrapper = await mountDialog({ tab: 'redemptions', portal: agentEndUserPortal() })

      expect(getCalls()).toEqual(['/agent/license/users/eu-1', '/agent/license/users/eu-1/redemptions'])
      const redemption = wrapper.get('[data-testid="end-user-redemption"]')
      expect(redemption.text()).toContain('A7K2M9QX')
      expect(redemption.attributes('role')).toBe('button')
      await redemption.trigger('click')
      expect(routerMocks.push).toHaveBeenCalledWith({ path: '/agent-portal/cards', query: { batch: 'order-1' } })
    })

    it('has no action menu without grants', async () => {
      mockAgentResponses()
      const wrapper = await mountDialog({ portal: agentEndUserPortal() })

      expect(wrapper.find('[data-testid="end-user-action-trigger"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="end-user-detail-close"]').exists()).toBe(true)
    })

    it('offers only the granted reset and posts it to the agent API', async () => {
      mockAgentResponses()
      mockedApiPost.mockResolvedValue({ data: {} })
      const wrapper = await mountDialog({ portal: agentEndUserPortal(['UserPwdReset', 'DogSwap']) })

      expect(wrapper.find('[data-testid="end-user-action-reset-password"]').exists()).toBe(true)
      for (const hidden of ['hold', 'release', 'export', 'erase', 'report-lost-dog', 'swap-dog', 'detail']) {
        expect(wrapper.find(`[data-testid="end-user-action-${hidden}"]`).exists()).toBe(false)
      }
      await wrapper.get('[data-testid="end-user-action-reset-password"]').trigger('click')
      await wrapper.get('[data-testid="end-user-reset-password"]').setValue('Fresh-Horse-7')
      await wrapper.get('[data-testid="end-user-reset-submit"]').trigger('click')
      await flushPromises()

      expect(mockedApiPost).toHaveBeenCalledWith('/agent/license/users/eu-1/reset-password', { new_password: 'Fresh-Horse-7' })
      expect(wrapper.get('[data-testid="end-user-reset-result"]').text()).toContain('Fresh-Horse-7')
      expect(getCalls().filter(url => url === '/agent/license/users/eu-1')).toHaveLength(2)
    })
  })
})
