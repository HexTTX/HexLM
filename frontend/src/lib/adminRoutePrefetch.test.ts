import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import api from '@/lib/axios'
import {
  clearAdminRoutePrefetch,
  prefetchAdminRoute,
  takeAdminRoutePrefetch
} from './adminRoutePrefetch'

const routeLoaders = vi.hoisted(() => new Map<string, () => Promise<unknown>>())

vi.mock('@/router', () => ({
  getAdminRouteLoader: (path: string) => routeLoaders.get(path)
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn()
  }
}))

const mockedApiGet = vi.mocked(api.get)

async function flushPrefetch() {
  for (let index = 0; index < 10; index += 1) {
    await Promise.resolve()
  }
}

describe('adminRoutePrefetch', () => {
  beforeEach(() => {
    routeLoaders.clear()
    clearAdminRoutePrefetch()
    vi.clearAllMocks()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('preloads a registered route component only once and fetches its default user list once', async () => {
    const loader = vi.fn().mockResolvedValue({})
    routeLoaders.set('/license/users', loader)
    mockedApiGet.mockResolvedValue({
      data: { items: [{ id: 'user-1' }], total: 1 }
    })

    prefetchAdminRoute('/license/users', 'app-1')
    prefetchAdminRoute('/license/users', 'app-1')
    await flushPrefetch()

    expect(loader).toHaveBeenCalledTimes(1)
    expect(mockedApiGet).toHaveBeenCalledTimes(1)
    expect(mockedApiGet).toHaveBeenCalledWith('/license/users', {
      params: { page: 1, page_size: 20, app_id: 'app-1' }
    })
  })

  it('only preloads component code without an active app or a registered list prefetcher', async () => {
    const cardsLoader = vi.fn().mockResolvedValue({})
    const dashboardLoader = vi.fn().mockResolvedValue({})
    routeLoaders.set('/license/cards', cardsLoader)
    routeLoaders.set('/dashboard/overview', dashboardLoader)

    prefetchAdminRoute('/license/cards', null)
    prefetchAdminRoute('/dashboard/overview', 'app-1')
    await flushPrefetch()

    expect(cardsLoader).toHaveBeenCalledTimes(1)
    expect(dashboardLoader).toHaveBeenCalledTimes(1)
    expect(mockedApiGet).not.toHaveBeenCalled()
  })

  it('takes a matching successful card bundle once and keeps application data isolated', async () => {
    routeLoaders.set('/license/cards', vi.fn().mockResolvedValue({}))
    mockedApiGet.mockImplementation((url: string) => {
      if (url === '/license/cards') {
        return Promise.resolve({ data: { items: [{ id: 'card-1' }], total: 1 } })
      }
      return Promise.resolve({ data: { login_mode: 'card' } })
    })

    prefetchAdminRoute('/license/cards', 'app-1')
    await flushPrefetch()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1')
    expect(takeAdminRoutePrefetch('/license/cards', 'app-2')).toBeNull()
    expect(takeAdminRoutePrefetch('/license/cards', 'app-1')).toEqual({
      list: { items: [{ id: 'card-1' }], total: 1 },
      appConfig: { login_mode: 'card' }
    })
    expect(takeAdminRoutePrefetch('/license/cards', 'app-1')).toBeNull()
  })

  it('expires successful data after ten seconds and removes failed prefetches', async () => {
    vi.useFakeTimers()
    routeLoaders.set('/license/users', vi.fn().mockResolvedValue({}))
    mockedApiGet.mockResolvedValueOnce({ data: { items: [{ id: 'user-1' }], total: 1 } })

    prefetchAdminRoute('/license/users', 'app-1')
    await flushPrefetch()
    vi.advanceTimersByTime(10_001)

    expect(takeAdminRoutePrefetch('/license/users', 'app-1')).toBeNull()

    mockedApiGet.mockRejectedValueOnce(new Error('offline'))
    prefetchAdminRoute('/license/users', 'app-1')
    await flushPrefetch()

    expect(takeAdminRoutePrefetch('/license/users', 'app-1')).toBeNull()
  })
})
