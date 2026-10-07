import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { reactive } from 'vue'
import OrgEnterprise from './OrgEnterprise.vue'
import api from '@/lib/axios'
import type { Enterprise } from '@/types/enterprise'

const route = reactive<{ path: string; query: Record<string, string> }>({ path: '/org-portal/enterprise', query: {} })
const routerMocks = vi.hoisted(() => ({ replace: vi.fn(), push: vi.fn() }))
const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => routerMocks
}))

vi.mock('@/lib/axios', () => ({
  default: { get: vi.fn(), post: vi.fn(), delete: vi.fn() }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)

const lab: Enterprise = {
  organization_id: 'org-lab', name: '星辰工作室', seat_cap: 5, member_mode: 'shared', status: 'active', expired: false,
  expires_at: null, seats_in_use: 2, listed: 3, registered: 4, chain_cap: 25, created_at: '2026-09-01T00:00:00Z'
}

function mockResponses(organization: Enterprise = lab) {
  mockedApiGet.mockImplementation(async (url: string) => {
    if (url === '/org/enterprise') return { data: { organization: { ...organization }, line_name: '绘图工坊' } }
    if (url === '/org/enterprise/credentials') {
      return { data: { items: [{ end_user_id: 'eu-1', mode: 'account', name: 'lab_shared', created_at: '2026-09-02T00:00:00Z', registered: 2, online: 1 }] } }
    }
    if (url === '/org/enterprise/devices') {
      return { data: { summary: organization, items: [{ chain_id: 'c-1', device_info: 'Front desk', end_user_id: 'eu-1', credential_mode: 'account', credential_name: 'lab_shared', registered_at: '2026-09-05T02:00:00Z', listed: false, status: 'offline', last_heartbeat_at: null, session_expires_at: null }] } }
    }
    if (url === '/org/enterprise/seat-logs') return { data: { total: 0, items: [] } }
    if (url === '/org/enterprise/members') {
      return { data: { items: [{ end_user_id: 'eu-2', source: 'account', name: 'lisi', status: 'active', joined_at: '2026-09-02T00:00:00Z', online: 0, last_seen_at: null }] } }
    }
    if (url === '/org/enterprise/provider') {
      return { data: { provider: { provider_id: 'opAbCdEfGhJkMnPq', kind: 'oidc', issuer_url: 'https://sso.acme.test', client_id: 'hexlm', authorization_endpoint: 'https://sso.acme.test/auth', callback_url: 'https://hexlm.test/api/oauth/callback/opAbCdEfGhJkMnPq', updated_at: '2026-10-07T02:00:00Z' } } }
    }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedApiPost.mockResolvedValue({ data: { password: 'Generated9Pass' } })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(OrgEnterprise, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

describe('OrgEnterprise', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    route.query = {}
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
  })

  it('shows the own organization without the owner-only actions', async () => {
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="enterprise-detail-name"]').text()).toBe('星辰工作室')
    expect(wrapper.find('[data-testid="enterprise-detail-actions"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="enterprise-detail-back"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="enterprise-detail-tab-admins"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="enterprise-credentials-actions"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="enterprise-credential-erase"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="enterprise-disabled-notice"]').exists()).toBe(false)
    expect(document.querySelector('[data-testid="org-enterprise-line"]')?.textContent).toContain('绘图工坊')

    await wrapper.get('[data-testid="enterprise-credential-reset"]').trigger('click')
    const confirm = wrapper.findAll('button').filter(button => button.text().trim() === '重置').pop()!
    await confirm.trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/org/enterprise/credentials/eu-1/reset-password')
    expect(wrapper.get('[data-testid="enterprise-secret-value"]').text()).toBe('Generated9Pass')
  })

  it('works on the list through its own API and reloads on demand', async () => {
    route.query = { tab: 'devices' }
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="enterprise-device-grant"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/org/enterprise/devices/c-1/grant')

    await wrapper.get('[data-testid="enterprise-detail-tab-seats"]').trigger('mousedown')
    await wrapper.get('[data-testid="enterprise-refresh"]').trigger('click')
    await flushPromises()
    expect(toast.success).toHaveBeenCalledWith('已刷新')
  })

  it('switches tabs in place and ignores the owner-only one in the address', async () => {
    route.query = { tab: 'admins' }
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="enterprise-credential"]').exists()).toBe(true)

    await wrapper.getComponent({ name: 'EnterpriseDetailPane' }).vm.$emit('switch-tab', 'seats')
    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { tab: 'seats' } })
  })

  it('lets the enterprise admin stop members and rotate the secret of a per-user organization, nothing more', async () => {
    mockResponses({ ...lab, member_mode: 'per_user' })
    mockedApiPost.mockResolvedValue({ data: { provider: {} } })
    const wrapper = await mountPage()

    expect(wrapper.findAll('[data-testid^="enterprise-detail-tab-"]').map(tab => tab.text())).toEqual(['成员名单', '身份来源', '席位记录'])
    expect(wrapper.find('[data-testid="enterprise-members-actions"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="enterprise-member-erase"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="enterprise-member-reset"]').exists()).toBe(true)

    await wrapper.getComponent({ name: 'EnterpriseDetailPane' }).vm.$emit('switch-tab', 'provider')
    route.query = { tab: 'provider' }
    await flushPromises()
    expect(wrapper.find('[data-testid="enterprise-provider-edit"]').exists()).toBe(false)
    await wrapper.get('[data-testid="enterprise-provider-rotate"]').trigger('click')
    await wrapper.get('[data-testid="enterprise-provider-rotate-secret"]').setValue('n3w')
    await wrapper.get('[data-testid="enterprise-provider-rotate-submit"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/org/enterprise/provider/rotate', { client_secret: 'n3w' })
  })

  it('tells the enterprise admin when the organization is disabled', async () => {
    mockResponses({ ...lab, status: 'disabled' })
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="enterprise-disabled-notice"]').text()).toContain('企业已停用，机器登录不了')
    expect(wrapper.get('[data-testid="enterprise-detail-state"]').text()).toBe('已停用')
  })
})
