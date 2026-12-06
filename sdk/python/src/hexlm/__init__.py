"""HexLM terminal SDK for Python: a typed wrapper over the C interface of hexlm.dll.

Build one `HexlmClient` per running instance of the host's software. Every method blocks and
raises `HexlmError` on failure. The protocol message types live in `hexlm.messages`.
"""

from .client import HexlmClient, sdk_version
from .config import ChainStore, Dog, HexlmConfig, SoftDog
from .errors import CERT_PIN_MISMATCH, CertPinMismatchError, HexlmError
from .models import (
    Attestation,
    CodeSent,
    DogInfo,
    Grace,
    HexlmMessage,
    HumanAnswer,
    OAuthPrompt,
    ReleaseManifest,
    SessionEnd,
    SignInOptions,
    TrackedEvent,
    VerifiedRelease,
)

__version__ = "1.0.1"

__all__ = [
    "Attestation",
    "CERT_PIN_MISMATCH",
    "CertPinMismatchError",
    "ChainStore",
    "CodeSent",
    "Dog",
    "DogInfo",
    "Grace",
    "HexlmClient",
    "HexlmConfig",
    "HexlmError",
    "HexlmMessage",
    "HumanAnswer",
    "OAuthPrompt",
    "ReleaseManifest",
    "SessionEnd",
    "SignInOptions",
    "SoftDog",
    "TrackedEvent",
    "VerifiedRelease",
    "sdk_version",
]
