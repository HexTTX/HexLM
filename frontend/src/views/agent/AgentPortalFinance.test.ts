import type { AxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { CommissionView, PayoutRecord } from '@/types/commission'
import type { LedgerEntry } from '@/types/salesLedger'
import AgentPortalCommissions from './AgentPortalCommissions.vue'
import AgentPortalSales from './AgentPortalSales.vue'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn() }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
const route = vi.hoisted(() => ({ query: {} as Record<string, string> }))
const routerMocks = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRouter: () => routerMocks, useRoute: () => route }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn() } }))
vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return { ...actual, useDebounceFn: (fn: () => void) => fn }
})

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

const own: CommissionView = {
  commission_id: 'cm-1', purchase_id: 'pu-1', order_code: 'tme8jf7b', app_id: 'app-1', app_name: '绘图工坊', item_words: '月卡 · 30 天',
  order_amount_minor: 2990, agent_id: '', agent_name: '', tier: 'Seller', clawback: false, amount_minor: 151, status: 'Locked',
  accrued_at: '2026-10-03T12:00:00+08:00', settlable_at: '2026-11-02T12:00:00+08:00', settled_at: null, payout_ref: '',
}
const downline: CommissionView = {
  ...own, commission_id: 'cm-2', purchase_id: '', order_code: '', item_words: '', order_amount_minor: 0, tier: 'Upline1', amount_minor: 89,
  status: 'Settled', settled_at: '2026-11-03T10:00:00+08:00', payout_ref: 'BANK-11',
}
const payout: PayoutRecord = { payout_ref: 'BANK-11', count: 2, amount_minor: 240, settled_at: '2026-11-03T10:00:00+08:00' }
const receipt: LedgerEntry = {
  kind: 'receipt', at: '2026-10-03T04:07:00+08:00', amount_minor: 2990, currency: 'CNY', purchase_id: 'pu-1', order_code: 'tme8jf7b', app_id: 'app-1',
  app_name: '绘图工坊', source: 'shop', item_words: '月卡 · 30 天', pay_channel: '', wallet: '', merchant_name: '', offline: false, out_trade_no: '',
  platform_txn_id: '', ask_id: '', out_refund_no: '', refund_reason: '', agent_id: '', agent_name: '', payout_ref: '', payout_count: 0,
}

function respond() {
  mockedGet.mockImplementation(async (url: string, config?: AxiosRequestConfig) => {
    if (url === '/agent/commissions') return { data: { items: [own, downline], total: 2, summary: { locked_minor: 151, due_minor: 0, paid_minor: 240 } } }
    if (url === '/agent/commissions/payouts') return { data: { items: [payout], total: 1 } }
    if (url === '/agent/ledger/sales') {
      const params = config?.params ?? {}
      return { data: {
        items: [receipt], total: 1, from: String(params.from ?? '2026-10-01'), to: String(params.to ?? '2026-10-31'),
        summary: { receipt_count: 1, receipt_minor: 2990, refund_count: 0, refund_minor: 0, commission_count: 0, commission_minor: 0, net_minor: 2990 },
      } }
    }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage(component: typeof AgentPortalSales | typeof AgentPortalCommissions) {
  const wrapper = mount(component, { attachTo: document.body, global: { stubs: { CompactDesktopRefreshButton: true } } })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function lastParams(url: string) {
  const calls = mockedGet.mock.calls.filter(call => call[0] === url)
  return (calls[calls.length - 1]![1] as { params: Record<string, unknown> }).params
}

describe('agent portal finance', () => {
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

  it('shows the agent his totals and his share of a downline sale without the sale', async () => {
    const wrapper = await mountPage(AgentPortalCommissions)

    expect(wrapper.get('[data-testid="agent-commissions-locked"]').text()).toBe('¥1.51')
    expect(wrapper.get('[data-testid="agent-commissions-paid"]').text()).toBe('¥2.40')
    const labels = wrapper.findAll('[data-testid^="agent-commissions-tab-"]').map(item => item.text())
    expect(labels).toEqual(['佣金明细', '打款记录'])
    const rows = wrapper.findAll('[data-testid="commission-row"]')
    expect(rows[0]!.get('[data-testid="commission-title"]').text()).toBe('本人卖出')
    expect(rows[0]!.get('[data-testid="commission-order"]').text()).toBe('tme8jf7b')
    expect(rows[1]!.get('[data-testid="commission-title"]').text()).toBe('下级卖出')
    expect(rows[1]!.find('[data-testid="commission-order"]').exists()).toBe(false)
    expect(rows[1]!.get('[data-testid="commission-app"]').text()).toBe('绘图工坊')
    expect(wrapper.find('[data-testid="commission-open"]').exists()).toBe(false)

    await wrapper.get('[data-testid="agent-commissions-status-settled"]').trigger('click')
    await flushPromises()
    expect(lastParams('/agent/commissions')).toEqual({ status: 'settled', q: undefined, page: 1, page_size: 15 })

    await wrapper.get('[data-testid="agent-commissions-tab-payouts"]').trigger('click')
    await flushPromises()
    expect(routerMocks.replace).toHaveBeenLastCalledWith({ query: { tab: 'payouts' } })
    const payoutRow = wrapper.get('[data-testid="payout-record-row"]')
    expect(payoutRow.get('[data-testid="payout-record-title"]').text()).toBe('佣金打款')
    expect(payoutRow.get('[data-testid="payout-record-ref"]').text()).toBe('BANK-11')
    expect(payoutRow.find('[data-testid="payout-record-by"]').exists()).toBe(false)
    expect(payoutRow.find('[data-testid="payout-record-open"]').exists()).toBe(false)
  })

  it('lists the agent his own sales on the selected line, a month at a time, opening nothing', async () => {
    useAppStore().currentAppId = 'app-1'
    const wrapper = await mountPage(AgentPortalSales)

    expect(lastParams('/agent/ledger/sales')).toEqual({ app_id: 'app-1', from: undefined, to: undefined, kind: undefined, q: undefined, page: 1, page_size: 15 })
    expect(wrapper.get('[data-testid="ledger-summary-receipts"]').text()).toBe('¥29.90')
    expect(wrapper.find('[data-testid="ledger-summary-commissions"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="ledger-custom-range"]').exists()).toBe(false)
    const row = wrapper.get('[data-testid="ledger-row"]')
    expect(row.get('[data-testid="ledger-order"]').text()).toBe('tme8jf7b')
    expect(row.get('[data-testid="ledger-source"]').text()).toBe('网店')
    expect(row.find('[data-testid="ledger-channel"]').exists()).toBe(false)
    expect(row.find('[data-testid="ledger-open"]').exists()).toBe(false)

    await wrapper.get('[data-testid="ledger-previous-month"]').trigger('click')
    await flushPromises()
    expect(lastParams('/agent/ledger/sales')).toMatchObject({ from: '2026-09-01', to: '2026-09-30' })
    await wrapper.get('[data-testid="agent-sales-kind-refund"]').trigger('click')
    await flushPromises()
    expect(lastParams('/agent/ledger/sales')).toMatchObject({ kind: 'refund', page: 1 })
    expect(wrapper.find('[data-testid="agent-sales-kind-commission"]').exists()).toBe(false)
  })

  it('asks for a line when the agent has none', async () => {
    useAppStore().currentAppId = null
    const wrapper = await mountPage(AgentPortalSales)
    expect(wrapper.get('[data-testid="agent-sales-no-lines"]').text()).toContain('还没有授权的软件线')
    expect(mockedGet).not.toHaveBeenCalled()
  })
})
