#pragma once

/// @file error.h
/// @brief How the session runtime reports failure: a code for the kind of failure and, for a
/// server refusal, the status and the payload that came with it.

#include <cstdint>
#include <optional>
#include <string>
#include <utility>

#include "pb/term_pb.h"

namespace hexlm {

enum class ErrorCode {
  kOk = 0,
  kInvalidArgument,  ///< A configuration or argument the SDK cannot use.
  kSignInRequired,   ///< No usable device chain: the host shows its sign-in and calls SignIn.
  kNotSignedIn,      ///< A request before SignIn or Resume succeeded.
  kClosed,           ///< A call on a client after Close.
  kRefused,          ///< The server refused; status and reject say how.
  kNetwork,          ///< No frame came back: no connection, a timeout, or an HTTP error.
  kNotFrame,         ///< The server answered HTTP 400: what was sent was not a frame.
  kBadResponse,      ///< A response failed a check: nonce echo, MAC, signature or decoding.
  kCancelled,        ///< The call's deadline passed or the client is stopping.
  kSystem,           ///< An operating system call failed; detail says which.
  /// The server wants its picture check answered before it sends a code; reject carries the
  /// check (human_id, human_image, account_kinds, agreement_url).
  kHumanCheck,
  kTransferRefused,  ///< The transfer endpoint refused; http_status and retry_after_ms say how.
  kReleaseRejected,  ///< An upgrade failed a check and must not be installed; detail says which.
  kEventInvalid,     ///< A telemetry event the server would refuse.
  kPinMismatch,      ///< Server certificate matched no configured pin in strict mode.
};

/// A failure, or none. Copyable.
struct Error {
  ErrorCode code = ErrorCode::kOk;
  /// The server's status for kRefused, and for kSignInRequired when a 23 caused it.
  pb::Status status{};
  /// What the server sent along with a refusal; only trusted for destructive actions when authenticated.
  std::optional<pb::RejectPayload> reject;
  bool authenticated = false;  ///< True when the refusal carried a verified RejectPayload.sig or ResponseMAC.
  std::string detail;
  int http_status = 0;         ///< For kTransferRefused.
  int64_t retry_after_ms = 0;  ///< For kTransferRefused: when the instance was full.

  bool ok() const { return code == ErrorCode::kOk; }

  static Error Of(ErrorCode code, std::string detail = {}) {
    Error e;
    e.code = code;
    e.detail = std::move(detail);
    return e;
  }
  static Error Refused(pb::Status status, std::optional<pb::RejectPayload> reject,
                       bool authenticated = false) {
    Error e;
    e.code = ErrorCode::kRefused;
    e.status = status;
    e.reject = std::move(reject);
    e.authenticated = authenticated;
    return e;
  }
};

}
