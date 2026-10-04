import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { WholesaleOrder, WholesalePriceList } from '@/types/wholesale'
import AgentPortalWholesale from './AgentPortalWholesale.vue'
import AgentPortalWholesalePrices from './AgentPortalWholesalePrices.vue'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn() }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
const routerMocks = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRouter: () => routerMocks, useRoute: () => ({ query: {} }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn() } }))
const clipboard = vi.hoisted(() => ({ copy: vi.fn() }))
vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return { ...actual, useClipboard: () => clipboard }
})

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogContent: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div v-bind="$attrs"><slot /></div>' },
}))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)

const counts = { total: 0, unused: 0, redeemed: 0, expired: 0, revoked: 0 }
const waiting: WholesaleOrder = {
  purchase_id: 'pu-ws-1', order_code: 'PzVkWNDY', app_id: 'app-1', app_name: '绘图工坊', source: 'wholesale', item_type: 'ReBind', item_code: 'ReBind:5',
  item_words: '换机码 · 5 张', amount_minor: 2000, currency: 'CNY', status: 'Created', overdue: false, purchased_at: '2026-10-04T04:18:00+08:00',
  paid_at: null, fulfilled_at: null, pay_channel: '', wallet: '', out_trade_no: '', platform_txn_id: '', buyer: null, advertiser: '',
  buyer_agent_id: 'ws-1', buyer_agent_name: '星河数码', buyer_org_id: '', buyer_org_name: '', discount_minor: 0, coupon_code: '', sale_name: '', quantity: 2, sold_by_agent_id: '', sold_by_agent_name: '', created_by_name: '会长甲', note: '', card_total: 0, card_redeemed: 0,
  refund_ask_id: '', refund_status: '', packs: 2, pack_cards: 5, cards: 10, counts, expires_at: null,
}
const paid: WholesaleOrder = {
  ...waiting, purchase_id: 'pu-ws-2', order_code: '8DRSCdPh', status: 'Fulfilled', card_total: 10, card_redeemed: 2,
  counts: { total: 10, unused: 8, redeemed: 2, expired: 0, revoked: 0 }, expires_at: '2027-01-02T05:00:00+08:00',
}
const prices: WholesalePriceList = {
  discount_bps: 8000, min_qty: 10,
  items: [
    { item_type: 'TIME', item_code: 'Mont', pack_cards: 1, list_minor: 1990, unit_minor: 1592 },
    { item_type: 'ReBind', item_code: 'ReBind:5', pack_cards: 5, list_minor: 1250, unit_minor: 1000 },
  ],
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage(component: typeof AgentPortalWholesale | typeof AgentPortalWholesalePrices, kind = 'Wholesaler') {
  useUserStore().setLogin('agent-token', { id: 'ws-1', username: 'xinghe', role: 'agent', agent_kind: kind })
  const store = useAppStore()
  store.apps = [{ app_id: 'app-1', name: '绘图工坊', status: 'active' }] as typeof store.apps
  store.setCurrentApp('app-1')
  const wrapper = mount(component, { attachTo: document.body, global: { stubs: { CompactDesktopRefreshButton: true } } })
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

describe('agent wholesale pages', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    mockedGet.mockImplementation(async (url: string) => {
      if (url === '/agent/wholesale/orders') return { data: { items: [waiting, paid], total: 2 } }
      if (url === '/agent/wholesale/prices') return { data: prices }
      throw new Error(`Unexpected GET ${url}`)
    })
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
  })

  it('lists his orders on the selected line, naming no buyer, and fetches the numbers of a paid one', async () => {
    mockedPost.mockResolvedValue({ data: { codes: ['AAAAA-BBBBB-CCCCC-DDDDD', 'EEEEE-FFFFF-GGGGG-HHHHH'] } })
    const wrapper = await mountPage(AgentPortalWholesale)

    expect(mockedGet).toHaveBeenCalledWith('/agent/wholesale/orders', { params: { app_id: 'app-1', page: 1, page_size: 15 } })
    const rows = wrapper.findAll('[data-testid="wholesale-row"]')
    expect(rows).toHaveLength(2)
    expect(wrapper.find('[data-testid="wholesale-agent"]').exists()).toBe(false)
    // Nothing to fetch before the payment is booked.
    expect(rows[0]!.find('[data-testid="agent-wholesale-fetch"]').exists()).toBe(false)
    expect(rows[0]!.find('[data-testid="wholesale-open"]').exists()).toBe(false)
    expect(rows[1]!.get('[data-testid="wholesale-counts"]').text()).toBe('未兑 8 · 已兑 2 · 截止 2027-01-02')

    await click(rows[1]!.get('[data-testid="agent-wholesale-fetch"]').element as HTMLElement)
    expect(mockedPost).toHaveBeenCalledWith('/agent/wholesale/orders/pu-ws-2/codes')
    expect(byTestId('wholesale-codes').textContent).toContain('AAAAA-BBBBB-CCCCC-DDDDD')
    expect(byTestId('wholesale-codes-count').textContent).toContain('还能兑换的 2 张')
    await click(byTestId('wholesale-codes-copy'))
    expect(clipboard.copy).toHaveBeenCalledWith('AAAAA-BBBBB-CCCCC-DDDDD\nEEEEE-FFFFF-GGGGG-HHHHH')

    await click(byTestId('wholesale-codes-batch'))
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/agent-portal/cards', query: { batch: 'pu-ws-2' } })
  })

  it('says when a paid order has no card left to give', async () => {
    mockedPost.mockResolvedValue({ data: { codes: [] } })
    const wrapper = await mountPage(AgentPortalWholesale)
    await click(wrapper.get('[data-testid="agent-wholesale-fetch"]').element as HTMLElement)
    expect(byTestId('wholesale-codes-none').textContent).toContain('这张单底下没有还能兑换的卡')
    expect(byTestId<HTMLButtonElement>('wholesale-codes-copy').disabled).toBe(true)
  })

  it('shows a wholesaler his terms and prices, and a promoter that he has none', async () => {
    const wrapper = await mountPage(AgentPortalWholesalePrices)
    expect(mockedGet).toHaveBeenCalledWith('/agent/wholesale/prices', { params: { app_id: 'app-1' } })
    expect(byTestId('agent-prices-terms').textContent).toContain('批发八折 · 起订 10 张')
    const rows = wrapper.findAll('[data-testid="agent-price-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[1]!.get('[data-testid="agent-price-pack"]').text()).toBe('一份 5 张')
    expect(rows[1]!.get('[data-testid="agent-price-unit"]').text()).toBe('¥10.00')
    expect(rows[1]!.get('[data-testid="agent-price-list"]').text()).toBe('行价 ¥12.50')
    mounted.splice(0).forEach(page => page.unmount())

    vi.clearAllMocks()
    await mountPage(AgentPortalWholesalePrices, 'Promoter')
    expect(byTestId('agent-prices-promoter').textContent).toContain('推广型游商没有批发价目')
    expect(mockedGet).not.toHaveBeenCalledWith('/agent/wholesale/prices', expect.anything())
  })

  it('says when the owner set no discount yet', async () => {
    mockedGet.mockResolvedValue({ data: { discount_bps: null, min_qty: null, items: [] } })
    await mountPage(AgentPortalWholesalePrices)
    expect(byTestId('agent-prices-no-discount').textContent).toContain('会长还没给你设批发折扣')
  })
})
