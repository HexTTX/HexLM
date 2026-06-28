import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const mockPublicGet = vi.fn()
const mockCheckInstalled = vi.fn()

vi.mock('@/lib/axios', () => ({
  publicApi: {
    get: mockPublicGet,
  },
}))

vi.mock('@/stores/user', () => ({
  useUserStore: () => ({
    token: '',
    user: null,
  }),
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
})
