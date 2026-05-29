import { describe, expect, it } from 'vitest'
import { x25519 } from '@noble/curves/ed25519.js'
import {
  base64ToBytes,
  bytesToBase64,
  concatBytes,
  decryptLightweightBody,
  decryptX25519Body,
  decryptX25519BodyWithSharedSecret,
  encryptLightweightBody,
  encryptX25519Body
} from './clientCrypto'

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
