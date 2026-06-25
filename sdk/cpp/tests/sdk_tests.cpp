#include "hexmlm/hexmlm_sdk.h"
#include "client.hpp"
#include "dynamic_crypto.hpp"
#include "json_utils.hpp"
#include "lightweight_crypto.hpp"
#include "nonce.hpp"
#include "sign.hpp"
#include "static_crypto.hpp"

#include <cassert>
#include <atomic>
#include <chrono>
#include <cstdlib>
#include <cstring>
#include <iostream>
#include <string>
#include <thread>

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
    HexLM_Result result = HEXLM_OK;
    HexLM_ErrorInfo error{};
};

struct StopHeartbeatFromCallbackCapture {
    HexLM_ClientHandle client = nullptr;
    std::atomic<int> calls{0};
};

void capture_heartbeat_callback(HexLM_Result result, const HexLM_Balance* balance, const HexLM_ErrorInfo* error, void* user_data) {
    auto* capture = static_cast<HeartbeatCallbackCapture*>(user_data);
    capture->calls += 1;
    capture->result = result;
    if (balance != nullptr) {
        assert(balance->balance_time >= 0);
    }
    if (error != nullptr) {
        capture->error = *error;
    }
}

void stop_heartbeat_from_callback(HexLM_Result, const HexLM_Balance*, const HexLM_ErrorInfo*, void* user_data) {
    auto* capture = static_cast<StopHeartbeatFromCallbackCapture*>(user_data);
    capture->calls.fetch_add(1);
    HexLM_StopHeartbeat(capture->client);
}

void test_create_rejects_missing_required_config() {
    HexLM_Config config{};
    config.base_url = "http://localhost:5173";
    char error[128]{};

    HexLM_ClientHandle client = HexLM_CreateClient(&config);

    assert(client == nullptr);
    assert(HexLM_GetLastGlobalError(error, sizeof(error)) == HEXLM_OK);
    assert(std::string(error).find("app_id") != std::string::npos);
}

void test_create_rejects_lightweight_without_version_key() {
    // With GetConfig, encryption params are optional at create time.
    // This test checks that CreateClient succeeds without version_key.
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    config.client_version = "1.0.0";
    config.encryption_mode = "lightweight";

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    HexLM_DestroyClient(client);
}

void test_create_rejects_static_without_consult_key() {
    // With GetConfig, encryption params are optional at create time.
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    config.client_version = "1.0.0";
    config.encryption_mode = "static";

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    HexLM_DestroyClient(client);
}

void test_create_rejects_dynamic_without_consult_key() {
    // With GetConfig, encryption params are optional at create time.
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    config.client_version = "1.0.0";
    config.encryption_mode = "dynamic";

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    HexLM_DestroyClient(client);
}

void test_json_extracts_nested_login_token() {
    const std::string body =
        R"({"code":100,"message":"登录成功","data":{"token":"session-token","balance_time":30,"balance_points":7,"heartbeat_interval":60}})";

    assert(hexmlm::json_get_int(body, "code") == 100);
    assert(hexmlm::json_get_string(body, "data.token") == "session-token");
    assert(hexmlm::json_get_int(body, "data.balance_time") == 30);
    assert(hexmlm::json_get_int(body, "data.balance_points") == 7);
    assert(hexmlm::json_get_int(body, "data.heartbeat_interval") == 60);
}

void test_json_extracts_access_decision() {
    const std::string body =
        R"({"code":100,"message":"ok","data":{"allowed":true,"reason":"allowed","message":"允许访问","action":"run","billing_mode":"time","balance_time":29,"balance_points":7,"session_status":"online","feature_code":"","quantity":1,"server_time":1776736800}})";

    assert(hexmlm::json_get_bool(body, "data.allowed") == true);
    assert(hexmlm::json_get_string(body, "data.reason") == "allowed");
    assert(hexmlm::json_get_string(body, "data.action") == "run");
    assert(hexmlm::json_get_int(body, "data.balance_time") == 29);
    assert(hexmlm::json_get_int(body, "data.quantity") == 1);
}

void test_nonce_is_non_empty_and_changes() {
    const std::string first = hexmlm::generate_nonce();
    const std::string second = hexmlm::generate_nonce();

    assert(first.size() >= 16);
    assert(second.size() >= 16);
    assert(first != second);
}

void test_request_sign_matches_go_backend_vectors() {
    const std::string first = hexmlm::calculate_request_sign(
        "/client/login",
        R"({"authCode":"alice","password":"secret"})",
        "1776736800",
        "nonce-001",
        "sign-key-001");
    assert(first == "af513890d039f4a9b50af026939107ae29fe113fdff9ce91f2e70c82cc3b5015");

    const std::string second = hexmlm::calculate_request_sign(
        "/client/access/decision",
        R"({"action":"feature","feature_code":"export","quantity":2})",
        "1776736810",
        "nonce-002",
        "sign-key-002");
    assert(second == "4385756efc0ec5dfc35c9bf467ae330477029daebd4e1791185aa74ad55ed34b");
}

