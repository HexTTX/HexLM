#include "client.hpp"
#include "integrity_check.hpp"

#include <memory>
#include <mutex>
#include <string>

struct XLM_Client {
    explicit XLM_Client(const XLM_Config& config) : impl(config) {}
    xlm::Client impl;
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

XLM_ClientHandle xlm_create_client(const XLM_Config* config) {
    std::string error;
    if (!xlm::config_has_required_fields(config, &error)) {
        set_global_error(error);
        return nullptr;
    }
    try {
        return new XLM_Client(*config);
    } catch (...) {
        set_global_error("failed to create client");
        return nullptr;
    }
}

void xlm_destroy_client(XLM_ClientHandle client) {
    if (client != nullptr) {
        client->impl.clear_session();
    }
    delete client;
}

XLM_Result xlm_get_last_global_error(char* buffer, size_t buffer_size) {
    std::lock_guard<std::mutex> lock(global_error_mutex);
    xlm::copy_string(buffer, buffer_size, global_error);
    return XLM_OK;
}

XLM_Result xlm_get_last_error(XLM_ClientHandle client, char* buffer, size_t buffer_size) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    xlm::copy_string(buffer, buffer_size, client->impl.last_error());
    return XLM_OK;
}

XLM_Result xlm_get_last_errorInfo(XLM_ClientHandle client, XLM_ErrorInfo* info) {
    if (client == nullptr || info == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    *info = client->impl.last_error_info();
    return XLM_OK;
}

/* 1. get config */
XLM_Result xlm_get_config(XLM_ClientHandle client) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.get_config();
}

/* 2. register */
XLM_Result xlm_register(XLM_ClientHandle client, const xlm_registerRequest* request) {
    if (client == nullptr || request == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.register_account(*request);
}

/* 3. change password */
XLM_Result xlm_change_password(XLM_ClientHandle client, const xlm_change_passwordRequest* request) {
    if (client == nullptr || request == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.change_password(*request);
}

/* 4. reset password */
XLM_Result xlm_reset_request(XLM_ClientHandle client, const xlm_reset_requestInput* input) {
    if (client == nullptr || input == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.reset_request(*input);
}

XLM_Result xlm_verify_reset(XLM_ClientHandle client, const xlm_verify_resetInput* input) {
    if (client == nullptr || input == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.verify_reset(*input);
}

XLM_Result xlm_set_password(XLM_ClientHandle client, const xlm_set_passwordInput* input) {
    if (client == nullptr || input == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.set_password(*input);
}

XLM_Result xlm_reset_password(XLM_ClientHandle client, const char* username) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.reset_password(username == nullptr ? std::string() : std::string(username));
}

/* 5. login */
XLM_Result xlm_login_account(XLM_ClientHandle client, const XLM_LoginRequest* request, XLM_Balance* balance) {
    if (client == nullptr || request == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.login_account(*request, balance);
}

/* 6. authorize */
XLM_Result xlm_authorize(XLM_ClientHandle client, const xlm_authorizeRequest* request, XLM_AccessDecision* decision) {
    if (client == nullptr || request == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.authorize(*request, decision);
}

/* 7. ping */
XLM_Result xlm_ping(XLM_ClientHandle client) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.ping();
}

/* 8. heartbeat */
XLM_Result xlm_heartbeat(XLM_ClientHandle client, XLM_Balance* balance) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.heartbeat(balance);
}

XLM_Result xlm_set_heartbeat_callback(XLM_ClientHandle client, xlm_heartbeatCallback callback, void* user_data) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.set_heartbeat_callback(callback, user_data);
}

XLM_Result xlm_start_heartbeat(XLM_ClientHandle client, int interval_seconds) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.start_heartbeat(interval_seconds);
}

void xlm_stop_heartbeat(XLM_ClientHandle client) {
    if (client == nullptr) return;
    client->impl.stop_heartbeat();
}

int xlm_is_heartbeat_running(XLM_ClientHandle client) {
    if (client == nullptr) return 0;
    return client->impl.is_heartbeat_running() ? 1 : 0;
}

int xlm_is_logged_in(XLM_ClientHandle client) {
    if (client == nullptr) return 0;
    return client->impl.is_logged_in() ? 1 : 0;
}

/* 9. recharge */
XLM_Result xlm_recharge_card(XLM_ClientHandle client, const char* card_code, XLM_Balance* balance) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.recharge_card(card_code, balance);
}

/* 10. unbind */
XLM_Result xlm_unbind_device(XLM_ClientHandle client) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.unbind_device();
}

/* 11. logout */
XLM_Result xlm_logout(XLM_ClientHandle client) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.logout();
}

/* 12. deduct */
XLM_Result xlm_deduct_points(XLM_ClientHandle client, int points, const char* reason, XLM_Balance* balance) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.deduct_points(points, reason, balance);
}

/* 13-15. cloud */
XLM_Result xlm_cloud_save(XLM_ClientHandle client, const char* key, const char* value) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.cloud_save(key, value);
}

XLM_Result xlm_cloud_read(XLM_ClientHandle client, const char* key, char* value, size_t value_size) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.cloud_read(key, value, value_size);
}

XLM_Result xlm_cloud_list(XLM_ClientHandle client, XLM_CloudEntry* entries, int* count, int max_count) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.cloud_list(entries, count, max_count);
}

/* lifecycle setter (advanced) */
XLM_Result xlm_set_key_lifecycle(XLM_ClientHandle client, const char* key_lifecycle) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.set_key_lifecycle(key_lifecycle);
}

/* 16. cloud delete */
XLM_Result xlm_cloud_del(XLM_ClientHandle client, const char* key) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.cloud_del(key);
}

/* helpers */
XLM_Result xlm_clear_session(XLM_ClientHandle client) {
    if (client == nullptr) return XLM_ERROR_INVALID_ARGUMENT;
    return client->impl.clear_session();
}

} // extern "C"
