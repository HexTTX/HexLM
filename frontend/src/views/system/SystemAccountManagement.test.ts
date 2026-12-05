/******************************************************************************
 *  File: frontend/src/views/system/SystemAccountManagement.test.ts
 *  Description: Frontend module for SystemAccountManagement test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-06
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setListViewport } from '@/test/listViewport'
import { createPinia, setActivePinia } from 'pinia'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { defineComponent } from 'vue'
import api from '@/lib/axios'
import { useUserStore } from '@/stores/user'
import SystemAccountManagement from './SystemAccountManagement.vue'

const toast = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
}

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast,
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  },
}))

vi.mock('@/components/ui/select', () => ({
  Select: defineComponent({
    props: ['modelValue'],
    emits: ['update:modelValue'],
    provide() {
      return {
        updateSelectValue: (value: string) => this.$emit('update:modelValue', value),
      }
    },
    template: '<div data-testid="select-root"><slot /></div>',
  }),
  SelectTrigger: { template: '<button type="button" v-bind="$attrs"><slot /></button>' },
  SelectContent: { template: '<div v-bind="$attrs"><slot /></div>' },
  SelectItem: {
    props: ['value'],
    inject: ['updateSelectValue'],
    template: '<button type="button" @click="updateSelectValue(value)"><slot /></button>',
  },
  SelectValue: { template: '<span><slot /></span>' },
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPost = vi.mocked(api.post)
const mockedApiPut = vi.mocked(api.put)
const mockedApiDelete = vi.mocked(api.delete)
const resizeObserverCallbacks: ResizeObserverCallback[] = []

const flushTabMeasurements = async () => {
  resizeObserverCallbacks.splice(0).forEach(callback => callback([], {} as ResizeObserver))
  await flushPromises()
}

const componentPath = resolve(process.cwd(), 'src/views/system/SystemAccountManagement.vue')
const sessionAdminLastHeartbeatAt = '2026-07-05T01:48:00Z'

const formatExpectedLocalMinute = (value: string) => {
  const date = new Date(value)
  const pad = (num: number) => String(num).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

const apiAccounts = [
  {
    id: 'admin',
    username: 'admin',
    display_name: '系统管理员',
    email: 'admin@hexlm.local',
    role: 'super_admin',
    status: 'enabled',
    email_state: 'verified',
    active_sessions: 2,
    created_at: '2026-05-31 10:18',
    last_login_at: '2026-07-05 01:48',
    last_changed_at: '2026-07-04 23:16',
    two_factor_enabled: true,
    password_state: '正常',
    failed_login_count: 0,
    locked_reason: '无',
    last_success_login: '2026-07-05 01:48 / 127.0.0.1',
    last_failed_login: '2026-07-03 21:10 / 10.0.0.8',
    note: '系统主控账户，仅用于核心配置变更。',
    avatar: { seed: 'admin', color: '#2563eb', initials: '系' },
  },
  {
    id: 'auditor',
    username: 'audit',
    display_name: '审计员',
    email: 'audit@hexlm.local',
    role: 'auditor',
    status: 'enabled',
    email_state: 'pending',
    active_sessions: 1,
    created_at: '2026-06-12 14:05',
    last_login_at: '2026-07-04 20:24',
    last_changed_at: '2026-07-01 09:30',
    two_factor_enabled: false,
    password_state: '首次登录后已修改',
    failed_login_count: 1,
    locked_reason: '无',
    last_success_login: '2026-07-04 20:24 / 10.0.0.21',
    last_failed_login: '2026-07-02 08:41 / 10.0.0.21',
    note: '只读审计账户，用于检查操作日志和资金变动。',
    avatar: { seed: 'auditor', color: '#059669', initials: '审' },
  },
  {
    id: 'ops',
    username: 'ops-readonly',
    display_name: '只读运维',
    email: '',
    role: 'readonly_ops',
    status: 'locked',
    email_state: 'missing',
    active_sessions: 0,
    created_at: '2026-06-20 09:42',
    last_login_at: null,
    last_changed_at: '2026-07-05 00:12',
    two_factor_enabled: false,
    password_state: '需要重置',
    failed_login_count: 5,
    locked_reason: '连续登录失败触发安全锁定',
    last_success_login: '无',
    last_failed_login: '2026-07-05 00:12 / 10.0.0.32',
    note: '临时运维观察账户，当前因失败登录被锁定。',
    avatar: { seed: 'ops', color: '#ca8a04', initials: '只' },
  },
]

const mcpTokenMetadata = {
  id: 'mcp-token-existing',
  owner_user_id: 'admin',
  name: '现有自动化',
  prefix: 'hlm_mcp_existing',
  permission_level: 'read_only',
  expires_at: '2030-12-31T23:59:59Z',
  revoked_at: null,
  last_used_at: '2026-07-05T01:48:00Z',
  created_at: '2026-07-01T10:18:00Z',
}

const mockDefaultAccountApi = () => {
  mockedApiGet.mockImplementation((url: string) => {
    if (url === 'system/accounts') {
      return Promise.resolve({ data: { total: apiAccounts.length, items: apiAccounts } })
    }
    if (url.endsWith('/mcp-tokens')) {
      return Promise.resolve({ data: { total: 1, items: [mcpTokenMetadata] } })
    }
    if (url.endsWith('/sessions')) {
      return Promise.resolve({
        data: {
          total: 1,
          items: [
            {
              id: 'session-admin',
              app_id: 'admin',
              device_id: 'device-admin',
              device_info: 'Chrome / Windows',
              ip: '127.0.0.1',
              location: '广西玉林',
              carrier: '中国电信',
              status: 'online',
              user_agent: 'Mozilla/5.0 Chrome',
              created_at: '2026-07-05T01:40:00Z',
              last_heartbeat_at: sessionAdminLastHeartbeatAt,
            },
            {
              id: 'session-offline',
              app_id: 'admin',
              device_id: 'device-offline',
              device_info: 'Edge / Windows',
              ip: '127.0.0.2',
              location: '未知地区',
              carrier: '',
              status: 'offline',
              user_agent: 'Mozilla/5.0 Edge',
              created_at: '2026-07-05T00:40:00Z',
              last_heartbeat_at: '2026-07-05T00:48:00Z',
            },
          ],
        },
      })
    }
    if (url.endsWith('/audit')) {
      return Promise.resolve({
        data: {
          total: 2,
          items: [
            {
              log_id: 'account-audit-update',
              created_at: '2026-07-05T01:48:00Z',
              user_id: 'admin-root',
              module: 'account',
              action: 'update',
              target_id: 'admin',
              detail: '更新账户: admin',
              ip: '127.0.0.1',
              location: '广西玉林',
              carrier: '中国电信',
              user_agent: 'Mozilla/5.0',
              success: true,
            },
            {
              log_id: 'account-audit-revoke',
              created_at: '2026-07-04T23:16:00Z',
              user_id: 'admin-root',
              module: 'account',
              action: 'revoke_sessions',
              target_id: 'admin',
              detail: '撤销账户会话: admin',
              ip: '127.0.0.2',
              location: '未知地区',
              carrier: '',
              user_agent: 'Mozilla/5.0',
              success: true,
            },
          ],
        },
      })
    }
    const id = url.split('/').pop()
    const account = apiAccounts.find(item => item.id === id)
    return Promise.resolve({ data: account ?? apiAccounts[0] })
  })
}

describe('SystemAccountManagement', () => {
  beforeEach(() => {
    resizeObserverCallbacks.length = 0
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) {
        resizeObserverCallbacks.push(callback)
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    })
    setListViewport(true, 768)
    setActivePinia(createPinia())
    localStorage.clear()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockDefaultAccountApi()
    mockedApiPost.mockResolvedValue({ data: { success: true } })
    const adminAccount = apiAccounts[0]!
    mockedApiPut.mockImplementation((_url: string, payload: unknown) => {
      const body = payload as Record<string, unknown>
      return Promise.resolve({
      data: {
        ...adminAccount,
        display_name: body.display_name ?? adminAccount.display_name,
        email: body.email ?? adminAccount.email,
        role: body.role ?? adminAccount.role,
        status: body.status ?? adminAccount.status,
        note: body.note ?? adminAccount.note,
      },
    })
    })
    mockedApiDelete.mockResolvedValue({ data: { success: true } })
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    vi.spyOn(window, 'prompt').mockReturnValue('NewSecret123')
  })

  afterEach(() => {
    document.body.innerHTML = ''
    localStorage.clear()
    vi.clearAllMocks()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  function getBodyElement(selector: string): HTMLElement {
    const element = document.body.querySelector(selector)
    if (!element) throw new Error(`Unable to find ${selector} in document.body`)
    return element as HTMLElement
  }

  async function setBodyInput(selector: string, value: string) {
    const element = getBodyElement(selector) as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement
    element.value = value
    element.dispatchEvent(new Event('input', { bubbles: true }))
    element.dispatchEvent(new Event('change', { bubbles: true }))
    await flushPromises()
  }

  it('renders account governance toolbar and account table', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    wrapper.get('[data-testid="account-management-page"]')
    expect(wrapper.text()).not.toContain('管理后台账户、权限、安全状态、会话和审计入口')
    expect(wrapper.get('[data-testid="account-management-page"]').classes()).toContain('gap-3')
    expect(wrapper.get('[data-testid="account-management-search"]').classes()).toContain('h-8')
    expect(wrapper.get('[data-testid="account-management-search"]').classes()).not.toContain('h-9')
    expect(wrapper.get('[data-testid="account-management-search"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="account-management-status-filter-desktop"]').classes()).toContain('h-8')
    expect(wrapper.get('[data-testid="account-management-status-filter-desktop"]').classes()).not.toContain('h-9')
    expect(wrapper.get('[data-testid="account-management-status-filter-desktop"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="account-management-role-filter-desktop"]').classes()).toContain('h-8')
    expect(wrapper.get('[data-testid="account-management-role-filter-desktop"]').classes()).not.toContain('h-9')
    expect(wrapper.get('[data-testid="account-management-role-filter-desktop"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="account-management-filters"]').classes()).toEqual(expect.arrayContaining(['grid-cols-2', 'md:grid-cols-[minmax(180px,1fr)_140px_150px]']))
    expect(wrapper.get('[data-testid="account-management-search"]').classes()).toEqual(expect.arrayContaining(['col-span-2', 'md:col-span-1']))
    expect(wrapper.get('[data-testid="account-management-status-filter-desktop"]').classes()).toEqual(expect.arrayContaining(['hidden', 'md:flex']))
    expect(wrapper.get('[data-testid="account-management-status-filter-desktop-options"]').classes()).toEqual(expect.arrayContaining(['hidden', 'md:block']))
    expect(wrapper.get('[data-testid="account-management-role-filter-desktop"]').classes()).toEqual(expect.arrayContaining(['hidden', 'md:flex']))
    expect(wrapper.get('[data-testid="account-management-role-filter-desktop-options"]').classes()).toEqual(expect.arrayContaining(['hidden', 'md:block']))
    expect(wrapper.get('[data-testid="account-management-status-filter-mobile"]').classes()).toEqual(expect.arrayContaining(['md:hidden']))
    expect(wrapper.get('[data-testid="account-management-status-filter-mobile"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('[data-testid="account-management-role-filter-mobile"]').classes()).toEqual(expect.arrayContaining(['md:hidden']))
    expect(wrapper.get('[data-testid="account-management-role-filter-mobile"]').classes()).toContain('app-control-panel')
    expect(wrapper.get('label[for="account-management-search"]').text()).toBe('搜索账户')
    expect(wrapper.find('#account-management-search').exists()).toBe(true)
    expect(wrapper.get('label[for="account-management-status-filter-desktop"]').text()).toBe('筛选账户状态')
    expect(wrapper.find('#account-management-status-filter-desktop').exists()).toBe(true)
    expect(wrapper.get('label[for="account-management-status-filter-mobile"]').text()).toBe('筛选账户状态')
    expect(wrapper.find('#account-management-status-filter-mobile').exists()).toBe(true)
    expect(wrapper.get('label[for="account-management-role-filter-desktop"]').text()).toBe('筛选账户角色')
    expect(wrapper.find('#account-management-role-filter-desktop').exists()).toBe(true)
    expect(wrapper.get('label[for="account-management-role-filter-mobile"]').text()).toBe('筛选账户角色')
    expect(wrapper.find('#account-management-role-filter-mobile').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-management-email-filter"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="account-management-create-button"]').classes()).toEqual(expect.arrayContaining(['h-8', 'w-8', 'md:w-auto']))
    expect(wrapper.get('[data-testid="account-management-create-button"]').classes()).not.toContain('h-9')
    expect(wrapper.get('[data-testid="account-management-create-button"]').text()).toContain('新建账户')

    expect(wrapper.find('[data-testid="account-management-mobile-list"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="account-management-table"]').classes()).toEqual(expect.arrayContaining(['hidden', 'md:block']))
    expect(wrapper.get('[data-testid="account-management-table"]').text()).toContain('账户')
    expect(wrapper.get('[data-testid="account-row-admin"]').text()).toContain('admin')
    expect(wrapper.get('[data-testid="account-row-auditor"]').text()).toContain('audit')
    expect(wrapper.get('[data-testid="account-row-ops"]').text()).toContain('ops-readonly')
    expect(wrapper.get('[data-testid="account-avatar-admin"] svg').attributes('aria-label')).toBe('admin头像')
    expect(wrapper.get('[data-testid="account-row-admin"]').text()).not.toContain('已验证')
    expect(wrapper.get('[data-testid="account-row-auditor"]').text()).not.toContain('待验证')
  })

  it('uses an accordion for mobile account metadata without collapsing its actions', async () => {
    setListViewport(false, 768)
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    expect(wrapper.get('[data-testid="account-mobile-card-admin"]').classes()).toContain('app-content-panel')
    await wrapper.get('[data-testid="account-mobile-card-header-admin"]').trigger('click')
    expect(wrapper.get('[data-testid="account-mobile-card-details-admin"]').text()).toContain('角色')
    expect(wrapper.get('[data-testid="account-mobile-card-details-admin"]').text()).toContain('最后登录')
    expect(wrapper.get('[data-testid="account-mobile-card-role-admin"]').classes()).toEqual(expect.arrayContaining(['flex', 'items-center', 'justify-between']))
    expect(wrapper.get('[data-testid="account-mobile-card-sessions-admin"]').classes()).toEqual(expect.arrayContaining(['flex', 'items-center', 'justify-between']))
    expect(wrapper.get('[data-testid="account-mobile-card-actions-admin"]').classes()).toEqual(expect.arrayContaining(['grid', 'grid-cols-3']))

    await wrapper.get('[data-testid="account-mobile-card-header-auditor"]').trigger('click')
    expect(wrapper.find('[data-testid="account-mobile-card-details-admin"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="account-mobile-card-details-auditor"]').text()).toContain('会话')
    expect(wrapper.get('[data-testid="account-mobile-card-actions-auditor"]').classes()).toEqual(expect.arrayContaining(['grid', 'grid-cols-3']))
  })

  it('updates an account status from the mobile quick action', async () => {
    setListViewport(false, 768)
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-mobile-card-action-auditor-status"]').trigger('click')
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/accounts/auditor', { status: 'disabled' })
  })

  it('keeps account row action labels accessible without native title tooltips', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    const detailButton = wrapper.get('[data-testid="account-row-action-admin-detail"]')
    const securityButton = wrapper.get('[data-testid="account-row-action-admin-security"]')
    const statusButton = wrapper.get('[data-testid="account-row-action-admin-status"]')

    expect(detailButton.attributes('aria-label')).toBe('查看详情')
    expect(securityButton.attributes('aria-label')).toBe('安全状态')
    expect(statusButton.attributes('aria-label')).toBe('禁用账户')
    expect(detailButton.attributes('title')).toBeUndefined()
    expect(securityButton.attributes('title')).toBeUndefined()
    expect(statusButton.attributes('title')).toBeUndefined()
  })

  it('renders account avatars with the shared identicon rule', async () => {
    mockedApiGet.mockResolvedValueOnce({
      data: {
        total: 1,
        items: [
          {
            id: 'admin-api',
            username: 'admin',
            display_name: '系统管理员',
            email: 'admin@hexlm.local',
            role: 'super_admin',
            status: 'enabled',
            email_state: 'verified',
            active_sessions: 1,
            created_at: '2026-07-01T10:18:00Z',
            last_login_at: '2026-07-05T01:48:00Z',
            last_changed_at: '2026-07-04T23:16:00Z',
            two_factor_enabled: false,
            password_state: '正常',
            failed_login_count: 0,
            locked_reason: '无',
            avatar: {
              seed: 'admin-api',
              color: '#2563eb',
              initials: 'A',
            },
          },
        ],
      },
    })

    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('system/accounts', expect.anything())
    expect(wrapper.find('[data-testid="account-row-admin"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="account-row-admin-api"]').text()).toContain('admin')
    const avatar = wrapper.get('[data-testid="account-avatar-admin-api"]')
    expect(avatar.find('svg').attributes('aria-label')).toBe('admin头像')
    expect(avatar.find('[data-identicon-cell="on"]').exists()).toBe(true)
  })

  it('keeps the account list usable when legacy API avatar fields are missing', async () => {
    mockedApiGet.mockResolvedValueOnce({
      data: {
        total: 1,
        items: [
          {
            id: 'no-avatar',
            username: 'no-avatar',
            display_name: '无头像账户',
            email: '',
            role: 'admin',
            status: 'enabled',
            created_at: '2026-07-01T10:18:00Z',
            last_changed_at: '2026-07-04T23:16:00Z',
          },
        ],
      },
    })

    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    expect(wrapper.get('[data-testid="account-row-no-avatar"]').text()).toContain('no-avatar')
    const avatar = wrapper.get('[data-testid="account-avatar-no-avatar"]')
    expect(avatar.find('svg').attributes('aria-label')).toBe('no-avatar头像')
    expect(avatar.find('[data-identicon-cell="on"]').exists()).toBe(true)
  })

  it('shows an error state when account loading fails', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    mockedApiGet.mockRejectedValueOnce(new Error('system accounts api unavailable'))

    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    expect(wrapper.get('[data-testid="account-management-table"]').text()).toContain('账户列表加载失败')
  })

  it('filters accounts by username, status and role', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-management-search"]').setValue('audit')
    expect(wrapper.find('[data-testid="account-row-auditor"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-row-admin"]').exists()).toBe(false)

    await wrapper.get('[data-testid="account-management-search"]').setValue('')
    const desktopStatusFilterOptions = wrapper.get('[data-testid="account-management-status-filter-desktop-options"]')
    const desktopRoleFilterOptions = wrapper.get('[data-testid="account-management-role-filter-desktop-options"]')
    await desktopStatusFilterOptions.findAll('button').find(button => button.text() === '锁定')!.trigger('click')
    expect(wrapper.find('[data-testid="account-row-ops"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-row-admin"]').exists()).toBe(false)

    await desktopStatusFilterOptions.findAll('button').find(button => button.text() === '全部状态')!.trigger('click')
    await desktopRoleFilterOptions.findAll('button').find(button => button.text() === '只读运维')!.trigger('click')
    expect(wrapper.find('[data-testid="account-row-ops"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-row-auditor"]').exists()).toBe(false)
  })

  it('opens the create account drawer with first-version fields', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-management-create-button"]').trigger('click')

    expect(getBodyElement('[data-testid="account-management-drawer"]').textContent).toContain('新建账户')
    getBodyElement('[data-testid="account-create-username"]')
    expect(document.body.querySelector('[data-testid="account-create-display-name"]')).toBeNull()
    getBodyElement('[data-testid="account-create-password"]')
    getBodyElement('[data-testid="account-create-email"]')
    const createRole = getBodyElement('[data-testid="account-create-role"]')
    expect(createRole.className).toContain('hidden')
    expect(createRole.className).toContain('md:block')
    expect(getBodyElement('[data-testid="account-create-role-mobile"]').className).toContain('md:hidden')
    expect(createRole.textContent).not.toContain('超级管理')
    const createStatus = getBodyElement('[data-testid="account-create-status"]')
    expect(createStatus.className).toContain('hidden')
    expect(createStatus.className).toContain('md:block')
    expect(getBodyElement('[data-testid="account-create-status-mobile"]').className).toContain('md:hidden')
    getBodyElement('[data-testid="account-create-force-password-change"]')
    getBodyElement('[data-testid="account-create-note"]')
  })

  it('uses a theme-style account drawer with fixed header content and footer areas', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-management-create-button"]').trigger('click')

    expect(wrapper.find('[data-testid="account-management-drawer"]').exists()).toBe(false)
    expect(document.body.querySelector('[data-testid="account-management-drawer"]')).not.toBeNull()
    expect(document.body.querySelector('[data-testid="account-management-drawer-overlay"]')).not.toBeNull()
    expect(document.body.querySelector('[data-testid="account-management-drawer-panel"]')).not.toBeNull()
    expect(getBodyElement('[data-testid="account-management-drawer-panel"]').className).toContain('w-[460px]')
    expect(document.body.querySelector('[data-testid="account-management-drawer-header"]')?.textContent).toContain('新建账户')
    const createScroll = getBodyElement('[data-testid="account-management-drawer-content"]')
    expect(createScroll.className).toContain('overflow-x-hidden')
    expect(createScroll.className).toContain('overflow-y-auto')
    expect(createScroll.className).toContain('[scrollbar-gutter:stable]')
    expect(document.body.querySelector('[data-testid="account-management-drawer-create-content"]')).not.toBeNull()
    expect(document.body.querySelector('[data-testid="account-management-drawer-footer"]')?.textContent).toContain('创建后需首次登录初始化')

    const createButton = getBodyElement('[data-testid="account-create-submit"]')
    expect(createButton.getAttribute('aria-label')).toBe('创建账户')
    expect(createButton.textContent?.trim()).toBe('')
    expect(document.body.querySelector('[data-testid="account-drawer-cancel"]')).toBeNull()
  })

  it('keeps the drawer root mounted during close transitions', () => {
    const source = readFileSync(componentPath, 'utf8')

    expect(source).toContain('.account-drawer-enter-active,')
    expect(source).toContain('.account-drawer-leave-active {')
    expect(source).toContain('transition: opacity 0.25s ease;')
  })

  it('opens account detail drawer with profile security sessions and audit panels', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()
    await flushTabMeasurements()

    expect(getBodyElement('[data-testid="account-management-drawer"]').textContent).toContain('账户详情')
    expect(getBodyElement('[data-testid="account-detail-profile"]').textContent).toContain('admin')
    expect((getBodyElement('[data-testid="account-profile-email"]').querySelector('input') as HTMLInputElement).value).toBe('admin@hexlm.local')
    expect(document.body.querySelector('[data-testid="account-detail-tab-permissions"]')).toBeNull()
    const saveButton = getBodyElement('[data-testid="account-save-submit"]')
    expect(saveButton.getAttribute('aria-label')).toBe('保存更改')
    expect(saveButton.textContent?.trim()).toBe('')
    const footer = getBodyElement('[data-testid="account-management-drawer-footer"]')
    expect(footer.textContent).not.toContain('超级管理')
    expect(footer.textContent).not.toContain('启用')
    const footerDeleteArea = getBodyElement('[data-testid="account-drawer-delete-area"]')
    const footerDeleteButton = getBodyElement('[data-testid="account-profile-delete-button"]')
    expect(footerDeleteArea.contains(footerDeleteButton)).toBe(true)
    expect(footerDeleteButton.getAttribute('aria-label')).toBe('删除账户')
    expect(footerDeleteButton.className).toContain('h-9')
    expect(footerDeleteButton.className).toContain('w-9')
    expect(footerDeleteButton.className).not.toContain('h-8')
    expect(footerDeleteButton.className).not.toContain('w-8')
    const footerDeleteClasses = footerDeleteButton.className.split(/\s+/)
    expect(footerDeleteClasses).not.toContain('border')
    expect(footerDeleteClasses).not.toContain('border-destructive')
    expect(footerDeleteButton.className).toContain('text-destructive')
    expect(document.body.querySelector('[data-testid="account-drawer-cancel"]')).toBeNull()
    const statusSelect = getBodyElement('[data-testid="account-profile-status"]').querySelector('select') as HTMLSelectElement
    const roleSelect = getBodyElement('[data-testid="account-profile-role"]').querySelector('select') as HTMLSelectElement
    expect(statusSelect.disabled).toBe(true)
    expect(roleSelect.disabled).toBe(true)
    expect(statusSelect.title).toBe('')
    expect(roleSelect.title).toBe('')
    expect(statusSelect.className).toContain('hidden')
    expect(statusSelect.className).toContain('md:block')
    expect(getBodyElement('[data-testid="account-profile-status-select-mobile"]').className).toContain('md:hidden')
    expect(roleSelect.className).toContain('hidden')
    expect(roleSelect.className).toContain('md:block')
    expect(getBodyElement('[data-testid="account-profile-role-select-mobile"]').className).toContain('md:hidden')
    const deleteButton = getBodyElement('[data-testid="account-profile-delete-button"]') as HTMLButtonElement
    expect(deleteButton.disabled).toBe(true)
    expect(deleteButton.getAttribute('aria-label')).toBe('删除账户')
    deleteButton.click()
    expect(document.body.querySelector('[data-testid="confirm-delete-dialog"]')).toBeNull()
    expect(mockedApiDelete).not.toHaveBeenCalled()

    const detailTabs = getBodyElement('[data-testid="account-detail-tabs"]')
    expect(detailTabs.className).toContain('grid-cols-3')
    expect(detailTabs.className).toContain('account-detail-tabs-list')
    expect(detailTabs.className).toContain('h-12')
    expect(detailTabs.className).toContain('items-center')
    expect(detailTabs.querySelectorAll('[role="tab"]')).toHaveLength(3)
    expect(detailTabs.querySelector('.hexlm-tabs-indicator')).not.toBeNull()
    const detailScroll = getBodyElement('[data-testid="account-management-drawer-detail-scroll"]')
    expect(detailScroll.className).toContain('min-h-0')
    expect(detailScroll.className).toContain('overflow-x-hidden')
    expect(detailScroll.className).toContain('overflow-y-auto')
    expect(detailScroll.className).toContain('[scrollbar-gutter:stable]')
    expect(getBodyElement('[data-testid="account-management-drawer-detail-content"]')).not.toBeNull()
    expect(detailTabs.compareDocumentPosition(detailScroll) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(getBodyElement('[data-testid="account-detail-tab-profile"]').className).toContain('w-full')
    expect(getBodyElement('[data-testid="account-detail-tab-profile"]').className).toContain('self-center')
    expect(getBodyElement('[data-testid="account-detail-tab-profile"]').className).toContain('leading-none')
    expect(getBodyElement('[data-testid="account-detail-tab-profile"]').textContent).toContain('信息')
    expect(getBodyElement('[data-testid="account-detail-tab-security"]').className).toContain('w-full')
    expect(getBodyElement('[data-testid="account-detail-tab-security"]').textContent).toContain('安全')
    expect(document.body.querySelector('[data-testid="account-detail-tab-audit"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="account-detail-audit"]')).toBeNull()

    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await flushPromises()
    expect(getBodyElement('[data-testid="account-detail-security"]').textContent).toContain('二次验证')
    expect(getBodyElement('[data-testid="account-detail-security"]').textContent).toContain('必须改密')
    expect(getBodyElement('[data-testid="account-detail-security"]').textContent).not.toContain('发送验证邮件')

    getBodyElement('[data-testid="account-detail-tab-sessions"]').click()
    await flushPromises()
    expect(getBodyElement('[data-testid="account-detail-sessions"]').textContent).not.toContain('活跃会话')
    expect(getBodyElement('[data-testid="account-detail-sessions"]').textContent).not.toContain('注销全部会话')
    expect(getBodyElement('[data-testid="account-detail-sessions"]').textContent).not.toContain('设备 / 浏览器')
    const sessionRow = getBodyElement('[data-testid="account-session-session-admin"]')
    expect(sessionRow.className).toContain('max-sm:grid-cols-[minmax(0,1fr)_auto_auto]')
    expect(getBodyElement('[data-testid="account-session-session-admin-status"]').className).toContain('hidden')
    expect(getBodyElement('[data-testid="account-session-session-admin-status"]').className).toContain('sm:block')
    expect(getBodyElement('[data-testid="account-session-session-admin-mobile-active-line"]').className).toContain('sm:hidden')
    const mobileSessionSummary = getBodyElement('[data-testid="account-session-session-admin-mobile-summary"]')
    expect(mobileSessionSummary.className).toContain('sm:hidden')
    expect(mobileSessionSummary.textContent).toContain('广西玉林')
    expect(mobileSessionSummary.textContent).not.toContain('127.0.0.1')
    expect(sessionRow.className).toContain('max-sm:py-1.5')
    expect(document.body.querySelector('[data-testid="account-session-session-offline-mobile-active-line"]')).toBeNull()

    expect(mockedApiGet).not.toHaveBeenCalledWith('system/accounts/admin/audit')
  })

  it('shows security status summary as field value rows', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()
    expect(getBodyElement('[data-testid="account-profile-status"]').getAttribute('title')).toBeNull()
    expect(getBodyElement('[data-testid="account-profile-status"] select').getAttribute('title')).toBeNull()
    expect(getBodyElement('[data-testid="account-profile-role"]').getAttribute('title')).toBeNull()
    expect(getBodyElement('[data-testid="account-profile-role"] select').getAttribute('title')).toBeNull()
    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await flushPromises()

    const summary = getBodyElement('[data-testid="account-security-summary"]')
    expect(summary.className).toContain('space-y-2')

    const primaryRow = getBodyElement('[data-testid="account-security-primary-row"]')
    expect(primaryRow.className).toContain('grid-cols-2')

    const passwordState = getBodyElement('[data-testid="account-security-password-state"]')
    expect(primaryRow.children[0]).toBe(passwordState)
    expect(passwordState.className).toContain('grid-cols-[72px_minmax(0,1fr)]')
    expect(passwordState.children[0]?.textContent).toBe('密码状态')
    expect(passwordState.children[1]?.textContent).toBe('正常')

    const twoFactor = getBodyElement('[data-testid="account-security-two-factor"]')
    expect(primaryRow.children[1]).toBe(twoFactor)
    expect(twoFactor.className).toContain('grid-cols-[72px_minmax(0,1fr)]')
    expect(twoFactor.children[0]?.textContent).toBe('二次验证')
    expect(twoFactor.children[1]?.textContent).toBe('开启')

    const failedLoginCount = getBodyElement('[data-testid="account-security-failed-login-count"]')
    expect(failedLoginCount.className).toContain('grid-cols-[88px_minmax(0,1fr)]')
    expect(failedLoginCount.children[0]?.textContent).toBe('失败登录次数')
    expect(failedLoginCount.children[1]?.textContent).toBe('0')

    const lockedReason = getBodyElement('[data-testid="account-security-locked-reason"]')
    expect(lockedReason.className).toContain('grid-cols-[88px_minmax(0,1fr)]')
    expect(lockedReason.children[0]?.textContent).toBe('锁定状态')
    expect(lockedReason.children[1]?.textContent).toBe('无')

    const loginTimeline = getBodyElement('[data-testid="account-security-login-timeline"]')
    expect(loginTimeline.className).toContain('space-y-2')
    for (const [testId, label] of [
      ['account-security-last-success-login', '最近成功登录'],
      ['account-security-last-failed-login', '最近失败登录'],
    ]) {
      const row = getBodyElement(`[data-testid="${testId}"]`)
      expect(loginTimeline.contains(row)).toBe(true)
      expect(row.className).toContain('grid-cols-[88px_minmax(0,1fr)]')
      expect(row.children[0]?.textContent).toBe(label)
      expect(row.children[1]?.className).toContain('text-right')
    }
  })

  it('shows disabled two factor status as closed', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-auditor-detail"]').trigger('click')
    await flushPromises()
    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await flushPromises()

    expect(getBodyElement('[data-testid="account-security-two-factor"]').children[1]?.textContent).toBe('关闭')
  })

  it('shows username without the redundant email in the profile summary', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()

    const usernameBlock = getBodyElement('[data-testid="account-profile-summary-username"]')
    expect(usernameBlock.textContent).toContain('用户名')
    expect(usernameBlock.textContent).toContain('admin')
    expect(usernameBlock.textContent).not.toContain('登录名')
    const profileAvatar = usernameBlock.querySelector('[data-testid="account-profile-avatar"]') as HTMLElement
    expect(profileAvatar).not.toBeNull()
    expect(profileAvatar.querySelector('svg')?.getAttribute('aria-label')).toBe('admin头像')
    expect(profileAvatar.querySelector('[data-identicon-cell="on"]')).not.toBeNull()
    expect(usernameBlock.querySelector('[data-testid="account-profile-delete-button"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="account-profile-summary-email"]')).toBeNull()
    expect(usernameBlock.textContent).not.toContain('admin@hexlm.local')
    expect(document.body.querySelector('[data-testid="account-profile-summary-timeline"]')).toBeNull()
  })

  it('places created and last changed metadata below the note editor', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()

    const noteField = getBodyElement('[data-testid="account-profile-note"]')
    const timeline = getBodyElement('[data-testid="account-profile-timeline"]')
    expect(timeline.className).toContain('space-y-2')
    expect(timeline.className).not.toContain('grid-cols-2')
    expect(noteField.compareDocumentPosition(timeline) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(getBodyElement('[data-testid="account-profile-created"]').textContent).toContain('创建时间')
    expect(getBodyElement('[data-testid="account-profile-created"]').textContent).toContain('2026-05-31 10:18')
    expect(getBodyElement('[data-testid="account-profile-last-changed"]').textContent).toContain('最后修改')
    expect(getBodyElement('[data-testid="account-profile-last-changed"]').textContent).toContain('2026-07-04 23:16')
    expect(getBodyElement('[data-testid="account-profile-last-changed"]').querySelector('[data-testid="account-profile-delete-button"]')).toBeNull()
    expect(getBodyElement('[data-testid="account-profile-created"]').compareDocumentPosition(getBodyElement('[data-testid="account-profile-last-changed"]')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('shows install-created super admin status and role controls as disabled in the drawer', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()

    const profile = getBodyElement('[data-testid="account-detail-profile"]')
    expect(profile.textContent).not.toContain('邮箱状态')
    expect(document.body.querySelector('[data-testid="account-profile-email-state"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="account-row-action-admin-permissions"]')).toBeNull()
    const statusField = getBodyElement('[data-testid="account-profile-status"]')
    const roleField = getBodyElement('[data-testid="account-profile-role"]')
    const statusSelect = statusField.querySelector('select') as HTMLSelectElement
    const roleSelect = roleField.querySelector('select') as HTMLSelectElement

    expect(statusField.textContent).toContain('账户状态')
    expect(roleField.textContent).toContain('权限角色')
    expect(statusSelect.value).toBe('enabled')
    expect(roleSelect.value).toBe('super_admin')
    expect(statusSelect.disabled).toBe(true)
    expect(roleSelect.disabled).toBe(true)
    expect(statusSelect.title).toBe('')
    expect(roleSelect.title).toBe('')
  })

  it('keeps account status before email settings and role selection for regular accounts', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-auditor-detail"]').trigger('click')
    await flushPromises()

    const profile = getBodyElement('[data-testid="account-detail-profile"]')
    expect(profile.textContent).not.toContain('邮箱状态')
    expect(document.body.querySelector('[data-testid="account-profile-email-state"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="account-row-action-auditor-permissions"]')).toBeNull()

    const statusField = getBodyElement('[data-testid="account-profile-status"]')
    const emailField = getBodyElement('[data-testid="account-profile-email"]')
    const roleField = getBodyElement('[data-testid="account-profile-role"]')

    expect(statusField.textContent).toContain('账户状态')
    expect(emailField.textContent).toContain('邮箱设置')
    expect(roleField.textContent).toContain('权限角色')
    expect((roleField.querySelector('select') as HTMLSelectElement).value).toBe('auditor')
    expect(statusField.compareDocumentPosition(emailField) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(emailField.compareDocumentPosition(roleField) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('creates an account through the system accounts API', async () => {
    mockedApiPost.mockResolvedValueOnce({
      data: {
        id: 'operator',
        username: 'operator',
        display_name: 'Operator',
        email: 'operator@example.test',
        role: 'admin',
        status: 'enabled',
        email_state: 'verified',
        active_sessions: 0,
        created_at: '2026-07-06T01:00:00Z',
        last_changed_at: '2026-07-06T01:00:00Z',
        avatar: { seed: 'operator', color: '#0891b2', initials: 'O' },
      },
    })
    mockedApiPost.mockResolvedValueOnce({ data: { success: true } })
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-management-create-button"]').trigger('click')
    expect(getBodyElement('[data-testid="account-management-drawer-panel"]').textContent).toContain('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    await setBodyInput('[data-testid="account-create-username"]', 'operator')
    await setBodyInput('[data-testid="account-create-password"]', 'Secret123')
    await setBodyInput('[data-testid="account-create-email"]', 'operator@example.test')
    getBodyElement('[data-testid="account-create-submit"]').click()
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/accounts', expect.objectContaining({
      username: 'operator',
      password: 'Secret123',
      email: 'operator@example.test',
    }))
    expect(mockedApiPost).toHaveBeenCalledWith('system/accounts', expect.not.objectContaining({
      display_name: expect.anything(),
    }))
    expect(mockedApiPost).toHaveBeenCalledWith('system/accounts/operator/force-password-change', { force: true })
    expect(mockedApiGet).toHaveBeenCalledWith('system/accounts', expect.anything())
    expect(toast.success).toHaveBeenCalledWith('账户已创建')
  })

  it('rejects weak account create password before submitting', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-management-create-button"]').trigger('click')
    await setBodyInput('[data-testid="account-create-username"]', 'operator')
    await setBodyInput('[data-testid="account-create-password"]', 'secret123')
    getBodyElement('[data-testid="account-create-submit"]').click()
    await flushPromises()

    expect(getBodyElement('[data-testid="account-management-drawer-panel"]').textContent).toContain('密码需为 8-16 位，且同时包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(mockedApiPost).not.toHaveBeenCalledWith('system/accounts', expect.anything())
  })

  it('saves account profile changes through the update API', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="account-profile-display-name-input"]')).toBeNull()
    await setBodyInput('[data-testid="account-profile-email"] input', 'admin-updated@hexlm.local')
    getBodyElement('[data-testid="account-save-submit"]').click()
    await flushPromises()

    expect(mockedApiPut).toHaveBeenCalledWith('system/accounts/admin', expect.objectContaining({
      email: 'admin-updated@hexlm.local',
    }))
    expect(mockedApiPut).toHaveBeenCalledWith('system/accounts/admin', expect.not.objectContaining({
      display_name: expect.anything(),
    }))
    expect(mockedApiPut).toHaveBeenCalledWith('system/accounts/admin', expect.not.objectContaining({
      role: expect.anything(),
      status: expect.anything(),
    }))
    expect(toast.success).toHaveBeenCalledWith('账户已保存')
  })

  it('shows a toast when saving an account fails', async () => {
    mockedApiPut.mockRejectedValueOnce(new Error('save failed'))
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()
    getBodyElement('[data-testid="account-save-submit"]').click()
    await flushPromises()

    expect(toast.error).toHaveBeenCalledWith('保存账户失败')
  })

  it('deletes an account through the delete API after confirmation', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-auditor-detail"]').trigger('click')
    await flushPromises()
    getBodyElement('[data-testid="account-profile-delete-button"]').click()
    await flushPromises()

    expect(document.body.textContent).toContain('确定要对 audit 账户执行删除操作')
    expect(window.confirm).not.toHaveBeenCalled()
    expect(mockedApiDelete).not.toHaveBeenCalled()

    const confirmButton = Array.from(document.body.querySelectorAll('button')).find(btn => btn.textContent?.trim() === '确认删除')
    expect(confirmButton).toBeTruthy()
    confirmButton!.click()
    await flushPromises()

    expect(mockedApiDelete).toHaveBeenCalledWith('system/accounts/auditor')
    expect(toast.success).toHaveBeenCalledWith('账户已删除')
  })

  it('calls security and session action APIs from the drawer', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()
    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await flushPromises()
    getBodyElement('[data-testid="account-security-reset-password"]').click()
    await flushPromises()
    expect(window.prompt).not.toHaveBeenCalled()
    expect(getBodyElement('[data-testid="account-reset-password-dialog"]').textContent).toContain('重置密码')
    expect(getBodyElement('[data-testid="account-reset-password-dialog"]').textContent).toContain('8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    await setBodyInput('[data-testid="account-reset-password-input"]', 'NewSecret123')
    await setBodyInput('[data-testid="account-reset-password-confirm"]', 'NewSecret123')
    getBodyElement('[data-testid="account-reset-password-submit"]').click()
    await flushPromises()
    getBodyElement('[data-testid="account-security-force-password-change"]').click()
    await flushPromises()
    getBodyElement('[data-testid="account-security-unlock"]').click()
    await flushPromises()

    const securityActions = getBodyElement('[data-testid="account-security-actions"]')
    expect(securityActions.className).toContain('grid-cols-3')
    expect(getBodyElement('[data-testid="account-security-reset-password"]').textContent).toContain('重置密码')
    expect(getBodyElement('[data-testid="account-security-force-password-change"]').textContent).toContain('必须改密')
    expect(getBodyElement('[data-testid="account-security-unlock"]').textContent).toContain('解除锁定')
    expect(document.body.querySelector('[data-testid="account-security-send-email"]')).toBeNull()

    expect(mockedApiPost).toHaveBeenCalledWith('system/accounts/admin/reset-password', { new_password: 'NewSecret123' })
    expect(mockedApiPost).toHaveBeenCalledWith('system/accounts/admin/force-password-change', { force: true })
    expect(mockedApiPost).toHaveBeenCalledWith('system/accounts/admin/unlock')
    expect(mockedApiPost).not.toHaveBeenCalledWith('system/accounts/admin/send-verification-email')
    expect(toast.success).toHaveBeenCalledWith('密码已重置')
    expect(toast.success).toHaveBeenCalledWith('已设置强制改密')
    expect(toast.success).toHaveBeenCalledWith('账户已解锁')

    getBodyElement('[data-testid="account-detail-tab-sessions"]').click()
    await flushPromises()
    expect(mockedApiGet).toHaveBeenCalledWith('system/accounts/admin/sessions')
    expect(getBodyElement('[data-testid="account-session-session-admin"]').textContent).toContain(formatExpectedLocalMinute(sessionAdminLastHeartbeatAt))
    expect(getBodyElement('[data-testid="account-session-session-admin"]').textContent).toContain('广西玉林')
    expect(getBodyElement('[data-testid="account-session-session-admin"]').textContent).not.toContain('Chrome / Windows')
    const sessionLocation = getBodyElement('[data-testid="account-session-session-admin"] [data-testid="ip-location-text"]')
    expect(sessionLocation.textContent).not.toContain('127.0.0.1 [广西玉林]')
    expect(sessionLocation.className).toContain('justify-self-center')
    expect(sessionLocation.className).toContain('font-sans')
    expect(sessionLocation.className).toContain('text-sm')
    expect(sessionLocation.className).toContain('font-medium')
    expect(sessionLocation.className).toContain('!text-foreground')
    expect(sessionLocation.className).toContain('!bg-transparent')
    expect(getBodyElement('[data-testid="account-session-session-admin-heartbeat"]').className).toContain('text-xs')
    expect(getBodyElement('[data-testid="account-session-session-admin-heartbeat"]').className).toContain('text-muted-foreground')
    const onlineStatusIcon = getBodyElement('[data-testid="account-session-session-admin"] [aria-label="在线状态"]')
    expect(onlineStatusIcon.getAttribute('title')).toBeNull()

    const detailButton = getBodyElement('[data-testid="account-session-session-admin-detail"]')
    expect(detailButton.getAttribute('aria-label')).toBe('会话详情')
    detailButton.click()
    await flushPromises()
    expect(getBodyElement('[data-testid="account-session-detail-dialog"]').textContent).toContain('会话详情')
    expect(getBodyElement('[data-testid="account-session-detail-dialog"]').textContent).toContain('Chrome / Windows')
    expect(getBodyElement('[data-testid="account-session-detail-dialog"]').textContent).toContain('127.0.0.1 [广西玉林]')
    expect(getBodyElement('[data-testid="account-session-detail-dialog"]').textContent).not.toContain('创建时间')

    const revokeButton = getBodyElement('[data-testid="account-session-session-admin-revoke"]') as HTMLButtonElement
    expect(revokeButton.getAttribute('aria-label')).toBe('注销会话')
    expect(revokeButton.disabled).toBe(false)
    revokeButton.click()
    await flushPromises()
    expect(mockedApiPost).toHaveBeenCalledWith('system/accounts/admin/sessions/session-admin/revoke')
    expect(toast.success).toHaveBeenCalledWith('会话已注销')

    const offlineRevokeButton = getBodyElement('[data-testid="account-session-session-offline-revoke"]') as HTMLButtonElement
    expect(offlineRevokeButton.getAttribute('aria-label')).toBe('不可注销')
    expect(offlineRevokeButton.disabled).toBe(true)
  })

  it('rejects weak reset password before submitting', async () => {
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()
    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await flushPromises()
    getBodyElement('[data-testid="account-security-reset-password"]').click()
    await flushPromises()
    await setBodyInput('[data-testid="account-reset-password-input"]', 'secret123')
    await setBodyInput('[data-testid="account-reset-password-confirm"]', 'secret123')
    getBodyElement('[data-testid="account-reset-password-submit"]').click()
    await flushPromises()

    expect(getBodyElement('[data-testid="account-reset-password-dialog"]').textContent).toContain('密码需为 8-16 位，且同时包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字')
    expect(mockedApiPost).not.toHaveBeenCalledWith('system/accounts/admin/reset-password', { new_password: 'secret123' })
  })

  it('manages MCP tokens with one-time plaintext reveal and metadata-only follow-up views', async () => {
    const userStore = useUserStore()
    userStore.setLogin('admin-token', { id: 'admin', username: 'admin', role: 'super_admin' })
    const clipboardWrite = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText: clipboardWrite } })
    const issuedPlaintext = 'hlm_mcp_issued_plaintext_value'
    const issuedMetadata = {
      ...mcpTokenMetadata,
      id: 'mcp-token-issued',
      name: '生产自动化',
      prefix: 'hlm_mcp_issued',
      permission_level: 'operations',
      last_used_at: null,
    }
    mockedApiPost.mockImplementation((url: string) => {
      if (url === 'system/accounts/admin/mcp-tokens') {
        return Promise.resolve({ data: { token: issuedPlaintext, metadata: issuedMetadata } })
      }
      return Promise.resolve({ data: { success: true } })
    })
    mockedApiDelete.mockResolvedValue({
      data: {
        ...issuedMetadata,
        revoked_at: '2026-08-20T02:00:00Z',
      },
    })

    const wrapper = mount(SystemAccountManagement)
    await flushPromises()
    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()
    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await flushPromises()

    const tokenSection = getBodyElement('[data-testid="account-security-mcp-tokens"]')
    expect(tokenSection.className).toContain('space-y-2')
    expect(getBodyElement('[data-testid="account-mcp-token-create"]').getAttribute('aria-label')).toBe('创建 MCP Token')
    const existingTokenRow = getBodyElement('[data-testid="account-mcp-token-mcp-token-existing"]')
    expect(existingTokenRow.className).toContain('grid-cols-[minmax(0,1fr)_64px_104px_32px]')
    expect(existingTokenRow.className).toContain('max-sm:grid-cols-[minmax(0,1fr)_32px]')
    expect(existingTokenRow.className).toContain('max-sm:divide-x-0')
    expect(existingTokenRow.textContent).toContain('现有自动化')
    expect(existingTokenRow.textContent).not.toContain('hlm_mcp_existing')

    getBodyElement('[data-testid="account-mcp-token-mcp-token-existing-detail"]').click()
    await flushPromises()
    const detailDialog = getBodyElement('[data-testid="account-mcp-token-detail-dialog"]')
    expect(detailDialog.textContent).toContain('hlm_mcp_existing')
    expect(detailDialog.textContent).not.toContain(issuedPlaintext)
    getBodyElement('[data-testid="account-mcp-token-create"]').click()
    await flushPromises()

    await setBodyInput('[data-testid="account-mcp-token-name"]', '生产自动化')
    await setBodyInput('[data-testid="account-mcp-token-expires-at"]', '2030-12-31')
    const operationsOption = Array.from(document.body.querySelectorAll('button'))
      .find(button => button.textContent?.trim() === '可操作')
    expect(operationsOption).toBeTruthy()
    operationsOption!.click()
    await flushPromises()
    getBodyElement('[data-testid="account-mcp-token-issue"]').click()
    await flushPromises()

    expect(mockedApiPost).toHaveBeenCalledWith('system/accounts/admin/mcp-tokens', {
      name: '生产自动化',
      permission_level: 'operations',
      expires_at: expect.any(String),
    })
    const revealDialog = getBodyElement('[data-testid="account-mcp-token-reveal-dialog"]')
    expect((getBodyElement('[data-testid="account-mcp-token-plaintext"]') as HTMLInputElement).value).toBe(issuedPlaintext)
    expect(revealDialog.textContent).toContain('关闭后将无法再次查看')
    getBodyElement('[data-testid="account-mcp-token-copy"]').click()
    await flushPromises()
    expect(clipboardWrite).toHaveBeenCalledWith(issuedPlaintext)
    getBodyElement('[data-testid="account-mcp-token-reveal-close"]').click()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="account-mcp-token-reveal-dialog"]')).toBeNull()
    expect(document.body.innerHTML).not.toContain(issuedPlaintext)

    getBodyElement('[data-testid="account-mcp-token-mcp-token-issued-revoke"]').click()
    await flushPromises()
    expect(getBodyElement('[data-testid="account-mcp-token-revoke-dialog"]').textContent).toContain('撤销“生产自动化”')
    getBodyElement('[data-testid="account-mcp-token-revoke-confirm"]').click()
    await flushPromises()
    expect(mockedApiDelete).toHaveBeenCalledWith('system/accounts/admin/mcp-tokens/mcp-token-issued')
    expect(getBodyElement('[data-testid="account-mcp-token-mcp-token-issued"]').textContent).toContain('已撤销')
    expect(document.body.querySelector('[data-testid="account-mcp-token-mcp-token-issued-revoke"]')).toBeNull()
  })

  it('hides MCP token controls and skips metadata loading for non-super-admin operators', async () => {
    const userStore = useUserStore()
    userStore.setLogin('admin-token', { id: 'auditor', username: 'audit', role: 'admin' })
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()
    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()
    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await flushPromises()

    expect(document.body.querySelector('[data-testid="account-security-mcp-tokens"]')).toBeNull()
    expect(mockedApiGet).not.toHaveBeenCalledWith('system/accounts/admin/mcp-tokens')
  })

  it('syncs local user state when forcing password change for the current account', async () => {
    const userStore = useUserStore()
    userStore.setLogin('admin-token', { id: 'admin', username: 'admin', role: 'super_admin' })
    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    await wrapper.get('[data-testid="account-row-action-admin-detail"]').trigger('click')
    await flushPromises()
    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await flushPromises()
    getBodyElement('[data-testid="account-security-force-password-change"]').click()
    await flushPromises()

    expect(userStore.user?.force_password_change).toBe(true)
  })

  it('preserves full account list when mutating an account while filtered and resetting filters', async () => {
    mockedApiGet.mockImplementation((url: string, config?: { params?: unknown }) => {
      if (url === 'system/accounts') {
        const params = (config?.params ?? {}) as Record<string, string | undefined>
        const status = params.status
        const role = params.role
        const keyword = params.keyword?.toLowerCase()
        const filtered = apiAccounts.filter((item) => {
          if (status && item.status !== status) return false
          if (role && item.role !== role) return false
          if (keyword && !item.username.toLowerCase().includes(keyword) && !item.email.toLowerCase().includes(keyword)) return false
          return true
        })
        return Promise.resolve({ data: { total: filtered.length, items: filtered } })
      }
      const id = url.split('/').pop()
      const account = apiAccounts.find(item => item.id === id)
      return Promise.resolve({ data: account ?? apiAccounts[0] })
    })

    const wrapper = mount(SystemAccountManagement)
    await flushPromises()

    const desktopStatusFilterOptions = wrapper.get('[data-testid="account-management-status-filter-desktop-options"]')
    await desktopStatusFilterOptions.findAll('button').find(button => button.text() === '锁定')!.trigger('click')
    expect(wrapper.find('[data-testid="account-row-ops"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-row-admin"]').exists()).toBe(false)

    mockedApiGet.mockClear()
    await wrapper.get('[data-testid="account-row-action-ops-detail"]').trigger('click')
    await flushPromises()
    getBodyElement('[data-testid="account-detail-tab-security"]').click()
    await flushPromises()
    getBodyElement('[data-testid="account-security-unlock"]').click()
    await flushPromises()

    expect(mockedApiGet).toHaveBeenCalledWith('system/accounts', { params: {} })

    await desktopStatusFilterOptions.findAll('button').find(button => button.text() === '全部状态')!.trigger('click')
    expect(wrapper.find('[data-testid="account-row-admin"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-row-auditor"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-row-ops"]').exists()).toBe(true)
  })
})
