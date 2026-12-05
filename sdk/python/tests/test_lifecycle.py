"""Lifecycle and finalization tests for HexlmClient without requiring hexlm.dll."""

from __future__ import annotations

import ctypes
import gc
import json
import unittest
import weakref
from unittest import mock

import hexlm.client as client_mod
from hexlm import HexlmClient, HexlmConfig, HexlmError, _native


class _DummyDog:
    key_ver = "ed25519"
    public_key = "00" * 32

    def sign(self, message: bytes) -> bytes | None:
        return b"\x00" * 64


class _DummyStore:
    def load(self) -> bytes | None:
        return None

    def save(self, data: bytes) -> None:
        pass

    def delete(self) -> None:
        pass


class _FakeDll:
    def __init__(self, on_destroy=None) -> None:
        self.next_handle = 0x1000
        self.destroyed: list[int] = []
        self._on_destroy = on_destroy
        self.strings: dict[int, str] = {}
        self.next_str = 1

    def hexlm_create(self, cfg_json, hooks_ptr, out_handle, out_error) -> int:
        handle = self.next_handle
        self.next_handle += 1
        ctypes.cast(out_handle, ctypes.POINTER(ctypes.c_void_p)).contents.value = handle
        return 0

    def hexlm_call(self, handle, method, req_json, out_resp) -> int:
        token = self.next_str
        self.next_str += 1
        if method == b"device_id":
            self.strings[token] = json.dumps({"device_id": "dev-1"})
        else:
            self.strings[token] = "{}"
        ctypes.cast(out_resp, ctypes.POINTER(ctypes.c_void_p)).contents.value = token
        return 0

    def hexlm_destroy(self, handle) -> None:
        value = handle.value if isinstance(handle, ctypes.c_void_p) else int(handle)
        if self._on_destroy is not None:
            self._on_destroy(value)
        self.destroyed.append(value)


class _FakeNative:
    Hooks = _native.Hooks
    EVENT_FN = _native.EVENT_FN
    CONFIRM_FN = _native.CONFIRM_FN
    DOG_SIGN_FN = _native.DOG_SIGN_FN
    STORE_LOAD_FN = _native.STORE_LOAD_FN
    STORE_SAVE_FN = _native.STORE_SAVE_FN
    STORE_DELETE_FN = _native.STORE_DELETE_FN

    def __init__(self, fake_dll: _FakeDll) -> None:
        self._dll = fake_dll

    def dll(self) -> _FakeDll:
        return self._dll

    def take_string(self, ptr: ctypes.c_void_p) -> str | None:
        if not ptr.value:
            return None
        return self._dll.strings.pop(ptr.value, None)


def _sample_config() -> HexlmConfig:
    cfg = HexlmConfig("http://127.0.0.1:1", "sw-test", "v1", "hlmv1:AAAA")
    cfg.dog = _DummyDog()
    cfg.store = _DummyStore()
    return cfg


class ClientLifecycleTest(unittest.TestCase):
    def test_no_reference_cycle_and_finalizer_destroys_without_close(self) -> None:
        callbacks_count_during_destroy: list[int] = []
        state_holder: list[client_mod._NativeState] = []

        def on_destroy(_handle: int) -> None:
            callbacks_count_during_destroy.append(len(state_holder[0].callbacks))

        fake_dll = _FakeDll(on_destroy=on_destroy)
        fake_native = _FakeNative(fake_dll)

        with mock.patch.object(client_mod, "_native", fake_native):
            gc_was_enabled = gc.isenabled()
            gc.disable()
            try:
                client = HexlmClient(_sample_config())
                client.on_message = lambda _m: None
                client.on_session_end = lambda _e: None
                state_holder.append(client._state)
                self.assertEqual(client.device_id, "dev-1")
                self.assertTrue(client._finalizer.atexit)
                self.assertEqual(len(client._state.callbacks), 6)

                ref = weakref.ref(client)
                # Dropping the only reference must collect immediately by refcount alone
                # (proving no self -> callbacks -> self reference cycle) and run hexlm_destroy.
                del client
                self.assertIsNone(ref())
            finally:
                if gc_was_enabled:
                    gc.enable()

        self.assertEqual(fake_dll.destroyed, [0x1000])
        self.assertEqual(callbacks_count_during_destroy, [6])
        self.assertEqual(len(state_holder[0].callbacks), 0)

    def test_close_is_idempotent_and_detaches_finalizer(self) -> None:
        fake_dll = _FakeDll()
        fake_native = _FakeNative(fake_dll)

        with mock.patch.object(client_mod, "_native", fake_native):
            client = HexlmClient(_sample_config())
            self.assertTrue(client._finalizer.alive)
            client.close()
            self.assertFalse(client._finalizer.alive)
            self.assertEqual(fake_dll.destroyed, [0x1000])
            self.assertEqual(len(client._state.callbacks), 0)

            client.close()
            self.assertEqual(fake_dll.destroyed, [0x1000])
            with self.assertRaises(HexlmError) as caught:
                client.resume()
            self.assertEqual(caught.exception.code, "closed")


if __name__ == "__main__":
    unittest.main()