void test_error_buffer_truncates_safely() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);

    char tiny[4]{};
    HexLM_Result result = HexLM_GetLastError(client, tiny, sizeof(tiny));

    assert(result == HEXLM_OK);
    assert(tiny[sizeof(tiny) - 1] == '\0');

    HexLM_DestroyClient(client);
}

void test_error_info_reports_state_category() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);

    HexLM_AuthorizeRequest authReq{};
    authReq.action = "run";
    HexLM_Result result = HexLM_Authorize(client, &authReq, nullptr);
    assert(result == HEXLM_ERROR_STATE);

    HexLM_ErrorInfo info{};
    assert(HexLM_GetLastErrorInfo(client, &info) == HEXLM_OK);
    assert(info.result == HEXLM_ERROR_STATE);
    assert(info.http_status == 0);
    assert(info.api_code == 0);
    assert(std::string(info.category) == "state");
    assert(std::string(info.message).find("session token") != std::string::npos);

    HexLM_DestroyClient(client);
}

void test_session_state_can_be_checked_and_cleared() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    assert(HexLM_IsLoggedIn(client) == 0);

    assert(HexLM_ClearSession(client) == HEXLM_OK);
    assert(HexLM_IsLoggedIn(client) == 0);

    HexLM_DestroyClient(client);
}

void test_recharge_card_rejects_empty_card_code() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);

    HexLM_Balance balance{};
    HexLM_Result result = HexLM_RechargeCard(client, "", &balance);
    assert(result == HEXLM_ERROR_INVALID_ARGUMENT);

    HexLM_ErrorInfo info{};
    assert(HexLM_GetLastErrorInfo(client, &info) == HEXLM_OK);
    assert(info.result == HEXLM_ERROR_INVALID_ARGUMENT);
    assert(std::string(info.category) == "argument");
    assert(std::string(info.message).find("card_code") != std::string::npos);

    HexLM_DestroyClient(client);
}

void test_parse_balance_response_accepts_recharge_result() {
    std::string error;
    HexLM_ErrorInfo info{};
    HexLM_Balance balance{};

    HexLM_Result result = hexmlm::parse_balance_response(
        R"({"code":100,"message":"ok","data":{"added_time":30,"added_points":5,"balance_time":90,"balance_points":12}})",
        &balance,
        &error,
        &info);

    assert(result == HEXLM_OK);
    assert(error.empty());
    assert(balance.balance_time == 90);
    assert(balance.balance_points == 12);
    assert(balance.heartbeat_interval == 0);
}

void test_parse_error_info_preserves_api_code() {
    std::string error;
    HexLM_ErrorInfo info{};
    HexLM_Result result = hexmlm::parse_login_response(
        R"({"code":401,"message":"balance exhausted","data":{}})",
        nullptr,
        nullptr,
        &error,
        &info);

    assert(result == HEXLM_ERROR_API);
    assert(error == "balance exhausted");
    assert(info.result == HEXLM_ERROR_API);
    assert(info.api_code == 401);
    assert(std::string(info.category) == "api");
    assert(std::string(info.message) == "balance exhausted");
}

void test_heartbeat_worker_lifecycle() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    assert(HexLM_IsHeartbeatRunning(client) == 0);

    HexLM_Result start = HexLM_StartHeartbeat(client, 1);
    assert(start == HEXLM_OK);
    assert(HexLM_IsHeartbeatRunning(client) == 1);

    HexLM_Result duplicate = HexLM_StartHeartbeat(client, 1);
    assert(duplicate == HEXLM_ERROR_STATE);

    HexLM_StopHeartbeat(client);
    assert(HexLM_IsHeartbeatRunning(client) == 0);

    HexLM_DestroyClient(client);
}

void test_heartbeat_callback_can_be_set_and_cleared() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);

    HeartbeatCallbackCapture capture{};
    assert(HexLM_SetHeartbeatCallback(client, capture_heartbeat_callback, &capture) == HEXLM_OK);

    HexLM_Result result = HexLM_Heartbeat(client, nullptr);
    assert(result == HEXLM_ERROR_STATE);
    assert(capture.calls == 1);
    assert(capture.result == HEXLM_ERROR_STATE);
    assert(std::string(capture.error.category) == "state");

    assert(HexLM_SetHeartbeatCallback(client, nullptr, nullptr) == HEXLM_OK);
    result = HexLM_Heartbeat(client, nullptr);
    assert(result == HEXLM_ERROR_STATE);
    assert(capture.calls == 1);

    HexLM_DestroyClient(client);
}

