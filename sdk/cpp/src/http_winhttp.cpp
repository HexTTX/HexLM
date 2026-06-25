#include "client.hpp"

#if defined(_WIN32)
#include <windows.h>
#include <winhttp.h>
#endif

#include <algorithm>
#include <cctype>
#include <sstream>
#include <string>
#include <vector>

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

std::string narrow(const std::wstring& value) {
    if (value.empty()) {
        return {};
    }
    const int count = WideCharToMultiByte(CP_UTF8, 0, value.c_str(), static_cast<int>(value.size()), nullptr, 0, nullptr, nullptr);
    std::string result(static_cast<size_t>(count), '\0');
    WideCharToMultiByte(CP_UTF8, 0, value.c_str(), static_cast<int>(value.size()), result.data(), count, nullptr, nullptr);
    return result;
}

std::string lowercase_ascii(std::string value) {
    std::transform(value.begin(), value.end(), value.begin(), [](unsigned char ch) {
        return static_cast<char>(std::tolower(ch));
    });
    return value;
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

    DWORD header_size = 0;
    WinHttpQueryHeaders(request, WINHTTP_QUERY_RAW_HEADERS_CRLF, WINHTTP_HEADER_NAME_BY_INDEX, nullptr, &header_size, WINHTTP_NO_HEADER_INDEX);
    if (GetLastError() == ERROR_INSUFFICIENT_BUFFER && header_size > 0) {
        std::wstring headers_buffer(header_size / sizeof(wchar_t), L'\0');
        if (WinHttpQueryHeaders(request, WINHTTP_QUERY_RAW_HEADERS_CRLF, WINHTTP_HEADER_NAME_BY_INDEX, headers_buffer.data(), &header_size, WINHTTP_NO_HEADER_INDEX)) {
            std::wstring all_headers = headers_buffer.c_str();
            size_t pos = 0;
            while (pos < all_headers.size()) {
                size_t end = all_headers.find(L"\r\n", pos);
                if (end == std::wstring::npos) {
                    end = all_headers.size();
                }
                std::wstring line = all_headers.substr(pos, end - pos);
                pos = end + 2;
                const size_t colon = line.find(L':');
                if (colon == std::wstring::npos) {
                    continue;
                }
                std::string name = lowercase_ascii(narrow(line.substr(0, colon)));
                std::wstring value_w = line.substr(colon + 1);
                size_t value_start = value_w.find_first_not_of(L" \t");
                if (value_start != std::wstring::npos) {
                    value_w = value_w.substr(value_start);
                    const size_t value_end = value_w.find_last_not_of(L" \t");
                    if (value_end != std::wstring::npos) {
                        value_w = value_w.substr(0, value_end + 1);
                    }
                }
                response.headers[name] = narrow(value_w);
            }
        }
    }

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

HttpResponse http_get_json(const std::string& base_url,
                           const std::string& path,
                           const std::map<std::string, std::string>& headers,
                           int timeout_ms,
                           std::string* error) {
#if !defined(_WIN32)
    if (error != nullptr) { *error = "WinHTTP transport is only available on Windows"; }
    return {};
#else
    bool secure = false;
    std::wstring host;
    INTERNET_PORT port = 0;
    if (!parse_base_url(base_url, &secure, &host, &port)) {
        if (error != nullptr) *error = "invalid base_url";
        return {};
    }

    HINTERNET session = WinHttpOpen(L"HexLM C++ SDK/0.1", WINHTTP_ACCESS_TYPE_DEFAULT_PROXY,
                                    WINHTTP_NO_PROXY_NAME, WINHTTP_NO_PROXY_BYPASS, 0);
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
    HINTERNET request = WinHttpOpenRequest(connect, L"GET", wide_path.c_str(), nullptr,
                                           WINHTTP_NO_REFERER, WINHTTP_DEFAULT_ACCEPT_TYPES, flags);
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

    BOOL ok = WinHttpSendRequest(request, header_block.c_str(), static_cast<DWORD>(header_block.size()),
                                 WINHTTP_NO_REQUEST_DATA, 0, WINHTTP_IGNORE_REQUEST_TOTAL_LENGTH, 0);
    if (ok) {
        ok = WinHttpReceiveResponse(request, nullptr);
    }
    if (!ok) {
        WinHttpCloseHandle(request);
        WinHttpCloseHandle(connect);
        WinHttpCloseHandle(session);
        if (error != nullptr) *error = "WinHTTP GET request failed";
        return {};
    }

    HttpResponse response;
    DWORD status = 0;
    DWORD status_size = sizeof(status);
    WinHttpQueryHeaders(request, WINHTTP_QUERY_STATUS_CODE | WINHTTP_QUERY_FLAG_NUMBER,
                        nullptr, &status, &status_size, nullptr);
    response.status_code = static_cast<int>(status);

    DWORD header_size = 0;
    WinHttpQueryHeaders(request, WINHTTP_QUERY_RAW_HEADERS_CRLF, WINHTTP_HEADER_NAME_BY_INDEX,
                        nullptr, &header_size, WINHTTP_NO_HEADER_INDEX);
    if (GetLastError() == ERROR_INSUFFICIENT_BUFFER && header_size > 0) {
        std::wstring headers_buffer(header_size / sizeof(wchar_t), L'\0');
        if (WinHttpQueryHeaders(request, WINHTTP_QUERY_RAW_HEADERS_CRLF, WINHTTP_HEADER_NAME_BY_INDEX,
                                headers_buffer.data(), &header_size, WINHTTP_NO_HEADER_INDEX)) {
            std::wstring all_headers = headers_buffer.c_str();
            size_t pos = 0;
            while (pos < all_headers.size()) {
                size_t end = all_headers.find(L"\r\n", pos);
                if (end == std::wstring::npos) end = all_headers.size();
                std::wstring line = all_headers.substr(pos, end - pos);
                pos = end + 2;
                const size_t colon = line.find(L':');
                if (colon == std::wstring::npos) continue;
                std::string name = lowercase_ascii(narrow(line.substr(0, colon)));
                std::wstring value_w = line.substr(colon + 1);
                size_t value_start = value_w.find_first_not_of(L" \t");
                if (value_start != std::wstring::npos) {
                    value_w = value_w.substr(value_start);
                    const size_t value_end = value_w.find_last_not_of(L" \t");
                    if (value_end != std::wstring::npos) value_w = value_w.substr(0, value_end + 1);
                }
                response.headers[name] = narrow(value_w);
            }
        }
    }

    for (;;) {
        DWORD available = 0;
        if (!WinHttpQueryDataAvailable(request, &available) || available == 0) break;
        std::string chunk(available, '\0');
        DWORD read = 0;
        if (!WinHttpReadData(request, chunk.data(), available, &read) || read == 0) break;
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
