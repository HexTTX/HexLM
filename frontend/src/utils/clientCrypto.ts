/******************************************************************************
 *  File: frontend/src/utils/clientCrypto.ts
 *  Description: Frontend module for clientCrypto, exporting X25519EncryptResult, X25519KeyPair, bytesToBase64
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

import { blake3 } from '@noble/hashes/blake3.js';
import { x25519 } from '@noble/curves/ed25519.js';

const LIGHTWEIGHT_CONTEXT = 'HEXLM-LIGHTWEIGHT-XOR';
const X25519_CONTEXTS = {
    static: 'HEXLM-STATIC-AES-128-GCM',
    dynamic: 'HEXLM-DYNAMIC-AES-128-GCM',
} as const;
const AES_NONCE_SIZE = 12;
const AES_KEY_SIZE = 16;
const textEncoder = new TextEncoder();
const textDecoder = new TextDecoder();

type X25519Mode = keyof typeof X25519_CONTEXTS;

export interface X25519EncryptResult {
    body: string;
    privateKey: Uint8Array;
    sharedSecret: Uint8Array;
}

export interface X25519KeyPair {
    privateKey: Uint8Array;
    publicKey: string;
}

export const bytesToBase64 = (bytes: Uint8Array) => {
    let binary = '';
    const chunkSize = 0x8000;
    for (let i = 0; i < bytes.length; i += chunkSize) {
        binary += String.fromCodePoint(...bytes.slice(i, i + chunkSize));
    }
    return btoa(binary);
};

export const base64ToBytes = (value: string) => {
    const binary = atob(value.trim());
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i += 1) {
        bytes[i] = binary.codePointAt(i) ?? 0;
    }
    return bytes;
};

const requireSecureRandomSource = () => {
    const crypto = globalThis.crypto;
    if (!crypto?.getRandomValues) {
        throw new Error('安全随机源不可用');
    }
    return crypto;
};

export const secureRandomBytes = (byteLength: number) => {
    if (!Number.isSafeInteger(byteLength) || byteLength < 1) {
        throw new Error('随机字节长度无效');
    }
    const bytes = new Uint8Array(byteLength);
    requireSecureRandomSource().getRandomValues(bytes);
    return bytes;
};

export const secureRandomBase64 = (byteLength: number) =>
    bytesToBase64(secureRandomBytes(byteLength));

export const secureRandomBase64Url = (byteLength: number) => {
    const base64 = secureRandomBase64(byteLength);
    const paddingIndex = base64.indexOf('=');
    const unpadded = paddingIndex === -1 ? base64 : base64.slice(0, paddingIndex);
    return unpadded.split('+').join('-').split('/').join('_');
};

export const secureRandomString = (chars: string, length: number) => {
    if (!chars || chars.length > 256) {
        throw new Error('随机字符集无效');
    }
    if (!Number.isSafeInteger(length) || length < 1) {
        throw new Error('随机字符串长度无效');
    }

    const limit = Math.floor(256 / chars.length) * chars.length;
    let value = '';
    while (value.length < length) {
        for (const byte of secureRandomBytes(length - value.length)) {
            if (byte < limit) {
                value += chars.charAt(byte % chars.length);
            }
        }
    }
    return value;
};

export const createX25519KeyPair = (): X25519KeyPair => {
    const keypair = x25519.keygen();
    return {
        privateKey: keypair.secretKey,
        publicKey: bytesToBase64(keypair.publicKey),
    };
};

export const concatBytes = (...chunks: Uint8Array[]) => {
    const totalLength = chunks.reduce((sum, chunk) => sum + chunk.length, 0);
    const output = new Uint8Array(totalLength);
    let offset = 0;
    for (const chunk of chunks) {
        output.set(chunk, offset);
        offset += chunk.length;
    }
    return output;
};

export const bytesToHex = (bytes: Uint8Array) =>
    Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('');

/**
 * 计算客户端请求签名，与后端 middleware.VerifyRequestSign 对齐
 * sign = hex(blake3(path + body + timestamp + nonce + signKey))
 */
export const signRequest = (path: string, body: string, timestamp: string, nonce: string, signKey: string) => {
    const data = textEncoder.encode(`${path}${body}${timestamp}${nonce}${signKey}`);
    return bytesToHex(blake3(data));
};

const toUint8Array = (value: Uint8Array | ArrayBuffer) =>
    value instanceof Uint8Array ? value : new Uint8Array(value);

const toWebCryptoBytes = (bytes: Uint8Array) => {
    const copy = new Uint8Array(bytes.byteLength);
    copy.set(bytes);
    return copy;
};

const deriveLightweightStream = (versionKey: string, nonce: Uint8Array, length: number) => {
    const keyBytes = base64ToBytes(versionKey);
    if (keyBytes.length < 16) {
        throw new Error('轻量模式版本密钥长度不足');
    }

    return blake3(concatBytes(keyBytes.slice(0, 16), nonce), {
        context: textEncoder.encode(LIGHTWEIGHT_CONTEXT),
        dkLen: length,
    });
};

