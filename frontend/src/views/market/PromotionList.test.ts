import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import type { Coupon, PriceSale } from '@/types/promotion'
import PromotionList from './PromotionList.vue'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), warning: vi.fn() }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))
const route = vi.hoisted(() => ({ query: {} as Record<string, string> }))
const routerMocks = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
vi.mock('vue-router', () => ({ useRouter: () => routerMocks, useRoute: () => route }))
vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() } }))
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
const mockedPut = vi.mocked(api.put)
const mockedDelete = vi.mocked(api.delete)

const amount: Coupon = {
  coupon_id: 'c-1', app_id: 'app-1', code: 'SAVE10', name: '国庆减十元', kind: 'Amount', off_minor: 1000, rate_bps: null, cap_minor: null,
  min_spend_minor: null, total_limit: 100, per_user_limit: null, used_count: 0, status: 'Active', start_at: '2026-10-01T00:00:00+08:00',
  end_at: '2026-10-07T23:59:00+08:00', created_at: '2026-09-30T00:00:00+08:00', updated_at: '2026-09-30T00:00:00+08:00', price_ids: [], state: 'active',
}
const used: Coupon = { ...amount, coupon_id: 'c-2', code: 'HALF', name: '五折', kind: 'Rate', off_minor: null, rate_bps: 5000, cap_minor: 2000, used_count: 3 }
const running: PriceSale = {
  sale_id: 's-1', app_id: 'app-1', name: '国庆八折', rate_bps: 8000, start_at: '2026-10-01T00:00:00+08:00', end_at: '2026-10-07T23:59:00+08:00',
  created_at: '2026-09-30T00:00:00+08:00', updated_at: '2026-09-30T00:00:00+08:00', price_ids: ['p-month'], state: 'active',
}
const upcoming: PriceSale = { ...running, sale_id: 's-2', name: '双十一', state: 'upcoming', price_ids: [] }

function respond(options: { enabled?: boolean } = {}) {
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/market/coupons') return { data: { items: [amount, used], promotion_enabled: options.enabled ?? true } }
    if (url === '/market/sales') return { data: { items: [running, upcoming], promotion_enabled: options.enabled ?? true } }
    if (url === '/market/prices') {
      return { data: { items: [
        { price_id: 'p-month', item_type: 'TIME', item_code: 'Mont', edition_id: '', amount_minor: 2990, currency: 'CNY', channels: ['Store', 'InApp'], updated_at: '' },
        { price_id: 'p-ad', item_type: 'BizAd', item_code: 'Ad:30', edition_id: '', amount_minor: 50000, currency: 'CNY', channels: ['Direct'], updated_at: '' },
      ], editions: [], max_rows: 100, billing_mode: 'time', item_types: [], feat_codes: [] } }
    }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedPost.mockResolvedValue({ data: {} })
  mockedPut.mockResolvedValue({ data: {} })
  mockedDelete.mockResolvedValue({ data: {} })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const store = useAppStore()
  store.apps = [{ app_id: 'app-1', name: '绘图工坊', status: 'active' }] as typeof store.apps
  store.setCurrentApp('app-1')
  const wrapper = mount(PromotionList, { attachTo: document.body, global: { stubs: { CompactDesktopRefreshButton: true } } })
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
  const input = byTestId<HTMLInputElement>(testId)
  input.value = value
  input.dispatchEvent(new Event('input'))
  await flushPromises()
}

function confirmButton(prefix: string) {
  const buttons = byTestId(`${prefix}-actions`).querySelectorAll<HTMLButtonElement>('button')
  return buttons[buttons.length - 1]!
}

