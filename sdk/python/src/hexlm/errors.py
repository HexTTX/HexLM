"""The one exception hierarchy every SDK call raises."""

from __future__ import annotations

import json
from typing import Any

from .messages import RejectPayload, Status
from ._wire import read_enum

# Negative SDK return codes from hexlm.h; positive return codes are server Status values (1-255).
OK = 0
INVALID_ARGUMENT = -1
SIGN_IN_REQUIRED = -2
NOT_SIGNED_IN = -3
CLOSED = -4
NETWORK = -5
NOT_FRAME = -6
BAD_RESPONSE = -7
CANCELLED = -8
SYSTEM = -9
TRANSFER_REFUSED = -10
RELEASE_REJECTED = -11
EVENT_INVALID = -12
CERT_PIN_MISMATCH = -17

_RETURN_CODE_NAMES: dict[int, str] = {
    OK: "ok",
    INVALID_ARGUMENT: "invalid_argument",
    SIGN_IN_REQUIRED: "sign_in_required",
    NOT_SIGNED_IN: "not_signed_in",
    CLOSED: "closed",
    NETWORK: "network",
    NOT_FRAME: "not_frame",
    BAD_RESPONSE: "bad_response",
    CANCELLED: "cancelled",
    SYSTEM: "system",
    TRANSFER_REFUSED: "transfer_refused",
    RELEASE_REJECTED: "release_rejected",
    EVENT_INVALID: "event_invalid",
    CERT_PIN_MISMATCH: "cert_pin_mismatch",
}


class HexlmError(Exception):
    """Why a call failed, as the C interface reports it.

    A server refusal has `code` "refused" (or "human_check" for status 66) and a `status`; the
    SDK's own failures have the names of hexlm.h ("network", "sign_in_required",
    "cert_pin_mismatch", ...).

    Attributes:
        return_code: What the C interface returned: the server's status (1-255) for a refusal,
            a negative SDK error otherwise.
        status: The server's status when known; also set on "sign_in_required" caused by 23.
        category: The status range: auth_session, biz_logic, rate_risk and the like.
        reject: What the server sent with a refusal; unauthenticated, so advisory only.
        http_status: For "transfer_refused", the transfer endpoint's HTTP status.
        retry_after_ms: For "transfer_refused", how long to wait before trying again.
    """

    def __init__(
        self,
        code: str,
        return_code: int,
        detail: str = "",
        *,
        status: Status | int | None = None,
        category: str = "",
        reject: RejectPayload | None = None,
        http_status: int = 0,
        retry_after_ms: int = 0,
    ) -> None:
        self.code = code
        self.return_code = return_code
        self.detail = detail
        self.status = status
        self.category = category
        self.reject = reject
        self.http_status = http_status
        self.retry_after_ms = retry_after_ms
        super().__init__(self._describe())

    def _describe(self) -> str:
        text = self.code
        if self.status is not None:
            name = self.status.name if isinstance(self.status, Status) else "unknown"
            text += f" ({int(self.status)} {name})"
        return f"{text}: {self.detail}" if self.detail else text

    @classmethod
    def from_json(cls, return_code: int, text: str | None) -> HexlmError:
        """Builds the error from the C interface's error object, tolerating a damaged one."""
        fallback = _RETURN_CODE_NAMES.get(return_code, "system")
        try:
            v: Any = json.loads(text) if text else None
        except ValueError:
            v = None
        if not isinstance(v, dict):
            target = (
                CertPinMismatchError
                if cls is HexlmError and return_code == CERT_PIN_MISMATCH
                else cls
            )
            return target(fallback, return_code, "the SDK returned no error object")

        def text_of(key: str) -> str:
            x = v.get(key)
            return x if isinstance(x, str) else ""

        def int_of(key: str) -> int:
            x = v.get(key)
            return x if isinstance(x, int) and not isinstance(x, bool) else 0

        status: Status | int | None = None
        if "status" in v:
            try:
                status = read_enum(Status, v["status"])
            except ValueError:
                status = None
        reject: RejectPayload | None = None
        if isinstance(v.get("reject"), dict):
            try:
                reject = RejectPayload.from_json(v["reject"])
            except ValueError:
                reject = None
        err_code = text_of("code") or fallback
        target = (
            CertPinMismatchError
            if cls is HexlmError and (return_code == CERT_PIN_MISMATCH or err_code == "cert_pin_mismatch")
            else cls
        )
        return target(
            err_code,
            return_code,
            text_of("detail"),
            status=status,
            category=text_of("category"),
            reject=reject,
            http_status=int_of("http_status"),
            retry_after_ms=int_of("retry_after_ms"),
        )


class CertPinMismatchError(HexlmError):
    """Raised in strict pinning mode when no certificate in the server chain matches `cert_pins`."""

    def __init__(
        self,
        code: str = "cert_pin_mismatch",
        return_code: int = CERT_PIN_MISMATCH,
        detail: str = "",
        *,
        status: Status | int | None = None,
        category: str = "",
        reject: RejectPayload | None = None,
        http_status: int = 0,
        retry_after_ms: int = 0,
    ) -> None:
        super().__init__(
            code,
            return_code,
            detail,
            status=status,
            category=category,
            reject=reject,
            http_status=http_status,
            retry_after_ms=retry_after_ms,
        )
