import base64
import binascii
import os

import blake3
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.x25519 import X25519PrivateKey, X25519PublicKey
from cryptography.hazmat.primitives.ciphers.aead import AESGCM
from cryptography.exceptions import InvalidTag


KEY_SIZE = 16
NONCE_SIZE = 12
PUBLIC_KEY_SIZE = 32
TAG_SIZE = 16


def validate_consult_key(value):
    if not value:
        return False
    try:
        return len(base64.b64decode(value, validate=True)) == PUBLIC_KEY_SIZE
    except (ValueError, binascii.Error):
        return False


def encrypt(plaintext, consult_key_b64, app_id, timestamp, context):
    try:
        server_pub = X25519PublicKey.from_public_bytes(base64.b64decode(consult_key_b64, validate=True))
        eph_priv = X25519PrivateKey.generate()
        eph_pub = eph_priv.public_key().public_bytes(
            encoding=serialization.Encoding.Raw,
            format=serialization.PublicFormat.Raw,
        )
        shared = eph_priv.exchange(server_pub)
        aes_key = blake3.blake3(shared, derive_key_context=context.decode("utf-8")).digest(length=KEY_SIZE)
        nonce = os.urandom(NONCE_SIZE)
        aad = (app_id + timestamp).encode("utf-8")
        payload = eph_pub + nonce + AESGCM(aes_key).encrypt(nonce, plaintext.encode("utf-8"), aad)
        return True, base64.b64encode(payload).decode(), eph_priv.private_bytes_raw(), ""
    except (ValueError, TypeError, binascii.Error, UnicodeError, OverflowError, InvalidTag) as exc:
        return False, "", b"", str(exc)


def decrypt(encrypted_b64, private_key, app_id, timestamp, context):
    try:
        data = base64.b64decode(encrypted_b64, validate=True)
        minimum_size = PUBLIC_KEY_SIZE + NONCE_SIZE + TAG_SIZE
        if len(data) < minimum_size:
            return False, "", "too short"
        server_pub = X25519PublicKey.from_public_bytes(data[:PUBLIC_KEY_SIZE])
        nonce_start = PUBLIC_KEY_SIZE
        nonce = data[nonce_start:nonce_start + NONCE_SIZE]
        ciphertext = data[nonce_start + NONCE_SIZE:]
        eph_priv = X25519PrivateKey.from_private_bytes(private_key)
        shared = eph_priv.exchange(server_pub)
        aes_key = blake3.blake3(shared, derive_key_context=context.decode("utf-8")).digest(length=KEY_SIZE)
        aad = (app_id + timestamp).encode("utf-8")
        plain = AESGCM(aes_key).decrypt(nonce, ciphertext, aad)
        return True, plain.decode("utf-8"), ""
    except (ValueError, TypeError, binascii.Error, UnicodeError, OverflowError, InvalidTag) as exc:
        return False, "", str(exc)
