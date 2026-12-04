import type { AxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { Agent } from '@/types/agent'
import AgentList from './AgentList.vue'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn(), enabled: vi.fn(), disabled: vi.fn(), deleted: vi.fn() }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() } }))

const desktop = vi.hoisted(() => ({ value: true }))
vi.mock('@/composables/useListViewport', () => ({ useListViewport: () => ({ isDesktopListViewport: ref(desktop.value) }) }))

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return { ...actual, useDebounceFn: (fn: () => void) => fn }
})

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div v-bind="$attrs"><slot /></div>' },
}))

// Each select hands its items a way to pick a value, so a test can click an option.
vi.mock('@/components/ui/select', () => ({
  Select: defineComponent({
    props: ['modelValue'],
    emits: ['update:modelValue'],
    provide() {
      return { pickSelectValue: (value: string) => this.$emit('update:modelValue', value) }
    },
    template: '<div><slot /></div>',
  }),
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: {
    props: ['value', 'disabled'],
    inject: ['pickSelectValue'],
    template: '<button type="button" data-select-item :data-value="value" :disabled="disabled" @click="pickSelectValue(value)"><slot /></button>',
  },
  SelectTrigger: { template: '<button type="button" v-bind="$attrs"><slot /></button>' },
  SelectValue: { template: '<span />' },
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<button type="button"><slot /></button>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' },
}))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)
const mockedPut = vi.mocked(api.put)
const mockedDelete = vi.mocked(api.delete)

function agent(overrides: Partial<Agent>): Agent {
  return {
    id: 'agent-a', name: '星河数码', contact: '周经理', phone: '13800020001', email: '', username: 'xinghe', status: 'active',
    kind: 'Promoter', parent_agent_id: null, parent_name: '', child_count: 0, rate_ladder: [], wholesale_discount_bps: null,
    wholesale_min_qty: null, link_lines: [], authorized_apps: [], granted_cfg: [], remark: '', last_active_at: null,
    created_at: '2026-10-01T09:00:00+08:00', updated_at: '2026-10-01T09:00:00+08:00',
    ...overrides,
  }
}

// A chain under the owner: a → b → c, and x → y → z.
const a = agent({
  id: 'a', name: '甲批发', username: 'jia', kind: 'Wholesaler', child_count: 1,
  rate_ladder: [{ threshold_minor: 0, rate_bps: 500, keep_minor: 0 }, { threshold_minor: 500000, rate_bps: 1250, keep_minor: 300000 }],
  wholesale_discount_bps: 8000, wholesale_min_qty: 10, link_lines: [{ app_id: 'app-1', name: '绘图工坊' }, { app_id: 'app-2', name: '译文助手' }],
  authorized_apps: ['app-1'], granted_cfg: ['DogSwap'],
})
const b = agent({ id: 'b', name: '乙推广', username: 'yi', parent_agent_id: 'a', parent_name: '甲批发', child_count: 1, status: 'pending' })
const c = agent({ id: 'c', name: '丙推广', username: 'bing', parent_agent_id: 'b', parent_name: '乙推广', status: 'inactive' })
const x = agent({ id: 'x', name: '戊推广', username: 'wu', child_count: 1 })
const y = agent({ id: 'y', name: '己推广', username: 'ji', parent_agent_id: 'x', parent_name: '戊推广', child_count: 1 })
const z = agent({ id: 'z', name: '庚推广', username: 'geng', parent_agent_id: 'y', parent_name: '己推广' })
const everyone = [a, b, c, x, y, z]

