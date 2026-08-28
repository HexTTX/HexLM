import sys, os, threading, time
sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from xlm_runtime.models import *
from xlm_runtime import json_helper as jh
from xlm_runtime import sign
from xlm_runtime.keystore import KeyStore
from xlm_runtime.client import XlmClient
from xlm_runtime.crypto.dynamic_crypto import encrypt as dy_enc, decrypt_with_private_key as dy_dec
from xlm_runtime.crypto.lightweight import encrypt as lw_enc, decrypt as lw_dec
from xlm_runtime.crypto.static_crypto import is_static, encrypt as st_enc, decrypt_with_private_key as st_dec, validate_consult_key as st_valid

VK = "MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE="

def test_json_get_string():
    assert jh.get_string("{\"a\":\"b\"}", "a") == "b"
def test_json_get_int():
    assert jh.get_int("{\"a\":42}", "a") == 42
def test_json_get_bool():
    assert jh.get_bool("{\"a\":true}", "a") == True
def test_json_get_int64():
    assert jh.get_int64("{\"a\":1776736800}", "a") == 1776736800
def test_json_missing():
    assert jh.get_string("{}", "x") == ""
def test_json_invalid():
    assert jh.get_string("{bad", "x") == ""
def test_hmac_vector():
    assert sign.hmac_sha256_hex("test-key-001", "lightweight|||time") == "a1cf10f473859c45db6faf714e99c3caffd5bd092dce112adf439e07f1ea4c5a"
def test_hmac_diff():
    assert sign.hmac_sha256_hex("a","m") != sign.hmac_sha256_hex("b","m")
def test_mode_sign():
    assert sign.mode_requires_sign("lightweight")
    assert not sign.mode_requires_sign("")
def test_keystore_set():
    ks=KeyStore(); ks.set("secret"); assert ks.get()=="secret"
def test_keystore_empty():
    assert KeyStore().empty == True
def test_keystore_clear():
    ks=KeyStore(); ks.set("x"); ks.clear(); assert ks.empty
def test_lw_roundtrip():
    ok, enc, err = lw_enc("test-data", VK)
    assert ok, err
    ok2, dec, err2 = lw_dec(enc, VK)
    assert ok2, err2
    assert dec == "test-data"
def test_static_mode():
    assert is_static("static")
def test_static_valid():
    assert st_valid("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
def test_static_invalid():
    assert not st_valid("")
def test_client_create():
    XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d"))
def test_client_loggedin():
    assert not XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).is_logged_in
def test_client_auth_invalid():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).authorize(AuthorizeRequest(action="invalid"))[0]==1
def test_client_auth_nosession():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).authorize(AuthorizeRequest(action="run"))[0]==5
def test_client_register_empty():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).register(RegisterRequest(username="",password="x"))==1
def test_client_recharge_empty():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).recharge_card("")[0]==1
def test_client_unbind_nosession():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).unbind_device()==5
def test_client_heartbeat_nosession():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).heartbeat()[0]==5
def test_client_clouddel_empty():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).cloud_del("")==1
def test_client_cloudsave_empty():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).cloud_save("","v")==1
def test_client_deduct_nonpos():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).deduct_points(0,"r")[0]==1

def test_client_deduct_points_parses_balance_response():
    import xlm_runtime.client as client_mod
    calls = []
    class Resp:
        status_code = 200
        body = '{"code":100,"message":"ok","data":{"deducted":4,"balance_time":30,"balance_points":6,"heartbeat_interval":60}}'
        headers = {}
    old_post = client_mod.post_json
    def fake_post(base_url, path, body, headers, timeout_ms):
        calls.append((path, body, headers))
        return Resp()
    client_mod.post_json = fake_post
    try:
        c = XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d"))
        c._session_token.set("session-token")
        result, balance = c.deduct_points(4,"unit-test")
        assert result == 0
        assert calls[0][0] == "/client/deduct"
        assert balance.balance_time == 30
        assert balance.balance_points == 6
        assert balance.heartbeat_interval == 60
    finally:
        client_mod.post_json = old_post

def test_client_changepw_empty():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).change_password(ChangePasswordRequest(username="",old_password="o",new_password="n"))==1
def test_client_resetreq_empty():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).reset_request(ResetRequestInput(username=""))==1
def test_client_cloudlist_nosession():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).cloud_list()[0]==5
def test_client_clearsession():
    assert XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")).clear_session()==0
def test_client_ping_fail():
    assert XlmClient(XlmConfig(base_url="http://localhost:1",app_id="a",device_id="d")).ping()==2
def test_hb_callback():
    c=XlmClient(XlmConfig(base_url="http://x",app_id="a",device_id="d")); assert c.set_heartbeat_callback(lambda *a:None)==0
def test_heartbeat_status_model():
    status = HeartbeatStatus(server_time=1778061600, session_status="online", next_heartbeat=75)
    assert status.server_time == 1778061600
    assert status.session_status == "online"
    assert status.next_heartbeat == 75


