import base64, hashlib, hmac, json, time, threading, uuid
from typing import Optional

from .models import AccessDecision, Balance, HeartbeatStatus, ResetRequestInput
from . import json_helper as jh
from . import sign
from .keystore import KeyStore
from .transport import post_json, get_json, delete_json
from .crypto.lightweight import is_lightweight, encrypt as lw_encrypt, decrypt as lw_decrypt
from .crypto.static_crypto import is_static, encrypt as st_encrypt, decrypt_with_private_key as st_decrypt
from .crypto.dynamic_crypto import encrypt as dy_encrypt, decrypt_with_private_key as dy_decrypt


RESULT_OK = 0
RESULT_INVALID_ARGUMENT = 1
RESULT_HTTP = 2
RESULT_JSON = 3
RESULT_API = 4
RESULT_STATE = 5
HEADER_APP_ID = "X-App-ID"
HEADER_TIMESTAMP = "X-Timestamp"
HEADER_NONCE = "X-Nonce"
HEADER_RESPONSE_TIMESTAMP = "X-Timestamp"
HEADER_RESPONSE_SIGNATURE = "X-Response-Sign"
HEADER_CONTENT_TYPE = "Content-Type"
PATH_CONFIG = "/public/client/config"
DATA_BALANCE_TIME_PATH = "data.balance_time"
DATA_BALANCE_POINTS_PATH = "data.balance_points"


