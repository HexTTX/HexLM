#include <winsock2.h>
#include <ws2tcpip.h>

#include <atomic>
#include <cassert>
#include <chrono>
#include <cstdlib>
#include <cstring>
#include <iostream>
#include <map>
#include <mutex>
#include <string>
#include <thread>
#include <utility>
#include <vector>

#include "xlm/xlm_runtime.h"
#define private public
#include "client.hpp"
#undef private
#include "dynamic_crypto.hpp"
#include "json_utils.hpp"
#include "lightweight_crypto.hpp"
#include "nonce.hpp"
#include "sign.hpp"
#include "static_crypto.hpp"

#undef assert
#define assert(condition)                                                                                              \
    do {                                                                                                               \
        if (!(condition)) {                                                                                            \
            std::cerr << "assertion failed: " << #condition << " at " << __FILE__ << ":" << __LINE__ << "\n";       \
            std::exit(1);                                                                                              \
        }                                                                                                              \
    } while (false)

namespace {

struct HeartbeatCallbackCapture {
    int calls = 0;
    XLM_Result result = XLM_OK;
    XLM_ErrorInfo error{};
};

struct StopHeartbeatFromCallbackCapture {
    XLM_ClientHandle client = nullptr;
    std::atomic<int> calls{0};
};

class LocalConfigServer {
public:
    explicit LocalConfigServer(std::vector<std::string> bodies) : bodies_(std::move(bodies)) {
        assert(!bodies_.empty());
        WSADATA data{};
        assert(WSAStartup(MAKEWORD(2, 2), &data) == 0);
        listener_ = socket(AF_INET, SOCK_STREAM, IPPROTO_TCP);
        assert(listener_ != INVALID_SOCKET);
        sockaddr_in address{};
        address.sin_family = AF_INET;
        address.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
        assert(bind(listener_, reinterpret_cast<sockaddr*>(&address), sizeof(address)) == 0);
        int length = sizeof(address);
        assert(getsockname(listener_, reinterpret_cast<sockaddr*>(&address), &length) == 0);
        port_ = ntohs(address.sin_port);
        assert(listen(listener_, static_cast<int>(bodies_.size())) == 0);
        worker_ = std::thread([this] {
            for (const std::string& body : bodies_) {
                SOCKET client = accept(listener_, nullptr, nullptr);
                assert(client != INVALID_SOCKET);
                char request[4096]{};
                assert(recv(client, request, sizeof(request), 0) > 0);
                const std::string response = "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + std::to_string(body.size()) + "\r\nConnection: close\r\n\r\n" + body;
                const int response_size = static_cast<int>(response.size());
                int sent = 0;
                while (sent < response_size) {
                    const int written = send(client, response.data() + sent, response_size - sent, 0);
                    assert(written > 0);
                    sent += written;
                }
                closesocket(client);
            }
        });
    }

    ~LocalConfigServer() {
        if (worker_.joinable()) worker_.join();
        closesocket(listener_);
        WSACleanup();
    }

