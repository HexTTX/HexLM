import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { reactive } from 'vue'
import EnterpriseDashboard from './EnterpriseDashboard.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { SeatUsage } from '@/types/enterprise'

const route = reactive<{ path: string; query: Record<string, string> }>({ path: '/dashboard/enterprise', query: {} })
const routerMocks = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
  back: vi.fn(),
  resolve: vi.fn(),
  options: { history: { state: {} as Record<string, unknown> } }
}))

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => routerMocks
}))

vi.mock('@/lib/axios', () => ({
  default: { get: vi.fn() }
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { name: 'Select', props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], template: '<button type="button" :data-value="value"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span />' }
}))

const mockedApiGet = vi.mocked(api.get)

function usage(): SeatUsage {
  const days = Array.from({ length: 30 }, (_, i) => ({ date: `2026-09-${String(i + 1).padStart(2, '0')}`, granted: 0, unassigned: 0, pool_full: 0 }))
  days[29] = { ...days[29]!, granted: 3, unassigned: 2, pool_full: 1 }
  return { days, in_use: 2, seat_cap: 5, refused_today: 3 }
}

function mockResponses(base: string) {
  mockedApiGet.mockImplementation(async (url: string) => {
    if (url === '/license/enterprises') {
      return { data: { enterprise_enabled: true, items: [
        { organization_id: 'org-lab', name: '星辰工作室' },
        { organization_id: 'org-bar', name: '蓝海网吧' }
      ] } }
    }
    if (url === `${base}/dashboard/usage`) return { data: usage() }
    if (url === `${base}/dashboard/seat-trail`) {
      return { data: { total: 1, items: [{ grant_id: 'g-1', granted_at: '2026-09-28T02:00:00Z', revoked_at: null, granted_by: 'lab_admin', chain_id: 'c-1', device_info: 'Front desk', end_user_id: 'eu-1', credential_mode: 'account', credential_name: 'lab_shared' }] } }
    }
    if (url === `${base}/dashboard/device-trail`) {
      return { data: { total: 1, items: [{ chain_id: 'c-1', device_info: '', end_user_id: 'eu-card-00020002', credential_mode: 'onecard', credential_name: '', registered_at: '2026-09-28T02:00:00Z', revoked_at: '2026-09-29T02:00:00Z', expires_at: '2027-01-01T00:00:00Z' }] } }
    }
    if (url === `${base}/dashboard/admin-trail`) {
      return { data: { items: [{ log_id: 'l-1', created_at: '2026-09-28T02:00:00Z', operator_name: 'owner', operator_role: 'admin', action: 'grant', detail: '加入名单 c-1' }] } }
    }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(EnterpriseDashboard, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

describe('EnterpriseDashboard', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    route.query = {}
    routerMocks.push.mockImplementation((to: string | { query: Record<string, string> }) => { if (typeof to !== 'string' && to.query) route.query = to.query })
    routerMocks.replace.mockImplementation(({ query }: { query: Record<string, string> }) => { route.query = query })
    routerMocks.resolve.mockImplementation(({ query }: { query: Record<string, string> }) => ({ fullPath: `/dashboard/enterprise?${new URLSearchParams(query)}` }))
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.unstubAllGlobals()
  })

  it('lets the owner pick an organization and shows its four panels', async () => {
    useUserStore().setLogin('owner-token', { username: 'owner', role: 'admin' })
    useAppStore().setCurrentApp('app-1')
    mockResponses('/license/enterprises/org-lab')
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="enterprise-usage-today"]').text()).toContain('今天在用 2/5 · 今天拒绝 3 次')
    expect(wrapper.findAll('[data-testid="enterprise-usage-day"]')).toHaveLength(30)
    expect(wrapper.get('[data-testid="enterprise-seat-trail-row"]').text()).toContain('Front desk · lab_shared')
    expect(wrapper.get('[data-testid="enterprise-seat-trail-row"]').text()).toContain('由 lab_admin 加入')
    expect(wrapper.get('[data-testid="enterprise-device-trail-row"]').text()).toContain('未上报设备 · 共用卡号 · eu-card-')
    expect(wrapper.get('[data-testid="enterprise-device-trail-row"]').text()).toContain('作废')
    expect(wrapper.get('[data-testid="enterprise-admin-trail-row"]').text()).toContain('加入名单 c-1')
    expect(mockedApiGet).toHaveBeenCalledWith('/license/enterprises/org-lab/dashboard/admin-trail', { params: { limit: 10 } })

    await wrapper.getComponent({ name: 'Select' }).vm.$emit('update:modelValue', 'org-bar')
    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { org: 'org-bar' } })

    await wrapper.get('[data-testid="enterprise-panel-usage-more"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/license/enterprises', query: { org: 'org-bar', tab: 'seats' } })
  })

  it('opens the whole trail in a dialog kept in the address', async () => {
    useUserStore().setLogin('owner-token', { username: 'owner', role: 'admin' })
    useAppStore().setCurrentApp('app-1')
    mockResponses('/license/enterprises/org-lab')
    const wrapper = await mountPage()

    await wrapper.get('[data-testid="enterprise-panel-seats-more"]').trigger('click')
    await flushPromises()
    expect(routerMocks.push).toHaveBeenCalledWith({ query: { panel: 'seats' } })
    expect(wrapper.find('[data-testid="enterprise-trail-dialog"]').exists()).toBe(true)
    expect(mockedApiGet).toHaveBeenCalledWith('/license/enterprises/org-lab/dashboard/seat-trail', { params: { page: 1, page_size: 20 } })
    expect(wrapper.get('[data-testid="enterprise-trail-row"]').text()).toContain('由 lab_admin 加入')
  })

  it('shows the enterprise admin its own organization without a picker', async () => {
    useUserStore().setLogin('org-token', { username: 'lab_admin', role: 'org_admin' })
    mockResponses('/org/enterprise')
    const wrapper = await mountPage()

    expect(wrapper.find('[data-testid="enterprise-dashboard-picker"]').exists()).toBe(false)
    expect(mockedApiGet).not.toHaveBeenCalledWith('/license/enterprises', expect.anything())
    expect(wrapper.get('[data-testid="enterprise-usage-today"]').text()).toContain('今天在用 2/5')
    await wrapper.get('[data-testid="enterprise-panel-usage-more"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/org-portal/enterprise', query: { tab: 'seats' } })
  })

  it('points a line without organizations at the enterprise page', async () => {
    useUserStore().setLogin('owner-token', { username: 'owner', role: 'admin' })
    useAppStore().setCurrentApp('app-1')
    mockedApiGet.mockResolvedValue({ data: { enterprise_enabled: false, items: [] } })
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="enterprise-dashboard-empty"]').text()).toContain('这条线还没有企业')
  })

  it('teleports the organization picker into the top-right header actions on desktop', async () => {
    vi.stubGlobal('matchMedia', vi.fn((query: string) => ({
      matches: query === '(min-width: 768px)',
      media: query,
      onchange: null,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      addListener: () => undefined,
      removeListener: () => undefined,
      dispatchEvent: () => false,
    })))
    const headerActions = document.createElement('div')
    headerActions.id = 'app-header-actions'
    document.body.appendChild(headerActions)

    useUserStore().setLogin('owner-token', { username: 'owner', role: 'admin' })
    useAppStore().setCurrentApp('app-1')
    mockResponses('/license/enterprises/org-lab')
    const wrapper = await mountPage()

    const picker = headerActions.querySelector('[data-testid="enterprise-dashboard-picker"]')
    expect(picker).not.toBeNull()
    expect(picker?.querySelector('label#enterprise-dashboard-org-label')?.classList.contains('sr-only')).toBe(true)
    expect(picker?.querySelector('[data-testid="enterprise-dashboard-org-select"] svg')).not.toBeNull()
    expect(wrapper.find('[data-testid="enterprise-dashboard"] [data-testid="enterprise-dashboard-picker"]').exists()).toBe(false)
  })
})
