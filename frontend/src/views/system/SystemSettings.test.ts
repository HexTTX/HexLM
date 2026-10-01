/******************************************************************************
 *  File: frontend/src/views/system/SystemSettings.test.ts
 *  Description: Frontend module for SystemSettings test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-04
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setListViewport } from '@/test/listViewport'
import SystemSettings from './SystemSettings.vue'
import api from '@/lib/axios'

const mockedRouterReplace = vi.hoisted(() => vi.fn())

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: {} }),
  useRouter: () => ({ replace: mockedRouterReplace }),
}))

const toast = {
  success: vi.fn(),
  warning: vi.fn(),
  error: vi.fn()
}

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn()
  }
}))

vi.mock('@/composables/useToast', () => ({
  useToast: () => toast
}))

vi.mock('@/components/ui/select', () => ({
  Select: { props: ['modelValue'], emits: ['update:modelValue'], template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>' },
  SelectContent: { inheritAttrs: false, template: '<slot />' },
  SelectItem: { props: ['value'], template: '<option :value="value"><slot /></option>' },
  SelectTrigger: { template: '<div><slot /></div>' },
  SelectValue: { template: '<span><slot /></span>' }
}))

vi.mock('@/components/ui/switch', () => ({
  Switch: { props: ['modelValue'], emits: ['update:modelValue'], template: '<button type="button" @click="$emit(\'update:modelValue\', !modelValue)"><slot /></button>' }
}))

vi.mock('@/components/ui/dropdown-menu', () => ({
  DropdownMenu: { template: '<div><slot /></div>' },
  DropdownMenuContent: { template: '<div><slot /></div>' },
  DropdownMenuItem: {
    props: ['disabled'],
    emits: ['select'],
    template: '<button type="button" :disabled="disabled" @click="$emit(\'select\', $event)"><slot /></button>'
  },
  DropdownMenuTrigger: { template: '<div><slot /></div>' },
  TooltipDropdownMenuTriggerButton: { template: '<button type="button"><slot /></button>' }
}))

vi.mock('@/components/ui/dialog', () => ({
  Dialog: {
    props: ['open'],
    emits: ['update:open'],
    template: '<div v-if="open" data-testid="dialog-root"><slot /></div>'
  },
  DialogClose: { template: '<button type="button"><slot /></button>' },
  DialogContent: { template: '<div><slot /></div>' },
  DialogDescription: { template: '<p><slot /></p>' },
  DialogFooter: { template: '<div><slot /></div>' },
  DialogHeader: { template: '<div><slot /></div>' },
  DialogTitle: { template: '<h2><slot /></h2>' }
}))

vi.mock('@/components/ui/tooltip', () => ({
  Tooltip: { template: '<div data-testid="tooltip-root"><slot /></div>' },
  TooltipContent: { template: '<div data-testid="tooltip-content"><slot /></div>' },
  TooltipProvider: { template: '<div><slot /></div>' },
  TooltipTrigger: { template: '<div><slot /></div>' }
}))

const mockedApiGet = vi.mocked(api.get)
const mockedApiPut = vi.mocked(api.put)
const mockedApiPost = vi.mocked(api.post)
const mockedApiDelete = vi.mocked(api.delete)
const resizeObserverCallbacks: ResizeObserverCallback[] = []

const flushTabMeasurements = async () => {
  resizeObserverCallbacks.splice(0).forEach(callback => callback([], {} as ResizeObserver))
  await flushPromises()
}

const securityPayload = {
  jwt: {
    version: 7,
    secret_preview: 'jwt-secret-preview',
    access_token_expire: 3600,
    refresh_token_expire: 604800
  },
  captcha: {
    enabled: true,
    complexity: 'high',
    lock_enabled: true,
    userip_window_seconds: 300,
    userip_max_fails: 5,
    userip_lock_seconds: 900,
    ip_window_seconds: 300,
    ip_max_fails: 20,
    ip_lock_seconds: 900
  }
}

const accountsPayload = {
  total: 1,
  items: [
    {
      id: 'admin-1',
      username: '系统管理员',
      role: 'super_admin',
      status: 'enabled',
      active_sessions: 1,
      created_at: '2026-07-06T08:00:00Z',
      last_login_at: '2026-07-06T09:00:00Z',
      last_changed_at: '2026-07-06T10:00:00Z'
    }
  ]
}

describe('SystemSettings', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  beforeEach(() => {
    vi.clearAllMocks()
    mockedRouterReplace.mockClear()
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
    document.body.innerHTML = '<div id="page-header-actions"></div>'
    mockedApiGet.mockImplementation((url: string) => {
      if (url === 'system/accounts') return Promise.resolve({ data: structuredClone(accountsPayload) })
      if (url === 'system/webhooks') return Promise.resolve({ data: { total: 0, items: [] } })
      if (url === 'system/webhook-deliveries') return Promise.resolve({ data: { total: 0, items: [] } })
      if (url === 'system/security') return Promise.resolve({ data: structuredClone(securityPayload) })
      if (url === 'system/oauth-apps') return Promise.resolve({ data: { items: [] } })
      return Promise.resolve({ data: {} })
    })
    mockedApiPost.mockResolvedValue({ data: { channel_id: 'new-channel', name: 'New', provider: 'telegram', enabled: true, config: '{}' } })
    mockedApiPut.mockResolvedValue({ data: {} })
    mockedApiDelete.mockResolvedValue({ data: {} })
  })

  it('renders tab navigation with the six settings tabs', async () => {
    const wrapper = mount(SystemSettings)
    await flushPromises()
    await flushTabMeasurements()

    expect(wrapper.find('[data-testid="system-settings-page"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="system-settings-page"]').classes()).toEqual(expect.arrayContaining(['p-3', 'md:p-4']))
    expect(wrapper.get('[data-testid="system-settings-page"]').classes()).toEqual(expect.arrayContaining(['min-w-0', 'overflow-x-hidden', 'md:overflow-x-visible']))
    expect(wrapper.get('[data-testid="system-settings-page"] > div').classes()).toContain('min-w-0')
    expect(wrapper.find('[data-testid="system-settings-nav"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="system-settings-nav"]').classes()).toEqual(expect.arrayContaining(['md:block', 'xl:self-stretch']))
    expect(wrapper.get('[data-testid="system-settings-nav-card"]').classes()).toContain('xl:h-full')
    expect(wrapper.get('[data-testid="system-settings-nav-list"]').classes()).toEqual(expect.arrayContaining(['grid', 'grid-cols-6', 'xl:flex']))

    const tabs = wrapper.findAll('[data-testid^="system-settings-tab-"]')
    expect(tabs).toHaveLength(6)
    const navList = wrapper.get('[data-testid="system-settings-nav-list"]')
    expect(navList.findAll('[role="tab"]')).toHaveLength(6)
    expect(navList.find('.hexlm-tabs-indicator').exists()).toBe(true)
    // The console itself, then outside credentials in the order users meet them, then outbound events.
    expect(tabs.map(tab => tab.text().trim())).toEqual(['账户管理', '安全配置', '登录应用', '收款配置', '发信通道', '网络钩子'])
  })

  it('uses vertical tab semantics for the wide desktop settings sidebar', async () => {
    setListViewport(true, 1280, 1440)
    const wrapper = mount(SystemSettings)
    await flushPromises()
    await flushTabMeasurements()

    expect(wrapper.get('[data-testid="system-settings-nav-list"]').attributes('aria-orientation')).toBe('vertical')
  })

  it('keeps a stacked shell with horizontal tabs for the compact desktop settings navigation', async () => {
    setListViewport(true, 640, 990)
    const wrapper = mount(SystemSettings)
    await flushPromises()
    await flushTabMeasurements()

    expect(wrapper.get('[data-testid="system-settings-nav-list"]').attributes('aria-orientation')).toBe('horizontal')
  })

  it('defaults to account management tab and renders account workspace', async () => {
    const wrapper = mount(SystemSettings)
    await flushPromises()
    await flushTabMeasurements()

    expect(wrapper.get('[data-testid="system-settings-tab-account"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-testid="system-settings-tab-webhooks"]').attributes('aria-selected')).toBe('false')
    expect(wrapper.get('[data-testid="system-settings-tab-security"]').attributes('aria-selected')).toBe('false')
    expect(wrapper.get('[data-testid="account-management-page"]').text()).toContain('账户管理')
    expect(wrapper.find('[data-testid="webhook-channel-panel"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="system-security-settings"]').exists()).toBe(false)
  })

  it('switches to account management tab and renders account workspace', async () => {
    const wrapper = mount(SystemSettings)
    await flushPromises()
    await flushTabMeasurements()

    await wrapper.get('[data-testid="system-settings-tab-account"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="system-settings-tab-account"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-testid="system-settings-tab-webhooks"]').attributes('aria-selected')).toBe('false')
    expect(wrapper.find('[data-testid="webhook-channel-panel"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="system-security-settings"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="account-management-page"]').text()).toContain('账户管理')
    expect(wrapper.get('[data-testid="account-management-table"]').text()).toContain('系统管理员')
  })

  it('switches to security tab and renders security content', async () => {
    const wrapper = mount(SystemSettings)
    await flushPromises()
    await flushTabMeasurements()
    mockedApiGet.mockClear()

    await wrapper.get('[data-testid="system-settings-tab-security"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="system-settings-tab-webhooks"]').attributes('aria-selected')).toBe('false')
    expect(wrapper.get('[data-testid="system-settings-tab-security"]').attributes('aria-selected')).toBe('true')
    expect(mockedRouterReplace).toHaveBeenLastCalledWith({ query: { tab: 'security' } })
    expect(wrapper.find('[data-testid="webhook-channel-panel"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="system-security-settings"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('jwt-secret-preview')
  })
  it('shows the sign-in apps on the 登录应用 tab', async () => {
    const wrapper = mount(SystemSettings)
    await flushPromises()
    await flushTabMeasurements()

    await wrapper.get('[data-testid="system-settings-tab-oauth"]').trigger('click')
    await flushPromises()
    await flushPromises()

    expect(mockedRouterReplace).toHaveBeenLastCalledWith({ query: { tab: 'oauth', view: undefined, id: undefined } })
    // The tab loads its component on demand.
    await vi.waitFor(() => expect(mockedApiGet).toHaveBeenCalledWith('system/oauth-apps'))
    await flushPromises()
    expect(wrapper.find('[data-testid="system-oauth-apps-page"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="account-management-page"]').exists()).toBe(false)
  })

  it('shows the merchant configs and line picks on the 收款配置 tab', async () => {
    const wrapper = mount(SystemSettings)
    await flushPromises()
    await flushTabMeasurements()

    await wrapper.get('[data-testid="system-settings-tab-payments"]').trigger('click')
    await flushPromises()

    expect(mockedRouterReplace).toHaveBeenLastCalledWith({ query: { tab: 'payments', view: undefined, id: undefined } })
    await vi.waitFor(() => expect(mockedApiGet).toHaveBeenCalledWith('system/merchant-configs'))
    expect(mockedApiGet).toHaveBeenCalledWith('system/pay-refs')
    await flushPromises()
    expect(wrapper.find('[data-testid="system-merchant-configs-page"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('还没有收款配置')
  })
})
