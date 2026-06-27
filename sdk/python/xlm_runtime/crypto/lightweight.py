import os
import base64
import hashlib
import hmac

CONTEXT = b"HEXLM-LIGHTWEIGHT-XOR"
NONCE_SIZE = 16
BLOCK_SIZE = 32


def is_lightweight(mode: str) -> bool:
    return mode == "lightweight"


def _derive_key_stream(key16: bytes, nonce: bytes, needed: int) -> bytes:
    """Derive keystream using Blake3 KDF or HMAC-SHA256 fallback."""
    total = NONCE_SIZE + needed
    blocks = (total + BLOCK_SIZE - 1) // BLOCK_SIZE
    result = b""

    try:
        import blake3
        hasher = blake3.blake3(key=key16)
        for counter in range(blocks):
            input_data = key16 + nonce + counter.to_bytes(4, "little")
            h = blake3.blake3(input_data).digest()
            result += h[:BLOCK_SIZE]
    except ImportError:
        # Fallback: HMAC-SHA256-based KDF
        for counter in range(blocks):
            msg = key16 + nonce + counter.to_bytes(4, "little")
            h = hmac.new(key16, msg, hashlib.sha256).digest()
            result += h[:BLOCK_SIZE]

    return result


def encrypt(plaintext: str, version_key: str) -> tuple[bool, str, str]:
    try:
        key = base64.b64decode(version_key)
        key16 = key[:16]
        nonce = os.urandom(NONCE_SIZE)
        plain = plaintext.encode("utf-8")
        stream = _derive_key_stream(key16, nonce, len(plain))

        cipher = bytes(a ^ b for a, b in zip(plain, stream[NONCE_SIZE:]))
        payload = nonce + cipher
        return True, base64.b64encode(payload).decode(), ""
    except Exception as e:
        return False, "", str(e)


def decrypt(encrypted: str, version_key: str) -> tuple[bool, str, str]:
    try:
        key = base64.b64decode(version_key)
        data = base64.b64decode(encrypted)
        if len(data) < NONCE_SIZE + 1:
            return False, "", "ciphertext too short"

        key16 = key[:16]
        nonce = data[:NONCE_SIZE]
        cipher = data[NONCE_SIZE:]
        stream = _derive_key_stream(key16, nonce, len(cipher))

        plain = bytes(a ^ b for a, b in zip(cipher, stream[NONCE_SIZE:]))
        return True, plain.decode("utf-8"), ""
    except Exception as e:
        return False, "", str(e)
