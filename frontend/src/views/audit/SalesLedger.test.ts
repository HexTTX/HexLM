import type { AxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { Order } from '@/types/order'
import type { LedgerEntry, LedgerPage } from '@/types/salesLedger'
import SalesLedger from './SalesLedger.vue'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn() }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
const routerMocks = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRouter: () => routerMocks, useRoute: () => ({ query: {} }) }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn() } }))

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

const mockedGet = vi.mocked(api.get)

const receipt: LedgerEntry = {
  kind: 'receipt', at: '2026-10-03T15:29:44+08:00', amount_minor: 1990, currency: 'CNY', purchase_id: 'pu-direct', order_code: 'ZxCtQmGm',
  app_id: 'app-1', app_name: '绘图工坊', source: 'direct', item_words: '月卡 · 30 天', pay_channel: '', wallet: '', merchant_name: '', offline: true,
  out_trade_no: '', platform_txn_id: 'BANK-001', ask_id: '', out_refund_no: '', refund_reason: '',
  agent_id: '', agent_name: '', payout_ref: '', payout_count: 0,
}
const refund: LedgerEntry = {
  ...receipt, kind: 'refund', at: '2026-10-03T15:31:00+08:00', amount_minor: -1990, ask_id: 'ra1', refund_reason: '客户退订，钱已转回',
}
const shop: LedgerEntry = {
  ...receipt, at: '2026-10-03T04:07:00+08:00', amount_minor: 2990, purchase_id: 'pu-shop', order_code: 'tme8jf7b', source: 'shop',
  item_words: '专业版 · 月卡 · 30 天', pay_channel: 'Aggregator', wallet: 'WeChat', merchant_name: '主商户', offline: false, out_trade_no: 'ptAbc',
  platform_txn_id: '42000tme8jf7b',
}
const payout: LedgerEntry = {
  ...receipt, kind: 'commission', at: '2026-10-03T16:00:00+08:00', amount_minor: -150, purchase_id: '', order_code: '', app_id: '', app_name: '',
  item_words: '', platform_txn_id: '', offline: false, agent_id: 'ag-1', agent_name: '星河数码', payout_ref: 'BANK-P-1', payout_count: 2,
}
const summary = { receipt_count: 2, receipt_minor: 4980, refund_count: 1, refund_minor: 1990, commission_count: 1, commission_minor: 150, net_minor: 2840 }
const order: Order = {
  purchase_id: 'pu-shop', order_code: 'tme8jf7b', app_id: 'app-1', app_name: '绘图工坊', source: 'shop', item_type: 'TIME', item_code: 'Mont',
  item_words: '专业版 · 月卡 · 30 天', amount_minor: 2990, currency: 'CNY', status: 'Fulfilled', overdue: false,
  purchased_at: '2026-10-03T04:00:00+08:00', paid_at: '2026-10-03T04:07:00+08:00', fulfilled_at: '2026-10-03T04:07:00+08:00',
  pay_channel: 'Aggregator', wallet: 'WeChat', out_trade_no: 'ptAbc', platform_txn_id: '42000tme8jf7b', buyer: null, advertiser: '', buyer_agent_id: '', buyer_agent_name: '', buyer_org_id: '', buyer_org_name: '', discount_minor: 0, coupon_code: '', sale_name: '', quantity: 0,
  sold_by_agent_id: '', sold_by_agent_name: '',
  created_by_name: '', note: '', card_total: 1, card_redeemed: 0, refund_ask_id: '', refund_status: '',
}

