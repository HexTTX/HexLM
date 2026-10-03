import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { CardRedeemer } from '@/types/cardBatch'
import type { Order } from '@/types/order'
import OrderList from './OrderList.vue'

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
const mockedPost = vi.mocked(api.post)

const base: Order = {
  purchase_id: 'pu-store', order_code: 'tme8jf7b', app_id: 'app-1', app_name: '绘图工坊', source: 'shop', item_type: 'TIME', item_code: 'Mont',
  item_words: '专业版 · 月卡 · 30 天', amount_minor: 2990, currency: 'CNY', status: 'Fulfilled', overdue: false,
  purchased_at: '2026-10-03T04:00:00+08:00', paid_at: '2026-10-03T04:07:00+08:00', fulfilled_at: '2026-10-03T04:07:00+08:00',
  pay_channel: 'Aggregator', wallet: 'WeChat', out_trade_no: 'ptAbc', platform_txn_id: '4200001', buyer: null, advertiser: '', buyer_agent_id: '', buyer_agent_name: '', quantity: 0,
  sold_by_agent_id: '', sold_by_agent_name: '',
  created_by_name: '', note: '', card_total: 1, card_redeemed: 0, refund_ask_id: '', refund_status: '',
}
const alice: CardRedeemer = { id: 'eu-1', mode: 'account', user_name: 'lin_xiao', email_masked: 'li***@example.com', phone_masked: '', dog_serial: null }
const direct: Order = {
  ...base, purchase_id: 'pu-direct', order_code: 'ZxCtQmGm', source: 'direct', item_words: '月卡 · 30 天', amount_minor: 1990, status: 'Created',
  overdue: true, paid_at: null, fulfilled_at: null, pay_channel: '', wallet: '', out_trade_no: '', platform_txn_id: '', buyer: alice,
  created_by_name: '会长甲', note: '线下转账，月底前付', card_total: 0,
}
const ad: Order = {
  ...direct, purchase_id: 'pu-ad', order_code: 'oLvBjFVr', item_type: 'BizAd', item_code: 'Ad:30', item_words: '企业广告 · 30 天',
  amount_minor: 50000, status: 'Fulfilled', overdue: false, buyer: null, advertiser: '星辰传媒', note: '首页横幅', platform_txn_id: 'VERIFY-7F-003',
  paid_at: '2026-10-03T15:30:00+08:00', fulfilled_at: '2026-10-03T15:30:00+08:00',
}

