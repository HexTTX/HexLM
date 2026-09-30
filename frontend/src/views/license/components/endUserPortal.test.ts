import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useUserStore } from '@/stores/user'
import { OWNER_END_USER_PORTAL, agentEndUserPortal, useEndUserPortal } from './endUserPortal'

describe('endUserPortal', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('gives the owner every action, all five tabs and his card page', () => {
    expect(OWNER_END_USER_PORTAL).toMatchObject({
      agent: false, apiBase: '/license/users', create: true, resetPassword: true, setAccount: true, unbindOAuth: true, reportLostDog: true, swapDog: true,
      sendMessage: true, hold: true, exportData: true, erase: true, cardsPath: '/license/cards',
    })
    expect(OWNER_END_USER_PORTAL.tabs).toEqual(['profile', 'rights', 'redemptions', 'enforcements', 'devices'])
    expect(Object.isFrozen(OWNER_END_USER_PORTAL)).toBe(true)
  })

  it('keeps an agent read-only except for what the owner granted', () => {
    expect(agentEndUserPortal()).toEqual({
      agent: true, apiBase: '/agent/license/users', create: false, resetPassword: false, setAccount: false, unbindOAuth: false, reportLostDog: false, swapDog: false,
      sendMessage: false, hold: false, exportData: false, erase: false, tabs: ['profile', 'rights', 'redemptions'], cardsPath: '/agent-portal/cards',
    })
    expect(agentEndUserPortal(['UserPwdReset'])).toMatchObject({ resetPassword: true, setAccount: true, unbindOAuth: false, reportLostDog: false, swapDog: false })
    expect(agentEndUserPortal(['OAuthUnbind'])).toMatchObject({ resetPassword: false, setAccount: false, unbindOAuth: true })
    expect(agentEndUserPortal(['DogSwap'])).toMatchObject({ resetPassword: false, reportLostDog: true, swapDog: true })
    expect(agentEndUserPortal(['UserErase', 'ManualHold', 'DataExport'])).toMatchObject({ erase: false, hold: false, exportData: false })
  })

  it('follows the signed-in role and its grants', () => {
    const store = useUserStore()
    const portal = useEndUserPortal()
    expect(portal.value).toBe(OWNER_END_USER_PORTAL)

    store.setLogin('token', { username: 'admin', role: 'admin', granted_cfg: ['UserPwdReset'] })
    expect(portal.value).toBe(OWNER_END_USER_PORTAL)

    store.setLogin('token', { username: 'agent', role: 'agent', granted_cfg: ['UserPwdReset'] })
    expect(portal.value).toMatchObject({ agent: true, resetPassword: true, reportLostDog: false })

    store.updateUser({ granted_cfg: [] })
    expect(portal.value).toMatchObject({ agent: true, resetPassword: false })
    store.updateUser({ granted_cfg: undefined })
    expect(portal.value.resetPassword).toBe(false)
  })
})