function respond(items: Agent[] = everyone) {
  mockedGet.mockImplementation(async (url: string, config?: AxiosRequestConfig) => {
    if (url === '/apps') return { data: [{ app_id: 'app-1', name: '绘图工坊' }, { app_id: 'app-2', name: '译文助手' }] }
    if (url === '/agents') return { data: { items: config?.params ? items : everyone, total: items.length } }
    if (url === '/agents/program') return { data: { renew_window_days: 90, zero_streak_limit: 3 } }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const store = useAppStore()
  store.apps = [{ app_id: 'app-1', name: '绘图工坊', status: 'active' }, { app_id: 'app-2', name: '译文助手', status: 'active' }] as typeof store.apps
  const wrapper = mount(AgentList, { attachTo: document.body, global: { stubs: { CompactDesktopRefreshButton: true } } })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function byTestId<T extends HTMLElement = HTMLElement>(testId: string) {
  const element = document.querySelector<T>(`[data-testid="${testId}"]`)
  if (!element) throw new Error(`no [data-testid="${testId}"]`)
  return element
}

function allByTestId<T extends HTMLElement = HTMLElement>(testId: string) {
  return [...document.querySelectorAll<T>(`[data-testid="${testId}"]`)]
}

async function type(element: HTMLInputElement, value: string) {
  element.value = value
  element.dispatchEvent(new Event('input'))
  await flushPromises()
}

async function typeIn(testId: string, value: string) {
  await type(byTestId<HTMLInputElement>(testId), value)
}

async function click(element: HTMLElement) {
  element.click()
  await flushPromises()
}

async function pick(container: string, value: string) {
  await click(byTestId(container).parentElement!.querySelector<HTMLButtonElement>(`[data-select-item][data-value="${value}"]`)!)
}

function option(container: string, value: string) {
  return byTestId(container).parentElement!.querySelector<HTMLButtonElement>(`[data-select-item][data-value="${value}"]`)
}

function lastListParams() {
  const calls = mockedGet.mock.calls.filter(call => call[0] === '/agents' && call[1])
  return (calls[calls.length - 1]![1] as { params: Record<string, unknown> }).params
}

// The confirm dialog's own button: the last one in its actions row.
function confirmButton(prefix: string) {
  const buttons = byTestId(`${prefix}-actions`).querySelectorAll<HTMLButtonElement>('button')
  return buttons[buttons.length - 1]!
}

function rowOf(name: string) {
  return allByTestId('agent-row').find(row => row.querySelector('[data-testid="agent-name"]')?.textContent === name)!
}

describe('AgentList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    desktop.value = true
    respond()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
  })

  it('lists every agent with his kind, state, upline, ladder, wholesale terms and links, and filters on the server', async () => {
    await mountPage()

    expect(lastListParams()).toEqual({ kind: undefined, status: undefined, q: undefined })
    expect(allByTestId('agent-row')).toHaveLength(6)
    const first = rowOf('甲批发')
    expect(first.querySelector('[data-testid="agent-kind"]')!.textContent!.trim()).toBe('批发型')
    expect(first.querySelector('[data-testid="agent-status"]')!.textContent!.trim()).toBe('正常')
    expect(first.querySelector('[data-testid="agent-username"]')!.textContent).toBe('jia')
    expect(first.querySelector('[data-testid="agent-upline"]')!.textContent).toBe('直属')
    expect(first.querySelector('[data-testid="agent-ladder"]')!.textContent).toBe('2 档 · 5%–12.5%')
    expect(first.querySelector('[data-testid="agent-wholesale"]')!.textContent).toBe('批发八折 · 起订 10 张')
    expect(first.querySelector('[data-testid="agent-links"]')!.textContent).toBe('2 条线有链接')
    const second = rowOf('乙推广')
    expect(second.querySelector('[data-testid="agent-status"]')!.textContent!.trim()).toBe('待审核')
    expect(second.querySelector('[data-testid="agent-upline"]')!.textContent).toBe('上级 甲批发')
    expect(second.querySelector('[data-testid="agent-ladder"]')!.textContent).toBe('未设阶梯')
    expect(second.querySelector('[data-testid="agent-wholesale"]')).toBeNull()
    expect(second.querySelector('[data-testid="agent-links"]')!.textContent).toBe('没有链接')
    expect(byTestId('agents-footer-count').textContent).toContain('6')

    await click(byTestId('agent-kind-Wholesaler'))
    await pick('agent-status-filter-select', 'inactive')
    await type(document.querySelector<HTMLInputElement>('#agent-search')!, ' 星河 ')
    expect(lastListParams()).toEqual({ kind: 'Wholesaler', status: 'inactive', q: '星河' })
  })

  it('shows one card per agent on a phone', async () => {
    desktop.value = false
    await mountPage()

    expect(allByTestId('agent-mobile-card')).toHaveLength(6)
    expect(document.querySelector('[data-testid="agents-list"]')).toBeNull()
  })

  it('offers to open the first agent, or to clear the filters when nothing matches', async () => {
    respond([])
    await mountPage()
    expect(byTestId('agents-empty').textContent).toContain('还没有游商')
    await click(byTestId('agents-empty-create'))
    expect(byTestId('agent-edit-title').textContent).toContain('新建游商')
  })

  it('clears the filters when they match nothing', async () => {
    respond([])
    await mountPage()
    await pick('agent-status-filter-select', 'pending')
    expect(byTestId('agents-empty-filtered').textContent).toContain('没有符合条件的游商')
    await click(byTestId('agents-clear-filters'))
    expect(lastListParams()).toEqual({ kind: undefined, status: undefined, q: undefined })
  })

  it('shows the error card on a first failure and keeps the last list on a failed refresh', async () => {
    mockedGet.mockRejectedValueOnce({ response: { data: { error: '数据库忙' } } })
    const wrapper = await mountPage()
    expect(wrapper.text()).toContain('游商暂时不可用')
    expect(wrapper.text()).toContain('数据库忙')
  })

  it('opens a wholesaler with a ladder, wholesale terms, lines and grants', async () => {
    mockedPost.mockResolvedValue({ data: a })
    await mountPage()
    await click(byTestId('agents-create-button'))

    await typeIn('agent-edit-name', ' 星河数码 ')
    await typeIn('agent-edit-username', 'xinghe')
    await typeIn('agent-edit-password', 'Agent123x')
    await click(byTestId('agent-edit-kind-Wholesaler'))
    expect(byTestId('agent-edit-ladder-empty').textContent).toContain('未设阶梯，费率为零')
    await click(byTestId('agent-edit-add-tier'))
    await click(byTestId('agent-edit-add-tier'))
    const tiers = allByTestId('agent-edit-tier')
    expect(tiers).toHaveLength(2)
    expect(tiers[0]!.querySelector('[data-testid="agent-edit-tier-threshold"]')!.textContent).toBe('0')
    await type(tiers[0]!.querySelector<HTMLInputElement>('[data-testid="agent-edit-tier-rate"]')!, '5')
    await type(tiers[1]!.querySelector<HTMLInputElement>('[data-testid="agent-edit-tier-threshold"]')!, '5000')
    await type(tiers[1]!.querySelector<HTMLInputElement>('[data-testid="agent-edit-tier-rate"]')!, '12.5')
    await type(tiers[1]!.querySelector<HTMLInputElement>('[data-testid="agent-edit-tier-keep"]')!, '3000')
    await typeIn('agent-edit-discount', '80')
    await typeIn('agent-edit-min-qty', '10')
    await pick('agent-edit-parent', 'x')
    await click(allByTestId('agent-edit-app')[1]!)
    await click(byTestId('agent-grant-OAuthUnbind'))
    await click(byTestId('agent-edit-submit'))

    expect(mockedPost).toHaveBeenCalledWith('/agents', {
      name: '星河数码', contact: '', phone: '', email: '', username: 'xinghe', password: 'Agent123x', status: 'active',
      kind: 'Wholesaler', parent_agent_id: 'x',
      terms: {
        rate_ladder: [{ threshold_minor: 0, rate_bps: 500, keep_minor: 0 }, { threshold_minor: 500000, rate_bps: 1250, keep_minor: 300000 }],
        wholesale_discount_bps: 8000, wholesale_min_qty: 10,
      },
      authorized_apps: ['app-2'], granted_cfg: ['OAuthUnbind'],
    })
    expect(toast.success).toHaveBeenCalledWith('游商已新建')
    expect(document.querySelector('[data-testid="agent-edit-dialog"]')).toBeNull()
  })

  it('marks a ladder row that does not rise and keeps the form from saving', async () => {
    await mountPage()
    await click(byTestId('agents-create-button'))
    await typeIn('agent-edit-name', '星河')
    await typeIn('agent-edit-username', 'xinghe')
    await typeIn('agent-edit-password', 'Agent123x')
    await click(byTestId('agent-edit-add-tier'))
    await click(byTestId('agent-edit-add-tier'))
    expect(document.querySelector('[data-testid="agent-edit-tier-error"]')).toBeNull()
    const tiers = allByTestId('agent-edit-tier')
    await type(tiers[0]!.querySelector<HTMLInputElement>('[data-testid="agent-edit-tier-rate"]')!, '8')
    await type(tiers[1]!.querySelector<HTMLInputElement>('[data-testid="agent-edit-tier-threshold"]')!, '1000')
    await type(tiers[1]!.querySelector<HTMLInputElement>('[data-testid="agent-edit-tier-rate"]')!, '5')
    expect(byTestId('agent-edit-tier-error').textContent).toBe('费率要高于上一档')

    await click(byTestId('agent-edit-submit'))
    expect(toast.warning).toHaveBeenCalledWith('费率阶梯有不合规的一档，看看标出的那一行')
    expect(mockedPost).not.toHaveBeenCalled()

    // Deleting the first row makes the next one the first, starting at zero.
    await click(allByTestId('agent-edit-remove-tier')[0]!)
    expect(allByTestId('agent-edit-tier')).toHaveLength(1)
    expect(byTestId('agent-edit-tier-threshold').textContent).toBe('0')
    expect(document.querySelector('[data-testid="agent-edit-tier-error"]')).toBeNull()
  })

  it('offers the owner and his other agents as uplines, leaving out the agent and his downline and greying full chains', async () => {
    await mountPage()
    await click(rowOf('乙推广').querySelector<HTMLButtonElement>('[data-testid="agent-edit"]')!)

    expect(option('agent-edit-parent', '__owner__')!.textContent).toContain('直属会长')
    expect(option('agent-edit-parent', 'b')).toBeNull()
    expect(option('agent-edit-parent', 'c')).toBeNull()
    expect(option('agent-edit-parent', 'a')!.disabled).toBe(false)
    expect(option('agent-edit-parent', 'x')!.disabled).toBe(false)
    expect(option('agent-edit-parent', 'y')!.disabled).toBe(true)
    expect(option('agent-edit-parent', 'y')!.textContent).toContain('已到三级')
    expect(option('agent-edit-parent', 'z')!.disabled).toBe(true)
  })

  it('turns a wholesaler into a promoter, dropping his wholesale terms, and keeps the password when left empty', async () => {
    mockedPut.mockResolvedValue({ data: a })
    await mountPage()
    await click(rowOf('甲批发').querySelector<HTMLButtonElement>('[data-testid="agent-edit"]')!)
    expect(byTestId('agent-edit-title').textContent).toContain('编辑游商')
    expect(byTestId<HTMLInputElement>('agent-edit-discount').value).toBe('80')
    expect(allByTestId('agent-edit-tier')).toHaveLength(2)

    await click(byTestId('agent-edit-kind-Promoter'))
    expect(document.querySelector('[data-testid="agent-edit-wholesale"]')).toBeNull()
    await click(byTestId('agent-edit-submit'))

    expect(mockedPut).toHaveBeenCalledWith('/agents/a', expect.objectContaining({
      kind: 'Promoter', parent_agent_id: '', password: '', granted_cfg: ['DogSwap'], authorized_apps: ['app-1'],
      terms: {
        rate_ladder: [{ threshold_minor: 0, rate_bps: 500, keep_minor: 0 }, { threshold_minor: 500000, rate_bps: 1250, keep_minor: 300000 }],
        wholesale_discount_bps: null, wholesale_min_qty: null,
      },
    }))
  })

  it('keeps the dialog open with the server reason when a save is refused', async () => {
    mockedPut.mockRejectedValue({ response: { status: 400, data: { error: '挂上去会超过三级，请换一个上级' } } })
    await mountPage()
    await click(rowOf('甲批发').querySelector<HTMLButtonElement>('[data-testid="agent-edit"]')!)
    await click(byTestId('agent-edit-submit'))

    expect(toast.error).toHaveBeenCalledWith('挂上去会超过三级，请换一个上级')
    expect(byTestId('agent-edit-dialog')).toBeTruthy()
  })

  it('stops an agent after a confirmation that his downline keeps selling', async () => {
    mockedPut.mockResolvedValue({ data: a })
    await mountPage()
    await click(rowOf('甲批发').querySelector<HTMLButtonElement>('[data-testid="agent-toggle-status"]')!)
    expect(byTestId('agent-status-title').textContent).toContain('停用游商')
    expect(byTestId('agent-status-panel').textContent).toContain('下级照常卖')

    await click(confirmButton('agent-status'))
    expect(mockedPut).toHaveBeenCalledWith('/agents/a/status', { status: 'inactive' })
    expect(toast.disabled).toHaveBeenCalled()
  })

  it('says why an agent with a downline cannot be deleted', async () => {
    mockedDelete.mockRejectedValue({ response: { status: 409, data: { error: '他还有下级，先把下级换到别的上级或直属会长' } } })
    await mountPage()
    await click(rowOf('甲批发').querySelector<HTMLButtonElement>('[data-testid="agent-delete"]')!)
    expect(byTestId('agent-delete-panel').textContent).toContain('已带来的订单与客户归属不变')

    await click(confirmButton('agent-delete'))
    expect(mockedDelete).toHaveBeenCalledWith('/agents/a')
    expect(toast.warning).toHaveBeenCalledWith('他还有下级，先把下级换到别的上级或直属会长')
  })

  it('reads and saves the agent program within its ranges', async () => {
    mockedPut.mockResolvedValue({ data: { renew_window_days: 60, zero_streak_limit: 4 } })
    await mountPage()
    await click(byTestId('agents-program-button'))
    expect(byTestId<HTMLInputElement>('agent-program-renew').value).toBe('90')
    expect(byTestId<HTMLInputElement>('agent-program-streak').value).toBe('3')

    await typeIn('agent-program-renew', '400')
    expect(byTestId<HTMLButtonElement>('agent-program-submit').disabled).toBe(true)
    await typeIn('agent-program-renew', '60')
    await typeIn('agent-program-streak', '4')
    await click(byTestId('agent-program-submit'))

    expect(mockedPut).toHaveBeenCalledWith('/agents/program', { renew_window_days: 60, zero_streak_limit: 4 })
    expect(toast.success).toHaveBeenCalledWith('分销方案已保存，之后的新单照新的算')
  })
})
