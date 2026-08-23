/******************************************************************************
 *  File: frontend/src/utils/clientCrypto.test.ts
 *  Description: Frontend module for clientCrypto test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, describe, expect, it, vi } from 'vitest'
import * as clientCrypto from './clientCrypto'
import { blake3 } from '@noble/hashes/blake3.js'
import { x25519 } from '@noble/curves/ed25519.js'
import {
  base64ToBytes,
  bytesToBase64,
  bytesToHex,
  concatBytes,
  decryptLightweightBody,
  decryptX25519Body,
  decryptX25519BodyWithSharedSecret,
  encryptLightweightBody,
  encryptX25519Body,
  signRequest
} from './clientCrypto'

const secureRandom = clientCrypto as typeof clientCrypto & {
  secureRandomBytes(byteLength: number): Uint8Array
  secureRandomBase64(byteLength: number): string
  secureRandomBase64Url(byteLength: number): string
  secureRandomString(chars: string, length: number): string
}
const cryptoDescriptor = Object.getOwnPropertyDescriptor(globalThis, 'crypto')

afterEach(() => {
  vi.restoreAllMocks()
  if (cryptoDescriptor) {
    Object.defineProperty(globalThis, 'crypto', cryptoDescriptor)
  }
})

const versionKey = bytesToBase64(new Uint8Array(Array.from({ length: 32 }, (_, index) => index + 1)))
const appId = 'app-1'
const timestamp = '2026-05-30T00:00:00Z'

describe('clientCrypto byte helpers', () => {
  it('round trips bytes through base64 without losing binary values', () => {
    const bytes = new Uint8Array([0, 1, 2, 127, 128, 255])
    const encoded = bytesToBase64(bytes)

    expect(base64ToBytes(encoded)).toEqual(bytes)
    expect(base64ToBytes(`  ${encoded}\n`)).toEqual(bytes)
  })

  it('concatenates byte chunks in order', () => {
    expect(concatBytes(
      new Uint8Array([1, 2]),
      new Uint8Array([]),
      new Uint8Array([3, 4])
    )).toEqual(new Uint8Array([1, 2, 3, 4]))
  })

  it('encodes bytes to lowercase hex with leading zeros', () => {
    expect(bytesToHex(new Uint8Array([]))).toBe('')
    expect(bytesToHex(new Uint8Array([0, 15, 16, 255]))).toBe('000f10ff')
  })
})

describe('clientCrypto lightweight mode', () => {
  it('encrypts and decrypts UTF-8 payloads with a version key', () => {
    const plaintext = JSON.stringify({ app_id: appId, message: '中文 payload', count: 3 })
    const encrypted = encryptLightweightBody(plaintext, versionKey)

    expect(encrypted).not.toBe(plaintext)
    expect(base64ToBytes(encrypted).length).toBeGreaterThan(16)
    expect(decryptLightweightBody(encrypted, versionKey)).toBe(plaintext)
  })

  it('rejects short lightweight keys and malformed response bodies', () => {
    const shortKey = bytesToBase64(new Uint8Array([1, 2, 3]))

    expect(() => encryptLightweightBody('payload', shortKey)).toThrow('轻量模式版本密钥长度不足')
    expect(() => decryptLightweightBody(bytesToBase64(new Uint8Array([1, 2, 3])), versionKey)).toThrow('轻量模式响应长度不足')
  })
})

describe('clientCrypto X25519 mode', () => {
  it('provides WebCrypto that accepts a local AES key buffer', async () => {
    await expect(crypto.subtle.importKey(
      'raw',
      new Uint8Array(16),
      'AES-GCM',
      false,
      ['encrypt']
    )).resolves.toBeDefined()
  })

  it('encrypts a request body and decrypts the session response with the returned shared secret', async () => {
    const serverKeypair = x25519.keygen()
    const plaintext = JSON.stringify({ action: 'ping', value: '动态加密' })
    const encrypted = await encryptX25519Body(
      plaintext,
      bytesToBase64(serverKeypair.publicKey),
      appId,
      timestamp,
      'dynamic'
    )

    const raw = base64ToBytes(encrypted.body)

    expect(raw.length).toBeGreaterThan(32 + 12 + 16)
    expect(encrypted.privateKey).toHaveLength(32)
    expect(encrypted.sharedSecret).toHaveLength(32)
    expect(await decryptX25519BodyWithSharedSecret(
      bytesToBase64(raw.slice(32)),
      encrypted.sharedSecret,
      appId,
      timestamp,
      'dynamic'
    )).toBe(plaintext)
  })

  it('uses authenticated data so app id and timestamp must match', async () => {
    const serverKeypair = x25519.keygen()
    const encrypted = await encryptX25519Body(
      'payload',
      bytesToBase64(serverKeypair.publicKey),
      appId,
      timestamp,
      'static'
    )
    const raw = base64ToBytes(encrypted.body)

    await expect(decryptX25519BodyWithSharedSecret(
      bytesToBase64(raw.slice(32)),
      encrypted.sharedSecret,
      'other-app',
      timestamp,
      'static'
    )).rejects.toThrow()
  })

  it('rejects invalid public keys and too-short encrypted responses', async () => {
    await expect(encryptX25519Body('payload', bytesToBase64(new Uint8Array([1, 2, 3])), appId, timestamp, 'dynamic'))
      .rejects.toThrow('当前应用通信公钥无效')

    await expect(decryptX25519Body(bytesToBase64(new Uint8Array([1, 2, 3])), new Uint8Array(32), appId, timestamp, 'dynamic'))
      .rejects.toThrow('X25519 响应密文长度不足')

    await expect(decryptX25519BodyWithSharedSecret(bytesToBase64(new Uint8Array([1, 2, 3])), new Uint8Array(32), appId, timestamp, 'dynamic'))
      .rejects.toThrow('会话级响应密文长度不足')
  })
})

describe('clientCrypto request signing', () => {
  const path = '/client/login'
  const body = '{"app_id":"app_001","device_id":"dev-1"}'
  const timestamp = '1234567890'
  const nonce = 'nonce-abc'
  const signKey = 'super-secret-sign-key'

  it('produces a deterministic 64-char hex signature over path+body+timestamp+nonce+signKey', () => {
    const signature = signRequest(path, body, timestamp, nonce, signKey)

    // 与后端 VerifyRequestSign 对齐：sign = hex(blake3(path + body + timestamp + nonce + signKey))
    const expected = bytesToHex(blake3(new TextEncoder().encode(`${path}${body}${timestamp}${nonce}${signKey}`)))

    expect(signature).toBe(expected)
    expect(signature).toHaveLength(64)
    expect(signature).toMatch(/^[0-9a-f]{64}$/)
    expect(signRequest(path, body, timestamp, nonce, signKey)).toBe(signature)
  })

  it('changes when any signed component changes', () => {
    const baseline = signRequest(path, body, timestamp, nonce, signKey)

    expect(signRequest('/client/heartbeat', body, timestamp, nonce, signKey)).not.toBe(baseline)
    expect(signRequest(path, '{}', timestamp, nonce, signKey)).not.toBe(baseline)
    expect(signRequest(path, body, '1', nonce, signKey)).not.toBe(baseline)
    expect(signRequest(path, body, timestamp, 'other-nonce', signKey)).not.toBe(baseline)
    expect(signRequest(path, body, timestamp, nonce, 'other-key')).not.toBe(baseline)
  })
})

describe('clientCrypto secure random values', () => {
  it('uses Web Crypto for bytes, tokens and credential characters without a weak fallback', () => {
    expect(secureRandom).toMatchObject({
      secureRandomBytes: expect.any(Function),
      secureRandomBase64: expect.any(Function),
      secureRandomBase64Url: expect.any(Function),
      secureRandomString: expect.any(Function),
    })

    const getRandomValues = vi.spyOn(globalThis.crypto, 'getRandomValues').mockImplementation(bytes => {
      if (bytes instanceof Uint8Array) {
        bytes.fill(0)
      }
      return bytes
    })

    expect(secureRandom.secureRandomBytes(32)).toEqual(new Uint8Array(32))
    expect(secureRandom.secureRandomBase64(32)).toHaveLength(44)
    expect(secureRandom.secureRandomBase64Url(1)).toBe('AA')
    expect(secureRandom.secureRandomBase64Url(2)).toBe('AAA')
    expect(secureRandom.secureRandomBase64Url(3)).toBe('AAAA')
    expect(secureRandom.secureRandomBase64Url(16)).toMatch(/^[A-Za-z0-9_-]{22}$/)
    expect(secureRandom.secureRandomString('ABC', 12)).toBe('AAAAAAAAAAAA')
    expect(getRandomValues).toHaveBeenCalled()

    Object.defineProperty(globalThis, 'crypto', {
      configurable: true,
      value: undefined,
    })
    expect(() => secureRandom.secureRandomBytes(16)).toThrow('安全随机源不可用')
  })
})
