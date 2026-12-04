import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { reactive } from 'vue'
import EndUserList from './EndUserList.vue'
import EndUserListToolbar from './components/EndUserListToolbar.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { EndUserEntitlement, EndUserListItem } from '@/types/endUser'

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
  path: '/license/users',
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
    post: vi.fn(),
    delete: vi.fn()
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
    useClipboard: () => ({ copy: vi.fn() }),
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
const mockedApiDelete = vi.mocked(api.delete)

function entitlement(overrides: Partial<EndUserEntitlement> = {}): EndUserEntitlement {
  return {
    expires_at: '2026-12-31T00:00:00Z',
    active_tier: 'Mont',
    permanent: false,
    coin_balance: 0,
    freeze_until: null,
    trial_grant: false,
    active_edition_id: null,
    ...overrides
  }
}

const users: EndUserListItem[] = [
  {
    id: 'eu-account-1',
    app_id: 'app-1',
    mode: 'account',
    user_name: 'alpha',
    email_masked: 'a***@example.com',
    phone_masked: '',
    dog_serial: null,
    level: 2,
    created_at: '2026-09-01T00:00:00Z',
    last_seen_at: '2026-09-20T03:04:00Z',
    state: 'active',
    held: false, oauth_bindings: [], account_login_open: true,
    entitlement: entitlement({ coin_balance: 30 })
  },
  {
    id: 'eu-hardkey-2',
    app_id: 'app-1',
    mode: 'hardkey',
    user_name: null,
    email_masked: '',
    phone_masked: '',
    dog_serial: 'DOG-0001',
    level: 0,
    created_at: '2026-09-02T00:00:00Z',
    last_seen_at: null,
    state: 'expired',
    held: true, oauth_bindings: [], account_login_open: true,
    entitlement: entitlement({ expires_at: null, active_tier: '' })
  }
]

function setupStores(currentAppId: string | null) {
  useUserStore().setLogin('admin-token', { username: 'admin', role: 'admin' })
  useAppStore().setCurrentApp(currentAppId)
}

function mockUsersResponse(items = users, total = items.length) {
  mockedApiGet.mockResolvedValue({ data: { items: items.map(item => ({ ...item })), total } })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiDelete.mockResolvedValue({ data: {} })
}

