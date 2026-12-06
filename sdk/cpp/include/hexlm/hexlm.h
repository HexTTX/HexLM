#pragma once

/// @file hexlm.h
/// @brief HexLM terminal SDK, C interface: an opaque client handle, requests and results as
/// UTF-8 JSON whose field names are those of proto/hexlm/term/v1/term.proto.
/// @contract Pure C ABI. On x86 every function is __stdcall and exported undecorated; on x64
/// the platform has one calling convention. Link hexlm.dll through hexlm.lib, or define
/// HEXLM_STATIC and link the static library hexlm_static.lib.
/// @platform Windows 10 and later, x64 and x86.
///
/// Strings the SDK returns are allocated by it and freed with hexlm_free. Strings passed in are
/// read during the call only. Byte fields travel in JSON as standard base64, 64-bit integers as
/// JSON numbers (strings of digits are accepted too).
///
/// Every call returns 0 on success; a positive value is the status code the server refused with
/// (1-255, as proto Status names them; 66 asks for the picture check in reject first); a
/// negative value is one of the SDK's own errors below. On failure, *response (when the call has
/// one) holds an error object:
///   {"code":"refused","status":33,"category":"auth_session","reject":{...},"detail":"..."}
/// code is "refused" or "human_check" for a server refusal, else the name in parentheses below;
/// status and category appear whenever the server's status is known, reject when it sent one,
/// http_status and retry_after_ms for refused transfers.

#include <stddef.h>
#include <stdint.h>

#if defined(HEXLM_STATIC)
#define HEXLM_API
#elif defined(HEXLM_BUILDING_DLL)
#define HEXLM_API __declspec(dllexport)
#else
#define HEXLM_API __declspec(dllimport)
#endif
#define HEXLM_CALL __stdcall

