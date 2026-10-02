import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { AxiosError, AxiosHeaders } from 'axios'
import OrderPage from './OrderPage.vue'
import { publicApi } from '@/lib/axios'
import type { AxiosRequestConfig } from 'axios'
import type { StoreOrderView } from '@/types/store'

const routerMocks = vi.hoisted(() => ({
  route: { params: { purchaseId: 'puAbCdEfGh23456789' } as Record<string, string>, query: {} as Record<string, string> },
}))
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }))

vi.mock('vue-router', () => ({ useRoute: () => routerMocks.route }))
vi.mock('@/lib/axios', () => ({ publicApi: { get: vi.fn(), post: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
vi.mock('qrcode', () => ({ default: { toDataURL: vi.fn(async () => 'data:image/png;base64,UVI=') } }))

const mockedGet = vi.mocked(publicApi.get)
const mockedPost = vi.mocked(publicApi.post)

const PURCHASED = '2026-10-03T02:00:00Z'

function orderView(overrides: Partial<StoreOrderView> = {}): StoreOrderView {
  return {
    line_name: '绘图工坊',
    line_icon: '',
    item_type: 'TIME',
    item_code: 'Mont',
    amount_minor: 2990,
    display_code: 'K7M2Q9XA',
    purchased_at: PURCHASED,
    status: 'Created',
    pay_deadline: '2026-10-03T02:15:00Z',
    store_id: 'stOwner7xKp2mQ9wRt',
    ...overrides,
  }
}

function apiError(status: number, code: number, message: string, detail?: Record<string, string>) {
  const headers = new AxiosHeaders()
  return new AxiosError(message, String(status), { headers }, null, { status, statusText: '', headers, config: { headers }, data: { code, message, detail } })
}

const ORDER = '/api/order/puAbCdEfGh23456789'
const orderCalls = () => mockedGet.mock.calls.filter(([url]) => url === ORDER).length

async function mountPage() {
  const wrapper = mount(OrderPage, {
    attachTo: document.body,
    global: { stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } },
  })
  await flushPromises()
  return wrapper
}

describe('OrderPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.setSystemTime(new Date('2026-10-03T02:05:00Z'))
    routerMocks.route.query = {}
    Object.defineProperty(window.navigator, 'userAgent', { value: 'Mozilla/5.0 (Windows NT 10.0) Chrome/128.0', configurable: true })
  })

  afterEach(() => {
    vi.useRealTimers()
    document.body.innerHTML = ''
  })

  it('shows the QR code to scan with the time left, and checks every few seconds', async () => {
    mockedGet.mockResolvedValue({ data: orderView({ pay: { wallet: 'WeChat', kind: 'qr', content: 'weixin://wxpay/pt1', expires_at: '2026-10-03T02:15:00Z' } }) })
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith(ORDER, { headers: undefined })
    expect(wrapper.get('[data-testid="order-status"]').text()).toBe('待支付')
    expect(wrapper.get('[data-testid="order-item"]').text()).toBe('月卡 · 30 天')
    expect(wrapper.get('[data-testid="order-amount"]').text()).toBe('¥29.90')
    expect(wrapper.get('[data-testid="order-code"]').text()).toBe('K7M2Q9XA')
    expect(wrapper.get('[data-testid="order-remaining"]').text()).toContain('10:00')
    expect(wrapper.get('[data-testid="store-qr-image"]').attributes('src')).toBe('data:image/png;base64,UVI=')
    expect(wrapper.get('[data-testid="order-scan-hint"]').text()).toBe('用微信扫一扫')
    expect(wrapper.get('[data-testid="order-switch"]').attributes('href')).toBe('/store/stOwner7xKp2mQ9wRt')
    expect(wrapper.get('[data-testid="order-back"]').attributes('href')).toBe('/store/stOwner7xKp2mQ9wRt')

    await vi.advanceTimersByTimeAsync(3000)
    expect(orderCalls()).toBe(2)
    expect(mockedGet).toHaveBeenLastCalledWith(ORDER)
    mockedGet.mockResolvedValue({ data: orderView({ status: 'Fulfilled', cards: [{ state: 'unused', code: 'ABCDE-FGHJK-MNPQR-STVWX', expires_at: '2026-12-31T04:00:00Z' }] }) })
    await vi.advanceTimersByTimeAsync(3000)
    expect(wrapper.get('[data-testid="order-status"]').text()).toBe('已发卡')
    await vi.advanceTimersByTimeAsync(9000)
    // Issued orders are not checked any more.
    expect(orderCalls()).toBe(3)
  })

  it('lets a waiting order pick a wallet and says when one cannot be used', async () => {
    routerMocks.route.query = { pay: 'unavailable' }
    mockedGet.mockResolvedValue({ data: orderView({ wallets: ['WeChat', 'Alipay'] }) })
    mockedPost.mockRejectedValueOnce(apiError(422, 55, '这种付款方式暂时用不了，换一种再试'))
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="order-pay-error"]').text()).toBe('这种付款方式暂时用不了，换一种再试')
    await wrapper.get('[data-testid="store-wallet-Alipay"]').trigger('click')
    await wrapper.get('[data-testid="order-pay"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenCalledWith('/api/order/puAbCdEfGh23456789/pay', { wallet: 'Alipay', mode: 'scan' }, { headers: undefined })
    expect(wrapper.get('[data-testid="order-pay-error"]').text()).toBe('这种付款方式暂时用不了，换一种再试')
  })

  it('offers only a new order when the channel order never came back', async () => {
    routerMocks.route.query = { pay: 'unavailable' }
    mockedGet.mockResolvedValue({ data: orderView({ pay_lapsed: true }) })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="order-lapsed"]').text()).toContain('请回网店重新下单')
    expect(wrapper.find('[data-testid="order-pay"]').exists()).toBe(false)
    // There is no other wallet to try on this order, so that hint stays away.
    expect(wrapper.find('[data-testid="order-pay-error"]').exists()).toBe(false)
  })

  it('tells a paid order apart from one a person has to finish', async () => {
    mockedGet.mockResolvedValueOnce({ data: orderView({ status: 'Paid' }) })
    expect((await mountPage()).get('[data-testid="order-issuing"]').text()).toBe('已收款，正在发卡')

    mockedGet.mockResolvedValueOnce({ data: orderView({ status: 'Paid', stuck: true }) })
    expect((await mountPage()).get('[data-testid="order-stuck"]').text()).toContain('请记下订单号')
  })

  it('lists the cards, numbers only for those still to redeem', async () => {
    Object.defineProperty(window.navigator, 'clipboard', { configurable: true, value: { writeText: vi.fn(async () => undefined) } })
    mockedGet.mockResolvedValue({ data: orderView({
      status: 'Fulfilled',
      cards: [
        { state: 'unused', code: 'ABCDE-FGHJK-MNPQR-STVWX', expires_at: '2026-12-31T04:00:00Z' },
        { state: 'redeemed', expires_at: '2026-12-31T04:00:00Z' },
        { state: 'revoked', expires_at: '2026-12-31T04:00:00Z' },
      ],
    }) })
    const wrapper = await mountPage()

    expect(wrapper.findAll('[data-testid="order-card-code"]').map(code => code.text())).toEqual(['ABCDE-FGHJK-MNPQR-STVWX'])
    expect(wrapper.findAll('[data-testid="order-card-state"]').map(state => state.text())).toEqual(['已兑换', '已作废'])
    expect(wrapper.get('[data-testid="order-redeem-hint"]').text()).toContain('请在软件里兑换')
    await wrapper.get('[data-testid="order-card-copy"]').trigger('click')
    await flushPromises()
    expect(navigator.clipboard.writeText).toHaveBeenCalledWith('ABCDE-FGHJK-MNPQR-STVWX')
    expect(toast.success).toHaveBeenCalledWith('已复制')
  })

  it('shows closed, refunded and missing orders', async () => {
    mockedGet.mockResolvedValueOnce({ data: orderView({ status: 'Closed' }) })
    const closed = await mountPage()
    expect(closed.get('[data-testid="order-closed"]').text()).toBe('订单已关闭，没有扣款')
    expect(closed.get('[data-testid="order-closed-back"]').attributes('href')).toBe('/store/stOwner7xKp2mQ9wRt')

    mockedGet.mockResolvedValueOnce({ data: orderView({ status: 'Refunded', store_id: undefined }) })
    const refunded = await mountPage()
    expect(refunded.get('[data-testid="order-refunded"]').text()).toBe('这一单已退款，钱已原路退回，卡号已作废')
    expect(refunded.find('[data-testid="order-back"]').exists()).toBe(false)

    mockedGet.mockRejectedValueOnce(apiError(404, 50, '订单不存在，请检查链接'))
    expect((await mountPage()).get('[data-testid="order-error"]').text()).toBe('订单不存在，请检查链接')
  })

  it('asks for a refund within the window and shows how the ask stands', async () => {
    const card = { state: 'unused' as const, code: 'ABCDE-FGHJK-MNPQR-STVWX', expires_at: '2026-12-31T04:00:00Z' }
    mockedGet.mockResolvedValue({ data: orderView({ status: 'Fulfilled', cards: [card], refund: { can_ask: true, window_hours: 24 } }) })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="order-refund-window"]').text()).toBe('付款后 24 小时内可申请')
    expect(wrapper.find('[data-testid="order-refund-ask"]').exists()).toBe(false)
    await wrapper.get('[data-testid="order-refund-open"]').trigger('click')
    await flushPromises()

    const submit = document.querySelector<HTMLButtonElement>('[data-testid="order-refund-submit"]')!
    expect(submit.disabled).toBe(true)
    const input = document.querySelector<HTMLTextAreaElement>('[data-testid="order-refund-input"]')!
    input.value = '  买错版本了  '
    input.dispatchEvent(new Event('input'))
    await flushPromises()
    mockedPost.mockResolvedValueOnce({ data: { display_code: 'p92diiRR', status: 'Pending' } })
    mockedGet.mockResolvedValue({ data: orderView({ status: 'Fulfilled', cards: [card],
      refund: { status: 'Pending', reason: '买错版本了', submitted_at: '2026-10-03T02:06:00Z', can_ask: false, window_hours: 24 } }) })
    submit.click()
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/api/order/puAbCdEfGh23456789/refund', { reason: '买错版本了' }, { headers: undefined })
    expect(toast.success).toHaveBeenCalledWith('退款申请已提交，等待卖家处理')
    expect(document.querySelector('[data-testid="order-refund-dialog"]')).toBeNull()
    expect(wrapper.get('[data-testid="order-refund-status"]').text()).toBe('已提交，等待卖家处理')
    expect(wrapper.get('[data-testid="order-refund-reason"]').text()).toBe('你的理由：买错版本了')
    expect(wrapper.find('[data-testid="order-refund-open"]').exists()).toBe(false)
  })

  it('shows the seller answer to a turned-down ask and keeps a refused ask open with why', async () => {
    mockedGet.mockResolvedValue({ data: orderView({ status: 'Fulfilled', cards: [],
      refund: { status: 'Rejected', reason: '买错了', verdict: '卡已经兑换过了', can_ask: true, window_hours: 24 } }) })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="order-refund-status"]').text()).toBe('卖家没有同意')
    expect(wrapper.get('[data-testid="order-refund-verdict"]').text()).toBe('卖家答复：卡已经兑换过了')
    expect(wrapper.get('[data-testid="order-refund-open"]').text()).toBe('再次申请')

    await wrapper.get('[data-testid="order-refund-open"]').trigger('click')
    await flushPromises()
    const input = document.querySelector<HTMLTextAreaElement>('[data-testid="order-refund-input"]')!
    input.value = '还是想退'
    input.dispatchEvent(new Event('input'))
    await flushPromises()
    mockedPost.mockRejectedValueOnce(apiError(422, 54, '已经过了退款申请的时限，请联系卖家'))
    document.querySelector<HTMLButtonElement>('[data-testid="order-refund-submit"]')!.click()
    await flushPromises()
    expect(document.querySelector('[data-testid="order-refund-error"]')!.textContent).toBe('已经过了退款申请的时限，请联系卖家')
    expect(document.querySelector('[data-testid="order-refund-dialog"]')).not.toBeNull()
  })

  it('puts the seller contact under the order card', async () => {
    mockedGet.mockImplementation(async (url: string) => (url.endsWith('/notice')
      ? { data: { content: '<p>售后</p>', contact: { mode: 'upload', label: '', value: '/api/store/notice-image/aa.png' } } }
      : { data: orderView({ status: 'Fulfilled', cards: [] }) }))
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/api/store/stOwner7xKp2mQ9wRt/notice')
    expect(wrapper.get('[data-testid="order-contact"]').text()).toContain('有问题报订单号找卖家')
    await wrapper.get('[data-testid="store-contact-open"]').trigger('click')
    await flushPromises()
    expect(document.querySelector('[data-testid="store-contact-image"]')?.getAttribute('src')).toBe('/api/store/notice-image/aa.png')
    expect(document.querySelector('[data-testid="store-contact-dialog"]')?.textContent).toContain('联系客服')
  })

  it('opens the order once the picture check is answered', async () => {
    mockedGet.mockImplementation(async (url: string, config?: AxiosRequestConfig) => {
      if (url !== ORDER) return { data: {} }
      if ((config?.headers as Record<string, string> | undefined)?.['X-Human-Proof'] !== 'q1:ab12') throw apiError(429, 66, '请先输入图中的字符', { humanId: 'q1', humanImage: 'cG5n' })
      return { data: orderView() }
    })
    const wrapper = await mountPage()

    const answer = document.querySelector<HTMLInputElement>('[data-testid="store-human-answer"]')!
    answer.value = 'ab12'
    answer.dispatchEvent(new Event('input'))
    await flushPromises()
    document.querySelector<HTMLFormElement>('[data-testid="store-human-dialog"] form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    expect(wrapper.get('[data-testid="order-status"]').text()).toBe('待支付')
  })

  it('asks for the check again after the dialog was closed, and counts down a full limit', async () => {
    mockedGet.mockRejectedValueOnce(apiError(429, 66, '请先输入图中的字符', { humanId: 'q1', humanImage: 'cG5n' }))
    const wrapper = await mountPage()
    document.querySelector('[data-testid="store-human-dialog"]')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.get('[data-testid="order-error-text"]').text()).toBe('回答验证码后才能看订单')
    expect(wrapper.find('[data-testid="order-recheck"]').exists()).toBe(true)

    mockedGet.mockRejectedValueOnce(apiError(429, 64, '操作太频繁，请稍后再试', { retryAfter: '2026-10-03T02:05:20Z' }))
    const limited = await mountPage()
    expect(limited.get('[data-testid="order-error-text"]').text()).toBe('查得太频繁，20 秒后再试')
    expect(limited.get('[data-testid="order-retry"]').attributes('disabled')).toBeDefined()
    await vi.advanceTimersByTimeAsync(20_000)
    expect(limited.get('[data-testid="order-retry"]').attributes('disabled')).toBeUndefined()
  })

  it('names the edition an order was for', async () => {
    mockedGet.mockImplementation(async (url: string) => ({ data: url === ORDER ? orderView({ item_code: 'Year', edition_name: '专业版', status: 'Fulfilled', cards: [] }) : {} }))
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="order-item"]').text()).toBe('专业版 · 年卡 · 365 天')
  })
})