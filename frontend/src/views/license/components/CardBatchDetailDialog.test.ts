import type { AxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import CardBatchDetailDialog from './CardBatchDetailDialog.vue'
import api from '@/lib/axios'
import type { CardBatch, CardBatchCard } from '@/types/cardBatch'

const routerMocks = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn()
}))

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  info: vi.fn()
}

vi.mock('vue-router', () => ({
  useRouter: () => routerMocks
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn()
  }
}))

const clipboard = vi.hoisted(() => ({ copy: vi.fn() }))

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return {
    ...actual,
    useClipboard: () => clipboard
  }
})

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    name: 'Dialog',
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open"><slot /></div>'
  },
  DialogContent: { name: 'DialogContent', template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<h2><slot /></h2>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: {
    name: 'Select',
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<div><slot /></div>'
  },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<button type="button"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)

const batch: CardBatch = {
  id: 'batch-1',
  app_id: 'app-1',
  order_no: 'ORD-SHOP-1',
  source: 'shop',
  kind: 'paid',
  item_type: 'TIME',
  item_code: 'Mont',
  grant: { kind: 'time', tier: 'Mont', minutes: 43200, permanent: false, coins: 0 },
  counts: { total: 3, unused: 1, redeemed: 1, expired: 0, revoked: 1 },
  expires_at: '2026-12-27T00:00:00Z',
  handler_kind: '',
  handler_name: '',
  remark: '',
  created_at: '2026-09-27T00:00:00Z'
}

const cards: CardBatchCard[] = [
  { id: 'card-1', index: 1, state: 'unused', expires_at: '2026-12-27T00:00:00Z', redeemed_at: null, revoked_at: null, redeemed_by: null },
  {
    id: 'card-2',
    index: 2,
    state: 'redeemed',
    expires_at: '2026-12-27T00:00:00Z',
    redeemed_at: '2026-09-28T00:00:00Z',
    revoked_at: null,
    redeemed_by: { id: 'user-1', mode: 'account', user_name: 'alice', email_masked: 'a***@example.com', phone_masked: '', dog_serial: null }
  },
  { id: 'card-3', index: 3, state: 'revoked', expires_at: '2026-12-27T00:00:00Z', redeemed_at: null, revoked_at: '2026-09-28T01:00:00Z', redeemed_by: null }
]

const many: CardBatchCard[] = Array.from({ length: 120 }, (_, index) => ({
  id: `card-${index + 1}`, index: index + 1, state: 'unused', expires_at: '2026-12-27T00:00:00Z', redeemed_at: null, revoked_at: null, redeemed_by: null
}))

