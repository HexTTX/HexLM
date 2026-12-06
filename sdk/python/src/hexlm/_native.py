"""ctypes binding of hexlm.dll, which ships inside this package beside this file."""

from __future__ import annotations

import ctypes
import hashlib
import hmac
import os
import threading
from ctypes import POINTER, c_char_p, c_int, c_size_t, c_uint8, c_void_p

DLL_PATH = os.path.join(os.path.dirname(os.path.abspath(__file__)), "hexlm.dll")

# Restrict DLL and dependency search to the DLL's own directory and System32 so CWD/PATH
# planting cannot hijack hexlm.dll or its transitive imports.
LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR = 0x00000100
LOAD_LIBRARY_SEARCH_SYSTEM32 = 0x00000800
WIN_DLL_LOAD_FLAGS = LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR | LOAD_LIBRARY_SEARCH_SYSTEM32

# Every export and callback is __stdcall on x86; on x64 there is one convention. WINFUNCTYPE
# only exists on Windows, which is the only platform the wheels are built for.
_FUNCTYPE = getattr(ctypes, "WINFUNCTYPE", ctypes.CFUNCTYPE)

EVENT_FN = _FUNCTYPE(None, c_void_p, c_char_p)
CONFIRM_FN = _FUNCTYPE(c_int, c_void_p, c_char_p)
DOG_SIGN_FN = _FUNCTYPE(c_int, c_void_p, POINTER(c_uint8), c_size_t, POINTER(c_uint8))
STORE_LOAD_FN = _FUNCTYPE(c_int, c_void_p, POINTER(c_uint8), c_size_t, POINTER(c_size_t))
STORE_SAVE_FN = _FUNCTYPE(c_int, c_void_p, POINTER(c_uint8), c_size_t)
STORE_DELETE_FN = _FUNCTYPE(c_int, c_void_p)


class Hooks(ctypes.Structure):
    """hexlm_hooks as hexlm.h lays it out; unset callbacks stay NULL."""

    _fields_ = [
        ("user", c_void_p),
        ("on_event", EVENT_FN),
        ("on_confirm", CONFIRM_FN),
        ("dog_sign", DOG_SIGN_FN),
        ("store_load", STORE_LOAD_FN),
        ("store_save", STORE_SAVE_FN),
        ("store_delete", STORE_DELETE_FN),
    ]


_lock = threading.Lock()
_dll: ctypes.WinDLL | None = None
_expected_sha256: str | None = None


def _normalize_sha256(digest: str) -> str:
    normalized = digest.strip().replace("-", "").replace(" ", "").lower()
    if len(normalized) != 64 or any(c not in "0123456789abcdef" for c in normalized):
        raise ValueError("expected_sha256 must be a 64-character hex SHA-256 digest")
    return normalized


def set_expected_sha256(digest: str | None) -> None:
    """Configures an optional hex SHA-256 digest verified against hexlm.dll before loading."""
    global _expected_sha256
    with _lock:
        _expected_sha256 = None if digest is None else _normalize_sha256(digest)


def _verify_dll_sha256(path: str, expected_sha256: str) -> None:
    want = _normalize_sha256(expected_sha256)
    hasher = hashlib.sha256()
    with open(path, "rb") as f:
        while chunk := f.read(65536):
            hasher.update(chunk)
    actual = hasher.hexdigest()
    if not hmac.compare_digest(actual, want):
        raise OSError(f"hexlm.dll SHA-256 mismatch: expected {want}, got {actual}")


def dll(expected_sha256: str | None = None) -> ctypes.WinDLL:
    """Loads hexlm.dll once by its full path and declares the five exports.

    Args:
        expected_sha256: Optional hex SHA-256 digest verified before loading the DLL.
            If omitted, uses the digest configured via set_expected_sha256() when set.

    Raises:
        OSError: The DLL is missing, fails integrity verification, is of the wrong bitness,
            or this is not Windows.
    """
    global _dll
    with _lock:
        want = expected_sha256 if expected_sha256 is not None else _expected_sha256
        if _dll is None:
            if not hasattr(ctypes, "WinDLL"):
                raise OSError("hexlm.dll needs Windows")
            if want is not None:
                _verify_dll_sha256(DLL_PATH, want)
            lib = ctypes.WinDLL(DLL_PATH, winmode=WIN_DLL_LOAD_FLAGS)
            lib.hexlm_version.argtypes = []
            lib.hexlm_version.restype = c_char_p
            lib.hexlm_create.argtypes = [
                c_char_p, POINTER(Hooks), POINTER(c_void_p), POINTER(c_void_p)
            ]
            lib.hexlm_create.restype = c_int
            lib.hexlm_call.argtypes = [c_void_p, c_char_p, c_char_p, POINTER(c_void_p)]
            lib.hexlm_call.restype = c_int
            lib.hexlm_destroy.argtypes = [c_void_p]
            lib.hexlm_destroy.restype = None
            lib.hexlm_free.argtypes = [c_void_p]
            lib.hexlm_free.restype = None
            _dll = lib
        elif want is not None:
            _verify_dll_sha256(DLL_PATH, want)
        return _dll


def take_string(text: c_void_p) -> str | None:
    """Reads and frees a string the SDK allocated; None for NULL."""
    if not text.value:
        return None
    try:
        return ctypes.string_at(text.value).decode("utf-8")
    finally:
        dll().hexlm_free(text)
