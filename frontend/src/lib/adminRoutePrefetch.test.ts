/******************************************************************************
 *  File: frontend/src/lib/adminRoutePrefetch.test.ts
 *  Description: Frontend module for adminRoutePrefetch test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-23
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { GenericAbortSignal } from 'axios'
import api from '@/lib/axios'
import {
  cancelAdminRoutePrefetch,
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
    expect(mockedApiGet).toHaveBeenCalledWith('/license/users', expect.objectContaining({
      params: { page: 1, page_size: 20, app_id: 'app-1' }
    }))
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

  it('preloads sibling component code once without requesting business data', async () => {
    const usersLoader = vi.fn().mockResolvedValue({})
    const cardsLoader = vi.fn().mockResolvedValue({})
    routeLoaders.set('/preload-sibling-one', usersLoader)
    routeLoaders.set('/preload-sibling-two', cardsLoader)

    const module = await import('./adminRoutePrefetch')
    const preloadRouteComponents = Reflect.get(module, 'preloadAdminRouteComponents') as undefined | ((paths: string[]) => void)

    expect(preloadRouteComponents).toEqual(expect.any(Function))
    if (!preloadRouteComponents) return

    preloadRouteComponents(['/preload-sibling-one', '/preload-sibling-two', '/preload-sibling-one'])
    await flushPrefetch()

    expect(usersLoader).toHaveBeenCalledTimes(1)
    expect(cardsLoader).toHaveBeenCalledTimes(1)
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

    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1', expect.objectContaining({
      signal: expect.anything()
    }))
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

  it('delays hover data prefetch for 100ms', async () => {
    vi.useFakeTimers()
    const loader = vi.fn().mockResolvedValue({})
    routeLoaders.set('/license/users', loader)
    mockedApiGet.mockResolvedValue({ data: { items: [{ id: 'user-1' }], total: 1 } })

    prefetchAdminRoute('/license/users', 'app-1', 'deferred')

    expect(mockedApiGet).not.toHaveBeenCalled()

    vi.advanceTimersByTime(99)
    await flushPrefetch()
    expect(mockedApiGet).not.toHaveBeenCalled()

    vi.advanceTimersByTime(1)
    await flushPrefetch()
    expect(mockedApiGet).toHaveBeenCalledWith('/license/users', expect.objectContaining({
      params: { page: 1, page_size: 20, app_id: 'app-1' }
    }))
  })

  it('escalates deferred prefetches immediately and cancels data that has not started', async () => {
    vi.useFakeTimers()
    routeLoaders.set('/license/users', vi.fn().mockResolvedValue({}))
    routeLoaders.set('/license/cards', vi.fn().mockResolvedValue({}))
    mockedApiGet.mockResolvedValue({ data: { items: [], total: 0 } })

    prefetchAdminRoute('/license/users', 'app-1', 'deferred')
    prefetchAdminRoute('/license/users', 'app-1', 'immediate')
    await flushPrefetch()

    expect(mockedApiGet).toHaveBeenCalledTimes(1)

    prefetchAdminRoute('/license/cards', 'app-1', 'deferred')
    cancelAdminRoutePrefetch('/license/cards', 'app-1')
    vi.runAllTimers()
    await flushPrefetch()

    expect(mockedApiGet).toHaveBeenCalledTimes(1)
  })

  it('does not abort data that has already started when intent is cancelled', async () => {
    const signals: GenericAbortSignal[] = []
    routeLoaders.set('/license/users', vi.fn().mockResolvedValue({}))
    mockedApiGet.mockImplementation((_url, config) => {
      if (config?.signal) signals.push(config.signal)
      return new Promise(() => undefined) as never
    })

    prefetchAdminRoute('/license/users', 'app-1')
    await flushPrefetch()
    cancelAdminRoutePrefetch('/license/users', 'app-1')

    expect(signals).toHaveLength(1)
    const signal = signals[0]
    if (!signal) throw new Error('Prefetch signal not captured')
    expect(signal.aborted).toBe(false)

    clearAdminRoutePrefetch()
    expect(signal.aborted).toBe(true)
  })

  it('aborts expired in-flight data before starting a replacement prefetch', async () => {
    vi.useFakeTimers()
    const signals: GenericAbortSignal[] = []
    routeLoaders.set('/license/users', vi.fn().mockResolvedValue({}))
    mockedApiGet.mockImplementation((_url, config) => {
      if (config?.signal) signals.push(config.signal)
      return new Promise(() => undefined) as never
    })

    prefetchAdminRoute('/license/users', 'app-1')
    await flushPrefetch()
    const staleSignal = signals[0]
    if (!staleSignal) throw new Error('Stale prefetch signal not captured')
    vi.advanceTimersByTime(10_001)

    expect(takeAdminRoutePrefetch('/license/users', 'app-1')).toBeNull()
    expect(staleSignal.aborted).toBe(true)

    prefetchAdminRoute('/license/users', 'app-1')

    expect(signals).toHaveLength(2)
    const replacementSignal = signals[1]
    if (!replacementSignal) throw new Error('Replacement prefetch signal not captured')

    clearAdminRoutePrefetch()
    expect(replacementSignal.aborted).toBe(true)
  })

  it('keeps an in-flight prefetch available for one-time consumption after an early read', async () => {
    let resolveUserRequest: ((value: unknown) => void) | undefined
    routeLoaders.set('/license/users', vi.fn().mockResolvedValue({}))
    mockedApiGet.mockImplementation(() => new Promise(resolve => {
      resolveUserRequest = resolve
    }) as never)

    prefetchAdminRoute('/license/users', 'app-1')
    await flushPrefetch()

    expect(takeAdminRoutePrefetch('/license/users', 'app-1')).toBeNull()

    resolveUserRequest?.({ data: { items: [{ id: 'user-1' }], total: 1 } })
    await flushPrefetch()

    expect(takeAdminRoutePrefetch('/license/users', 'app-1')).toEqual({
      list: { items: [{ id: 'user-1' }], total: 1 }
    })
  })

  it('aborts in-flight prefetches on cleanup and prevents late responses from being cached', async () => {
    let resolveUserRequest: ((value: unknown) => void) | undefined
    let userSignal: GenericAbortSignal | undefined
    routeLoaders.set('/license/users', vi.fn().mockResolvedValue({}))
    mockedApiGet.mockImplementation((_url, config) => {
      userSignal = config?.signal
      return new Promise(resolve => {
        resolveUserRequest = resolve
      }) as never
    })

    prefetchAdminRoute('/license/users', 'app-1')
    await flushPrefetch()

    expect(userSignal?.aborted).toBe(false)
    clearAdminRoutePrefetch()
    expect(userSignal?.aborted).toBe(true)

    resolveUserRequest?.({ data: { items: [{ id: 'late-user' }], total: 1 } })
    await flushPrefetch()

    expect(takeAdminRoutePrefetch('/license/users', 'app-1')).toBeNull()
  })

  it('aborts both in-flight card prefetch requests on cleanup', async () => {
    const signals: GenericAbortSignal[] = []
    routeLoaders.set('/license/cards', vi.fn().mockResolvedValue({}))
    mockedApiGet.mockImplementation((_url, config) => {
      if (config?.signal) signals.push(config.signal)
      return new Promise(() => undefined) as never
    })

    prefetchAdminRoute('/license/cards', 'app-1')
    await flushPrefetch()

    expect(signals).toHaveLength(2)
    expect(signals.every(signal => !signal.aborted)).toBe(true)

    clearAdminRoutePrefetch()

    expect(signals.every(signal => signal.aborted)).toBe(true)
  })
})
