import sys, os
sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
from xlm_runtime.models import *
from xlm_runtime import json_helper as jh
from xlm_runtime import sign
from xlm_runtime.keystore import KeyStore

def test_json():
    assert jh.get_string('{"code":100,"data":{"token":"s"}}', "data.token") == "s"
    assert jh.get_int('{"code":100}', "code") == 100

def test_hmac():
    assert sign.hmac_sha256_hex("test-key-001", "lightweight|||time") == "a1cf10f473859c45db6faf714e99c3caffd5bd092dce112adf439e07f1ea4c5a"

def test_keystore():
    ks = KeyStore()
    assert ks.empty; ks.set("x"); assert ks.get() == "x"; ks.clear(); assert ks.empty

def test_authorize_no_session():
    from xlm_runtime.client import XlmClient
    c = XlmClient(XlmConfig(base_url="x",app_id="a",device_id="d"))
    r,d = c.authorize(AuthorizeRequest(action="run")); assert r == 5

def test_register_empty():
    from xlm_runtime.client import XlmClient
    c = XlmClient(XlmConfig(base_url="x",app_id="a",device_id="d"))
    assert c.register(RegisterRequest(username="",password="x")) == 1

if __name__ == "__main__":
    tests = [v for k,v in list(globals().items()) if k.startswith("test_")]
    ok = sum(1 for t in tests if (t(), True)[1])
    for t in tests:
        try: t(); print(f"  PASS {t.__name__}")
        except Exception as e: print(f"  FAIL {t.__name__}: {e}")
    print("done")
