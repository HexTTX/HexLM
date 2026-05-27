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

  it('initializes token and user from localStorage and removes legacy refresh token', () => {
    localStorage.setItem('token', 'stored-token')
    localStorage.setItem('user', JSON.stringify(userInfo))
    localStorage.setItem('refresh_token', 'legacy-refresh')

    const store = useUserStore()

    expect(store.token).toBe('stored-token')
    expect(store.user).toEqual(userInfo)
    expect(localStorage.getItem('refresh_token')).toBeNull()
  })

  it('falls back to empty user when stored JSON is invalid', () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => undefined)
    localStorage.setItem('user', '{invalid-json')

    const store = useUserStore()

    expect(store.user).toBeNull()
    expect(errorSpy).toHaveBeenCalled()
  })

  it('sets login state and token expiry', () => {
    vi.spyOn(Date, 'now').mockReturnValue(1_000)
    localStorage.setItem('refresh_token', 'legacy-refresh')
    const store = useUserStore()

    store.setLogin('new-token', userInfo, 60)

    expect(store.token).toBe('new-token')
    expect(store.user).toEqual(userInfo)
    expect(localStorage.getItem('token')).toBe('new-token')
    expect(localStorage.getItem('user')).toBe(JSON.stringify(userInfo))
    expect(localStorage.getItem('refresh_token')).toBeNull()
    expect(localStorage.getItem('token_expires_at')).toBe('61000')
  })

  it('updates access token and optional expiry', () => {
    vi.spyOn(Date, 'now').mockReturnValue(2_000)
    const store = useUserStore()

    store.updateAccessToken('access-token', 30)

    expect(store.token).toBe('access-token')
    expect(localStorage.getItem('token')).toBe('access-token')
    expect(localStorage.getItem('token_expires_at')).toBe('32000')
  })

  it('updates token without changing expiry', () => {
    localStorage.setItem('token_expires_at', 'old-expiry')
    const store = useUserStore()

    store.updateTokens('rotated-token')

    expect(store.token).toBe('rotated-token')
    expect(localStorage.getItem('token')).toBe('rotated-token')
    expect(localStorage.getItem('token_expires_at')).toBe('old-expiry')
  })

  it('updates current user fields only when user exists', () => {
    const store = useUserStore()

    store.updateUser({ email: 'ignored@example.com' })
    expect(localStorage.getItem('user')).toBeNull()

    store.setLogin('token', userInfo)
    store.updateUser({ email: 'new@example.com' })

    expect(store.user).toEqual({ ...userInfo, email: 'new@example.com' })
    expect(localStorage.getItem('user')).toBe(JSON.stringify({ ...userInfo, email: 'new@example.com' }))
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
