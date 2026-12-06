#include "session/transport.h"

#include <windows.h>
#include <wincrypt.h>
#include <winhttp.h>

#pragma comment(lib, "crypt32.lib")
#pragma comment(lib, "winhttp.lib")

#include <algorithm>
#include <chrono>
#include <condition_variable>
#include <map>
#include <memory>
#include <mutex>
#include <tuple>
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

// The connection's certificates, leaf first: the leaf's store holds what the server presented,
// and the chain WinHTTP built adds what it found locally, such as a root the server left out.
void ReadCertChain(HINTERNET request, std::vector<std::string>& chain) {
  auto add = [&chain](PCCERT_CONTEXT cert) {
    std::string der(reinterpret_cast<const char*>(cert->pbCertEncoded), cert->cbCertEncoded);
    if (std::find(chain.begin(), chain.end(), der) == chain.end()) chain.push_back(std::move(der));
  };
  PCCERT_CONTEXT leaf = nullptr;
  DWORD size = sizeof leaf;
  if (!WinHttpQueryOption(request, WINHTTP_OPTION_SERVER_CERT_CONTEXT, &leaf, &size) || !leaf) {
    return;
  }
  add(leaf);
  for (PCCERT_CONTEXT cert = nullptr;
       (cert = CertEnumCertificatesInStore(leaf->hCertStore, cert)) != nullptr;) {
    add(cert);
  }
  CertFreeCertificateContext(leaf);
  PCCERT_CHAIN_CONTEXT built = nullptr;
  size = sizeof built;
  if (WinHttpQueryOption(request, WINHTTP_OPTION_SERVER_CERT_CHAIN_CONTEXT, &built, &size) &&
      built) {
    for (DWORD i = 0; i < built->cChain; i++) {
      for (DWORD j = 0; j < built->rgpChain[i]->cElement; j++) {
        add(built->rgpChain[i]->rgpElement[j]->pCertContext);
      }
    }
    CertFreeCertificateChain(built);
  }
}

// Reads the server certificate and builds its verified chain via CertGetCertificateChain during
// WINHTTP_CALLBACK_STATUS_SENDING_REQUEST, before any HTTP headers or body are transmitted.
void ReadCertChainPreSend(HINTERNET request, std::vector<std::string>& chain) {
  auto add = [&chain](PCCERT_CONTEXT cert) {
    if (!cert || !cert->pbCertEncoded || cert->cbCertEncoded == 0) return;
    std::string der(reinterpret_cast<const char*>(cert->pbCertEncoded), cert->cbCertEncoded);
    if (std::find(chain.begin(), chain.end(), der) == chain.end()) chain.push_back(std::move(der));
  };
  PCCERT_CONTEXT leaf = nullptr;
  DWORD size = sizeof leaf;
  if (!WinHttpQueryOption(request, WINHTTP_OPTION_SERVER_CERT_CONTEXT, &leaf, &size) || !leaf) {
    return;
  }
  add(leaf);
  for (PCCERT_CONTEXT cert = nullptr;
       (cert = CertEnumCertificatesInStore(leaf->hCertStore, cert)) != nullptr;) {
    add(cert);
  }
  CERT_CHAIN_PARA para{};
  para.cbSize = sizeof para;
  PCCERT_CHAIN_CONTEXT built = nullptr;
  if (CertGetCertificateChain(nullptr, leaf, nullptr, leaf->hCertStore, &para, 0, nullptr,
                              &built) &&
      built) {
    for (DWORD i = 0; i < built->cChain; i++) {
      for (DWORD j = 0; j < built->rgpChain[i]->cElement; j++) {
        add(built->rgpChain[i]->rgpElement[j]->pCertContext);
      }
    }
    CertFreeCertificateChain(built);
  }
  CertFreeCertificateContext(leaf);
}

// Cap cached WinHTTP connection handles per transport; hosts typically talk to one server
// plus at most a handful of download origins.
constexpr size_t kMaxCachedConnections = 16;

struct ConnectionKey {
  std::wstring host;
  INTERNET_PORT port = 0;

  bool operator<(const ConnectionKey& other) const {
    return std::tie(host, port) < std::tie(other.host, other.port);
  }
};