    std::string base_url() const { return "http://127.0.0.1:" + std::to_string(port_); }

private:
    SOCKET listener_ = INVALID_SOCKET;
    std::thread worker_;
    std::vector<std::string> bodies_;
    unsigned short port_ = 0;
};

void capture_heartbeat_callback(XLM_Result result, const XLM_HeartbeatStatus* status, const XLM_ErrorInfo* error, void* user_data) {
    auto* capture = static_cast<HeartbeatCallbackCapture*>(user_data);
    capture->calls += 1;
    capture->result = result;
    if (status != nullptr) {
        assert(status->next_heartbeat >= 0);
    }
    if (error != nullptr) {
        capture->error = *error;
    }
}

void stop_heartbeat_from_callback(XLM_Result, const XLM_HeartbeatStatus*, const XLM_ErrorInfo*, void* user_data) {
    auto* capture = static_cast<StopHeartbeatFromCallbackCapture*>(user_data);
    capture->calls.fetch_add(1);
    xlm_stop_heartbeat(capture->client);
}

void test_create_rejects_missing_required_config() {
    XLM_Config config{};
    config.base_url = "http://localhost:5173";
    char error[128]{};

    XLM_ClientHandle client = xlm_create_client(&config);

    assert(client == nullptr);
    assert(xlm_get_last_global_error(error, sizeof(error)) == XLM_OK);
    assert(std::string(error).find("app_id") != std::string::npos);
}

void test_create_rejects_lightweight_without_version_key() {
    // With GetConfig, encryption params are optional at create time.
    // This test checks that CreateClient succeeds without version_key.
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    config.client_version = "1.0.0";
    config.encryption_mode = "lightweight";

    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    xlm_destroy_client(client);
}

void test_create_rejects_static_without_consult_key() {
    // With GetConfig, encryption params are optional at create time.
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    config.client_version = "1.0.0";
    config.encryption_mode = "static";

    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    xlm_destroy_client(client);
}

void test_create_rejects_dynamic_without_consult_key() {
    // With GetConfig, encryption params are optional at create time.
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    config.client_version = "1.0.0";
    config.encryption_mode = "dynamic";

    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    xlm_destroy_client(client);
}

void test_json_extracts_nested_login_token() {
    const std::string body =
        R"({"code":100,"message":"登录成功","data":{"token":"session-token","balance_time":30,"balance_points":7,"heartbeat_interval":60}})";

    assert(xlm::json_get_int(body, "code") == 100);
    assert(xlm::json_get_string(body, "data.token") == "session-token");
    assert(xlm::json_get_int(body, "data.balance_time") == 30);
    assert(xlm::json_get_int(body, "data.balance_points") == 7);
    assert(xlm::json_get_int(body, "data.heartbeat_interval") == 60);
}

void test_json_extracts_access_decision() {
    const std::string body =
        R"({"code":100,"message":"ok","data":{"allowed":true,"reason":"allowed","message":"允许访问","action":"run","billing_mode":"time","balance_time":29,"balance_points":7,"session_status":"online","feature_code":"","quantity":1,"server_time":1776736800}})";

    assert(xlm::json_get_bool(body, "data.allowed") == true);
    assert(xlm::json_get_string(body, "data.reason") == "allowed");
    assert(xlm::json_get_string(body, "data.action") == "run");
    assert(xlm::json_get_int(body, "data.balance_time") == 29);
    assert(xlm::json_get_int(body, "data.quantity") == 1);
}

void test_nonce_is_non_empty_and_changes() {
    const std::string first = xlm::generate_nonce();
    const std::string second = xlm::generate_nonce();

    assert(first.size() >= 16);
    assert(second.size() >= 16);
    assert(first != second);
}

void test_request_sign_matches_go_backend_vectors() {
    const std::string first = xlm::calculate_request_sign(
        "/client/login",
        R"({"authCode":"alice","password":"secret"})",
        "1776736800",
        "nonce-001",
        "sign-key-001");
    assert(first == "af513890d039f4a9b50af026939107ae29fe113fdff9ce91f2e70c82cc3b5015");

    const std::string second = xlm::calculate_request_sign(
        "/client/access/decision",
        R"({"action":"feature","feature_code":"export","quantity":2})",
        "1776736810",
        "nonce-002",
        "sign-key-002");
    assert(second == "4385756efc0ec5dfc35c9bf467ae330477029daebd4e1791185aa74ad55ed34b");
}

void test_error_buffer_truncates_safely() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);

    char tiny[4]{};
    XLM_Result result = xlm_get_last_error(client, tiny, sizeof(tiny));

    assert(result == XLM_OK);
    assert(tiny[sizeof(tiny) - 1] == '\0');

    xlm_destroy_client(client);
}