function respond(items: LedgerEntry[] = [refund, receipt, shop]) {
  mockedGet.mockImplementation(async (url: string, config?: AxiosRequestConfig) => {
    if (url === '/apps') return { data: [{ app_id: 'app-1', name: '绘图工坊' }] }
    if (url === '/ledger/sales/merchants') return { data: { items: [{ merchant_config_id: 'mc-1', name: '主商户', pay_channel: 'Aggregator', wallet: 'WeChat' }] } }
    if (url === '/ledger/sales') {
      const params = config?.params ?? {}
      const page: LedgerPage = { items, total: items.length, summary, from: String(params.from ?? '2026-10-01'), to: String(params.to ?? '2026-10-31') }
      return { data: page }
    }
    if (url === '/market/orders/pu-shop') return { data: order }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const store = useAppStore()
  store.apps = [{ app_id: 'app-1', name: '绘图工坊', status: 'active' }] as typeof store.apps
  const wrapper = mount(SalesLedger, { attachTo: document.body, global: { stubs: { CompactDesktopRefreshButton: true } } })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function byTestId<T extends HTMLElement = HTMLElement>(testId: string) {
  const element = document.querySelector<T>(`[data-testid="${testId}"]`)
  if (!element) throw new Error(`no [data-testid="${testId}"]`)
  return element
}

async function pick(container: string, value: string) {
  byTestId(container).parentElement!.querySelector<HTMLButtonElement>(`[data-select-item][data-value="${value}"]`)!.click()
  await flushPromises()
}

async function type(testId: string, value: string) {
  const input = byTestId<HTMLInputElement>(testId)
  input.value = value
  input.dispatchEvent(new Event('input'))
  await flushPromises()
}

function lastListParams() {
  const calls = mockedGet.mock.calls.filter(call => call[0] === '/ledger/sales')
  return (calls[calls.length - 1]![1] as { params: Record<string, unknown> }).params
}

describe('SalesLedger', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    respond()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
  })

  it('opens on the current month with its totals, one row for each sum of money', async () => {
    const wrapper = await mountPage()

    expect(lastListParams()).toEqual({
      from: undefined, to: undefined, kind: undefined, source: undefined, merchant: undefined, line: undefined, q: undefined, page: 1, page_size: 15,
    })
    expect(wrapper.get('[data-testid="ledger-period-words"]').text()).toBe('2026 年 10 月')
    expect(wrapper.get('[data-testid="ledger-next-month"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="ledger-summary-receipts"]').text()).toBe('¥49.80')
    expect(wrapper.get('[data-testid="ledger-summary-refunds"]').text()).toBe('¥19.90')
    expect(wrapper.get('[data-testid="ledger-summary-commissions"]').text()).toBe('¥1.50')
    expect(wrapper.get('[data-testid="ledger-summary-net"]').text()).toBe('¥28.40')
    expect(wrapper.get('[data-testid="ledger-summary"]').text()).toContain('收款 · 2 笔')

    const rows = wrapper.findAll('[data-testid="ledger-row"]')
    expect(rows).toHaveLength(3)
    expect(rows[0]!.get('[data-testid="ledger-kind"]').text()).toBe('退款')
    expect(rows[0]!.get('[data-testid="ledger-amount"]').text()).toBe('−¥19.90')
    expect(rows[0]!.get('[data-testid="ledger-reference"]').text()).toBe('线下已退')
    expect(rows[0]!.get('[data-testid="ledger-reason"]').text()).toBe('客户退订，钱已转回')
    expect(rows[1]!.get('[data-testid="ledger-amount"]').text()).toBe('+¥19.90')
    expect(rows[1]!.get('[data-testid="ledger-channel"]').text()).toBe('线下')
    expect(rows[1]!.get('[data-testid="ledger-reference"]').text()).toBe('BANK-001')
    expect(rows[2]!.get('[data-testid="ledger-source"]').text()).toBe('网店')
    expect(rows[2]!.get('[data-testid="ledger-channel"]').text()).toBe('微信 · 云购聚合')
    expect(byTestId('ledger-footer-count').textContent).toContain('3')
  })

  it('pages a month at a time, back up to the current one', async () => {
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="ledger-previous-month"]').trigger('click')
    await flushPromises()

    expect(lastListParams()).toMatchObject({ from: '2026-09-01', to: '2026-09-30', page: 1 })
    expect(wrapper.get('[data-testid="ledger-period-words"]').text()).toBe('2026 年 9 月')
    expect(wrapper.get('[data-testid="ledger-next-month"]').attributes('disabled')).toBeUndefined()
    await wrapper.get('[data-testid="ledger-next-month"]').trigger('click')
    await flushPromises()
    expect(lastListParams()).toMatchObject({ from: '2026-10-01', to: '2026-10-31' })
  })

  it('filters on the server and offers to clear the filters when nothing matches', async () => {
    const wrapper = await mountPage()
    const merchants = [...byTestId('ledger-merchant-filter').parentElement!.querySelectorAll('[data-select-item]')].map(item => item.textContent?.trim())
    expect(merchants).toEqual(['全部渠道', '主商户（云购聚合）', '线下'])

    respond([])
    await pick('ledger-kind-select', 'refund')
    await pick('ledger-source-filter', 'direct')
    await pick('ledger-merchant-filter', 'offline')
    await pick('ledger-line-filter', 'app-1')
    expect(lastListParams()).toMatchObject({ from: '2026-10-01', to: '2026-10-31', kind: 'refund', source: 'direct', merchant: 'offline', line: 'app-1' })
    expect(wrapper.get('[data-testid="ledger-empty-filtered"]').text()).toContain('没有符合条件的流水')
    await wrapper.get('[data-testid="ledger-clear-filters"]').trigger('click')
    await flushPromises()
    expect(lastListParams()).toMatchObject({ kind: undefined, source: undefined, merchant: undefined, line: undefined })
    expect(wrapper.get('[data-testid="ledger-empty"]').text()).toContain('这一期没有收款与退款')
  })

  it('shows a chosen range and goes back to months', async () => {
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="ledger-custom-range"]').trigger('click')
    await flushPromises()
    expect(byTestId<HTMLInputElement>('ledger-range-from').value).toBe('2026-10-01')

    await type('ledger-range-from', '2026-10-15')
    await type('ledger-range-to', '2026-10-01')
    expect(byTestId('ledger-range-problem').textContent).toContain('截止不能早于起始')
    expect(byTestId<HTMLButtonElement>('ledger-range-apply').disabled).toBe(true)
    await type('ledger-range-from', '2025-01-01')
    await type('ledger-range-to', '2026-10-15')
    expect(byTestId('ledger-range-problem').textContent).toContain('最长 366 天')
    await type('ledger-range-from', '2026-10-01')
    expect(byTestId('ledger-range-problem').textContent).toContain('共 15 天')
    byTestId<HTMLButtonElement>('ledger-range-apply').click()
    await flushPromises()

    expect(lastListParams()).toMatchObject({ from: '2026-10-01', to: '2026-10-15' })
    expect(wrapper.get('[data-testid="ledger-period-words"]').text()).toBe('10-01 至 10-15')
    await wrapper.get('[data-testid="ledger-back-to-months"]').trigger('click')
    await flushPromises()
    expect(lastListParams()).toMatchObject({ from: '2026-10-01', to: '2026-10-31' })
    expect(wrapper.get('[data-testid="ledger-period-words"]').text()).toBe('2026 年 10 月')
  })

  it('exports the current filter as a file, and says why when the server refuses', async () => {
    const createObjectURL = vi.fn(() => 'blob:ledger')
    const revokeObjectURL = vi.fn()
    Object.defineProperty(URL, 'createObjectURL', { configurable: true, value: createObjectURL })
    Object.defineProperty(URL, 'revokeObjectURL', { configurable: true, value: revokeObjectURL })
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    const wrapper = await mountPage()
    await pick('ledger-source-filter', 'shop')

    mockedGet.mockResolvedValueOnce({ data: new TextEncoder().encode('csv').buffer })
    byTestId<HTMLButtonElement>('ledger-export-button').click()
    await flushPromises()
    expect(mockedGet).toHaveBeenLastCalledWith('/ledger/sales/export', {
      params: { from: '2026-10-01', to: '2026-10-31', kind: undefined, source: 'shop', merchant: undefined, line: undefined, q: undefined },
      responseType: 'arraybuffer',
    })
    expect(createObjectURL).toHaveBeenCalledTimes(1)
    expect(click).toHaveBeenCalledTimes(1)
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:ledger')
    expect(toast.success).toHaveBeenCalledWith('已导出销售流水')

    const refused = new TextEncoder().encode(JSON.stringify({ error: '超过一万行，请缩小范围' }))
    mockedGet.mockRejectedValueOnce({ response: { status: 400, data: refused.buffer.slice(refused.byteOffset, refused.byteOffset + refused.byteLength) } })
    await wrapper.get('[data-testid="ledger-mobile-export-button"]').trigger('click')
    await flushPromises()
    expect(toast.error).toHaveBeenCalledWith('超过一万行，请缩小范围')
    click.mockRestore()
  })

  it('shows a commission payout as money out and leads to its record on the commission page', async () => {
    respond([payout, refund])
    const wrapper = await mountPage()

    const row = wrapper.findAll('[data-testid="ledger-row"]')[0]!
    expect(row.attributes('data-kind')).toBe('commission')
    expect(row.get('[data-testid="ledger-kind"]').text()).toBe('佣金')
    expect(row.get('[data-testid="ledger-item"]').text()).toBe('打给 星河数码')
    expect(row.get('[data-testid="ledger-amount"]').text()).toBe('−¥1.50')
    expect(row.get('[data-testid="ledger-reference"]').text()).toBe('BANK-P-1')
    expect(row.get('[data-testid="ledger-payout-count"]').text()).toBe('2 笔')
    expect(row.find('[data-testid="ledger-app"]').exists()).toBe(false)

    await row.get('[data-testid="ledger-open"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/agent/ledger', query: { tab: 'payouts', q: 'BANK-P-1' } })
    expect(mockedGet).not.toHaveBeenCalledWith(expect.stringContaining('/market/orders/'))
  })

  it('opens the order of a row read-only, with its card batch on its own line', async () => {
    const wrapper = await mountPage()
    await wrapper.findAll('[data-testid="ledger-open"]')[2]!.trigger('click')
    await flushPromises()

    expect(byTestId('order-dialog-out-trade-no').textContent).toBe('ptAbc')
    expect(document.querySelector('[data-testid="order-refund"]')).toBeNull()
    expect(document.querySelector('[data-testid="order-mark-paid"]')).toBeNull()
    byTestId('order-dialog-open-batch').click()
    expect(useAppStore().currentAppId).toBe('app-1')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/license/cards', query: { batch: 'pu-shop' } })
  })
})
