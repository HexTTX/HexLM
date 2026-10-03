import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import type { RefundAsk, RefundCandidate } from '@/types/refund'
import RefundList from './RefundList.vue'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn() }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
const route = vi.hoisted(() => ({ query: {} as Record<string, string> }))
const routerMocks = vi.hoisted(() => ({ replace: vi.fn(), push: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => routerMocks }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn() } }))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)

const pending: RefundAsk = {
  ask_id: 'ra1', display_code: 'p92diiRR', origin: 'Buyer', status: 'Pending', reason: '买错版本了', verdict: '',
  submitted_at: '2026-10-03T05:36:28+08:00', created_by_name: '', reviewed_by_name: '', reviewed_at: null, out_refund_no: '',
  fail_reason: '', resolved_at: null, reclaimed_at: null, pay_case_id: '', purchase_id: 'puMXQ', order_code: 'tme8jf7b',
  app_id: 'app-1', app_name: '绘图工坊', channel: 'Store', item_type: 'TIME', item_words: '专业版 · 月卡 · 30 天', amount_minor: 2990,
  currency: 'CNY', pay_channel: 'Aggregator', wallet: 'WeChat', paid_at: '2026-10-03T04:07:00+08:00', purchase_status: 'Fulfilled',
  buyer: null, card_total: 1, card_redeemed: 0,
}
const failed: RefundAsk = { ...pending, ask_id: 'ra2', status: 'Failed', fail_reason: '微信支付商户不存在', out_refund_no: 'rf1', reviewed_by_name: '会长甲' }

function respond(items: RefundAsk[] = [pending], counts = { pending: 1, failed: 0 }) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/apps') return { data: [{ app_id: 'app-1', name: '绘图工坊' }] }
    if (url === '/market/refunds') return { data: { items, total: items.length, counts } }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(RefundList, { attachTo: document.body, global: { stubs: { CompactDesktopRefreshButton: true } } })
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

// The confirm dialog's own button: the last one in its actions row.
function confirmButton(prefix: string) {
  const buttons = byTestId(`${prefix}-actions`).querySelectorAll<HTMLButtonElement>('button')
  return buttons[buttons.length - 1]!
}

function lastListParams() {
  const calls = mockedGet.mock.calls.filter(call => call[0] === '/market/refunds')
  return (calls[calls.length - 1]![1] as { params: Record<string, unknown> }).params
}