describe('PromotionList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div><div id="app-header-actions"></div>'
    vi.clearAllMocks()
    route.query = {}
    respond()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
  })

  it('lists the line\'s coupons and filters them on the server', async () => {
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/market/coupons', { params: { app_id: 'app-1', status: undefined, q: undefined } })
    const rows = wrapper.findAll('[data-testid="coupon-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.get('[data-testid="coupon-code"]').text()).toBe('SAVE10')
    expect(rows[0]!.get('[data-testid="coupon-state"]').text()).toBe('生效中')
    expect(rows[0]!.get('[data-testid="coupon-uses"]').text()).toBe('已用 0 / 100')
    expect(rows[1]!.get('[data-testid="coupon-meta"]').text()).toContain('五折，最多减 ¥20.00')
    expect(rows[0]!.find('[data-testid="coupon-delete"]').exists()).toBe(true)
    expect(rows[1]!.find('[data-testid="coupon-delete"]').exists(), 'a used coupon can only be paused').toBe(false)
    expect(byTestId('promotions-footer-count').textContent).toContain('2')

    await wrapper.get('[data-testid="promotions-state-filter"]').element.parentElement!.querySelector<HTMLButtonElement>('[data-value="paused"]')!.click()
    await flushPromises()
    expect(mockedGet).toHaveBeenLastCalledWith('/market/coupons', { params: { app_id: 'app-1', status: 'paused', q: undefined } })
  })

  it('creates a coupon with what it takes off, its limits, term and rows', async () => {
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="promotions-create"]').trigger('click')
    await flushPromises()

    await type('coupon-form-code', 'ab')
    await wrapper.get('[data-testid="coupon-form-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('券码是 4 到 32 位字母或数字')
    await type('coupon-form-code', 'save20')
    await type('coupon-form-name', ' 满百减二十 ')
    await type('coupon-form-off', '20')
    await type('coupon-form-min-spend', '100')
    await type('coupon-form-per-user', '1')
    byTestId('coupon-form-rows-some').click()
    await flushPromises()
    const offered = document.querySelectorAll('[data-testid="coupon-form-rows-row"]')
    expect(offered, 'only rows sold in the store or the app').toHaveLength(1)
    await wrapper.get('[data-testid="coupon-form-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('挑几行时至少勾一行')
    offered[0]!.querySelector<HTMLInputElement>('input')!.click()
    await flushPromises()
    await wrapper.get('[data-testid="coupon-form-submit"]').trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/coupons', expect.objectContaining({
      app_id: 'app-1', code: 'save20', name: '满百减二十', kind: 'Amount', off_minor: 2000, rate_bps: null, cap_minor: null, min_spend_minor: 10000,
      price_ids: ['p-month'], total_limit: null, per_user_limit: 1,
    }))
    expect(toast.success).toHaveBeenCalledWith('已新建券')
  })

  it('edits a coupon without its code, pauses it and deletes one never used', async () => {
    const wrapper = await mountPage()
    const first = wrapper.findAll('[data-testid="coupon-row"]')[0]!
    await first.get('[data-testid="coupon-edit"]').trigger('click')
    await flushPromises()
    expect(byTestId<HTMLInputElement>('coupon-form-code').disabled).toBe(true)
    await type('coupon-form-off', '15')
    await wrapper.get('[data-testid="coupon-form-submit"]').trigger('click')
    await flushPromises()
    const [url, payload] = mockedPut.mock.calls[0]!
    expect(url).toBe('/market/coupons/c-1')
    expect(payload).toMatchObject({ off_minor: 1500 })
    expect(payload).not.toHaveProperty('code')

    await first.get('[data-testid="coupon-toggle"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenCalledWith('/market/coupons/c-1/pause')

    await first.get('[data-testid="coupon-delete"]').trigger('click')
    await flushPromises()
    confirmButton('coupon-delete').click()
    await flushPromises()
    expect(mockedDelete).toHaveBeenCalledWith('/market/coupons/c-1')
  })

  it('switches to the sales, ends a running one and changes one not begun', async () => {
    const wrapper = await mountPage()
    await wrapper.get('[data-testid="promotions-tab-sales"]').trigger('click')
    await flushPromises()
    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { tab: 'sales' } })
    expect(mockedGet).toHaveBeenCalledWith('/market/sales', { params: { app_id: 'app-1' } })
    const rows = wrapper.findAll('[data-testid="sale-row"]')
    expect(rows[0]!.get('[data-testid="sale-state"]').text()).toBe('进行中')
    expect(rows[0]!.get('[data-testid="sale-meta"]').text()).toContain('八折 · 1 行价目')
    expect(rows[0]!.find('[data-testid="sale-edit"]').exists(), 'a running sale only ends early').toBe(false)

    await rows[0]!.get('[data-testid="sale-end"]').trigger('click')
    await flushPromises()
    expect(byTestId('sale-end-dialog').textContent).toContain('马上恢复原价')
    confirmButton('sale-end').click()
    await flushPromises()
    expect(mockedPost).toHaveBeenCalledWith('/market/sales/s-1/end')

    await rows[1]!.get('[data-testid="sale-edit"]').trigger('click')
    await flushPromises()
    await type('sale-form-rate', '75')
    await wrapper.get('[data-testid="sale-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedPut).toHaveBeenCalledWith('/market/sales/s-2', expect.objectContaining({ name: '双十一', rate_bps: 7500, price_ids: [] }))
  })

  it('says when the line has promotions off', async () => {
    respond({ enabled: false })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="promotions-off"]').text()).toContain('这条线关着促销')
    await wrapper.get('[data-testid="promotions-open-config"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/apps/info')
  })
})