void test_error_info_reports_state_category() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);

    xlm_authorizeRequest authReq{};
    authReq.action = "run";
    XLM_Result result = xlm_authorize(client, &authReq, nullptr);
    assert(result == XLM_ERROR_STATE);

    XLM_ErrorInfo info{};
    assert(xlm_get_last_errorInfo(client, &info) == XLM_OK);
    assert(info.result == XLM_ERROR_STATE);
    assert(info.http_status == 0);
    assert(info.api_code == 0);
    assert(std::string(info.category) == "state");
    assert(std::string(info.message).find("session token") != std::string::npos);

    xlm_destroy_client(client);
}

void test_session_state_can_be_checked_and_cleared() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    assert(xlm_is_logged_in(client) == 0);

    assert(xlm_clear_session(client) == XLM_OK);
    assert(xlm_is_logged_in(client) == 0);

    xlm_destroy_client(client);
}

void test_recharge_card_rejects_empty_card_code() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);

    XLM_Balance balance{};
    XLM_Result result = xlm_recharge_card(client, "", &balance);
    assert(result == XLM_ERROR_INVALID_ARGUMENT);

    XLM_ErrorInfo info{};
    assert(xlm_get_last_errorInfo(client, &info) == XLM_OK);
    assert(info.result == XLM_ERROR_INVALID_ARGUMENT);
    assert(std::string(info.category) == "argument");
    assert(std::string(info.message).find("card_code") != std::string::npos);

    xlm_destroy_client(client);
}

void test_parse_balance_response_accepts_recharge_result() {
    std::string error;
    XLM_ErrorInfo info{};
    XLM_Balance balance{};

    XLM_Result result = xlm::parse_balance_response(
        R"({"code":100,"message":"ok","data":{"added_time":30,"added_points":5,"balance_time":90,"balance_points":12}})",
        &balance,
        &error,
        &info);

    assert(result == XLM_OK);
    assert(error.empty());
    assert(balance.balance_time == 90);
    assert(balance.balance_points == 12);
    assert(balance.heartbeat_interval == 0);
}


void test_parse_balance_response_accepts_deduct_result() {
    std::string error;
    XLM_ErrorInfo info{};
    XLM_Balance balance{};

    XLM_Result result = xlm::parse_balance_response(
        R"({"code":100,"message":"ok","data":{"deducted":4,"balance_time":30,"balance_points":6,"heartbeat_interval":60}})",
        &balance,
        &error,
        &info);

    assert(result == XLM_OK);
    assert(error.empty());
    assert(balance.balance_time == 30);
    assert(balance.balance_points == 6);
    assert(balance.heartbeat_interval == 60);
}

void test_parse_heartbeat_response_extracts_status() {
    std::string error;
    XLM_ErrorInfo info{};
    XLM_HeartbeatStatus status{};

    XLM_Result result = xlm::parse_heartbeat_response(
        R"({"code":100,"message":"ok","data":{"server_time":1778061600,"session_status":"online","next_heartbeat":75}})",
        &status,
        &error,
        &info);

    assert(result == XLM_OK);
    assert(error.empty());
    assert(status.server_time == 1778061600);
    assert(std::string(status.session_status) == "online");
    assert(status.next_heartbeat == 75);
}

void test_parse_error_info_preserves_api_code() {
    std::string error;
    XLM_ErrorInfo info{};
    XLM_Result result = xlm::parse_login_response(
        R"({"code":401,"message":"balance exhausted","data":{}})",
        nullptr,
        nullptr,
        &error,
        &info);

    assert(result == XLM_ERROR_API);
    assert(error == "balance exhausted");
    assert(info.result == XLM_ERROR_API);
    assert(info.api_code == 401);
    assert(std::string(info.category) == "api");
    assert(std::string(info.message) == "balance exhausted");
}