describe('RefundList', () => {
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

  it('opens on the pending asks with the counts on the segments', async () => {
    respond([pending], { pending: 3, failed: 2 })
    const wrapper = await mountPage()

    expect(lastListParams()).toEqual({ status: 'pending', line: undefined, q: undefined, page: 1, page_size: 15 })
    expect(wrapper.get('[data-testid="refund-status-pending"]').text()).toBe('待审 3')
    expect(wrapper.get('[data-testid="refund-status-failed"]').text()).toBe('退款失败 2')
    expect(wrapper.get('[data-testid="refund-status-ended"]').text()).toBe('已结束')
    const row = wrapper.get('[data-testid="refund-row"]')
    expect(row.get('[data-testid="refund-item"]').text()).toBe('专业版 · 月卡 · 30 天')
    expect(row.get('[data-testid="refund-amount"]').text()).toBe('¥29.90')
    expect(row.get('[data-testid="refund-origin"]').text()).toBe('买家申请')
    expect(row.get('[data-testid="refund-order"]').text()).toBe('tme8jf7b')
    expect(row.get('[data-testid="refund-status"]').text()).toBe('待审')
    expect(row.get('[data-testid="refund-open"]').text()).toBe('审批')
    expect(byTestId('refunds-footer-count').textContent).toContain('待审')
  })

  it('approves only once the order number is typed, and keeps a refund the channel refused open', async () => {
    const wrapper = await mountPage()
    mockedPost.mockResolvedValue({ data: failed })
    await wrapper.get('[data-testid="refund-open"]').trigger('click')
    await flushPromises()

    expect(byTestId('refund-dialog').textContent).toContain('一条申请退整单')
    expect(byTestId('refund-dialog-reason').textContent).toBe('买错版本了')
    expect(byTestId('refund-dialog-cards').textContent).toBe('共 1 张，已兑 0 张')
    expect(byTestId('refund-dialog-reclaim').textContent).toContain('没兑的卡当场作废')
    expect(byTestId<HTMLButtonElement>('refund-reject').disabled).toBe(true)
    byTestId<HTMLButtonElement>('refund-approve').click()
    await flushPromises()

    const confirm = confirmButton('refund-confirm')
    expect(confirm.disabled).toBe(true)
    await type('refund-confirm-code', 'tme8jf7')
    expect(confirm.disabled).toBe(true)
    await type('refund-confirm-code', 'tme8jf7b')
    expect(confirm.disabled).toBe(false)
    confirm.click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/refunds/ra1/approve', { verdict: '', confirm: 'tme8jf7b' })
    expect(toast.warning).toHaveBeenCalledWith('渠道没有退成，看看渠道的答复再处理')
    expect(byTestId('refund-dialog-fail-reason').textContent).toBe('微信支付商户不存在')
    expect(byTestId('refund-retry')).toBeTruthy()
    expect(byTestId('refund-mark-refunded')).toBeTruthy()
  })

  it('turns an ask down with an answer the buyer sees', async () => {
    const wrapper = await mountPage()
    mockedPost.mockResolvedValue({ data: { ...pending, status: 'Rejected', verdict: '卡已经兑换过了' } })
    await wrapper.get('[data-testid="refund-open"]').trigger('click')
    await flushPromises()
    await type('refund-verdict', '  卡已经兑换过了  ')
    byTestId<HTMLButtonElement>('refund-reject').click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/refunds/ra1/reject', { verdict: '卡已经兑换过了' })
    expect(toast.success).toHaveBeenCalledWith('已驳回')
    expect(document.querySelector('[data-testid="refund-dialog"]')).toBeNull()
  })

  it('handles a failed refund: decline needs a reason, mark refunded needs the order number', async () => {
    respond([failed], { pending: 0, failed: 1 })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="refund-open"]').text()).toBe('处理')
    await wrapper.get('[data-testid="refund-open"]').trigger('click')
    await flushPromises()

    expect(byTestId<HTMLButtonElement>('refund-decline').disabled).toBe(true)
    mockedPost.mockResolvedValue({ data: { ...failed, status: 'Refunded', resolved_at: '2026-10-03T06:00:00+08:00' } })
    byTestId<HTMLButtonElement>('refund-mark-refunded').click()
    await flushPromises()
    expect(byTestId('refund-confirm-title').textContent).toContain('标记已退')
    await type('refund-confirm-code', 'tme8jf7b')
    confirmButton('refund-confirm').click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/refunds/ra2/mark-refunded', { confirm: 'tme8jf7b' })
    expect(toast.success).toHaveBeenCalledWith('已标记为已退')
  })

  it('starts a refund from an order number, listing orders that cannot be refunded with why', async () => {
    const candidates: RefundCandidate[] = [
      { purchase_id: 'pu-done', order_code: 'HoKMgTxk', app_name: '译文助手', channel: 'Store', item_words: '月卡 · 30 天', amount_minor: 1990,
        paid_at: '2026-10-01T10:00:00+08:00', can_refund: false, block: 'under_way', open_ask_id: 'ra9' },
      { purchase_id: 'pu-ok', order_code: 'HoKMgTxk', app_name: '绘图工坊', channel: 'InApp', item_words: '专业版 · 月卡 · 30 天', amount_minor: 2990,
        paid_at: '2026-10-03T04:22:00+08:00', can_refund: true, block: '', open_ask_id: '' },
    ]
    mockedGet.mockImplementation(async (url: string) => {
      if (url === '/market/refunds/orders') return { data: { items: candidates } }
      if (url === '/market/refunds') return { data: { items: [], total: 0, counts: { pending: 0, failed: 0 } } }
      return { data: [] }
    })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="refunds-empty"]').text()).toContain('没有待审的退款申请')
    byTestId<HTMLButtonElement>('refunds-start-button').click()
    await flushPromises()

    await type('refund-start-order', ' HoKMgTxk ')
    byTestId<HTMLButtonElement>('refund-start-search').click()
    await flushPromises()
    expect(mockedGet).toHaveBeenCalledWith('/market/refunds/orders', { params: { order: 'HoKMgTxk' } })
    const rows = document.querySelectorAll('[data-testid="refund-start-candidate"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.textContent).toContain('已有退款申请在处理')
    expect(rows[0]!.querySelector('input')!.disabled).toBe(true)
    expect(rows[1]!.querySelector('input')!.checked).toBe(true)

    expect(byTestId<HTMLButtonElement>('refund-start-submit').disabled).toBe(true)
    await type('refund-start-reason', '用户找客服退款')
    byTestId<HTMLButtonElement>('refund-start-submit').click()
    await flushPromises()
    await type('refund-start-confirm-code', 'HoKMgTxk')
    mockedPost.mockResolvedValue({ data: { ...pending, ask_id: 'ra3', status: 'Refunding', origin: 'Owner' } })
    confirmButton('refund-start-confirm').click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/refunds', { purchase_id: 'pu-ok', reason: '用户找客服退款', confirm: 'HoKMgTxk' })
    expect(toast.success).toHaveBeenCalledWith('已提交渠道，等渠道确认')
    expect(document.querySelector('[data-testid="refund-start-dialog"]')).toBeNull()
  })

  it('opens the start dialog on the order the order page linked, and books a console order as refunded offline', async () => {
    const direct: RefundCandidate = {
      purchase_id: 'pu-direct', order_code: 'ZxCtQmGm', app_name: '绘图工坊', channel: 'Direct', item_words: '月卡 · 30 天', amount_minor: 1990,
      paid_at: '2026-10-03T15:29:44+08:00', can_refund: true, block: '', open_ask_id: '',
    }
    mockedGet.mockImplementation(async (url: string) => {
      if (url === '/market/refunds/orders') return { data: { items: [direct] } }
      if (url === '/market/refunds') return { data: { items: [], total: 0, counts: { pending: 0, failed: 0 } } }
      return { data: [] }
    })
    route.query = { order: 'ZxCtQmGm' }
    await mountPage()

    expect(routerMocks.replace).toHaveBeenCalledWith({ query: {} })
    expect(mockedGet).toHaveBeenCalledWith('/market/refunds/orders', { params: { order: 'ZxCtQmGm' } })
    expect(byTestId<HTMLInputElement>('refund-start-order').value).toBe('ZxCtQmGm')
    expect(byTestId('refund-start-offline').textContent).toContain('线下已退')
    expect(byTestId('refund-start-submit').textContent).toBe('登记已退')
    await type('refund-start-reason', '客户退订，钱已转回')
    byTestId<HTMLButtonElement>('refund-start-submit').click()
    await flushPromises()
    expect(byTestId('refund-start-confirm-title').textContent).toContain('登记已退')
    await type('refund-start-confirm-code', 'ZxCtQmGm')
    mockedPost.mockResolvedValue({ data: { ...pending, ask_id: 'ra4', status: 'Refunded', origin: 'Owner', channel: 'Direct' } })
    confirmButton('refund-start-confirm').click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/refunds', { purchase_id: 'pu-direct', reason: '客户退订，钱已转回', confirm: 'ZxCtQmGm' })
    expect(toast.success).toHaveBeenCalledWith('已登记已退，这一单转已退款')
  })

  it('opens the ask the order page linked', async () => {
    mockedGet.mockImplementation(async (url: string) => {
      if (url === '/market/refunds/ra7') return { data: { ...failed, ask_id: 'ra7' } }
      if (url === '/market/refunds') return { data: { items: [], total: 0, counts: { pending: 0, failed: 0 } } }
      return { data: [] }
    })
    route.query = { ask: 'ra7' }
    await mountPage()

    expect(routerMocks.replace).toHaveBeenCalledWith({ query: {} })
    expect(byTestId('refund-dialog-fail-reason').textContent).toBe('微信支付商户不存在')
  })
})
