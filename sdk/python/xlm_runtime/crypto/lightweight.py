import os
import base64

CONTEXT = b"HEXLM-LIGHTWEIGHT-XOR"
NONCE_SIZE = 16
BLOCK_SIZE = 32


def is_lightweight(mode: str) -> bool:
    return mode == "lightweight"


def _derive_key_stream(key16: bytes, nonce: bytes, needed: int) -> bytes:
    """Derive the HexLM lightweight stream with the backend Blake3 KDF."""
    try:
        import blake3
    except ImportError as exc:
        raise RuntimeError("blake3 package is required for lightweight mode") from exc
    return blake3.blake3(
        key16 + nonce,
        derive_key_context=CONTEXT.decode("utf-8"),
    ).digest(length=needed)


def encrypt(plaintext: str, version_key: str) -> tuple[bool, str, str]:
    try:
        key = base64.b64decode(version_key)
        key16 = key[:16]
        nonce = os.urandom(NONCE_SIZE)
        plain = plaintext.encode("utf-8")
        stream = _derive_key_stream(key16, nonce, len(plain))

        cipher = bytes(a ^ b for a, b in zip(plain, stream))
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

        plain = bytes(a ^ b for a, b in zip(cipher, stream))
        return True, plain.decode("utf-8"), ""
    except Exception as e:
        return False, "", str(e)
