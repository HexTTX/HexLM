"""The SDK as a host uses it, against the real terminal server."""

from __future__ import annotations

import hashlib
import os
import queue
import secrets
import struct
import threading
import time
import unittest
import urllib.parse

import hexlm
from hexlm import (
    Attestation,
    HexlmClient,
    HexlmConfig,
    HexlmError,
    HexlmMessage,
    HumanAnswer,
    OAuthPrompt,
    SoftDog,
    TrackedEvent,
)
from hexlm.messages import EntitlementLease, ReleaseOffer, Status
from server import PASSWORD, ServerTestCase


def now_ms() -> int:
    return int(time.time() * 1000)


class NativeBuildTest(unittest.TestCase):
    def test_loads_the_build_of_this_process_and_refuses_bad_config(self) -> None:
        # The wheel carries the DLL for the interpreter's bitness; a mismatch would not load.
        self.assertEqual(hexlm.sdk_version(), "1.0.1")
        self.assertTrue(os.path.dirname(hexlm.__file__).endswith("hexlm"))
        print(f"\n    Python {struct.calcsize('P') * 8}-bit from {os.path.dirname(hexlm.__file__)}")
        with self.assertRaises(HexlmError) as caught:
            HexlmClient(HexlmConfig("http://127.0.0.1:1", "Hex-0000-0000", "v1", "hlmv1:AAAA"))
        self.assertEqual((caught.exception.code, caught.exception.return_code),
                         ("invalid_argument", -1))