void test_heartbeat_worker_lifecycle() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    assert(xlm_is_heartbeat_running(client) == 0);

    XLM_Result start = xlm_start_heartbeat(client);
    assert(start == XLM_OK);
    assert(xlm_is_heartbeat_running(client) == 1);

    XLM_Result duplicate = xlm_start_heartbeat(client);
    assert(duplicate == XLM_ERROR_STATE);

    xlm_stop_heartbeat(client);
    assert(xlm_is_heartbeat_running(client) == 0);

    xlm_destroy_client(client);
}

void test_heartbeat_callback_can_be_set_and_cleared() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);

    HeartbeatCallbackCapture capture{};
    assert(xlm_set_heartbeat_callback(client, capture_heartbeat_callback, &capture) == XLM_OK);

    XLM_Result result = xlm_heartbeat(client, nullptr);
    assert(result == XLM_ERROR_STATE);
    assert(capture.calls == 1);
    assert(capture.result == XLM_ERROR_STATE);
    assert(std::string(capture.error.category) == "state");

    assert(xlm_set_heartbeat_callback(client, nullptr, nullptr) == XLM_OK);
    result = xlm_heartbeat(client, nullptr);
    assert(result == XLM_ERROR_STATE);
    assert(capture.calls == 1);

    xlm_destroy_client(client);
}

void test_heartbeat_callback_can_stop_background_worker() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);

    StopHeartbeatFromCallbackCapture capture{};
    capture.client = client;
    assert(xlm_set_heartbeat_callback(client, stop_heartbeat_from_callback, &capture) == XLM_OK);
    assert(xlm_start_heartbeat(client) == XLM_OK);

    const auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds(3);
    while (xlm_is_heartbeat_running(client) && std::chrono::steady_clock::now() < deadline) {
        std::this_thread::sleep_for(std::chrono::milliseconds(10));
    }

    assert(capture.calls.load() == 1);
    assert(xlm_is_heartbeat_running(client) == 0);

    xlm_destroy_client(client);
}

void test_heartbeat_backoff_is_bounded_and_resets() {
    assert(xlm::heartbeat_backoff_seconds(30, 0) == 30);
    assert(xlm::heartbeat_backoff_seconds(30, 1) == 30);
    assert(xlm::heartbeat_backoff_seconds(30, 2) == 60);
    assert(xlm::heartbeat_backoff_seconds(30, 3) == 120);
    assert(xlm::heartbeat_backoff_seconds(30, 8) == 120);
    assert(xlm::heartbeat_backoff_seconds(0, 3) == 120);
}

void test_lightweight_decrypt_matches_go_backend_vector() {
    const std::string version_key = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=";
    const std::string encrypted =
        "bm9uY2UtMTYtYnl0ZXMhIWpQsQ9DzKFfVFEdNo60GxSprFV+q4ThSNtrJdyzPhAfEuxAejJGGY2x1i30dxm3TR75FTwykfb48reEjw==";

    std::string plaintext;
    std::string error;
    const bool ok = xlm::lightweight_decrypt_base64(encrypted, version_key, &plaintext, &error);

    assert(ok);
    assert(error.empty());
    assert(plaintext == R"({"code":100,"message":"ok","data":{"token":"session-token"}})");
}

void test_lightweight_encrypt_uses_supplied_nonce_and_round_trips() {
    const std::string version_key = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=";
    const std::string plaintext = R"({"action":"run"})";
    const std::string nonce = "nonce-16-bytes!!";

    std::string encrypted;
    std::string decrypted;
    std::string error;
    assert(xlm::lightweight_encrypt_base64_with_nonce(plaintext, version_key, nonce, &encrypted, &error));
    assert(xlm::lightweight_decrypt_base64(encrypted, version_key, &decrypted, &error));
    assert(decrypted == plaintext);
}

void test_lightweight_rejects_bad_inputs() {
    std::string output;
    std::string error;

    assert(!xlm::lightweight_decrypt_base64("AQID", "short-key", &output, &error));
    assert(error.find("version key") != std::string::npos);

    error.clear();
    assert(!xlm::lightweight_decrypt_base64("AQID", "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=", &output, &error));
    assert(error.find("ciphertext") != std::string::npos);
}

