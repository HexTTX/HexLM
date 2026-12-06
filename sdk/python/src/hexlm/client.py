"""The client a host builds once per software line and instance."""

from __future__ import annotations

import ctypes
import json
import os
import threading
import weakref
from collections.abc import Callable, Iterable, Mapping
from typing import Any, TypeVar

from . import _native
from ._wire import INT64, UINT64, read_bytes, read_enum, read_int, write_bytes
from .config import HexlmConfig
from .errors import BAD_RESPONSE, CLOSED, SYSTEM, HexlmError
from .messages import (
    AppealSubmitReq,
    AppealSubmitResp,
    BuyInAppReq,
    BuyInAppResp,
    ChangePassReq,
    CoinSpendReq,
    CredFetchReq,
    CredStoreReq,
    DailyResult,
    DataDeleteReq,
    DataListReq,
    DataListResp,
    EntitlementLease,
    FuncTicketReq,
    FuncTicketResp,
    IdentityPlain,
    InviteInfoReq,
    InviteInfoResp,
    LinkFetchReq,
    MsgPriority,
    OAuthBindingInfo,
    OAuthListReq,
    OAuthUnbindReq,
    OrderStateReq,
    OrderStateResp,
    PriceListReq,
    PriceListResp,
    PromoOptOutReq,
    RedeemReq,
    RejectPayload,
    ReleaseCheckReq,
    ReleaseOffer,
    RightsSnapshot,
    Status,
    UnfreezeReq,
    VarDeleteReq,
    VarFetchReq,
    VarStoreReq,
)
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

T = TypeVar("T")


def sdk_version() -> str:
    """The version of hexlm.dll, shared by the HexLM SDKs of a release; empty if it cannot load."""
    try:
        raw = _native.dll().hexlm_version()
    except OSError:
        return ""
    return raw.decode("utf-8") if raw else ""


class _NativeState:
    """Owns the native client handle and ctypes callbacks separately from HexlmClient.

    Keeping callback objects here with weakref trampolines breaks the self -> callbacks -> self
    reference cycle, while passing this state to weakref.finalize keeps the trampolines alive
    until hexlm_destroy finishes even if the caller never calls close().
    """

    def __init__(self, callbacks: list[Any], destroy: Callable[[Any], None]) -> None:
        self.cond = threading.Condition()
        self.in_flight = 0
        self.closed = False
        self.handle = ctypes.c_void_p()
        self.callbacks = callbacks
        self._destroy = destroy
        self._destroy_lock = threading.Lock()

    def close(self) -> None:
        with self._destroy_lock:
            with self.cond:
                if self.closed:
                    return
                self.closed = True
                while self.in_flight:
                    self.cond.wait()
                handle, self.handle = self.handle, ctypes.c_void_p()
            try:
                if handle.value:
                    self._destroy(handle)
            finally:
                # Drop ctypes trampolines only after hexlm_destroy has joined SDK threads.
                self.callbacks.clear()


