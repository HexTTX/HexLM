from dataclasses import dataclass, field
from typing import Optional, Callable


@dataclass
class XlmConfig:
    base_url: str = ""
    app_id: str = ""
    device_id: str = ""
    device_info: str = ""
    timeout_ms: int = 10000
    encryption_mode: str = ""
    client_version: str = ""
    sign_key: str = ""
    version_key: str = ""
    consult_key: str = ""


class XlmResult:
    OK = 0
    ERROR_INVALID_ARGUMENT = 1
    ERROR_HTTP = 2
    ERROR_JSON = 3
    ERROR_API = 4
    ERROR_STATE = 5
    ERROR_INTERNAL = 100


@dataclass
class LoginRequest:
    username: str = ""
    password: str = ""


@dataclass
class Balance:
    balance_time: int = 0
    balance_points: int = 0
    heartbeat_interval: int = 0


@dataclass
class HeartbeatStatus:
    server_time: int = 0
    session_status: str = ""
    next_heartbeat: int = 0


@dataclass
class AuthorizeRequest:
    action: str = ""
    feature_code: str = ""
    quantity: int = 1
    reason: str = ""


@dataclass
class AccessDecision:
    allowed: bool = False
    reason: str = ""
    message: str = ""
    action: str = ""
    billing_mode: str = ""
    balance_time: int = 0
    balance_points: int = 0
    session_status: str = ""
    feature_code: str = ""
    quantity: int = 1
    server_time: int = 0


@dataclass
class RegisterRequest:
    username: str = ""
    password: str = ""
    email: str = ""
    phone: str = ""
    verification_code: str = ""
    device_id: str = ""
    device_info: str = ""
    client_version: str = ""


@dataclass
class ChangePasswordRequest:
    username: str = ""
    old_password: str = ""
    new_password: str = ""
    email_or_phone: str = ""
    verification_code: str = ""
    device_id: str = ""
    device_info: str = ""
    client_version: str = ""


@dataclass
class ResetRequestInput:
    username: str = ""


@dataclass
class VerifyResetInput:
    username: str = ""
    method: str = ""
    code: str = ""
    answer1: str = ""
    answer2: str = ""
    device_id: str = ""
    card_code: str = ""


@dataclass
class SetPasswordInput:
    username: str = ""
    reset_token: str = ""
    new_password: str = ""


@dataclass
class ErrorInfo:
    result: int = 0
    http_status: int = 0
    api_code: int = 0
    category: str = ""
    message: str = ""


@dataclass
class CloudEntry:
    key: str = ""
    size: int = 0
    updated_at: int = 0