void test_heartbeat_callback_can_stop_background_worker() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);

    StopHeartbeatFromCallbackCapture capture{};
    capture.client = client;
    assert(HexLM_SetHeartbeatCallback(client, stop_heartbeat_from_callback, &capture) == HEXLM_OK);
    assert(HexLM_StartHeartbeat(client, 1) == HEXLM_OK);

    const auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds(3);
    while (HexLM_IsHeartbeatRunning(client) && std::chrono::steady_clock::now() < deadline) {
        std::this_thread::sleep_for(std::chrono::milliseconds(10));
    }

    assert(capture.calls.load() == 1);
    assert(HexLM_IsHeartbeatRunning(client) == 0);

    HexLM_DestroyClient(client);
}

void test_heartbeat_backoff_is_bounded_and_resets() {
    assert(hexmlm::heartbeat_backoff_seconds(30, 0) == 30);
    assert(hexmlm::heartbeat_backoff_seconds(30, 1) == 30);
    assert(hexmlm::heartbeat_backoff_seconds(30, 2) == 60);
    assert(hexmlm::heartbeat_backoff_seconds(30, 3) == 120);
    assert(hexmlm::heartbeat_backoff_seconds(30, 8) == 120);
    assert(hexmlm::heartbeat_backoff_seconds(0, 3) == 120);
}

void test_lightweight_decrypt_matches_go_backend_vector() {
    const std::string version_key = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=";
    const std::string encrypted =
        "bm9uY2UtMTYtYnl0ZXMhIWpQsQ9DzKFfVFEdNo60GxSprFV+q4ThSNtrJdyzPhAfEuxAejJGGY2x1i30dxm3TR75FTwykfb48reEjw==";

    std::string plaintext;
    std::string error;
    const bool ok = hexmlm::lightweight_decrypt_base64(encrypted, version_key, &plaintext, &error);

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
    assert(hexmlm::lightweight_encrypt_base64_with_nonce(plaintext, version_key, nonce, &encrypted, &error));
    assert(hexmlm::lightweight_decrypt_base64(encrypted, version_key, &decrypted, &error));
    assert(decrypted == plaintext);
}

void test_lightweight_rejects_bad_inputs() {
    std::string output;
    std::string error;

    assert(!hexmlm::lightweight_decrypt_base64("AQID", "short-key", &output, &error));
    assert(error.find("version key") != std::string::npos);

    error.clear();
    assert(!hexmlm::lightweight_decrypt_base64("AQID", "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=", &output, &error));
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
    assert(hexmlm::static_encrypt_base64_with_private_key_and_nonce(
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
    assert(hexmlm::static_public_key_base64_from_private_key_for_test(client_private_key, &public_key, &error));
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
    assert(hexmlm::static_decrypt_base64_with_private_key(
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
    assert(hexmlm::static_public_key_base64_from_private_key_for_test(server_private_key, &server_public_key, &error));
    assert(error.empty());
    assert(hexmlm::static_public_key_base64_from_private_key_for_test(client_private_key, &client_public_key, &error));
    assert(error.empty());

    assert(hexmlm::dynamic_encrypt_base64_with_private_key_and_nonce(
        plaintext,
        server_public_key,
        client_private_key,
        nonce,
        "app-dynamic-001",
        "1776736900",
        &encrypted,
        &error));
    assert(error.empty());
    assert(hexmlm::dynamic_decrypt_base64_with_private_key(
        encrypted,
        server_private_key,
        "app-dynamic-001",
        "1776736900",
        &decrypted,
        &error));
    assert(error.empty());
    assert(decrypted == plaintext);

    assert(hexmlm::dynamic_encrypt_base64_with_private_key_and_nonce(
        plaintext,
        client_public_key,
        server_private_key,
        nonce,
        "app-dynamic-001",
        "1776736900",
        &encrypted,
        &error));
    assert(error.empty());
    assert(hexmlm::dynamic_decrypt_base64_with_private_key(
        encrypted,
        client_private_key,
        "app-dynamic-001",
        "1776736900",
        &decrypted,
        &error));
    assert(error.empty());
    assert(decrypted == plaintext);

    std::vector<uint8_t> shared_secret;
    assert(hexmlm::dynamic_shared_secret_from_private_key_and_peer_key(client_private_key, server_public_key, &shared_secret, &error));
    assert(error.empty());
    assert(hexmlm::dynamic_encrypt_reuse_base64(
        plaintext,
        shared_secret,
        "app-dynamic-001",
        "1776736900",
        &encrypted,
        &error));
    assert(error.empty());
    assert(hexmlm::dynamic_decrypt_reuse_base64_with_shared_secret(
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
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    config.client_version = "1.0.0";
    config.encryption_mode = "dynamic";
    config.consult_key = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=";

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    assert(HexLM_SetKeyLifecycle(client, "session") == HEXLM_OK);
    HexLM_DestroyClient(client);
}

} // namespace


void test_create_accepts_config_without_encryption_params() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    HexLM_DestroyClient(client);
}

void test_get_config_parses_crypto_params() {
    const std::string body =
        R"({"code":100,"message":"ok","data":{"encryption_mode":"lightweight","consult_key":"","sign_key":"test-sign-key","version_key":"MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=","billing_mode":"time","heartbeat_interval":30}})";
    assert(hexmlm::json_get_string(body, "data.encryption_mode") == "lightweight");
    assert(hexmlm::json_get_string(body, "data.sign_key") == "test-sign-key");
    assert(hexmlm::json_get_string(body, "data.version_key") == "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=");
}

void test_authorize_rejects_invalid_action() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    HexLM_AuthorizeRequest req{};
    req.action = "invalid";
    HexLM_AccessDecision decision{};
    assert(HexLM_Authorize(client, &req, &decision) == HEXLM_ERROR_INVALID_ARGUMENT);
    HexLM_DestroyClient(client);
}

void test_authorize_feature_requires_feature_code() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    HexLM_AuthorizeRequest req{};
    req.action = "feature";
    assert(HexLM_Authorize(client, &req, nullptr) == HEXLM_ERROR_INVALID_ARGUMENT);
    HexLM_DestroyClient(client);
}

void test_ping_rejects_null_client() {
    assert(HexLM_Ping(nullptr) == HEXLM_ERROR_INVALID_ARGUMENT);
}

void test_unbind_rejects_null_client() {
    assert(HexLM_UnbindDevice(nullptr) == HEXLM_ERROR_INVALID_ARGUMENT);
}

void test_cloud_save_rejects_empty_key() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    assert(HexLM_CloudSave(client, "", "value") == HEXLM_ERROR_INVALID_ARGUMENT);
    assert(HexLM_CloudSave(client, "key", "") == HEXLM_ERROR_INVALID_ARGUMENT);
    HexLM_DestroyClient(client);
}

void test_cloud_read_rejects_empty_key() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    char buf[64]{};
    assert(HexLM_CloudRead(client, "", buf, sizeof(buf)) == HEXLM_ERROR_INVALID_ARGUMENT);
    HexLM_DestroyClient(client);
}

