#include "xlm/xlm_runtime.h"

#include <cstdlib>
#include <iostream>
#include <string>

namespace {

const char* env_or_empty(const char* name) {
    const char* value = std::getenv(name);
    return value == nullptr ? "" : value;
}

bool env_is_true(const char* name) {
    const char* value = std::getenv(name);
    return value != nullptr && std::string(value) == "1";
}

bool require_env(const char* name) {
    if (env_or_empty(name)[0] != '\0') {
        return true;
    }
    std::cerr << "missing required smoke env: " << name << "\n";
    return false;
}

bool validate_smoke_environment() {
    bool ok = true;
    ok = require_env("HEXLM_BASE_URL") && ok;
    ok = require_env("HEXLM_APP_ID") && ok;
    ok = require_env("HEXLM_DEVICE_ID") && ok;
    ok = require_env("HEXLM_USERNAME") && ok;
    ok = require_env("HEXLM_PASSWORD") && ok;
    return ok;
}

void print_last_error(XLM_ClientHandle client) {
    char error[512]{};
    if (client != nullptr) {
        xlm_get_last_error(client, error, sizeof(error));
    } else {
        xlm_get_last_global_error(error, sizeof(error));
    }
    std::cerr << error << "\n";
}

} // namespace

int main() {
    const bool smoke_mode = env_is_true("HEXLM_SMOKE_MODE");
    const bool smoke_run = env_is_true("HEXLM_SMOKE_RUN");

    if (smoke_mode && !smoke_run) {
        std::cout << "smoke disabled\n";
        return 77;
    }
    if (smoke_mode && !validate_smoke_environment()) {
        return 1;
    }

    XLM_Config config{};
    config.base_url = env_or_empty("HEXLM_BASE_URL");
    config.app_id = env_or_empty("HEXLM_APP_ID");
    config.device_id = env_or_empty("HEXLM_DEVICE_ID");
    config.device_info = "HexLM C++ console demo";
    const std::string cv = env_or_empty("HEXLM_CLIENT_VERSION");
    config.client_version = cv.empty() ? "0.1.0" : cv.c_str();
    config.encryption_mode = env_or_empty("HEXLM_ENCRYPTION_MODE");
    config.sign_key = env_or_empty("HEXLM_SIGN_KEY");
    config.version_key = env_or_empty("HEXLM_VERSION_KEY");
    config.consult_key = env_or_empty("HEXLM_CONSULT_KEY");
    config.timeout_ms = 10000;

    XLM_ClientHandle client = xlm_create_client(&config);
    if (client == nullptr) {
        print_last_error(nullptr);
        return 1;
    }
    if (env_or_empty("HEXLM_KEY_LIFECYCLE")[0] != '\0') {
        xlm_set_key_lifecycle(client, env_or_empty("HEXLM_KEY_LIFECYCLE"));
    }

    XLM_LoginRequest login{};
    login.username = env_or_empty("HEXLM_USERNAME");
    login.password = env_or_empty("HEXLM_PASSWORD");

    XLM_Balance balance{};
    XLM_Result result = xlm_login_account(client, &login, &balance);
    if (result != XLM_OK) {
        print_last_error(client);
        xlm_destroy_client(client);
        return 1;
    }

    std::cout << (smoke_mode ? "smoke login ok" : "login ok")
              << ", balance_time=" << balance.balance_time
              << ", balance_points=" << balance.balance_points << "\n";

    xlm_authorizeRequest authReq{};
    authReq.action = "run";
    XLM_AccessDecision decision{};
    result = xlm_authorize(client, &authReq, &decision);
    if (result != XLM_OK) {
        print_last_error(client);
        xlm_destroy_client(client);
        return 1;
    }

    std::cout << (smoke_mode ? "smoke authorize run" : "authorize run")
              << ": allowed=" << decision.allowed
              << ", reason=" << decision.reason << "\n";

    XLM_HeartbeatStatus heartbeat{};
    result = xlm_heartbeat(client, &heartbeat);
    if (result != XLM_OK) {
        print_last_error(client);
        xlm_destroy_client(client);
        return 1;
    }
    std::cout << (smoke_mode ? "smoke heartbeat" : "heartbeat")
              << ": status=" << heartbeat.session_status
              << ", next=" << heartbeat.next_heartbeat << "s\n";

    result = xlm_logout(client);
    if (result != XLM_OK) {
        print_last_error(client);
        xlm_destroy_client(client);
        return 1;
    }

    if (smoke_mode) {
        std::cout << "smoke logout ok\n";
    }

    xlm_destroy_client(client);
    return 0;
}
