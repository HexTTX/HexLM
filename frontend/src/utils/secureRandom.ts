const bytesToBase64 = (bytes: Uint8Array) => {
    let binary = '';
    const chunkSize = 0x8000;
    for (let i = 0; i < bytes.length; i += chunkSize) {
        binary += String.fromCodePoint(...bytes.slice(i, i + chunkSize));
    }
    return btoa(binary);
};

// Web Crypto is the only source; there is deliberately no Math.random fallback.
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

// Draws characters by rejection sampling so every character in the set is equally likely.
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
