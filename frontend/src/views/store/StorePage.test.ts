import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { AxiosError, AxiosHeaders } from 'axios'
import StorePage from './StorePage.vue'
import { publicApi } from '@/lib/axios'
import type { StoreView } from '@/types/store'

const routerMocks = vi.hoisted(() => ({
  route: { params: { storeId: 'stOwner7xKp2mQ9wRt' } as Record<string, string>, query: {} as Record<string, string> },
  push: vi.fn(),
}))

vi.mock('vue-router', () => ({
  useRoute: () => routerMocks.route,
  useRouter: () => ({ push: routerMocks.push }),
}))
vi.mock('@/lib/axios', () => ({ publicApi: { get: vi.fn(), post: vi.fn() } }))

const mockedGet = vi.mocked(publicApi.get)
const mockedPost = vi.mocked(publicApi.post)

const DESKTOP_AGENT = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/128.0 Safari/537.36'
const PHONE_AGENT = 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1'

function storeView(overrides: Partial<StoreView> = {}): StoreView {
  return {
    store_id: 'stOwner7xKp2mQ9wRt',
    line_name: '绘图工坊',
    line_icon: '',
    open: true,
    items: [
      { item_type: 'TIME', item_code: 'Year', amount_minor: 19900, features: [] },
      { item_type: 'TIME', item_code: 'Mont', amount_minor: 2990, features: ['export', 'batch'] },
      { item_type: 'ReBind', item_code: 'ReBind:3', amount_minor: 600, features: [] },
    ],
    wallets: ['WeChat', 'Alipay'],
    email_enabled: true,
    ...overrides,
  }
}

function apiError(status: number, code: number, message: string) {
  const headers = new AxiosHeaders()
  return new AxiosError(message, String(status), { headers }, null, { status, statusText: '', headers, config: { headers }, data: { code, message } })
}

function setUserAgent(agent: string) {
  Object.defineProperty(window.navigator, 'userAgent', { value: agent, configurable: true })
}

async function mountPage() {
  const wrapper = mount(StorePage, { attachTo: document.body })
  await flushPromises()
  return wrapper
}

