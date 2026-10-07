#include "session/transport.h"

#include <windows.h>
#include <winhttp.h>

#pragma comment(lib, "winhttp.lib")

#include <algorithm>
#include <mutex>
#include <vector>

#include "util/text.h"

namespace hexlm {

namespace {

// Responses are frames and, later, hosted files of at most a few megabytes; anything far past
// that is a misbehaving peer, not something to buffer.
constexpr size_t kMaxResponseBytes = 64u << 20;

std::string LastErrorText(const char* what) {
  return std::string(what) + " failed with " + std::to_string(GetLastError());
}

class InternetHandle {
 public:
  InternetHandle() = default;
  explicit InternetHandle(HINTERNET h) : h_(h) {}
  InternetHandle(const InternetHandle&) = delete;
  InternetHandle& operator=(const InternetHandle&) = delete;
  ~InternetHandle() {
    if (h_) WinHttpCloseHandle(h_);
  }
  HINTERNET get() const { return h_; }
  // Gives up ownership; the caller closes the handle.
  HINTERNET release() {
    HINTERNET h = h_;
    h_ = nullptr;
    return h;
  }

 private:
  HINTERNET h_ = nullptr;
};

class WinHttpTransport final : public Transport {
 public:
  WinHttpTransport(HINTERNET session, int64_t connect_timeout_ms)
      : session_(session), connect_timeout_ms_(connect_timeout_ms) {}

  Error Send(std::string_view method, std::string_view url, std::string_view content_type,
             std::string_view body, const Ctx& ctx, HttpResponse& out,
             const BodySink& sink) override;

