import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const mockPublicGet = vi.fn()
const mockCheckInstalled = vi.fn()
const mockUserStore = vi.hoisted(() => ({
  token: '',
  user: null as null | { username: string; role: string; force_password_change?: boolean },
}))

vi.mock('@/lib/axios', () => ({
  publicApi: {
    get: mockPublicGet,
  },
}))

vi.mock('@/stores/user', () => ({
  useUserStore: () => mockUserStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    checkInstalled: mockCheckInstalled,
  }),
}))

describe('router public shop routes', () => {
  beforeEach(() => {
    vi.resetModules()
    mockPublicGet.mockReset()
    mockCheckInstalled.mockReset()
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

  it('allows the development-only install preview when the system is installed', async () => {
    const { default: router } = await import('./index')

    await router.push('/install?preview=1')
    await router.isReady()

    expect(router.currentRoute.value.fullPath).toBe('/install?preview=1')
  })
})
