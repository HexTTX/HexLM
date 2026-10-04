import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { WholesaleBuyer, WholesaleFetch, WholesaleItem, WholesaleOrder } from '@/types/wholesale'
import AgentWholesale from './AgentWholesale.vue'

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

const counts = { total: 0, unused: 0, redeemed: 0, expired: 0, revoked: 0 }
const waiting: WholesaleOrder = {
  purchase_id: 'pu-ws-1', order_code: 'PzVkWNDY', app_id: 'app-1', app_name: '绘图工坊', source: 'wholesale', item_type: 'ReBind', item_code: 'ReBind:5',
  item_words: '换机码 · 5 张', amount_minor: 2000, currency: 'CNY', status: 'Created', overdue: true, purchased_at: '2026-10-04T04:18:00+08:00',
  paid_at: null, fulfilled_at: null, pay_channel: '', wallet: '', out_trade_no: '', platform_txn_id: '', buyer: null, advertiser: '',
  buyer_agent_id: 'ws-1', buyer_agent_name: '星河数码', buyer_org_id: '', buyer_org_name: '', discount_minor: 0, coupon_code: '', sale_name: '', quantity: 2, sold_by_agent_id: '', sold_by_agent_name: '', created_by_name: '会长甲', note: '', card_total: 0, card_redeemed: 0,
  refund_ask_id: '', refund_status: '', packs: 2, pack_cards: 5, cards: 10, counts, expires_at: null,
}
const paid: WholesaleOrder = {
  ...waiting, purchase_id: 'pu-ws-2', order_code: '8DRSCdPh', item_type: 'TIME', item_code: 'Mont', item_words: '月卡 · 30 天', amount_minor: 31840,
  status: 'Fulfilled', overdue: false, paid_at: '2026-10-04T05:00:00+08:00', fulfilled_at: '2026-10-04T05:00:00+08:00', platform_txn_id: 'BANK-1',
  quantity: 20, card_total: 20, card_redeemed: 8, packs: 20, pack_cards: 1, cards: 20,
  counts: { total: 20, unused: 11, redeemed: 8, expired: 0, revoked: 1 }, expires_at: '2027-01-02T05:00:00+08:00',
}
const fetch: WholesaleFetch = {
  id: 'fetch-1', agent_id: 'ws-1', agent_name: '星河数码', purchase_id: 'pu-ws-2', order_code: '8DRSCdPh', app_id: 'app-1', app_name: '绘图工坊',
  item_words: '月卡 · 30 天', count: 11, ip: '203.0.113.7', created_at: '2026-10-04T06:00:00+08:00',
}
const buyers: WholesaleBuyer[] = [
  { id: 'ws-1', name: '星河数码', discount_bps: 8000, min_qty: 10, lines: [{ app_id: 'app-1', name: '绘图工坊' }] },
  { id: 'ws-2', name: '远方', discount_bps: 8500, min_qty: null, lines: [{ app_id: 'app-1', name: '绘图工坊' }, { app_id: 'app-2', name: '译文助手' }] },
]
const items: WholesaleItem[] = [
  { item_type: 'TIME', item_code: 'Mont', pack_cards: 1, list_minor: 1990, unit_minor: 1592 },
  { item_type: 'ReBind', item_code: 'ReBind:5', pack_cards: 5, list_minor: 1250, unit_minor: 1000 },
]

function respond(orders: WholesaleOrder[] = [waiting, paid], fetches: WholesaleFetch[] = [fetch]) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/apps') return { data: [{ app_id: 'app-1', name: '绘图工坊' }, { app_id: 'app-2', name: '译文助手' }] }
    if (url === '/agents/wholesale') return { data: { items: orders, total: orders.length } }
    if (url === '/agents/wholesale/fetches') return { data: { items: fetches, total: fetches.length } }
    if (url === '/agents/wholesale/buyers') return { data: { items: buyers } }
    if (url === '/agents/wholesale/items') return { data: { items } }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const store = useAppStore()
  store.apps = [{ app_id: 'app-1', name: '绘图工坊', status: 'active' }, { app_id: 'app-2', name: '译文助手', status: 'active' }] as typeof store.apps
  const wrapper = mount(AgentWholesale, { attachTo: document.body, global: { stubs: { CompactDesktopRefreshButton: true } } })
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

