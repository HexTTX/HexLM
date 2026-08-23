/******************************************************************************
 *  File: frontend/src/composables/useModuleGate.test.ts
 *  Description: Frontend module for useModuleGate test, with helpers and types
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
import { useModuleGate } from './useModuleGate'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import api from '@/lib/axios'

const routerPush = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: routerPush
  })
}))

vi.mock('@/lib/axios', () => ({
  default: {
    get: vi.fn()
  }
}))

const mockedApiGet = vi.mocked(api.get)

describe('useModuleGate', () => {
  beforeEach(() => {
    localStorage.clear()
    setActivePinia(createPinia())
    vi.clearAllMocks()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
  })

  it('skips module check for agent when configured', async () => {
    const userStore = useUserStore()
    const appStore = useAppStore()
    userStore.setLogin('agent-token', { username: 'agent', role: 'agent' })
    appStore.setCurrentApp('app-1')
    const gate = useModuleGate({
      skipForAgent: true,
      disabledWhen: appConfig => appConfig.agent_enabled === false
    })

    await gate.checkModuleStatus()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(gate.moduleDisabled.value).toBe(false)
    expect(gate.moduleLoading.value).toBe(false)
  })

  it('does not request module config when current app is missing', async () => {
    const gate = useModuleGate({
      disabledWhen: appConfig => appConfig.cloud_enabled === false
    })

    await gate.checkModuleStatus()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(gate.moduleDisabled.value).toBe(false)
    expect(gate.moduleLoading.value).toBe(false)
  })

  it('loads app config and applies disabled predicate', async () => {
    const appStore = useAppStore()
    appStore.setCurrentApp('app-1')
    mockedApiGet.mockResolvedValue({ data: { cloud_enabled: false } })
    const gate = useModuleGate({
      disabledWhen: appConfig => appConfig.cloud_enabled === false
    })

    await gate.checkModuleStatus()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1')
    expect(gate.moduleDisabled.value).toBe(true)
    expect(gate.moduleLoading.value).toBe(false)
  })

  it('consumes an initial app config once before fetching on a later application check', async () => {
    const appStore = useAppStore()
    appStore.setCurrentApp('app-1')
    const gate = useModuleGate({
      initialAppConfig: { login_mode: 'card' },
      disabledWhen: appConfig => !String(appConfig.login_mode || '').includes('card')
    })

    await gate.checkModuleStatus()

    expect(mockedApiGet).not.toHaveBeenCalled()
    expect(gate.moduleDisabled.value).toBe(false)

    appStore.setCurrentApp('app-2')
    mockedApiGet.mockResolvedValue({ data: { login_mode: 'account' } })
    await gate.checkModuleStatus()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-2')
    expect(gate.moduleDisabled.value).toBe(true)
  })

  it('keeps module enabled and clears loading when request fails', async () => {
    const appStore = useAppStore()
    appStore.setCurrentApp('app-1')
    mockedApiGet.mockRejectedValue(new Error('network error'))
    const gate = useModuleGate({
      disabledWhen: appConfig => appConfig.market_enabled === false
    })

    await gate.checkModuleStatus()

    expect(mockedApiGet).toHaveBeenCalledWith('/apps/app-1')
    expect(gate.moduleDisabled.value).toBe(false)
    expect(gate.moduleLoading.value).toBe(false)
    expect(console.error).toHaveBeenCalled()
  })

  it('navigates to app config with default tab', () => {
    const appStore = useAppStore()
    appStore.setCurrentApp('app-1')
    const gate = useModuleGate({
      disabledWhen: appConfig => appConfig.promotion_enabled === false
    })

    gate.goToAppConfig()

    expect(routerPush).toHaveBeenCalledWith({
      path: '/apps/info',
      query: { id: 'app-1', tab: 'trial' }
    })
  })

  it('navigates to app config with custom tab', () => {
    const appStore = useAppStore()
    appStore.setCurrentApp('app-1')
    const gate = useModuleGate({
      configTab: 'cloud',
      disabledWhen: appConfig => appConfig.cloud_enabled === false
    })

    gate.goToAppConfig()

    expect(routerPush).toHaveBeenCalledWith({
      path: '/apps/info',
      query: { id: 'app-1', tab: 'cloud' }
    })
  })
})
