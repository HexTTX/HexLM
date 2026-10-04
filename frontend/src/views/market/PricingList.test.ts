import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import PricingList from './PricingList.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { PriceRow } from '@/types/pricing'

const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() }

vi.mock('@/lib/axios', () => ({ default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() } }))
vi.mock('@/composables/useToast', () => ({ useToast: () => toast }))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: { name: 'Dialog', props: ['open'], emits: ['update:open'], template: '<div v-if="open"><slot /></div>' },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div v-bind="$attrs"><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

// Each select hands its items a way to pick a value, so a test can click an option.
vi.mock('@/components/ui/select', () => ({
  Select: defineComponent({
    props: ['modelValue'],
    emits: ['update:modelValue'],
    provide() {
      return { pickSelectValue: (value: string) => this.$emit('update:modelValue', value) }
    },
    template: '<div><slot /></div>'
  }),
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { props: ['value'], inject: ['pickSelectValue'], template: '<button type="button" data-select-item :data-value="value" @click="pickSelectValue(value)"><slot /></button>' },
  SelectTrigger: { template: '<button type="button" v-bind="$attrs"><slot /></button>' },
  SelectValue: { template: '<span />' }
}))

const mockedGet = vi.mocked(api.get)
const mockedPost = vi.mocked(api.post)
const mockedPut = vi.mocked(api.put)
const mockedDelete = vi.mocked(api.delete)

const editions = [
  { edition_id: 'ed-basic', code: 'basic', name: '基础版', rank: 1 },
  { edition_id: 'ed-pro', code: 'pro', name: '专业版', rank: 2 },
]

const rows: PriceRow[] = [
  { price_id: 'p-year', item_type: 'TIME', item_code: 'Year', edition_id: '', amount_minor: 19900, currency: 'CNY', channels: ['Store'], updated_at: '' },
  { price_id: 'p-mont-pro', item_type: 'TIME', item_code: 'Mont', edition_id: 'ed-pro', amount_minor: 4500, currency: 'CNY', channels: ['Store', 'InApp'], updated_at: '' },
  { price_id: 'p-mont', item_type: 'TIME', item_code: 'Mont', edition_id: '', amount_minor: 3000, currency: 'CNY', channels: ['InApp', 'Store', 'Wholesale'], updated_at: '' },
  { price_id: 'p-rebind', item_type: 'ReBind', item_code: 'ReBind:10', edition_id: '', amount_minor: 990, currency: 'CNY', channels: [], updated_at: '' },
  { price_id: 'p-feat', item_type: 'FeatCode', item_code: 'Feat:export_pdf', edition_id: '', amount_minor: 2990, currency: 'CNY', channels: ['Direct'], updated_at: '' },
]

const tierFeatures = {
  tiers: { 'Time-Cstm': [], Days: [], Week: [], Mont: ['export_pdf'], Seas: [], Year: ['export_pdf', 'watermark'], Life: [] },
  feat_codes: ['export_pdf', 'watermark', 'cloud_sync'],
  max_codes_per_tier: 20,
}

