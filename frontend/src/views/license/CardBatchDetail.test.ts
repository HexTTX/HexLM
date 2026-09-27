import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import CardBatchDetail from './CardBatchDetail.vue'
import api from '@/lib/axios'
import type { CardBatch, CardBatchCard } from '@/types/cardBatch'

const routerMocks = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn()
}))

const route = reactive<{ params: Record<string, string>; query: Record<string, string> }>({
  params: { id: 'batch-1' },
  query: {}
})

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  info: vi.fn()
}

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => routerMocks
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn()
  }
}))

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
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<div><slot /></div>' },
  DialogFooter: { template: '<div><slot /></div>' }
}))

vi.mock('@/components/ui/select', () => ({
  Select: { template: '<div><slot /></div>' },
  SelectContent: { template: '<div><slot /></div>' },
  SelectItem: { template: '<button type="button"><slot /></button>' },
  SelectTrigger: { template: '<button type="button"><slot /></button>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<button type="button"><slot /></button>' },
  DropdownMenuSeparator: { template: '<hr />' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)

const batch: CardBatch = {
  id: 'batch-1',
  app_id: 'app-1',
  order_no: 'ORD-SHOP-1',
  source: 'shop',
  kind: 'paid',
  product_name: '月卡',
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
    redeemed_by: { id: 'user-1', mode: 'account', user_name: 'alice', email_masked: 'a***@example.com', phone_masked: '', dog_id: null }
  },
  { id: 'card-3', index: 3, state: 'revoked', expires_at: '2026-12-27T00:00:00Z', redeemed_at: null, revoked_at: '2026-09-28T01:00:00Z', redeemed_by: null }
]

function mockResponses() {
  mockedApiGet.mockImplementation(async (url: string, config?: { params?: { state?: string } }) => {
    if (url === '/license/cards/batch-1') return { data: { ...batch } }
    if (url === '/license/cards/batch-1/cards') {
      const state = config?.params?.state
      return { data: { items: cards.filter(card => !state || card.state === state) } }
    }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedApiPost.mockResolvedValue({ data: { revoked: 1, reclaimed: 1 } })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountDetail() {
  const wrapper = mount(CardBatchDetail, { attachTo: document.body })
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

describe('CardBatchDetail', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
    vi.clearAllMocks()
    route.params = { id: 'batch-1' }
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads the batch summary and its cards without numbers', async () => {
    const wrapper = await mountDetail()

    expect(getCalls()).toEqual(['/license/cards/batch-1', '/license/cards/batch-1/cards'])
    expect(wrapper.get('[data-testid="card-batch-detail-order-no"]').text()).toBe('ORD-SHOP-1')
    const summary = wrapper.get('[data-testid="card-batch-summary"]').text()
    expect(summary).toContain('月卡')
    expect(summary).toContain('付费卡')
    expect(wrapper.findAll('[data-testid="card-batch-card"]')).toHaveLength(3)
    expect(cardRow(wrapper, 0).text()).toContain('#1')
    expect(cardRow(wrapper, 1).get('[data-testid="card-batch-card-redeemer-link"]').text()).toBe('alice')
    expect(cardRow(wrapper, 2).find('[data-testid="card-batch-card-revoke"]').exists()).toBe(false)

    const labels = wrapper.get('[data-testid="card-batch-state-filters"]').findAll('[data-testid^="card-batch-state-filter-"]').map(item => item.text().trim())
    expect(labels).toEqual(['全部卡片', '尚未兑换', '已经兑换', '逾期作废', '已被吊销'])
    expect(labels.every(label => label.length === 4)).toBe(true)
  })

  it('filters cards by state and opens a redeemer profile', async () => {
    const wrapper = await mountDetail()

    await wrapper.get('[data-testid="card-batch-state-filter-redeemed"]').trigger('click')
    await flushPromises()
    expect(mockedApiGet).toHaveBeenLastCalledWith('/license/cards/batch-1/cards', { params: { state: 'redeemed' } })
    expect(wrapper.findAll('[data-testid="card-batch-card"]')).toHaveLength(1)

    await wrapper.get('[data-testid="card-batch-card-redeemer-link"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/license/users/user-1')
  })

  it('revokes one card and reloads the batch and its cards', async () => {
    const wrapper = await mountDetail()

    await cardRow(wrapper, 1).get('[data-testid="card-batch-card-revoke"]').trigger('click')
    expect(wrapper.get('[data-testid="card-revoke-dialog"]').text()).toContain('第 2 张')
    await buttonByText(wrapper, '吊销').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/batch-1/cards/card-2/revoke')
    expect(toast.success).toHaveBeenCalledWith('已吊销 1 张，其中 1 张已兑换、权益已扣回')
    expect(getCalls().filter(url => url === '/license/cards/batch-1')).toHaveLength(2)
    expect(getCalls().filter(url => url === '/license/cards/batch-1/cards')).toHaveLength(2)
  })

  it('revokes the whole batch from the header menu after the order number is typed', async () => {
    const wrapper = await mountDetail()

    await wrapper.get('[data-testid="card-batch-detail-revoke"]').trigger('click')
    await wrapper.get('[data-testid="card-batch-revoke-confirm"]').setValue('ORD-SHOP-1')
    await buttonByText(wrapper, '吊销整批').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/batch-1/revoke', { confirm: 'ORD-SHOP-1' })
  })

  it('shows the product only for sold batches, not for trial issues', async () => {
    const wrapper = await mountDetail()
    expect(wrapper.get('[data-testid="card-batch-summary"]').text()).toContain('商品')

    mounted.splice(0).forEach(item => item.unmount())
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/cards/batch-1') {
        return { data: { ...batch, source: 'trial_issue', kind: 'trial', product_name: '试用卡 Time-Cstm:90', grant: { kind: 'time', tier: 'Time-Cstm', minutes: 90, permanent: false, coins: 0 } } }
      }
      return { data: { items: cards } }
    })
    const trial = await mountDetail()
    const summary = trial.get('[data-testid="card-batch-summary"]').text()
    expect(summary).not.toContain('商品')
    expect(summary).not.toContain('Time-Cstm')
    expect(summary).toContain('90 分钟')
  })

  it('offers the whole batch again when a state filter finds no card', async () => {
    const wrapper = await mountDetail()

    await wrapper.get('[data-testid="card-batch-state-filter-expired"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="card-batch-cards-empty"]').text()).toContain('没有这种状态的卡')
    await wrapper.get('[data-testid="card-batch-show-all"]').trigger('click')
    await flushPromises()
    expect(mockedApiGet).toHaveBeenLastCalledWith('/license/cards/batch-1/cards', { params: {} })
    expect(wrapper.findAll('[data-testid="card-batch-card"]')).toHaveLength(3)
  })

  it('pages through a large batch fifty cards at a time', async () => {
    const many: CardBatchCard[] = Array.from({ length: 120 }, (_, index) => ({
      id: `card-${index + 1}`, index: index + 1, state: 'unused', expires_at: '2026-12-27T00:00:00Z', redeemed_at: null, revoked_at: null, redeemed_by: null
    }))
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/cards/batch-1') return { data: { ...batch, counts: { total: 120, unused: 120, redeemed: 0, expired: 0, revoked: 0 } } }
      return { data: { items: many } }
    })
    const wrapper = await mountDetail()
    const indexes = () => wrapper.findAll('[data-testid="card-batch-card-index"]').map(item => item.text())

    expect(indexes()).toHaveLength(50)
    expect(indexes()[0]).toBe('#1')
    await wrapper.get('[data-testid="card-batch-card-next"]').trigger('click')
    await wrapper.get('[data-testid="card-batch-card-next"]').trigger('click')
    expect(indexes()).toEqual(['#101', '#102', '#103', '#104', '#105', '#106', '#107', '#108', '#109', '#110', '#111', '#112', '#113', '#114', '#115', '#116', '#117', '#118', '#119', '#120'])
    expect(wrapper.get('[data-testid="card-batch-card-pagination"]').text()).toContain('第 101–120 张，共 120 张')
    expect(wrapper.get('[data-testid="card-batch-card-next"]').attributes('disabled')).toBeDefined()
    expect(getCalls().filter(url => url.endsWith('/cards'))).toHaveLength(1)
  })

  it('hides the batch revoke once every card is revoked', async () => {
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/cards/batch-1') return { data: { ...batch, counts: { total: 3, unused: 0, redeemed: 0, expired: 0, revoked: 3 } } }
      return { data: { items: cards } }
    })
    const wrapper = await mountDetail()

    expect(wrapper.find('[data-testid="card-batch-detail-revoke"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="card-batch-detail-revoke-mobile"]').exists()).toBe(false)
  })

  it('shows the not-found state and goes back to the list', async () => {
    mockedApiGet.mockRejectedValueOnce({ status: 404, message: '批次不存在' })
    const wrapper = await mountDetail()

    expect(wrapper.text()).toContain('批次不存在')
    expect(getCalls()).toEqual(['/license/cards/batch-1'])
    await buttonByText(wrapper, '返回卡密管理').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/license/cards')
  })
})