 private:
  InternetHandle session_;
  const int64_t connect_timeout_ms_;
};

Error WinHttpTransport::Send(std::string_view method, std::string_view url,
                             std::string_view content_type, std::string_view body,
                             const Ctx& ctx, HttpResponse& out, const BodySink& sink) {
  if (ctx.Done()) return Error::Of(ErrorCode::kCancelled);
  const std::wstring wide_url = util::Widen(url);
  URL_COMPONENTS parts{};
  parts.dwStructSize = sizeof parts;
  parts.dwHostNameLength = static_cast<DWORD>(-1);
  parts.dwUrlPathLength = static_cast<DWORD>(-1);
  parts.dwExtraInfoLength = static_cast<DWORD>(-1);
  if (!WinHttpCrackUrl(wide_url.c_str(), 0, 0, &parts) ||
      (parts.nScheme != INTERNET_SCHEME_HTTP && parts.nScheme != INTERNET_SCHEME_HTTPS)) {
    return Error::Of(ErrorCode::kInvalidArgument, "not an http(s) URL: " + std::string(url));
  }
  const std::wstring host(parts.lpszHostName, parts.dwHostNameLength);
  std::wstring path(parts.lpszUrlPath, parts.dwUrlPathLength);
  path.append(parts.lpszExtraInfo, parts.dwExtraInfoLength);
  if (path.empty()) path = L"/";

  InternetHandle connection(WinHttpConnect(session_.get(), host.c_str(), parts.nPort, 0));
  if (!connection.get()) return Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpConnect"));
  const std::wstring verb = util::Widen(method);
  const DWORD flags = parts.nScheme == INTERNET_SCHEME_HTTPS ? WINHTTP_FLAG_SECURE : 0;
  HINTERNET raw = WinHttpOpenRequest(connection.get(), verb.c_str(), path.c_str(), nullptr,
                                     WINHTTP_NO_REFERER, WINHTTP_DEFAULT_ACCEPT_TYPES, flags);
  if (!raw) return Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpOpenRequest"));

  // Cancel closes the request handle from the cancelling thread, which makes the blocked call
  // here return. Whoever gets to the handle first closes it, exactly once.
  std::mutex handle_mu;
  HINTERNET request = raw;
  bool aborted = false;
  auto close_request = [&] {
    std::lock_guard<std::mutex> lock(handle_mu);
    if (request) {
      WinHttpCloseHandle(request);
      request = nullptr;
    }
  };
  uint64_t hook = 0;
  if (ctx.canceller) {
    hook = ctx.canceller->OnCancel([&] {
      std::lock_guard<std::mutex> lock(handle_mu);
      aborted = true;
      if (request) {
        WinHttpCloseHandle(request);
        request = nullptr;
      }
    });
  }
  struct Unhook {
    Canceller* canceller;
    uint64_t handle;
    ~Unhook() {
      if (canceller && handle) canceller->Remove(handle);
    }
  } unhook{ctx.canceller, hook};

  const int remaining = static_cast<int>(std::min<int64_t>(ctx.RemainingMs(), INT32_MAX));
  const int connect = static_cast<int>(std::min<int64_t>(connect_timeout_ms_, remaining));
  Error result;
  {
    std::lock_guard<std::mutex> lock(handle_mu);
    if (!request || !WinHttpSetTimeouts(request, connect, connect, remaining, remaining)) {
      result = Error::Of(aborted ? ErrorCode::kCancelled : ErrorCode::kNetwork,
                         LastErrorText("WinHttpSetTimeouts"));
    }
  }
  const std::wstring header =
      content_type.empty() ? std::wstring() : L"Content-Type: " + util::Widen(content_type);
  if (result.ok() &&
      !WinHttpSendRequest(raw, header.empty() ? WINHTTP_NO_ADDITIONAL_HEADERS : header.c_str(),
                          header.empty() ? 0 : static_cast<DWORD>(-1L),
                          const_cast<char*>(body.data()), static_cast<DWORD>(body.size()),
                          static_cast<DWORD>(body.size()), 0)) {
    result = Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpSendRequest"));
  }
  if (result.ok() && !WinHttpReceiveResponse(raw, nullptr)) {
    result = Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpReceiveResponse"));
  }
  DWORD status = 0;
  DWORD size = sizeof status;
  if (result.ok() &&
      !WinHttpQueryHeaders(raw, WINHTTP_QUERY_STATUS_CODE | WINHTTP_QUERY_FLAG_NUMBER,
                           WINHTTP_HEADER_NAME_BY_INDEX, &status, &size,
                           WINHTTP_NO_HEADER_INDEX)) {
    result = Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpQueryHeaders"));
  }
  std::wstring retry_after;
  if (result.ok()) {
    DWORD bytes = 0;
    WinHttpQueryHeaders(raw, WINHTTP_QUERY_RETRY_AFTER, WINHTTP_HEADER_NAME_BY_INDEX, nullptr,
                        &bytes, WINHTTP_NO_HEADER_INDEX);
    if (bytes > 0) {
      retry_after.resize(bytes / sizeof(wchar_t));
      if (WinHttpQueryHeaders(raw, WINHTTP_QUERY_RETRY_AFTER, WINHTTP_HEADER_NAME_BY_INDEX,
                              retry_after.data(), &bytes, WINHTTP_NO_HEADER_INDEX)) {
        retry_after.resize(bytes / sizeof(wchar_t));
      } else {
        retry_after.clear();
      }
    }
  }
  // A sink takes a 200 body as it arrives and without a bound; it is how packages and hosted
  // files reach disk. Everything else is a frame or an error body and stays small.
  const bool streaming = sink && status == 200;
  std::string response;
  std::string piece;
  while (result.ok()) {
    DWORD available = 0;
    if (!WinHttpQueryDataAvailable(raw, &available)) {
      result = Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpQueryDataAvailable"));
      break;
    }
    if (available == 0) break;
    if (!streaming && response.size() + available > kMaxResponseBytes) {
      result = Error::Of(ErrorCode::kNetwork, "response larger than the SDK accepts");
      break;
    }
    std::string& into = streaming ? piece : response;
    const size_t at = streaming ? 0 : response.size();
    into.resize(at + available);
    DWORD read = 0;
    if (!WinHttpReadData(raw, into.data() + at, available, &read)) {
      result = Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpReadData"));
      break;
    }
    into.resize(at + read);
    if (streaming && !sink(piece)) {
      result = Error::Of(ErrorCode::kNetwork, "the body was refused while it arrived");
      break;
    }
  }
  close_request();
  {
    std::lock_guard<std::mutex> lock(handle_mu);
    if (aborted) return Error::Of(ErrorCode::kCancelled);
  }
  if (!result.ok()) {
    if (ctx.Done()) return Error::Of(ErrorCode::kCancelled);
    return result;
  }
  out.status = static_cast<int>(status);
  out.body = std::move(response);
  out.retry_after = util::Narrow(retry_after);
  return Error{};
}

}

std::unique_ptr<Transport> NewWinHttpTransport(int64_t connect_timeout_ms) {
  HINTERNET session = WinHttpOpen(L"HexLM-SDK", WINHTTP_ACCESS_TYPE_AUTOMATIC_PROXY,
                                  WINHTTP_NO_PROXY_NAME, WINHTTP_NO_PROXY_BYPASS, 0);
  if (!session) return nullptr;
  return std::make_unique<WinHttpTransport>(session, connect_timeout_ms);
}

}
