import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { CommissionView, PayoutDue, PayoutRecord } from '@/types/commission'
import type { Order } from '@/types/order'
import AgentCommissions from './AgentCommissions.vue'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn() }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
const route = vi.hoisted(() => ({ query: {} as Record<string, string> }))
const routerMocks = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRouter: () => routerMocks, useRoute: () => route }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn() } }))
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
  SelectItem: { props: ['value'], inject: ['pickSelectValue'], template: '<button type="button" data-select-item :data-value="value" @click="pickSelectValue(value)"><slot /></button>' },
  SelectTrigger: { template: '<button type="button" v-bind="$attrs"><slot /></button>' },
  SelectValue: { template: '<span />' },
}))

vi.mock('@/components/ui/tabs', () => ({
  Tabs: defineComponent({
    props: ['modelValue'],
    emits: ['update:modelValue'],
    provide() {
      return { pickTab: (value: string) => this.$emit('update:modelValue', value) }
    },
    template: '<div><slot /></div>',
  }),
  TabsList: { template: '<div v-bind="$attrs"><slot /></div>' },
  TabsTrigger: { props: ['value'], inject: ['pickTab'], template: '<button type="button" v-bind="$attrs" @click="pickTab(value)"><slot /></button>' },
}))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)

const due: PayoutDue = {
  agent_id: 'ag-1', agent_name: '星河数码', agent_kind: 'Promoter', count: 3, amount_minor: 45000, clawback_count: 1, clawback_minor: -1500,
  earliest_at: '2026-08-20T10:00:00+08:00',
}
const locked: CommissionView = {
  commission_id: 'cm-1', purchase_id: 'pu-1', order_code: 'tme8jf7b', app_id: 'app-1', app_name: '绘图工坊', item_words: '月卡 · 30 天',
  order_amount_minor: 2990, agent_id: 'ag-2', agent_name: '李四', tier: 'Upline1', clawback: false, amount_minor: 89, status: 'Locked',
  accrued_at: '2026-10-03T12:00:00+08:00', settlable_at: '2026-11-02T12:00:00+08:00', settled_at: null, payout_ref: '',
}
const clawback: CommissionView = {
  ...locked, commission_id: 'cm-2', agent_id: 'ag-1', agent_name: '星河数码', tier: 'Seller', clawback: true, amount_minor: -151, status: 'Settled',
  settled_at: '2026-11-03T10:00:00+08:00', payout_ref: 'BANK-11',
}
const record: PayoutRecord = {
  agent_id: 'ag-1', agent_name: '星河数码', payout_ref: 'BANK-11', count: 3, amount_minor: 45000, settled_at: '2026-11-03T10:00:00+08:00',
  settled_by: 'owner-1', settled_by_name: '会长甲',
}
const order = { purchase_id: 'pu-1', order_code: 'tme8jf7b', app_id: 'app-1', app_name: '绘图工坊', status: 'Fulfilled' } as Order

function respond(dues: PayoutDue[] = [due]) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/apps') return { data: [{ app_id: 'app-1', name: '绘图工坊' }] }
    if (url === '/agents') return { data: { items: [{ id: 'ag-1', name: '星河数码' }, { id: 'ag-2', name: '李四' }], total: 2 } }
    if (url === '/agents/commissions/queue') return { data: { items: dues, cutoff: '2026-11-01T00:00:00+08:00' } }
    if (url === '/agents/commissions') return { data: { items: [locked, clawback], total: 2 } }
    if (url === '/agents/commissions/payouts') return { data: { items: [record], total: 1 } }
    if (url === '/market/orders/pu-1') return { data: order }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const store = useAppStore()
  store.apps = [{ app_id: 'app-1', name: '绘图工坊', status: 'active' }] as typeof store.apps
  const wrapper = mount(AgentCommissions, {
    attachTo: document.body,
    global: { stubs: { CompactDesktopRefreshButton: true, OrderDialog: { props: ['item'], template: '<div v-if="item" data-testid="order-dialog-stub">{{ item.order_code }}</div>' } } },
  })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function byTestId<T extends HTMLElement = HTMLElement>(testId: string) {
  const element = document.querySelector<T>(`[data-testid="${testId}"]`)
  if (!element) throw new Error(`no [data-testid="${testId}"]`)
  return element
}

async function click(element: HTMLElement) {
  element.click()
  await flushPromises()
}

async function type(testId: string, value: string) {
  const input = byTestId<HTMLInputElement>(testId)
  input.value = value
  input.dispatchEvent(new Event('input'))
  await flushPromises()
}

function lastParams(url: string) {
  const calls = mockedGet.mock.calls.filter(call => call[0] === url)
  return (calls[calls.length - 1]![1] as { params: Record<string, unknown> }).params
}

