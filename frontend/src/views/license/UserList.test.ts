/******************************************************************************
 *  File: frontend/src/views/license/UserList.test.ts
 *  Description: Frontend module for UserList test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import UserList from './UserList.vue'
import BatchConfirmDialog from '@/components/BatchConfirmDialog.vue'
import UserBalanceAdjustDialog from './components/UserBalanceAdjustDialog.vue'
import UserCreateDialog from './components/UserCreateDialog.vue'
import UserDetailDialog from './components/UserDetailDialog.vue'
import UserHelpDialog from './components/UserHelpDialog.vue'
import UserListRowItem from './components/UserListRowItem.vue'
import UserResetPasswordDialog from './components/UserResetPasswordDialog.vue'
import UserIdentity from '@/components/UserIdentity.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import api from '@/lib/axios'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import type { LicenseUser } from '@/types'

const prefetchMocks = vi.hoisted(() => ({
  takeAdminRoutePrefetch: vi.fn()
}))

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  enabled: vi.fn(),
  disabled: vi.fn(),
  deleted: vi.fn(),
  expired: vi.fn(),
  paused: vi.fn()
}

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn()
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
  DropdownMenuTrigger: { template: '<button type="button"><slot /></button>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const defaultInnerWidth = window.innerWidth

const users: LicenseUser[] = [
  {
    id: 'user-1',
    app_id: 'app-1',
    username: 'alpha',
    email: 'alpha@example.com',
    status: 'active',
    vip_level: 2,
    balance_time: 1440,
    balance_points: 30,
    device_id: 'device-a',
    unbind_quota: 1,
    unbind_count_today: 0,
    login_count: 2,
    login_fail_count: 0,
    trial_used: false,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    last_login_at: '2026-01-02T03:04:00Z'
  },
  {
    id: 'user-2',
    app_id: 'app-1',
    username: 'card_demo',
    email: '',
    status: 'banned',
    vip_level: 0,
    balance_time: 0,
    balance_points: 0,
    device_id: '',
    unbind_quota: 0,
    unbind_count_today: 0,
    login_count: 0,
    login_fail_count: 0,
    trial_used: false,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z'
  }
]

async function mountUserList() {
  const wrapper = mount(UserList, {
    attachTo: document.body
  })
  await flushPromises()
  return wrapper
}

function setupStores(role: 'admin' | 'agent', currentAppId: string | null) {
  const userStore = useUserStore()
  userStore.setLogin(`${role}-token`, { username: role, role })
  const appStore = useAppStore()
  appStore.setCurrentApp(currentAppId)
}

function mockUsersResponse(items = users, total = items.length) {
  mockedApiGet.mockResolvedValue({ data: { items: items.map(item => ({ ...item })), total } })
  mockedApiPost.mockResolvedValue({ data: {} })
  mockedApiPut.mockResolvedValue({ data: {} })
}

function searchInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('#user-search')
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().includes(text))
  if (!button) throw new Error(`Button not found: ${text}`)
  return button
}

function exactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find(item => item.text().trim() === text)
  if (!button) throw new Error(`Exact button not found: ${text}`)
  return button
}

function lastExactButtonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const buttons = wrapper.findAll('button').filter(item => item.text().trim() === text)
  const button = buttons[buttons.length - 1]
  if (!button) throw new Error(`Exact button not found: ${text}`)
  return button
}

function licenseUserCreatePasswordInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('[data-testid="license-user-create-password"]')
}

function licenseUserResetPasswordInput(wrapper: ReturnType<typeof mount>) {
  return wrapper.get<HTMLInputElement>('[data-testid="license-user-reset-password"]')
}

function headerButtonByText(text: string) {
  const buttons = Array.from(document.querySelectorAll<HTMLButtonElement>('#page-header-actions button'))
  const button = buttons.find(item => item.textContent?.trim().includes(text))
  if (!button) throw new Error(`Header button not found: ${text}`)
  return button
}

function manageActionButtonByText(text: string) {
  const buttons = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-testid="user-manage-action-rail"] button'))
  const button = buttons.find(item => item.textContent?.trim() === text)
  if (!button) throw new Error(`Manage action button not found: ${text}`)
  return button
}

describe('UserList', () => {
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
    document.body.innerHTML = ''
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: defaultInnerWidth })
    vi.restoreAllMocks()
  })

  it('does not request users and shows app selection empty state without current app', async () => {
    setupStores('admin', null)
    const wrapper = await mountUserList()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('未找到匹配的用户，请先创建应用')
    expect(wrapper.find('.shadow-none.border-muted').exists()).toBe(false)
    expect(searchInput(wrapper).attributes('disabled')).toBeDefined()
  })

  it('uses matching prefetched users for the initial default list without requesting again', async () => {
    setupStores('admin', 'app-1')
    prefetchMocks.takeAdminRoutePrefetch.mockReturnValue({
      list: { items: users.map(user => ({ ...user })), total: users.length }
    })

    const wrapper = await mountUserList()

    expect(prefetchMocks.takeAdminRoutePrefetch).toHaveBeenCalledWith('/license/users', 'app-1')
    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.findAll('[data-testid="license-user-row"]')).toHaveLength(2)
  })

  it('loads admin users with current app and renders list rows', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()

    expect(mockedApiGet).toHaveBeenCalledWith('/license/users', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('alpha@example.com')
    expect(wrapper.text()).toContain('正常')
    expect(wrapper.text()).toContain('高级会员')
    expect(wrapper.text()).toContain('1天')
    expect(wrapper.text()).toContain('30 点')
    expect(wrapper.text()).toContain('card_demo')
    expect(wrapper.text()).toContain('封禁')

    const rows = wrapper.findAll('[data-testid="license-user-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.find('[data-testid="user-avatar-cell"]').exists()).toBe(true)
    expect(rows[0]!.find('[data-testid="user-name-cell"]').text()).toContain('alpha')
    expect(rows[0]!.find('[data-testid="user-email-cell"]').text()).toContain('alpha@example.com')
    expect(rows[0]!.find('[data-testid="user-badge-cell"]').text()).toContain('高级会员')
    expect(rows[0]!.find('[data-testid="user-status-cell"]').text()).toContain('正常')
    expect(rows[0]!.find('[data-testid="user-time-cell"]').text()).toContain('1天')
    expect(rows[0]!.find('[data-testid="user-points-cell"]').text()).toContain('30 点')
    expect(rows[0]!.find('[data-testid="user-last-login-cell"]').text()).toContain('2026')
    expect(rows[0]!.find('[data-testid="user-actions-cell"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="license-user-page"]').classes()).toEqual(expect.arrayContaining([
      'overflow-hidden',
      'p-3',
      'md:p-4'
    ]))
    expect(wrapper.get('[data-testid="license-user-list-scroll"]').classes()).toEqual(expect.arrayContaining([
      '-mx-3',
      'overflow-y-auto',
      'px-3',
      'md:-mx-4',
      'md:px-4'
    ]))
    expect(wrapper.get('[data-testid="license-user-content"]').classes()).toContain('space-y-3')
  })

  it('names user pagination controls for compact icon-only buttons', async () => {
    setupStores('admin', 'app-1')
    mockUsersResponse(users, 40)

    const wrapper = await mountUserList()

    expect(wrapper.get('[data-testid="user-pagination-previous"]').attributes('aria-label')).toBe('上一页')
    expect(wrapper.get('[data-testid="user-pagination-next"]').attributes('aria-label')).toBe('下一页')
  })

  it('aligns the desktop activity divider to the search and status filter midpoint', async () => {
    setupStores('admin', 'app-1')
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1440 })
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'user-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 900, height: 36 }),
        'user-status-segmented-filters': DOMRect.fromRect({ x: 972, y: 121, width: 200, height: 36 }),
        'user-desktop-manage-button': DOMRect.fromRect({ x: 1180, y: 121, width: 83, height: 32 }),
        'user-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 1199, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountUserList()
    window.dispatchEvent(new Event('resize'))
    await flushPromises()

    expect(wrapper.get('[data-testid="user-row-grid"]').attributes('style')).toContain(
      'grid-template-columns: 348px 140px 348px 68px 208px 87px;'
    )
  })

  it('re-syncs desktop columns when the list container resizes without a window resize', async () => {
    setupStores('admin', 'app-1')
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1440 })

    let listWidth = 1199
    const observerCallbacks: ResizeObserverCallback[] = []
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) {
        observerCallbacks.push(callback)
      }

      observe() {}
      disconnect() {}
    })

    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'user-search-field': DOMRect.fromRect({ x: 64, y: 121, width: listWidth === 1199 ? 900 : 700, height: 36 }),
        'user-status-segmented-filters': DOMRect.fromRect({ x: listWidth === 1199 ? 972 : 772, y: 121, width: 200, height: 36 }),
        'user-desktop-manage-button': DOMRect.fromRect({ x: listWidth === 1199 ? 1180 : 980, y: 121, width: 83, height: 32 }),
        'user-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: listWidth, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountUserList()
    await flushPromises()
    expect(wrapper.get('[data-testid="user-row-grid"]').attributes('style')).toContain(
      'grid-template-columns: 348px 140px 348px 68px 208px 87px;'
    )

    listWidth = 1000
    observerCallbacks.forEach(callback => callback([], {} as ResizeObserver))
    await flushPromises()

    expect(wrapper.get('[data-testid="user-row-grid"]').attributes('style')).toContain(
      'grid-template-columns: 248px 140px 248px 68px 208px 88px;'
    )
  })

  it('keeps the activity divider aligned on compact desktop', async () => {
    setupStores('admin', 'app-1')
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1080 })
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const rects: Record<string, DOMRect> = {
        'user-search-field': DOMRect.fromRect({ x: 64, y: 121, width: 600, height: 36 }),
        'user-status-segmented-filters': DOMRect.fromRect({ x: 672, y: 121, width: 200, height: 36 }),
        'user-desktop-manage-button': DOMRect.fromRect({ x: 880, y: 121, width: 83, height: 32 }),
        'user-desktop-grid-container': DOMRect.fromRect({ x: 64, y: 174, width: 899, height: 96 })
      }
      return rects[this.dataset.testid || ''] || DOMRect.fromRect()
    })

    const wrapper = await mountUserList()
    window.dispatchEvent(new Event('resize'))
    await flushPromises()

    expect(wrapper.get('[data-testid="user-row-grid"]').attributes('style')).toContain(
      'grid-template-columns: 198px 140px 198px 68px 208px 87px;'
    )
  })

  it('keeps the newer app users when an earlier app request resolves late', async () => {
    setupStores('admin', 'app-1')
    const appBUsers = [{ ...users[0], id: 'user-b', app_id: 'app-2', username: 'bravo' }]
    let resolveAppA: (value: unknown) => void = () => undefined
    mockedApiGet.mockReset()
    mockedApiGet
      .mockImplementationOnce(() => new Promise(resolve => {
        resolveAppA = resolve
      }) as never)
      .mockResolvedValueOnce({ data: { items: appBUsers, total: appBUsers.length } })

    const wrapper = mount(UserList, { attachTo: document.body })
    await flushPromises()

    const appStore = useAppStore()
    appStore.setCurrentApp('app-2')
    await flushPromises()

    expect(wrapper.text()).toContain('bravo')

    resolveAppA({ data: { items: users, total: users.length } })
    await flushPromises()

    expect(wrapper.text()).toContain('bravo')
    expect(wrapper.text()).not.toContain('card_demo')
  })

  it('keeps a single mobile user summary expanded', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()
    const rows = wrapper.findAll('[data-testid="license-user-row"]')

    await rows[0]!.trigger('click')
    expect(rows[0]!.find('[data-testid="user-mobile-summary-panel"]').exists()).toBe(true)

    await rows[1]!.trigger('click')
    expect(rows[0]!.find('[data-testid="user-mobile-summary-panel"]').exists()).toBe(false)
    expect(rows[1]!.find('[data-testid="user-mobile-summary-panel"]').exists()).toBe(true)
  })

  it('wraps user list management inline controls in transitions', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="user-manage-selection-hint-transition"]').exists()).toBe(false)
    const manageFooter = document.querySelector<HTMLElement>('[data-testid="user-manage-footer"]')
    expect(manageFooter?.classList.contains('w-full')).toBe(true)
    expect(manageFooter?.classList.contains('justify-between')).toBe(true)
    expect(manageFooter?.classList.contains('sm:w-auto')).toBe(true)
    expect(manageFooter?.classList.contains('sm:justify-start')).toBe(true)
    const manageRail = document.querySelector<HTMLElement>('[data-testid="user-manage-action-rail"]')
    expect(manageRail?.classList.contains('max-h-[calc(100dvh-7rem)]')).toBe(true)
    expect(manageRail?.classList.contains('overflow-y-auto')).toBe(true)

    const firstRow = wrapper.findAll('[data-testid="license-user-row"]')[0]!
    expect(firstRow.find('[data-testid="user-row-select-transition-user-1"]').exists()).toBe(false)

    await firstRow.trigger('click')
    await flushPromises()

    expect(firstRow.find('[data-testid="user-selection-icon-user-1"]').exists()).toBe(false)
    expect(firstRow.classes()).toContain('border-l-primary')
    expect(firstRow.classes()).toEqual(expect.arrayContaining(['first:rounded-tl-xl', 'last:rounded-bl-xl']))

    const actionsTransition = firstRow.find('[data-testid="user-row-actions-transition-user-1"]')
    expect(actionsTransition.exists()).toBe(true)
    expect(actionsTransition.classes()).toContain('list-row-actions-transition')
    expect(actionsTransition.classes()).toContain('list-row-actions-fade')
  })

  it('reloads users with keyword and status filters', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()
    mockedApiGet.mockClear()

    await searchInput(wrapper).setValue('alpha')
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/license/users', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1',
        keyword: 'alpha'
      }
    })

    const bannedFilter = wrapper.get('[data-testid="user-status-filter-chip-banned"]')
    await bannedFilter.trigger('mousedown', { button: 0, ctrlKey: false })
    await flushPromises()

    expect(mockedApiGet).toHaveBeenLastCalledWith('/license/users', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1',
        status: 'banned',
        keyword: 'alpha'
      }
    })
  })

  it('loads users from agent endpoint', async () => {
    setupStores('agent', 'app-1')
    const wrapper = await mountUserList()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/license/users', {
      params: {
        page: 1,
        page_size: 20,
        app_id: 'app-1'
      }
    })
    expect(wrapper.text()).toContain('alpha')
  })

  it('shows error state and toast when request fails', async () => {
    setupStores('admin', 'app-1')
    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '列表失败' } } })
    const wrapper = await mountUserList()

    expect(wrapper.text()).toContain('用户列表暂时不可用')
    expect(wrapper.text()).toContain('列表失败')
    expect(toast.error).toHaveBeenCalledWith('列表失败')
  })

  it('shows empty state when list is empty', async () => {
    setupStores('admin', 'app-1')
    mockUsersResponse([], 0)
    const wrapper = await mountUserList()

    expect(wrapper.text()).toContain('未找到匹配的用户')
    const emptyState = wrapper.findComponent(ListEmptyState)
    expect(emptyState.exists()).toBe(true)
    expect(emptyState.element.closest('.app-content-panel')).toBeNull()
  })

  it('creates account user and shows one-time password result', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()
    manageActionButtonByText('新建').click()
    await flushPromises()

    await wrapper.get<HTMLInputElement>('input[placeholder="3-50位字符"]').setValue('new_user')
    await wrapper.get<HTMLInputElement>('input[placeholder="可选"]').setValue('new@example.com')
    expect(wrapper.text()).toContain('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(licenseUserCreatePasswordInput(wrapper).attributes('placeholder')).not.toBe('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    await licenseUserCreatePasswordInput(wrapper).setValue('Secret123')
    await exactButtonByText(wrapper, '创建').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users', {
      app_id: 'app-1',
      username: 'new_user',
      password: 'Secret123',
      email: 'new@example.com',
      vip_level: 0,
      balance_time: 0,
      balance_points: 0
    })
    expect(wrapper.text()).toContain('用户创建成功')
    expect(wrapper.text()).toContain('new_user')
    expect(wrapper.text()).toContain('Secret123')
    expect(mockedApiGet).toHaveBeenCalledTimes(2)
  })

  it('mounts only the active user overlay workflow and swaps create for its result', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()

    expect(wrapper.findAllComponents(UserCreateDialog)).toHaveLength(0)
    expect(wrapper.findAllComponents(UserResetPasswordDialog)).toHaveLength(0)

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()
    manageActionButtonByText('新建').click()
    await flushPromises()

    expect(wrapper.findAllComponents(UserCreateDialog)).toHaveLength(1)
    expect(wrapper.findAllComponents(UserResetPasswordDialog)).toHaveLength(0)
    expect(wrapper.findAllComponents(UserDetailDialog)).toHaveLength(0)

    const createDialog = wrapper.getComponent(UserCreateDialog)
    expect(createDialog.props('createOpen')).toBe(true)
    expect(createDialog.props('resultOpen')).toBe(false)
    expect(createDialog.findAllComponents({ name: 'Dialog' })).toHaveLength(1)

    await wrapper.get<HTMLInputElement>('input[placeholder="3-50位字符"]').setValue('overlay_user')
    await licenseUserCreatePasswordInput(wrapper).setValue('Overlay123')
    await exactButtonByText(wrapper, '创建').trigger('click')
    await flushPromises()

    const resultDialog = wrapper.getComponent(UserCreateDialog)
    expect(resultDialog.props('createOpen')).toBe(false)
    expect(resultDialog.props('resultOpen')).toBe(true)
    expect(resultDialog.findAllComponents({ name: 'Dialog' })).toHaveLength(1)
    expect(wrapper.findAllComponents(UserResetPasswordDialog)).toHaveLength(0)

    await exactButtonByText(wrapper, '我已保存，关闭').trigger('click')
    await flushPromises()

    expect(wrapper.findAllComponents(UserCreateDialog)).toHaveLength(0)
  })

  it('rejects weak account user password before creating', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()
    manageActionButtonByText('新建').click()
    await flushPromises()

    await wrapper.get<HTMLInputElement>('input[placeholder="3-50位字符"]').setValue('weak_user')
    await licenseUserCreatePasswordInput(wrapper).setValue('secret123')
    await exactButtonByText(wrapper, '创建').trigger('click')
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('密码需为 8-16 位，且同时包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(mockedApiPost).not.toHaveBeenCalled()
  })

  it('loads detail and saves editable user fields', async () => {
    setupStores('admin', 'app-1')
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/license/users/user-1') {
        return Promise.resolve({
          data: {
            ...users[0],
            email: 'fresh@example.com',
            balance_time: 60,
            balance_points: 5,
            unbind_quota: 2
          }
        })
      }
      return Promise.resolve({ data: { items: users, total: users.length } })
    })
    const wrapper = await mountUserList()

    await buttonByText(wrapper, '查看详情').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('fresh@example.com')

    await exactButtonByText(wrapper, '编辑').trigger('click')
    await wrapper.get<HTMLInputElement>('input[placeholder="输入邮箱"]').setValue('updated@example.com')
    await exactButtonByText(wrapper, '保存').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/license/users/user-1', {
      email: 'updated@example.com',
      balance_time: 60,
      balance_points: 5,
      unbind_quota: 2,
      vip_level: 2
    })
    expect(toast.success).toHaveBeenCalledWith('用户信息已更新')
    expect(wrapper.text()).toContain('updated@example.com')
  })

  it('emits detail dialog edit form and action events', async () => {
    const baseUser = users[0]!
    const detailUser: LicenseUser = {
      ...baseUser,
      email: 'alpha@example.com',
      balance_time: 1440,
      balance_points: 30,
      unbind_quota: 1,
      vip_level: 2,
      last_login_ip: '203.0.113.7',
      last_login_location: '广西玉林'
    }
    const editForm = {
      email: 'alpha@example.com',
      balance_time: 1440,
      balance_points: 30,
      unbind_quota: 1,
      vip_level: 2
    }
    const wrapper = mount(UserDetailDialog, {
      props: {
        open: true,
        user: detailUser,
        isEditMode: false,
        editForm,
        isSaving: false
      }
    })

    expect(wrapper.text()).toContain('用户详情')
    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('alpha@example.com')
    expect(wrapper.text()).not.toContain(detailUser.id)
    expect(wrapper.text()).toContain('1天')
    expect(wrapper.text()).toContain('今日转绑')
    expect(wrapper.text()).not.toContain('今日已转绑')
    expect(wrapper.get('[data-testid="user-detail-benefits-grid"]').classes()).toEqual(expect.arrayContaining([
      'lg:grid', 'lg:grid-cols-2'
    ]))
    expect(wrapper.get('[data-testid="user-detail-device-grid"]').classes()).toEqual(expect.arrayContaining([
      'lg:grid', 'lg:grid-cols-2'
    ]))
    const lastLoginIP = wrapper.get('[data-testid="user-detail-device-last-login-ip"]').text()
    expect(lastLoginIP).toContain('203.0.113.7')
    expect(lastLoginIP).toContain('广西玉林')
    const userIdentity = wrapper.findComponent(UserIdentity)
    expect(userIdentity.props('seed')).toBe(detailUser.id)
    expect(userIdentity.props('idText')).toBe(detailUser.email)
    expect(userIdentity.props('idClass')).toContain('font-sans')
    expect(userIdentity.props('nameClass')).toContain('lg:font-semibold')
    expect(wrapper.get('[data-testid="user-detail-compact-status"]').classes()).toEqual(expect.arrayContaining([
      'flex', 'lg:hidden'
    ]))
    expect(wrapper.get('[data-testid="user-detail-desktop-status"]').classes()).toEqual(expect.arrayContaining([
      'lg:flex', 'lg:justify-end'
    ]))
    expect(wrapper.get('[data-testid="user-detail-content"]').classes()).toContain('lg:gap-3')
    expect(wrapper.get('[data-testid="user-detail-mode-transition"]').classes()).toEqual(expect.arrayContaining([
      'space-y-4', 'lg:space-y-3'
    ]))
    expect(wrapper.get('[data-testid="user-detail-device-panel"]').classes()).toContain('lg:pt-3')
    expect(wrapper.get('[data-testid="user-detail-device-today-unbind"]').get('p').classes()).toEqual(expect.arrayContaining([
      'lg:font-medium', 'lg:tabular-nums'
    ]))
    expect(wrapper.get('[data-testid="user-detail-footer"]').classes()).toContain('lg:pt-3')

    await exactButtonByText(wrapper, '编辑').trigger('click')
    expect(wrapper.emitted('update:isEditMode')?.[0]).toEqual([true])

    await wrapper.setProps({ isEditMode: true })
    const contentTransition = wrapper.find('[data-testid="user-detail-mode-transition"]')
    expect(contentTransition.exists()).toBe(true)
    expect(contentTransition.classes()).toContain('detail-mode-transition')
    expect(contentTransition.classes()).toContain('detail-mode-fade')
    expect(contentTransition.classes()).toContain('lg:border-0')
    expect(wrapper.get('[data-testid="user-detail-edit-grid"]').classes()).toContain('lg:grid-cols-3')
    const footerTransition = wrapper.find('[data-testid="user-detail-footer-transition"]')
    expect(footerTransition.exists()).toBe(true)
    expect(footerTransition.classes()).toContain('detail-footer-transition')
    expect(footerTransition.classes()).toContain('detail-mode-fade')
    await wrapper.get<HTMLInputElement>('input[placeholder="输入邮箱"]').setValue('updated@example.com')
    await exactButtonByText(wrapper, '取消').trigger('click')
    await exactButtonByText(wrapper, '保存').trigger('click')

    expect(wrapper.emitted('update:editForm')?.[0]).toEqual([{ ...editForm, email: 'updated@example.com' }])
    expect(wrapper.emitted('update:isEditMode')?.[1]).toEqual([false])
    expect(wrapper.emitted('save')?.length).toBe(1)

    await wrapper.setProps({ isEditMode: false })
    await exactButtonByText(wrapper, '关闭').trigger('click')
    expect(wrapper.emitted('update:open')?.[0]).toEqual([false])
  })

  it('bans user and unbinds device from row actions', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()

    await buttonByText(wrapper, '封禁用户').trigger('click')
    await flushPromises()

    expect(mockedApiPut).not.toHaveBeenCalledWith('/license/users/user-1', { status: 'banned' })
    expect(wrapper.text()).toContain('确认设为封禁')
    expect(wrapper.text()).toContain('确定要对 1 个用户执行设为封禁操作')
    expect(wrapper.text()).toContain('用户将被封禁，无法登录使用')
    expect(wrapper.get('[data-testid="user-ban-confirm-panel"]').classes()).toEqual(expect.arrayContaining([
      'sm:border-0', 'sm:bg-transparent'
    ]))
    expect(wrapper.get('[data-testid="user-ban-confirm-actions"]').classes()).toEqual(expect.arrayContaining([
      'sm:ml-auto', 'sm:shrink-0'
    ]))

    await exactButtonByText(wrapper, '确认设为封禁').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('/license/users/user-1', { status: 'banned' })
    expect(toast.disabled).toHaveBeenCalledWith('用户已封禁')
    expect(wrapper.text()).toContain('封禁')

    await buttonByText(wrapper, '解绑设备').trigger('click')
    await flushPromises()

    expect(mockedApiPost).not.toHaveBeenCalledWith('/license/users/user-1/unbind')
    expect(wrapper.text()).toContain('确认解绑设备')
    expect(wrapper.text()).toContain('确定要对 1 个用户执行解绑设备操作')
    expect(wrapper.text()).toContain('强制解绑设备，计入强解记录')
    expect(wrapper.text()).toContain('强制解绑0次')
    expect(wrapper.find('[data-testid="user-unbind-confirm-dialog"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="user-unbind-confirm-header-meta"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="user-unbind-confirm-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="user-unbind-confirm-actions"]').exists()).toBe(true)

    await exactButtonByText(wrapper, '确认解绑设备').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/user-1/unbind')
    expect(toast.success).toHaveBeenCalledWith('设备已解绑')
    expect(wrapper.text()).toContain('未绑定')
  })

  it('disables user ban confirmation while request is in flight', async () => {
    setupStores('admin', 'app-1')
    let resolveBan: (value: unknown) => void = () => undefined
    mockedApiPut.mockImplementationOnce(() => new Promise(resolve => {
      resolveBan = resolve
    }))
    const wrapper = await mountUserList()

    await buttonByText(wrapper, '封禁用户').trigger('click')
    await flushPromises()

    const confirmButton = exactButtonByText(wrapper, '确认设为封禁')
    await confirmButton.trigger('click')
    await flushPromises()

    expect(confirmButton.attributes('disabled')).toBeDefined()

    const activeDialog = wrapper.findAllComponents({ name: 'Dialog' })
      .find(dialog => dialog.props('open') === true)
    activeDialog?.vm.$emit('update:open', false)
    await flushPromises()
    expect(wrapper.text()).toContain('确认设为封禁')

    resolveBan({ data: {} })
    await flushPromises()

    expect(wrapper.text()).toContain('封禁')
  })

  it('resets password directly and shows reset result', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()

    await buttonByText(wrapper, '重置密码').trigger('click')
    await flushPromises()

    const passwordInput = licenseUserResetPasswordInput(wrapper)
    expect(passwordInput.attributes('placeholder')).not.toBe('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    await passwordInput.setValue('')
    await exactButtonByText(wrapper, '确认重置').trigger('click')
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('请输入新密码')
    expect(mockedApiPost).not.toHaveBeenCalled()

    await passwordInput.setValue('NewPass123')
    await exactButtonByText(wrapper, '确认重置').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/user-1/reset-password', {
      new_password: 'NewPass123'
    })
    expect(wrapper.text()).toContain('密码已重置')
    expect(wrapper.text()).toContain('NewPass123')
  })

  it('rejects weak direct reset password before submitting', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()

    await buttonByText(wrapper, '重置密码').trigger('click')
    await flushPromises()

    await licenseUserResetPasswordInput(wrapper).setValue('secret123')
    await exactButtonByText(wrapper, '确认重置').trigger('click')
    await flushPromises()

    expect(toast.warning).toHaveBeenCalledWith('密码需为 8-16 位，且同时包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(mockedApiPost).not.toHaveBeenCalled()
  })

  it('generates reset code and shows reset result', async () => {
    setupStores('admin', 'app-1')
    mockedApiPost.mockResolvedValueOnce({ data: { reset_code: 'RESET-123456' } })
    const wrapper = await mountUserList()

    await buttonByText(wrapper, '重置密码').trigger('click')
    await flushPromises()
    await exactButtonByText(wrapper, '生成重置码').trigger('click')
    await flushPromises()
    await lastExactButtonByText(wrapper, '生成重置码').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/user-1/generate-reset-code')
    expect(wrapper.text()).toContain('重置码已生成')
    expect(wrapper.text()).toContain('RESET-123456')
  })

  it('runs batch banned action for selected users', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()

    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()
    manageActionButtonByText('全选').click()
    await flushPromises()
    manageActionButtonByText('封禁').click()
    await flushPromises()
    await exactButtonByText(wrapper, '确认设为封禁').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/batch', {
      action: 'ban',
      user_ids: ['user-1', 'user-2']
    })
    expect(toast.disabled).toHaveBeenCalledWith('已封禁 2 个用户')
  })

  it('uses the effective count returned by batch entitlement updates', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()

    mockedApiPost.mockResolvedValueOnce({ data: { count: 1 } })
    await buttonByText(wrapper, '管理').trigger('click')
    await flushPromises()
    manageActionButtonByText('全选').click()
    await flushPromises()
    manageActionButtonByText('增加').click()
    await flushPromises()

    await wrapper.get<HTMLInputElement>('input[placeholder="请输入增加数量"]').setValue('5')
    await exactButtonByText(wrapper, '确认增加').trigger('click')
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('/license/users/batch', {
      action: 'add_time',
      user_ids: ['user-1', 'user-2'],
      value: 5
    })
    expect(toast.success).toHaveBeenCalledWith('已增加 1 个用户的时长')
  })

  it('emits batch confirm dialog cancel and confirm events', async () => {
    const wrapper = mount(BatchConfirmDialog, {
      props: {
        open: true,
        action: {
          type: 'delete',
          label: '删除',
          description: '删除后将无法恢复',
          color: 'text-red-600',
          icon: { template: '<span />' }
        },
        selectedCount: 2,
        isProcessing: false
      }
    })

    expect(wrapper.text()).toContain('确认删除')
    expect(wrapper.text()).toContain('2')
    expect(wrapper.text()).toContain('删除后将无法恢复')

    await exactButtonByText(wrapper, '取消').trigger('click')
    await exactButtonByText(wrapper, '确认删除').trigger('click')

    expect(wrapper.emitted('update:open')?.[0]).toEqual([false])
    expect(wrapper.emitted('confirm')?.length).toBe(1)
  })

  it('emits help dialog navigation and close events', async () => {
    const wrapper = mount(UserHelpDialog, {
      props: {
        open: true,
        title: '用户档案说明',
        content: ['第一条说明', '第二条说明'],
        paged: true,
        currentIndex: 0
      }
    })

    expect(wrapper.text()).toContain('用户档案说明')
    expect(wrapper.text()).toContain('(1/2)')
    expect(wrapper.text()).toContain('第一条说明')
    expect(wrapper.text()).toContain('下一条')
    expect(wrapper.text()).not.toContain('上一条')

    await exactButtonByText(wrapper, '下一条').trigger('click')
    expect(wrapper.emitted('update:currentIndex')?.[0]).toEqual([1])

    await wrapper.setProps({ currentIndex: 1 })
    expect(wrapper.text()).toContain('(2/2)')
    expect(wrapper.text()).toContain('第二条说明')
    expect(wrapper.text()).toContain('上一条')

    await exactButtonByText(wrapper, '上一条').trigger('click')
    expect(wrapper.emitted('update:currentIndex')?.[1]).toEqual([0])

    wrapper.getComponent({ name: 'Dialog' }).vm.$emit('update:open', false)
    expect(wrapper.emitted('update:open')?.[0]).toEqual([false])
  })

  it('emits balance adjust dialog input, cancel and confirm events', async () => {
    const wrapper = mount(UserBalanceAdjustDialog, {
      props: {
        open: true,
        mode: 'deduct',
        balanceType: 'time',
        amount: 0,
        selectedCount: 3,
        isProcessing: false
      }
    })

    expect(wrapper.text()).toContain('扣除时长')
    expect(wrapper.text()).toContain('将对 3 个用户执行扣除操作')
    expect(wrapper.text()).toContain('扣除后用户剩余时长将减少')

    await exactButtonByText(wrapper, '点数').trigger('click')
    expect(wrapper.emitted('update:balanceType')?.[0]).toEqual(['points'])

    await wrapper.get<HTMLInputElement>('input[placeholder="请输入扣除数量"]').setValue('12')
    expect(wrapper.emitted('update:amount')?.[0]).toEqual([12])

    await wrapper.setProps({ amount: 12 })
    await exactButtonByText(wrapper, '取消').trigger('click')
    await exactButtonByText(wrapper, '确认扣除').trigger('click')

    expect(wrapper.emitted('update:open')?.[0]).toEqual([false])
    expect(wrapper.emitted('confirm')?.length).toBe(1)
  })

  it('renders add balance adjust dialog and disables confirm while processing', async () => {
    const wrapper = mount(UserBalanceAdjustDialog, {
      props: {
        open: true,
        mode: 'add',
        balanceType: 'points',
        amount: 5,
        selectedCount: 2,
        isProcessing: true
      }
    })

    expect(wrapper.text()).toContain('增加点数')
    expect(wrapper.text()).toContain('将对 2 个用户执行增加操作')
    expect(wrapper.text()).toContain('增加后用户剩余点数将增加对应数值')
    expect(wrapper.get<HTMLInputElement>('input[placeholder="请输入增加数量"]').element.value).toBe('5')
    expect(exactButtonByText(wrapper, '确认增加').attributes('disabled')).toBeDefined()
  })

  it('renders user row item details and emits row actions', async () => {
    const rowUser: LicenseUser = {
      ...users[0]!,
      status: 'active',
      email: 'alpha@example.com',
      balance_time: 1440,
      balance_points: 30,
      device_id: 'device-a',
      last_login_ip: '203.0.113.7',
      last_login_location: '广西玉林'
    }
    const wrapper = mount(UserListRowItem, {
      props: {
        user: rowUser,
        isManageMode: false,
        isSelected: false,
        isMobileSummaryExpanded: false
      }
    })

    expect(wrapper.text()).toContain('alpha')
    expect(wrapper.text()).toContain('正常')
    expect(wrapper.text()).toContain('高级会员')
    expect(wrapper.text()).toContain('alpha@example.com')
    expect(wrapper.text()).toContain('device-a')
    expect(wrapper.text()).toContain('1天')
    expect(wrapper.text()).toContain('30 点')
    expect(wrapper.find('[data-testid="license-user-row"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="user-row-grid"]').classes()).toEqual(expect.arrayContaining([
      'grid-cols-[32px_minmax(0,1fr)_auto]',
      'lg:grid-cols-[minmax(220px,1fr)_140px_minmax(220px,1fr)_68px_minmax(190px,347px)_83px]',
      'lg:divide-x',
      'max-lg:items-start',
      'max-lg:gap-y-2'
    ]))
    expect(wrapper.get('[data-testid="user-desktop-identity"]').classes()).toEqual(expect.arrayContaining(['hidden', 'lg:flex', 'lg:py-2']))
    expect(wrapper.get('[data-testid="user-desktop-access"]').text()).toContain('正常')
    expect(wrapper.get('[data-testid="user-desktop-access"]').classes()).toEqual(expect.arrayContaining([
      'lg:flex', 'lg:justify-center'
    ]))
    expect(wrapper.get('[data-testid="user-desktop-region"]').text()).toContain('广西玉林')
    expect(wrapper.get('[data-testid="user-desktop-region"]').classes()).toEqual(expect.arrayContaining([
      'hidden', 'lg:flex', 'lg:justify-center'
    ]))
    expect(wrapper.get('[data-testid="user-desktop-benefits"]').text()).toContain('30 点')
    expect(wrapper.get('[data-testid="user-desktop-benefits"]').classes()).toEqual(expect.arrayContaining([
      'lg:grid', 'lg:grid-cols-2', 'lg:divide-x'
    ]))
    expect(wrapper.get('[data-testid="user-desktop-activity"]').text()).toContain('2026')
    expect(wrapper.get('[data-testid="user-desktop-actions"]').classes()).toEqual(expect.arrayContaining([
      'lg:flex', 'lg:justify-end', 'lg:py-2'
    ]))
    expect(wrapper.find('[data-testid="user-avatar-cell"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="user-email-cell"]').classes()).toEqual(expect.arrayContaining([
      'lg:hidden', 'max-lg:col-span-3', 'max-lg:row-start-2', 'sm:hidden'
    ]))
    expect(wrapper.get('[data-testid="user-compact-status-email"]').text()).toContain('alpha@example.com')
    expect(wrapper.get('[data-testid="user-compact-status-email"]').element.parentElement?.classList).toContain('hidden')
    expect(wrapper.get('[data-testid="user-compact-status-email"]').element.parentElement?.classList).toContain('sm:flex')
    expect(wrapper.get('[data-testid="user-compact-status-email"]').element.parentElement?.classList).toContain('lg:hidden')
    expect(wrapper.get('[data-testid="user-avatar-cell"]').classes()).toEqual(expect.arrayContaining([
      'max-lg:col-start-1', 'max-lg:row-start-1'
    ]))
    expect(wrapper.get('[data-testid="user-name-cell"]').classes()).toEqual(expect.arrayContaining([
      'max-lg:col-start-2', 'max-lg:row-start-1'
    ]))
    expect(wrapper.get('[data-testid="user-status-cell"]').classes()).toEqual(expect.arrayContaining([
      'lg:hidden'
    ]))
    expect(wrapper.get('[data-testid="user-time-cell"]').classes()).toEqual(expect.arrayContaining([
      'lg:hidden'
    ]))
    expect(wrapper.get('[data-testid="user-points-cell"]').classes()).toEqual(expect.arrayContaining([
      'lg:hidden'
    ]))
    expect(wrapper.get('[data-testid="user-last-login-cell"]').classes()).toEqual(expect.arrayContaining([
      'lg:hidden'
    ]))
    expect(wrapper.get('[data-testid="user-mobile-actions"]').classes()).toEqual(expect.arrayContaining(['hidden', 'max-lg:flex']))
    expect(wrapper.get('[data-testid="user-mobile-status-badge"]').classes()).toEqual(expect.arrayContaining(['max-sm:inline-flex']))
    expect(wrapper.get('[data-testid="user-mobile-contact"]').classes()).toEqual(expect.arrayContaining(['hidden', 'lg:hidden']))
    expect(wrapper.find('[data-testid="user-desktop-summary-panel"]').exists()).toBe(false)
    await wrapper.setProps({ isMobileSummaryExpanded: true })
    expect(wrapper.get('[data-testid="user-mobile-summary-panel"]').classes()).toEqual(expect.arrayContaining(['hidden', 'max-lg:block']))
    expect(wrapper.get('[data-testid="user-mobile-summary-vip"]').text()).toContain('高级会员')
    expect(wrapper.get('[data-testid="user-mobile-balance-grid"]').classes()).toEqual(expect.arrayContaining(['hidden', 'max-lg:grid', 'max-lg:grid-cols-2']))
    expect(wrapper.get('[data-testid="user-mobile-balance-points"]').text()).toContain('点数')
    expect(wrapper.get('[data-testid="user-mobile-balance-time"]').text()).toContain('时长')
    expect(wrapper.get('[data-testid="user-mobile-last-login"]').text()).toContain('最后登录:')
    expect(wrapper.get('[data-testid="user-desktop-summary-panel"]').classes()).toEqual(expect.arrayContaining([
      'hidden', 'lg:grid', 'lg:grid-cols-[minmax(220px,1fr)_140px_minmax(220px,1fr)_68px_minmax(190px,347px)_83px]'
    ]))
    expect(wrapper.get('[data-testid="user-desktop-summary-email"]').text()).toContain('alpha@example.com')
    expect(wrapper.get('[data-testid="user-desktop-summary-vip"]').classes()).toEqual(expect.arrayContaining([
      'lg:col-start-2', 'flex', 'items-center', 'justify-center', 'text-center'
    ]))
    expect(wrapper.get('[data-testid="user-desktop-summary-vip"]').text()).toBe('高级会员')
    expect(wrapper.get('[data-testid="user-desktop-summary-vip"]').text()).not.toContain('会员 ')
    expect(wrapper.get('[data-testid="user-desktop-summary-last-login"]').classes()).toEqual(expect.arrayContaining([
      'lg:col-start-3', 'lg:text-center'
    ]))
    expect(wrapper.get('[data-testid="user-desktop-summary-id"]').classes()).toEqual(expect.arrayContaining([
      'lg:col-start-5'
    ]))
    expect(wrapper.get('[data-testid="user-desktop-identity-email"]').classes()).toContain('lg:hidden')
    await wrapper.setProps({
      desktopGridStyle: {
        gridTemplateColumns: '348px 140px 348px 68px 212px 83px',
      },
    })
    expect(wrapper.get('[data-testid="user-row-grid"]').attributes('style')).toContain(
      'grid-template-columns: 348px 140px 348px 68px 212px 83px',
    )
    expect(wrapper.get('[data-testid="user-desktop-summary-panel"]').attributes('style')).toContain(
      'grid-template-columns: 348px 140px 348px 68px 212px 83px',
    )
    await wrapper.get('[data-testid="license-user-row"]').trigger('click')
    expect(wrapper.emitted('toggle-mobile-summary')?.[0]).toEqual([rowUser.id])
    await wrapper.get('[data-testid="user-actions-cell"]').trigger('click')
    expect(wrapper.emitted('toggle-mobile-summary')).toHaveLength(1)
    expect(wrapper.find('[data-testid="user-actions-cell"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="user-actions-cell"]').classes()).toEqual(expect.arrayContaining([
      'max-lg:col-start-3',
      'max-lg:row-start-1'
    ]))

    await buttonByText(wrapper, '查看详情').trigger('click')
    await buttonByText(wrapper, '重置密码').trigger('click')
    await buttonByText(wrapper, '解绑设备').trigger('click')
    await buttonByText(wrapper, '封禁用户').trigger('click')

    expect(wrapper.emitted('view-detail')?.[0]).toEqual([rowUser])
    expect(wrapper.emitted('reset-password')?.[0]).toEqual([rowUser])
    expect(wrapper.emitted('reset-device')?.[0]).toEqual([rowUser])
    expect(wrapper.emitted('toggle-ban')?.[0]).toEqual([rowUser])
  })

  it('prefers current session region in the user row', () => {
    const rowUser: LicenseUser = {
      ...users[0]!,
      last_login_ip: '198.51.100.10',
      last_login_location: '旧地区',
      current_session_ip: '127.0.0.1',
      current_session_location: '内网地址'
    }
    const wrapper = mount(UserListRowItem, {
      props: {
        user: rowUser,
        isManageMode: false,
        isSelected: false,
        isMobileSummaryExpanded: false
      }
    })

    expect(wrapper.get('[data-testid="user-desktop-region"]').text()).toContain('内网地址')
    expect(wrapper.get('[data-testid="user-desktop-region"]').text()).not.toContain('旧地区')
  })

  it('renders locked user status in Chinese on mobile row item', async () => {
    const rowUser: LicenseUser = {
      ...users[0]!,
      status: 'locked',
      username: 'sample_lock_user',
      balance_time: 0,
      balance_points: 0,
      vip_level: 0
    }
    const wrapper = mount(UserListRowItem, {
      props: {
        user: rowUser,
        isManageMode: false,
        isSelected: false,
        isMobileSummaryExpanded: true
      }
    })

    expect(wrapper.text()).toContain('锁定')
    expect(wrapper.text()).not.toContain('locked')
    expect(wrapper.get('[data-testid="user-mobile-status-badge"]').text()).toContain('锁定')
    expect(wrapper.get('[data-testid="user-mobile-balance-time"]').text()).toContain('已用完')
  })

  it('emits select event from user row item in manage mode', async () => {
    const rowUser: LicenseUser = {
      ...users[1]!,
      status: 'banned',
      email: '',
      device_id: ''
    }
    const wrapper = mount(UserListRowItem, {
      props: {
        user: rowUser,
        isManageMode: true,
        isSelected: true,
        isMobileSummaryExpanded: true
      }
    })

    expect(wrapper.text()).toContain('card_demo')
    expect(wrapper.text()).toContain('封禁')
    expect(wrapper.text()).toContain('未设置')
    expect(wrapper.text()).toContain('未绑定')
    expect(wrapper.text()).not.toContain('更多操作')
    expect(wrapper.get('[data-testid="license-user-row"]').attributes('aria-expanded')).toBe('false')

    await wrapper.trigger('click')

    expect(wrapper.emitted('select')?.[0]).toEqual([rowUser.id])
  })

  it('shows export error when user export request fails', async () => {
    setupStores('admin', 'app-1')
    Object.defineProperty(URL, 'createObjectURL', {
      configurable: true,
      value: vi.fn(() => 'blob:users')
    })
    const createObjectURL = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:users')
    await mountUserList()
    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '用户导出失败' } } })

    headerButtonByText('导出').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('/license/users', {
      params: {
        app_id: 'app-1',
        page: 1,
        page_size: 100
      }
    })
    expect(toast.error).toHaveBeenCalledWith('用户导出失败')
    expect(createObjectURL).not.toHaveBeenCalled()
  })

  it('keeps cached users and shows stale alert when refresh fails', async () => {
    setupStores('admin', 'app-1')
    const wrapper = await mountUserList()
    mockedApiGet.mockRejectedValueOnce({ response: { data: { message: '刷新失败' } } })

    headerButtonByText('刷新').click()
    await flushPromises()

    expect(wrapper.text()).toContain('当前显示的是上次成功加载的用户列表')
    expect(wrapper.text()).toContain('alpha')
    expect(toast.error).toHaveBeenCalledWith('刷新失败')
  })
})
