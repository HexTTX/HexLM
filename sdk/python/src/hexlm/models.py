"""Values the client takes and returns besides the protocol messages."""

from __future__ import annotations

from dataclasses import dataclass, field

from .messages import EntitlementLease, MsgPriority, RejectPayload, Status


@dataclass(frozen=True)
class SignInOptions:
    """What any sign-in may add to its identity.

    Attributes:
        rebind_confirm: Consent to take the oldest device's slot when the device quota is full;
            ask the user first, after a sign-in failed with 30.
        rebind_code: A rebind card, which also confirms the switch.
        device_label: Names the device for the console; empty uses the system's name and
            app_version.
        invite_code: Whose invitation a new identity came through; read only when the sign-in
            creates one.
    """

    rebind_confirm: bool = False
    rebind_code: str = ""
    device_label: str = ""
    invite_code: str = ""


@dataclass(frozen=True)
class HumanAnswer:
    """The answer to the picture check: its ID and what the user read in the picture."""

    id: str
    text: str


@dataclass(frozen=True)
class CodeSent:
    """A code is on its way. `retry_after_ms` is the earliest time to ask again, Unix ms."""

    retry_after_ms: int
    agreement_url: str


@dataclass(frozen=True)
class OAuthPrompt:
    """What the host shows while a third-party sign-in waits for the user.

    Enterprise single sign-on (`browser`) opens in the system browser; the personal providers
    show a QR code in an embedded page.
    """

    provider_id: str
    url: str
    browser: bool
    agreement_url: str


@dataclass(frozen=True)
class HexlmMessage:
    """A message the server held for the identity, for the host to show.

    `style_id` 0 is plain text and unknown values fall back to it; `record_id` names the
    enforcement record an enforcement notice is about, for an appeal.
    """

    id: str
    style_id: int
    content: str
    priority: MsgPriority | int
    record_id: str


@dataclass(frozen=True)
class SessionEnd:
    """Why the session is gone.

    `status` is 20 revoked version, 21 gate closed, 29 kicked, 62 frozen, 67 dropped by risk
    control, or 23 when the chain cannot be rebuilt; on 20 `reject` names the build to move to.
    """

    status: Status | int
    reject: RejectPayload | None
    sign_in_required: bool


@dataclass(frozen=True)
class Grace:
    """Whether the identity may keep working while the server cannot be reached.

    `until_ms` is when the window closes on the local clock (0 without one); `rolled_back`
    means the clock went back or stood still, which uses the window up.
    """

    allowed: bool
    until_ms: int
    rolled_back: bool


@dataclass
class TrackedEvent:
    """One thing the host reports through telemetry; `at_ms` 0 means now."""

    type: str
    feat_code: str = ""
    at_ms: int = 0
    extra: dict[str, str] = field(default_factory=dict)


@dataclass(frozen=True)
class ReleaseManifest:
    """The signed manifest of an upgrade package; `min_version_code` 0 means any."""

    software_id: str
    version_id: str
    version_number: str
    version_code: int
    platform: str
    download_url: str
    size_bytes: int
    sha256: str
    min_version_code: int
    format: str = ""


@dataclass(frozen=True)
class VerifiedRelease:
    """An upgrade whose signed manifest passed every check.

    `title` and `notes` are only trustworthy when the offer came with a session or a bootstrap.
    """

    manifest: ReleaseManifest
    title: str
    notes: str


@dataclass(frozen=True)
class DogInfo:
    """The hardware key the client signs with; `public_key` in hex is what the owner registers."""

    key_ver: str
    public_key: str


@dataclass(frozen=True)
class Attestation:
    """A verified server-signed entitlement lease and its parsed claims.

    Returned by `HexlmClient.attest` or read from local cache via `HexlmClient.latest_lease`.
    """

    lease: bytes
    lease_sig: bytes
    claims: EntitlementLease
