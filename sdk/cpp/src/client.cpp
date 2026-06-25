#include "client.hpp"

#include "dynamic_crypto.hpp"
#include "json_utils.hpp"
#include "lightweight_crypto.hpp"
#include "nonce.hpp"
#include "sign.hpp"
#include "static_crypto.hpp"

#include <chrono>
#include <cstring>
#include <sstream>
#include <string>
#include <thread>

namespace hexmlm {

namespace {

std::string cstr(const char* value) {
    return value == nullptr ? std::string{} : std::string(value);
}

long long unix_seconds() {
    using namespace std::chrono;
    return duration_cast<seconds>(system_clock::now().time_since_epoch()).count();
}

void fill_balance_from_data(const std::string& body, HexLM_Balance* balance) {
    if (balance == nullptr) {
        return;
    }
    balance->balance_time = json_get_int(body, "data.balance_time");
    balance->balance_points = json_get_int(body, "data.balance_points");
    balance->heartbeat_interval = json_get_int(body, "data.heartbeat_interval", json_get_int(body, "data.next_heartbeat"));
}

std::string api_error_message(const std::string& body) {
    std::string message = json_get_string(body, "message");
    if (message.empty()) {
        message = json_get_string(body, "error");
    }
    return message.empty() ? "api returned error" : message;
}

} // namespace

int heartbeat_backoff_seconds(int interval_seconds, int consecutive_failures) {
    const int base = interval_seconds > 0 ? interval_seconds : 30;
    if (consecutive_failures <= 1) {
        return base;
    }
    if (consecutive_failures == 2) {
        return base * 2;
    }
    return base * 4;
}

bool config_has_required_fields(const HexLM_Config* config, std::string* error) {
    if (config == nullptr) {
        if (error != nullptr) *error = "config is required";
        return false;
    }
    if (cstr(config->base_url).empty()) {
        if (error != nullptr) *error = "base_url is required";
        return false;
    }
    if (cstr(config->app_id).empty()) {
        if (error != nullptr) *error = "app_id is required";
        return false;
    }
    if (cstr(config->device_id).empty()) {
        if (error != nullptr) *error = "device_id is required";
        return false;
    }
    if (is_lightweight_mode(cstr(config->encryption_mode))) {
        if (cstr(config->client_version).empty()) {
            if (error != nullptr) *error = "client_version is required for lightweight mode";
            return false;
        }
        if (!validate_lightweight_version_key(cstr(config->version_key), error)) {
            return false;
        }
    }
    if (is_static_mode(cstr(config->encryption_mode))) {
        if (!validate_static_consult_key(cstr(config->consult_key), error)) {
            return false;
        }
    }
    if (is_dynamic_mode(cstr(config->encryption_mode))) {
        if (!validate_dynamic_consult_key(cstr(config->consult_key), error)) {
            return false;
        }
    }
    return true;
}

void copy_string(char* buffer, size_t buffer_size, const std::string& value) {
    if (buffer == nullptr || buffer_size == 0) {
        return;
    }
    const size_t count = value.size() < buffer_size - 1 ? value.size() : buffer_size - 1;
    std::memcpy(buffer, value.data(), count);
    buffer[count] = '\0';
}

Client::Client(const HexLM_Config& config)
    : base_url_(cstr(config.base_url)),
      app_id_(cstr(config.app_id)),
      device_id_(cstr(config.device_id)),
      device_info_(cstr(config.device_info)),
      client_version_(cstr(config.client_version)),
      encryption_mode_(cstr(config.encryption_mode).empty() ? "plain" : cstr(config.encryption_mode)),
      sign_key_(cstr(config.sign_key)),
      version_key_(cstr(config.version_key)),
      consult_key_(cstr(config.consult_key)),
      key_lifecycle_("request"),
      timeout_ms_(config.timeout_ms > 0 ? config.timeout_ms : 10000) {}

Client::~Client() {
    stop_heartbeat();
}

std::string Client::last_error() const {
    std::lock_guard<std::mutex> lock(error_mutex_);
    return last_error_;
}

HexLM_ErrorInfo Client::last_error_info() const {
    std::lock_guard<std::mutex> lock(error_mutex_);
    return last_error_info_;
}

void Client::set_last_error(std::string message) {
    set_last_error_info(HEXLM_ERROR_INTERNAL, "internal", std::move(message));
}

void Client::set_last_error_info(HexLM_Result result, const char* category, std::string message, int http_status, int api_code) {
    std::lock_guard<std::mutex> lock(error_mutex_);
    last_error_ = message;
    last_error_info_ = {};
    last_error_info_.result = result;
    last_error_info_.http_status = http_status;
    last_error_info_.api_code = api_code;
    copy_string(last_error_info_.category, sizeof(last_error_info_.category), cstr(category));
    copy_string(last_error_info_.message, sizeof(last_error_info_.message), message);
}

std::map<std::string, std::string> Client::base_headers(const std::string& path,
                                                        const std::string& body,
                                                        bool requires_session,
                                                        const std::string& timestamp,
                                                        const std::string& nonce) const {
    std::map<std::string, std::string> headers;
    std::string session_token;
    if (requires_session) {
        std::lock_guard<std::mutex> lock(session_mutex_);
        session_token = session_token_;
    }

    headers["Content-Type"] = "application/json";
    headers["X-App-ID"] = app_id_;
    headers["X-Timestamp"] = timestamp;
    headers["X-Nonce"] = nonce;
    headers["X-Encryption-Mode"] = encryption_mode_;
    if (!client_version_.empty()) {
        headers["X-Version-ID"] = client_version_;
        headers["X-Client-Version"] = client_version_;
    }
    if (mode_requires_sign(encryption_mode_) && !sign_key_.empty()) {
        headers["X-Sign"] = calculate_request_sign(path, body, timestamp, nonce, sign_key_);
    }
    if (is_dynamic_mode(encryption_mode_)) {
        headers["X-Key-Lifecycle"] = is_dynamic_session_mode() ? "session" : "request";
    }
    if (requires_session && !session_token.empty()) {
        headers["X-Session-Token"] = session_token;
    }
    return headers;
}

bool Client::is_dynamic_session_mode() const {
    std::lock_guard<std::mutex> lock(key_lifecycle_mutex_);
    return is_dynamic_mode(encryption_mode_) && key_lifecycle_ == "session";
}

HexLM_Result Client::set_key_lifecycle(const char* key_lifecycle) {
    const std::string lifecycle = cstr(key_lifecycle);
    std::lock_guard<std::mutex> lock(key_lifecycle_mutex_);
    key_lifecycle_ = lifecycle == "session" ? "session" : "request";
    return HEXLM_OK;
}

HexLM_Result Client::post_json(const std::string& path, const std::string& body, bool requires_session, std::string* response_body) {
    if (requires_session) {
        std::lock_guard<std::mutex> lock(session_mutex_);
        if (session_token_.empty()) {
            set_last_error_info(HEXLM_ERROR_STATE, "state", "session token is missing");
            return HEXLM_ERROR_STATE;
        }
    }

    std::string request_body = body;
    const std::string timestamp = std::to_string(unix_seconds());
    const std::string nonce = generate_nonce();
    std::vector<uint8_t> static_private_key;
    std::vector<uint8_t> dynamic_private_key;
    if (is_lightweight_mode(encryption_mode_)) {
        std::string crypto_error;
        if (!lightweight_encrypt_base64(body, version_key_, &request_body, &crypto_error)) {
            set_last_error_info(HEXLM_ERROR_INVALID_ARGUMENT, "crypto", crypto_error);
            return HEXLM_ERROR_INVALID_ARGUMENT;
        }
    } else if (is_static_mode(encryption_mode_)) {
        std::string crypto_error;
        if (!static_encrypt_base64(body, consult_key_, app_id_, timestamp, &request_body, &static_private_key, &crypto_error)) {
            set_last_error_info(HEXLM_ERROR_INVALID_ARGUMENT, "crypto", crypto_error);
            return HEXLM_ERROR_INVALID_ARGUMENT;
        }
    } else if (is_dynamic_mode(encryption_mode_)) {
        std::string crypto_error;
        if (!dynamic_encrypt_base64(body, consult_key_, app_id_, timestamp, &request_body, &dynamic_private_key, &crypto_error)) {
            set_last_error_info(HEXLM_ERROR_INVALID_ARGUMENT, "crypto", crypto_error);
            return HEXLM_ERROR_INVALID_ARGUMENT;
        }
    }

    std::string http_error;
    const HttpResponse response = http_post_json(base_url_, path, request_body, base_headers(path, body, requires_session, timestamp, nonce), timeout_ms_, &http_error);
    if (!http_error.empty()) {
        set_last_error_info(HEXLM_ERROR_HTTP, "network", http_error);
        return HEXLM_ERROR_HTTP;
    }
    if (response.status_code < 200 || response.status_code >= 300) {
        set_last_error_info(HEXLM_ERROR_HTTP, "http", "http status " + std::to_string(response.status_code) + ": " + response.body, response.status_code);
        return HEXLM_ERROR_HTTP;
    }
    if (response_body != nullptr) {
        if (is_lightweight_mode(encryption_mode_)) {
            std::string crypto_error;
            if (!lightweight_decrypt_base64(response.body, version_key_, response_body, &crypto_error)) {
                set_last_error_info(HEXLM_ERROR_JSON, "crypto", crypto_error);
                return HEXLM_ERROR_JSON;
            }
        } else if (is_static_mode(encryption_mode_)) {
            std::string crypto_error;
            if (!static_decrypt_base64_with_private_key(response.body, static_private_key, app_id_, timestamp, response_body, &crypto_error)) {
                set_last_error_info(HEXLM_ERROR_JSON, "crypto", crypto_error);
                return HEXLM_ERROR_JSON;
            }
        } else if (is_dynamic_mode(encryption_mode_)) {
            std::string crypto_error;
            auto lifecycle_it = response.headers.find("x-key-lifecycle");
            if (lifecycle_it == response.headers.end()) {
                lifecycle_it = response.headers.find("X-Key-Lifecycle");
            }
            const std::string response_lifecycle = lifecycle_it == response.headers.end() ? "request" : lifecycle_it->second;
            if (response_lifecycle == "session") {
                if (!dynamic_private_key.empty()) {
                    std::vector<uint8_t> shared_secret;
                    if (!dynamic_shared_secret_from_private_key_and_peer_key(dynamic_private_key, consult_key_, &shared_secret, &crypto_error)) {
                        set_last_error_info(HEXLM_ERROR_JSON, "crypto", crypto_error);
                        return HEXLM_ERROR_JSON;
                    }
                    if (!dynamic_decrypt_reuse_base64_with_shared_secret(response.body, shared_secret, app_id_, timestamp, response_body, &crypto_error)) {
                        set_last_error_info(HEXLM_ERROR_JSON, "crypto", crypto_error);
                        return HEXLM_ERROR_JSON;
                    }
                } else {
                    set_last_error_info(HEXLM_ERROR_JSON, "crypto", "dynamic session response is missing request key");
                    return HEXLM_ERROR_JSON;
                }
            } else {
                if (dynamic_private_key.empty()) {
                    set_last_error_info(HEXLM_ERROR_JSON, "crypto", "dynamic request private key is missing");
                    return HEXLM_ERROR_JSON;
                }
                if (!dynamic_decrypt_base64_with_private_key(response.body, dynamic_private_key, app_id_, timestamp, response_body, &crypto_error)) {
                    set_last_error_info(HEXLM_ERROR_JSON, "crypto", crypto_error);
                    return HEXLM_ERROR_JSON;
                }
            }
        } else {
            *response_body = response.body;
        }
    }
    return HEXLM_OK;
}

HexLM_Result Client::login_account(const HexLM_LoginRequest& request, HexLM_Balance* balance) {
    if (cstr(request.username).empty() || cstr(request.password).empty()) {
        set_last_error_info(HEXLM_ERROR_INVALID_ARGUMENT, "argument", "username and password are required");
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }

    std::ostringstream body;
    body << "{\"authCode\":\"" << json_escape(cstr(request.username)) << "\","
         << "\"password\":\"" << json_escape(cstr(request.password)) << "\","
         << "\"device_id\":\"" << json_escape(device_id_) << "\","
         << "\"device_info\":\"" << json_escape(device_info_) << "\","
         << "\"client_version\":\"" << json_escape(client_version_) << "\"}";

    std::string response_body;
    HexLM_Result result = post_json("/client/login", body.str(), false, &response_body);
    if (result != HEXLM_OK) {
        return result;
    }
    std::string parse_error;
    HexLM_ErrorInfo parse_info{};
    std::string parsed_token;
    result = parse_login_response(response_body, &parsed_token, balance, &parse_error, &parse_info);
    if (result != HEXLM_OK) {
        set_last_error_info(parse_info.result, parse_info.category, parse_error, parse_info.http_status, parse_info.api_code);
    } else {
        std::lock_guard<std::mutex> lock(session_mutex_);
        session_token_ = parsed_token;
    }
    return result;
}

HexLM_Result Client::authorize_run(HexLM_AccessDecision* decision) {
    std::string response_body;
    HexLM_Result result = post_json("/client/access/decision", "{\"action\":\"run\"}", true, &response_body);
    if (result != HEXLM_OK) {
        return result;
    }
    std::string parse_error;
    HexLM_ErrorInfo parse_info{};
    result = parse_access_decision_response(response_body, decision, &parse_error, &parse_info);
    if (result != HEXLM_OK) {
        set_last_error_info(parse_info.result, parse_info.category, parse_error, parse_info.http_status, parse_info.api_code);
    }
    return result;
}

HexLM_Result Client::authorize_feature(const char* feature_code, int quantity, HexLM_AccessDecision* decision) {
    if (cstr(feature_code).empty()) {
        set_last_error_info(HEXLM_ERROR_INVALID_ARGUMENT, "argument", "feature_code is required");
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }
    if (quantity <= 0) {
        quantity = 1;
    }

    std::ostringstream body;
    body << "{\"action\":\"feature\",\"feature_code\":\"" << json_escape(cstr(feature_code))
         << "\",\"quantity\":" << quantity << "}";

    std::string response_body;
    HexLM_Result result = post_json("/client/access/decision", body.str(), true, &response_body);
    if (result != HEXLM_OK) {
        return result;
    }
    std::string parse_error;
    HexLM_ErrorInfo parse_info{};
    result = parse_access_decision_response(response_body, decision, &parse_error, &parse_info);
    if (result != HEXLM_OK) {
        set_last_error_info(parse_info.result, parse_info.category, parse_error, parse_info.http_status, parse_info.api_code);
    }
    return result;
}

HexLM_Result Client::deduct_points(int points, const char* reason, HexLM_Balance* balance) {
    if (points <= 0) {
        set_last_error_info(HEXLM_ERROR_INVALID_ARGUMENT, "argument", "points must be positive");
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }

    std::ostringstream body;
    body << "{\"points\":" << points << ",\"reason\":\"" << json_escape(cstr(reason)) << "\"}";

    std::string response_body;
    HexLM_Result result = post_json("/client/deduct", body.str(), true, &response_body);
    if (result != HEXLM_OK) {
        return result;
    }
    std::string parse_error;
    HexLM_ErrorInfo parse_info{};
    result = parse_balance_response(response_body, balance, &parse_error, &parse_info);
    if (result != HEXLM_OK) {
        set_last_error_info(parse_info.result, parse_info.category, parse_error, parse_info.http_status, parse_info.api_code);
    }
    return result;
}

HexLM_Result Client::recharge_card(const char* card_code, HexLM_Balance* balance) {
    if (cstr(card_code).empty()) {
        set_last_error_info(HEXLM_ERROR_INVALID_ARGUMENT, "argument", "card_code is required");
        return HEXLM_ERROR_INVALID_ARGUMENT;
    }

    std::ostringstream body;
    body << "{\"cardCode\":\"" << json_escape(cstr(card_code)) << "\","
         << "\"device_id\":\"" << json_escape(device_id_) << "\","
         << "\"device_info\":\"" << json_escape(device_info_) << "\","
         << "\"client_version\":\"" << json_escape(client_version_) << "\"}";

    std::string response_body;
    HexLM_Result result = post_json("/client/recharge", body.str(), true, &response_body);
    if (result != HEXLM_OK) {
        return result;
    }
    std::string parse_error;
    HexLM_ErrorInfo parse_info{};
    result = parse_balance_response(response_body, balance, &parse_error, &parse_info);
    if (result != HEXLM_OK) {
        set_last_error_info(parse_info.result, parse_info.category, parse_error, parse_info.http_status, parse_info.api_code);
    }
    return result;
}

HexLM_Result Client::heartbeat(HexLM_Balance* balance) {
    std::string response_body;
    HexLM_Result result = post_json("/client/heartbeat", "{}", true, &response_body);
    if (result != HEXLM_OK) {
        heartbeat_failure_count_ += 1;
        notify_heartbeat_result(result, nullptr);
        return result;
    }
    std::string parse_error;
    HexLM_ErrorInfo parse_info{};
    result = parse_balance_response(response_body, balance, &parse_error, &parse_info);
    if (result != HEXLM_OK) {
        set_last_error_info(parse_info.result, parse_info.category, parse_error, parse_info.http_status, parse_info.api_code);
        heartbeat_failure_count_ += 1;
        notify_heartbeat_result(result, nullptr);
    } else {
        heartbeat_failure_count_ = 0;
        notify_heartbeat_result(HEXLM_OK, balance);
    }
    return result;
}

HexLM_Result Client::set_heartbeat_callback(HexLM_HeartbeatCallback callback, void* user_data) {
    std::lock_guard<std::mutex> lock(heartbeat_mutex_);
    heartbeat_callback_ = callback;
    heartbeat_callback_user_data_ = user_data;
    return HEXLM_OK;
}

HexLM_Result Client::start_heartbeat(int interval_seconds) {
    if (interval_seconds <= 0) {
        interval_seconds = 30;
    }

    std::lock_guard<std::mutex> lock(heartbeat_mutex_);
    if (!heartbeat_running_ && heartbeat_thread_.joinable()) {
        heartbeat_thread_.join();
    }
    if (heartbeat_running_) {
        set_last_error_info(HEXLM_ERROR_STATE, "state", "heartbeat worker is already running");
        return HEXLM_ERROR_STATE;
    }

    heartbeat_stop_requested_ = false;
    heartbeat_failure_count_ = 0;
    heartbeat_running_ = true;
    heartbeat_thread_ = std::thread([this, interval_seconds]() {
        std::unique_lock<std::mutex> lock(heartbeat_mutex_);
        while (!heartbeat_stop_requested_) {
            const int wait_seconds = heartbeat_backoff_seconds(interval_seconds, heartbeat_failure_count_.load());
            if (heartbeat_cv_.wait_for(lock, std::chrono::seconds(wait_seconds), [this]() { return heartbeat_stop_requested_; })) {
                break;
            }
            lock.unlock();
            (void)this->heartbeat(nullptr);
            lock.lock();
        }
        heartbeat_running_ = false;
    });
    return HEXLM_OK;
}

void Client::stop_heartbeat() {
    bool called_from_heartbeat_thread = false;
    {
        std::lock_guard<std::mutex> lock(heartbeat_mutex_);
        if (!heartbeat_running_ && !heartbeat_thread_.joinable()) {
            return;
        }
        heartbeat_stop_requested_ = true;
        called_from_heartbeat_thread = heartbeat_thread_.joinable() &&
                                       heartbeat_thread_.get_id() == std::this_thread::get_id();
    }
    heartbeat_cv_.notify_all();
    if (heartbeat_thread_.joinable() && !called_from_heartbeat_thread) {
        heartbeat_thread_.join();
    }
    if (!called_from_heartbeat_thread) {
        heartbeat_running_ = false;
    }
}

bool Client::is_heartbeat_running() const {
    return heartbeat_running_;
}

bool Client::is_logged_in() const {
    std::lock_guard<std::mutex> lock(session_mutex_);
    return !session_token_.empty();
}

HexLM_Result Client::clear_session() {
    stop_heartbeat();
    std::lock_guard<std::mutex> lock(session_mutex_);
    session_token_.clear();
    return HEXLM_OK;
}

void Client::notify_heartbeat_result(HexLM_Result result, const HexLM_Balance* balance) {
    HexLM_HeartbeatCallback callback = nullptr;
    void* user_data = nullptr;
    {
        std::lock_guard<std::mutex> lock(heartbeat_mutex_);
        callback = heartbeat_callback_;
        user_data = heartbeat_callback_user_data_;
    }
    if (callback == nullptr) {
        return;
    }
    HexLM_ErrorInfo error{};
    const HexLM_ErrorInfo* error_ptr = nullptr;
    if (result != HEXLM_OK) {
        error = last_error_info();
        error_ptr = &error;
    }
    callback(result, balance, error_ptr, user_data);
}

HexLM_Result Client::logout() {
    stop_heartbeat();
    std::string response_body;
    HexLM_Result result = post_json("/client/logout", "{}", true, &response_body);
    if (result == HEXLM_OK) {
        std::lock_guard<std::mutex> lock(session_mutex_);
        session_token_.clear();
    }
    return result;
}

HexLM_Result parse_login_response(const std::string& body, std::string* token, HexLM_Balance* balance, std::string* error, HexLM_ErrorInfo* info) {
    const int code = json_get_int(body, "code", -1);
    if (code != 100) {
        const std::string message = api_error_message(body);
        if (error != nullptr) *error = message;
        if (info != nullptr) {
            *info = {};
            info->result = HEXLM_ERROR_API;
            info->api_code = code;
            copy_string(info->category, sizeof(info->category), "api");
            copy_string(info->message, sizeof(info->message), message);
        }
        return HEXLM_ERROR_API;
    }
    const std::string parsed_token = json_get_string(body, "data.token");
    if (parsed_token.empty()) {
        if (error != nullptr) *error = "login response missing data.token";
        if (info != nullptr) {
            *info = {};
            info->result = HEXLM_ERROR_JSON;
            copy_string(info->category, sizeof(info->category), "json");
            copy_string(info->message, sizeof(info->message), "login response missing data.token");
        }
        return HEXLM_ERROR_JSON;
    }
    if (token != nullptr) {
        *token = parsed_token;
    }
    fill_balance_from_data(body, balance);
    return HEXLM_OK;
}

HexLM_Result parse_access_decision_response(const std::string& body, HexLM_AccessDecision* decision, std::string* error, HexLM_ErrorInfo* info) {
    const int code = json_get_int(body, "code", -1);
    if (code != 100) {
        const std::string message = api_error_message(body);
        if (error != nullptr) *error = message;
        if (info != nullptr) {
            *info = {};
            info->result = HEXLM_ERROR_API;
            info->api_code = code;
            copy_string(info->category, sizeof(info->category), "api");
            copy_string(info->message, sizeof(info->message), message);
        }
        return HEXLM_ERROR_API;
    }
    if (decision == nullptr) {
        return HEXLM_OK;
    }
    decision->allowed = json_get_bool(body, "data.allowed") ? 1 : 0;
    copy_string(decision->reason, sizeof(decision->reason), json_get_string(body, "data.reason"));
    copy_string(decision->message, sizeof(decision->message), json_get_string(body, "data.message"));
    copy_string(decision->action, sizeof(decision->action), json_get_string(body, "data.action"));
    copy_string(decision->billing_mode, sizeof(decision->billing_mode), json_get_string(body, "data.billing_mode"));
    decision->balance_time = json_get_int(body, "data.balance_time");
    decision->balance_points = json_get_int(body, "data.balance_points");
    copy_string(decision->session_status, sizeof(decision->session_status), json_get_string(body, "data.session_status"));
    copy_string(decision->feature_code, sizeof(decision->feature_code), json_get_string(body, "data.feature_code"));
    decision->quantity = json_get_int(body, "data.quantity", 1);
    decision->server_time = json_get_int64(body, "data.server_time");
    return HEXLM_OK;
}

HexLM_Result parse_balance_response(const std::string& body, HexLM_Balance* balance, std::string* error, HexLM_ErrorInfo* info) {
    const int code = json_get_int(body, "code", -1);
    if (code != 100) {
        const std::string message = api_error_message(body);
        if (error != nullptr) *error = message;
        if (info != nullptr) {
            *info = {};
            info->result = HEXLM_ERROR_API;
            info->api_code = code;
            copy_string(info->category, sizeof(info->category), "api");
            copy_string(info->message, sizeof(info->message), message);
        }
        return HEXLM_ERROR_API;
    }
    fill_balance_from_data(body, balance);
    return HEXLM_OK;
}

} // namespace hexmlm
