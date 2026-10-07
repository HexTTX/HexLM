#pragma once

/// @file transport.h
/// @brief HTTP for the runtime: frames to POST /term, and later file transfers. The default
/// transport is WinHTTP with the system proxy settings.

#include <memory>
#include <string>
#include <string_view>

#include "session/cancel.h"
#include "session/error.h"

namespace hexlm {

struct HttpResponse {
  int status = 0;
  std::string body;
};

/// Sends one HTTP request. Implementations must be thread-safe.
class Transport {
 public:
  virtual ~Transport() = default;
  /// Sends the request and reads the whole response. Returns kNetwork when no response came
  /// back (connection, TLS, timeout), kCancelled when ctx ended first. Any HTTP status is a
  /// success here; callers decide what it means.
  virtual Error Send(std::string_view method, std::string_view url,
                     std::string_view content_type, std::string_view body, const Ctx& ctx,
                     HttpResponse& out) = 0;
};

/// Builds the WinHTTP transport: connect timeout connect_timeout_ms, and each request bounded
/// by its context. Returns nullptr when WinHTTP cannot be opened.
std::unique_ptr<Transport> NewWinHttpTransport(int64_t connect_timeout_ms);

}