class HexlmClient:
    """One instance of the host's software talking to the HexLM server.

    Signs in or resumes the stored device chain, sends requests, and keeps the session alive in
    the background. Every method blocks until hexlm.dll answers and raises HexlmError on
    failure; the GIL is released while it waits.

    Thread Safety:
        All methods are thread-safe and may run concurrently.

    Callbacks:
        `on_message`, `on_session_end`, `on_oauth_prompt` and `confirm_rebind` are called on SDK
        threads or the calling thread, never under an SDK lock; an exception raised in one is
        swallowed. Do not close the client from inside a callback.

    Lifecycle:
        `close` (or leaving a `with` block) waits for calls still in flight, closes the instance
        and frees it. The last instance to close ends the session on the server; the chain stays
        for the next resume.
    """

    def __init__(self, config: HexlmConfig) -> None:
        """Checks the config, opens the session area shared by every instance of the line on
        this Windows logon, and counts this instance in.

        Raises:
            HexlmError: "invalid_argument" for a bad config, "system" when hexlm.dll cannot load.
        """
        self._config = config
        self.on_message: Callable[[HexlmMessage], None] | None = None
        self.on_session_end: Callable[[SessionEnd], None] | None = None
        self.on_oauth_prompt: Callable[[OAuthPrompt], None] | None = None
        self.confirm_rebind: Callable[[], bool] | None = None

        # Trampolines hold only a weakref to self to avoid a reference cycle, while _NativeState
        # roots the ctypes callback objects until hexlm_destroy returns.
        self_ref = weakref.ref(self)
        callbacks: list[Any] = []
        hooks = _native.Hooks()

        def keep(cb: T) -> T:
            callbacks.append(cb)
            return cb

        def on_event(user: int | None, event_json: bytes | None) -> None:
            client = self_ref()
            if client is not None:
                client._on_event(user, event_json)

        def on_confirm(user: int | None, question_json: bytes | None) -> int:
            client = self_ref()
            return client._on_confirm(user, question_json) if client is not None else 0

        hooks.on_event = keep(_native.EVENT_FN(on_event))
        hooks.on_confirm = keep(_native.CONFIRM_FN(on_confirm))
        if config.dog is not None:
            def on_dog_sign(user: int | None, message: Any, length: int, signature: Any) -> int:
                client = self_ref()
                return (
                    client._on_dog_sign(user, message, length, signature)
                    if client is not None else 0
                )

            hooks.dog_sign = keep(_native.DOG_SIGN_FN(on_dog_sign))
        if config.store is not None:
            def on_store_load(user: int | None, buffer: Any, capacity: int, length: Any) -> int:
                client = self_ref()
                return (
                    client._on_store_load(user, buffer, capacity, length)
                    if client is not None else -1
                )

            def on_store_save(user: int | None, data: Any, length: int) -> int:
                client = self_ref()
                return (
                    client._on_store_save(user, data, length)
                    if client is not None else -1
                )

            def on_store_delete(user: int | None) -> int:
                client = self_ref()
                return client._on_store_delete(user) if client is not None else -1

            hooks.store_load = keep(_native.STORE_LOAD_FN(on_store_load))
            hooks.store_save = keep(_native.STORE_SAVE_FN(on_store_save))
            hooks.store_delete = keep(_native.STORE_DELETE_FN(on_store_delete))
        try:
            lib = _native.dll()
        except OSError as e:
            callbacks.clear()
            raise HexlmError("system", SYSTEM, f"hexlm.dll cannot be loaded: {e}") from None
        state = _NativeState(callbacks, lib.hexlm_destroy)
        error = ctypes.c_void_p()
        code = lib.hexlm_create(
            _dumps(_config_json(config)), ctypes.byref(hooks), ctypes.byref(state.handle),
            ctypes.byref(error),
        )
        error_text = _native.take_string(error)
        if code != 0:
            state.callbacks.clear()
            raise HexlmError.from_json(code, error_text)
        self._state = state
        # weakref.finalize also registers with atexit by default, covering both GC and shutdown.
        self._finalizer = weakref.finalize(self, state.close)
        try:
            self._device_id = str(self._call("device_id", {}).get("device_id", ""))
        except HexlmError:
            self.close()
            raise

    def __enter__(self) -> HexlmClient:
        return self

    def __exit__(self, *exc: object) -> None:
        self.close()

    @property
    def device_id(self) -> str:
        """The identifier this client sends for the machine."""
        return self._device_id

    def close(self) -> None:
        """Waits for calls in flight, closes this instance after sending its telemetry, frees it.

        Calling it again does nothing.
        """
        self._finalizer.detach()
        self._state.close()

    # Session

    def resume(self) -> None:
        """Joins the session another instance holds, or rebuilds one from the stored chain.

        Raises:
            HexlmError: "sign_in_required" means show the sign-in.
        """
        self._call("resume", {})

    def sign_out(self) -> None:
        """Ends the session for every instance and forgets the chain on this machine."""
        self._call("sign_out", {})

    def offline(self) -> Grace:
        """The three offline grace rules applied to the stored chain.

        Only hardware key identities get a window.
        """
        v = self._call("offline", {})
        return Grace(
            allowed=v.get("allowed") is True,
            until_ms=_int_or_zero(v.get("until_ms")),
            rolled_back=v.get("rolled_back") is True,
        )

    def check_messages(self) -> None:
        """Takes the messages the server holds now, calling `on_message` for each."""
        self._call("check_messages", {})

    def rights(self) -> RightsSnapshot | None:
        """The last entitlement snapshot the server sent, for display only; None before any."""
        v = self._call("rights", {})
        return RightsSnapshot.from_json(v) if v else None

    def offered_release(self) -> ReleaseOffer | None:
        """The newest build the server offered at the last bootstrap, or None."""
        v = self._call("release_offer", {})
        return ReleaseOffer.from_json(v) if v else None

    def dog(self) -> DogInfo | None:
        """The hardware key this client signs with, or None."""
        v = self._call("dog", {})
        if not isinstance(v, dict) or not v:
            return None
        return DogInfo(key_ver=str(v.get("key_ver", "")), public_key=str(v.get("public_key", "")))

    def latest_lease(self) -> Attestation | None:
        """The latest verified server-signed entitlement lease from sign-in, resume, or `attest`."""
        v = self._call("lease", {})
        if not isinstance(v, dict) or not v:
            return None
        return _parse_attestation(v, "lease")

    def attest(self, host_nonce: bytes = b"", timeout_ms: int | None = None) -> Attestation:
        """Requests a fresh server-signed entitlement lease bound to `host_nonce`.

        Verifies the Ed25519 signature and lease claims against this build's version key and
        caches the result so `latest_lease()` reflects it.
        """
        request: dict[str, Any] = {}
        if host_nonce:
            request["nonce"] = write_bytes(host_nonce)
        if timeout_ms is not None:
            request["timeout_ms"] = max(1, int(timeout_ms))
        v = self._call("attest", request)
        return _parse_attestation(v, "attest")

    def verify_lease(
        self,
        lease: bytes,
        lease_sig: bytes,
        expected_nonce: bytes | None = None,
    ) -> EntitlementLease:
        """Verifies a raw server-signed EntitlementLease and signature against this version key.

        Checks the Ed25519 signature, software_id, version_id, expiry, and `expected_nonce` when
        provided (pass None to skip nonce comparison).

        Raises:
            HexlmError: "bad_response" when the signature, payload, claims, nonce, or expiry fail.
        """
        request: dict[str, Any] = {
            "lease": write_bytes(lease),
            "lease_sig": write_bytes(lease_sig),
        }
        if expected_nonce is not None:
            request["nonce"] = write_bytes(expected_nonce)
        v = self._call("verify_lease", request)
        if not isinstance(v, dict) or v.get("valid") is not True:
            raise HexlmError("bad_response", BAD_RESPONSE, "verify_lease did not confirm validity")
        try:
            return EntitlementLease.from_json(v.get("parsed"))
        except ValueError as e:
            raise HexlmError(
                "bad_response", BAD_RESPONSE, f"verify_lease returned an invalid lease: {e}"
            ) from None

    # Sign-in

    def sign_in(self, identity: IdentityPlain) -> None:
        """Opens a new device chain with a raw identity; the methods below build it per mode.

        Raises:
            HexlmError: A refusal carries what comes next in `reject`.
        """
        self._call("sign_in", {"identity": identity.to_json()})

    def sign_in_account(
        self, user_name: str, password: str, options: SignInOptions | None = None
    ) -> None:
        """Signs in with a user name, an email address or a phone number, and a password."""
        self._call("sign_in_account", _options(options, user_name=user_name, password=password))

    def sign_in_card(self, card: str, options: SignInOptions | None = None) -> None:
        """Signs in with a card; a valid card the server has never seen opens a new identity."""
        self._call("sign_in_card", _options(options, card=card))

    def sign_in_dog(self, options: SignInOptions | None = None) -> None:
        """Signs in with the hardware key of `config.dog` or `config.soft_dog`."""
        self._call("sign_in_dog", _options(options))

    def sign_in_oauth(self, provider_id: str, options: SignInOptions | None = None) -> None:
        """Signs in through wechat, qq, douyin, or an enterprise single sign-on in `config.sso`.

        Calls `on_oauth_prompt` once, then polls until the user authorized, the ticket expired
        (28), the provider refused (33), the identity provider was unreachable (31), or
        `config.oauth_timeout` passed.
        """
        request = _options(options, provider_id=provider_id)
        self._call("sign_in_oauth", request, self._config.oauth_timeout)

    def bind_oauth(self, provider_id: str) -> None:
        """Adds a third-party key to the signed-in identity, polling like `sign_in_oauth`."""
        self._call("bind_oauth", {"provider_id": provider_id}, self._config.oauth_timeout)

    def request_sign_up_code(self, user_name: str, answer: HumanAnswer | None = None) -> CodeSent:
        """Asks for a code to open an account under `user_name`.

        Raises:
            HexlmError: Usually "human_check" first, with the picture in `reject`; answer it
                and call again.
        """
        return self._request_code("request_sign_up_code", user_name, answer)

    def request_recover_code(
        self, user_name: str, answer: HumanAnswer | None = None
    ) -> CodeSent:
        """Asks for a code to set a new password on the account under `user_name`."""
        return self._request_code("request_recover_code", user_name, answer)

    def sign_up(
        self, user_name: str, code: str, password: str, options: SignInOptions | None = None
    ) -> None:
        """Opens the account with the code that was sent and signs it in."""
        request = _options(options, user_name=user_name, code=code, password=password)
        self._call("sign_up", request)

    def recover(
        self, user_name: str, code: str, password: str, options: SignInOptions | None = None
    ) -> None:
        """Sets a new password with the code that was sent and signs in.

        The identity's other sessions end.
        """
        request = _options(options, user_name=user_name, code=code, password=password)
        self._call("recover", request)

    # Actions. Write actions carry an op id across all their retries; pass one kept across
    # restarts to get the first outcome again instead of a second run, or leave it None.

    def redeem(self, card: str, op_id: str | None = None) -> RightsSnapshot | None:
        """Puts a card's entitlement onto the identity and returns the snapshot after it."""
        return self._act("redeem", RedeemReq(card_code=card), op_id).rights_snapshot

    def spend_coins(self, amount: int, op_id: str | None = None) -> int:
        """Takes `amount` off the coin balance and returns the balance left."""
        r = self._act("coin_spend", CoinSpendReq(amount=amount), op_id)
        return r.coin_spend.coin_balance if r.coin_spend else 0

    def change_password(
        self, old_password: str, new_password: str, op_id: str | None = None
    ) -> None:
        request = ChangePassReq(old_pass=old_password, new_pass=new_password)
        self._act("change_pass", request, op_id)

    def set_promo_opt_out(self, opt_out: bool, op_id: str | None = None) -> bool:
        """Turns marketing messages off, or back on, and returns the switch as it stands."""
        r = self._act("promo_opt_out", PromoOptOutReq(opt_out=opt_out), op_id)
        return r.promo_opt_out.promo_opt_out if r.promo_opt_out else False

    def unfreeze(self, op_id: str | None = None) -> int:
        """Ends the running freeze early and returns how much of it went unused, in ms."""
        r = self._act("unfreeze", UnfreezeReq(), op_id)
        return r.unfreeze.unused_ms if r.unfreeze else 0

    def unbind_oauth(self, provider_id: str, native_proof: str, op_id: str | None = None) -> None:
        """Removes a provider's key.

        `native_proof` is the identity's own password or card, showing it can still sign in
        without the key; empty for an identity with neither.
        """
        request = OAuthUnbindReq(provider_id=provider_id, native_proof=native_proof)
        self._act("oauth_unbind", request, op_id)

    def oauth_bindings(self) -> list[OAuthBindingInfo]:
        r = self._act("oauth_list", OAuthListReq())
        return r.oauth_list.bindings if r.oauth_list else []

    def fetch_vars(self, keys: Iterable[str]) -> dict[str, str]:
        """Reads cloud variables; a line key wins over a user key of the same name."""
        r = self._act("var_fetch", VarFetchReq(keys=list(keys)))
        return r.var_fetch.values if r.var_fetch else {}

    def store_var(self, key: str, value: str, op_id: str | None = None) -> None:
        self._act("var_store", VarStoreReq(key=key, value=value), op_id)

    def delete_var(self, key: str, op_id: str | None = None) -> None:
        self._act("var_delete", VarDeleteReq(key=key), op_id)

    def fetch_link(self, key: str) -> str:
        r = self._act("link_fetch", LinkFetchReq(key=key))
        return r.link_fetch.url if r.link_fetch else ""

    def store_cred(self, key: str, fields: Mapping[str, str], op_id: str | None = None) -> None:
        """Keeps a set of credential fields under `key`; empty `fields` delete it."""
        self._act("cred_store", CredStoreReq(key=key, fields=dict(fields)), op_id)

    def fetch_cred(self, key: str) -> dict[str, str]:
        r = self._act("cred_fetch", CredFetchReq(key=key))
        return r.cred_fetch.fields if r.cred_fetch else {}

    def check_release(self) -> ReleaseOffer | None:
        """Asks for the newest build this terminal can install; None when there is none.

        Check the offer with `verify_release` before showing it.
        """
        offer = self._act("release_check", ReleaseCheckReq()).release_check
        return offer if offer is not None and offer.latest_version_id else None

    def price_list(self) -> PriceListResp:
        """Reads what the line sells in the app and the wallets it takes."""
        return self._act("price_list", PriceListReq()).price_list or PriceListResp()

    def buy_in_app(self, request: BuyInAppReq, op_id: str | None = None) -> BuyInAppResp:
        """Opens an order; the pay parameter is what the host shows as a QR code."""
        return self._act("buy_in_app", request, op_id).buy_in_app or BuyInAppResp()

    def order_state(self, purchase_id: str) -> OrderStateResp:
        """Reads an order; the host asks at its own pace while the user pays."""
        r = self._act("order_state", OrderStateReq(purchase_id=purchase_id))
        return r.order_state or OrderStateResp()

    def invite_info(self) -> InviteInfoResp:
        """Reads the identity's invite code and what it brought in."""
        return self._act("invite_info", InviteInfoReq()).invite_info or InviteInfoResp()

    def submit_appeal(self, record_id: str, reason: str) -> AppealSubmitResp:
        """Appeals the record a notice named; sending it again returns the appeal already filed."""
        r = self._act("appeal_submit", AppealSubmitReq(record_id=record_id, reason=reason))
        return r.appeal_submit or AppealSubmitResp()

    def func_ticket(self, function_id: str) -> FuncTicketResp:
        """Gets a short-lived credential to call one of the line's cloud functions directly."""
        r = self._act("func_ticket", FuncTicketReq(function_id=function_id))
        return r.func_ticket or FuncTicketResp()

    def data_list(self) -> DataListResp:
        """Lists the identity's hosted files with its usage and quota."""
        return self._act("data_list", DataListReq()).data_list or DataListResp()

    def data_delete(self, key: str, op_id: str | None = None) -> None:
        self._act("data_delete", DataDeleteReq(key=key), op_id)

    # Telemetry

    def track(self, event: TrackedEvent) -> None:
        """Queues an event without waiting on the network.

        Once 100 events are queued and a session is up, a batch of 100 goes out in the
        background; the rest go out on each heartbeat and at close. The 1000 newest stay in
        memory.

        Raises:
            HexlmError: "event_invalid" for an event the server would refuse.
        """
        self._call("track", {
            "type": event.type,
            "feat_code": event.feat_code,
            "at_ms": event.at_ms,
            "extra": dict(event.extra),
        })

    def flush(self) -> None:
        """Sends every queued event now; a batch that fails goes back to the front of the queue."""
        self._call("flush", {})

    # Hosted files and upgrades

    def upload(self, key: str, data: bytes) -> None:
        """Hosts `data` under `key`, replacing what the key held."""
        request = {"key": key, "data": write_bytes(data)}
        self._call("upload", request, self._config.transfer_timeout)

    def upload_file(self, key: str, path: str | os.PathLike[str]) -> None:
        request = {"key": key, "path": os.path.abspath(path)}
        self._call("upload", request, self._config.transfer_timeout)

    def download(self, key: str) -> bytes:
        v = self._call("download", {"key": key}, self._config.transfer_timeout)
        try:
            return read_bytes(v.get("data"))
        except ValueError:
            raise HexlmError("bad_response", -7, "download returned no data") from None

    def download_to_file(self, key: str, path: str | os.PathLike[str]) -> int:
        """Writes the hosted file under `key` to `path` and returns its size."""
        request = {"key": key, "path": os.path.abspath(path)}
        v = self._call("download", request, self._config.transfer_timeout)
        return _int_or_zero(v.get("size"))

    def verify_release(self, offer: ReleaseOffer) -> VerifiedRelease:
        """Checks an offer before the host shows it.

        The manifest signature against `config.code_sign_key`, then this line, this platform, a
        newer version code, and one this build may install over.

        Raises:
            HexlmError: "release_rejected" names the failed check.
        """
        v = self._call("verify_release", {"offer": offer.to_json()})
        m = v.get("manifest") if isinstance(v.get("manifest"), dict) else {}

        def text(key: str) -> str:
            x = m.get(key)
            return x if isinstance(x, str) else ""

        return VerifiedRelease(
            manifest=ReleaseManifest(
                software_id=text("software_id"),
                version_id=text("version_id"),
                version_number=text("version_number"),
                version_code=_int_or_zero(m.get("version_code")),
                platform=text("platform"),
                download_url=text("download_url"),
                size_bytes=_int_or_zero(m.get("size_bytes")),
                sha256=text("sha256"),
                min_version_code=_int_or_zero(m.get("min_version_code")),
                format=text("format"),
            ),
            title=str(v.get("title", "")),
            notes=str(v.get("notes", "")),
        )

    def download_release(self, offer: ReleaseOffer, path: str | os.PathLike[str]) -> None:
        """Checks the offer again, then fetches its package to `path`.

        It writes beside `path` while hashing and moves the file into place only when size and
        digest match.
        """
        request = {"offer": offer.to_json(), "path": os.path.abspath(path)}
        self._call("download_release", request, self._config.transfer_timeout)

    # Plumbing

    def _request_code(self, method: str, user_name: str, answer: HumanAnswer | None) -> CodeSent:
        request: dict[str, Any] = {"user_name": user_name}
        if answer is not None:
            request["human_id"] = answer.id
            request["human_text"] = answer.text
        v = self._call(method, request)
        return CodeSent(
            retry_after_ms=_int_or_zero(v.get("retry_after_ms")),
            agreement_url=str(v.get("agreement_url", "")),
        )

    def _act(self, method: str, request: Any, op_id: str | None = None) -> DailyResult:
        body: dict[str, Any] = request.to_json()
        if op_id is not None:
            body["op_id"] = op_id
        try:
            return DailyResult.from_json(self._call(method, body))
        except ValueError as e:
            raise HexlmError("bad_response", -7, f"the result is not a DailyResult: {e}") from None

    def _call(self, method: str, request: dict[str, Any], timeout: float | None = None) -> Any:
        """Runs one hexlm_call; ctypes releases the GIL for its duration."""
        if "timeout_ms" not in request:
            seconds = self._config.call_timeout if timeout is None else timeout
            request["timeout_ms"] = max(1, int(seconds * 1000))
        state = self._state
        with state.cond:
            if state.closed or not state.handle.value:
                raise HexlmError("closed", CLOSED, "the client was closed")
            handle = state.handle
            state.in_flight += 1
        try:
            response = ctypes.c_void_p()
            code = _native.dll().hexlm_call(
                handle, method.encode("ascii"), _dumps(request), ctypes.byref(response)
            )
            text = _native.take_string(response)
        finally:
            with state.cond:
                state.in_flight -= 1
                state.cond.notify_all()
        if code != 0:
            raise HexlmError.from_json(code, text)
        try:
            return json.loads(text) if text else None
        except ValueError:
            raise HexlmError("bad_response", -7, "the SDK returned no result") from None

    # Callbacks from hexlm.dll. ctypes would print and drop an exception escaping one; host
    # errors are swallowed here instead so they never reach native code.

    def _on_event(self, user: int | None, event_json: bytes | None) -> None:
        try:
            e = json.loads(event_json.decode("utf-8")) if event_json else None
            if not isinstance(e, dict):
                return
            kind = e.get("type")
            if kind == "message" and self.on_message is not None:
                m = e.get("message") if isinstance(e.get("message"), dict) else {}
                self.on_message(HexlmMessage(
                    id=str(m.get("id", "")),
                    style_id=_int_or_zero(m.get("style_id")),
                    content=str(m.get("content", "")),
                    priority=_enum_or(MsgPriority, m.get("priority"), MsgPriority(0)),
                    record_id=str(m.get("record_id", "")),
                ))
            elif kind == "session_end" and self.on_session_end is not None:
                reject = None
                if isinstance(e.get("reject"), dict):
                    reject = RejectPayload.from_json(e["reject"])
                self.on_session_end(SessionEnd(
                    status=_enum_or(Status, e.get("status"), Status(0)),
                    reject=reject,
                    sign_in_required=e.get("sign_in_required") is True,
                ))
            elif kind == "oauth_prompt" and self.on_oauth_prompt is not None:
                self.on_oauth_prompt(OAuthPrompt(
                    provider_id=str(e.get("provider_id", "")),
                    url=str(e.get("url", "")),
                    browser=e.get("browser") is True,
                    agreement_url=str(e.get("agreement_url", "")),
                ))
        except Exception:  # noqa: BLE001 - a host callback must not take the SDK thread down
            pass

    def _on_confirm(self, user: int | None, question_json: bytes | None) -> int:
        try:
            return 1 if self.confirm_rebind is not None and self.confirm_rebind() else 0
        except Exception:  # noqa: BLE001
            return 0

    def _on_dog_sign(self, user: int | None, message: Any, length: int, signature: Any) -> int:
        try:
            dog = self._config.dog
            sig = dog.sign(ctypes.string_at(message, length)) if dog is not None else None
            if sig is None or len(sig) != 64:
                return 0
            ctypes.memmove(signature, sig, 64)
            return 1
        except Exception:  # noqa: BLE001
            return 0

    def _on_store_load(self, user: int | None, buffer: Any, capacity: int, length: Any) -> int:
        try:
            store = self._config.store
            if store is None:
                return -1
            data = store.load()
            if data is None:
                return 1
            length[0] = len(data)
            if buffer and capacity >= len(data):
                ctypes.memmove(buffer, data, len(data))
            return 0
        except Exception:  # noqa: BLE001
            return -1

    def _on_store_save(self, user: int | None, data: Any, length: int) -> int:
        try:
            store = self._config.store
            if store is None:
                return -1
            store.save(ctypes.string_at(data, length))
            return 0
        except Exception:  # noqa: BLE001
            return -1

    def _on_store_delete(self, user: int | None) -> int:
        try:
            store = self._config.store
            if store is None:
                return -1
            store.delete()
            return 0
        except Exception:  # noqa: BLE001
            return -1