class WinHttpTransport final : public Transport {
 public:
  WinHttpTransport(HINTERNET session, int64_t connect_timeout_ms, bool keep_certificates,
                   PreSendPinCheck pin_check)
      : session_(session),
        connect_timeout_ms_(connect_timeout_ms),
        keep_certificates_(keep_certificates),
        pin_check_(std::move(pin_check)) {}

  Error Send(std::string_view method, std::string_view url, std::string_view content_type,
             std::string_view body, const Ctx& ctx, HttpResponse& out,
             const BodySink& sink) override;

 private:
  std::shared_ptr<InternetHandle> ConnectionFor(const std::wstring& host, INTERNET_PORT port);

  // session_ is declared first so cached connection handles close before the session handle.
  InternetHandle session_;
  const int64_t connect_timeout_ms_;
  const bool keep_certificates_;
  const PreSendPinCheck pin_check_;
  std::mutex conn_mu_;
  std::map<ConnectionKey, std::shared_ptr<InternetHandle>> conns_;
};

std::shared_ptr<InternetHandle> WinHttpTransport::ConnectionFor(const std::wstring& host,
                                                                INTERNET_PORT port) {
  const ConnectionKey key{host, port};
  std::lock_guard<std::mutex> lock(conn_mu_);
  if (const auto it = conns_.find(key); it != conns_.end()) return it->second;
  HINTERNET raw = WinHttpConnect(session_.get(), host.c_str(), port, 0);
  if (!raw) return nullptr;
  auto handle = std::make_shared<InternetHandle>(raw);
  if (conns_.size() >= kMaxCachedConnections) conns_.erase(conns_.begin());
  conns_.emplace(key, handle);
  return handle;
}

struct AsyncRequestState {
  std::mutex mu;
  std::condition_variable cv;
  bool cancelled = false;
  bool closed = false;
  bool close_initiated = false;
  bool ready = false;
  bool pin_mismatch = false;
  DWORD status = 0;
  DWORD error = 0;
  DWORD bytes = 0;
  // Immutable after WinHttpSetStatusCallback; read without holding mu.
  bool is_https = false;
  std::string url;
  const PreSendPinCheck* pin_check = nullptr;
};

void CALLBACK OnWinHttpStatus(HINTERNET hInternet, DWORD_PTR context, DWORD status, LPVOID info,
                              DWORD info_len) {
  auto* state = reinterpret_cast<AsyncRequestState*>(context);
  if (!state) return;
  if (status == WINHTTP_CALLBACK_STATUS_SENDING_REQUEST) {
    if (state->is_https && state->pin_check && *state->pin_check) {
      std::vector<std::string> chain;
      ReadCertChainPreSend(hInternet, chain);
      if (!chain.empty() && !(*state->pin_check)(state->url, chain)) {
        bool do_close = false;
        {
          std::lock_guard<std::mutex> lock(state->mu);
          state->pin_mismatch = true;
          state->ready = true;
          if (!state->close_initiated) {
            state->close_initiated = true;
            do_close = true;
          }
        }
        state->cv.notify_all();
        // Close before returning from SENDING_REQUEST so WinHTTP never transmits HTTP bytes.
        if (do_close) WinHttpCloseHandle(hInternet);
      }
    }
    return;
  }
  std::lock_guard<std::mutex> lock(state->mu);
  switch (status) {
    case WINHTTP_CALLBACK_STATUS_HANDLE_CLOSING:
      state->closed = true;
      state->cv.notify_all();
      return;
    case WINHTTP_CALLBACK_STATUS_SENDREQUEST_COMPLETE:
    case WINHTTP_CALLBACK_STATUS_HEADERS_AVAILABLE:
      state->status = status;
      state->ready = true;
      state->cv.notify_all();
      return;
    case WINHTTP_CALLBACK_STATUS_DATA_AVAILABLE:
      state->status = status;
      state->bytes = (info && info_len >= sizeof(DWORD)) ? *static_cast<const DWORD*>(info) : 0;
      state->ready = true;
      state->cv.notify_all();
      return;
    case WINHTTP_CALLBACK_STATUS_READ_COMPLETE:
      state->status = status;
      state->bytes = info_len;
      state->ready = true;
      state->cv.notify_all();
      return;
    case WINHTTP_CALLBACK_STATUS_REQUEST_ERROR:
      state->status = status;
      if (info && info_len >= sizeof(WINHTTP_ASYNC_RESULT)) {
        state->error = static_cast<const WINHTTP_ASYNC_RESULT*>(info)->dwError;
      }
      state->ready = true;
      state->cv.notify_all();
      return;
    default:
      return;
  }
}

