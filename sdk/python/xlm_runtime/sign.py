import hmac
import hashlib

def hmac_sha256_hex(key: str, message: str) -> str:
    return hmac.new(
        key.encode("utf-8"), message.encode("utf-8"), hashlib.sha256
    ).hexdigest()


def blake3_hex(message: str) -> str:
    import blake3
    return blake3.blake3(message.encode("utf-8")).hexdigest()


def calc_sign(path: str, body: str, ts: str, nonce: str, sign_key: str) -> str:
    return blake3_hex(path + body + ts + nonce + sign_key)


def mode_requires_sign(enc_mode: str) -> bool:
    return enc_mode not in ("", "plain", "stone")