const deriveAesKey = (sharedSecret: Uint8Array, mode: X25519Mode) =>
    blake3(sharedSecret, {
        context: textEncoder.encode(X25519_CONTEXTS[mode]),
        dkLen: AES_KEY_SIZE,
    });

const importAesGcmKey = (rawKey: Uint8Array, keyUsages: KeyUsage[]) =>
    crypto.subtle.importKey('raw', toWebCryptoBytes(rawKey), 'AES-GCM', false, keyUsages);

const createAad = (appId: string, timestamp: string) =>
    textEncoder.encode(`${appId}${timestamp}`);

export const encryptLightweightBody = (plaintext: string, versionKey: string) => {
    const plaintextBytes = textEncoder.encode(plaintext);
    const nonce = new Uint8Array(16);
    crypto.getRandomValues(nonce);
    const stream = deriveLightweightStream(versionKey, nonce, plaintextBytes.length);
    const ciphertext = new Uint8Array(plaintextBytes.length);
    for (let i = 0; i < plaintextBytes.length; i += 1) {
        ciphertext[i] = plaintextBytes[i]! ^ stream[i]!;
    }

    return bytesToBase64(concatBytes(nonce, ciphertext));
};

export const decryptLightweightBody = (body: string, versionKey: string) => {
    const raw = base64ToBytes(body);
    if (raw.length < 16) {
        throw new Error('轻量模式响应长度不足');
    }

    const nonce = raw.slice(0, 16);
    const ciphertext = raw.slice(16);
    const stream = deriveLightweightStream(versionKey, nonce, ciphertext.length);
    const plaintext = new Uint8Array(ciphertext.length);
    for (let i = 0; i < ciphertext.length; i += 1) {
        plaintext[i] = ciphertext[i]! ^ stream[i]!;
    }

    return textDecoder.decode(plaintext);
};

export const encryptX25519Body = async (
    plaintext: string,
    consultKey: string,
    appId: string,
    timestamp: string,
    mode: X25519Mode,
): Promise<X25519EncryptResult> => {
    const serverPublicKey = base64ToBytes(consultKey);
    if (serverPublicKey.length !== 32) {
        throw new Error('当前应用通信公钥无效');
    }

    const keypair = x25519.keygen();
    const sharedSecret = toUint8Array(x25519.getSharedSecret(keypair.secretKey, serverPublicKey));
    const aesKey = await importAesGcmKey(deriveAesKey(sharedSecret, mode), ['encrypt']);
    const nonce = new Uint8Array(AES_NONCE_SIZE);
    crypto.getRandomValues(nonce);
    const ciphertext = await crypto.subtle.encrypt(
        { name: 'AES-GCM', iv: nonce, additionalData: createAad(appId, timestamp) },
        aesKey,
        toWebCryptoBytes(textEncoder.encode(plaintext)),
    );

    return {
        body: bytesToBase64(concatBytes(keypair.publicKey, nonce, new Uint8Array(ciphertext))),
        privateKey: keypair.secretKey,
        sharedSecret,
    };
};

export const decryptX25519Body = async (
    body: string,
    privateKey: Uint8Array,
    appId: string,
    timestamp: string,
    mode: X25519Mode,
) => {
    const raw = base64ToBytes(body);
    if (raw.length < 32 + AES_NONCE_SIZE + 16) {
        throw new Error('X25519 响应密文长度不足');
    }

    const peerPublicKey = raw.slice(0, 32);
    const nonce = raw.slice(32, 44);
    const ciphertext = raw.slice(44);
    const sharedSecret = toUint8Array(x25519.getSharedSecret(privateKey, peerPublicKey));
    const aesKey = await importAesGcmKey(deriveAesKey(sharedSecret, mode), ['decrypt']);
    const plaintext = await crypto.subtle.decrypt(
        { name: 'AES-GCM', iv: nonce, additionalData: createAad(appId, timestamp) },
        aesKey,
        toWebCryptoBytes(ciphertext),
    );

    return textDecoder.decode(plaintext);
};

export const decryptX25519BodyWithSharedSecret = async (
    body: string,
    sharedSecret: Uint8Array,
    appId: string,
    timestamp: string,
    mode: X25519Mode,
) => {
    const raw = base64ToBytes(body);
    if (raw.length < AES_NONCE_SIZE + 16) {
        throw new Error('会话级响应密文长度不足');
    }

    const nonce = raw.slice(0, AES_NONCE_SIZE);
    const ciphertext = raw.slice(AES_NONCE_SIZE);
    const aesKey = await importAesGcmKey(deriveAesKey(sharedSecret, mode), ['decrypt']);
    const plaintext = await crypto.subtle.decrypt(
        { name: 'AES-GCM', iv: nonce, additionalData: createAad(appId, timestamp) },
        aesKey,
        toWebCryptoBytes(ciphertext),
    );

    return textDecoder.decode(plaintext);
};