def _dumps(value: Any) -> bytes:
    return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode("utf-8")


def _int_or_zero(v: Any) -> int:
    """Reads any 64-bit integer the SDK reports, signed or not; 0 for anything else."""
    try:
        return read_int(v, (INT64[0], UINT64[1]))
    except ValueError:
        return 0


def _enum_or(kind: Any, v: Any, default: Any) -> Any:
    try:
        return read_enum(kind, v)
    except ValueError:
        return default


def _options(options: SignInOptions | None, **fields: Any) -> dict[str, Any]:
    request: dict[str, Any] = dict(fields)
    if options is not None:
        request.update(
            rebind_confirm=options.rebind_confirm,
            rebind_code=options.rebind_code,
            device_label=options.device_label,
            invite_code=options.invite_code,
        )
    return request


def _parse_attestation(v: Any, method: str) -> Attestation:
    if not isinstance(v, dict):
        raise HexlmError("bad_response", BAD_RESPONSE, f"{method} returned an invalid payload")
    try:
        lease = read_bytes(v.get("lease"))
        lease_sig = read_bytes(v.get("lease_sig"))
        claims = EntitlementLease.from_json(v.get("parsed"))
    except ValueError as e:
        raise HexlmError("bad_response", BAD_RESPONSE, f"{method} returned an invalid lease: {e}") from None
    return Attestation(lease=lease, lease_sig=lease_sig, claims=claims)


