import type { AxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { reactive } from 'vue'
import CardBatchList from './CardBatchList.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { CardBatch, CardBatchCounts, TrialCardAllowance } from '@/types/cardBatch'

const prefetchMocks = vi.hoisted(() => ({
  takeAdminRoutePrefetch: vi.fn()
}))

const routerMocks = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
  back: vi.fn(),
  resolve: vi.fn(),
  options: { history: { state: {} as Record<string, unknown> } }
}))

const route = reactive<{ path: string; query: Record<string, string> }>({
  path: '/license/cards',
  query: {}
})

const clipboard = vi.hoisted(() => ({ copy: vi.fn() }))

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

vi.mock('@/lib/adminRoutePrefetch', () => prefetchMocks)

vi.mock('@vueuse/core', async () => {
  const actual = await vi.importActual<typeof import('@vueuse/core')>('@vueuse/core')
  return {
    ...actual,
    useClipboard: () => clipboard,
    useDebounceFn: (fn: () => void) => fn
  }
})

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    name: 'Dialog',
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open"><slot /></div>'
  },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<div><slot /></div>' },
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

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: { template: '<button type="button"><slot /></button>' },
  DropdownMenuSeparator: { template: '<hr />' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)

function counts(overrides: Partial<CardBatchCounts> = {}): CardBatchCounts {
  return { total: 0, unused: 0, redeemed: 0, expired: 0, revoked: 0, ...overrides }
}

const batches: CardBatch[] = [
  {
    id: 'batch-trial',
    app_id: 'app-1',
    order_no: 'ORD-TRIAL-1',
    source: 'trial_issue',
    kind: 'trial',
    item_type: 'TIME',
    item_code: 'Days',
    grant: { kind: 'time', tier: 'Days', minutes: 1440, permanent: false, coins: 0 },
    counts: counts({ total: 5, unused: 3, redeemed: 2 }),
    expires_at: '2026-10-05T00:00:00Z',
    handler_kind: 'operator',
    handler_name: 'Owner',
    remark: '补偿停服',
    created_at: '2026-09-28T00:00:00Z'
  },
  {
    id: 'batch-wholesale',
    app_id: 'app-1',
    order_no: 'ORD-WHOLESALE-1',
    source: 'wholesale',
    kind: 'paid',
    item_type: 'TIME',
    item_code: 'Seas',
    grant: { kind: 'time', tier: 'Seas', minutes: 129600, permanent: false, coins: 0 },
    counts: counts({ total: 2, revoked: 2 }),
    expires_at: '2026-12-27T00:00:00Z',
    handler_kind: 'agent',
    handler_name: '老王',
    remark: '',
    created_at: '2026-09-27T00:00:00Z'
  }
]

const allowance: TrialCardAllowance = { live: 3, cards: 2, gifts: 1, cap: 200, remaining: 197, grant_kind: 'time', redeem_ttl_days: 7 }

function setupStores(currentAppId: string | null) {
  useUserStore().setLogin('admin-token', { username: 'admin', role: 'admin' })
  useAppStore().setCurrentApp(currentAppId)
}

const detailCards = Array.from({ length: 120 }, (_, index) => ({
  id: `card-${index + 1}`, index: index + 1, state: index < 100 ? 'unused' : 'redeemed', expires_at: '2026-10-05T00:00:00Z', redeemed_at: null, revoked_at: null, redeemed_by: null
}))

function mockResponses(items = batches, total = items.length, grantKind: 'time' | 'coin' = 'time') {
  mockedApiGet.mockImplementation(async (url: string, config?: AxiosRequestConfig) => {
    if (url === '/license/cards') return { data: { items: items.map(item => ({ ...item })), total } }
    if (url === '/license/cards/allowance') return { data: { ...allowance, grant_kind: grantKind } }
    // The batch dialog over the list.
    if (url === '/license/cards/batch-trial') return { data: { ...batches[0], counts: counts({ total: 120, unused: 100, redeemed: 20 }) } }
    if (url === '/license/cards/batch-trial/cards') {
      const state = config?.params?.state
      return { data: { items: detailCards.filter(card => !state || card.state === state) } }
    }
    throw new Error(`Unexpected GET ${url}`)
  })
  mockedApiPost.mockResolvedValue({ data: { revoked: 1, reclaimed: 0 } })
}

const mounted: Array<ReturnType<typeof mount>> = []

