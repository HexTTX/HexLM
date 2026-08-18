import { afterEach, describe, expect, it, vi } from 'vitest'
import { clearShopOrderToken, readShopOrderToken, readShopOrderTokens, saveShopOrderToken } from './useShopOrderSession'

describe('useShopOrderSession', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    sessionStorage.clear()
  })

  it('falls back to the current SPA memory when session storage is unavailable', () => {
    const orderNo = 'ORDER-STORAGE-FALLBACK'
    const setItem = vi.spyOn(sessionStorage, 'setItem').mockImplementation(() => {
      throw new Error('storage denied')
    })

    expect(saveShopOrderToken(orderNo, 'volatile-token')).toBe(false)
    expect(setItem).toHaveBeenCalled()
    expect(readShopOrderToken(orderNo)).toBe('volatile-token')

    clearShopOrderToken(orderNo)
    expect(readShopOrderToken(orderNo)).toBe('')
  })

  it('lists cached order tokens without exposing unrelated storage entries', () => {
    sessionStorage.setItem('hexlm-shop-order-token:ORDER-1', 'token-1')
    sessionStorage.setItem('other-key', 'other-value')
    saveShopOrderToken('ORDER-2', 'token-2')

    expect(readShopOrderTokens()).toEqual([
      { orderNo: 'ORDER-1', token: 'token-1' },
      { orderNo: 'ORDER-2', token: 'token-2' },
    ])
  })
})
