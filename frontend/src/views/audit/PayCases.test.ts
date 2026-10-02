import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import type { PayCase, ReconProgress } from '@/types/payCase'
import PayCases from './PayCases.vue'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn() }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn() } }))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)

const mismatch: PayCase = {
  pay_case_id: 'case-1', kind: 'AmountMismatch', found_by: 'Callback', status: 'Open',
  merchant_config_id: 'mc-Wech-at01', merchant_name: '主商户', pay_channel: 'WeChat', merchant_id: '1900000001',
  app_id: 'app-1', app_name: '绘图工坊', purchase_id: 'pu1', display_code: 'K7M2Q9XA', purchase_status: 'Created',
  local_amount_minor: 3000, remote_amount_minor: 1, out_trade_no: 'pt8xQ2hVd3Gm1kPzRa', platform_txn_id: '4200001',
  pay_started_at: '2026-10-02T06:41:00+08:00', paid_at: null, detail: '本地 3000 分，渠道 1 分',
  found_at: '2026-10-02T06:42:00+08:00', resolution: '', resolved_by_name: '', resolved_at: null,
}
const missing: PayCase = {
  ...mismatch, pay_case_id: 'case-2', kind: 'LocalMissing', found_by: 'Recon', app_id: '', app_name: '', purchase_id: '',
  display_code: '', purchase_status: '', local_amount_minor: null, remote_amount_minor: 1200, out_trade_no: 'pt3kNotOurs',
}
const resolved: PayCase = {
  ...missing, pay_case_id: 'case-3', status: 'Resolved', resolution: '商户后台原路退了', resolved_by_name: '会长甲',
  resolved_at: '2026-10-02T09:00:00+08:00',
}
const progress: ReconProgress[] = [
  { merchant_config_id: 'mc-1', name: '主商户', pay_channel: 'WeChat', wallet: 'WeChat', reconciled: true, done_through: '2026-10-01', failed_date: '', failed_reason: '', failed_attempts: 0 },
  { merchant_config_id: 'mc-2', name: '备用', pay_channel: 'Alipay', wallet: 'Alipay', reconciled: true, done_through: '2026-09-29', failed_date: '2026-09-30', failed_reason: '渠道没有答应', failed_attempts: 2 },
  { merchant_config_id: 'mc-3', name: '扫码', pay_channel: 'Aggregator', wallet: 'WeChat', reconciled: false, done_through: '', failed_date: '', failed_reason: '', failed_attempts: 0 },
]

function respond(items: PayCase[] = [mismatch, missing], total = items.length) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/ledger/recon-runs') return { data: { items: progress } }
    if (url === '/ledger/pay-cases') return { data: { items, total, max_resolution_chars: 200 } }
    throw new Error(`Unexpected GET ${url}`)
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(PayCases, { attachTo: document.body, global: { stubs: { CompactDesktopRefreshButton: true } } })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function byTestId<T extends HTMLElement = HTMLElement>(testId: string) {
  const element = document.querySelector<T>(`[data-testid="${testId}"]`)
  if (!element) throw new Error(`no [data-testid="${testId}"]`)
  return element
}

function lastListParams() {
  const calls = mockedGet.mock.calls.filter(call => call[0] === '/ledger/pay-cases')
  return (calls[calls.length - 1]![1] as { params: Record<string, unknown> }).params
}