async function mountList() {
  const wrapper = mount(CardBatchList, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function rows(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('[data-testid="card-batch-row"]')
}

function row(wrapper: ReturnType<typeof mount>, index: number) {
  const item = rows(wrapper)[index]
  if (!item) throw new Error(`Row not found: ${index}`)
  return item
}

function listCalls() {
  return mockedApiGet.mock.calls.filter(([url]) => url === '/license/cards')
}

function lastListConfig() {
  const calls = listCalls()
  return calls[calls.length - 1]?.[1]
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').filter(item => item.text().trim() === text).pop()
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

// Keeps the mocked route in step with the list's own navigation.
function followNavigation() {
  routerMocks.push.mockImplementation((target: { query?: Record<string, string> }) => {
    route.query = { ...(target.query || {}) }
  })
  routerMocks.replace.mockImplementation((target: { query?: Record<string, string> }) => {
    route.query = { ...(target.query || {}) }
  })
}

async function clickHeader(testId: string) {
  document.querySelector<HTMLButtonElement>(`[data-testid="${testId}"]`)?.click()
  await flushPromises()
}

describe('CardBatchList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    route.path = '/license/cards'
    route.query = {}
    routerMocks.options.history.state = {}
    routerMocks.push.mockReset()
    routerMocks.replace.mockReset()
    routerMocks.resolve.mockImplementation((to: { path: string; query?: Record<string, string> }) => {
      const search = new URLSearchParams(to.query || {}).toString()
      return { fullPath: search ? `${to.path}?${search}` : to.path }
    })
    prefetchMocks.takeAdminRoutePrefetch.mockReturnValue(null)
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockResponses()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('does not request batches without a current app', async () => {
    setupStores(null)
    const wrapper = await mountList()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('还没有软件线，请先创建应用')
  })

  it('uses the prefetched first page without requesting the list again', async () => {
    setupStores('app-1')
    prefetchMocks.takeAdminRoutePrefetch.mockReturnValue({ list: { items: batches.map(batch => ({ ...batch })), total: 2 } })

    const wrapper = await mountList()

    expect(prefetchMocks.takeAdminRoutePrefetch).toHaveBeenCalledWith('/license/cards', 'app-1')
    expect(listCalls()).toHaveLength(0)
    expect(rows(wrapper)).toHaveLength(2)
  })

  it('loads batches and shows sources, grants, counts, handlers and the trial allowance', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    expect(mockedApiGet).toHaveBeenCalledWith('/license/cards', { params: { app_id: 'app-1', page: 1, page_size: 20 } })
    expect(mockedApiGet).toHaveBeenCalledWith('/license/cards/allowance', { params: { app_id: 'app-1' } })
    const trial = row(wrapper, 0)
    expect(trial.get('[data-testid="card-batch-source-cell"] [data-testid="card-batch-source"]').text()).toBe('试用')
    expect(trial.get('[data-testid="card-batch-identity-cell"] [data-testid="card-batch-source"]').classes()).toContain('lg:hidden')
    expect(trial.get('[data-testid="card-batch-order-no"]').text()).toBe('ORD-TRIAL-1')
    expect(trial.get('[data-testid="card-batch-subline"]').text()).toContain('每张 天卡')
    expect(trial.get('[data-testid="card-batch-subline"]').text()).toContain('补偿停服')
    expect(trial.get('[data-testid="card-batch-count-unused"]').text()).toBe('未兑 3')
    expect(trial.get('[data-testid="card-batch-count-redeemed"]').text()).toBe('已兑 2')
    expect(trial.find('[data-testid="card-batch-count-revoked"]').exists()).toBe(false)
    expect(trial.get('[data-testid="card-batch-handler-cell"]').text()).toBe('Owner')
    expect(row(wrapper, 1).get('[data-testid="card-batch-handler-cell"]').text()).toBe('游商 老王')
    expect(wrapper.text()).not.toMatch(/[0-9A-Z]{5}-[0-9A-Z]{5}-[0-9A-Z]{5}-[0-9A-Z]{5}/)
    const footer = document.querySelector('[data-testid="card-batch-footer-count"]')?.textContent || ''
    expect(footer.replace(/\s+/g, ' ')).toContain('全部批次 2 批')
    expect(footer.replace(/\s+/g, ' ')).toContain('免费在外 3 / 200')
  })

  it('filters by source and keyword and restarts from the first page', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    await wrapper.get('[data-testid="card-batch-source-filter-wholesale"]').trigger('click')
    await flushPromises()
    expect(lastListConfig()).toEqual({ params: { app_id: 'app-1', page: 1, page_size: 20, source: 'wholesale' } })

    await wrapper.get('[data-testid="card-batch-search-input"]').setValue(' ORD-W ')
    await flushPromises()
    expect(lastListConfig()).toEqual({ params: { app_id: 'app-1', page: 1, page_size: 20, source: 'wholesale', keyword: 'ORD-W' } })
  })

  it('pages through the batches', async () => {
    setupStores('app-1')
    mockResponses(batches, 45)
    const wrapper = await mountList()

    await wrapper.get('[data-testid="card-batch-pagination-next"]').trigger('click')
    await flushPromises()

    expect(lastListConfig()).toEqual({ params: { app_id: 'app-1', page: 2, page_size: 20 } })
    expect(wrapper.text()).toContain('2 / 3')
  })

  it('opens the batch dialog from its row or its menu but not from its action cell, keeping the list query', async () => {
    setupStores('app-1')
    route.query = { keep: '1' }
    const wrapper = await mountList()

    await row(wrapper, 0).get('[data-testid="card-batch-actions-cell"]').trigger('click')
    expect(routerMocks.push).not.toHaveBeenCalled()
    await row(wrapper, 0).trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ query: { keep: '1', batch: 'batch-trial' } })
    await row(wrapper, 1).get('[data-testid="card-batch-action-open"]').trigger('click')
    expect(routerMocks.push).toHaveBeenLastCalledWith({ query: { keep: '1', batch: 'batch-wholesale' } })
  })

  it('shows the batch, filter and page named in the URL over the list and keeps changes there', async () => {
    setupStores('app-1')
    followNavigation()
    route.query = { batch: 'batch-trial', batch_state: 'unused', batch_page: '2' }
    const wrapper = await mountList()

    expect(rows(wrapper)).toHaveLength(2)
    expect(wrapper.get('[data-testid="card-batch-detail-order-no"]').text()).toBe('ORD-TRIAL-1')
    expect(mockedApiGet).toHaveBeenCalledWith('/license/cards/batch-trial/cards', { params: { state: 'unused' } })
    expect(wrapper.findAll('[data-testid="card-batch-card-index"]')[0]?.text()).toBe('#51')

    await wrapper.get('[data-testid="card-batch-card-previous"]').trigger('click')
    await flushPromises()
    expect(routerMocks.replace).toHaveBeenLastCalledWith({ query: { batch: 'batch-trial', batch_state: 'unused' } })
    expect(wrapper.findAll('[data-testid="card-batch-card-index"]')[0]?.text()).toBe('#1')

    await wrapper.get('[data-testid="card-batch-card-next"]').trigger('click')
    await flushPromises()
    expect(routerMocks.replace).toHaveBeenLastCalledWith({ query: { batch: 'batch-trial', batch_state: 'unused', batch_page: '2' } })

    // A new filter starts from the first page, and "all" leaves the filter out of the URL.
    await wrapper.get('[data-testid="card-batch-state-filter-redeemed"]').trigger('click')
    await flushPromises()
    expect(routerMocks.replace).toHaveBeenLastCalledWith({ query: { batch: 'batch-trial', batch_state: 'redeemed' } })
    expect(mockedApiGet).toHaveBeenLastCalledWith('/license/cards/batch-trial/cards', { params: { state: 'redeemed' } })
    await wrapper.get('[data-testid="card-batch-state-filter-all"]').trigger('click')
    await flushPromises()
    expect(routerMocks.replace).toHaveBeenLastCalledWith({ query: { batch: 'batch-trial' } })
    expect(routerMocks.push).not.toHaveBeenCalled()
  })

  it('steps back to close a dialog opened from the list and drops it in place otherwise', async () => {
    setupStores('app-1')
    route.query = { keep: '1', batch: 'batch-trial', batch_state: 'unused', batch_page: '2' }
    routerMocks.options.history.state = { back: '/license/cards?keep=1' }
    const wrapper = await mountList()

    await wrapper.get('[data-testid="card-batch-detail-close"]').trigger('click')
    await wrapper.get('[data-testid="card-batch-detail-close"]').trigger('click')
    expect(routerMocks.back).toHaveBeenCalledTimes(1)
    expect(routerMocks.replace).not.toHaveBeenCalled()

    mounted.splice(0).forEach(item => item.unmount())
    routerMocks.options.history.state = { back: '/license/users?user=user-1&tab=redemptions' }
    const fromUser = await mountList()
    await fromUser.get('[data-testid="card-batch-detail-close"]').trigger('click')
    expect(routerMocks.back).toHaveBeenCalledTimes(1)
    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { keep: '1' } })
  })

  it('refreshes the list after a revocation inside the dialog', async () => {
    setupStores('app-1')
    route.query = { batch: 'batch-trial' }
    const wrapper = await mountList()

    await wrapper.get('[data-testid="card-batch-detail-dialog"]').get('[data-testid="card-batch-card-revoke"]').trigger('click')
    await buttonByText(wrapper, '吊销').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/batch-trial/cards/card-1/revoke')
    expect(listCalls()).toHaveLength(2)
    expect(mockedApiGet.mock.calls.filter(([url]) => url === '/license/cards/batch-trial')).toHaveLength(2)
  })

  it('revokes a whole batch only after its order number is typed', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    expect(row(wrapper, 1).find('[data-testid="card-batch-action-revoke"]').exists()).toBe(false)
    await row(wrapper, 0).get('[data-testid="card-batch-action-revoke"]').trigger('click')
    const confirm = () => buttonByText(wrapper, '吊销整批')
    expect(wrapper.get('[data-testid="card-batch-revoke-dialog"]').text()).toContain('ORD-TRIAL-1')
    expect(confirm().attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="card-batch-revoke-confirm"]').setValue('ORD-TRIAL-1')
    expect(confirm().attributes('disabled')).toBeUndefined()
    mockedApiPost.mockResolvedValueOnce({ data: { revoked: 3, reclaimed: 2 } })
    await confirm().trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/batch-trial/revoke', { confirm: 'ORD-TRIAL-1' })
    expect(toast.success).toHaveBeenCalledWith('已吊销 3 张，其中 2 张已兑换、权益已扣回')
    expect(wrapper.find('[data-testid="card-batch-revoke-dialog"]').exists()).toBe(false)
    expect(listCalls()).toHaveLength(2)
  })

  it('issues trial cards and shows their numbers once', async () => {
    setupStores('app-1')
    const createObjectURL = vi.fn(() => 'blob:codes')
    Object.defineProperty(URL, 'createObjectURL', { configurable: true, value: createObjectURL })
    Object.defineProperty(URL, 'revokeObjectURL', { configurable: true, value: vi.fn() })
    const downloads: string[] = []
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      downloads.push(this.download)
    })
    const wrapper = await mountList()

    await clickHeader('card-batch-issue-button')
    expect(wrapper.get('[data-testid="trial-card-allowance"]').text().replace(/\s+/g, ' ')).toContain('免费在外 3 / 200')
    expect(wrapper.find('[data-testid="trial-card-coins"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="trial-card-issue-dialog"]').text()).not.toContain('永久')
    expect(wrapper.get('[data-testid="trial-card-issue-dialog"]').attributes('show-close')).toBe('false')
    expect(wrapper.find('[data-testid="trial-card-issue-close"]').exists()).toBe(true)

    await wrapper.get('[data-testid="trial-card-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('请填写用途备注')
    expect(mockedApiPost).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="trial-card-count"]').setValue('2')
    await wrapper.get('[data-testid="trial-card-remark"]').setValue(' 补偿停服 ')
    mockedApiPost.mockResolvedValueOnce({
      data: { batch: { ...batches[0], id: 'batch-new', order_no: 'ORD-NEW-1' }, codes: ['AAAAA-BBBBB-CCCCC-DDDDD', 'EEEEE-FFFFF-GGGGG-HHHHH'] }
    })
    await wrapper.get('[data-testid="trial-card-submit"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/trial', { app_id: 'app-1', item_code: 'Days', count: 2, remark: '补偿停服' })
    const result = wrapper.get('[data-testid="trial-card-result"]')
    expect(result.attributes('dismissible')).toBe('false')
    expect(result.find('[data-dialog-header-close]').exists()).toBe(false)
    expect(result.text()).toContain('AAAAA-BBBBB-CCCCC-DDDDD')
    expect(result.text()).toContain('ORD-NEW-1')
    expect(listCalls()).toHaveLength(2)

    await wrapper.get('[data-testid="trial-card-copy"]').trigger('click')
    expect(clipboard.copy).toHaveBeenCalledWith('AAAAA-BBBBB-CCCCC-DDDDD\nEEEEE-FFFFF-GGGGG-HHHHH')
    await wrapper.get('[data-testid="trial-card-download"]').trigger('click')
    expect(downloads).toEqual(['hexlm-trial-ORD-NEW-1.txt'])

    await buttonByText(wrapper, '我已保存，关闭').trigger('click')
    expect(wrapper.find('[data-testid="trial-card-result"]').exists()).toBe(false)
  })

  it('locks the trial form at the cap and retries a failed allowance read in place', async () => {
    setupStores('app-1')
    let allowanceCalls = 0
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/cards') return { data: { items: batches.map(item => ({ ...item })), total: 2 } }
      allowanceCalls += 1
      if (allowanceCalls === 2) throw { status: 500, message: 'down' }
      return { data: { ...allowance, live: 200, remaining: 0 } }
    })
    const wrapper = await mountList()

    await clickHeader('card-batch-issue-button')
    expect(wrapper.find('[data-testid="trial-card-allowance-failed"]').exists()).toBe(true)
    expect(toast.error).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="trial-card-allowance-retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="trial-card-capped"]').text()).toContain('免费名额已到上限')
    for (const id of ['trial-card-count', 'trial-card-remark']) {
      expect(wrapper.get(`[data-testid="${id}"]`).attributes('disabled')).toBeDefined()
    }
    expect(wrapper.get('[data-testid="trial-card-submit"]').attributes('disabled')).toBeDefined()
  })

  it('issues custom minutes on a timed line and coins on a coin line', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    await clickHeader('card-batch-issue-button')
    const tier = wrapper.findAllComponents({ name: 'Select' }).find(select => select.props('modelValue') === 'Days')
    if (!tier) throw new Error('Tier select not found')
    tier.vm.$emit('update:modelValue', 'Time-Cstm')
    await flushPromises()
    await wrapper.get('[data-testid="trial-card-minutes"]').setValue('90')
    await wrapper.get('[data-testid="trial-card-remark"]').setValue('活动')
    mockedApiPost.mockResolvedValueOnce({ data: { batch: batches[0], codes: [] } })
    await wrapper.get('[data-testid="trial-card-submit"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenLastCalledWith('/license/cards/trial', { app_id: 'app-1', item_code: 'Time-Cstm:90', count: 1, remark: '活动' })

    mounted.splice(0).forEach(item => item.unmount())
    mockResponses(batches, 2, 'coin')
    const coinWrapper = await mountList()
    await clickHeader('card-batch-issue-button')
    await coinWrapper.get('[data-testid="trial-card-coins"]').setValue('500')
    await coinWrapper.get('[data-testid="trial-card-remark"]').setValue('活动')
    mockedApiPost.mockResolvedValueOnce({ data: { batch: batches[0], codes: [] } })
    await coinWrapper.get('[data-testid="trial-card-submit"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenLastCalledWith('/license/cards/trial', { app_id: 'app-1', item_code: 'Coin-Cstm:500', count: 1, remark: '活动' })
  })

  it('looks up a card by its number and revokes it', async () => {
    setupStores('app-1')
    const wrapper = await mountList()
    const lookup = (state: string) => ({
      data: {
        card: { id: 'card-1', index: 2, state, expires_at: '2026-10-05T00:00:00Z', redeemed_at: null, revoked_at: null, redeemed_by: null },
        batch: batches[0]
      }
    })

    await clickHeader('card-batch-lookup-button')
    mockedApiPost.mockRejectedValueOnce({ status: 404, message: '没有找到这张卡' })
    await wrapper.get('[data-testid="card-lookup-code"]').setValue('wrong')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('[data-testid="card-lookup-not-found"]').exists()).toBe(true)

    mockedApiPost.mockResolvedValueOnce(lookup('unused'))
    await wrapper.get('[data-testid="card-lookup-code"]').setValue('aaaaa-bbbbb-ccccc-ddddd')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenLastCalledWith('/license/cards/lookup', { app_id: 'app-1', code: 'aaaaa-bbbbb-ccccc-ddddd' })
    const result = wrapper.get('[data-testid="card-lookup-result"]')
    expect(result.get('[data-testid="card-lookup-state"]').text()).toBe('未兑')
    expect(result.text()).toContain('订单 ORD-TRIAL-1 的第 2 张')

    await wrapper.get('[data-testid="card-lookup-revoke"]').trigger('click')
    expect(wrapper.get('[data-testid="card-lookup-revoke-notice"]').text()).toContain('当场作废')
    mockedApiPost.mockResolvedValueOnce({ data: { revoked: 1, reclaimed: 0 } }).mockResolvedValueOnce(lookup('revoked'))
    await wrapper.get('[data-testid="card-lookup-revoke-confirm"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/cards/revoke-code', { app_id: 'app-1', code: 'aaaaa-bbbbb-ccccc-ddddd' })
    expect(toast.success).toHaveBeenCalledWith('已吊销 1 张')
    expect(wrapper.get('[data-testid="card-lookup-state"]').text()).toBe('吊销')
    expect(wrapper.find('[data-testid="card-lookup-revoke"]').exists()).toBe(false)
    expect(listCalls()).toHaveLength(2)

    await wrapper.get('[data-testid="card-lookup-open-batch"]').trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ query: { batch: 'batch-trial' } })
    expect(wrapper.find('[data-testid="card-lookup-dialog"]').exists()).toBe(false)
  })

  it('tells an empty filter result apart from a line without batches', async () => {
    setupStores('app-1')
    mockResponses([])
    const wrapper = await mountList()

    expect(wrapper.get('[data-testid="card-batch-empty"]').text()).toContain('还没有卡密批次')
    expect(wrapper.find('[data-testid="card-batch-empty-filtered"]').exists()).toBe(false)
    await wrapper.get('[data-testid="card-batch-empty-issue"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="trial-card-issue-dialog"]').exists()).toBe(true)
    await buttonByText(wrapper, '取消').trigger('click')

    await wrapper.get('[data-testid="card-batch-source-filter-wholesale"]').trigger('click')
    await wrapper.get('[data-testid="card-batch-search-input"]').setValue('ORD-NONE')
    await flushPromises()
    expect(wrapper.get('[data-testid="card-batch-empty-filtered"]').text()).toContain('没有匹配的批次')
    expect(wrapper.find('[data-testid="card-batch-empty"]').exists()).toBe(false)

    await wrapper.get('[data-testid="card-batch-clear-filters"]').trigger('click')
    await flushPromises()
    expect(lastListConfig()).toEqual({ params: { app_id: 'app-1', page: 1, page_size: 20 } })
    expect(wrapper.get<HTMLInputElement>('[data-testid="card-batch-search-input"]').element.value).toBe('')
  })

  it('says the trial allowance is unavailable instead of hiding it', async () => {
    setupStores('app-1')
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/cards') return { data: { items: batches.map(item => ({ ...item })), total: 2 } }
      throw { status: 500, message: 'down' }
    })
    const wrapper = await mountList()

    expect(rows(wrapper)).toHaveLength(2)
    expect(document.querySelector('[data-testid="card-batch-footer-allowance"]')?.textContent?.trim()).toContain('免费额度暂不可用')
  })

  it('styles every batch source the same and tells them apart by text only', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    // The wide-screen source column; phones show the same badge beside the batch number instead.
    const badges = wrapper.findAll('[data-testid="card-batch-source-cell"] [data-testid="card-batch-source"]')
    expect(badges.map(badge => badge.text())).toEqual(['试用', '批发'])
    expect(new Set(badges.map(badge => badge.classes().join(' '))).size).toBe(1)
    expect(badges[0]?.classes().some(name => /warning|success|destructive|primary/.test(name))).toBe(false)
  })

  it('drops a lookup result once the number is edited, retries failures in place and never revokes expired cards', async () => {
    setupStores('app-1')
    const wrapper = await mountList()
    const card = (state: string) => ({
      data: {
        card: { id: 'card-1', index: 1, state, expires_at: '2026-10-05T00:00:00Z', redeemed_at: null, revoked_at: null, redeemed_by: null },
        batch: batches[0]
      }
    })

    await clickHeader('card-batch-lookup-button')
    mockedApiPost.mockResolvedValueOnce(card('unused'))
    await wrapper.get('[data-testid="card-lookup-code"]').setValue('aaaaa-bbbbb-ccccc-ddddd')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('[data-testid="card-lookup-revoke"]').exists()).toBe(true)

    await wrapper.get('[data-testid="card-lookup-code"]').setValue('eeeee-fffff-ggggg-hhhhh')
    expect(wrapper.find('[data-testid="card-lookup-result"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="card-lookup-revoke"]').exists()).toBe(false)

    mockedApiPost.mockRejectedValueOnce({ status: 500, message: 'down' })
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('[data-testid="card-lookup-failed"]').exists()).toBe(true)
    expect(toast.error).not.toHaveBeenCalled()

    mockedApiPost.mockResolvedValueOnce(card('expired'))
    await wrapper.get('[data-testid="card-lookup-retry"]').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenLastCalledWith('/license/cards/lookup', { app_id: 'app-1', code: 'eeeee-fffff-ggggg-hhhhh' })
    expect(wrapper.get('[data-testid="card-lookup-state"]').text()).toBe('过期')
    expect(wrapper.find('[data-testid="card-lookup-revoke"]').exists()).toBe(false)
  })

  it('opens the redeemer of a looked-up card in the user profile dialog', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    await clickHeader('card-batch-lookup-button')
    mockedApiPost.mockResolvedValueOnce({
      data: {
        card: {
          id: 'card-1', index: 1, state: 'redeemed', expires_at: '2026-10-05T00:00:00Z', redeemed_at: '2026-09-20T00:00:00Z', revoked_at: null,
          redeemed_by: { id: 'user-1', mode: 'account', user_name: 'alice', email_masked: '', phone_masked: '', dog_serial: null }
        },
        batch: batches[0]
      }
    })
    await wrapper.get('[data-testid="card-lookup-code"]').setValue('aaaaa-bbbbb-ccccc-ddddd')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('[data-testid="card-lookup-redeemer"]').trigger('click')

    expect(routerMocks.push).toHaveBeenCalledWith({ path: '/license/users', query: { user: 'user-1' } })
    expect(wrapper.find('[data-testid="card-lookup-dialog"]').exists()).toBe(false)
  })

  it('keeps the old batches with one banner when a refresh fails', async () => {
    setupStores('app-1')
    const wrapper = await mountList()
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/cards') throw { status: 500, message: '服务不可用' }
      return { data: allowance }
    })

    await wrapper.findComponent({ name: 'CardBatchListToolbar' }).vm.$emit('refresh')
    await flushPromises()

    expect(rows(wrapper)).toHaveLength(2)
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的卡密批次')
    expect(toast.error).not.toHaveBeenCalled()
  })

  it('shows the error state when batches fail to load', async () => {
    setupStores('app-1')
    mockedApiGet.mockImplementation(async (url: string) => {
      if (url === '/license/cards') throw { status: 500, message: '服务不可用' }
      return { data: allowance }
    })
    const wrapper = await mountList()

    expect(toast.error).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('卡密批次暂时不可用')
    expect(rows(wrapper)).toHaveLength(0)
  })

  describe('in the agent portal', () => {
    const agentBatch: CardBatch = { ...batches[0]!, id: 'agent-trial', order_no: 'ORD-AGENT-1', handler_kind: 'agent', handler_name: '华东代理' }

    function setupAgent(currentAppId: string | null) {
      useUserStore().setLogin('agent-token', { username: 'agent', role: 'agent', granted_cfg: [] })
      useAppStore().setCurrentApp(currentAppId)
    }

    function mockAgentResponses(items: CardBatch[] = [agentBatch]) {
      mockedApiGet.mockImplementation(async (url: string, config?: AxiosRequestConfig) => {
        if (url === '/agent/license/cards') return { data: { items: items.map(item => ({ ...item })), total: items.length } }
        if (url === '/agent/license/cards/allowance') return { data: { ...allowance } }
        if (url === '/agent/license/cards/agent-trial') return { data: { ...agentBatch } }
        if (url === '/agent/license/cards/agent-trial/cards') {
          return { data: { items: [
            { id: 'card-1', index: 1, state: 'redeemed', expires_at: '2026-10-05T00:00:00Z', redeemed_at: '2026-09-20T00:00:00Z', revoked_at: null,
              redeemed_by: { id: 'user-1', mode: 'account', user_name: 'alice', email_masked: '', phone_masked: '', dog_serial: null } },
            { id: 'card-2', index: 2, state: 'unused', expires_at: '2026-10-05T00:00:00Z', redeemed_at: null, revoked_at: null, redeemed_by: null },
          ].filter(card => !config?.params?.state || card.state === config.params.state) } }
        }
        throw new Error(`Unexpected GET ${url}`)
      })
    }

    function agentListCalls() {
      return mockedApiGet.mock.calls.filter(([url]) => url === '/agent/license/cards')
    }

    it('lists his batches from the agent API with three source filters and no revoking', async () => {
      setupAgent('app-1')
      mockAgentResponses()
      prefetchMocks.takeAdminRoutePrefetch.mockReturnValue({ list: { items: [], total: 0 } })
      const wrapper = await mountList()

      expect(prefetchMocks.takeAdminRoutePrefetch).not.toHaveBeenCalled()
      expect(agentListCalls()).toEqual([['/agent/license/cards', { params: { app_id: 'app-1', page: 1, page_size: 20 } }]])
      expect(listCalls()).toHaveLength(0)
      expect(mockedApiGet).toHaveBeenCalledWith('/agent/license/cards/allowance', { params: { app_id: 'app-1' } })
      const sources = wrapper.findAll('[data-testid^="card-batch-source-filter-"]')
        .filter(item => item.attributes('data-testid') !== 'card-batch-source-filter-select')
        .map(item => item.text().trim())
      expect(sources).toEqual(['全部批次', '发放试用', '游商批发'])
      expect(rows(wrapper)).toHaveLength(1)
      expect(row(wrapper, 0).find('[data-testid="card-batch-action-revoke"]').exists()).toBe(false)
      expect(document.querySelector('[data-testid="card-batch-issue-button"]')).not.toBeNull()
      expect(document.querySelector('[data-testid="card-batch-lookup-button"]')).not.toBeNull()
    })

    it('opens a batch without revoking and sends its redeemer to his own user page', async () => {
      setupAgent('app-1')
      mockAgentResponses()
      route.query = { batch: 'agent-trial' }
      const wrapper = await mountList()

      const dialog = wrapper.get('[data-testid="card-batch-detail-dialog"]')
      expect(dialog.text()).toContain('ORD-AGENT-1')
      expect(dialog.find('[data-testid="card-batch-detail-revoke"]').exists()).toBe(false)
      expect(dialog.find('[data-testid="card-batch-detail-revoke-mobile"]').exists()).toBe(false)
      expect(dialog.find('[data-testid="card-batch-card-revoke"]').exists()).toBe(false)
      expect(dialog.find('[data-testid="card-batch-card-actions"]').exists()).toBe(false)
      await dialog.get('[data-testid="card-batch-card-redeemer-link"]').trigger('click')
      expect(routerMocks.push).toHaveBeenCalledWith({ path: '/agent-portal/users', query: { user: 'user-1' } })
    })

    it('looks a card up among his batches without offering to revoke it', async () => {
      setupAgent('app-1')
      mockAgentResponses()
      const wrapper = await mountList()

      await clickHeader('card-batch-lookup-button')
      mockedApiPost.mockRejectedValueOnce({ status: 404, message: '没有这张卡，或者它不是你发出的' })
      await wrapper.get('[data-testid="card-lookup-code"]').setValue('someone-elses-card')
      await wrapper.get('form').trigger('submit')
      await flushPromises()
      expect(mockedApiPost).toHaveBeenLastCalledWith('/agent/license/cards/lookup', { app_id: 'app-1', code: 'someone-elses-card' })
      expect(wrapper.get('[data-testid="card-lookup-not-found"]').text()).toBe('没有这张卡，或者它不是你发出的。')

      mockedApiPost.mockResolvedValueOnce({ data: {
        card: { id: 'card-2', index: 2, state: 'unused', expires_at: '2026-10-05T00:00:00Z', redeemed_at: null, revoked_at: null, redeemed_by: null },
        batch: agentBatch
      } })
      await wrapper.get('[data-testid="card-lookup-code"]').setValue('aaaaa-bbbbb-ccccc-ddddd')
      await wrapper.get('form').trigger('submit')
      await flushPromises()
      expect(wrapper.get('[data-testid="card-lookup-state"]').text()).toBe('未兑')
      expect(wrapper.find('[data-testid="card-lookup-revoke"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="card-lookup-open-batch"]').exists()).toBe(true)
    })

    it('issues trial cards through the agent API', async () => {
      setupAgent('app-1')
      mockAgentResponses([])
      mockedApiPost.mockResolvedValueOnce({ data: { batch: agentBatch, codes: ['AAAAA-BBBBB-CCCCC-DDDDD'] } })
      const wrapper = await mountList()

      await wrapper.get('[data-testid="card-batch-empty-issue"]').trigger('click')
      await flushPromises()
      expect(mockedApiGet).toHaveBeenCalledWith('/agent/license/cards/allowance', { params: { app_id: 'app-1' } })
      await wrapper.get('[data-testid="trial-card-remark"]').setValue('推广')
      await wrapper.get('[data-testid="trial-card-submit"]').trigger('click')
      await flushPromises()
      expect(mockedApiPost).toHaveBeenCalledWith('/agent/license/cards/trial', { app_id: 'app-1', item_code: 'Days', count: 1, remark: '推广' })
    })

    it('says when he has no authorized line', async () => {
      setupAgent(null)
      const wrapper = await mountList()

      expect(mockedApiGet).not.toHaveBeenCalled()
      expect(wrapper.get('[data-testid="card-batch-empty-lines"]').text()).toBe('还没有授权的软件线，请联系会长')
    })
  })
})