def _config_json(c: HexlmConfig) -> dict[str, Any]:
    v: dict[str, Any] = {
        "server_url": c.server_url,
        "software_id": c.software_id,
        "version_id": c.version_id,
        "version_key": c.version_key,
        "app_version": c.app_version,
        "platform": c.platform,
        "version_code": c.version_code,
        "code_sign_key": c.code_sign_key or "",
        "device_id": c.device_id or "",
        "store_dir": c.store_dir or "",
        "sso": dict(c.sso),
        "cert_pins": list(c.cert_pins),
    }
    if c.pin_mode:
        v["pin_mode"] = c.pin_mode
    if c.allow_insecure_http:
        v["allow_insecure_http"] = True
    if c.allow_unauthenticated_rejects:
        v["allow_unauthenticated_rejects"] = True
    if c.isolate_session:
        v["isolate_session"] = True
    if c.start_jitter is not None:
        # The SDK reads 0 as its default of 3 s and a negative value as none.
        ms = int(c.start_jitter * 1000)
        v["start_jitter_ms"] = ms if ms > 0 else -1
    if c.dog is not None:
        v["dog"] = {"key_ver": c.dog.key_ver, "public_key": c.dog.public_key}
    elif c.soft_dog is not None:
        soft: dict[str, Any] = {"key_ver": c.soft_dog.key_ver}
        if c.soft_dog.seed is not None:
            soft["seed"] = write_bytes(c.soft_dog.seed)
        v["soft_dog"] = soft
    return v