describe('AgentCommissions', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    route.query = {}
    respond()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
  })

  it('opens on commissions first and switches to the payout queue with its cutoff and a line per agent owed', async () => {
    const wrapper = await mountPage()

    const labels = wrapper.findAll('[data-testid^="commissions-tab-"]').map(item => item.text())
    expect(labels).toEqual(['佣金明细', '打款队列', '打款记录'])
    expect(labels.every(label => label.length === 4)).toBe(true)

    await wrapper.get('[data-testid="commissions-tab-queue"]').trigger('click')
    await flushPromises()
    expect(routerMocks.replace).toHaveBeenLastCalledWith({ query: { tab: 'queue' } })
    expect(wrapper.get('[data-testid="commissions-cutoff"]').text()).toContain('2026-11-01')
    const row = wrapper.get('[data-testid="payout-due-row"]')
    expect(row.get('[data-testid="payout-due-agent"]').text()).toBe('星河数码')
    expect(row.get('[data-testid="payout-due-kind"]').text()).toBe('推广型')
    expect(row.get('[data-testid="payout-due-amount"]').text()).toBe('¥450.00')
    expect(row.get('[data-testid="payout-due-clawback"]').text()).toBe('含扣回 1 笔 −¥15.00')
    expect(byTestId('commissions-footer-count').textContent).toContain('合计 ¥450.00')
  })

  it('marks a payout paid with the reference and the count and total it saw', async () => {
    route.query = { tab: 'queue' }
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="payout-due-mark"]').trigger('click')
    await flushPromises()

    expect(byTestId('payout-mark-dialog').textContent).toContain('标了不能撤')
    expect(byTestId('payout-mark-amount').textContent).toBe('¥450.00（含扣回 −¥15.00）')
    expect(byTestId<HTMLButtonElement>('payout-mark-submit').disabled).toBe(true)
    await type('payout-mark-ref', ' BANK-11 ')

    mockedPost.mockRejectedValueOnce({ status: 409, message: '这一笔变了，已刷新' })
    await click(byTestId('payout-mark-submit'))
    expect(mockedPost).toHaveBeenCalledWith('/agents/commissions/payouts', { agent_id: 'ag-1', payout_ref: 'BANK-11', count: 3, amount_minor: 45000 })
    expect(toast.warning).toHaveBeenCalledWith('这一笔变了，已刷新')
    expect(document.querySelector('[data-testid="payout-mark-dialog"]')).toBeNull()

    respond([])
    mockedPost.mockResolvedValueOnce({ data: {} })
    await wrapper.get('[data-testid="payout-due-mark"]').trigger('click')
    await flushPromises()
    await type('payout-mark-ref', 'BANK-12')
    await click(byTestId('payout-mark-submit'))
    expect(toast.success).toHaveBeenCalledWith('已标打款')
    expect(wrapper.get('[data-testid="commissions-queue-empty"]').text()).toContain('眼下没有待打款的佣金')
  })

  it('lists commissions by the clock with their filters and opens an order read-only', async () => {
    const wrapper = await mountPage()
    const rows = wrapper.findAll('[data-testid="commission-row"]')
    expect(rows[0]!.get('[data-testid="commission-title"]').text()).toBe('李四')
    expect(rows[0]!.get('[data-testid="commission-tier"]').text()).toBe('下级卖出')
    expect(rows[0]!.get('[data-testid="commission-note"]').text()).toBe('到 11-02 可结')
    expect(rows[0]!.get('[data-testid="commission-status"]').text()).toBe('锁定')
    expect(rows[1]!.get('[data-testid="commission-clawback"]').text()).toBe('扣回')
    expect(rows[1]!.get('[data-testid="commission-amount"]').text()).toBe('−¥1.51')
    expect(rows[1]!.get('[data-testid="commission-note"]').text()).toBe('流水号 BANK-11')

    await click(byTestId('commissions-status-select').parentElement!.querySelector<HTMLButtonElement>('[data-select-item][data-value="settlable"]')!)
    await click(byTestId('commissions-agent-filter').parentElement!.querySelector<HTMLButtonElement>('[data-select-item][data-value="ag-2"]')!)
    await type('commissions-search', 'tme8')
    expect(lastParams('/agents/commissions')).toEqual({ status: 'settlable', agent: 'ag-2', line: undefined, q: 'tme8', page: 1, page_size: 15 })

    await wrapper.findAll('[data-testid="commission-open"]')[0]!.trigger('click')
    await flushPromises()
    expect(mockedGet).toHaveBeenCalledWith('/market/orders/pu-1')
    expect(byTestId('order-dialog-stub').textContent).toBe('tme8jf7b')
  })

  it('lists payout marks and leads from one to the commissions it settled', async () => {
    route.query = { tab: 'payouts', q: 'BANK' }
    const wrapper = await mountPage()

    expect(lastParams('/agents/commissions/payouts')).toEqual({ q: 'BANK', page: 1, page_size: 15 })
    const row = wrapper.get('[data-testid="payout-record-row"]')
    expect(row.get('[data-testid="payout-record-ref"]').text()).toBe('BANK-11')
    expect(row.get('[data-testid="payout-record-by"]').text()).toBe('会长甲 标记')

    await row.get('[data-testid="payout-record-open"]').trigger('click')
    await flushPromises()
    expect(routerMocks.replace).toHaveBeenLastCalledWith({ query: { q: 'BANK-11' } })
    expect(lastParams('/agents/commissions')).toMatchObject({ q: 'BANK-11' })
    expect(byTestId<HTMLInputElement>('commissions-search').value).toBe('BANK-11')
  })
})
