/******************************************************************************
 *  File: frontend/src/router/index.test.ts
 *  Description: Frontend module for index test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-29
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const mockPublicGet = vi.fn()
const mockCheckInstalled = vi.fn()
const mockRestoreAuthSession = vi.fn()
const mockUserStore = vi.hoisted(() => ({
  token: '',
  user: null as null | { username: string; role: string; force_password_change?: boolean },
}))

vi.mock('@/lib/axios', () => ({
  publicApi: {
    get: mockPublicGet,
  },
  restoreAuthSession: mockRestoreAuthSession,
}))

vi.mock('@/stores/user', () => ({
  useUserStore: () => mockUserStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    checkInstalled: mockCheckInstalled,
  }),
}))

vi.mock('@/views/agent/AgentSupply.vue', () => ({
  default: { name: 'AgentSupply' },
}))

vi.mock('@/layout/MainLayout.vue', () => ({
  default: { name: 'MainLayout' },
}))

vi.mock('@/views/dashboard/DashboardOverview.vue', () => ({
  default: { name: 'DashboardOverview' },
}))

vi.mock('@/views/Login.vue', () => ({
  default: { name: 'Login' },
}))

vi.mock('@/views/market/OrderList.vue', () => ({
  default: { name: 'OrderList' },
}))

vi.mock('@/views/Shop.vue', () => ({
  default: { name: 'Shop' },
}))

describe('router public shop routes', () => {
  beforeEach(() => {
    vi.resetModules()
    mockPublicGet.mockReset()
    mockCheckInstalled.mockReset()
    mockRestoreAuthSession.mockReset()
    mockRestoreAuthSession.mockResolvedValue(false)
    mockUserStore.token = ''
    mockUserStore.user = null
    mockPublicGet.mockResolvedValue({ data: { exists: true, active: true, market_enabled: true } })
    mockCheckInstalled.mockResolvedValue(true)
    window.history.pushState({}, '', '/')
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('prechecks shop key with public API relative path', async () => {
    const { default: router } = await import('./index')

    await router.push('/shop/shop-key')
    await router.isReady()

    expect(mockPublicGet).toHaveBeenCalledWith('/api/shop/precheck', {
      params: { shop_key: 'shop-key' },
    })
  })

  it('prechecks the shop context before entering the order query page', async () => {
    const { default: router } = await import('./index')

    await router.push('/shop/query?shop_key=shop-key')
    await router.isReady()

    expect(router.currentRoute.value.path).toBe('/shop/query')
    expect(mockPublicGet).toHaveBeenCalledWith('/api/shop/precheck', {
      params: { shop_key: 'shop-key' },
    })
  })

  it('allows an order result route without prechecking the current shop', async () => {
    mockPublicGet.mockRejectedValue(new Error('shop precheck unavailable'))
    const { default: router } = await import('./index')

    await router.push('/shop/shop-key/orders/ORDER-1')
    await router.isReady()

    expect(router.currentRoute.value.path).toBe('/shop/shop-key/orders/ORDER-1')
    expect(mockPublicGet).not.toHaveBeenCalled()
  })

  it('redirects the root path to login without rendering a welcome page', async () => {
    mockRestoreAuthSession.mockResolvedValue(false)
    const { default: router } = await import('./index')

    await router.push('/')
    await router.isReady()

    expect(router.currentRoute.value.path).toBe('/login')
  })

  it('keeps admin users that must change password on the login route', async () => {
    mockUserStore.token = 'admin-token'
    mockUserStore.user = { username: 'admin', role: 'admin', force_password_change: true }
    const { default: router } = await import('./index')

    await router.push('/dashboard/overview')
    await router.isReady()

    expect(router.currentRoute.value.path).toBe('/login')

    await router.push('/login')
    await router.isReady()

    expect(router.currentRoute.value.path).toBe('/login')
  })

  it('restores a refresh-cookie session before entering a protected route', async () => {
    mockRestoreAuthSession.mockImplementation(async () => {
      mockUserStore.token = 'restored-token'
      mockUserStore.user = { username: 'admin', role: 'admin' }
      return true
    })
    const { default: router } = await import('./index')

    await router.push('/dashboard/overview')
    await router.isReady()

    expect(mockRestoreAuthSession).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.path).toBe('/dashboard/overview')
  })

  it('restores a refresh-cookie session from the login route', async () => {
    mockRestoreAuthSession.mockImplementation(async () => {
      mockUserStore.token = 'restored-token'
      mockUserStore.user = { username: 'admin', role: 'admin' }
      return true
    })
    const { default: router } = await import('./index')

    await router.push('/login')
    await router.isReady()

    expect(mockRestoreAuthSession).toHaveBeenCalledTimes(1)
    await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/dashboard/overview'))
  })

  it('keeps the login route navigable while refresh-session recovery is pending', async () => {
    let finishRestore!: (restored: boolean) => void
    mockRestoreAuthSession.mockImplementation(() => new Promise((resolve) => {
      finishRestore = resolve
    }))
    const { default: router } = await import('./index')

    await router.push('/login')
    await router.isReady()

    expect(mockRestoreAuthSession).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.path).toBe('/login')
    finishRestore(false)
    await vi.waitFor(() => expect(mockRestoreAuthSession).toHaveBeenCalledTimes(1))
  })

  it('allows the development-only install preview when the system is installed', async () => {
    const { default: router } = await import('./index')

    await router.push('/install?preview=1')
    await router.isReady()

    expect(router.currentRoute.value.fullPath).toBe('/install?preview=1')
  })

  it('keeps enterprise admins on their own portal and everyone else off it', async () => {
    vi.doMock('@/layout/OrgLayout.vue', () => ({ default: { name: 'OrgLayout' } }))
    vi.doMock('@/views/license/OrgEnterprise.vue', () => ({ default: { name: 'OrgEnterprise' } }))
    mockUserStore.token = 'org-token'
    mockUserStore.user = { username: 'lab_admin', role: 'org_admin' }
    const { default: router } = await import('./index')

    await router.push('/dashboard/overview')
    await router.isReady()
    expect(router.currentRoute.value.path).toBe('/org-portal/enterprise')
    await router.push('/agent-portal/users')
    expect(router.currentRoute.value.path).toBe('/org-portal/enterprise')
    await router.push('/login')
    expect(router.currentRoute.value.path).toBe('/org-portal/enterprise')
    await router.push('/org-portal/profile')
    expect(router.currentRoute.value.path).toBe('/org-portal/profile')
    expect(document.title).toBe('HexLM - 企业后台')

    mockUserStore.user = { username: 'admin', role: 'admin' }
    await router.push('/org-portal/enterprise')
    expect(router.currentRoute.value.path).toBe('/dashboard/overview')
    mockUserStore.user = { username: 'seller', role: 'agent' }
    await router.push('/org-portal/enterprise')
    expect(router.currentRoute.value.path).toBe('/agent-portal/dashboard')
  })

  it('maps the agent supply route to the supply-order page', async () => {
    const { default: router } = await import('./index')
    const route = router.resolve('/agent-portal/supply')
    const componentLoader = route.matched[route.matched.length - 1]?.components?.default

    expect(componentLoader).toBeTypeOf('function')
    const component = await (componentLoader as () => Promise<{ default: { name: string } }>)()

    expect(component.default.name).toBe('AgentSupply')
  })

  // Credentials from outside services live only in 系统设置; the old pages must not survive as copies.
  it('redirects the old payment and sender pages to their 系统设置 tabs', async () => {
    const { default: router } = await import('./index')
    const redirects: [string, string][] = [
      ['/market/payment', '/system/settings?tab=payments'],
      ['/market/payment/add', '/system/settings?tab=payments&view=add'],
      ['/market/payment/edit/pay-1', '/system/settings?tab=payments&view=edit&id=pay-1'],
      ['/system/notify', '/system/settings?tab=sender'],
    ]
    for (const [from, to] of redirects) {
      // resolve() does not follow redirects, so apply the matched record's redirect by hand.
      const resolved = router.resolve(from)
      const redirect = resolved.matched[resolved.matched.length - 1]?.redirect
      const target = typeof redirect === 'function' ? redirect(resolved as never, resolved as never) : redirect
      expect(router.resolve(target as string).fullPath, from).toBe(to)
    }
    // Adding and editing happen inside the 收款配置 tab, not on pages of their own.
    expect(router.resolve('/system/settings?tab=payments&view=edit&id=pay-1').path).toBe('/system/settings')
  })
})