function mockResponses(options: { items?: PriceRow[]; mode?: 'time' | 'points'; maxRows?: number; enterprise?: boolean } = {}) {
  const mode = options.mode ?? 'time'
  const types = mode === 'time' ? ['TIME', 'ReBind', 'Freeze', 'FeatCode', 'BizAd'] : ['COIN', 'ReBind', 'FeatCode', 'BizAd']
  mockedGet.mockImplementation(async (url: string) => {
    if (url === '/market/prices') {
      return {
        data: {
          items: (options.items ?? rows).map(item => ({ ...item, channels: [...item.channels] })),
          max_rows: options.maxRows ?? 100,
          billing_mode: mode,
          item_types: options.enterprise ? [...types, 'SeatPack'] : types,
          editions,
          feat_codes: ['export_pdf', 'watermark'],
        },
      }
    }
    if (url === '/market/tier-features') return { data: tierFeatures }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedPost.mockResolvedValue({ data: {} })
  mockedPut.mockResolvedValue({ data: {} })
  mockedDelete.mockResolvedValue({ data: {} })
}

function setupStores(appId: string | null) {
  useUserStore().setLogin('admin-token', { username: 'admin', role: 'admin' })
  const store = useAppStore()
  store.apps = appId ? [{ app_id: appId, name: 'Line', status: 'active' }] : []
  store.setCurrentApp(appId)
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountPage() {
  const wrapper = mount(PricingList, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function byTestId<T extends HTMLElement = HTMLElement>(testId: string) {
  const element = document.querySelector<T>(`[data-testid="${testId}"]`)
  if (!element) throw new Error(`no [data-testid="${testId}"]`)
  return element
}

function buttonWithText(text: string, root: ParentNode = document) {
  const button = Array.from(root.querySelectorAll('button')).find(element => element.textContent?.trim() === text)
  if (!button) throw new Error(`no button "${text}"`)
  return button
}

async function openCreate() {
  byTestId<HTMLButtonElement>('price-create-button').click()
  await flushPromises()
  return byTestId('price-form-dialog')
}

describe('PricingList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('asks nothing without a line', async () => {
    setupStores(null)
    const wrapper = await mountPage()

    expect(mockedGet).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="price-empty-lines"]').text()).toContain('还没有软件线，请先创建应用')
  })

  it('groups the rows by type in the line order and sorts each group by amount, then edition', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    expect(mockedGet).toHaveBeenCalledWith('/market/prices', { params: { app_id: 'app-1' } })
    const groups = wrapper.findAll('[data-testid="price-group"]')
    expect(groups.map(group => group.get('[data-testid="price-group-name"]').text())).toEqual(['时长', '换机码', '功能买断'])
    expect(groups.map(group => group.get('[data-testid="price-group-count"]').text())).toEqual(['3 行', '1 行', '1 行'])

    const time = groups[0]!.findAll('[data-testid="price-row"]')
    expect(time.map(row => row.get('[data-testid="price-grant"]').text())).toEqual(['月卡 · 30 天', '月卡 · 30 天', '年卡 · 365 天'])
    expect(time.map(row => row.get('[data-testid="price-code"]').text())).toEqual(['Mont', 'Mont', 'Year'])
    expect(time[0]!.find('[data-testid="price-edition"]').exists()).toBe(false)
    expect(time[1]!.get('[data-testid="price-edition"]').text()).toBe('专业版')
    expect(time[0]!.get('[data-testid="price-amount"]').text()).toBe('¥30.00')
    // Entries keep the server order whatever order the row lists them in.
    expect(time[0]!.findAll('[data-testid="price-channel"]').map(badge => badge.text())).toEqual(['网店', '端内', '批发'])

    const rebind = groups[1]!.get('[data-testid="price-row"]')
    expect(rebind.get('[data-testid="price-grant"]').text()).toBe('换机码 · 10 张')
    expect(rebind.get('[data-testid="price-off-sale"]').text()).toBe('暂不销售')
    expect(groups[2]!.get('[data-testid="price-grant"]').text()).toBe('功能买断 · export_pdf')
    expect(groups[2]!.get('[data-testid="price-channel"]').text()).toBe('开单')
    expect(byTestId('price-footer-count').textContent).toContain('共 5 行，上限 100')
    expect(byTestId('price-tier-button')).toBeTruthy()
  })

  it('searches the words, the raw code and the edition name in the browser', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()
    mockedGet.mockClear()

    await wrapper.get('#price-search').setValue('专业')
    expect(wrapper.findAll('[data-testid="price-row"]')).toHaveLength(1)
    await wrapper.get('#price-search').setValue('rebind:10')
    expect(wrapper.get('[data-testid="price-grant"]').text()).toBe('换机码 · 10 张')
    await wrapper.get('#price-search').setValue('季卡')
    expect(wrapper.get('[data-testid="price-empty-filtered"]').text()).toContain('没有符合条件的价目')
    await wrapper.get('[data-testid="price-clear-search"]').trigger('click')
    expect(wrapper.findAll('[data-testid="price-row"]')).toHaveLength(5)
    expect(mockedGet).not.toHaveBeenCalled()
  })

  it('creates a custom time row tied to an edition, with the price in fen and the chosen entries', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()
    const dialog = await openCreate()

    expect(byTestId('price-form-type-TIME').getAttribute('aria-checked')).toBe('true')
    expect(dialog.querySelector('[data-testid="price-form-type-COIN"]')).toBeNull()
    expect(byTestId('price-form-length').textContent).toBe('30 天')
    expect(byTestId<HTMLInputElement>('price-form-channel-Store').checked).toBe(true)
    expect(byTestId<HTMLInputElement>('price-form-channel-InApp').checked).toBe(true)
    expect(byTestId<HTMLInputElement>('price-form-channel-Direct').checked).toBe(false)

    buttonWithText('自定', dialog).click()
    await flushPromises()
    await wrapper.get('[data-testid="price-form-minutes"]').setValue('90')
    buttonWithText('专业版', dialog).click()
    await wrapper.get('[data-testid="price-form-price"]').setValue('29.9')
    await wrapper.get('[data-testid="price-form-channel-InApp"]').setValue(false)
    await wrapper.get('[data-testid="price-form-channel-Direct"]').setValue(true)
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    await flushPromises()

    expect(mockedPost).toHaveBeenCalledWith('/market/prices', {
      app_id: 'app-1', item_type: 'TIME', item_code: 'Time-Cstm:90', edition_id: 'ed-pro', amount_minor: 2990, channels: ['Store', 'Direct'],
    })
    expect(toast.success).toHaveBeenCalledWith('已新建')
    expect(document.querySelector('[data-testid="price-form-dialog"]')).toBeNull()
  })

  it('writes rebind, freeze and feature codes the server way and offers no edition for them', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()
    let dialog = await openCreate()

    byTestId('price-form-type-ReBind').click()
    await flushPromises()
    expect(dialog.querySelector('[data-testid="price-form-edition"]')).toBeNull()
    await wrapper.get('[data-testid="price-form-price"]').setValue('5')
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenLastCalledWith('/market/prices', expect.objectContaining({ item_type: 'ReBind', item_code: 'ReBind', edition_id: '', amount_minor: 500 }))

    dialog = await openCreate()
    byTestId('price-form-type-Freeze').click()
    await flushPromises()
    await wrapper.get('[data-testid="price-form-days"]').setValue('15')
    await wrapper.get('[data-testid="price-form-price"]').setValue('12.5')
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenLastCalledWith('/market/prices', expect.objectContaining({ item_type: 'Freeze', item_code: 'Freeze:15', amount_minor: 1250 }))

    dialog = await openCreate()
    byTestId('price-form-type-FeatCode').click()
    await flushPromises()
    // The line's codes are offered under the field; one click fills it.
    const chips = Array.from(dialog.querySelectorAll('[data-testid="price-form-feat-code"]')).map(chip => chip.textContent?.trim())
    expect(chips).toEqual(['export_pdf', 'watermark'])
    buttonWithText('watermark', dialog).click()
    await flushPromises()
    expect(byTestId<HTMLInputElement>('price-form-feat').value).toBe('watermark')
    await wrapper.get('[data-testid="price-form-price"]').setValue('9.99')
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenLastCalledWith('/market/prices', expect.objectContaining({ item_type: 'FeatCode', item_code: 'Feat:watermark', amount_minor: 999 }))
  })

  it('prices ads by days of display and sells them on console orders only', async () => {
    setupStores('app-1')
    mockResponses({ items: [...rows, { price_id: 'p-ad', item_type: 'BizAd', item_code: 'Ad:30', edition_id: '', amount_minor: 50000, currency: 'CNY', channels: ['Direct'], updated_at: '' }] })
    const wrapper = await mountPage()
    const groups = wrapper.findAll('[data-testid="price-group"]')
    expect(groups[groups.length - 1]!.get('[data-testid="price-group-name"]').text()).toBe('企业广告')
    expect(groups[groups.length - 1]!.get('[data-testid="price-grant"]').text()).toBe('企业广告 · 30 天')

    const dialog = await openCreate()
    byTestId('price-form-type-BizAd').click()
    await flushPromises()
    expect(dialog.querySelector('[data-testid="price-form-edition"]')).toBeNull()
    expect(byTestId<HTMLInputElement>('price-form-channel-Direct').checked).toBe(true)
    for (const channel of ['Store', 'InApp', 'Wholesale']) {
      expect(byTestId<HTMLInputElement>(`price-form-channel-${channel}`).checked).toBe(false)
      expect(byTestId<HTMLInputElement>(`price-form-channel-${channel}`).disabled).toBe(true)
    }
    expect(byTestId('price-form-ad-direct').textContent).toBe('企业广告只能后台开单')
    await wrapper.get('[data-testid="price-form-days"]').setValue('3651')
    expect(byTestId('price-form-days-invalid').textContent).toContain('3650')
    await wrapper.get('[data-testid="price-form-days"]').setValue('90')
    await wrapper.get('[data-testid="price-form-price"]').setValue('1200')
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenLastCalledWith('/market/prices', {
      app_id: 'app-1', item_type: 'BizAd', item_code: 'Ad:90', edition_id: '', amount_minor: 120000, channels: ['Direct'],
    })

    // Leaving the ad type brings the usual entries back.
    await openCreate()
    byTestId('price-form-type-BizAd').click()
    await flushPromises()
    byTestId('price-form-type-TIME').click()
    await flushPromises()
    expect(byTestId<HTMLInputElement>('price-form-channel-Store').checked).toBe(true)
    expect(byTestId<HTMLInputElement>('price-form-channel-Store').disabled).toBe(false)
  })

  it('prices seat packs per seat and period on lines that take enterprises, for console orders only', async () => {
    setupStores('app-1')
    mockResponses({ enterprise: true, items: [...rows, { price_id: 'p-seat', item_type: 'SeatPack', item_code: 'Seat:365', edition_id: '', amount_minor: 10000, currency: 'CNY', channels: ['Direct'], updated_at: '' }] })
    const wrapper = await mountPage()
    const groups = wrapper.findAll('[data-testid="price-group"]')
    expect(groups[groups.length - 1]!.get('[data-testid="price-group-name"]').text()).toBe('席位包')
    expect(groups[groups.length - 1]!.get('[data-testid="price-grant"]').text()).toBe('席位包 · 365 天')

    await openCreate()
    byTestId('price-form-type-SeatPack').click()
    await flushPromises()
    expect(wrapper.get('[data-testid="price-form-days"]').element.closest('div')!.textContent).toContain('周期天数')
    expect(byTestId('price-form-ad-direct').textContent).toBe('席位包只能后台开单')
    expect(byTestId<HTMLInputElement>('price-form-channel-Store').disabled).toBe(true)
    await wrapper.get('[data-testid="price-form-days"]').setValue('30')
    await wrapper.get('[data-testid="price-form-price"]').setValue('10')
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenLastCalledWith('/market/prices', {
      app_id: 'app-1', item_type: 'SeatPack', item_code: 'Seat:30', edition_id: '', amount_minor: 1000, channels: ['Direct'],
    })
  })

  it('stops a bad price or amount before asking the server', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()
    await openCreate()

    await wrapper.get('[data-testid="price-form-price"]').setValue('1.234')
    expect(wrapper.get('[data-testid="price-form-price-invalid"]').text()).toContain('最多两位小数')
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('价格以元填，最多两位小数')

    await wrapper.get('[data-testid="price-form-price"]').setValue('1000000.01')
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenLastCalledWith('价格要在 0.01 到 1000000 元之间')

    byTestId('price-form-type-ReBind').click()
    await flushPromises()
    await wrapper.get('[data-testid="price-form-count"]').setValue('101')
    expect(wrapper.find('[data-testid="price-form-count-invalid"]').exists()).toBe(true)
    await wrapper.get('[data-testid="price-form-price"]').setValue('5')
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenLastCalledWith('张数要在 1 到 100 之间')
    expect(mockedPost).not.toHaveBeenCalled()
  })

  it('keeps the dialog and what was typed when the item is already priced', async () => {
    setupStores('app-1')
    mockedPost.mockRejectedValueOnce({ response: { status: 409, data: { error: '这一项已经定过价' } } })
    const wrapper = await mountPage()
    await openCreate()

    await wrapper.get('[data-testid="price-form-price"]').setValue('30')
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('这一项已经定过价')
    expect(byTestId('price-form-dialog')).toBeTruthy()
    expect(byTestId<HTMLInputElement>('price-form-price').value).toBe('30')
  })

  it('edits only the price and the entries of a row', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.findAll('[data-testid="price-edit"]')[1]!.trigger('click')
    await flushPromises()
    expect(byTestId('price-form-title').textContent).toContain('编辑价目')
    expect(byTestId('price-form-type-readonly').textContent).toBe('时长')
    expect(byTestId('price-form-grant-readonly').textContent).toContain('月卡 · 30 天')
    expect(byTestId('price-form-edition-readonly').textContent).toBe('专业版')
    expect(document.querySelector('[data-testid="price-form-type"]')).toBeNull()
    expect(byTestId<HTMLInputElement>('price-form-price').value).toBe('45')

    await wrapper.get('[data-testid="price-form-price"]').setValue('39.90')
    await wrapper.get('[data-testid="price-form-channel-Store"]').setValue(false)
    await wrapper.get('[data-testid="price-form-channel-InApp"]').setValue(false)
    expect(wrapper.get('[data-testid="price-form-off-sale"]').text()).toContain('暂不销售')
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('/market/prices/p-mont-pro', { amount_minor: 3990, channels: [] })
    expect(toast.success).toHaveBeenCalledWith('已保存')
  })

  it('deletes a row after a plain confirmation that names its grant', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    await wrapper.findAll('[data-testid="price-delete"]')[1]!.trigger('click')
    await flushPromises()
    const confirm = byTestId('price-delete-dialog')
    expect(confirm.textContent).toContain('删除价目 月卡 · 30 天（专业版）')
    expect(confirm.textContent).toContain('已成交的单与已发的卡不受影响')
    buttonWithText('删除', confirm).click()
    await flushPromises()

    expect(mockedDelete).toHaveBeenCalledWith('/market/prices/p-mont-pro')
    expect(toast.success).toHaveBeenCalledWith('已删除')
  })

  it('stops new rows at the cap and says when the line has none yet', async () => {
    setupStores('app-1')
    mockResponses({ maxRows: 5 })
    await mountPage()
    expect(byTestId<HTMLButtonElement>('price-create-button').disabled).toBe(true)
    mounted.splice(0).forEach(wrapper => wrapper.unmount())

    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    mockResponses({ items: [] })
    const wrapper = await mountPage()
    expect(wrapper.get('[data-testid="price-empty"]').text()).toContain('还没有价目')
    await wrapper.get('[data-testid="price-empty-create"]').trigger('click')
    await flushPromises()
    expect(byTestId('price-form-dialog')).toBeTruthy()
  })

  it('offers points line types and no tier features on a points line', async () => {
    setupStores('app-1')
    mockResponses({ items: [], mode: 'points' })
    const wrapper = await mountPage()

    expect(document.querySelector('[data-testid="price-tier-button"]')).toBeNull()
    const dialog = await openCreate()
    expect(Array.from(dialog.querySelectorAll('[role="radio"]')).map(option => option.textContent?.trim())).toEqual(['点数', '换机码', '功能买断', '企业广告'])
    expect(Array.from(dialog.querySelectorAll('[data-select-item]')).map(item => item.textContent?.trim())).toEqual([
      '自定', '王者', '星耀', '钻石', '铂金', '黄金', '白银', '不分版本', '基础版', '专业版',
    ])
    await wrapper.get('[data-testid="price-form-coins"]').setValue('1000')
    await wrapper.get('[data-testid="price-form-price"]').setValue('100')
    await wrapper.get('[data-testid="price-form-submit"]').trigger('click')
    await flushPromises()
    expect(mockedPost).toHaveBeenCalledWith('/market/prices', expect.objectContaining({ item_type: 'COIN', item_code: 'King:1000', edition_id: '', amount_minor: 10000 }))
  })

  it('shows an error card on a first failure and keeps the rows on a failed refresh', async () => {
    setupStores('app-1')
    mockedGet.mockRejectedValueOnce({ response: { status: 500, data: { error: '商品定价暂时不可用，请稍后重试' } } })
    const wrapper = await mountPage()
    expect(wrapper.text()).toContain('商品定价暂时不可用')
    expect(wrapper.find('[data-testid="price-row"]').exists()).toBe(false)

    buttonWithText('重新加载').click()
    await flushPromises()
    expect(wrapper.findAll('[data-testid="price-row"]')).toHaveLength(5)

    mockedGet.mockRejectedValueOnce({ response: { status: 500, data: { error: '网络不通' } } })
    buttonWithText('刷新').click()
    await flushPromises()
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的价目')
    expect(wrapper.findAll('[data-testid="price-row"]')).toHaveLength(5)
  })
})

