"""ctypes binding of hexlm.dll, which ships inside this package beside this file."""

from __future__ import annotations

import ctypes
import os
import threading
from ctypes import POINTER, c_char_p, c_int, c_size_t, c_uint8, c_void_p

DLL_PATH = os.path.join(os.path.dirname(os.path.abspath(__file__)), "hexlm.dll")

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


def dll() -> ctypes.WinDLL:
    """Loads hexlm.dll once by its full path and declares the five exports.

    Raises:
        OSError: The DLL is missing, of the wrong bitness, or this is not Windows.
    """
    global _dll
    with _lock:
        if _dll is None:
            if not hasattr(ctypes, "WinDLL"):
                raise OSError("hexlm.dll needs Windows")
            lib = ctypes.WinDLL(DLL_PATH)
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
        return _dll


def take_string(text: c_void_p) -> str | None:
    """Reads and frees a string the SDK allocated; None for NULL."""
    if not text.value:
        return None
    try:
        return ctypes.string_at(text.value).decode("utf-8")
    finally:
        dll().hexlm_free(text)