function mockResponses() {
  mockedApiGet.mockImplementation(async (url: string, config?: AxiosRequestConfig) => {
    if (url === '/license/cards/batch-1') return { data: { ...batch } }
    if (url === '/license/cards/batch-2') return { data: { ...batch, id: 'batch-2', order_no: 'ORD-SHOP-2' } }
    if (url === '/license/cards/batch-1/cards' || url === '/license/cards/batch-2/cards') {
      const state = config?.params?.state
      return { data: { items: cards.filter(card => !state || card.state === state) } }
    }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedApiPost.mockResolvedValue({ data: { revoked: 1, reclaimed: 1 } })
}

function mockManyCards() {
  mockedApiGet.mockImplementation(async (url: string) => {
    if (url === '/license/cards/batch-1') return { data: { ...batch, counts: { total: 120, unused: 120, redeemed: 0, expired: 0, revoked: 0 } } }
    return { data: { items: many } }
  })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountDialog(props: { batchId?: string; state?: string; page?: number } = {}) {
  const wrapper = mount(CardBatchDetailDialog, { props: { batchId: 'batch-1', ...props }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function getCalls() {
  return mockedApiGet.mock.calls.map(([url]) => url)
}

function cardRow(wrapper: ReturnType<typeof mount>, index: number) {
  const item = wrapper.findAll('[data-testid="card-batch-card"]')[index]
  if (!item) throw new Error(`Card row not found: ${index}`)
  return item
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').filter(item => item.text().trim() === text).pop()
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

describe('CardBatchDetailDialog', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('stays closed and reads nothing without a batch', async () => {
    const wrapper = await mountDialog({ batchId: '' })

    expect(wrapper.find('[data-testid="card-batch-detail-dialog"]').exists()).toBe(false)
    expect(mockedApiGet).not.toHaveBeenCalled()
  })

  it('loads the batch summary and its cards without numbers', async () => {
    const wrapper = await mountDialog()

    expect(getCalls()).toEqual(['/license/cards/batch-1', '/license/cards/batch-1/cards'])
    expect(wrapper.getComponent({ name: 'DialogContent' }).attributes('show-close')).toBe('false')
    expect(wrapper.get('[data-testid="card-batch-detail-order-no"]').text()).toBe('ORD-SHOP-1')
    await wrapper.get('[data-testid="card-batch-detail-order-no-copy"]').trigger('click')
    expect(clipboard.copy).toHaveBeenCalledWith('ORD-SHOP-1')
    const summary = wrapper.get('[data-testid="card-batch-summary"]').text()
    expect(summary).toContain('发放内容')
    expect(summary).toContain('时间与备注')
    expect(summary).toContain('月卡')
    expect(summary).toContain('付费卡')
    expect(wrapper.get('[data-testid="card-batch-cards-head"]').text()).toContain('兑换用户')
    expect(wrapper.findAll('[data-testid="card-batch-card"]')).toHaveLength(3)
    expect(cardRow(wrapper, 0).text()).toContain('#1')
    expect(cardRow(wrapper, 1).get('[data-testid="card-batch-card-redeemer-link"]').text()).toBe('alice')
    expect(cardRow(wrapper, 2).find('[data-testid="card-batch-card-revoke"]').exists()).toBe(false)

    const labels = wrapper.get('[data-testid="card-batch-state-filters"]').findAll('[data-testid^="card-batch-state-filter-"]').map(item => item.text().trim())
    expect(labels).toEqual(['全部卡片', '尚未兑换', '已经兑换', '逾期作废', '已被吊销'])
    expect(labels.every(label => label.length === 4)).toBe(true)
  })

  it('asks the list to change the filter, reads the cards under it and opens a redeemer profile', async () => {
    const wrapper = await mountDialog()

    await wrapper.get('[data-testid="card-batch-state-filter-redeemed"]').trigger('click')
    expect(wrapper.emitted('update:state')).toEqual([['redeemed']])
    wrapper.getComponent({ name: 'Select' }).vm.$emit('update:modelValue', 'expired')
    expect(wrapper.emitted('update:state')).toEqual([['redeemed'], ['expired']])
    await wrapper.setProps({ state: 'redeemed' })
    await flushPromises()
    expect(mockedApiGet).toHaveBeenLastCalledWith('/license/cards/batch-1/cards', { params: { state: 'redeemed' } })
    expect(wrapper.findAll('[data-testid="card-batch-card"]')).toHaveLength(1)
    expect(getCalls().filter(url => url === '/license/cards/batch-1')).toHaveLength(1)

    await wrapper.get('[data-testid="card-batch-card-redeemer-link"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/license/users', query: { user: 'user-1' } })
  })

  it('falls back to all cards for an unknown filter', async () => {
    await mountDialog({ state: 'nonsense' })

    expect(mockedApiGet).toHaveBeenLastCalledWith('/license/cards/batch-1/cards', { params: {} })
  })

  it('revokes one card on top of the dialog, reloads the batch and its cards and tells the list', async () => {
    const wrapper = await mountDialog()

    await cardRow(wrapper, 1).get('[data-testid="card-batch-card-revoke"]').trigger('click')
    expect(wrapper.get('[data-testid="card-revoke-dialog"]').text()).toContain('第 2 张')
    await buttonByText(wrapper, '吊销').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/batch-1/cards/card-2/revoke')
    expect(toast.success).toHaveBeenCalledWith('已吊销 1 张，其中 1 张已兑换、权益已扣回')
    expect(getCalls().filter(url => url === '/license/cards/batch-1')).toHaveLength(2)
    expect(getCalls().filter(url => url === '/license/cards/batch-1/cards')).toHaveLength(2)
    expect(wrapper.emitted('revoked')).toHaveLength(1)
  })

  it('revokes the whole batch from the header after the order number is typed', async () => {
    const wrapper = await mountDialog()

    await wrapper.get('[data-testid="card-batch-detail-revoke"]').trigger('click')
    await wrapper.get('[data-testid="card-batch-revoke-confirm"]').setValue('ORD-SHOP-1')
    await buttonByText(wrapper, '吊销整批').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/batch-1/revoke', { confirm: 'ORD-SHOP-1' })
    expect(wrapper.emitted('revoked')).toHaveLength(1)
  })

  it('says what each card gives in words, with no product row', async () => {
    const wrapper = await mountDialog()
    const sold = wrapper.get('[data-testid="card-batch-summary"]').text()
    expect(sold).not.toContain('商品')
    expect(sold).not.toContain('Mont')

    mounted.splice(0).forEach(item => item.unmount())
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/cards/batch-1') {
        return { data: { ...batch, source: 'trial_issue', kind: 'trial', item_code: 'Time-Cstm:90', grant: { kind: 'time', tier: 'Time-Cstm', minutes: 90, permanent: false, coins: 0 } } }
      }
      return { data: { items: cards } }
    })
    const trial = await mountDialog()
    const summary = trial.get('[data-testid="card-batch-summary"]').text()
    expect(summary).not.toContain('商品')
    expect(summary).not.toContain('Time-Cstm')
    expect(summary).toContain('90 分钟')
  })

  it('offers the whole batch again when a state filter finds no card', async () => {
    const wrapper = await mountDialog({ state: 'expired' })

    expect(wrapper.get('[data-testid="card-batch-cards-empty"]').text()).toContain('没有这种状态的卡')
    await wrapper.get('[data-testid="card-batch-show-all"]').trigger('click')
    expect(wrapper.emitted('update:state')).toEqual([['all']])
    await wrapper.setProps({ state: '' })
    await flushPromises()
    expect(mockedApiGet).toHaveBeenLastCalledWith('/license/cards/batch-1/cards', { params: {} })
    expect(wrapper.findAll('[data-testid="card-batch-card"]')).toHaveLength(3)
  })

  it('pages through a large batch fifty cards at a time and brings the card list back into view', async () => {
    mockManyCards()
    const scrolled = vi.fn()
    Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', { configurable: true, value: scrolled })
    const wrapper = await mountDialog()
    const indexes = () => wrapper.findAll('[data-testid="card-batch-card-index"]').map(item => item.text())

    expect(indexes()).toHaveLength(50)
    expect(indexes()[0]).toBe('#1')
    await wrapper.get('[data-testid="card-batch-card-next"]').trigger('click')
    expect(wrapper.emitted('update:page')).toEqual([[2]])
    await wrapper.setProps({ page: 3 })
    await flushPromises()
    expect(indexes()).toEqual(['#101', '#102', '#103', '#104', '#105', '#106', '#107', '#108', '#109', '#110', '#111', '#112', '#113', '#114', '#115', '#116', '#117', '#118', '#119', '#120'])
    expect(wrapper.get('[data-testid="card-batch-card-pagination"]').text()).toContain('第 101–120 张，共 120 张')
    expect(wrapper.get('[data-testid="card-batch-card-next"]').attributes('disabled')).toBeDefined()
    expect(scrolled).toHaveBeenCalledWith({ block: 'start' })
    expect(getCalls().filter(url => url.endsWith('/cards'))).toHaveLength(1)
    Reflect.deleteProperty(HTMLElement.prototype, 'scrollIntoView')
  })

  it('opens on the page it is given and pulls a page past the end back to the last one', async () => {
    mockManyCards()
    const onPage = await mountDialog({ page: 2 })
    expect(onPage.findAll('[data-testid="card-batch-card-index"]')[0]?.text()).toBe('#51')
    expect(onPage.emitted('update:page')).toBeUndefined()

    const pastEnd = await mountDialog({ page: 9 })
    expect(pastEnd.findAll('[data-testid="card-batch-card-index"]')[0]?.text()).toBe('#101')
    expect(pastEnd.emitted('update:page')).toEqual([[3]])
  })

  it('hides the batch revoke once every card is revoked', async () => {
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/cards/batch-1') return { data: { ...batch, counts: { total: 3, unused: 0, redeemed: 0, expired: 0, revoked: 3 } } }
      return { data: { items: cards } }
    })
    const wrapper = await mountDialog()

    expect(wrapper.find('[data-testid="card-batch-detail-revoke"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="card-batch-detail-revoke-mobile"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="card-batch-detail-close"]').exists()).toBe(true)
  })

  it('shows the not-found state and closes from it', async () => {
    mockedApiGet.mockRejectedValueOnce({ status: 404, code: 'not_found', message: '批次不存在' })
    const wrapper = await mountDialog()

    expect(wrapper.text()).toContain('批次不存在')
    expect(wrapper.find('[data-testid="card-batch-detail-order-no"]').exists()).toBe(false)
    expect(getCalls()).toEqual(['/license/cards/batch-1'])
    await buttonByText(wrapper, '关闭').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('shows a failed batch read with a retry that also reads the cards', async () => {
    mockedApiGet.mockRejectedValueOnce({ status: 500, code: 'internal', message: '服务不可用' })
    const wrapper = await mountDialog()

    expect(wrapper.text()).toContain('批次暂时不可用')
    await buttonByText(wrapper, '重新加载').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="card-batch-detail-order-no"]').text()).toBe('ORD-SHOP-1')
    expect(getCalls()).toEqual(['/license/cards/batch-1', '/license/cards/batch-1', '/license/cards/batch-1/cards'])
  })

  it('closes from its own button and from the dialog', async () => {
    const wrapper = await mountDialog()

    await wrapper.get('[data-testid="card-batch-detail-close"]').trigger('click')
    wrapper.getComponent({ name: 'Dialog' }).vm.$emit('update:open', false)
    expect(wrapper.emitted('close')).toHaveLength(2)
  })

  it('takes an open confirm with it when the list closes the dialog', async () => {
    const wrapper = await mountDialog()

    await wrapper.get('[data-testid="card-batch-detail-revoke"]').trigger('click')
    expect(wrapper.find('[data-testid="card-batch-revoke-dialog"]').exists()).toBe(true)
    await wrapper.setProps({ batchId: '' })
    expect(wrapper.find('[data-testid="card-batch-revoke-dialog"]').exists()).toBe(false)
  })

  it('reads fresh data on every open and ignores a late answer for a batch no longer shown', async () => {
    const wrapper = await mountDialog()
    await wrapper.setProps({ batchId: '' })
    await wrapper.setProps({ batchId: 'batch-1' })
    await flushPromises()
    expect(getCalls().filter(url => url === '/license/cards/batch-1')).toHaveLength(2)

    let answerLate: (value: unknown) => void = () => undefined
    mockedApiGet.mockImplementationOnce(() => new Promise(resolve => { answerLate = resolve }))
    await wrapper.setProps({ batchId: '' })
    await wrapper.setProps({ batchId: 'batch-late' })
    expect(wrapper.find('[data-testid="card-batch-detail-order-no"]').exists()).toBe(false)
    await wrapper.setProps({ batchId: '' })
    await wrapper.setProps({ batchId: 'batch-2' })
    await flushPromises()
    answerLate({ data: { ...batch, id: 'batch-late', order_no: 'ORD-LATE' } })
    await flushPromises()

    expect(wrapper.get('[data-testid="card-batch-detail-order-no"]').text()).toBe('ORD-SHOP-2')
  })
})
