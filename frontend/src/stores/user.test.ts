/******************************************************************************
 *  File: frontend/src/stores/user.test.ts
 *  Description: Frontend module for user, with helpers and types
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
import { useUserStore } from './user'

const userInfo = {
  id: 'user-1',
  username: 'admin',
  role: 'admin',
  email: 'admin@example.com'
}

describe('useUserStore', () => {
  beforeEach(() => {
    localStorage.clear()
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('starts without persistent auth state and removes legacy credentials', () => {
    localStorage.setItem('token', 'stored-token')
    localStorage.setItem('user', JSON.stringify(userInfo))
    localStorage.setItem('refresh_token', 'legacy-refresh')

    const store = useUserStore()

    expect(store.token).toBe('')
    expect(store.user).toBeNull()
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('user')).toBeNull()
    expect(localStorage.getItem('refresh_token')).toBeNull()
    expect(localStorage.getItem('token_expires_at')).toBeNull()
  })

  it('removes legacy stored user data without parsing it', () => {
    localStorage.setItem('user', '{invalid-json')

    const store = useUserStore()

    expect(store.user).toBeNull()
    expect(localStorage.getItem('user')).toBeNull()
  })

  it('sets login state and token expiry in memory only', () => {
    vi.spyOn(Date, 'now').mockReturnValue(1_000)
    localStorage.setItem('refresh_token', 'legacy-refresh')
    const store = useUserStore()

    store.setLogin('new-token', userInfo, 60)

    expect(store.token).toBe('new-token')
    expect(store.user).toEqual(userInfo)
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('user')).toBeNull()
    expect(localStorage.getItem('refresh_token')).toBeNull()
    expect(localStorage.getItem('token_expires_at')).toBeNull()
  })

  it('updates access token and optional expiry', () => {
    vi.spyOn(Date, 'now').mockReturnValue(2_000)
    const store = useUserStore()

    store.updateAccessToken('access-token', 30)

    expect(store.token).toBe('access-token')
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('token_expires_at')).toBeNull()
  })

  it('updates token without persisting it', () => {
    localStorage.setItem('token_expires_at', 'old-expiry')
    const store = useUserStore()

    store.updateTokens('rotated-token')

    expect(store.token).toBe('rotated-token')
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('token_expires_at')).toBeNull()
  })

  it('updates current user fields only when user exists', () => {
    const store = useUserStore()

    store.updateUser({ email: 'ignored@example.com' })
    expect(localStorage.getItem('user')).toBeNull()

    store.setLogin('token', userInfo)
    store.updateUser({ email: 'new@example.com' })

    expect(store.user).toEqual({ ...userInfo, email: 'new@example.com' })
    expect(localStorage.getItem('user')).toBeNull()
  })

  it('clears auth and csrf state on logout', () => {
    const store = useUserStore()
    store.setLogin('token', userInfo, 60)
    localStorage.setItem('csrf_token', 'csrf')
    localStorage.setItem('refresh_token', 'legacy-refresh')

    store.logout()

    expect(store.token).toBe('')
    expect(store.user).toBeNull()
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('user')).toBeNull()
    expect(localStorage.getItem('refresh_token')).toBeNull()
    expect(localStorage.getItem('csrf_token')).toBeNull()
    expect(localStorage.getItem('token_expires_at')).toBeNull()
  })
})