def test_get_config_uses_get_and_version_id():
    import xlm_runtime.client as client_mod
    calls = []
    class Resp:
        status_code = 200
        body = '{"code":100,"message":"ok","data":{"encryption_mode":"plain"}}'
        headers = {}
    old_get = client_mod.get_json
    old_post = client_mod.post_json
    def fake_get(base_url, path, headers, timeout_ms):
        calls.append(("GET", path, dict(headers)))
        return Resp()
    def fake_post(*args, **kwargs):
        calls.append(("POST", args[1] if len(args) > 1 else "", {}))
        return Resp()
    client_mod.get_json = fake_get
    client_mod.post_json = fake_post
    try:
        c = XlmClient(XlmConfig(base_url="http://x", app_id="a", device_id="d", client_version="v1.2.3"))
        assert c.get_config() == 0
        assert calls
        assert calls[0][0] == "GET"
        assert calls[0][1] == "/public/client/config"
        assert calls[0][2]["X-Version-ID"] == "v1.2.3"
    finally:
        client_mod.get_json = old_get
        client_mod.post_json = old_post

def test_get_config_validates_v1_signature_before_adopting_crypto_config():
    import xlm_runtime.client as client_mod
    class Resp:
        status_code = 200
        headers = {}
        body = '{"code":100,"message":"ok","data":{"encryption_mode":"dynamic","consult_key":"X25519-public+/=","billing_mode":"points","config_signature":"ce6e828c7d5f8296f893ed9a38a11def16ddf6c2e458a86316b3928a06fee5ee"}}'
    old_get = client_mod.get_json
    client_mod.get_json = lambda *args: Resp()
    try:
        client = XlmClient(XlmConfig(base_url="http://x", app_id="a", device_id="d", encryption_mode="plain", consult_key="original", version_key="v1-fixed-secret"))
        assert client.get_config() == 0
        assert client._enc_mode == "dynamic"
        assert client._consult_key.get() == "X25519-public+/="

        Resp.body = '{"code":100,"message":"ok","data":{"encryption_mode":"dynamic","consult_key":"tampered","billing_mode":"points","config_signature":"ce6e828c7d5f8296f893ed9a38a11def16ddf6c2e458a86316b3928a06fee5ee"}}'
        assert client.get_config() == 1
        assert client._enc_mode == "dynamic"
        assert client._consult_key.get() == "X25519-public+/="
    finally:
        client_mod.get_json = old_get


def test_get_config_coalesces_concurrent_calls():
    import xlm_runtime.client as client_mod
    calls = []
    calls_lock = threading.Lock()
    first_started = threading.Event()
    release_first = threading.Event()

    class Resp:
        status_code = 200
        body = '{"code":100,"message":"ok","data":{"encryption_mode":"plain"}}'
        headers = {}

    old_get = client_mod.get_json
    def fake_get(base_url, path, headers, timeout_ms):
        with calls_lock:
            calls.append(path)
            is_first = len(calls) == 1
        if is_first:
            first_started.set()
            assert release_first.wait(1)
        return Resp()

    client_mod.get_json = fake_get
    try:
        client = XlmClient(XlmConfig(base_url="http://x", app_id="config-coalesce", device_id="d"))
        results = []
        results_lock = threading.Lock()

        def load_config():
            result = client.get_config()
            with results_lock:
                results.append(result)

        first = threading.Thread(target=load_config)
        second = threading.Thread(target=load_config)
        first.start()
        assert first_started.wait(1)
        second.start()
        time.sleep(0.025)
        release_first.set()
        first.join(1)
        second.join(1)

        assert results == [0, 0]
        assert calls == ["/public/client/config"]
    finally:
        client_mod.get_json = old_get


def test_request_sign_matches_backend_blake3_contract():
    body = '{"authCode":"alice","password":"secret"}'
    got = sign.calc_sign("/client/login", body, "1778061600", "nonce123", "sign-secret")
    assert got == "69e23922b6af5322b02d975f613112d02de20d07cdeda8f0b9e4921cda1faa74"


def _x25519_peer_public_key():
    from cryptography.hazmat.primitives.asymmetric.x25519 import X25519PrivateKey
    from cryptography.hazmat.primitives import serialization
    import base64
    priv = X25519PrivateKey.generate()
    pub = priv.public_key().public_bytes(
        encoding=serialization.Encoding.Raw,
        format=serialization.PublicFormat.Raw,
    )
    return priv.private_bytes_raw(), base64.b64encode(pub).decode()

def test_static_crypto_roundtrip_matches_response_shape():
    priv, pub = _x25519_peer_public_key()
    ok, enc, _, err = st_enc('{"code":100}', pub, 'app-static', '1778061888')
    assert ok, err
    ok, dec, err = st_dec(enc, priv, 'app-static', '1778061888')
    assert ok, err
    assert dec == '{"code":100}'

def test_dynamic_crypto_roundtrip_matches_response_shape():
    priv, pub = _x25519_peer_public_key()
    ok, enc, _, err = dy_enc('{"code":100}', pub, 'app-dynamic', '1778061888')
    assert ok, err
    ok, dec, err = dy_dec(enc, priv, 'app-dynamic', '1778061888')
    assert ok, err
    assert dec == '{"code":100}'

if __name__ == "__main__":
    tests = [(k,v) for k,v in list(globals().items()) if k.startswith("test_")]
    ok = 0
    for name, fn in tests:
        try: fn(); ok += 1; print(f"  PASS {name[5:]}")
        except Exception as e: print(f"  FAIL {name[5:]}: {e}")
    print(str(ok)+"/"+str(len(tests))+" passed")
    import sys; sys.exit(0 if ok == len(tests) else 1)