describe('PriceTierDialog', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  function chipsOf(tier: string) {
    const row = document.querySelector(`[data-testid="price-tier-row"][data-tier="${tier}"]`)!
    return Array.from(row.querySelectorAll('[data-testid="price-tier-chip"]')).map(chip => chip.textContent?.trim())
  }

  it('edits the seven tiers and saves them all at once', async () => {
    setupStores('app-1')
    const wrapper = await mountPage()

    byTestId<HTMLButtonElement>('price-tier-button').click()
    await flushPromises()
    expect(mockedGet).toHaveBeenCalledWith('/market/tier-features', { params: { app_id: 'app-1' } })
    expect(Array.from(document.querySelectorAll('[data-testid="price-tier-name"]')).map(name => name.textContent)).toEqual(['自定', '天卡', '周卡', '月卡', '季卡', '年卡', '永久'])
    expect(chipsOf('Year')).toEqual(['export_pdf', 'watermark'])

    // The row being edited offers the line's codes it does not have yet.
    await wrapper.get('[data-testid="price-tier-input-Mont"]').trigger('focus')
    const suggestions = Array.from(document.querySelectorAll('[data-testid="price-tier-suggestion"]')).map(item => item.textContent?.trim())
    expect(suggestions).toEqual(['watermark', 'cloud_sync'])
    buttonWithText('cloud_sync').click()
    await flushPromises()
    expect(chipsOf('Mont')).toEqual(['export_pdf', 'cloud_sync'])

    await wrapper.get('[data-testid="price-tier-input-Days"]').trigger('focus')
    await wrapper.get('[data-testid="price-tier-input-Days"]').setValue('Bad Code')
    await wrapper.get('[data-testid="price-tier-input-Days"]').trigger('keydown', { key: 'Enter' })
    expect(wrapper.get('[data-testid="price-tier-error"]').text()).toBe('小写字母开头，最多 32 位')
    await wrapper.get('[data-testid="price-tier-input-Days"]').setValue('trial_bonus')
    await wrapper.get('[data-testid="price-tier-input-Days"]').trigger('keydown', { key: 'Enter' })
    // A code already in the tier is ignored.
    await wrapper.get('[data-testid="price-tier-input-Days"]').setValue('trial_bonus')
    await wrapper.get('[data-testid="price-tier-input-Days"]').trigger('keydown', { key: 'Enter' })
    expect(chipsOf('Days')).toEqual(['trial_bonus'])
    expect(wrapper.find('[data-testid="price-tier-error"]').exists()).toBe(false)

    ;(document.querySelector('[data-testid="price-tier-row"][data-tier="Year"] button[aria-label="去掉 watermark"]') as HTMLButtonElement).click()
    await flushPromises()
    byTestId<HTMLButtonElement>('price-tier-submit').click()
    await flushPromises()

    expect(mockedPut).toHaveBeenCalledWith('/market/tier-features', {
      app_id: 'app-1',
      tiers: { 'Time-Cstm': [], Days: ['trial_bonus'], Week: [], Mont: ['export_pdf', 'cloud_sync'], Seas: [], Year: ['export_pdf'], Life: [] },
    })
    expect(toast.success).toHaveBeenCalledWith('已保存档位功能')
    expect(document.querySelector('[data-testid="price-tier-dialog"]')).toBeNull()
  })

  it('caps a tier at twenty codes', async () => {
    setupStores('app-1')
    mockedGet.mockImplementation(async (url: string) => {
      if (url === '/market/tier-features') return { data: { ...tierFeatures, tiers: { ...tierFeatures.tiers, Week: Array.from({ length: 20 }, (_, index) => `code_${index}`) } } }
      return { data: { items: [], max_rows: 100, billing_mode: 'time', item_types: ['TIME'], editions: [], feat_codes: [] } }
    })
    const wrapper = await mountPage()
    byTestId<HTMLButtonElement>('price-tier-button').click()
    await flushPromises()

    await wrapper.get('[data-testid="price-tier-input-Week"]').setValue('one_more')
    await wrapper.get('[data-testid="price-tier-input-Week"]').trigger('keydown', { key: 'Enter' })
    expect(wrapper.get('[data-testid="price-tier-error"]').text()).toBe('每档最多 20 个')
    expect(chipsOf('Week')).toHaveLength(20)
  })
})