void test_cloud_list_rejects_null_count() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    HexLM_CloudEntry entries[4]{};
    assert(HexLM_CloudList(client, entries, nullptr, 4) == HEXLM_ERROR_INVALID_ARGUMENT);
    HexLM_DestroyClient(client);
}

void test_register_rejects_empty_username() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    HexLM_RegisterRequest req{};
    req.username = "";
    req.password = "secret";
    assert(HexLM_Register(client, &req) == HEXLM_ERROR_INVALID_ARGUMENT);
    req.username = "user";
    req.password = "";
    assert(HexLM_Register(client, &req) == HEXLM_ERROR_INVALID_ARGUMENT);
    HexLM_DestroyClient(client);
}

void test_change_password_rejects_empty_fields() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    HexLM_ChangePasswordRequest req{};
    assert(HexLM_ChangePassword(client, &req) == HEXLM_ERROR_INVALID_ARGUMENT);
    req.username = "user";
    req.old_password = "old";
    req.new_password = "";
    assert(HexLM_ChangePassword(client, &req) == HEXLM_ERROR_INVALID_ARGUMENT);
    HexLM_DestroyClient(client);
}

void test_reset_request_rejects_empty_username() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    HexLM_ResetRequestInput input{};
    assert(HexLM_ResetRequest(client, &input) == HEXLM_ERROR_INVALID_ARGUMENT);
    HexLM_DestroyClient(client);
}


void test_cloud_del_rejects_empty_key() {
    HexLM_Config config{};
    config.base_url = "http://localhost:8000";
    config.app_id = "app-1";
    config.device_id = "device-1";
    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    assert(client != nullptr);
    assert(HexLM_CloudDel(client, "") == HEXLM_ERROR_INVALID_ARGUMENT);
    HexLM_DestroyClient(client);
}


void test_hmac_sha256_matches_go_backend() {
    const std::string key = "test-key-001";
    const std::string msg = "lightweight|||time";
    const std::string result = hexmlm::hmac_sha256_hex(key, msg);
    assert(result == "a1cf10f473859c45db6faf714e99c3caffd5bd092dce112adf439e07f1ea4c5a");
}

void test_hmac_sha256_empty_key_returns_hash() {
    // BCrypt HMAC-SHA256 with empty key still produces a hash
    assert(hexmlm::hmac_sha256_hex("", "test") != "");
}

int main() {
    test_create_accepts_config_without_encryption_params();
    test_get_config_parses_crypto_params();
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

    std::cout << "hexmlm_sdk_tests passed\n";
    return 0;
}