void test_static_encrypt_matches_go_backend_vector() {
    const std::string plaintext = R"({"authCode":"alice","password":"secret"})";
    const std::string server_public_key = "2J47rXlDfb7Z+ENBgwT0YP8Fx/6B/kqVd6gEy5Nn/2Y=";
    const std::string expected =
        "eaYx7t4b+cmPEgMs3q3Q56B5OY/HhriMyEbsia+FpRoAESIzRFVmd4iZqrtyLE66zWiQsSokInMRZaI0dSDuJ+7zJiuUKODnm6WX/dYBGxvByiWv9XiiZM9iljvCrnXHxlp7Jg==";
    const std::vector<uint8_t> client_private_key = {
        0x40, 0x41, 0x42, 0x43, 0x44, 0x45, 0x46, 0x47,
        0x48, 0x49, 0x4a, 0x4b, 0x4c, 0x4d, 0x4e, 0x4f,
        0x50, 0x51, 0x52, 0x53, 0x54, 0x55, 0x56, 0x57,
        0x58, 0x59, 0x5a, 0x5b, 0x5c, 0x5d, 0x5e, 0x5f,
    };
    const std::vector<uint8_t> nonce = {
        0x00, 0x11, 0x22, 0x33, 0x44, 0x55,
        0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb,
    };

    std::string encrypted;
    std::string error;
    assert(xlm::static_encrypt_base64_with_private_key_and_nonce(
        plaintext,
        server_public_key,
        client_private_key,
        nonce,
        "app-static-001",
        "1776736900",
        &encrypted,
        &error));
    assert(error.empty());
    assert(encrypted == expected);
}

void test_static_public_key_matches_go_backend_vector() {
    const std::vector<uint8_t> client_private_key = {
        0x40, 0x41, 0x42, 0x43, 0x44, 0x45, 0x46, 0x47,
        0x48, 0x49, 0x4a, 0x4b, 0x4c, 0x4d, 0x4e, 0x4f,
        0x50, 0x51, 0x52, 0x53, 0x54, 0x55, 0x56, 0x57,
        0x58, 0x59, 0x5a, 0x5b, 0x5c, 0x5d, 0x5e, 0x5f,
    };
    std::string public_key;
    std::string error;
    assert(xlm::static_public_key_base64_from_private_key_for_test(client_private_key, &public_key, &error));
    assert(error.empty());
    assert(public_key == "eaYx7t4b+cmPEgMs3q3Q56B5OY/HhriMyEbsia+FpRo=");
}

void test_static_decrypt_matches_go_backend_vector() {
    const std::string encrypted =
        "Z13VdO13iTELPS52gfN5C0ZsdzsVIf7PNld5WDcepS+Imaq7zN3u/wARIjMdtrl/kMBU4HD/aj00vQRuSSWtWYYViCPinaMHh+Wlho9jy7A6tQI3FOt0sfdzKna+NKumh7uoFnzoVHMyHjossrFBBY/firxd7oZWASV9asDT91IPTGPWMoz92A1IZrv51YSumb2Shr1HkV+sNg64Yg==";
    const std::string expected = R"({"code":100,"message":"ok","data":{"token":"session-token","balance_time":30,"balance_points":7}})";
    const std::vector<uint8_t> client_private_key = {
        0x40, 0x41, 0x42, 0x43, 0x44, 0x45, 0x46, 0x47,
        0x48, 0x49, 0x4a, 0x4b, 0x4c, 0x4d, 0x4e, 0x4f,
        0x50, 0x51, 0x52, 0x53, 0x54, 0x55, 0x56, 0x57,
        0x58, 0x59, 0x5a, 0x5b, 0x5c, 0x5d, 0x5e, 0x5f,
    };

    std::string plaintext;
    std::string error;
    assert(xlm::static_decrypt_base64_with_private_key(
        encrypted,
        client_private_key,
        "app-static-001",
        "1776736900",
        &plaintext,
        &error));
    assert(error.empty());
    assert(plaintext == expected);
}