describe('PayCases', () => {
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

  it('lists open cases first and shows how far each config reconciled', async () => {
    const wrapper = await mountPage()

    expect(lastListParams()).toEqual({ status: 'Open', kind: undefined, q: undefined, page: 1, page_size: 15 })
    const rows = wrapper.findAll('[data-testid="pay-case-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.get('[data-testid="pay-case-kind"]').text()).toBe('金额不符')
    expect(rows[0]!.get('[data-testid="pay-case-found"]').text()).toContain('回调')
    expect(rows[0]!.get('[data-testid="pay-case-app"]').text()).toBe('绘图工坊')
    expect(rows[0]!.get('[data-testid="pay-case-amount"]').text()).toBe('本地 ¥30.00 / 渠道 ¥0.01')
    expect(rows[1]!.find('[data-testid="pay-case-app"]').exists()).toBe(false)
    expect(rows[1]!.get('[data-testid="pay-case-amount"]').text()).toBe('渠道 ¥12.00')
    expect(rows[0]!.get('[data-testid="pay-case-open"]').text()).toBe('处理')

    const lines = wrapper.findAll('[data-testid="recon-progress-row"]')
    expect(lines.map(line => line.attributes('data-state'))).toEqual(['done', 'failed', 'skipped'])
    expect(lines[0]!.get('[data-testid="recon-progress-done"]').text()).toContain('已对到 10-01')
    expect(lines[1]!.get('[data-testid="recon-progress-failed"]').text()).toContain('09-30 没对完')
    expect(lines[2]!.get('[data-testid="recon-progress-skipped"]').text()).toBe('不对账')
    expect(byTestId('pay-cases-footer-count').textContent).toContain('2')
  })

  it('asks the server again when a filter or the search changes', async () => {
    vi.useFakeTimers()
    try {
      const wrapper = await mountPage()
      await wrapper.get('[data-testid="pay-case-status-Resolved"]').trigger('mousedown')
      await wrapper.get('[data-testid="pay-case-status-Resolved"]').trigger('click')
      await flushPromises()
      expect(lastListParams()).toEqual(expect.objectContaining({ status: 'Resolved', page: 1 }))

      await wrapper.get('#pay-case-search').setValue('  pt8x  ')
      await vi.advanceTimersByTimeAsync(450)
      await flushPromises()
      expect(lastListParams()).toEqual(expect.objectContaining({ status: 'Resolved', q: 'pt8x' }))
    } finally {
      vi.useRealTimers()
    }
  })

  it('tells an empty inbox from a filter that matches nothing', async () => {
    respond([])
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="pay-cases-empty"]').text()).toContain('没有要处理的收款差异')

    await wrapper.get('[data-testid="pay-case-status-all"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="pay-cases-empty-filtered"]').text()).toContain('没有符合条件的差异')
    await wrapper.get('[data-testid="pay-cases-clear-filters"]').trigger('click')
    await flushPromises()
    expect(lastListParams()).toEqual(expect.objectContaining({ status: 'Open' }))
  })

  it('resolves an open case with a conclusion and reloads the list', async () => {
    const wrapper = await mountPage()
    mockedPost.mockResolvedValue({ data: { ...mismatch, status: 'Resolved' } })
    await wrapper.findAll('[data-testid="pay-case-open"]')[0]!.trigger('click')
    await flushPromises()

    const dialog = byTestId('pay-case-dialog')
    expect(dialog.textContent).toContain('结案只记结论，不改这一单的状态')
    expect(byTestId('pay-case-dialog-order').textContent).toBe('pt8xQ2hVd3Gm1kPzRa')
    expect(byTestId('pay-case-dialog-display-code').textContent).toBe('K7M2Q9XA')
    expect(byTestId('pay-case-dialog-status').textContent).toBe('待支付')
    expect(byTestId('pay-case-dialog-hint').textContent).toContain('两边金额对不上')
    const resolveButton = byTestId<HTMLButtonElement>('pay-case-resolve')
    expect(resolveButton.disabled).toBe(true)

    const textarea = byTestId<HTMLTextAreaElement>('pay-case-resolution')
    textarea.value = '  商户后台原路退了  '
    textarea.dispatchEvent(new Event('input'))
    await flushPromises()
    expect(resolveButton.disabled).toBe(false)
    resolveButton.click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/ledger/pay-cases/case-1/resolve', { resolution: '商户后台原路退了' })
    expect(toast.success).toHaveBeenCalledWith('已结案')
    expect(document.querySelector('[data-testid="pay-case-dialog"]')).toBeNull()
  })

  it('reports a case someone else resolved first and refreshes', async () => {
    const wrapper = await mountPage()
    mockedPost.mockRejectedValue({ response: { status: 409, data: { error: '这一条已经结案' } } })
    await wrapper.findAll('[data-testid="pay-case-open"]')[0]!.trigger('click')
    await flushPromises()
    const textarea = byTestId<HTMLTextAreaElement>('pay-case-resolution')
    textarea.value = '核过了'
    textarea.dispatchEvent(new Event('input'))
    await flushPromises()
    byTestId<HTMLButtonElement>('pay-case-resolve').click()
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('这一条已经结案')
    expect(document.querySelector('[data-testid="pay-case-dialog"]')).toBeNull()
  })

  it('shows a resolved case read-only with who resolved it', async () => {
    respond([resolved])
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="pay-case-open"]').text()).toBe('查看')
    await wrapper.get('[data-testid="pay-case-open"]').trigger('click')
    await flushPromises()

    expect(document.querySelector('[data-testid="pay-case-resolution"]')).toBeNull()
    expect(byTestId('pay-case-dialog-no-local').textContent).toContain('本地没有这一单')
    expect(byTestId('pay-case-dialog-resolution-text').textContent).toBe('商户后台原路退了')
    expect(byTestId('pay-case-dialog-resolved-by').textContent).toContain('会长甲')
    expect(document.querySelector('[data-testid="pay-case-resolve"]')).toBeNull()
  })

  it('refunds a stuck order the way it came, confirmed with the order number', async () => {
    const stuck: PayCase = { ...mismatch, pay_case_id: 'case-9', kind: 'FulfillStuck', purchase_status: 'Paid' }
    respond([stuck])
    const wrapper = await mountPage()
    expect(wrapper.find('[data-testid="pay-case-refund"]').exists()).toBe(false)
    await wrapper.get('[data-testid="pay-case-open"]').trigger('click')
    await flushPromises()

    expect(byTestId('pay-case-refund').textContent).toContain('原路退款')
    byTestId<HTMLButtonElement>('pay-case-refund').click()
    await flushPromises()
    expect(byTestId<HTMLTextAreaElement>('pay-case-refund-reason').value).toBe('履约受阻，原路退款')
    const actions = byTestId('pay-case-refund-confirm-actions').querySelectorAll<HTMLButtonElement>('button')
    const confirm = actions[actions.length - 1]!
    expect(confirm.disabled).toBe(true)
    const code = byTestId<HTMLInputElement>('pay-case-refund-code')
    code.value = 'K7M2Q9XA'
    code.dispatchEvent(new Event('input'))
    await flushPromises()
    mockedPost.mockResolvedValue({ data: { status: 'Refunding' } })
    confirm.click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/refunds', { pay_case_id: 'case-9', reason: '履约受阻，原路退款', confirm: 'K7M2Q9XA' })
    expect(toast.success).toHaveBeenCalledWith('已提交渠道，退成后自动结案')
    expect(document.querySelector('[data-testid="pay-case-dialog"]')).toBeNull()
  })

  it('records a refund made at the merchant console', async () => {
    respond([{ ...mismatch, pay_case_id: 'case-8', kind: 'RefundMissing', purchase_status: 'Fulfilled' }])
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="pay-case-open"]').trigger('click')
    await flushPromises()
    expect(byTestId('pay-case-refund').textContent).toContain('补记已退')
    byTestId<HTMLButtonElement>('pay-case-refund').click()
    await flushPromises()
    expect(document.querySelector('[data-testid="pay-case-refund-reason"]')).toBeNull()
    const code = byTestId<HTMLInputElement>('pay-case-refund-code')
    code.value = 'K7M2Q9XA'
    code.dispatchEvent(new Event('input'))
    await flushPromises()
    mockedPost.mockResolvedValue({ data: { status: 'Refunded' } })
    const actions = byTestId('pay-case-refund-confirm-actions').querySelectorAll<HTMLButtonElement>('button')
    actions[actions.length - 1]!.click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/refunds/recorded', { pay_case_id: 'case-8', confirm: 'K7M2Q9XA' })
    expect(toast.success).toHaveBeenCalledWith('已补记退款，这条差异已结案')
  })

  it('shows an error card when the cases cannot be read', async () => {
    mockedGet.mockImplementation(async (url: string) => {
      if (url === '/ledger/recon-runs') return { data: { items: progress } }
      throw { response: { status: 500, data: { error: '数据库不可用' } } }
    })
    const wrapper = await mountPage()
    expect(wrapper.text()).toContain('收款差异暂时不可用')
  })
})