function respond(items: Order[] = [base, direct, ad]) {
  mockedGet.mockImplementation(async (url: string, config?: { params?: Record<string, unknown> }) => {
    if (url === '/apps') return { data: [{ app_id: 'app-1', name: '绘图工坊' }, { app_id: 'app-2', name: '译文助手' }] }
    if (url === '/market/orders') return { data: { items, total: items.length } }
    if (url === '/market/orders/items') {
      return { data: { items: [
        { item_type: 'TIME', item_code: 'Mont', amount_minor: 1990, features: [] },
        { item_type: 'TIME', item_code: 'Mont', edition: 'pro', edition_name: '专业版', amount_minor: 2990, features: [] },
        { item_type: 'BizAd', item_code: 'Ad:30', amount_minor: 50000, features: [] },
      ] } }
    }
    if (url === '/market/orders/buyers') return { data: { items: config?.params?.q === 'lin' ? [alice] : [] } }
    if (url.startsWith('/market/orders/')) return { data: items.find(item => url.endsWith(item.purchase_id)) }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const store = useAppStore()
  store.apps = [{ app_id: 'app-1', name: '绘图工坊', status: 'active' }, { app_id: 'app-2', name: '译文助手', status: 'active' }] as typeof store.apps
  store.setCurrentApp('app-2')
  const wrapper = mount(OrderList, { attachTo: document.body, global: { stubs: { CompactDesktopRefreshButton: true } } })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function byTestId<T extends HTMLElement = HTMLElement>(testId: string) {
  const element = document.querySelector<T>(`[data-testid="${testId}"]`)
  if (!element) throw new Error(`no [data-testid="${testId}"]`)
  return element
}

async function type(testId: string, value: string) {
  const input = byTestId<HTMLInputElement | HTMLTextAreaElement>(testId)
  input.value = value
  input.dispatchEvent(new Event('input'))
  await flushPromises()
}

async function pick(container: string, value: string) {
  byTestId(container).parentElement!.querySelector<HTMLButtonElement>(`[data-select-item][data-value="${value}"]`)!.click()
  await flushPromises()
}

// The confirm dialog's own button: the last one in its actions row.
function confirmButton(prefix: string) {
  const buttons = byTestId(`${prefix}-actions`).querySelectorAll<HTMLButtonElement>('button')
  return buttons[buttons.length - 1]!
}

function lastListParams() {
  const calls = mockedGet.mock.calls.filter(call => call[0] === '/market/orders')
  return (calls[calls.length - 1]![1] as { params: Record<string, unknown> }).params
}

describe('OrderList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    respond()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.useRealTimers()
  })

  it('lists every entry across lines, flags console orders overdue for their money and filters on the server', async () => {
    const wrapper = await mountPage()

    expect(lastListParams()).toEqual({ status: undefined, channel: undefined, line: undefined, q: undefined, page: 1, page_size: 15 })
    const rows = wrapper.findAll('[data-testid="order-row"]')
    expect(rows).toHaveLength(3)
    expect(rows[0]!.get('[data-testid="order-item"]').text()).toBe('专业版 · 月卡 · 30 天')
    expect(rows[0]!.get('[data-testid="order-amount"]').text()).toBe('¥29.90')
    expect(rows[0]!.get('[data-testid="order-source"]').text()).toBe('商城')
    expect(rows[0]!.get('[data-testid="order-status"]').text()).toBe('已履约')
    expect(rows[0]!.find('[data-testid="order-buyer"]').exists()).toBe(false)
    expect(rows[0]!.get('[data-testid="order-open"]').text()).toBe('查看')
    expect(rows[1]!.get('[data-testid="order-status"]').text()).toBe('该催收')
    expect(rows[1]!.get('[data-testid="order-buyer"]').text()).toBe('lin_xiao')
    expect(rows[1]!.get('[data-testid="order-open"]').text()).toBe('处理')
    expect(rows[2]!.get('[data-testid="order-buyer"]').text()).toBe('星辰传媒')
    expect(byTestId('orders-footer-count').textContent).toContain('3')

    await wrapper.get('[data-testid="order-status-created"]').trigger('click')
    await flushPromises()
    await pick('order-source-filter', 'direct')
    await pick('order-line-filter', 'app-1')
    expect(lastListParams()).toEqual({ status: 'created', channel: 'direct', line: 'app-1', q: undefined, page: 1, page_size: 15 })
  })

  it('names the agent an order is recorded for in the row and in the buyer facts', async () => {
    const inApp: Order = { ...base, purchase_id: 'pu-in-app', source: 'in_app', buyer: alice, sold_by_agent_id: 'ag-1', sold_by_agent_name: '星河数码' }
    respond([base, inApp])
    const wrapper = await mountPage()

    const rows = wrapper.findAll('[data-testid="order-row"]')
    expect(rows[0]!.find('[data-testid="order-sold-by"]').exists()).toBe(false)
    expect(rows[1]!.get('[data-testid="order-buyer"]').text()).toBe('lin_xiao')
    expect(rows[1]!.get('[data-testid="order-sold-by"]').text()).toBe('游商 星河数码')

    await rows[1]!.get('[data-testid="order-open"]').trigger('click')
    await flushPromises()
    expect(byTestId('order-dialog-buyer').textContent).toBe('lin_xiao')
    expect(byTestId('order-dialog-buyer-facts').textContent).toContain('记给游商')
    expect(byTestId('order-dialog-sold-by').textContent).toBe('星河数码')
  })

  it('offers to clear the filters when nothing matches, and says so plainly when there are no orders', async () => {
    respond([])
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="orders-empty"]').text()).toContain('还没有订单')

    await pick('order-source-filter', 'wholesale')
    expect(wrapper.get('[data-testid="orders-empty-filtered"]').text()).toContain('没有符合条件的订单')
    await wrapper.get('[data-testid="orders-clear-filters"]').trigger('click')
    await flushPromises()
    expect(lastListParams()).toMatchObject({ channel: undefined })
  })

  it('books an offline payment only with a reference and the typed order number, keeping the dialog on a taken reference', async () => {
    const wrapper = await mountPage()
    await wrapper.findAll('[data-testid="order-open"]')[1]!.trigger('click')
    await flushPromises()

    expect(byTestId('order-dialog').textContent).toContain('金额按下单那一刻的价目')
    expect(byTestId('order-dialog-status').textContent).toContain('该催收')
    expect(byTestId('order-dialog-offline-ref').textContent).toBe('还没登记')
    expect(byTestId('order-dialog-buyer').textContent).toBe('lin_xiao')
    expect(byTestId('order-dialog-note').textContent).toBe('线下转账，月底前付')
    expect(byTestId('order-dialog-overdue').textContent).toContain('满一天')
    expect(byTestId<HTMLButtonElement>('order-mark-paid').disabled).toBe(true)

    await type('order-offline-ref', ' BANK-001 ')
    byTestId<HTMLButtonElement>('order-mark-paid').click()
    await flushPromises()
    const confirm = confirmButton('order-paid-confirm')
    expect(confirm.disabled).toBe(true)
    await type('order-paid-confirm-code', 'ZxCtQmGm')
    mockedPost.mockRejectedValueOnce({ response: { status: 409, data: { error: '这个流水号已经登记过' } } })
    confirm.click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/orders/pu-direct/mark-paid', { offline_ref: 'BANK-001', confirm: 'ZxCtQmGm' })
    expect(toast.warning).toHaveBeenCalledWith('这个流水号已经登记过')
    expect(byTestId<HTMLInputElement>('order-offline-ref').value).toBe(' BANK-001 ')

    mockedPost.mockResolvedValueOnce({ data: { ...direct, status: 'Fulfilled', overdue: false, platform_txn_id: 'BANK-002', paid_at: '2026-10-03T16:00:00+08:00' } })
    await type('order-offline-ref', 'BANK-002')
    byTestId<HTMLButtonElement>('order-mark-paid').click()
    await flushPromises()
    await type('order-paid-confirm-code', 'ZxCtQmGm')
    confirmButton('order-paid-confirm').click()
    await flushPromises()

    expect(toast.success).toHaveBeenCalledWith('已登记收款，这一单已履约')
    expect(byTestId('order-dialog-status').textContent).toContain('已履约')
    expect(byTestId('order-dialog-offline-ref').textContent).toBe('BANK-002')
    expect(byTestId('order-refund').textContent).toBe('登记已退')
  })

  it('voids an unpaid console order after a plain confirmation', async () => {
    const wrapper = await mountPage()
    mockedPost.mockResolvedValue({ data: { ...direct, status: 'Closed', overdue: false } })
    await wrapper.findAll('[data-testid="order-open"]')[1]!.trigger('click')
    await flushPromises()
    byTestId<HTMLButtonElement>('order-void').click()
    await flushPromises()

    expect(byTestId('order-void-confirm-dialog').textContent).toContain('作废后转已关闭')
    confirmButton('order-void-confirm').click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/orders/pu-direct/void', undefined)
    expect(toast.success).toHaveBeenCalledWith('已作废，这一单转已关闭')
    expect(document.querySelector('[data-testid="order-dialog"]')).toBeNull()
  })

  it('sends a fulfilled order to the refund page with its number, and opens its card batch on its own line', async () => {
    const wrapper = await mountPage()
    await wrapper.findAll('[data-testid="order-open"]')[0]!.trigger('click')
    await flushPromises()

    expect(byTestId('order-dialog-pay').textContent).toContain('微信')
    expect(byTestId('order-dialog-out-trade-no').textContent).toBe('ptAbc')
    expect(document.querySelector('[data-testid="order-dialog-buyer-facts"]')).toBeNull()
    expect(byTestId('order-dialog-cards').textContent).toContain('共 1 张，已兑 0 张')
    byTestId('order-refund').click()
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/market/refunds', query: { order: 'tme8jf7b' } })

    byTestId('order-dialog-open-batch').click()
    expect(useAppStore().currentAppId).toBe('app-1')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/license/cards', query: { batch: 'pu-store' } })
  })

  it('links an order with a refund under way to that ask instead of offering another refund', async () => {
    respond([{ ...base, refund_ask_id: 'ra7', refund_status: 'Pending' }])
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="order-open"]').trigger('click')
    await flushPromises()

    expect(byTestId('order-dialog-refund').textContent).toContain('待审')
    expect(document.querySelector('[data-testid="order-refund"]')).toBeNull()
    byTestId('order-dialog-open-ask').click()
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/market/refunds', query: { ask: 'ra7' } })
  })

  it('makes a personal console order for an identity found on the line, and an ad order by advertiser name', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    await mountPage()
    byTestId<HTMLButtonElement>('orders-create-button').click()
    await flushPromises()

    expect(mockedGet).toHaveBeenCalledWith('/market/orders/items', { params: { app_id: 'app-2' } })
    await pick('order-create-app', 'app-1')
    expect(mockedGet).toHaveBeenCalledWith('/market/orders/items', { params: { app_id: 'app-1' } })
    const offered = [...byTestId('order-create-item').parentElement!.querySelectorAll('[data-select-item]')].map(item => item.textContent?.trim())
    expect(offered).toEqual(['月卡 · 30 天 · ¥19.90', '专业版 · 月卡 · 30 天 · ¥29.90'])
    expect(byTestId<HTMLButtonElement>('order-create-submit').disabled).toBe(true)

    await type('order-create-keyword', 'lin')
    await vi.advanceTimersByTimeAsync(350)
    await flushPromises()
    expect(mockedGet).toHaveBeenCalledWith('/market/orders/buyers', { params: { app_id: 'app-1', q: 'lin' } })
    expect(document.querySelectorAll('[data-testid="order-create-buyer-option"]')).toHaveLength(1)
    expect(document.querySelector<HTMLInputElement>('[data-testid="order-create-buyer-option"] input')!.checked).toBe(true)
    await pick('order-create-item', 'TIME|Mont|pro')
    await type('order-create-note', '  线下转账  ')
    mockedPost.mockResolvedValue({ data: direct })
    byTestId<HTMLButtonElement>('order-create-submit').click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/orders', {
      app_id: 'app-1', buyer: 'user', end_user_id: 'eu-1', advertiser: '', item_type: 'TIME', item_code: 'Mont', edition: 'pro', note: '线下转账',
    })
    expect(toast.success).toHaveBeenCalledWith('已开单，钱到了再登记收款')
    expect(document.querySelector('[data-testid="order-create-dialog"]')).toBeNull()

    byTestId<HTMLButtonElement>('orders-create-button').click()
    await flushPromises()
    byTestId('order-create-buyer-ad').click()
    await flushPromises()
    const adItems = [...byTestId('order-create-item').parentElement!.querySelectorAll('[data-select-item]')].map(item => item.textContent?.trim())
    expect(adItems).toEqual(['企业广告 · 30 天 · ¥500.00'])
    await type('order-create-advertiser', '星辰传媒')
    await pick('order-create-item', 'BizAd|Ad:30|')
    byTestId<HTMLButtonElement>('order-create-submit').click()
    await flushPromises()

    expect(mockedPost).toHaveBeenLastCalledWith('/market/orders', {
      app_id: 'app-2', buyer: 'ad', end_user_id: '', advertiser: '星辰传媒', item_type: 'BizAd', item_code: 'Ad:30', edition: '', note: '',
    })
  })
})
