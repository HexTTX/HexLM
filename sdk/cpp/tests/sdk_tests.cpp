#include "hexmlm/hexmlm_sdk.h"
#include "json_utils.hpp"
#include "nonce.hpp"
#include "sign.hpp"

#include <cassert>
#include <cstring>
#include <iostream>
#include <string>

namespace {

void test_create_rejects_missing_required_config() {
    HexLM_Config config{};
    config.base_url = "http://localhost:5173";
    char error[128]{};

    HexLM_ClientHandle client = HexLM_CreateClient(&config);

    assert(client == nullptr);
    assert(HexLM_GetLastGlobalError(error, sizeof(error)) == HEXLM_OK);
    assert(std::string(error).find("app_id") != std::string::npos);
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

} // namespace

int main() {
    test_create_rejects_missing_required_config();
    test_json_extracts_nested_login_token();
    test_json_extracts_access_decision();
    test_nonce_is_non_empty_and_changes();
    test_request_sign_matches_go_backend_vectors();
    test_error_buffer_truncates_safely();
    test_heartbeat_worker_lifecycle();

    std::cout << "hexmlm_sdk_tests passed\n";
    return 0;
}