class MemoryStore:
    """A chain store in memory, as a host with its own storage would keep it."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self.data: bytes | None = None
        self.saves = 0

    def load(self) -> bytes | None:
        with self._lock:
            return self.data

    def save(self, data: bytes) -> None:
        with self._lock:
            self.data = data
            self.saves += 1

    def delete(self) -> None:
        with self._lock:
            self.data = None


class ClientTest(ServerTestCase):
    def test_signs_up_acts_and_transfers_through_a_host_store(self) -> None:
        store = MemoryStore()
        config = self.server.config(self.dir)
        config.store = store
        user = "dave@example.com"
        with HexlmClient(config) as client:
            self.assertTrue(client.device_id)

            # A refusal carries the server's status: 66 asks for the picture check.
            with self.assertRaises(HexlmError) as caught:
                client.request_sign_up_code(user)
            e = caught.exception
            self.assertEqual((e.code, e.return_code), ("human_check", 66))
            assert e.reject is not None
            self.assertEqual((e.reject.human_id, e.reject.agreement_url),
                             ("q1", "https://example.com/terms"))
            sent = client.request_sign_up_code(user, HumanAnswer("q1", "right"))
            self.assertGreater(sent.retry_after_ms, now_ms())
            code = ""
            for _ in range(250):
                code = self.server.call("GET", "/_test/codes/last").get("code", "")
                if code:
                    break
                time.sleep(0.02)
            self.assertTrue(code, "no code arrived")
            client.sign_up(user, code, "Fresh-Horse-42")
            self.assertIn(b'"key_id"', store.data or b"")

            client.change_password("Fresh-Horse-42", "Newer-Horse-43")
            self.assertTrue(client.set_promo_opt_out(True))
            client.store_var("theme", "dark", op_id="keep-1")
            self.assertEqual(client.fetch_vars(["theme"]), {"theme": "dark"})

            for kind in ("open", "export", "export"):
                client.track(TrackedEvent(kind, extra={"from": "test"}))
            with self.assertRaises(HexlmError) as caught:
                client.track(TrackedEvent(""))
            self.assertEqual(caught.exception.code, "event_invalid")
            client.flush()
            self.assertEqual(self.server.count("/_test/telemetry"), 3)

            data = "hosted bytes \u0001\u0002".encode()
            client.upload("saves/slot1.dat", data)
            self.assertEqual(client.download("saves/slot1.dat"), data)
            source, target = self.path("source.bin"), self.path("target.bin")
            with open(source, "wb") as f:
                f.write(bytes(i % 256 for i in range(70000)))
            client.upload_file("saves/slot2.dat", source)
            self.assertEqual(client.download_to_file("saves/slot2.dat", target), 70000)
            with open(source, "rb") as a, open(target, "rb") as b:
                self.assertEqual(a.read(), b.read())
            keys = sorted(o.key for o in client.data_list().objects)
            self.assertEqual(keys, ["saves/slot1.dat", "saves/slot2.dat"])
            with self.assertRaises(HexlmError) as caught:
                client.download("missing.dat")
            self.assertEqual((caught.exception.code, caught.exception.status),
                             ("refused", Status.RESOURCE_NOT_FOUND))

        # The host store carried the chain: a new client resumes from it alone.
        with HexlmClient(config) as again:
            again.resume()
            again.check_messages()
            again.sign_out()
            with self.assertRaises(HexlmError) as caught:
                again.sign_in_account(user, "Fresh-Horse-42")
            e = caught.exception
            self.assertGreater(e.return_code, 0)
            self.assertEqual((e.status, e.category), (e.return_code, "auth_session"))
            again.sign_in_account(user, "Newer-Horse-43")
        self.assertGreaterEqual(store.saves, 2)

    def test_cert_pins_reach_the_native_config(self) -> None:
        config = self.server.config(self.dir)
        config.cert_pins = ["not base64"]
        with self.assertRaises(HexlmError) as caught:
            HexlmClient(config)
        self.assertEqual(caught.exception.code, "invalid_argument")
        self.assertIn("cert_pins", caught.exception.detail or "")

        # Plain http carries no certificate, so a configured pin checks nothing here.
        self.server.call("POST", "/_test/users", {"user_name": "pina", "password": PASSWORD})
        config.cert_pins = ["sha256/" + "A" * 43 + "="]
        with HexlmClient(config) as client:
            client.sign_in_account("pina", PASSWORD)

    def test_delivers_held_messages_once_even_when_the_handler_raises(self) -> None:
        self.server.call("POST", "/_test/users", {"user_name": "erin", "password": PASSWORD})
        with HexlmClient(self.server.config(self.dir)) as client:
            client.sign_in_account("erin", PASSWORD)
            messages: queue.Queue[HexlmMessage] = queue.Queue()

            def on_message(m: HexlmMessage) -> None:
                messages.put(m)
                raise RuntimeError("a host bug must not reach hexlm.dll")

            client.on_message = on_message
            self.server.queue("erin", "hello from the console")
            client.check_messages()
            message = messages.get(timeout=5)
            self.assertEqual(message.content, "hello from the console")
            self.assertTrue(message.id)
            # A message counts as shown once the handler returned: it is not delivered twice.
            client.check_messages()
            self.assertTrue(messages.empty())

    def test_signs_in_by_wechat_scan(self) -> None:
        self.server.call("POST", "/_test/signup_policy", {"mode": "scan"})
        prompts: list[OAuthPrompt] = []
        scans: list[threading.Thread] = []

        def scan(url: str) -> None:
            state = urllib.parse.parse_qs(urllib.parse.urlsplit(url).query)["state"][0]
            done = self.server.call("POST", "/_test/oauth/complete",
                                    {"state": state, "code": "code-1", "subject": "openid-1"})
            self.assertEqual(done.get("result"), "done")

        def on_prompt(prompt: OAuthPrompt) -> None:
            # The user scans while the SDK polls: the provider's callback lands from elsewhere.
            prompts.append(prompt)
            thread = threading.Thread(target=scan, args=(prompt.url,))
            scans.append(thread)
            thread.start()

        with HexlmClient(self.server.config(self.dir)) as client:
            client.on_oauth_prompt = on_prompt
            client.sign_in_oauth("wechat")
            for thread in scans:
                thread.join()
            self.assertEqual(len(prompts), 1)
            url = prompts[0].url
            self.assertTrue(url.startswith("https://open.weixin.qq.com/connect/qrconnect?"), url)
            self.assertTrue(url.endswith("#wechat_redirect"), url)
            callback = self.server.public_base_url + "/api/oauth/callback/wechat"
            redirect = urllib.parse.quote(callback, safe="")
            self.assertIn(f"appid=app-wechat&redirect_uri={redirect}&response_type=code"
                          "&scope=snsapi_login&state=", url)
            bindings = client.oauth_bindings()
            self.assertEqual([b.provider_id for b in bindings], ["wechat"])

    def test_signs_in_with_dogs_and_verifies_an_upgrade(self) -> None:
        # Release builds gate out soft_dog so callers must supply a host hardware-key callback.
        soft_cfg = self.server.config(self.dir)
        soft_cfg.soft_dog = SoftDog("ed25519", b"\x42" * 32)
        with self.assertRaises(HexlmError) as caught:
            HexlmClient(soft_cfg)
        self.assertEqual(caught.exception.code, "invalid_argument")

        config = self.server.config(self.dir)
        config.platform = "windows"
        config.version_code = 1
        config.code_sign_key = self.server.code_sign_key
        config.dog = HostEd25519Dog(b"\x42" * 32)
        with HexlmClient(config) as client:
            # RFC 8032's key for the seed, as Go's ed25519.NewKeyFromSeed makes it.
            dog = client.dog()
            assert dog is not None
            self.assertEqual(dog.key_ver, "ed25519")
            self.assertEqual(dog.public_key,
                             "2152f8d19b791d24453242e15f2eab6cb7cffa7b6a5ed30097960e069881db12")
            self.server.register_dog(dog.key_ver, dog.public_key, "SN-ED")
            client.sign_in_dog()
            grace = client.offline()
            self.assertTrue(grace.allowed)
            self.assertGreater(grace.until_ms, now_ms() + 3600_000)

            published = self.server.call("POST", "/_test/releases",
                                         {"version_code": 2, "platform": "windows"})
            offer = client.check_release()
            assert offer is not None
            verified = client.verify_release(offer)
            self.assertEqual((verified.manifest.format, verified.manifest.version_code,
                              verified.manifest.sha256, verified.manifest.platform),
                             ("hexlm-manifest-1", 2, published["sha256"], "windows"))
            package = self.path("package.bin")
            client.download_release(offer, package)
            with open(package, "rb") as f:
                self.assertEqual(hashlib.sha256(f.read()).hexdigest(), published["sha256"])
            self.assertFalse(any(".part" in name for name in os.listdir(self.dir)))

            # A manifest altered after signing is refused.
            tampered = ReleaseOffer.from_json(offer.to_json())
            tampered.manifest += b" "
            with self.assertRaises(HexlmError) as caught:
                client.verify_release(tampered)
            self.assertEqual(caught.exception.code, "release_rejected")

            # version_code == 0 must fail closed on verify_release.
            zero_cfg = self.server.config(self.path("zero-vc"))
            zero_cfg.platform = "windows"
            zero_cfg.version_code = 0
            zero_cfg.code_sign_key = self.server.code_sign_key
            with HexlmClient(zero_cfg) as zero_client:
                with self.assertRaises(HexlmError) as caught:
                    zero_client.verify_release(offer)
                self.assertEqual(caught.exception.code, "invalid_argument")

        # A P-256 dog signs r||s over SHA-256, which the server checks the same way.
        p256_config = self.server.config(self.path("p256"))
        p256_config.dog = HostP256Dog()
        with HexlmClient(p256_config) as p256:
            key = p256.dog()
            assert key is not None
            self.assertEqual(len(key.public_key), 66)
            self.assertIn(key.public_key[:2], ("02", "03"))
            self.server.register_dog("p256", key.public_key, "SN-P256")
            p256.sign_in_dog()
            p256.check_messages()

    def test_host_dog_signs_through_the_callback(self) -> None:
        host_dog = HostP256Dog()
        config = self.server.config(self.dir)
        config.dog = host_dog
        with HexlmClient(config) as client:
            dog = client.dog()
            assert dog is not None
            self.assertEqual((dog.key_ver, dog.public_key), ("p256", host_dog.public_key))
            self.server.register_dog("p256", host_dog.public_key, "SN-HOST")
            client.sign_in_dog()
            self.assertGreater(host_dog.signatures, 0)
            client.check_messages()

    def test_close_waits_for_the_call_in_flight(self) -> None:
        self.server.call("POST", "/_test/signup_policy", {"mode": "scan"})
        config = self.server.config(self.dir)
        config.oauth_timeout = 6
        client = HexlmClient(config)
        prompted = threading.Event()
        client.on_oauth_prompt = lambda _: prompted.set()
        outcome: list[BaseException | None] = []

        def sign_in() -> None:
            try:
                client.sign_in_oauth("wechat")
                outcome.append(None)
            except HexlmError as e:
                outcome.append(e)

        # Nobody scans: the SDK polls until its own timeout while close waits for it.
        started = time.monotonic()
        worker = threading.Thread(target=sign_in)
        worker.start()
        self.assertTrue(prompted.wait(10))
        client.close()
        self.assertGreaterEqual(time.monotonic() - started, 5)
        worker.join(5)
        self.assertEqual(len(outcome), 1)
        self.assertIsInstance(outcome[0], HexlmError)
        with self.assertRaises(HexlmError) as caught:
            client.resume()
        self.assertEqual(caught.exception.code, "closed")
        client.close()

    def test_abandoned_client_finalizes_without_close(self) -> None:
        self.server.call("POST", "/_test/users", {"user_name": "gc-py", "password": PASSWORD})
        client = HexlmClient(self.server.config(self.dir))
        client.sign_in_account("gc-py", PASSWORD)
        self.assertEqual(self.server.count("/_test/sessions"), 1)
        # Dropping the last reference without close() must immediately finalize and end the session.
        del client
        self.assertEqual(self.server.count("/_test/sessions"), 0)

    def test_attests_and_verifies_entitlement_leases(self) -> None:
        self.server.call("POST", "/_test/users", {"user_name": "lease-py", "password": PASSWORD})
        config = self.server.config(self.dir)
        config.isolate_session = True
        with HexlmClient(config) as client:
            self.assertIsNone(client.latest_lease())

            client.sign_in_account("lease-py", PASSWORD)
            initial = client.latest_lease()
            self.assertIsInstance(initial, Attestation)
            assert initial is not None
            self.assertTrue(initial.lease)
            self.assertEqual(len(initial.lease_sig), 64)
            self.assertTrue(initial.claims.end_user_id)
            self.assertTrue(initial.claims.session_id)
            self.assertGreater(initial.claims.expires_at_ms, initial.claims.issued_at_ms)

            verified_initial = client.verify_lease(initial.lease, initial.lease_sig)
            self.assertIsInstance(verified_initial, EntitlementLease)
            self.assertEqual(verified_initial.session_id, initial.claims.session_id)
            client.verify_lease(initial.lease, initial.lease_sig, expected_nonce=b"")

            nonce = b"py-host-nonce-01"
            att = client.attest(nonce)
            self.assertTrue(att.lease)
            self.assertEqual(len(att.lease_sig), 64)
            self.assertEqual(att.claims.host_nonce, nonce)
            self.assertEqual(att.claims.end_user_id, initial.claims.end_user_id)
            self.assertEqual(att.claims.session_id, initial.claims.session_id)

            cached = client.latest_lease()
            assert cached is not None
            self.assertEqual(cached.lease, att.lease)
            self.assertEqual(cached.claims.host_nonce, nonce)

            verified = client.verify_lease(att.lease, att.lease_sig, expected_nonce=nonce)
            self.assertEqual(verified.host_nonce, nonce)
            self.assertEqual(verified.session_id, att.claims.session_id)
            client.verify_lease(att.lease, att.lease_sig)

            with self.assertRaises(HexlmError) as caught:
                client.verify_lease(att.lease, att.lease_sig, expected_nonce=b"wrong-nonce-9999")
            self.assertEqual((caught.exception.code, caught.exception.return_code), ("bad_response", -7))

            tampered_lease = bytearray(att.lease)
            tampered_lease[-1] ^= 0x01
            with self.assertRaises(HexlmError) as caught:
                client.verify_lease(bytes(tampered_lease), att.lease_sig, expected_nonce=nonce)
            self.assertEqual((caught.exception.code, caught.exception.return_code), ("bad_response", -7))

            tampered_sig = bytearray(att.lease_sig)
            tampered_sig[0] ^= 0x80
            with self.assertRaises(HexlmError) as caught:
                client.verify_lease(att.lease, bytes(tampered_sig), expected_nonce=nonce)
            self.assertEqual((caught.exception.code, caught.exception.return_code), ("bad_response", -7))

    def test_isolates_session_and_enforces_security_config(self) -> None:
        # Non-loopback plain http:// is refused unless allow_insecure_http is set.
        insecure = self.server.config(self.dir)
        insecure.server_url = "http://example.com:8080"
        insecure.isolate_session = True
        with self.assertRaises(HexlmError) as caught:
            HexlmClient(insecure)
        self.assertEqual((caught.exception.code, caught.exception.return_code), ("invalid_argument", -1))

        insecure.allow_insecure_http = True
        insecure.allow_unauthenticated_rejects = True
        with HexlmClient(insecure) as allowed:
            self.assertTrue(allowed.device_id)

        # pin_mode accepts "strict"/"report" and refuses unknown values.
        bad_pin = self.server.config(self.dir)
        bad_pin.isolate_session = True
        bad_pin.pin_mode = "bogus"
        with self.assertRaises(HexlmError) as caught:
            HexlmClient(bad_pin)
        self.assertEqual(caught.exception.code, "invalid_argument")

        for mode in ("strict", "report"):
            pin_cfg = self.server.config(self.dir)
            pin_cfg.isolate_session = True
            pin_cfg.cert_pins = ["sha256/" + "A" * 43 + "="]
            pin_cfg.pin_mode = mode
            with HexlmClient(pin_cfg) as pin_client:
                self.assertTrue(pin_client.device_id)

        # isolate_session keeps each client process-local so a second client cannot adopt its session.
        self.server.call("POST", "/_test/users", {"user_name": "iso-py", "password": PASSWORD})
        cfg_a = self.server.config(self.path("iso-a"))
        cfg_a.isolate_session = True
        cfg_b = self.server.config(self.path("iso-b"))
        cfg_b.isolate_session = True
        with HexlmClient(cfg_a) as client_a, HexlmClient(cfg_b) as client_b:
            client_a.sign_in_account("iso-py", PASSWORD)
            self.assertIsNotNone(client_a.latest_lease())
            with self.assertRaises(HexlmError) as caught:
                client_b.resume()
            self.assertEqual(caught.exception.code, "sign_in_required")


class HostP256Dog:
    """A P-256 key held by the host, signing r||s over SHA-256 as a hardware key does.

    Plain affine arithmetic is enough for a test; it is neither fast nor constant-time.
    """

    P = 0xFFFFFFFF00000001000000000000000000000000FFFFFFFFFFFFFFFFFFFFFFFF
    N = 0xFFFFFFFF00000000FFFFFFFFFFFFFFFFBCE6FAADA7179E84F3B9CAC2FC632551
    A = P - 3
    G = (0x6B17D1F2E12C4247F8BCE6E563A440F277037D812DEB33A0F4A13945D898C296,
         0x4FE342E2FE1A7F9B8EE7EB4A7C0F9E162BCE33576B315ECECBB6406837BF51F5)

    def __init__(self) -> None:
        self._d = secrets.randbelow(self.N - 1) + 1
        x, y = self._mul(self._d, self.G)
        self.key_ver = "p256"
        self.public_key = ("02" if y % 2 == 0 else "03") + f"{x:064x}"
        self.signatures = 0

    def sign(self, message: bytes) -> bytes | None:
        self.signatures += 1
        z = int.from_bytes(hashlib.sha256(message).digest(), "big")
        while True:
            k = secrets.randbelow(self.N - 1) + 1
            r = self._mul(k, self.G)[0] % self.N
            s = pow(k, -1, self.N) * (z + r * self._d) % self.N
            if r and s:
                return r.to_bytes(32, "big") + s.to_bytes(32, "big")

    @classmethod
    def _add(cls, a: tuple[int, int] | None, b: tuple[int, int] | None) -> tuple[int, int] | None:
        if a is None:
            return b
        if b is None:
            return a
        if a[0] == b[0] and (a[1] + b[1]) % cls.P == 0:
            return None
        if a == b:
            m = (3 * a[0] * a[0] + cls.A) * pow(2 * a[1], -1, cls.P)
        else:
            m = (b[1] - a[1]) * pow(b[0] - a[0], -1, cls.P)
        x = (m * m - a[0] - b[0]) % cls.P
        return x, (m * (a[0] - x) - a[1]) % cls.P

    @classmethod
    def _mul(cls, k: int, point: tuple[int, int]) -> tuple[int, int]:
        result: tuple[int, int] | None = None
        addend: tuple[int, int] | None = point
        while k:
            if k & 1:
                result = cls._add(result, addend)
            addend = cls._add(addend, addend)
            k >>= 1
        assert result is not None
        return result


class HostEd25519Dog:
    """RFC 8032 Ed25519 key held by the test host without relying on soft_dog."""

    P = (1 << 255) - 19
    L = (1 << 252) + 27742317777372353535851937790883648493
    D = (-121665 * pow(121666, P - 2, P)) % P
    BX = 15112221349535400772501151409588531511454012693041857206046113283949847762202
    BY = 46316835694926478169428394003475163141307993866256225615783033603165251855960
    BASE = (BX, BY, 1, (BX * BY) % P)

    def __init__(self, seed: bytes) -> None:
        h = bytearray(hashlib.sha512(seed).digest())
        h[0] &= 248
        h[31] &= 127
        h[31] |= 64
        self._scalar = int.from_bytes(h[:32], "little")
        self._prefix = bytes(h[32:])
        self._public = self._encode(self._mul(self._scalar, self.BASE))
        self.key_ver = "ed25519"
        self.public_key = self._public.hex()

    def sign(self, message: bytes) -> bytes:
        r = int.from_bytes(hashlib.sha512(self._prefix + message).digest(), "little") % self.L
        r_bytes = self._encode(self._mul(r, self.BASE))
        k = int.from_bytes(
            hashlib.sha512(r_bytes + self._public + message).digest(), "little"
        ) % self.L
        s = (r + k * self._scalar) % self.L
        return r_bytes + s.to_bytes(32, "little")

    @classmethod
    def _add(cls, p1: tuple[int, int, int, int], p2: tuple[int, int, int, int]) -> tuple[int, int, int, int]:
        a = ((p1[1] - p1[0]) * (p2[1] - p2[0])) % cls.P
        b = ((p1[1] + p1[0]) * (p2[1] + p2[0])) % cls.P
        c = (p1[3] * 2 * cls.D * p2[3]) % cls.P
        d = (p1[2] * 2 * p2[2]) % cls.P
        e = (b - a) % cls.P
        f = (d - c) % cls.P
        g = (d + c) % cls.P
        h = (b + a) % cls.P
        return (e * f) % cls.P, (g * h) % cls.P, (f * g) % cls.P, (e * h) % cls.P

    @classmethod
    def _mul(cls, k: int, point: tuple[int, int, int, int]) -> tuple[int, int, int, int]:
        res = (0, 1, 1, 0)
        addend = point
        while k:
            if k & 1:
                res = cls._add(res, addend)
            addend = cls._add(addend, addend)
            k >>= 1
        return res

    @classmethod
    def _encode(cls, pt: tuple[int, int, int, int]) -> bytes:
        zinv = pow(pt[2], cls.P - 2, cls.P)
        x = (pt[0] * zinv) % cls.P
        y = (pt[1] * zinv) % cls.P
        enc = bytearray(y.to_bytes(32, "little"))
        enc[31] |= (x & 1) << 7
        return bytes(enc)


if __name__ == "__main__":
    unittest.main()