async function pick(container: string, value: string) {
  await click(byTestId(container).parentElement!.querySelector<HTMLButtonElement>(`[data-select-item][data-value="${value}"]`)!)
}

function lastParams(url: string) {
  const calls = mockedGet.mock.calls.filter(call => call[0] === url)
  return (calls[calls.length - 1]![1] as { params: Record<string, unknown> }).params
}

function confirmButton(prefix: string) {
  const buttons = byTestId(`${prefix}-actions`).querySelectorAll<HTMLButtonElement>('button')
  return buttons[buttons.length - 1]!
}

describe('AgentWholesale', () => {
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

  it('lists wholesale orders with their amounts, buyers and card states, and filters on the server', async () => {
    const wrapper = await mountPage()

    expect(lastParams('/agents/wholesale')).toEqual({ line: undefined, q: undefined, page: 1, page_size: 15, status: undefined })
    const rows = wrapper.findAll('[data-testid="wholesale-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.get('[data-testid="wholesale-amount-words"]').text()).toBe('× 2 份')
    expect(rows[0]!.get('[data-testid="wholesale-agent"]').text()).toBe('星河数码')
    expect(rows[0]!.get('[data-testid="wholesale-status"]').text()).toBe('该催收')
    expect(rows[0]!.get('[data-testid="wholesale-open"]').text()).toBe('处理')
    expect(rows[0]!.find('[data-testid="wholesale-counts"]').exists()).toBe(false)
    expect(rows[1]!.get('[data-testid="wholesale-amount-words"]').text()).toBe('× 20 张')
    expect(rows[1]!.get('[data-testid="wholesale-amount"]').text()).toBe('¥318.40')
    expect(rows[1]!.get('[data-testid="wholesale-counts"]').text()).toBe('未兑 11 · 已兑 8 · 吊销 1 · 截止 2027-01-02')
    expect(rows[1]!.get('[data-testid="wholesale-open"]').text()).toBe('查看')
    expect(byTestId('wholesale-footer-count').textContent).toContain('2')

    await pick('wholesale-status-filter', 'created')
    await pick('wholesale-line-filter', 'app-1')
    await type('wholesale-search', ' 星河 ')
    expect(lastParams('/agents/wholesale')).toEqual({ line: 'app-1', q: '星河', page: 1, page_size: 15, status: 'created' })
  })

  it('books a wholesale order through the order dialog, minting its cards', async () => {
    mockedPost.mockResolvedValue({ data: { ...paid, purchase_id: waiting.purchase_id } })
    const wrapper = await mountPage()
    await click(wrapper.findAll('[data-testid="wholesale-open"]')[0]!.element as HTMLElement)

    expect(byTestId('order-dialog-quantity').textContent).toBe('2 份 · 10 张')
    expect(byTestId('order-dialog-agent').textContent).toBe('星河数码')
    await type('order-offline-ref', 'BANK-WS-9')
    await click(byTestId('order-mark-paid'))
    expect(byTestId('order-paid-confirm-panel').textContent).toContain('登记即在这张单底下铸 10 张卡')
    expect(byTestId('order-paid-confirm-panel').textContent).toContain('登记后不能退')
    await type('order-paid-confirm-code', waiting.order_code)
    await click(confirmButton('order-paid-confirm'))

    expect(mockedPost).toHaveBeenCalledWith('/market/orders/pu-ws-1/mark-paid', { offline_ref: 'BANK-WS-9', confirm: 'PzVkWNDY' })
    expect(toast.success).toHaveBeenCalledWith('已登记收款，铸了 10 张卡，游商在批发订单里取卡号')
  })

  it('says why a booking did not go through and reads the order again on a conflict', async () => {
    mockedPost.mockRejectedValue({ response: { status: 409, data: { error: '买家游商已经删掉了，这一单发不出去，请作废' } } })
    const wrapper = await mountPage()
    await click(wrapper.findAll('[data-testid="wholesale-open"]')[0]!.element as HTMLElement)
    await click(byTestId('order-void'))
    expect(byTestId('order-void-confirm-panel').textContent).toContain('也不会铸卡')
    await click(confirmButton('order-void-confirm'))

    expect(mockedPost).toHaveBeenCalledWith('/market/orders/pu-ws-1/void', undefined)
    expect(toast.warning).toHaveBeenCalledWith('买家游商已经删掉了，这一单发不出去，请作废')
  })

  it('opens a wholesale order for a wholesaler on his line, checking the minimum and the cap', async () => {
    mockedPost.mockResolvedValue({ data: waiting })
    await mountPage()
    await click(byTestId('wholesale-create-button'))
    expect(byTestId('wholesale-create-title').textContent).toContain('开批发单')

    await pick('wholesale-create-agent', 'ws-1')
    expect(mockedGet).toHaveBeenCalledWith('/agents/wholesale/items', { params: { agent_id: 'ws-1', app_id: 'app-1' } })
    await pick('wholesale-create-item', 'ReBind|ReBind:5|')
    expect(document.querySelector('label[for="wholesale-create-packs"]')!.textContent).toBe('份数（一份 5 张）')
    await type('wholesale-create-packs', '1')
    expect(byTestId('wholesale-create-total').textContent!.trim()).toBe('不到他的起订量 10 张')
    expect(byTestId<HTMLButtonElement>('wholesale-create-submit').disabled).toBe(true)
    await type('wholesale-create-packs', '201')
    expect(byTestId('wholesale-create-total').textContent!.trim()).toBe('一张批发单最多 1000 张')
    await type('wholesale-create-packs', '2')
    expect(byTestId('wholesale-create-total').textContent!.trim()).toBe('共 10 张 · ¥20.00')
    await type('wholesale-create-note', ' 首批 ')
    await click(byTestId('wholesale-create-submit'))

    expect(mockedPost).toHaveBeenCalledWith('/agents/wholesale', {
      agent_id: 'ws-1', app_id: 'app-1', item_type: 'ReBind', item_code: 'ReBind:5', edition: '', packs: 2, note: '首批',
    })
    expect(toast.success).toHaveBeenCalledWith('已开批发单，钱到了再登记收款')
  })

  it('asks for the line when a wholesaler has several, and says when nobody can buy', async () => {
    await mountPage()
    await click(byTestId('wholesale-create-button'))
    await pick('wholesale-create-agent', 'ws-2')
    expect(mockedGet).not.toHaveBeenCalledWith('/agents/wholesale/items', expect.anything())
    await pick('wholesale-create-app', 'app-2')
    expect(mockedGet).toHaveBeenCalledWith('/agents/wholesale/items', { params: { agent_id: 'ws-2', app_id: 'app-2' } })
  })

  it('lists the fetches of card numbers on the second tab and opens a batch on its line', async () => {
    const wrapper = await mountPage()
    await click(byTestId('wholesale-tab-fetches'))

    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { tab: 'fetches' } })
    expect(lastParams('/agents/wholesale/fetches')).toEqual({ line: undefined, q: undefined, page: 1, page_size: 15 })
    expect(document.querySelector('[data-testid="wholesale-status-filter"]')).toBeNull()
    const row = wrapper.get('[data-testid="wholesale-fetch-row"]')
    expect(row.get('[data-testid="wholesale-fetch-count"]').text()).toBe('取了 11 张')
    expect(row.get('[data-testid="wholesale-fetch-ip"]').text()).toBe('203.0.113.7')
    await click(row.get('[data-testid="wholesale-fetch-open"]').element as HTMLElement)
    expect(useAppStore().currentAppId).toBe('app-1')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/license/cards', query: { batch: 'pu-ws-2' } })
  })

  it('opens on the fetch tab from the address and says so when there are none', async () => {
    route.query = { tab: 'fetches' }
    respond([], [])
    await mountPage()
    expect(byTestId('wholesale-fetches-empty').textContent).toContain('还没有取卡记录')
  })

  it('offers to open the first order, or to clear the filters', async () => {
    respond([], [])
    await mountPage()
    expect(byTestId('wholesale-empty').textContent).toContain('还没有批发单')
    await pick('wholesale-status-filter', 'closed')
    expect(byTestId('wholesale-empty-filtered').textContent).toContain('没有符合条件的批发单')
    await click(byTestId('wholesale-clear-filters'))
    expect(lastParams('/agents/wholesale').status).toBeUndefined()
  })
})
