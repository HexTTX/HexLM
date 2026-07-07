import sys, os
sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from xlm_runtime.models import *
from xlm_runtime import json_helper as jh
from xlm_runtime import sign
from xlm_runtime.keystore import KeyStore
from xlm_runtime.client import XlmClient
from xlm_runtime.crypto.lightweight import encrypt as lw_enc, decrypt as lw_dec
from xlm_runtime.crypto.static_crypto import is_static, encrypt as st_enc, validate_consult_key as st_valid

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
    assert sign.mode_requires_sign("lightweight") and not sign.mode_requires_sign("")
def test_keystore_set():
    ks=KeyStore(); ks.set("secret"); assert ks.get()=="secret"
def test_keystore_empty():
    assert KeyStore().empty == True
def test_keystore_clear():
    ks=KeyStore(); ks.set("x"); ks.clear(); assert ks.empty
def test_lw_roundtrip():
    ok,enc,err = lw_enc("test-data", VK); assert ok, err; ok2,dec,err2 = lw_dec(enc, VK); assert ok2 and dec=="test-data"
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
    assert status.server_time == 1778061600 and status.session_status == "online" and status.next_heartbeat == 75

if __name__ == "__main__":
    tests = [(k,v) for k,v in list(globals().items()) if k.startswith("test_")]
    ok = 0
    for name, fn in tests:
        try: fn(); ok += 1; print(f"  PASS {name[5:]}")
        except Exception as e: print(f"  FAIL {name[5:]}: {e}")
    print(str(ok)+"/"+str(len(tests))+" passed")
    import sys; sys.exit(0 if ok == len(tests) else 1)