class XlmClient:
    def __init__(self, config):
        self._cfg = config
        self._sign_key = KeyStore()
        self._version_key = KeyStore()
        self._consult_key = KeyStore()
        self._session_token = KeyStore()
        self._reset_token = KeyStore()
        self._enc_mode = config.encryption_mode or 'plain'
        self._last_err = {}
        self._sign_key.set(config.sign_key)
        self._version_key.set(config.version_key)
        self._consult_key.set(config.consult_key)
        self._hb_stop = threading.Event()
        self._hb_thread = None
        self._hb_callback = None
        self._hb_failures = 0
        self._hb_interval = 30
        self._last_privkey = b""
        self._config_lock = threading.Lock()
        self._config_inflight = False
        self._config_done = None
        self._config_result = 0

    def _set_err(self, r, cat, msg, hs=0, ac=0):
        self._last_err = {'result':r,'category':cat,'message':msg,'http_status':hs,'api_code':ac}
    @property
    def last_error(self): return self._last_err.get('message','')
    @property
    def is_logged_in(self): return not self._session_token.empty
    @staticmethod
    def _ts(): return str(int(time.time()))
    @staticmethod
    def _nonce(): return uuid.uuid4().hex[:16]

    def _hdrs(self, path, body, ns, ts, nonce, response_pub_key=""):
        h = {HEADER_CONTENT_TYPE:"application/json",HEADER_APP_ID:self._cfg.app_id,
             HEADER_TIMESTAMP:ts,HEADER_NONCE:nonce,"X-Encryption-Mode":self._enc_mode}
        if self._cfg.device_id: h["X-Device-ID"] = self._cfg.device_id
        if self._cfg.client_version: h["X-Version-ID"] = self._cfg.client_version
        if response_pub_key: h["X-Response-Pub-Key"] = response_pub_key
        if sign.mode_requires_sign(self._enc_mode) and not self._version_key.empty:
            sign_body = response_pub_key or body
            h["X-Sign"] = sign.calc_sign(path,sign_body,ts,nonce,self._version_key.get())
        if self._enc_mode == "dynamic": h["X-Key-Lifecycle"] = "request"
        if ns and not self._session_token.empty:
            h["X-Session-Token"] = self._session_token.get()
        return h

    def _encrypt_body(self, body, ts):
        if not body or self._enc_mode == "plain":
            return RESULT_OK, body
        if self._enc_mode == "lightweight":
            key = self._version_key.get()
            if not key:
                self._set_err(RESULT_INVALID_ARGUMENT, "crypto", "vk required")
                return RESULT_INVALID_ARGUMENT, ""
            ok, encrypted, err = lw_encrypt(body, key)
            if not ok:
                self._set_err(RESULT_INVALID_ARGUMENT, "crypto", err)
                return RESULT_INVALID_ARGUMENT, ""
            return RESULT_OK, encrypted
        encryptor = st_encrypt if self._enc_mode == "static" else dy_encrypt
        ok, encrypted, private_key, err = encryptor(
            body, self._consult_key.get(), self._cfg.app_id, ts
        )
        if not ok:
            self._set_err(RESULT_INVALID_ARGUMENT, "crypto", err)
            return RESULT_INVALID_ARGUMENT, ""
        self._last_privkey = private_key
        return RESULT_OK, encrypted

    def _prepare_response_key(self, method, ts):
        if method not in ("GET", "DELETE") or self._enc_mode not in ("static", "dynamic"):
            return RESULT_OK, ""
        ok, encrypted, private_key, err = st_encrypt(
            "", self._consult_key.get(), self._cfg.app_id, ts
        )
        if not ok:
            self._set_err(RESULT_INVALID_ARGUMENT, "crypto", err)
            return RESULT_INVALID_ARGUMENT, ""
        self._last_privkey = private_key
        public_key = base64.b64encode(base64.b64decode(encrypted)[:32]).decode()
        return RESULT_OK, public_key

    def _request(self, method, path, body, headers):
        if method == "GET":
            return get_json(self._cfg.base_url, path, headers, self._cfg.timeout_ms)
        if method == "DELETE":
            return delete_json(self._cfg.base_url, path, headers, self._cfg.timeout_ms)
        return post_json(self._cfg.base_url, path, body, headers, self._cfg.timeout_ms)

    def _decrypt_body(self, body, response_ts):
        if not body:
            return RESULT_OK, body
        if self._enc_mode == "lightweight":
            key = self._version_key.get()
            if not key:
                return RESULT_OK, body
            ok, decrypted, _ = lw_decrypt(body, key)
            return RESULT_OK, decrypted if ok else body
        if self._enc_mode not in ("static", "dynamic") or not self._last_privkey:
            return RESULT_OK, body
        decryptor = st_decrypt if self._enc_mode == "static" else dy_decrypt
        ok, decrypted, err = decryptor(body, self._last_privkey, self._cfg.app_id, response_ts)
        if not ok:
            self._set_err(RESULT_JSON, "crypto", err)
            return RESULT_JSON, ""
        return RESULT_OK, decrypted

    def _verify_response(self, body, headers):
        signature = headers.get(HEADER_RESPONSE_SIGNATURE, "")
        if signature and not self._sign_key.empty:
            if sign.hmac_sha256_hex(self._sign_key.get(), body) != signature:
                self._set_err(RESULT_JSON, "crypto", "response sig mismatch")
                return RESULT_JSON
        return RESULT_OK

    def _send(self, method, path, body, ns):
        if ns and self._session_token.empty:
            self._set_err(RESULT_STATE, "state", "no session")
            return RESULT_STATE, ""
        ts, nonce = self._ts(), self._nonce()
        self._last_privkey = b""
        result, request_body = self._encrypt_body(body, ts)
        if result:
            return result, ""
        result, response_pub_key = self._prepare_response_key(method, ts)
        if result:
            return result, ""
        headers = self._hdrs(path, body, ns, ts, nonce, response_pub_key)
        response = self._request(method, path, request_body, headers)
        if response.status_code == 0:
            self._set_err(RESULT_HTTP, "network", response.body)
            return RESULT_HTTP, ""
        if response.status_code < 200 or response.status_code >= 300:
            self._set_err(RESULT_HTTP, "http", f"http {response.status_code}", response.status_code)
            return RESULT_HTTP, ""
        response_ts = response.headers.get(HEADER_RESPONSE_TIMESTAMP) or response.headers.get("x-timestamp") or ts
        result, response_body = self._decrypt_body(response.body, response_ts)
        if result:
            return result, ""
        result = self._verify_response(response_body, response.headers)
        return (result, "") if result else (RESULT_OK, response_body)

    def _check(self, resp):
        c = jh.get_int(resp,"code",-1)
        if c != 100:
            self._set_err(RESULT_API,"api",jh.get_string(resp,"message"))
            return RESULT_API
        return RESULT_OK

    def get_config(self):
        with self._config_lock:
            if self._config_inflight:
                done = self._config_done
                wait_for_result = True
            else:
                self._config_inflight = True
                self._config_done = threading.Event()
                done = self._config_done
                wait_for_result = False

        if wait_for_result:
            done.wait()
            with self._config_lock:
                return self._config_result

        result = self._fetch_config()
        with self._config_lock:
            self._config_result = result
            self._config_inflight = False
            done.set()
        return result

    def _fetch_config(self):
        ts = self._ts(); nonce = self._nonce()
        h = {"X-App-ID":self._cfg.app_id,"X-Timestamp":ts,"X-Nonce":nonce}
        if self._cfg.device_id: h["X-Device-ID"] = self._cfg.device_id
        if self._cfg.client_version: h["X-Version-ID"] = self._cfg.client_version
        resp = get_json(self._cfg.base_url,"/public/client/config",h,self._cfg.timeout_ms)
        if resp.status_code < 200 or resp.status_code >= 300:
            self._set_err(2,"http",f"status {resp.status_code}",resp.status_code); return 2
        r = self._check(resp.body)
        if r: return r
        e = jh.get_string(resp.body,"data.encryption_mode")
        ck = jh.get_string(resp.body,"data.consult_key")
        sk = jh.get_string(resp.body,"data.sign_key")
        vk = jh.get_string(resp.body,"data.version_key")
        sig = jh.get_string(resp.body,"data.config_signature")
        if sig and not self._version_key.empty:
            bill = jh.get_string(resp.body,"data.billing_mode")
            payload = f"{e}|{ck}|{bill}".encode("utf-8")
            expected = hmac.new(self._version_key.get().encode("utf-8"), payload, hashlib.sha256).hexdigest()
            if not hmac.compare_digest(expected, sig):
                self._set_err(1,"crypto","config signature mismatch")
                return 1
        if e: self._enc_mode = e
        if ck: self._consult_key.set(ck)
        if sk: self._sign_key.set(sk)
        if vk: self._version_key.set(vk)
        return 0

    def register(self, r):
        if not r.username or not r.password:
            self._set_err(1,"argument","required"); return 1
        return self._send("POST","/client/register",json.dumps({"username":r.username,"password":r.password}),False)[0]

    def change_password(self, r):
        if not r.username or not r.old_password or not r.new_password:
            self._set_err(1,"argument","required"); return 1
        return self._send("POST","/client/change-password",
            json.dumps({"username":r.username,"old_password":r.old_password,"new_password":r.new_password}),False)[0]

    def reset_request(self, r):
        if not r.username: self._set_err(1,"argument","required"); return 1
        return self._send("POST","/client/reset/request",json.dumps({"username":r.username}),False)[0]

    def verify_reset(self, r):
        if not r.username or not r.method: self._set_err(1,"argument","required"); return 1
        result,resp = self._send("POST","/client/reset/verify",json.dumps({"username":r.username,"method":r.method}),False)
        if result == 0:
            t = jh.get_string(resp,"data.reset_token")
            if t: self._reset_token.set(t)
        return result

    def set_password(self, r):
        if not r.username or not r.reset_token or not r.new_password:
            self._set_err(1,"argument","required"); return 1
        return self._send("POST","/client/reset/password",
            json.dumps({"username":r.username,"reset_token":r.reset_token,"new_password":r.new_password}),False)[0]

    def reset_password(self, username):
        if not username: self._set_err(1,"argument","required"); return 1
        return self.reset_request(ResetRequestInput(username=username))

    def _login_balance(self, resp):
        return Balance(
            balance_time=jh.get_int(resp, DATA_BALANCE_TIME_PATH),
            balance_points=jh.get_int(resp, DATA_BALANCE_POINTS_PATH),
            heartbeat_interval=jh.get_int(resp, "data.heartbeat_interval"))

    def login_account(self, r):
        if not r.username or not r.password:
            self._set_err(1,"argument","required"); return 1,Balance()
        body = json.dumps({"authCode":r.username,"password":r.password,"device_id":self._cfg.device_id})
        result,resp = self._send("POST","/client/login",body,False)
        if result: return result,Balance()
        t = jh.get_string(resp,"data.token")
        if not t: self._set_err(3,"json","no token"); return 3,Balance()
        self._session_token.set(t)
        balance = self._login_balance(resp)
        if balance.heartbeat_interval > 0:
            self._hb_interval = balance.heartbeat_interval
        return 0,balance

    def authorize(self, r):
        d = AccessDecision()
        if r.action not in ("run","feature"):
            self._set_err(1,"argument","invalid action"); return 1,d
        body = {"action":r.action}
        if r.action == "feature":
            if not r.feature_code: self._set_err(1,"argument","feature_code required"); return 1,d
            body["feature_code"] = r.feature_code; body["quantity"] = max(1,r.quantity)
        result,resp = self._send("POST","/client/access/decision",json.dumps(body),True)
        if result: return result,d
        if self._check(resp): return 4,d
        d.allowed = jh.get_bool(resp,"data.allowed")
        d.reason = jh.get_string(resp,"data.reason")
        d.action = jh.get_string(resp,"data.action")
        d.balance_time = jh.get_int(resp, DATA_BALANCE_TIME_PATH)
        d.balance_points = jh.get_int(resp, DATA_BALANCE_POINTS_PATH)
        d.quantity = jh.get_int(resp,"data.quantity",1)
        d.server_time = jh.get_int64(resp,"data.server_time")
        return 0,d

    def ping(self):
        ts = self._ts(); nonce = self._nonce()
        h = {"X-App-ID":self._cfg.app_id,"X-Timestamp":ts,"X-Nonce":nonce}
        resp = get_json(self._cfg.base_url,"/ping",h,self._cfg.timeout_ms)
        if resp.status_code != 200: self._set_err(2,"http","ping failed",resp.status_code); return 2
        return 0

    def heartbeat(self):
        result,resp = self._send("POST","/client/heartbeat","{}",True)
        if result: return result,HeartbeatStatus()
        if self._check(resp): return 4,HeartbeatStatus()
        status = HeartbeatStatus(
            server_time=jh.get_int(resp,"data.server_time"),
            session_status=jh.get_string(resp,"data.session_status"),
            next_heartbeat=jh.get_int(resp,"data.next_heartbeat"))
        if status.next_heartbeat > 0:
            self._hb_interval = status.next_heartbeat
        return 0,status

    def set_heartbeat_callback(self,cb): self._hb_callback = cb; return 0

    @staticmethod
    def _heartbeat_failure_count(result, failures):
        return 0 if result == 0 else failures + 1

    @staticmethod
    def _heartbeat_delay(interval, failures):
        base_interval = interval if interval > 0 else 30
        if failures <= 1:
            multiplier = 1
        elif failures == 2:
            multiplier = 2
        else:
            multiplier = 4
        return base_interval * multiplier

    def _notify_heartbeat(self, result, status):
        if not self._hb_callback:
            return
        callback_status = status if result == 0 else None
        callback_error = None if result == 0 else self._last_err
        self._hb_callback(result, callback_status, callback_error)

    def start_heartbeat(self):
        if self._hb_thread and self._hb_thread.is_alive():
            self._set_err(5,"state","heartbeat running"); return 5
        self._hb_stop.clear(); self._hb_failures = 0
        def worker():
            while not self._hb_stop.is_set():
                result,status = self.heartbeat()
                self._hb_failures = self._heartbeat_failure_count(result, self._hb_failures)
                self._notify_heartbeat(result, status)
                if self._hb_stop.wait(self._heartbeat_delay(self._hb_interval, self._hb_failures)): break
        self._hb_thread = threading.Thread(target=worker,daemon=True)
        self._hb_thread.start()
        return 0

    def stop_heartbeat(self): self._hb_stop.set()
    @property
    def is_heartbeat_running(self):
        return self._hb_thread is not None and self._hb_thread.is_alive()

    def recharge_card(self, code):
        if not code: self._set_err(1,"argument","required"); return 1,Balance()
        return self._send("POST","/client/recharge",json.dumps({"cardCode":code}),True)[0],Balance()

    def unbind_device(self): return self._send("POST","/client/unbind","{}",True)[0]

    def logout(self):
        self.stop_heartbeat()
        r = self._send("POST","/client/logout","{}",True)[0]
        if r == 0: self._session_token.clear()
        return r

    def deduct_points(self,pts,reason):
        if pts <= 0: self._set_err(1,"argument","positive"); return 1,Balance()
        result,resp = self._send("POST","/client/deduct",json.dumps({"points":pts,"reason":reason}),True)
        if result: return result,Balance()
        result = self._check(resp)
        if result: return result,Balance()
        return 0,Balance(
            balance_time=jh.get_int(resp, DATA_BALANCE_TIME_PATH),
            balance_points=jh.get_int(resp, DATA_BALANCE_POINTS_PATH),
            heartbeat_interval=jh.get_int(resp,"data.heartbeat_interval",jh.get_int(resp,"data.next_heartbeat")),
        )

    def cloud_save(self,key,value):
        if not key or not value: self._set_err(1,"argument","required"); return 1
        return self._send("POST","/client/storage",json.dumps({"key":key,"value":value}),True)[0]

    def cloud_read(self,key):
        if not key: self._set_err(1,"argument","required"); return 1,""
        result,resp = self._send("GET",f"/client/storage/{key}","{}",True)
        if result: return result,""
        return 0,jh.get_string(resp,"data.value")

    def cloud_list(self):
        result,resp = self._send("GET","/client/storage","{}",True)
        if result: return result,[],0
        count = jh.get_int(resp,"data.total",0)
        items = [{"key":jh.get_string(resp,f"data.items[{i}].key"),
                  "size":jh.get_int64(resp,f"data.items[{i}].size")} for i in range(count)]
        return 0,items,count

    def cloud_del(self,key):
        if not key: self._set_err(1,"argument","required"); return 1
        return self._send("DELETE",f"/client/storage/{key}","{}",True)[0]

    def clear_session(self): self._session_token.clear(); return 0
