import { afterEach, describe, expect, it, vi } from 'vitest'
import { secureRandomBase64, secureRandomBytes, secureRandomString } from './secureRandom'

const originalCrypto = globalThis.crypto

describe('secureRandom', () => {
  afterEach(() => {
    Object.defineProperty(globalThis, 'crypto', { configurable: true, value: originalCrypto })
    vi.restoreAllMocks()
  })

  it('uses Web Crypto for bytes, tokens and credential characters without a weak fallback', () => {
    const getRandomValues = vi.spyOn(globalThis.crypto, 'getRandomValues').mockImplementation(bytes => {
      if (bytes instanceof Uint8Array) {
        bytes.fill(0)
      }
      return bytes
    })

    expect(secureRandomBytes(32)).toEqual(new Uint8Array(32))
    expect(secureRandomBase64(32)).toHaveLength(44)
    expect(secureRandomString('ABC', 12)).toBe('AAAAAAAAAAAA')
    expect(getRandomValues).toHaveBeenCalled()

    Object.defineProperty(globalThis, 'crypto', { configurable: true, value: undefined })
    expect(() => secureRandomBytes(16)).toThrow('安全随机源不可用')
  })

  it('rejects invalid lengths and character sets', () => {
    expect(() => secureRandomBytes(0)).toThrow('随机字节长度无效')
    expect(() => secureRandomString('', 4)).toThrow('随机字符集无效')
    expect(() => secureRandomString('A'.repeat(257), 4)).toThrow('随机字符集无效')
    expect(() => secureRandomString('AB', 0)).toThrow('随机字符串长度无效')
  })

  it('skips bytes above the unbiased limit instead of folding them into the set', () => {
    const batches = [[255, 0], [1]]
    vi.spyOn(globalThis.crypto, 'getRandomValues').mockImplementation(bytes => {
      if (bytes instanceof Uint8Array) {
        bytes.set(batches.shift() ?? [])
      }
      return bytes
    })

    // 256 / 3 floors to 85, so the limit is 255 and a byte of 255 must be discarded.
    expect(secureRandomString('ABC', 2)).toBe('AB')
  })
})
