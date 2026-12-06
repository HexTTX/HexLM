#pragma once

/// @file transport.h
/// @brief HTTP for the runtime: frames to POST /term, and later file transfers. The default
/// transport is WinHTTP with the system proxy settings.

#include <functional>
#include <memory>
#include <string>
#include <string_view>
#include <vector>

#include "session/cancel.h"
#include "session/error.h"

namespace hexlm {

struct HttpResponse {
  int status = 0;
  std::string body;         ///< Empty when a sink took a 200 body.
  std::string retry_after;  ///< The Retry-After header, as sent.
  /// The DER certificates of an https connection, leaf first: those the server presented, then
  /// any the client added building the chain. Empty unless the transport was asked to keep them.
  std::vector<std::string> cert_chain;
};

/// Takes a response body piece by piece; returning false stops the transfer.
using BodySink = std::function<bool(std::string_view piece)>;

/// Sends one HTTP request. Implementations must be thread-safe.
class Transport {
 public:
  virtual ~Transport() = default;
  /// Sends the request and reads the response. Returns kNetwork when no response came back
  /// (connection, TLS, timeout, or a sink that stopped), kCancelled when ctx ended first. Any
  /// HTTP status is a success here; callers decide what it means. With a sink, a 200 body goes
  /// to it without a size bound; any other body is buffered.
  virtual Error Send(std::string_view method, std::string_view url,
                     std::string_view content_type, std::string_view body, const Ctx& ctx,
                     HttpResponse& out, const BodySink& sink = nullptr) = 0;
};

/// Optional pre-send certificate chain verifier for HTTPS requests. Invoked during WinHTTP's
/// SENDING_REQUEST callback before any HTTP headers or body are written to the wire; returning
/// false immediately aborts the request with ErrorCode::kPinMismatch.
using PreSendPinCheck =
    std::function<bool(std::string_view url, const std::vector<std::string>& chain)>;

/// Builds the WinHTTP transport: connect timeout connect_timeout_ms, and each request bounded
/// by its context. With keep_certificates, https responses carry cert_chain. When pin_check is
/// non-null, HTTPS requests verify the server certificate chain before sending request bytes.
/// Returns nullptr when WinHTTP cannot be opened.
std::unique_ptr<Transport> NewWinHttpTransport(int64_t connect_timeout_ms,
                                               bool keep_certificates = false,
                                               PreSendPinCheck pin_check = nullptr);

}
