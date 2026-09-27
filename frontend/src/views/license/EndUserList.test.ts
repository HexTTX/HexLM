import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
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
    dog_id: null,
    level: 2,
    created_at: '2026-09-01T00:00:00Z',
    last_seen_at: '2026-09-20T03:04:00Z',
    state: 'active',
    held: false,
    entitlement: entitlement({ coin_balance: 30 })
  },
  {
    id: 'eu-hardkey-2',
    app_id: 'app-1',
    mode: 'hardkey',
    user_name: null,
    email_masked: '',
    phone_masked: '',
    dog_id: 'DOG-0001',
    level: 0,
    created_at: '2026-09-02T00:00:00Z',
    last_seen_at: null,
    state: 'expired',
    held: true,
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
    expect(wrapper.get<HTMLInputElement>('[data-testid="end-user-search-input"]').attributes('placeholder')).toBe('输入完整狗号')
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

  it('opens the detail page from a row but not from its action cell', async () => {
    setupStores('app-1')
    const wrapper = await mountList()

    await row(wrapper, 1).get('[data-testid="end-user-actions-cell"]').trigger('click')
    expect(routerMocks.push).not.toHaveBeenCalled()

    await row(wrapper, 1).trigger('click')
    expect(routerMocks.push).toHaveBeenCalledWith('/license/users/eu-hardkey-2')
  })

  it('offers actions by sign-in mode and hold state', async () => {
    setupStores('app-1')
    const wrapper = await mountList()
    const account = row(wrapper, 0)
    const hardkey = row(wrapper, 1)

    expect(account.find('[data-testid="end-user-action-reset-password"]').exists()).toBe(true)
    expect(account.find('[data-testid="end-user-action-report-lost-dog"]').exists()).toBe(false)
    expect(account.find('[data-testid="end-user-action-hold"]').exists()).toBe(true)
    expect(account.find('[data-testid="end-user-action-release"]').exists()).toBe(false)

    expect(hardkey.find('[data-testid="end-user-action-reset-password"]').exists()).toBe(false)
    expect(hardkey.find('[data-testid="end-user-action-report-lost-dog"]').exists()).toBe(true)
    expect(hardkey.find('[data-testid="end-user-action-hold"]').exists()).toBe(false)
    expect(hardkey.find('[data-testid="end-user-action-release"]').exists()).toBe(true)
  })

  it('creates an account and shows its first password once', async () => {
    setupStores('app-1')
    mockedApiPost.mockResolvedValueOnce({ data: { ...users[0], id: 'eu-new', user_name: 'bravo' } })
    const wrapper = await mountList()

    document.querySelector<HTMLButtonElement>('[data-testid="end-user-create-button"]')?.click()
    await flushPromises()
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
    const notice = wrapper.get('[data-testid="end-user-action-panel"]').text()
    expect(notice).not.toContain('换绑')
    expect(wrapper.get('[data-testid="end-user-action-notice-short"]').text()).toBe('挂失后这只狗不能再登录，立即下线。')
    await buttonByText(wrapper, '挂失').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-hardkey-2/report-lost-dog')
    expect(toast.success).toHaveBeenCalledWith('已挂失')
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
    const password = wrapper.get<HTMLInputElement>('[data-testid="end-user-reset-password"]').element.value
    await wrapper.get('[data-testid="end-user-reset-submit"]').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/eu-account-1/reset-password', { new_password: password })
    expect(wrapper.find('[data-testid="end-user-reset-dialog"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="end-user-reset-result"]').text()).toContain(password)
    expect(wrapper.get('[data-testid="end-user-reset-result"]').attributes('dismissible')).toBe('false')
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
})
