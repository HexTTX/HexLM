/******************************************************************************
 *  File: frontend/src/stores/app.test.ts
 *  Description: Frontend module for application, with helpers and types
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

import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAppStore, type App } from './app'
import { useUserStore } from './user'
import api, { publicApi } from '@/lib/axios'

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn()
  },
  publicApi: {
    get: vi.fn()
  }
}))

const activeApp: App = { app_id: 'app-active', name: 'Active App', status: 'active' }
const inactiveApp: App = { app_id: 'app-inactive', name: 'Inactive App', status: 'inactive' }
const maintenanceApp: App = { app_id: 'app-maintenance', name: 'Maintenance App', status: 'maintenance' }

const mockedApiGet = vi.mocked(api.get)
const mockedPublicApiGet = vi.mocked(publicApi.get)

describe('useAppStore', () => {
  beforeEach(() => {
    localStorage.clear()
    setActivePinia(createPinia())
    vi.clearAllMocks()
    vi.restoreAllMocks()
  })

  it('fetches admin apps, selects active fallback and caches by token', async () => {
    const userStore = useUserStore()
    userStore.setLogin('admin-token', { username: 'admin', role: 'admin' })
    mockedApiGet.mockResolvedValue({ data: [inactiveApp, activeApp] })
    const store = useAppStore()

    await store.fetchApps()
    await store.fetchApps()

    expect(mockedApiGet).toHaveBeenCalledTimes(1)
    expect(mockedApiGet).toHaveBeenCalledWith('/apps')
    expect(store.apps).toEqual([inactiveApp, activeApp])
    expect(store.currentAppId).toBe(activeApp.app_id)
    expect(store.currentApp).toEqual(activeApp)
    expect(store.loading).toBe(false)
  })

  it('fetches agent apps from agent endpoint', async () => {
    const userStore = useUserStore()
    userStore.setLogin('agent-token', { username: 'agent', role: 'agent' })
    mockedApiGet.mockResolvedValue({ data: [activeApp] })
    const store = useAppStore()

    await store.fetchApps()

    expect(mockedApiGet).toHaveBeenCalledWith('/agent/apps')
    expect(store.currentAppId).toBe(activeApp.app_id)
  })

  it('refreshes apps and falls back when current app disappears', async () => {
    const userStore = useUserStore()
    userStore.setLogin('admin-token', { username: 'admin', role: 'admin' })
    mockedApiGet.mockResolvedValueOnce({ data: [activeApp, maintenanceApp] })
    const store = useAppStore()
    await store.fetchApps()
    store.setCurrentApp(maintenanceApp.app_id)

    mockedApiGet.mockResolvedValueOnce({ data: [inactiveApp] })
    await store.refreshApps()

    expect(mockedApiGet).toHaveBeenCalledTimes(2)
    expect(store.apps).toEqual([inactiveApp])
    expect(store.currentAppId).toBe(inactiveApp.app_id)
    expect(store.currentApp).toEqual(inactiveApp)
  })

  it('removes current app and switches to active fallback', async () => {
    mockedApiGet.mockResolvedValue({ data: [inactiveApp, activeApp, maintenanceApp] })
    const store = useAppStore()
    await store.fetchApps()
    store.setCurrentApp(inactiveApp.app_id)

    store.removeApp(inactiveApp.app_id)

    expect(store.apps).toEqual([activeApp, maintenanceApp])
    expect(store.currentAppId).toBe(activeApp.app_id)
  })

  it('resets list and install state', async () => {
    mockedApiGet.mockResolvedValue({ data: [activeApp] })
    const store = useAppStore()
    await store.fetchApps()
    store.setInstalled(true)

    store.reset()

    expect(store.apps).toEqual([])
    expect(store.currentAppId).toBeNull()
    expect(store.currentApp).toBeNull()
    expect(store.loading).toBe(false)
    expect(store.installed).toBeNull()
  })

  it('discards an app response from a session reset before another user logs in', async () => {
    const userStore = useUserStore()
    userStore.setLogin('account-a-token', { username: 'account-a', role: 'admin' })
    let resolveAccountA!: (value: { data: App[] }) => void
    mockedApiGet.mockReturnValueOnce(new Promise(resolve => {
      resolveAccountA = resolve
    }))
    mockedApiGet.mockResolvedValueOnce({ data: [activeApp] })
    const store = useAppStore()

    const accountARequest = store.fetchApps()
    store.reset()
    userStore.logout()
    userStore.setLogin('account-b-token', { username: 'account-b', role: 'admin' })
    await store.fetchApps()

    resolveAccountA({ data: [maintenanceApp] })
    await accountARequest

    expect(store.apps).toEqual([activeApp])
    expect(store.currentAppId).toBe(activeApp.app_id)
    expect(store.loading).toBe(false)
  })

  it('checks install status once and reuses cached value', async () => {
    mockedPublicApiGet.mockResolvedValue({ data: { installed: false } })
    const store = useAppStore()

    await expect(store.checkInstalled()).resolves.toBe(false)
    await expect(store.checkInstalled()).resolves.toBe(false)

    expect(mockedPublicApiGet).toHaveBeenCalledTimes(1)
    expect(mockedPublicApiGet).toHaveBeenCalledWith('/api/install/status', { timeout: 5000 })
    expect(store.installed).toBe(false)
  })

  it('shares a pending install status check with concurrent callers', async () => {
    let resolveInstallStatus!: (value: { data: { installed: boolean } }) => void
    mockedPublicApiGet.mockReturnValueOnce(new Promise(resolve => {
      resolveInstallStatus = resolve
    }))
    const store = useAppStore()
    let secondResult: boolean | undefined

    const firstCheck = store.checkInstalled()
    const secondCheck = store.checkInstalled().then(result => {
      secondResult = result
      return result
    })

    await new Promise(resolve => setTimeout(resolve, 120))
    expect(secondResult).toBeUndefined()

    resolveInstallStatus({ data: { installed: false } })
    await expect(firstCheck).resolves.toBe(false)
    await expect(secondCheck).resolves.toBe(false)
    expect(mockedPublicApiGet).toHaveBeenCalledTimes(1)
  })

  it('defaults install status to true when check fails and can reset cache', async () => {
    mockedPublicApiGet.mockRejectedValue(new Error('network error'))
    const store = useAppStore()

    await expect(store.checkInstalled()).resolves.toBe(true)
    expect(store.installed).toBe(true)

    store.resetInstallStatus()
    expect(store.installed).toBeNull()
  })

  it('keeps loaded apps and clears loading when access token refreshes mid-request', async () => {
    const userStore = useUserStore()
    userStore.setLogin('token-before-refresh', { id: 'admin-1', username: 'admin', role: 'admin' })
    let resolveApps!: (value: { data: App[] }) => void
    mockedApiGet.mockReturnValueOnce(new Promise(resolve => {
      resolveApps = resolve
    }))
    const store = useAppStore()

    const pending = store.fetchApps()
    expect(store.loading).toBe(true)

    userStore.updateAccessToken('token-after-refresh', 7200)
    resolveApps({ data: [activeApp] })
    await pending

    expect(store.apps).toEqual([activeApp])
    expect(store.currentAppId).toBe(activeApp.app_id)
    expect(store.loading).toBe(false)

    // Subsequent fetch reuses the stable identity cache rather than refetching
    await store.fetchApps()
    expect(mockedApiGet).toHaveBeenCalledTimes(1)
  })

  it('resets loading to false even if the user logs out while apps are loading without calling reset', async () => {
    const userStore = useUserStore()
    userStore.setLogin('token-1', { id: 'admin-1', username: 'admin', role: 'admin' })
    let resolveApps!: (value: { data: App[] }) => void
    mockedApiGet.mockReturnValueOnce(new Promise(resolve => {
      resolveApps = resolve
    }))
    const store = useAppStore()

    const pending = store.fetchApps()
    userStore.logout()
    resolveApps({ data: [activeApp] })
    await pending

    expect(store.apps).toEqual([])
    expect(store.loading).toBe(false)
  })
})
