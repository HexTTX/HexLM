#include "client.hpp"

#include <memory>
#include <mutex>
#include <string>

struct HexLM_Client {
    explicit HexLM_Client(const HexLM_Config& config) : impl(config) {}
    hexmlm::Client impl;
};

namespace {

std::mutex global_error_mutex;
std::string global_error;

void set_global_error(const std::string& message) {
    std::lock_guard<std::mutex> lock(global_error_mutex);
    global_error = message;
}

} // namespace

extern "C" {

HexLM_ClientHandle HexLM_CreateClient(const HexLM_Config* config) {
    std::string error;
    if (!hexmlm::config_has_required_fields(config, &error)) {
        set_global_error(error);
        return nullptr;
    }

    try {
        return new HexLM_Client(*config);
    } catch (...) {
        set_global_error("failed to create client");
        return nullptr;
    }
}

void HexLM_DestroyClient(HexLM_ClientHandle client) {
    if (client != nullptr) {
        client->impl.clear_session();
    }
    delete client;
}

HexLM_Result HexLM_GetLastGlobalError(char* buffer, size_t buffer_size) {
    std::lock_guard<std::mutex> lock(global_error_mutex);
    hexmlm::copy_string(buffer, buffer_size, global_error);
    return HEXLM_OK;
}

HexLM_Result HexLM_GetLastError(HexLM_ClientHandle client, char* buffer, size_t buffer_size) {
    if (client == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    hexmlm::copy_string(buffer, buffer_size, client->impl.last_error());
    return HEXLM_OK;
}

HexLM_Result HexLM_GetLastErrorInfo(HexLM_ClientHandle client, HexLM_ErrorInfo* info) {
    if (client == nullptr || info == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    *info = client->impl.last_error_info();
    return HEXLM_OK;
}

HexLM_Result HexLM_SetKeyLifecycle(HexLM_ClientHandle client, const char* key_lifecycle) {
    if (client == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    return client->impl.set_key_lifecycle(key_lifecycle);
}

HexLM_Result HexLM_LoginAccount(HexLM_ClientHandle client, const HexLM_LoginRequest* request, HexLM_Balance* balance) {
    if (client == nullptr || request == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    return client->impl.login_account(*request, balance);
}

HexLM_Result HexLM_AuthorizeRun(HexLM_ClientHandle client, HexLM_AccessDecision* decision) {
    if (client == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    return client->impl.authorize_run(decision);
}

HexLM_Result HexLM_AuthorizeFeature(HexLM_ClientHandle client, const char* feature_code, int quantity, HexLM_AccessDecision* decision) {
    if (client == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    return client->impl.authorize_feature(feature_code, quantity, decision);
}

HexLM_Result HexLM_DeductPoints(HexLM_ClientHandle client, int points, const char* reason, HexLM_Balance* balance) {
    if (client == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    return client->impl.deduct_points(points, reason, balance);
}

HexLM_Result HexLM_RechargeCard(HexLM_ClientHandle client, const char* card_code, HexLM_Balance* balance) {
    if (client == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    return client->impl.recharge_card(card_code, balance);
}

HexLM_Result HexLM_Heartbeat(HexLM_ClientHandle client, HexLM_Balance* balance) {
    if (client == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    return client->impl.heartbeat(balance);
}

HexLM_Result HexLM_SetHeartbeatCallback(HexLM_ClientHandle client, HexLM_HeartbeatCallback callback, void* user_data) {
    if (client == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    return client->impl.set_heartbeat_callback(callback, user_data);
}

HexLM_Result HexLM_StartHeartbeat(HexLM_ClientHandle client, int interval_seconds) {
    if (client == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    return client->impl.start_heartbeat(interval_seconds);
}

void HexLM_StopHeartbeat(HexLM_ClientHandle client) {
    if (client == nullptr) {
        return;
    }
    client->impl.stop_heartbeat();
}

int HexLM_IsHeartbeatRunning(HexLM_ClientHandle client) {
    if (client == nullptr) {
        return 0;
    }
    return client->impl.is_heartbeat_running() ? 1 : 0;
}

int HexLM_IsLoggedIn(HexLM_ClientHandle client) {
    if (client == nullptr) {
        return 0;
    }
    return client->impl.is_logged_in() ? 1 : 0;
}

HexLM_Result HexLM_ClearSession(HexLM_ClientHandle client) {
    if (client == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    return client->impl.clear_session();
}

HexLM_Result HexLM_Logout(HexLM_ClientHandle client) {
    if (client == nullptr) {
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    return client->impl.logout();
}

} // extern "C"
