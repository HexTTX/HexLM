import os, base64
from cryptography.hazmat.primitives.asymmetric.x25519 import X25519PrivateKey, X25519PublicKey
from cryptography.hazmat.primitives.ciphers.aead import AESGCM
from cryptography.hazmat.primitives.kdf.hkdf import HKDF
from cryptography.hazmat.primitives import hashes

CONTEXT = b"HEXLM-DYNAMIC-AES-128-GCM"
KEY_SIZE = 16
NONCE_SIZE = 12
PUBLIC_KEY_SIZE = 32
TAG_SIZE = 16

def is_static(mode):
    return mode == "static"

def validate_consult_key(ck):
    if not ck: return False
    try:
        return len(base64.b64decode(ck)) == PUBLIC_KEY_SIZE
    except: return False

def encrypt(plaintext, consult_key_b64, app_id, timestamp):
    try:
        server_pub_bytes = base64.b64decode(consult_key_b64)
        server_pub = X25519PublicKey.from_public_bytes(server_pub_bytes)
        eph_priv = X25519PrivateKey.generate()
        eph_pub = eph_priv.public_key().public_key_bytes()
        shared = eph_priv.exchange(server_pub)
        aes_key = HKDF(
            algorithm=hashes.SHA256(), length=KEY_SIZE, salt=None,
            info=CONTEXT,
        ).derive(shared)

        aes = AESGCM(aes_key)
        nonce = os.urandom(NONCE_SIZE)
        aad = (app_id + timestamp).encode("utf-8")
        cipher_and_tag = aes.encrypt(nonce, plaintext.encode("utf-8"), aad)

        payload = eph_pub + nonce + cipher_and_tag
        priv_bytes = eph_priv.private_bytes_raw()
        return True, base64.b64encode(payload).decode(), priv_bytes, ""
    except Exception as e:
        return False, "", b"", str(e)

def decrypt_with_private_key(encrypted_b64, private_key, app_id, timestamp):
    try:
        data = base64.b64decode(encrypted_b64)
        if len(data) < PUBLIC_KEY_SIZE + NONCE_SIZE + TAG_SIZE:
            return False, "", "too short"
        server_pub_bytes = data[:PUBLIC_KEY_SIZE]
        cipher_len = len(data) - PUBLIC_KEY_SIZE - NONCE_SIZE - TAG_SIZE - TAG_SIZE
        # Actually: data = server_pub + nonce + ciphertext + tag
        # The AESGCM output includes tag at the end
        nonce = data[PUBLIC_KEY_SIZE:PUBLIC_KEY_SIZE + NONCE_SIZE]
        ciphertext = data[PUBLIC_KEY_SIZE + NONCE_SIZE:]

        eph_priv = X25519PrivateKey.from_private_bytes(private_key)
        server_pub = X25519PublicKey.from_public_bytes(server_pub_bytes)
        shared = eph_priv.exchange(server_pub)
        aes_key = HKDF(
            algorithm=hashes.SHA256(), length=KEY_SIZE, salt=None,
            info=CONTEXT,
        ).derive(shared)

        aes = AESGCM(aes_key)
        aad = (app_id + timestamp).encode("utf-8")
        plain = aes.decrypt(nonce, ciphertext, aad)
        return True, plain.decode("utf-8"), ""
    except Exception as e:
        return False, "", str(e)
