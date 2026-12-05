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

vi.mock('@/layout/MainLayout.vue', () => ({
  default: { name: 'MainLayout' },
}))

vi.mock('@/views/dashboard/DashboardOverview.vue', () => ({
  default: { name: 'DashboardOverview' },
}))

vi.mock('@/views/store/StorePage.vue', () => ({
  default: { name: 'StorePage', render: () => null },
}))

vi.mock('@/views/store/OrderPage.vue', () => ({
  default: { name: 'OrderPage', render: () => null },
}))

vi.mock('@/views/Login.vue', () => ({
  default: { name: 'Login' },
}))

describe('router', () => {
  beforeEach(() => {
    vi.resetModules()
    mockPublicGet.mockReset()
    mockCheckInstalled.mockReset()
    mockRestoreAuthSession.mockReset()
    mockRestoreAuthSession.mockResolvedValue(false)
    mockUserStore.token = ''
    mockUserStore.user = null
    mockCheckInstalled.mockResolvedValue(true)
    window.history.pushState({}, '', '/')
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  // The public shop is gone until the new store is built; its old links land on the 404 page.
  it('sends the old public shop links to the not-found page without asking the server', async () => {
    const { default: router } = await import('./index')

    for (const path of ['/shop/shop-key', '/shop/query?shop_key=shop-key', '/shop/shop-key/orders/ORDER-1']) {
      await router.push(path)
      expect(router.currentRoute.value.path).toBe('/404')
    }
    expect(mockPublicGet).not.toHaveBeenCalled()
    expect(document.title).toBe('HexLM - 管理后台')
  })

  it('opens store and order addresses for buyers without the install or sign-in checks', async () => {
    mockCheckInstalled.mockResolvedValue(false)
    const { default: router } = await import('./index')

    await router.push('/store/stOwner7xKp2mQ9wRt')
    expect(router.currentRoute.value.path).toBe('/store/stOwner7xKp2mQ9wRt')
    await router.push('/order/puAbCdEfGh23456789')
    expect(router.currentRoute.value.path).toBe('/order/puAbCdEfGh23456789')
    expect(router.currentRoute.value.meta.buyer).toBe(true)
    expect(document.title).toBe('网店')
    expect(mockCheckInstalled).not.toHaveBeenCalled()
    expect(mockRestoreAuthSession).not.toHaveBeenCalled()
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

  it('opens the promotions page, the last of the paused commerce pages to come back', async () => {
    mockUserStore.token = 'admin-token'
    mockUserStore.user = { username: 'admin', role: 'admin' }
    const { default: router } = await import('./index')

    await router.push('/market/promotions')
    await router.isReady()
    const route = router.currentRoute.value
    expect(route.path).toBe('/market/promotions')
    expect(route.meta.paused).toBe(false)
    expect(route.meta.title).toBe('优惠活动')
    expect(route.meta.preserveQueryState).toBe(true)
  })

  it('preserves mounted state when switching language query on the guide page', async () => {
    const { default: router } = await import('./index')

    expect(router.resolve('/docs/guide').meta.preserveQueryState).toBe(true)
  })

  it('brings the retired commerce pages back in both portals', async () => {
    const { default: router, getAdminRouteLoader } = await import('./index')

    expect(router.resolve('/market/promotions').meta.paused).toBe(false)
    expect(router.resolve('/agent/list').meta.paused).toBe(false)
    // Wholesale is back: the two old pages lead to its tabs.
    expect(router.resolve('/agent/wholesale').meta.paused).toBe(false)
    expect(router.resolve('/agent/wholesale').meta.title).toBe('批发进卡')
    expect(router.resolve('/agent/supply').matched.slice(-1)[0]?.redirect).toBe('/agent/wholesale')
    expect(router.resolve('/agent/audit').matched.slice(-1)[0]?.redirect).toEqual({ path: '/agent/wholesale', query: { tab: 'fetches' } })
    expect(router.resolve('/agent-portal/cards').meta.paused).toBe(false)
    expect(router.resolve('/agent-portal/wholesale').meta.paused).toBe(false)
    expect(router.resolve('/agent-portal/wholesale-prices').meta.title).toBe('批发价目')
    expect(router.resolve('/agent-portal/products').matched.slice(-1)[0]?.redirect).toBe('/agent-portal/wholesale-prices')
    expect(router.resolve('/agent-portal/supply').matched.slice(-1)[0]?.redirect).toBe('/agent-portal/wholesale')
    // Commissions are back: the owner's settlement page and the agent's ledger and commissions.
    expect(router.resolve('/agent/ledger').meta.paused).toBe(false)
    expect(router.resolve('/agent/ledger').meta.title).toBe('佣金结算')
    expect(router.resolve('/agent-portal/sales').meta.paused).toBe(false)
    expect(router.resolve('/agent-portal/commissions').meta.title).toBe('我的佣金')
    expect(router.resolve('/agent-portal/balance').matched.slice(-1)[0]?.redirect).toBe('/agent-portal/commissions')
    // The price list is back: 商品定价 opens the new page, not the paused card.
    expect(router.resolve('/market/products').meta.paused).toBe(false)
    expect(router.resolve('/market/products').meta.title).toBe('商品定价')
    // The order page is back with console orders.
    expect(router.resolve('/market/orders').meta.paused).toBe(false)
    expect(router.resolve('/market/orders').meta.title).toBe('交易订单')
    // So is the sales ledger.
    expect(router.resolve('/audit/sales').meta.paused).toBe(false)
    expect(getAdminRouteLoader('/audit/sales')).toBeTypeOf('function')
    // Hover prefetch finds a component for every commerce tab.
    expect(getAdminRouteLoader('/market/promotions')).toBeTypeOf('function')
    expect(getAdminRouteLoader('/market/orders')).toBeTypeOf('function')
    expect(getAdminRouteLoader('/market/products')).toBeTypeOf('function')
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

  it('opens the store notice under 营销商城 and moves its old address there', async () => {
    const { default: router, getAdminRouteLoader } = await import('./index')
    expect(router.resolve('/market/notice').meta.title).toBe('商城公告')
    expect(getAdminRouteLoader('/market/notice')).toBeTypeOf('function')
    const old = router.resolve('/apps/announcement?id=app-1')
    expect(old.matched[old.matched.length - 1]?.redirect).toBe('/market/notice')
  })

  it('redirects auditor away from unauthorized admin routes while allowing audit and order views', async () => {
    mockUserStore.token = 'auditor-token'
    mockUserStore.user = { username: 'auditor1', role: 'auditor' }
    const { default: router } = await import('./index')

    await router.push('/system/settings')
    await router.isReady()
    expect(router.currentRoute.value.path).toBe('/dashboard/overview')

    await router.push('/license/users')
    expect(router.currentRoute.value.path).toBe('/dashboard/overview')

    await router.push('/audit/logs')
    expect(router.currentRoute.value.path).toBe('/audit/logs')

    await router.push('/market/orders')
    expect(router.currentRoute.value.path).toBe('/market/orders')
  })

  it('allows readonly_ops to enter read-only system and audit pages', async () => {
    mockUserStore.token = 'readonly-token'
    mockUserStore.user = { username: 'ro1', role: 'readonly_ops' }
    const { default: router } = await import('./index')

    await router.push('/system/settings')
    await router.isReady()
    expect(router.currentRoute.value.path).toBe('/system/settings')

    await router.push('/audit/logs')
    expect(router.currentRoute.value.path).toBe('/audit/logs')
  })

  it('skips login auto-restore after an explicit logout to avoid racing /auth/logout', async () => {
    mockRestoreAuthSession.mockImplementation(async () => {
      mockUserStore.token = 'stale-restored-token'
      mockUserStore.user = { username: 'admin', role: 'admin' }
      return true
    })
    const { markExplicitLogout } = await import('@/lib/session')
    const { default: router } = await import('./index')

    markExplicitLogout()
    await router.push('/login')
    await router.isReady()

    expect(mockRestoreAuthSession).not.toHaveBeenCalled()
    expect(router.currentRoute.value.path).toBe('/login')
    expect(mockUserStore.token).toBe('')
  })
})
