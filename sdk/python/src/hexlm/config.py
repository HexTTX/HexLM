"""What a host fills in to build its client, and the hooks it may supply."""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Protocol


class Dog(Protocol):
    """A hardware key that signs through the host.

    Called on SDK threads; implementations must be thread-safe.
    """

    @property
    def key_ver(self) -> str:
        """ed25519, p256 or sm2."""
        ...

    @property
    def public_key(self) -> str:
        """The public key as the dog encodes it, in hex."""
        ...

    def sign(self, message: bytes) -> bytes | None:
        """Returns the 64-byte signature, or None when the dog refuses or is gone."""
        ...


class ChainStore(Protocol):
    """Keeps the device chain between runs, in the clear.

    Called only while the SDK holds its instance lock, so implementations need no locking of
    their own. An exception fails the SDK call that needed the store.
    """

    def load(self) -> bytes | None:
        """Returns what was saved, or None when nothing is stored."""
        ...

    def save(self, data: bytes) -> None: ...

    def delete(self) -> None:
        """Removes what was saved; removing nothing is not an error."""
        ...


@dataclass(frozen=True)
class SoftDog:
    """A hardware key in software, for development.

    ed25519 from an optional 32-byte seed, or a random p256.
    """

    key_ver: str
    seed: bytes | None = None


@dataclass
class HexlmConfig:
    """The IDs and keys come from the version row in the console and are fixed for a build.

    Attributes:
        server_url: Where the server listens, such as https://lm.example.com; /term is appended.
        software_id: The software line as the console shows it; hyphens are dropped.
        version_key: The version's public key string, hlmv1: followed by base64.
        app_version: This build's version as people read it; part of the default device name.
        platform: all, windows, macos, linux, android or ios, as the server names platforms; an
            upgrade must name the same platform (or "all") and a larger version_code.
        code_sign_key: The line's code signing public key, standard base64 of 32 bytes, which
            every upgrade manifest must be signed with. None turns upgrade checks off.
        sso: The ProviderID of each enterprise single sign-on mapped to its authorization
            endpoint.
        cert_pins: The expected server certificates, each the SHA-256 hash of a certificate's
            SubjectPublicKeyInfo in standard base64, with or without "sha256/". An https
            connection passes when any certificate of the server's chain matches any pin, so pin
            the edge certificate's key or an intermediate CA rather than an often renewed leaf.
            In "strict" mode (the default when `cert_pins` is non-empty), a mismatch aborts the
            TLS request before any protocol bytes are sent (`CertPinMismatchError`). In "report"
            mode, the next sign-in reports the leaf's pin and the line's pin policy decides.
            Ordinary certificate validation applies either way; empty checks nothing. A malformed
            entry fails client creation.
        device_id: Overrides the device identifier the SDK derives from the machine.
        store_dir: Where the default chain store lives; None uses %LOCALAPPDATA%\\HexLM\\<line>.
        store: Keeps the device chain instead of the SDK's DPAPI-sealed file.
        dog: A hardware key that signs through the host; the SDK signs in again with it on its
            own when the chain is gone.
        soft_dog: Ignored when `dog` is set.
        start_jitter: Seconds of random wait before the first bootstrap after start; None means
            3, zero or less means none.
        call_timeout: The longest a call runs in the SDK, in seconds.
        oauth_timeout: The longest a third-party sign-in waits for the user to scan and confirm.
        transfer_timeout: The longest a hosted file or package transfer runs.
        pin_mode: Certificate pin enforcement mode: "strict" (default when `cert_pins` is
            non-empty) or "report".
        allow_insecure_http: Allows plain http:// in `server_url` for non-loopback hosts.
            Loopback hosts (localhost, 127.0.0.1, ::1) are always allowed.
        allow_unauthenticated_rejects: Allows legacy unauthenticated server rejections to
            trigger session-ending or chain-clearing actions.
        isolate_session: Uses a purely process-local session area without creating Windows
            named IPC objects shared across instances of the same software line.
    """

    server_url: str
    software_id: str
    version_id: str
    version_key: str
    app_version: str = ""
    platform: str = ""
    version_code: int = 0
    code_sign_key: str | None = None
    sso: dict[str, str] = field(default_factory=dict)
    cert_pins: list[str] = field(default_factory=list)
    device_id: str | None = None
    store_dir: str | None = None
    store: ChainStore | None = None
    dog: Dog | None = None
    soft_dog: SoftDog | None = None
    start_jitter: float | None = None
    call_timeout: float = 60.0
    oauth_timeout: float = 300.0
    transfer_timeout: float = 300.0
    pin_mode: str = ""
    allow_insecure_http: bool = False
    allow_unauthenticated_rejects: bool = False
    isolate_session: bool = False