describe('StorePage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setUserAgent(DESKTOP_AGENT)
    mockedGet.mockResolvedValue({ data: storeView() })
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('groups the items cheapest first and names them like the price list', async () => {
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/api/store/stOwner7xKp2mQ9wRt')
    expect(wrapper.get('[data-testid="store-shell-name"]').text()).toBe('绘图工坊')
    expect(wrapper.findAll('[data-testid="store-group-label"]').map(label => label.text())).toEqual(['时长', '换机码'])
    expect(wrapper.findAll('[data-testid="store-item-name"]').map(name => name.text())).toEqual(['月卡 · 30 天', '年卡 · 365 天', '换机码 · 3 张'])
    expect(wrapper.findAll('[data-testid="store-item-features"]')[0]!.text()).toBe('含 export、batch')
    expect(wrapper.findAll('[data-testid="store-item-price"]').map(price => price.text())).toEqual(['¥29.90', '¥199.00', '¥6.00'])
    expect(document.title).toBe('绘图工坊')

    expect(wrapper.get('[data-testid="store-pay"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="store-pay-item"]').text()).toBe('先选一件商品')
    await wrapper.findAll('[data-testid="store-item"]')[1]!.trigger('click')
    expect(wrapper.findAll('[data-testid="store-item"]')[1]!.attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-testid="store-pay-item"]').text()).toBe('年卡 · 365 天')
    expect(wrapper.get('[data-testid="store-total"]').text()).toBe('¥199.00')
    expect(wrapper.get('[data-testid="store-wallet-WeChat"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.get('[data-testid="store-pay"]').attributes('disabled')).toBeUndefined()
    // Computers scan, so there is nothing to switch.
    expect(wrapper.find('[data-testid="store-mode-toggle"]').exists()).toBe(false)
  })

  it('places the order and then pays it, landing on the order page to scan', async () => {
    mockedPost.mockImplementation(async (url: string) => {
      if (url === '/api/store/stOwner7xKp2mQ9wRt/orders') return { data: { purchase_id: 'puAbCdEfGh23456789' } }
      return { data: { wallet: 'Alipay', kind: 'qr', content: 'https://qr.alipay.com/x', expires_at: '2026-10-03T10:15:00Z' } }
    })
    const wrapper = await mountPage()

    await wrapper.findAll('[data-testid="store-item"]')[0]!.trigger('click')
    await wrapper.get('[data-testid="store-wallet-Alipay"]').trigger('click')
    await wrapper.get('[data-testid="store-email"]').setValue('amy@example.com')
    await wrapper.get('[data-testid="store-pay"]').trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenNthCalledWith(1, '/api/store/stOwner7xKp2mQ9wRt/orders', { item_type: 'TIME', item_code: 'Mont', email: 'amy@example.com' })
    expect(mockedPost).toHaveBeenNthCalledWith(2, '/api/order/puAbCdEfGh23456789/pay', { wallet: 'Alipay', mode: 'scan' })
    expect(routerMocks.push).toHaveBeenCalledWith('/order/puAbCdEfGh23456789')
  })

  it('sends a phone to the wallet page and lets it switch to scanning', async () => {
    setUserAgent(PHONE_AGENT)
    const assign = vi.fn()
    Object.defineProperty(window, 'location', { configurable: true, value: { ...window.location, assign } })
    mockedPost.mockImplementation(async (url: string) => {
      if (url.endsWith('/orders')) return { data: { purchase_id: 'puAbCdEfGh23456789' } }
      return { data: { wallet: 'WeChat', kind: 'url', content: 'https://wx.tenpay.com/h5?x=1', expires_at: '2026-10-03T10:15:00Z' } }
    })
    const wrapper = await mountPage()

    expect(wrapper.get('[data-testid="store-mode-toggle"]').text()).toBe('改用扫码')
    await wrapper.findAll('[data-testid="store-item"]')[0]!.trigger('click')
    await wrapper.get('[data-testid="store-pay-phone"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenLastCalledWith('/api/order/puAbCdEfGh23456789/pay', { wallet: 'WeChat', mode: 'mobile' })
    expect(assign).toHaveBeenCalledWith('https://wx.tenpay.com/h5?x=1')
  })

  it('leaves an order whose wallet cannot be used on its page to try the other one', async () => {
    mockedPost.mockImplementation(async (url: string) => {
      if (url.endsWith('/orders')) return { data: { purchase_id: 'puAbCdEfGh23456789' } }
      throw apiError(422, 55, '这种付款方式暂时用不了，换一种再试')
    })
    const wrapper = await mountPage()
    await wrapper.findAll('[data-testid="store-item"]')[0]!.trigger('click')
    await wrapper.get('[data-testid="store-pay"]').trigger('click')
    await flushPromises()

    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/order/puAbCdEfGh23456789', query: { pay: 'unavailable' } })
  })

  it('says why an order was not placed and checks an email before sending it', async () => {
    mockedPost.mockRejectedValue(apiError(422, 54, '这件商品现在不卖了，请刷新网店'))
    const wrapper = await mountPage()
    await wrapper.findAll('[data-testid="store-item"]')[0]!.trigger('click')

    await wrapper.get('[data-testid="store-email"]').setValue('not-an-email')
    await wrapper.get('[data-testid="store-pay"]').trigger('click')
    expect(wrapper.get('[data-testid="store-email-error"]').text()).toBe('邮箱格式不对')
    expect(mockedPost).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="store-email"]').setValue('')
    await wrapper.get('[data-testid="store-pay"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="store-submit-error"]').text()).toBe('这件商品现在不卖了，请刷新网店')
    // The store reloads to show what is on sale now.
    expect(mockedGet).toHaveBeenCalledTimes(2)
  })

  it('shows the closed, empty, missing and wallet-less stores', async () => {
    mockedGet.mockResolvedValueOnce({ data: storeView({ open: false, items: [], wallets: [] }) })
    expect((await mountPage()).get('[data-testid="store-closed"]').text()).toBe('这家店暂停营业，请稍后再来')

    mockedGet.mockResolvedValueOnce({ data: storeView({ items: [] }) })
    expect((await mountPage()).get('[data-testid="store-empty"]').text()).toBe('店里还没有上架商品')

    mockedGet.mockRejectedValueOnce(apiError(404, 50, '这家店不存在，请向卖家要新的链接'))
    expect((await mountPage()).get('[data-testid="store-error"]').text()).toContain('这家店不存在')

    mockedGet.mockResolvedValueOnce({ data: storeView({ wallets: [], email_enabled: false }) })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="store-wallets-none"]').text()).toBe('卖家暂未开通在线付款')
    expect(wrapper.find('[data-testid="store-email"]').exists()).toBe(false)
    await wrapper.findAll('[data-testid="store-item"]')[0]!.trigger('click')
    expect(wrapper.get('[data-testid="store-pay"]').attributes('disabled')).toBeDefined()
  })

  it('asks buyers in a chat app to open a browser before paying', async () => {
    setUserAgent(`${PHONE_AGENT} MicroMessenger/8.0.47`)
    const wrapper = await mountPage()
    await wrapper.findAll('[data-testid="store-item"]')[0]!.trigger('click')

    expect(wrapper.get('[data-testid="store-in-app"]').text()).toContain('用浏览器打开')
    expect(wrapper.get('[data-testid="store-pay-phone"]').attributes('disabled')).toBeDefined()
  })
})
