#include "hexmlm/hexmlm_sdk.h"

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

    const std::string mode = env_or_empty("HEXLM_ENCRYPTION_MODE");
    if (mode == "lightweight") {
        ok = require_env("HEXLM_VERSION_KEY") && ok;
    } else if (mode == "static" || mode == "dynamic") {
        ok = require_env("HEXLM_CONSULT_KEY") && ok;
    }
    return ok;
}

void print_last_error(HexLM_ClientHandle client) {
    char error[512]{};
    if (client != nullptr) {
        HexLM_GetLastError(client, error, sizeof(error));
    } else {
        HexLM_GetLastGlobalError(error, sizeof(error));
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

    HexLM_Config config{};
    config.base_url = env_or_empty("HEXLM_BASE_URL");
    config.app_id = env_or_empty("HEXLM_APP_ID");
    config.device_id = env_or_empty("HEXLM_DEVICE_ID");
    config.device_info = "HexLM C++ console demo";
    config.client_version = "0.1.0";
    config.encryption_mode = env_or_empty("HEXLM_ENCRYPTION_MODE");
    config.sign_key = env_or_empty("HEXLM_SIGN_KEY");
    config.version_key = env_or_empty("HEXLM_VERSION_KEY");
    config.consult_key = env_or_empty("HEXLM_CONSULT_KEY");
    config.timeout_ms = 10000;

    HexLM_ClientHandle client = HexLM_CreateClient(&config);
    if (client == nullptr) {
        print_last_error(nullptr);
        return 1;
    }
    if (env_or_empty("HEXLM_KEY_LIFECYCLE")[0] != '\0') {
        HexLM_SetKeyLifecycle(client, env_or_empty("HEXLM_KEY_LIFECYCLE"));
    }

    HexLM_LoginRequest login{};
    login.username = env_or_empty("HEXLM_USERNAME");
    login.password = env_or_empty("HEXLM_PASSWORD");

    HexLM_Balance balance{};
    HexLM_Result result = HexLM_LoginAccount(client, &login, &balance);
    if (result != HEXLM_OK) {
        print_last_error(client);
        HexLM_DestroyClient(client);
        return 1;
    }

    std::cout << (smoke_mode ? "smoke login ok" : "login ok")
              << ", balance_time=" << balance.balance_time
              << ", balance_points=" << balance.balance_points << "\n";

    HexLM_AccessDecision decision{};
    result = HexLM_AuthorizeRun(client, &decision);
    if (result != HEXLM_OK) {
        print_last_error(client);
        HexLM_DestroyClient(client);
        return 1;
    }

    std::cout << (smoke_mode ? "smoke authorize run" : "authorize run")
              << ": allowed=" << decision.allowed
              << ", reason=" << decision.reason << "\n";

    result = HexLM_Logout(client);
    if (result != HEXLM_OK) {
        print_last_error(client);
        HexLM_DestroyClient(client);
        return 1;
    }

    if (smoke_mode) {
        std::cout << "smoke logout ok\n";
    }

    HexLM_DestroyClient(client);
    return 0;
}
