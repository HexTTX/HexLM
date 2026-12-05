#include "session/transport.h"

#include <windows.h>
#include <wincrypt.h>
#include <winhttp.h>

#pragma comment(lib, "crypt32.lib")
#pragma comment(lib, "winhttp.lib")

#include <algorithm>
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
  WinHttpTransport(HINTERNET session, int64_t connect_timeout_ms, bool keep_certificates)
      : session_(session),
        connect_timeout_ms_(connect_timeout_ms),
        keep_certificates_(keep_certificates) {}

  Error Send(std::string_view method, std::string_view url, std::string_view content_type,
             std::string_view body, const Ctx& ctx, HttpResponse& out,
             const BodySink& sink) override;

 private:
  std::shared_ptr<InternetHandle> ConnectionFor(const std::wstring& host, INTERNET_PORT port);

  // session_ is declared first so cached connection handles close before the session handle.
  InternetHandle session_;
  const int64_t connect_timeout_ms_;
  const bool keep_certificates_;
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

  const std::shared_ptr<InternetHandle> connection = ConnectionFor(host, parts.nPort);
  if (!connection || !connection->get()) {
    return Error::Of(ErrorCode::kNetwork, LastErrorText("WinHttpConnect"));
  }
  const std::wstring verb = util::Widen(method);
  const DWORD flags = parts.nScheme == INTERNET_SCHEME_HTTPS ? WINHTTP_FLAG_SECURE : 0;
  HINTERNET raw = WinHttpOpenRequest(connection->get(), verb.c_str(), path.c_str(), nullptr,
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
  std::vector<std::string> cert_chain;
  if (result.ok() && keep_certificates_ && parts.nScheme == INTERNET_SCHEME_HTTPS) {
    ReadCertChain(raw, cert_chain);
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
  out.cert_chain = std::move(cert_chain);
  return Error{};
}

}

std::unique_ptr<Transport> NewWinHttpTransport(int64_t connect_timeout_ms,
                                               bool keep_certificates) {
  HINTERNET session = WinHttpOpen(L"HexLM-SDK", WINHTTP_ACCESS_TYPE_AUTOMATIC_PROXY,
                                  WINHTTP_NO_PROXY_NAME, WINHTTP_NO_PROXY_BYPASS, 0);
  if (!session) return nullptr;
#ifdef WINHTTP_OPTION_ENABLE_HTTP_PROTOCOL
  // Enable HTTP/2 on Windows 10+ when supported; older builds fall back to HTTP/1.1 keep-alive.
  DWORD protocol = WINHTTP_PROTOCOL_FLAG_HTTP2;
  WinHttpSetOption(session, WINHTTP_OPTION_ENABLE_HTTP_PROTOCOL, &protocol, sizeof protocol);
#endif
  return std::make_unique<WinHttpTransport>(session, connect_timeout_ms, keep_certificates);
}

}
