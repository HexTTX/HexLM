"""Strict readers for the JSON values of the C interface, used by the generated messages."""

from __future__ import annotations

import base64
import binascii
import enum
import re
from typing import Any, TypeVar

TEnum = TypeVar("TEnum", bound=enum.IntEnum)

INT32 = (-(2**31), 2**31 - 1)
UINT32 = (0, 2**32 - 1)
INT64 = (-(2**63), 2**63 - 1)
UINT64 = (0, 2**64 - 1)

_INTEGER = re.compile(r"-?(0|[1-9][0-9]*)")


def read_object(v: Any) -> dict[str, Any]:
    if not isinstance(v, dict):
        raise ValueError(f"expected an object, got {type(v).__name__}")
    return v


def read_array(v: Any) -> list[Any]:
    if not isinstance(v, list):
        raise ValueError(f"expected an array, got {type(v).__name__}")
    return v


def read_bool(v: Any) -> bool:
    if not isinstance(v, bool):
        raise ValueError(f"expected a bool, got {type(v).__name__}")
    return v


def read_str(v: Any) -> str:
    if not isinstance(v, str):
        raise ValueError(f"expected a string, got {type(v).__name__}")
    return v


def read_int(v: Any, bounds: tuple[int, int]) -> int:
    """Reads an integer, or a string holding one as the Protobuf JSON form writes 64-bit values.

    Fractions, exponents, bools and values outside `bounds` fail.
    """
    if isinstance(v, bool):
        raise ValueError("expected an integer, got bool")
    if isinstance(v, str):
        if not _INTEGER.fullmatch(v):
            raise ValueError(f"expected an integer, got {v!r}")
        v = int(v)
    if not isinstance(v, int):
        raise ValueError(f"expected an integer, got {type(v).__name__}")
    low, high = bounds
    if not low <= v <= high:
        raise ValueError(f"{v} is out of range")
    return v


def read_bytes(v: Any) -> bytes:
    """Reads standard padded base64."""
    text = read_str(v)
    if len(text) % 4:
        raise ValueError("base64 is not padded")
    try:
        return base64.b64decode(text, validate=True)
    except binascii.Error as e:
        raise ValueError(f"bad base64: {e}") from None


def read_enum(kind: type[TEnum], v: Any) -> TEnum | int:
    """Reads an enum value; one this build does not name stays a plain int."""
    n = read_int(v, INT32)
    try:
        return kind(n)
    except ValueError:
        return n


def write_bytes(data: bytes) -> str:
    return base64.b64encode(data).decode("ascii")
