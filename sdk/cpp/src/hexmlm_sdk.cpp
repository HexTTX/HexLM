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
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    hexmlm::copy_string(buffer, buffer_size, client->impl.last_error());
    return HEXLM_OK;
}

HexLM_Result HexLM_GetLastErrorInfo(HexLM_ClientHandle client, HexLM_ErrorInfo* info) {
    if (client == nullptr || info == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    *info = client->impl.last_error_info();
    return HEXLM_OK;
}

/* 1. get config */
HexLM_Result HexLM_GetConfig(HexLM_ClientHandle client) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.get_config();
}

/* 2. register */
HexLM_Result HexLM_Register(HexLM_ClientHandle client, const HexLM_RegisterRequest* request) {
    if (client == nullptr || request == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.register_account(*request);
}

/* 3. change password */
HexLM_Result HexLM_ChangePassword(HexLM_ClientHandle client, const HexLM_ChangePasswordRequest* request) {
    if (client == nullptr || request == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.change_password(*request);
}

/* 4. reset password */
HexLM_Result HexLM_ResetRequest(HexLM_ClientHandle client, const HexLM_ResetRequestInput* input) {
    if (client == nullptr || input == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.reset_request(*input);
}

HexLM_Result HexLM_VerifyReset(HexLM_ClientHandle client, const HexLM_VerifyResetInput* input) {
    if (client == nullptr || input == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.verify_reset(*input);
}

HexLM_Result HexLM_SetPassword(HexLM_ClientHandle client, const HexLM_SetPasswordInput* input) {
    if (client == nullptr || input == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.set_password(*input);
}

HexLM_Result HexLM_ResetPassword(HexLM_ClientHandle client, const char* username) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.reset_password(username == nullptr ? std::string() : std::string(username));
}

/* 5. login */
HexLM_Result HexLM_LoginAccount(HexLM_ClientHandle client, const HexLM_LoginRequest* request, HexLM_Balance* balance) {
    if (client == nullptr || request == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.login_account(*request, balance);
}

/* 6. authorize */
HexLM_Result HexLM_Authorize(HexLM_ClientHandle client, const HexLM_AuthorizeRequest* request, HexLM_AccessDecision* decision) {
    if (client == nullptr || request == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.authorize(*request, decision);
}

/* 7. ping */
HexLM_Result HexLM_Ping(HexLM_ClientHandle client) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.ping();
}

/* 8. heartbeat */
HexLM_Result HexLM_Heartbeat(HexLM_ClientHandle client, HexLM_Balance* balance) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.heartbeat(balance);
}

HexLM_Result HexLM_SetHeartbeatCallback(HexLM_ClientHandle client, HexLM_HeartbeatCallback callback, void* user_data) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.set_heartbeat_callback(callback, user_data);
}

HexLM_Result HexLM_StartHeartbeat(HexLM_ClientHandle client, int interval_seconds) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.start_heartbeat(interval_seconds);
}

void HexLM_StopHeartbeat(HexLM_ClientHandle client) {
    if (client == nullptr) return;
    client->impl.stop_heartbeat();
}

int HexLM_IsHeartbeatRunning(HexLM_ClientHandle client) {
    if (client == nullptr) return 0;
    return client->impl.is_heartbeat_running() ? 1 : 0;
}

int HexLM_IsLoggedIn(HexLM_ClientHandle client) {
    if (client == nullptr) return 0;
    return client->impl.is_logged_in() ? 1 : 0;
}

/* 9. recharge */
HexLM_Result HexLM_RechargeCard(HexLM_ClientHandle client, const char* card_code, HexLM_Balance* balance) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.recharge_card(card_code, balance);
}

/* 10. unbind */
HexLM_Result HexLM_UnbindDevice(HexLM_ClientHandle client) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.unbind_device();
}

/* 11. logout */
HexLM_Result HexLM_Logout(HexLM_ClientHandle client) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.logout();
}

/* 12. deduct */
HexLM_Result HexLM_DeductPoints(HexLM_ClientHandle client, int points, const char* reason, HexLM_Balance* balance) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.deduct_points(points, reason, balance);
}

/* 13-15. cloud */
HexLM_Result HexLM_CloudSave(HexLM_ClientHandle client, const char* key, const char* value) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.cloud_save(key, value);
}

HexLM_Result HexLM_CloudRead(HexLM_ClientHandle client, const char* key, char* value, size_t value_size) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.cloud_read(key, value, value_size);
}

HexLM_Result HexLM_CloudList(HexLM_ClientHandle client, HexLM_CloudEntry* entries, int* count, int max_count) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.cloud_list(entries, count, max_count);
}

/* lifecycle setter (advanced) */
HexLM_Result HexLM_SetKeyLifecycle(HexLM_ClientHandle client, const char* key_lifecycle) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.set_key_lifecycle(key_lifecycle);
}

/* 16. cloud delete */
HexLM_Result HexLM_CloudDel(HexLM_ClientHandle client, const char* key) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.cloud_del(key);
}

/* helpers */
HexLM_Result HexLM_ClearSession(HexLM_ClientHandle client) {
    if (client == nullptr) return HEXLM_ERROR_INVALID_ARGUMENT;
    return client->impl.clear_session();
}

} // extern "C"