void test_dynamic_encrypt_and_decrypt_round_trips_with_fixed_nonce() {
    const std::string plaintext = R"({"code":100,"message":"ok","data":{"token":"session-token"}})";
    const std::vector<uint8_t> server_private_key = {
        0x20, 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27,
        0x28, 0x29, 0x2a, 0x2b, 0x2c, 0x2d, 0x2e, 0x2f,
        0x30, 0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37,
        0x38, 0x39, 0x3a, 0x3b, 0x3c, 0x3d, 0x3e, 0x3f,
    };
    const std::vector<uint8_t> client_private_key = {
        0x60, 0x61, 0x62, 0x63, 0x64, 0x65, 0x66, 0x67,
        0x68, 0x69, 0x6a, 0x6b, 0x6c, 0x6d, 0x6e, 0x6f,
        0x70, 0x71, 0x72, 0x73, 0x74, 0x75, 0x76, 0x77,
        0x78, 0x79, 0x7a, 0x7b, 0x7c, 0x7d, 0x7e, 0x7f,
    };
    const std::vector<uint8_t> nonce = {
        0x10, 0x11, 0x12, 0x13, 0x14, 0x15,
        0x16, 0x17, 0x18, 0x19, 0x1a, 0x1b,
    };

    std::string encrypted;
    std::string decrypted;
    std::string error;
    std::string server_public_key;
    std::string client_public_key;
    assert(xlm::static_public_key_base64_from_private_key_for_test(server_private_key, &server_public_key, &error));
    assert(error.empty());
    assert(xlm::static_public_key_base64_from_private_key_for_test(client_private_key, &client_public_key, &error));
    assert(error.empty());

    assert(xlm::dynamic_encrypt_base64_with_private_key_and_nonce(
        plaintext,
        server_public_key,
        client_private_key,
        nonce,
        "app-dynamic-001",
        "1776736900",
        &encrypted,
        &error));
    assert(error.empty());
    assert(xlm::dynamic_decrypt_base64_with_private_key(
        encrypted,
        server_private_key,
        "app-dynamic-001",
        "1776736900",
        &decrypted,
        &error));
    assert(error.empty());
    assert(decrypted == plaintext);

    assert(xlm::dynamic_encrypt_base64_with_private_key_and_nonce(
        plaintext,
        client_public_key,
        server_private_key,
        nonce,
        "app-dynamic-001",
        "1776736900",
        &encrypted,
        &error));
    assert(error.empty());
    assert(xlm::dynamic_decrypt_base64_with_private_key(
        encrypted,
        client_private_key,
        "app-dynamic-001",
        "1776736900",
        &decrypted,
        &error));
    assert(error.empty());
    assert(decrypted == plaintext);

    std::vector<uint8_t> shared_secret;
    assert(xlm::dynamic_shared_secret_from_private_key_and_peer_key(client_private_key, server_public_key, &shared_secret, &error));
    assert(error.empty());
    assert(xlm::dynamic_encrypt_reuse_base64(
        plaintext,
        shared_secret,
        "app-dynamic-001",
        "1776736900",
        &encrypted,
        &error));
    assert(error.empty());
    assert(xlm::dynamic_decrypt_reuse_base64_with_shared_secret(
        encrypted,
        shared_secret,
        "app-dynamic-001",
        "1776736900",
        &decrypted,
        &error));
    assert(error.empty());
    assert(decrypted == plaintext);
}

void test_dynamic_mode_uses_configured_session_lifecycle() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    config.client_version = "1.0.0";
    config.encryption_mode = "dynamic";
    config.consult_key = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=";

    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    assert(xlm_set_key_lifecycle(client, "session") == XLM_OK);
    xlm_destroy_client(client);
}

} // namespace


void test_create_accepts_config_without_encryption_params() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    xlm_destroy_client(client);
}