#ifdef __cplusplus
extern "C" {
#endif

/// The SDK's own errors; the names in parentheses are the "code" of the error object.
typedef enum hexlm_error {
  HEXLM_OK = 0,
  HEXLM_E_INVALID_ARGUMENT = -1,   ///< (invalid_argument) Bad JSON, unknown method, bad config.
  HEXLM_E_SIGN_IN_REQUIRED = -2,   ///< (sign_in_required) No usable device chain.
  HEXLM_E_NOT_SIGNED_IN = -3,      ///< (not_signed_in) A request before a session exists.
  HEXLM_E_CLOSED = -4,             ///< (closed) The client was closed.
  HEXLM_E_NETWORK = -5,            ///< (network) No frame came back.
  HEXLM_E_NOT_FRAME = -6,          ///< (not_frame) The server did not take the request as a frame.
  HEXLM_E_BAD_RESPONSE = -7,       ///< (bad_response) A response failed a check.
  HEXLM_E_CANCELLED = -8,          ///< (cancelled) The timeout passed.
  HEXLM_E_SYSTEM = -9,             ///< (system) An operating system call failed.
  HEXLM_E_TRANSFER_REFUSED = -10,  ///< (transfer_refused) The transfer endpoint refused.
  HEXLM_E_RELEASE_REJECTED = -11,  ///< (release_rejected) An upgrade failed a check.
  HEXLM_E_EVENT_INVALID = -12,     ///< (event_invalid) A telemetry event out of bounds.
  HEXLM_E_CERT_PIN_MISMATCH = -17, ///< (cert_pin_mismatch) Server certificate matched no configured pin.
} hexlm_error;

typedef struct hexlm_client hexlm_client;

/// Receives what the SDK hands the host, as one JSON object with a "type":
///   {"type":"message","message":{"id","style_id","content","priority","record_id"}}
///   {"type":"session_end","status":N,"reject":{...},"sign_in_required":bool}
///   {"type":"oauth_prompt","provider_id","url","browser":bool,"agreement_url"}
/// Called on an SDK thread or the calling thread, never under an SDK lock; it may call back
/// into the client but must not hexlm_destroy it. event_json is valid during the call only.
typedef void(HEXLM_CALL* hexlm_event_fn)(void* user, const char* event_json);

/// Asks the host to decide; question_json is {"type":"rebind"} when the device quota is full
/// after a third-party authorization. Return nonzero to agree.
typedef int(HEXLM_CALL* hexlm_confirm_fn)(void* user, const char* question_json);

/// Signs as the hardware key named in the config's "dog": write the 64-byte signature of
/// message into signature and return nonzero, or return 0 when the dog refuses or is gone.
typedef int(HEXLM_CALL* hexlm_dog_sign_fn)(void* user, const uint8_t* message, size_t length,
                                           uint8_t signature[64]);

/// A host-kept device chain, replacing the SDK's DPAPI-sealed file. The bytes are the chain in
/// the clear; keeping them safe is then the host's part. load returns 0 and sets *length (and
/// fills buffer when capacity allows; the SDK calls again with a larger buffer if needed), 1
/// when nothing is stored, any other value on failure. save and delete return 0 on success.
typedef int(HEXLM_CALL* hexlm_store_load_fn)(void* user, uint8_t* buffer, size_t capacity,
                                             size_t* length);
typedef int(HEXLM_CALL* hexlm_store_save_fn)(void* user, const uint8_t* data, size_t length);
typedef int(HEXLM_CALL* hexlm_store_delete_fn)(void* user);

/// The host's callbacks; any may be NULL. The struct is copied by hexlm_create.
typedef struct hexlm_hooks {
  void* user;  ///< Handed back to every callback.
  hexlm_event_fn on_event;
  hexlm_confirm_fn on_confirm;
  hexlm_dog_sign_fn dog_sign;  ///< Required when the config names a host "dog".
  hexlm_store_load_fn store_load;  ///< All three store callbacks, or none.
  hexlm_store_save_fn store_save;
  hexlm_store_delete_fn store_delete;
} hexlm_hooks;

/// The SDK version, "1.0.1" for every SDK of that release. Static; do not free.
HEXLM_API const char* HEXLM_CALL hexlm_version(void);

/// Builds a client for one software line. config_json:
///   {"server_url","software_id","version_id","version_key",          required
///    "app_version","platform","version_code","code_sign_key",        optional
///    "min_manifest_epoch":int64,                                     min v2 revocation epoch
///    "sso":{"<provider_id>":"<authorization endpoint>"},
///    "cert_pins":["<base64 SHA-256 of a SubjectPublicKeyInfo>"],
///    "pin_mode":"strict"|"report",                                   default "strict" with pins
///    "allow_insecure_http":bool,                                     allow non-loopback http://
///    "allow_unauthenticated_rejects":bool,                           allow legacy unsigned rejects
///    "isolate_session":bool,                                         process-local session area
///    "device_id","store_dir","start_jitter_ms",
///    "dog":{"key_ver","public_key"}              a hardware key signing through hooks->dog_sign
///    "soft_dog":{"key_ver","seed"}}              or a key in software, for development
/// cert_pins are the expected server certificates, each standard base64 of the SHA-256 hash
/// of a certificate's SubjectPublicKeyInfo, with or without "sha256/":
///   openssl x509 -in cert.pem -pubkey -noout | openssl pkey -pubin -outform der |
///     openssl dgst -sha256 -binary | base64
/// An https connection passes when any certificate of the server's chain matches any pin; pin
/// the edge certificate's key or an intermediate CA rather than an often renewed leaf. In
/// "strict" mode (the default when cert_pins is non-empty), a mismatch aborts the TLS request
/// before any protocol bytes are sent (HEXLM_E_CERT_PIN_MISMATCH). In "report" mode, a mismatch
/// reports the leaf's pin on the next sign-in and the line's pin policy decides (status 35).
/// Ordinary certificate validation applies either way; an empty list checks nothing.
/// On error *error_json holds the error object and *out is NULL.
HEXLM_API int HEXLM_CALL hexlm_create(const char* config_json, const hexlm_hooks* hooks,
                                      hexlm_client** out, char** error_json);

/// Runs one method; request_json may be NULL for "{}". Every request may carry "timeout_ms"
/// (default 60000; 300000 for sign_in_oauth and bind_oauth, which wait for a person). *response
/// receives the result object, or the error object on failure, and
/// may be NULL when the caller does not want it. Methods:
///   device_id, rights, lease, release_offer, dog {key_ver,public_key} read local state
///   attest {nonce?} -> {lease,lease_sig,parsed}
///   verify_lease {lease,lease_sig,nonce?} -> {valid,parsed}
///   resume, sign_out, offline, check_messages, flush, close        session
///   sign_in {identity}                                             raw IdentityPlain
///   sign_in_account {user_name,password}  sign_in_card {card}  sign_in_dog {}
///   sign_in_oauth {provider_id}  bind_oauth {provider_id}
///     sign-ins also take rebind_confirm, rebind_code, device_label, invite_code
///   request_sign_up_code / request_recover_code {user_name,human_id,human_text}
///   sign_up / recover {user_name,code,password}
///   track {type,feat_code,at_ms,extra}
///   upload {key, path | data}   download {key, path?} -> {size, data?}
///   verify_release {offer} -> {manifest,title,notes}
///   download_release {offer,path}
///   the actions: redeem coin_spend change_pass promo_opt_out unfreeze oauth_unbind
///     oauth_list var_fetch var_store var_delete link_fetch cred_store cred_fetch
///     release_check price_list buy_in_app order_state invite_info appeal_submit
///     func_ticket data_list data_delete
///     request: the action's request message, plus "op_id" for writes (fresh when absent);
///     result: the DailyResult message.
/// Thread-safe; calls may run concurrently on one client.
HEXLM_API int HEXLM_CALL hexlm_call(hexlm_client* client, const char* method,
                                    const char* request_json, char** response);

/// Closes the client (as the "close" method) if it is open, and frees it. NULL is ignored.
HEXLM_API void HEXLM_CALL hexlm_destroy(hexlm_client* client);

/// Frees a string the SDK returned. NULL is ignored.
HEXLM_API void HEXLM_CALL hexlm_free(char* text);

#ifdef __cplusplus
}
#endif
