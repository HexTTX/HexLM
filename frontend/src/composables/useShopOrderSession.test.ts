import { afterEach, describe, expect, it, vi } from 'vitest'
import { clearShopOrderToken, readShopOrderToken, saveShopOrderToken } from './useShopOrderSession'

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
})