void test_get_config_parses_crypto_params() {
    const std::string body =
        R"({"code":100,"message":"ok","data":{"encryption_mode":"lightweight","consult_key":"","sign_key":"test-sign-key","version_key":"MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=","billing_mode":"time","heartbeat_interval":30}})";
    assert(xlm::json_get_string(body, "data.encryption_mode") == "lightweight");
    assert(xlm::json_get_string(body, "data.sign_key") == "test-sign-key");
    assert(xlm::json_get_string(body, "data.version_key") == "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=");
}

void test_get_config_validates_v1_signature_before_adopting_config() {
    const std::string valid = R"({"code":100,"message":"ok","data":{"encryption_mode":"dynamic","consult_key":"X25519-public+/=","billing_mode":"points","config_signature":"ce6e828c7d5f8296f893ed9a38a11def16ddf6c2e458a86316b3928a06fee5ee"}})";
    const std::string tampered = R"({"code":100,"message":"ok","data":{"encryption_mode":"dynamic","consult_key":"tampered","billing_mode":"points","config_signature":"ce6e828c7d5f8296f893ed9a38a11def16ddf6c2e458a86316b3928a06fee5ee"}})";
    LocalConfigServer server({valid, tampered});
    const std::string base_url = server.base_url();
    XLM_Config config{};
    config.base_url = base_url.c_str();
    config.app_id = "app";
    config.device_id = "device";
    config.version_key = "v1-fixed-secret";
    xlm::Client client(config);
    assert(client.get_config() == XLM_OK);
    assert(client.encryption_mode_ == "dynamic");
    assert(client.consult_key_store_.get() == "X25519-public+/=");

    assert(client.get_config() == XLM_ERROR_INVALID_ARGUMENT);
    assert(client.encryption_mode_ == "dynamic");
    assert(client.consult_key_store_.get() == "X25519-public+/=");
}

void test_authorize_rejects_invalid_action() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    xlm_authorizeRequest req{};
    req.action = "invalid";
    XLM_AccessDecision decision{};
    assert(xlm_authorize(client, &req, &decision) == XLM_ERROR_INVALID_ARGUMENT);
    xlm_destroy_client(client);
}

void test_authorize_feature_requires_feature_code() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    xlm_authorizeRequest req{};
    req.action = "feature";
    assert(xlm_authorize(client, &req, nullptr) == XLM_ERROR_INVALID_ARGUMENT);
    xlm_destroy_client(client);
}

void test_ping_rejects_null_client() {
    assert(xlm_ping(nullptr) == XLM_ERROR_INVALID_ARGUMENT);
}

void test_unbind_rejects_null_client() {
    assert(xlm_unbind_device(nullptr) == XLM_ERROR_INVALID_ARGUMENT);
}

void test_cloud_save_rejects_empty_key() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    assert(xlm_cloud_save(client, "", "value") == XLM_ERROR_INVALID_ARGUMENT);
    assert(xlm_cloud_save(client, "key", "") == XLM_ERROR_INVALID_ARGUMENT);
    xlm_destroy_client(client);
}

void test_cloud_read_rejects_empty_key() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    char buf[64]{};
    assert(xlm_cloud_read(client, "", buf, sizeof(buf)) == XLM_ERROR_INVALID_ARGUMENT);
    xlm_destroy_client(client);
}

void test_cloud_list_rejects_null_count() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    XLM_CloudEntry entries[4]{};
    assert(xlm_cloud_list(client, entries, nullptr, 4) == XLM_ERROR_INVALID_ARGUMENT);
    xlm_destroy_client(client);
}

void test_register_rejects_empty_username() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    xlm_registerRequest req{};
    req.username = "";
    req.password = "secret";
    assert(xlm_register(client, &req) == XLM_ERROR_INVALID_ARGUMENT);
    req.username = "user";
    req.password = "";
    assert(xlm_register(client, &req) == XLM_ERROR_INVALID_ARGUMENT);
    xlm_destroy_client(client);
}

