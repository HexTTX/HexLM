import hmac
import hashlib

def hmac_sha256_hex(key: str, message: str) -> str:
    return hmac.new(
        key.encode("utf-8"), message.encode("utf-8"), hashlib.sha256
    ).hexdigest()


def calc_sign(path: str, body: str, ts: str, nonce: str, sign_key: str) -> str:
    return hmac_sha256_hex(sign_key, path + body + ts + nonce)


def mode_requires_sign(enc_mode: str) -> bool:
    return enc_mode not in ("", "plain", "stone")
