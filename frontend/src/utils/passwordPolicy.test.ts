/******************************************************************************
 *  File: frontend/src/utils/passwordPolicy.test.ts
 *  Description: Frontend module for passwordPolicy test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-26
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, describe, expect, it, vi } from 'vitest'
import { generateAccountPassword } from './passwordPolicy'

const cryptoDescriptor = Object.getOwnPropertyDescriptor(globalThis, 'crypto')

afterEach(() => {
  vi.restoreAllMocks()
  if (cryptoDescriptor) {
    Object.defineProperty(globalThis, 'crypto', cryptoDescriptor)
  }
})

describe('generateAccountPassword', () => {
  it('uses the Web Crypto random source for credential characters', () => {
    const getRandomValues = vi.spyOn(globalThis.crypto, 'getRandomValues')

    const password = generateAccountPassword(12)

    expect(password).toHaveLength(12)
    expect(getRandomValues).toHaveBeenCalled()
  })

  it('fails instead of falling back to Math.random when Web Crypto is unavailable', () => {
    Object.defineProperty(globalThis, 'crypto', {
      configurable: true,
      value: undefined,
    })

    expect(() => generateAccountPassword(12)).toThrow('安全随机源不可用')
  })
})
