from ._x25519 import KEY_SIZE, NONCE_SIZE, PUBLIC_KEY_SIZE, TAG_SIZE
from ._x25519 import decrypt as _decrypt
from ._x25519 import encrypt as _encrypt
from ._x25519 import validate_consult_key as _validate

CONTEXT = b"HEXLM-DYNAMIC-AES-128-GCM"

def is_static(mode):
    return mode == "static"

def validate_consult_key(ck):
    return _validate(ck)

def encrypt(plaintext, consult_key_b64, app_id, timestamp):
    return _encrypt(plaintext, consult_key_b64, app_id, timestamp, CONTEXT)

def decrypt_with_private_key(encrypted_b64, private_key, app_id, timestamp):
    return _decrypt(encrypted_b64, private_key, app_id, timestamp, CONTEXT)