// The list and the detail dialog on top of it read different paths.
function mockListAndDetail() {
  const profile = {
    ...users[0],
    organization_id: null,
    has_password: true,
    contact_verified_at: null,
    level_points: 120,
    promo_opt_out: false,
    hold: null,
    active_edition_name: null
  }
  mockedApiGet.mockImplementation(async (url: string) => {
    if (url === '/license/users') return { data: { items: users.map(item => ({ ...item })), total: users.length } }
    if (url === '/license/users/eu-account-1') return { data: { ...profile } }
    if (url === '/license/users/eu-account-1/devices') return { data: { items: [], summary: { bound: 0, quota: 1, free_used: 0, free_quota: 2, next_free_at: null } } }
    throw new Error(`Unexpected GET ${url}`)
  })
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


const mounted: Array<ReturnType<typeof mount>> = []

async function mountList() {
  const wrapper = mount(EndUserList, { attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

function rows(wrapper: ReturnType<typeof mount>) {
  return wrapper.findAll('[data-testid="end-user-row"]')
}

function row(wrapper: ReturnType<typeof mount>, index: number) {
  const item = rows(wrapper)[index]
  if (!item) throw new Error(`Row not found: ${index}`)
  return item
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').filter(item => item.text().trim() === text).pop()
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function listCalls() {
  return mockedApiGet.mock.calls.filter(([url]) => url === '/license/users')
}

function lastListConfig() {
  const calls = listCalls()
  return calls[calls.length - 1]?.[1]
}

describe('EndUserList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    document.body.innerHTML = '<div id="page-header-actions"></div><div id="page-footer-actions"></div>'
    vi.clearAllMocks()
    route.path = '/license/users'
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
    mockUsersResponse()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('does not request users without a current app', async () => {
    setupStores(null)
    const wrapper = await mountList()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('还没有软件线，请先创建应用')
    expect(wrapper.get('[data-testid="end-user-search-input"]').attributes('disabled')).toBeDefined()
  })

  it('uses the prefetched first page without requesting again', async () => {
    setupStores('app-1')
    prefetchMocks.takeAdminRoutePrefetch.mockReturnValue({ list: { items: users.map(user => ({ ...user })), total: 2 } })

    const wrapper = await mountList()

    expect(prefetchMocks.takeAdminRoutePrefetch).toHaveBeenCalledWith('/license/users', 'app-1')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(rows(wrapper)).toHaveLength(2)
  })

  it('loads the current app users and renders display names, rights and states', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    expect(mockedApiGet).toHaveBeenCalledWith('/license/users', { params: { app_id: 'app-1', page: 1, page_size: 20 } })
    const names = wrapper.findAll('[data-testid="end-user-name"]').map(item => item.text())
    expect(names).toEqual(['alpha', 'DOG-0001'])
    expect(row(wrapper, 0).text()).toContain('月卡')
    expect(row(wrapper, 0).get('[data-testid="end-user-coins"]').text()).toContain('30')
    expect(row(wrapper, 1).text()).toContain('未开通时长')
    expect(row(wrapper, 1).text()).toContain('从未认证')
    expect(document.querySelector('[data-testid="end-user-footer-count"]')?.textContent).toContain('全部用户 2 人')
  })

  it('sends status, mode and search filters and restarts from the first page', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    await wrapper.get('[data-testid="end-user-status-filter-held"]').trigger('click')
    await flushPromises()
    expect(lastListConfig()).toEqual({ params: { app_id: 'app-1', page: 1, page_size: 20, status: 'held' } })

    const toolbar = wrapper.findComponent(EndUserListToolbar)
    toolbar.vm.$emit('update:modeFilter', 'hardkey')
    toolbar.vm.$emit('update:searchField', 'dog')
    await flushPromises()
    await wrapper.get('[data-testid="end-user-search-input"]').setValue(' DOG-0001 ')
    await flushPromises()

    expect(lastListConfig()).toEqual({
      params: { app_id: 'app-1', page: 1, page_size: 20, status: 'held', mode: 'hardkey', field: 'dog', keyword: 'DOG-0001' }
    })
    expect(wrapper.get<HTMLInputElement>('[data-testid="end-user-search-input"]').attributes('placeholder')).toBe('输入完整硬锁号')
  })

  it('pages through the list', async () => {
    setupStores('app-1')
    mockUsersResponse(users, 45)
    const wrapper = await mountList()

    await wrapper.get('[data-testid="end-user-pagination-next"]').trigger('click')
    await flushPromises()

    expect(lastListConfig()).toEqual({ params: { app_id: 'app-1', page: 2, page_size: 20 } })
    expect(wrapper.text()).toContain('2 / 3')
  })

  it('opens the detail dialog from a row but not from its action cell, keeping the list query', async () => {
    setupStores('app-1')
    route.query = { keep: '1' }
    const wrapper = await mountList()

    await row(wrapper, 1).get('[data-testid="end-user-actions-cell"]').trigger('click')
    expect(routerMocks.push).not.toHaveBeenCalled()

    await row(wrapper, 1).trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith({ query: { keep: '1', user: 'eu-hardkey-2', tab: 'profile' } })

    await row(wrapper, 0).get('[data-testid="end-user-action-detail"]').trigger('click')
    expect(routerMocks.push).toHaveBeenLastCalledWith({ query: { keep: '1', user: 'eu-account-1', tab: 'profile' } })
  })

  it('shows the identity and tab named in the URL over the list and keeps the tab there', async () => {
    setupStores('app-1')
    mockListAndDetail()
    followNavigation()
    route.query = { user: 'eu-account-1', tab: 'devices' }
    const wrapper = await mountList()

    expect(rows(wrapper)).toHaveLength(2)
    expect(wrapper.get('[data-testid="end-user-detail-name"]').text()).toBe('alpha')
    expect(mockedApiGet).toHaveBeenCalledWith('/license/users/eu-account-1/devices')
    expect(wrapper.text()).toContain('还没有绑定设备')

    await wrapper.get('[data-testid="end-user-detail-tab-rights"]').trigger('mousedown', { button: 0 })
    await flushPromises()
    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { user: 'eu-account-1', tab: 'rights' } })
    expect(routerMocks.push).not.toHaveBeenCalled()
  })

  it('steps back to close a dialog opened from the list', async () => {
    setupStores('app-1')
    mockListAndDetail()
    route.query = { keep: '1', user: 'eu-account-1', tab: 'profile' }
    routerMocks.options.history.state = { back: '/license/users?keep=1' }
    const wrapper = await mountList()

    await wrapper.get('[data-testid="end-user-detail-close"]').trigger('click')
    await wrapper.get('[data-testid="end-user-detail-close"]').trigger('click')

    expect(routerMocks.back).toHaveBeenCalledTimes(1)
    expect(routerMocks.replace).not.toHaveBeenCalled()
  })

  it('drops the dialog from the address in place when it was opened from a link or another page', async () => {
    setupStores('app-1')
    mockListAndDetail()
    route.query = { keep: '1', user: 'eu-account-1', tab: 'profile' }
    routerMocks.options.history.state = { back: '/license/cards/batch-1' }
    const wrapper = await mountList()

    await wrapper.get('[data-testid="end-user-detail-close"]').trigger('click')

    expect(routerMocks.back).not.toHaveBeenCalled()
    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { keep: '1' } })
  })

  it('refreshes the row after an action in the dialog and closes the dialog after an erase', async () => {
    setupStores('app-1')
    mockListAndDetail()
    followNavigation()
    route.query = { user: 'eu-account-1', tab: 'profile' }
    const wrapper = await mountList()
    const dialog = () => wrapper.get('[data-testid="end-user-detail-dialog"]')

    await dialog().get('[data-testid="end-user-action-hold"]').trigger('click')
    await buttonByText(wrapper, '冻结').trigger('click')
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-account-1/hold')
    expect(listCalls()).toHaveLength(2)
    expect(mockedApiGet.mock.calls.filter(([url]) => url === '/license/users/eu-account-1')).toHaveLength(2)

    await dialog().get('[data-testid="end-user-action-erase"]').trigger('click')
    await wrapper.get('[data-testid="end-user-erase-confirm"]').setValue('eu-account-1')
    await buttonByText(wrapper, '注销').trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/license/users/eu-account-1', { data: { confirm: 'eu-account-1' } })
    expect(routerMocks.replace).toHaveBeenCalledWith({ query: {} })
    expect(wrapper.find('[data-testid="end-user-detail-dialog"]').exists()).toBe(false)
    expect(listCalls()).toHaveLength(3)
  })

  it('offers actions by sign-in mode and hold state', async () => {
    setupStores('app-1')
    const wrapper = await mountList()
    const account = row(wrapper, 0)
    const hardkey = row(wrapper, 1)

    expect(account.find('[data-testid="end-user-action-reset-password"]').exists()).toBe(true)
    expect(account.find('[data-testid="end-user-action-report-lost-dog"]').exists()).toBe(false)
    expect(account.find('[data-testid="end-user-action-swap-dog"]').exists()).toBe(false)
    expect(account.find('[data-testid="end-user-action-hold"]').exists()).toBe(true)
    expect(account.find('[data-testid="end-user-action-release"]').exists()).toBe(false)

    expect(hardkey.find('[data-testid="end-user-action-reset-password"]').exists()).toBe(false)
    expect(hardkey.find('[data-testid="end-user-action-report-lost-dog"]').exists()).toBe(true)
    expect(hardkey.find('[data-testid="end-user-action-swap-dog"]').exists()).toBe(true)
    expect(hardkey.find('[data-testid="end-user-action-hold"]').exists()).toBe(false)
    expect(hardkey.find('[data-testid="end-user-action-release"]').exists()).toBe(true)
  })

  it('creates an account and shows its first password once', async () => {
    setupStores('app-1')
    mockedApiPost.mockResolvedValueOnce({ data: { ...users[0], id: 'eu-new', user_name: 'bravo' } })
    const wrapper = await mountList()

    document.querySelector<HTMLButtonElement>('[data-testid="end-user-create-button"]')?.click()
    await flushPromises()
    expect(wrapper.get('[data-testid="end-user-create-dialog"]').attributes('show-close')).toBe('false')
    expect(wrapper.find('[data-testid="end-user-create-close"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="end-user-create-description"]').classes()).toContain('max-sm:hidden')
    await wrapper.get('[data-testid="end-user-create-name"]').setValue(' bravo ')
    const password = wrapper.get<HTMLInputElement>('[data-testid="end-user-create-password"]').element.value
    expect(password.length).toBeGreaterThanOrEqual(8)

    await wrapper.get('[data-testid="end-user-create-submit"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users', {
      app_id: 'app-1',
      user_name: 'bravo',
      email: '',
      phone: '',
      password
    })
    const result = wrapper.get('[data-testid="end-user-create-result"]')
    expect(result.attributes('dismissible')).toBe('false')
    // The one-time result keeps its own conventions: no header close button, only the saved-and-close button.
    expect(result.find('[data-dialog-header-close]').exists()).toBe(false)
    expect(result.text()).toContain('bravo')
    expect(result.text()).toContain(password)
    expect(listCalls()).toHaveLength(2)
  })

  it('refuses to create an account without any identifier', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    document.querySelector<HTMLButtonElement>('[data-testid="end-user-create-button"]')?.click()
    await flushPromises()
    await wrapper.get('[data-testid="end-user-create-submit"]').trigger('click')

    expect(toast.warning).toHaveBeenCalledWith('请至少填写用户名、邮箱、手机中的一项')
    expect(mockedApiPost).not.toHaveBeenCalled()
  })

  it('holds and releases a user after confirmation and reloads the list', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    await row(wrapper, 0).get('[data-testid="end-user-action-hold"]').trigger('click')
    expect(wrapper.get('[data-testid="end-user-action-dialog"]').text()).toContain('冻结用户')
    await buttonByText(wrapper, '冻结').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-account-1/hold')
    expect(toast.success).toHaveBeenCalledWith('已冻结')
    expect(wrapper.find('[data-testid="end-user-action-dialog"]').exists()).toBe(false)

    await row(wrapper, 1).get('[data-testid="end-user-action-release"]').trigger('click')
    await buttonByText(wrapper, '解冻').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-hardkey-2/release')
    expect(listCalls()).toHaveLength(3)
  })

  it('reports a lost dog after confirmation', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    await row(wrapper, 1).get('[data-testid="end-user-action-report-lost-dog"]').trigger('click')
    // The notice says where the replacement dog goes once it arrives.
    expect(wrapper.get('[data-testid="end-user-action-panel"]').text()).toContain('补发的硬锁到了用"换绑新硬锁"录入')
    expect(wrapper.get('[data-testid="end-user-action-notice-short"]').text()).toBe('旧硬锁作废，补发后换绑新硬锁')
    await buttonByText(wrapper, '挂失').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-hardkey-2/report-lost-dog')
    expect(toast.success).toHaveBeenCalledWith('已挂失')
  })

  it('swaps in a new dog and reloads the list', async () => {
    setupStores('app-1')
    mockedApiPost.mockResolvedValueOnce({ data: { message: '已换绑', serial: 'DOG-0002' } })
    const wrapper = await mountList()

    await row(wrapper, 1).get('[data-testid="end-user-action-swap-dog"]').trigger('click')
    expect(wrapper.get('[data-testid="end-user-dog-swap-current"]').text()).toBe('当前 DOG-0001')
    await wrapper.get('[data-testid="end-user-dog-swap-submit"]').trigger('click')
    expect(toast.warning).toHaveBeenCalledWith('新硬锁的序列号与公钥都要填')
    expect(mockedApiPost).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="end-user-dog-swap-serial"]').setValue(' dog-0002 ')
    await wrapper.get('[data-testid="end-user-dog-swap-public-key"]').setValue(` ${'b'.repeat(64)} `)
    await wrapper.get('[data-testid="end-user-dog-swap-submit"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-hardkey-2/swap-dog', { serial: 'dog-0002', key_ver: 'ed25519', public_key: 'b'.repeat(64) })
    expect(toast.success).toHaveBeenCalledWith('已换绑 DOG-0002')
    expect(wrapper.find('[data-testid="end-user-dog-swap-dialog"]').exists()).toBe(false)
    expect(listCalls()).toHaveLength(2)
  })

  it('keeps the swap form open when the server refuses the new dog', async () => {
    setupStores('app-1')
    mockedApiPost.mockRejectedValueOnce({ status: 409, code: 'conflict', message: '序列号已登记' })
    const wrapper = await mountList()

    await row(wrapper, 1).get('[data-testid="end-user-action-swap-dog"]').trigger('click')
    await wrapper.get('[data-testid="end-user-dog-swap-serial"]').setValue('DOG-0001')
    await wrapper.get('[data-testid="end-user-dog-swap-public-key"]').setValue('b'.repeat(64))
    await wrapper.get('[data-testid="end-user-dog-swap-submit"]').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('序列号已登记')
    expect(wrapper.get<HTMLInputElement>('[data-testid="end-user-dog-swap-serial"]').element.value).toBe('DOG-0001')
    expect(listCalls()).toHaveLength(1)
  })

  it('erases a user only after the identity ID is typed', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    await row(wrapper, 0).get('[data-testid="end-user-action-erase"]').trigger('click')
    const confirmButton = () => buttonByText(wrapper, '注销')
    expect(confirmButton().attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="end-user-erase-confirm"]').setValue('eu-account')
    expect(confirmButton().attributes('disabled')).toBeDefined()
    await confirmButton().trigger('click')
    expect(mockedApiDelete).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="end-user-erase-confirm"]').setValue('eu-account-1')
    expect(confirmButton().attributes('disabled')).toBeUndefined()
    await confirmButton().trigger('click')
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('/license/users/eu-account-1', { data: { confirm: 'eu-account-1' } })
    expect(toast.success).toHaveBeenCalledWith('已注销')
    expect(listCalls()).toHaveLength(2)
  })

  it('shows a refused erase inside the dialog instead of a toast', async () => {
    setupStores('app-1')
    mockedApiDelete.mockRejectedValueOnce({ status: 409, message: '这个用户还有未到期的处置，先解除或等到期后再注销' })
    const wrapper = await mountList()

    await row(wrapper, 0).get('[data-testid="end-user-action-erase"]').trigger('click')
    await wrapper.get('[data-testid="end-user-erase-confirm"]').setValue('eu-account-1')
    await buttonByText(wrapper, '注销').trigger('click')
    await flushPromises()

    expect(toast.error).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="end-user-erase-refused"]').text()).toContain('未到期的处置')
    expect(wrapper.find('[data-testid="end-user-action-dialog"]').exists()).toBe(true)

    await buttonByText(wrapper, '取消').trigger('click')
    await row(wrapper, 0).get('[data-testid="end-user-action-erase"]').trigger('click')
    expect(wrapper.find('[data-testid="end-user-erase-refused"]').exists()).toBe(false)
  })

  it('shows the password rule in a phone wording beside the password field', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    await row(wrapper, 0).get('[data-testid="end-user-action-reset-password"]').trigger('click')
    const hint = wrapper.get('[data-testid="end-user-reset-dialog"] [data-testid="password-hint-short"]')
    expect(hint.text()).toBe('8-16 位，含大小写字母和数字')
    expect(hint.classes()).toContain('sm:hidden')
  })

  it('keeps the confirm dialog open when an action fails', async () => {
    setupStores('app-1')
    mockedApiPost.mockRejectedValueOnce({ status: 500, message: '用户正在被处置' })
    const wrapper = await mountList()

    await row(wrapper, 0).get('[data-testid="end-user-action-hold"]').trigger('click')
    await buttonByText(wrapper, '冻结').trigger('click')
    await flushPromises()

    expect(toast.error).toHaveBeenCalled()
    expect(wrapper.find('[data-testid="end-user-action-dialog"]').exists()).toBe(true)
  })

  it('resets an account password and shows the new one once', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    await row(wrapper, 0).get('[data-testid="end-user-action-reset-password"]').trigger('click')
    expect(wrapper.find('[data-testid="end-user-reset-close"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="end-user-reset-title"]').text()).toContain('重置口令')
    const password = wrapper.get<HTMLInputElement>('[data-testid="end-user-reset-password"]').element.value
    await wrapper.get('[data-testid="end-user-reset-submit"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-account-1/reset-password', { new_password: password })
    expect(wrapper.find('[data-testid="end-user-reset-dialog"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="end-user-reset-result"]').text()).toContain(password)
    expect(wrapper.get('[data-testid="end-user-reset-result"]').attributes('dismissible')).toBe('false')
    expect(wrapper.get('[data-testid="end-user-reset-result"]').find('[data-dialog-header-close]').exists()).toBe(false)
  })

  it('rejects a reset password that breaks the policy', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    await row(wrapper, 0).get('[data-testid="end-user-action-reset-password"]').trigger('click')
    await wrapper.get('[data-testid="end-user-reset-password"]').setValue('short')
    await wrapper.get('[data-testid="end-user-reset-submit"]').trigger('click')

    expect(toast.warning).toHaveBeenCalled()
    expect(mockedApiPost).not.toHaveBeenCalled()
  })

  it('downloads one user export as JSON', async () => {
    setupStores('app-1')
    const createObjectURL = vi.fn(() => 'blob:export')
    const revokeObjectURL = vi.fn()
    Object.defineProperty(URL, 'createObjectURL', { configurable: true, value: createObjectURL })
    Object.defineProperty(URL, 'revokeObjectURL', { configurable: true, value: revokeObjectURL })
    const clicked: string[] = []
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicked.push(this.download)
    })
    const wrapper = await mountList()
    mockedApiGet.mockResolvedValueOnce({ data: { identity: { id: 'eu-account-1' } } })

    await row(wrapper, 0).get('[data-testid="end-user-action-export"]').trigger('click')
    await flushPromises()
    expect(mockedApiGet).not.toHaveBeenCalledWith('/license/users/eu-account-1/export')
    expect(wrapper.get('[data-testid="end-user-action-dialog"]').text()).toContain('明文邮箱与手机')
    await buttonByText(wrapper, '导出').trigger('click')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/license/users/eu-account-1/export')
    expect(wrapper.find('[data-testid="end-user-action-dialog"]').exists()).toBe(false)
    expect(createObjectURL).toHaveBeenCalledTimes(1)
    expect(clicked).toEqual(['hexlm-user-eu-account-1.json'])
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:export')
    expect(toast.success).toHaveBeenCalledWith('已导出用户数据')
  })

  it('shows the error state when the list fails to load', async () => {
    setupStores('app-1')
    mockedApiGet.mockRejectedValueOnce({ status: 500, message: '服务不可用' })
    const wrapper = await mountList()

    expect(toast.error).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('用户档案暂时不可用')
    expect(rows(wrapper)).toHaveLength(0)
  })

  it('keeps the old rows with one banner when a refresh fails', async () => {
    setupStores('app-1')
    const wrapper = await mountList()
    mockedApiGet.mockRejectedValueOnce({ status: 500, message: '服务不可用' })

    await wrapper.findComponent(EndUserListToolbar).vm.$emit('refresh')
    await flushPromises()

    expect(rows(wrapper)).toHaveLength(2)
    expect(wrapper.text()).toContain('当前显示的是上次成功加载的用户档案')
    expect(toast.error).not.toHaveBeenCalled()
  })

  it('tells an empty filter result apart from a line without users', async () => {
    setupStores('app-1')
    mockUsersResponse([])
    const wrapper = await mountList()

    expect(wrapper.get('[data-testid="end-user-empty"]').text()).toContain('还没有用户')
    await wrapper.get('[data-testid="end-user-empty-create"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="end-user-create-dialog"]').exists()).toBe(true)
    await buttonByText(wrapper, '取消').trigger('click')

    const toolbar = wrapper.findComponent(EndUserListToolbar)
    toolbar.vm.$emit('update:modeFilter', 'hardkey')
    await wrapper.get('[data-testid="end-user-status-filter-held"]').trigger('click')
    await wrapper.get('[data-testid="end-user-search-input"]').setValue('nobody')
    await flushPromises()
    expect(wrapper.get('[data-testid="end-user-empty-filtered"]').text()).toContain('没有匹配的用户')
    expect(wrapper.find('[data-testid="end-user-empty"]').exists()).toBe(false)

    await wrapper.get('[data-testid="end-user-clear-filters"]').trigger('click')
    await flushPromises()
    expect(lastListConfig()).toEqual({ params: { app_id: 'app-1', page: 1, page_size: 20 } })
  })

  describe('in the agent portal', () => {
    function setupAgent(currentAppId: string | null, grants: string[] = []) {
      useUserStore().setLogin('agent-token', { username: 'agent', role: 'agent', granted_cfg: grants })
      useAppStore().setCurrentApp(currentAppId)
    }

    function agentListCalls() {
      return mockedApiGet.mock.calls.filter(([url]) => url === '/agent/license/users')
    }

    function menuItems(wrapper: ReturnType<typeof mount>, index: number) {
      return row(wrapper, index).findAll('[data-testid^="end-user-action-"]')
        .map(item => item.attributes('data-testid'))
        .filter(id => id !== 'end-user-action-trigger' && id !== 'end-user-action-menu')
    }

    it('lists his customers from the agent API without the owner prefetch or create button', async () => {
      setupAgent('app-1')
      prefetchMocks.takeAdminRoutePrefetch.mockReturnValue({ list: { items: [], total: 0 } })
      const wrapper = await mountList()

      expect(prefetchMocks.takeAdminRoutePrefetch).not.toHaveBeenCalled()
      expect(agentListCalls()).toEqual([['/agent/license/users', { params: { app_id: 'app-1', page: 1, page_size: 20 } }]])
      expect(listCalls()).toHaveLength(0)
      expect(rows(wrapper)).toHaveLength(2)
      expect(document.querySelector('[data-testid="end-user-create-button"]')).toBeNull()
      expect(wrapper.find('[data-testid="end-user-create-dialog"]').exists()).toBe(false)
    })

    it('offers only the detail without grants', async () => {
      setupAgent('app-1')
      const wrapper = await mountList()

      expect(menuItems(wrapper, 0)).toEqual(['end-user-action-detail'])
      expect(menuItems(wrapper, 1)).toEqual(['end-user-action-detail'])
    })

    it('adds the granted actions by sign-in mode and never hold, export or erase', async () => {
      setupAgent('app-1', ['UserPwdReset', 'DogSwap'])
      const wrapper = await mountList()

      expect(menuItems(wrapper, 0)).toEqual(['end-user-action-detail', 'end-user-action-reset-password'])
      expect(menuItems(wrapper, 1)).toEqual(['end-user-action-detail', 'end-user-action-report-lost-dog', 'end-user-action-swap-dog'])
    })

    it('keeps an action off the menu when only the other one is granted', async () => {
      setupAgent('app-1', ['DogSwap'])
      const wrapper = await mountList()

      expect(menuItems(wrapper, 0)).toEqual(['end-user-action-detail'])
      expect(menuItems(wrapper, 1)).toEqual(['end-user-action-detail', 'end-user-action-report-lost-dog', 'end-user-action-swap-dog'])
    })

    it('swaps a dog through the agent API', async () => {
      setupAgent('app-1', ['DogSwap'])
      mockedApiPost.mockResolvedValueOnce({ data: { message: '已换绑', serial: 'DOG-0002' } })
      const wrapper = await mountList()

      await row(wrapper, 1).get('[data-testid="end-user-action-swap-dog"]').trigger('click')
      await wrapper.get('[data-testid="end-user-dog-swap-serial"]').setValue('DOG-0002')
      await wrapper.get('[data-testid="end-user-dog-swap-public-key"]').setValue('b'.repeat(64))
      await wrapper.get('[data-testid="end-user-dog-swap-submit"]').trigger('click')
      await flushPromises()

      expect(mockedApiPost).toHaveBeenCalledWith('/agent/license/users/eu-hardkey-2/swap-dog', { serial: 'DOG-0002', key_ver: 'ed25519', public_key: 'b'.repeat(64) })
      expect(agentListCalls()).toHaveLength(2)
    })

    it('reports a lost dog through the agent API', async () => {
      setupAgent('app-1', ['DogSwap'])
      const wrapper = await mountList()

      await row(wrapper, 1).get('[data-testid="end-user-action-report-lost-dog"]').trigger('click')
      await buttonByText(wrapper, '挂失').trigger('click')
      await flushPromises()

      expect(mockedApiPost).toHaveBeenCalledWith('/agent/license/users/eu-hardkey-2/report-lost-dog')
      expect(agentListCalls()).toHaveLength(2)
    })

    it('says there is no authorized line and asks for none', async () => {
      setupAgent(null)
      const wrapper = await mountList()

      expect(mockedApiGet).not.toHaveBeenCalled()
      expect(wrapper.get('[data-testid="end-user-empty-lines"]').text()).toBe('还没有授权的软件线，请联系会长')
      expect(wrapper.text()).not.toContain('请先创建应用')
    })

    it('explains an empty customer list and tells it apart from an empty filter', async () => {
      setupAgent('app-1')
      mockUsersResponse([])
      const wrapper = await mountList()

      const empty = wrapper.get('[data-testid="end-user-empty"]')
      expect(empty.text()).toContain('还没有你带来的用户')
      expect(empty.get('[data-testid="list-empty-description"]').text()).toBe('你发出的卡被兑换后，兑换的人会出现在这里')
      expect(wrapper.find('[data-testid="end-user-empty-create"]').exists()).toBe(false)

      await wrapper.get('[data-testid="end-user-status-filter-held"]').trigger('click')
      await flushPromises()
      expect(wrapper.get('[data-testid="end-user-empty-filtered"]').text()).toContain('没有匹配的用户')
      await wrapper.get('[data-testid="end-user-clear-filters"]').trigger('click')
      await flushPromises()
      const calls = agentListCalls()
      expect(calls[calls.length - 1]).toEqual(['/agent/license/users', { params: { app_id: 'app-1', page: 1, page_size: 20 } }])
    })

    it('opens the detail from the URL with the agent tabs', async () => {
      setupAgent('app-1')
      route.query = { user: 'eu-account-1', tab: 'devices' }
      mockedApiGet.mockImplementation(async (url: string) => {
        if (url === '/agent/license/users') return { data: { items: users.map(item => ({ ...item })), total: users.length } }
        if (url === '/agent/license/users/eu-account-1') {
          return { data: { ...users[0], organization_id: null, has_password: true, contact_verified_at: null, level_points: 0, promo_opt_out: false, hold: null, active_edition_name: null } }
        }
        throw new Error(`Unexpected GET ${url}`)
      })
      const wrapper = await mountList()

      const labels = wrapper.findAll('[data-testid^="end-user-detail-tab-"]').map(item => item.text().trim())
      expect(labels).toEqual(['基本信息', '权益明细', '兑换记录'])
      expect(mockedApiGet.mock.calls.map(([url]) => url)).not.toContain('/agent/license/users/eu-account-1/devices')
    })
  })
})
