#include "hexmlm/hexmlm_sdk.h"

#include <cstdlib>
#include <iostream>

namespace {

const char* env_or_empty(const char* name) {
    const char* value = std::getenv(name);
    return value == nullptr ? "" : value;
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

    std::cout << "login ok, balance_time=" << balance.balance_time
              << ", balance_points=" << balance.balance_points << "\n";

    HexLM_AccessDecision decision{};
    result = HexLM_AuthorizeRun(client, &decision);
    if (result != HEXLM_OK) {
        print_last_error(client);
        HexLM_DestroyClient(client);
        return 1;
    }

    std::cout << "authorize run: allowed=" << decision.allowed
              << ", reason=" << decision.reason << "\n";

    HexLM_Logout(client);
    HexLM_DestroyClient(client);
    return 0;
}
