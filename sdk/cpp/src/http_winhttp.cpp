#include "client.hpp"

#if defined(_WIN32)
#include <windows.h>
#include <winhttp.h>
#endif

#include <sstream>
#include <string>

namespace hexmlm {

#if defined(_WIN32)
namespace {

std::wstring widen(const std::string& value) {
    if (value.empty()) {
        return {};
    }
    const int count = MultiByteToWideChar(CP_UTF8, 0, value.c_str(), static_cast<int>(value.size()), nullptr, 0);
    std::wstring result(static_cast<size_t>(count), L'\0');
    MultiByteToWideChar(CP_UTF8, 0, value.c_str(), static_cast<int>(value.size()), result.data(), count);
    return result;
}

bool parse_base_url(const std::string& base_url, bool* secure, std::wstring* host, INTERNET_PORT* port) {
    URL_COMPONENTS parts{};
    parts.dwStructSize = sizeof(parts);
    wchar_t host_buffer[256]{};
    parts.lpszHostName = host_buffer;
    parts.dwHostNameLength = static_cast<DWORD>(std::size(host_buffer));

    const std::wstring wide_url = widen(base_url);
    if (!WinHttpCrackUrl(wide_url.c_str(), static_cast<DWORD>(wide_url.size()), 0, &parts)) {
        return false;
    }
    *secure = parts.nScheme == INTERNET_SCHEME_HTTPS;
    *host = std::wstring(parts.lpszHostName, parts.dwHostNameLength);
    *port = parts.nPort;
    return true;
}

} // namespace
#endif

HttpResponse http_post_json(const std::string& base_url,
                            const std::string& path,
                            const std::string& body,
                            const std::map<std::string, std::string>& headers,
                            int timeout_ms,
                            std::string* error) {
#if !defined(_WIN32)
    if (error != nullptr) {
        *error = "WinHTTP transport is only available on Windows";
    }
    return {};
#else
    bool secure = false;
    std::wstring host;
    INTERNET_PORT port = 0;
    if (!parse_base_url(base_url, &secure, &host, &port)) {
        if (error != nullptr) *error = "invalid base_url";
        return {};
    }

    HINTERNET session = WinHttpOpen(L"HexLM C++ SDK/0.1", WINHTTP_ACCESS_TYPE_DEFAULT_PROXY, WINHTTP_NO_PROXY_NAME, WINHTTP_NO_PROXY_BYPASS, 0);
    if (session == nullptr) {
        if (error != nullptr) *error = "WinHttpOpen failed";
        return {};
    }
    WinHttpSetTimeouts(session, timeout_ms, timeout_ms, timeout_ms, timeout_ms);

    HINTERNET connect = WinHttpConnect(session, host.c_str(), port, 0);
    if (connect == nullptr) {
        WinHttpCloseHandle(session);
        if (error != nullptr) *error = "WinHttpConnect failed";
        return {};
    }

    const std::wstring wide_path = widen(path);
    DWORD flags = secure ? WINHTTP_FLAG_SECURE : 0;
    HINTERNET request = WinHttpOpenRequest(connect, L"POST", wide_path.c_str(), nullptr, WINHTTP_NO_REFERER, WINHTTP_DEFAULT_ACCEPT_TYPES, flags);
    if (request == nullptr) {
        WinHttpCloseHandle(connect);
        WinHttpCloseHandle(session);
        if (error != nullptr) *error = "WinHttpOpenRequest failed";
        return {};
    }

    std::wstring header_block;
    for (const auto& item : headers) {
        header_block += widen(item.first + ": " + item.second + "\r\n");
    }

    BOOL ok = WinHttpSendRequest(request,
                                 header_block.c_str(),
                                 static_cast<DWORD>(header_block.size()),
                                 const_cast<char*>(body.data()),
                                 static_cast<DWORD>(body.size()),
                                 static_cast<DWORD>(body.size()),
                                 0);
    if (ok) {
        ok = WinHttpReceiveResponse(request, nullptr);
    }
    if (!ok) {
        WinHttpCloseHandle(request);
        WinHttpCloseHandle(connect);
        WinHttpCloseHandle(session);
        if (error != nullptr) *error = "WinHTTP request failed";
        return {};
    }

    HttpResponse response;
    DWORD status = 0;
    DWORD status_size = sizeof(status);
    WinHttpQueryHeaders(request, WINHTTP_QUERY_STATUS_CODE | WINHTTP_QUERY_FLAG_NUMBER, nullptr, &status, &status_size, nullptr);
    response.status_code = static_cast<int>(status);

    for (;;) {
        DWORD available = 0;
        if (!WinHttpQueryDataAvailable(request, &available) || available == 0) {
            break;
        }
        std::string chunk(available, '\0');
        DWORD read = 0;
        if (!WinHttpReadData(request, chunk.data(), available, &read) || read == 0) {
            break;
        }
        chunk.resize(read);
        response.body += chunk;
    }

    WinHttpCloseHandle(request);
    WinHttpCloseHandle(connect);
    WinHttpCloseHandle(session);
    return response;
#endif
}

} // namespace hexmlm