Error WinHttpTransport::Send(std::string_view method, std::string_view url,
                             std::string_view content_type, std::string_view body,
                             const Ctx& ctx, HttpResponse& out, const BodySink& sink) {
  if (ctx.Done() || ctx.RemainingMs() <= 0) return Error::Of(ErrorCode::kCancelled);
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

  const std::shared_ptr<InternetHandle> connection = ConnectionFor(host, parts.nPort);
  if (!connection || !connection->get()) {
    return Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpConnect"));
  }
  const std::wstring verb = util::Widen(method);
  const DWORD flags = parts.nScheme == INTERNET_SCHEME_HTTPS ? WINHTTP_FLAG_SECURE : 0;
  HINTERNET request = WinHttpOpenRequest(connection->get(), verb.c_str(), path.c_str(), nullptr,
                                         WINHTTP_NO_REFERER, WINHTTP_DEFAULT_ACCEPT_TYPES, flags);
  if (!request) return Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpOpenRequest"));

  // Buffers and async state are declared before the close guard so WinHTTP always delivers
  // HANDLE_CLOSING before any referenced buffer or state is destroyed.
  const std::wstring header =
      content_type.empty() ? std::wstring() : L"Content-Type: " + util::Widen(content_type);
  std::string response;
  std::string piece;
  AsyncRequestState state;
  state.is_https = (parts.nScheme == INTERNET_SCHEME_HTTPS);
  state.url.assign(url);
  state.pin_check = pin_check_ ? &pin_check_ : nullptr;
  bool callback_registered = false;

  // Guarded close: either this thread or SENDING_REQUEST (on strict pin mismatch) closes the
  // handle once, and we always wait for HANDLE_CLOSING before destroying referenced state.
  auto close_request = [&] {
    HINTERNET to_close = nullptr;
    {
      std::lock_guard<std::mutex> lock(state.mu);
      if (request && !state.close_initiated) {
        state.close_initiated = true;
        to_close = request;
      }
      request = nullptr;
    }
    if (to_close) WinHttpCloseHandle(to_close);
    if (callback_registered) {
      std::unique_lock<std::mutex> lock(state.mu);
      state.cv.wait(lock, [&] { return state.closed; });
    }
  };
  struct CloseGuard {
    decltype(close_request)& fn;
    ~CloseGuard() { fn(); }
  } close_guard{close_request};

  // Forbid HTTP redirects on protocol (/term) and presigned transfer (/api/xfer) endpoints;
  // allow non-downgrading redirects on release package downloads.
  const std::wstring path_only = path.substr(0, path.find(L'?'));
  const bool lock_redirects =
      path_only == L"/term" ||
      (path_only.size() >= 5 && path_only.compare(path_only.size() - 5, 5, L"/term") == 0) ||
      path_only == L"/api/xfer" || path_only.find(L"/api/xfer/") != std::wstring::npos ||
      (path_only.size() >= 9 && path_only.compare(path_only.size() - 9, 9, L"/api/xfer") == 0);
  DWORD redirect_policy = lock_redirects ? WINHTTP_OPTION_REDIRECT_POLICY_NEVER
                                         : WINHTTP_OPTION_REDIRECT_POLICY_DISALLOW_HTTPS_TO_HTTP;
  if (!WinHttpSetOption(request, WINHTTP_OPTION_REDIRECT_POLICY, &redirect_policy,
                        sizeof redirect_policy)) {
    return Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpSetOption"));
  }

  DWORD_PTR context_val = reinterpret_cast<DWORD_PTR>(&state);
  if (!WinHttpSetOption(request, WINHTTP_OPTION_CONTEXT_VALUE, &context_val, sizeof context_val)) {
    return Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpSetOption"));
  }
  const DWORD cb_flags = WINHTTP_CALLBACK_FLAG_ALL_COMPLETIONS |
                         WINHTTP_CALLBACK_STATUS_HANDLE_CLOSING |
                         (state.pin_check && state.is_https
                              ? WINHTTP_CALLBACK_STATUS_SENDING_REQUEST
                              : 0);
  if (WinHttpSetStatusCallback(request, &OnWinHttpStatus, cb_flags, 0) ==
      WINHTTP_INVALID_STATUS_CALLBACK) {
    return Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpSetStatusCallback"));
  }
  callback_registered = true;

  uint64_t hook = 0;
  if (ctx.canceller) {
    hook = ctx.canceller->OnCancel([&] {
      {
        std::lock_guard<std::mutex> lock(state.mu);
        state.cancelled = true;
      }
      state.cv.notify_all();
    });
  }
  struct Unhook {
    Canceller* canceller;
    uint64_t handle;
    ~Unhook() {
      if (canceller && handle) canceller->Remove(handle);
    }
  } unhook{ctx.canceller, hook};

  // Re-check deadline right before WinHttpSetTimeouts: passing 0 asks WinHTTP for an infinite
  // timeout, so < 1 ms remaining must cancel immediately rather than stall forever.
  const int64_t raw_remaining = ctx.RemainingMs();
  if (ctx.Done() || raw_remaining <= 0) return Error::Of(ErrorCode::kCancelled);
  const int remaining = static_cast<int>(std::max<int64_t>(1, std::min<int64_t>(raw_remaining, INT32_MAX)));
  const int64_t connect_cap = connect_timeout_ms_ > 0 ? connect_timeout_ms_ : remaining;
  const int connect = static_cast<int>(std::max<int64_t>(1, std::min<int64_t>(connect_cap, remaining)));
  if (!WinHttpSetTimeouts(request, connect, connect, remaining, remaining)) {
    return Error::Of(ctx.Done() ? ErrorCode::kCancelled : ErrorCode::kNetwork,
                     LastErrorText("WinHttpSetTimeouts"));
  }

  auto prepare_async = [&] {
    std::lock_guard<std::mutex> lock(state.mu);
    state.ready = false;
    state.status = 0;
    state.error = 0;
    state.bytes = 0;
  };
  auto wait_async = [&](DWORD expected, const char* what, DWORD& bytes_out) -> Error {
    std::unique_lock<std::mutex> lock(state.mu);
    auto done = [&] { return state.ready || state.cancelled; };
    if (ctx.deadline == std::chrono::steady_clock::time_point::max()) {
      state.cv.wait(lock, done);
    } else {
      state.cv.wait_until(lock, ctx.deadline, done);
    }
    if (state.pin_mismatch) {
      return Error::Of(ErrorCode::kPinMismatch,
                       "server certificate chain matched no configured pin");
    }
    if (state.cancelled || (!state.ready && std::chrono::steady_clock::now() >= ctx.deadline)) {
      return Error::Of(ErrorCode::kCancelled);
    }
    if (state.status == WINHTTP_CALLBACK_STATUS_REQUEST_ERROR) {
      return Error::Of(ErrorCode::kNetwork,
                       std::string(what) + " failed with " + std::to_string(state.error));
    }
    if (state.status != expected) {
      return Error::Of(ErrorCode::kNetwork, std::string(what) + " ended unexpectedly");
    }
    bytes_out = state.bytes;
    return Error{};
  };

  Error result;
  DWORD unused_bytes = 0;
  prepare_async();
  LPVOID body_ptr = body.empty() ? WINHTTP_NO_REQUEST_DATA : const_cast<char*>(body.data());
  const DWORD body_len = static_cast<DWORD>(body.size());
  if (!WinHttpSendRequest(request, header.empty() ? WINHTTP_NO_ADDITIONAL_HEADERS : header.c_str(),
                          header.empty() ? 0 : static_cast<DWORD>(-1L), body_ptr, body_len,
                          body_len, context_val)) {
    bool pin_failed = false;
    {
      std::lock_guard<std::mutex> lock(state.mu);
      pin_failed = state.pin_mismatch;
    }
    result = pin_failed
                 ? Error::Of(ErrorCode::kPinMismatch,
                             "server certificate chain matched no configured pin")
                 : Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpSendRequest"));
  } else {
    result = wait_async(WINHTTP_CALLBACK_STATUS_SENDREQUEST_COMPLETE, "WinHttpSendRequest",
                        unused_bytes);
  }
  if (result.ok()) {
    prepare_async();
    if (!WinHttpReceiveResponse(request, nullptr)) {
      result = Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpReceiveResponse"));
    } else {
      result = wait_async(WINHTTP_CALLBACK_STATUS_HEADERS_AVAILABLE, "WinHttpReceiveResponse",
                          unused_bytes);
    }
  }
  DWORD status = 0;
  DWORD size = sizeof status;
  if (result.ok() &&
      !WinHttpQueryHeaders(request, WINHTTP_QUERY_STATUS_CODE | WINHTTP_QUERY_FLAG_NUMBER,
                           WINHTTP_HEADER_NAME_BY_INDEX, &status, &size,
                           WINHTTP_NO_HEADER_INDEX)) {
    result = Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpQueryHeaders"));
  }
  std::vector<std::string> cert_chain;
  if (result.ok() && keep_certificates_ && parts.nScheme == INTERNET_SCHEME_HTTPS) {
    ReadCertChain(request, cert_chain);
  }
  std::wstring retry_after;
  if (result.ok()) {
    DWORD bytes = 0;
    WinHttpQueryHeaders(request, WINHTTP_QUERY_RETRY_AFTER, WINHTTP_HEADER_NAME_BY_INDEX, nullptr,
                        &bytes, WINHTTP_NO_HEADER_INDEX);
    if (bytes > 0) {
      retry_after.resize(bytes / sizeof(wchar_t));
      if (WinHttpQueryHeaders(request, WINHTTP_QUERY_RETRY_AFTER, WINHTTP_HEADER_NAME_BY_INDEX,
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
  while (result.ok()) {
    if (ctx.Done()) {
      result = Error::Of(ErrorCode::kCancelled);
      break;
    }
    DWORD available = 0;
    prepare_async();
    if (!WinHttpQueryDataAvailable(request, nullptr)) {
      result = Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpQueryDataAvailable"));
      break;
    }
    result = wait_async(WINHTTP_CALLBACK_STATUS_DATA_AVAILABLE, "WinHttpQueryDataAvailable",
                        available);
    if (!result.ok()) break;
    if (available == 0) break;
    if (!streaming && available > kMaxResponseBytes - response.size()) {
      result = Error::Of(ErrorCode::kNetwork, "response larger than the SDK accepts");
      break;
    }
    std::string& into = streaming ? piece : response;
    const size_t at = streaming ? 0 : response.size();
    into.resize(at + available);
    DWORD read = 0;
    prepare_async();
    if (!WinHttpReadData(request, into.data() + at, available, nullptr)) {
      result = Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpReadData"));
      break;
    }
    result = wait_async(WINHTTP_CALLBACK_STATUS_READ_COMPLETE, "WinHttpReadData", read);
    if (!result.ok()) break;
    into.resize(at + read);
    if (streaming && !sink(piece)) {
      result = Error::Of(ErrorCode::kNetwork, "the body was refused while it arrived");
      break;
    }
  }
  close_request();
  if (!result.ok()) {
    if (result.code == ErrorCode::kPinMismatch) return result;
    if (ctx.Done()) return Error::Of(ErrorCode::kCancelled);
    return result;
  }
  out.status = static_cast<int>(status);
  out.body = std::move(response);
  out.retry_after = util::Narrow(retry_after);
  out.cert_chain = std::move(cert_chain);
  return Error{};
}

}

std::unique_ptr<Transport> NewWinHttpTransport(int64_t connect_timeout_ms, bool keep_certificates,
                                               PreSendPinCheck pin_check) {
  HINTERNET session = WinHttpOpen(L"HexLM-SDK", WINHTTP_ACCESS_TYPE_AUTOMATIC_PROXY,
                                  WINHTTP_NO_PROXY_NAME, WINHTTP_NO_PROXY_BYPASS,
                                  WINHTTP_FLAG_ASYNC);
  if (!session) return nullptr;
#ifdef WINHTTP_OPTION_ENABLE_HTTP_PROTOCOL
  // Enable HTTP/2 on Windows 10+ when supported; older builds fall back to HTTP/1.1 keep-alive.
  DWORD protocol = WINHTTP_PROTOCOL_FLAG_HTTP2;
  WinHttpSetOption(session, WINHTTP_OPTION_ENABLE_HTTP_PROTOCOL, &protocol, sizeof protocol);
#endif
  return std::make_unique<WinHttpTransport>(session, connect_timeout_ms, keep_certificates,
                                            std::move(pin_check));
}

}