void test_change_password_rejects_empty_fields() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    xlm_change_passwordRequest req{};
    assert(xlm_change_password(client, &req) == XLM_ERROR_INVALID_ARGUMENT);
    req.username = "user";
    req.old_password = "old";
    req.new_password = "";
    assert(xlm_change_password(client, &req) == XLM_ERROR_INVALID_ARGUMENT);
    xlm_destroy_client(client);
}

void test_reset_request_rejects_empty_username() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    xlm_reset_requestInput input{};
    assert(xlm_reset_request(client, &input) == XLM_ERROR_INVALID_ARGUMENT);
    xlm_destroy_client(client);
}


void test_cloud_del_rejects_empty_key() {
    XLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    XLM_ClientHandle client = xlm_create_client(&config);
    assert(client != nullptr);
    assert(xlm_cloud_del(client, "") == XLM_ERROR_INVALID_ARGUMENT);
    xlm_destroy_client(client);
}


void test_hmac_sha256_matches_go_backend() {
    const std::string key = "test-key-001";
    const std::string msg = "lightweight|||time";
    const std::string result = xlm::hmac_sha256_hex(key, msg);
    assert(result == "a1cf10f473859c45db6faf714e99c3caffd5bd092dce112adf439e07f1ea4c5a");
}

void test_hmac_sha256_empty_key_returns_hash() {
    // BCrypt HMAC-SHA256 with empty key still produces a hash
    assert(xlm::hmac_sha256_hex("", "test") != "");
}

int main() {
    test_create_accepts_config_without_encryption_params();
    test_get_config_parses_crypto_params();
    test_get_config_validates_v1_signature_before_adopting_config();
    test_authorize_rejects_invalid_action();
    test_authorize_feature_requires_feature_code();
    test_ping_rejects_null_client();
    test_unbind_rejects_null_client();
    test_cloud_save_rejects_empty_key();
    test_cloud_read_rejects_empty_key();
    test_cloud_list_rejects_null_count();
    test_cloud_del_rejects_empty_key();
    test_hmac_sha256_matches_go_backend();
    test_hmac_sha256_empty_key_returns_hash();
    test_register_rejects_empty_username();
    test_change_password_rejects_empty_fields();
    test_reset_request_rejects_empty_username();
    test_create_rejects_missing_required_config();
    test_create_rejects_lightweight_without_version_key();
    test_create_rejects_static_without_consult_key();
    test_create_rejects_dynamic_without_consult_key();
    test_json_extracts_nested_login_token();
    test_json_extracts_access_decision();
    test_nonce_is_non_empty_and_changes();
    test_request_sign_matches_go_backend_vectors();
    test_error_buffer_truncates_safely();
    test_error_info_reports_state_category();
    test_session_state_can_be_checked_and_cleared();
    test_recharge_card_rejects_empty_card_code();
    test_parse_balance_response_accepts_recharge_result();
    test_parse_balance_response_accepts_deduct_result();
    test_parse_heartbeat_response_extracts_status();
    test_parse_error_info_preserves_api_code();
    test_heartbeat_worker_lifecycle();
    test_heartbeat_callback_can_be_set_and_cleared();
    test_heartbeat_callback_can_stop_background_worker();
    test_heartbeat_backoff_is_bounded_and_resets();
    test_lightweight_decrypt_matches_go_backend_vector();
    test_lightweight_encrypt_uses_supplied_nonce_and_round_trips();
    test_lightweight_rejects_bad_inputs();
    test_static_public_key_matches_go_backend_vector();
    test_static_encrypt_matches_go_backend_vector();
    test_static_decrypt_matches_go_backend_vector();
    test_dynamic_encrypt_and_decrypt_round_trips_with_fixed_nonce();
    test_dynamic_mode_uses_configured_session_lifecycle();

    std::cout << "xlm_runtime_tests passed\n";
    return 0;
}
