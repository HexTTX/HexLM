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

namespace xlm {

namespace {

std::string cstr(const char* value) {
    return value == nullptr ? std::string{} : std::string(value);
}

long long unix_seconds() {
    using namespace std::chrono;
    return duration_cast<seconds>(system_clock::now().time_since_epoch()).count();
}

void fill_balance_from_data(const std::string& body, XLM_Balance* balance) {
    if (balance == nullptr) {
        return;
    }
    balance->balance_time = json_get_int(body, "data.balance_time");
    balance->balance_points = json_get_int(body, "data.balance_points");
    balance->heartbeat_interval = json_get_int(body, "data.heartbeat_interval", json_get_int(body, "data.next_heartbeat"));
}

void fill_heartbeat_status_from_data(const std::string& body, XLM_HeartbeatStatus* status) {
    if (status == nullptr) {
        return;
    }
    status->server_time = json_get_int64(body, "data.server_time");
    copy_string(status->session_status, sizeof(status->session_status), json_get_string(body, "data.session_status"));
    status->next_heartbeat = json_get_int(body, "data.next_heartbeat");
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

bool config_has_required_fields(const XLM_Config* config, std::string* error) {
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
    /* encryption mode and keys are now optional - xlm_get_config fills them */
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

Client::Client(const XLM_Config& config)
    : base_url_(cstr(config.base_url)),
      app_id_(cstr(config.app_id)),
      device_id_(cstr(config.device_id)),
      device_info_(cstr(config.device_info)),
      client_version_(cstr(config.client_version)),
      encryption_mode_(cstr(config.encryption_mode).empty() ? "plain" : cstr(config.encryption_mode)),
      key_lifecycle_("request"),
      timeout_ms_(config.timeout_ms > 0 ? config.timeout_ms : 10000) {
    sign_key_store_.set(cstr(config.sign_key));
    version_key_store_.set(cstr(config.version_key));
    consult_key_store_.set(cstr(config.consult_key));
}

Client::~Client() {
    stop_heartbeat();
}

std::string Client::last_error() const {
    std::lock_guard<std::mutex> lock(error_mutex_);
    return last_error_;
}

XLM_ErrorInfo Client::last_error_info() const {
    std::lock_guard<std::mutex> lock(error_mutex_);
    return last_error_info_;
}

void Client::set_last_error(std::string message) {
    set_last_error_info(XLM_ERROR_INTERNAL, "internal", std::move(message));
}

void Client::set_last_error_info(XLM_Result result, const char* category, std::string message, int http_status, int api_code) {
    std::lock_guard<std::mutex> lock(error_mutex_);
    last_error_ = message;
    last_error_info_ = {};
    last_error_info_.result = result;
    last_error_info_.http_status = http_status;
    last_error_info_.api_code = api_code;
    copy_string(last_error_info_.category, sizeof(last_error_info_.category), cstr(category));
    copy_string(last_error_info_.message, sizeof(last_error_info_.message), message);
}

/* === 1. 获取配置 === */
XLM_Result Client::get_config() {
    const std::string timestamp = std::to_string(unix_seconds());
    const std::string nonce = generate_nonce();

    std::map<std::string, std::string> headers;
    headers["X-App-ID"] = app_id_;
    headers["X-Timestamp"] = timestamp;
    headers["X-Nonce"] = nonce;
    if (!device_id_.empty()) {
        headers["X-Device-ID"] = device_id_;
    }
    if (!client_version_.empty()) {
        headers["X-Version-ID"] = client_version_;
    }

    std::string http_error;
    const HttpResponse response = http_get_json(base_url_, "/public/client/config", headers, timeout_ms_, &http_error);
    if (!http_error.empty()) {
        set_last_error_info(XLM_ERROR_HTTP, "network", http_error);
        return XLM_ERROR_HTTP;
    }
    if (response.status_code < 200 || response.status_code >= 300) {
        set_last_error_info(XLM_ERROR_HTTP, "http", "http status " + std::to_string(response.status_code) + ": " + response.body, response.status_code);
        return XLM_ERROR_HTTP;
    }

    const int code = json_get_int(response.body, "code", -1);
    if (code != 100) {
        const std::string msg = api_error_message(response.body);
        set_last_error_info(XLM_ERROR_API, "api", msg);
        return XLM_ERROR_API;
    }

    const std::string cfg_enc = json_get_string(response.body, "data.encryption_mode");
    const std::string cfg_consult = json_get_string(response.body, "data.consult_key");
    const std::string cfg_sign = json_get_string(response.body, "data.sign_key");
    const std::string cfg_version_key = json_get_string(response.body, "data.version_key");
    const std::string cfg_billing = json_get_string(response.body, "data.billing_mode");
    const std::string cfg_signature = json_get_string(response.body, "data.config_signature");
    if (!verify_config_signature(cfg_enc, cfg_consult, cfg_billing, cfg_signature)) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "crypto", "config signature mismatch");
        return XLM_ERROR_INVALID_ARGUMENT;
    }

    if (!cfg_enc.empty()) {
        encryption_mode_ = cfg_enc;
    }
    if (!cfg_consult.empty()) {
        consult_key_store_.set(cfg_consult);
    }
    if (!cfg_sign.empty()) {
        sign_key_store_.set(cfg_sign);
    }
    if (!cfg_version_key.empty()) {
        version_key_store_.set(cfg_version_key);
    }

    config_fetched_ = true;
    return XLM_OK;
}

/* === 2. register === */


/* === 2. register === */
XLM_Result Client::register_account(const xlm_registerRequest& request) {
    if (cstr(request.username).empty() || cstr(request.password).empty()) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "username and password are required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::ostringstream body;
    body << "{\"username\":\"" << json_escape(cstr(request.username))
         << "\",\"password\":\"" << json_escape(cstr(request.password)) << "\"";
    if (cstr(request.email)[0] != 0) body << ",\"email\":\"" << json_escape(cstr(request.email)) << "\"";
    if (cstr(request.phone)[0] != 0) body << ",\"phone\":\"" << json_escape(cstr(request.phone)) << "\"";
    if (cstr(request.verification_code)[0] != 0) body << ",\"verification_code\":\"" << json_escape(cstr(request.verification_code)) << "\"";
    if (cstr(request.device_id)[0] != 0) body << ",\"device_id\":\"" << json_escape(cstr(request.device_id)) << "\"";
    else if (!device_id_.empty()) body << ",\"device_id\":\"" << json_escape(device_id_) << "\"";
    if (cstr(request.device_info)[0] != 0) body << ",\"device_info\":\"" << json_escape(cstr(request.device_info)) << "\"";
    else if (!device_info_.empty()) body << ",\"device_info\":\"" << json_escape(device_info_) << "\"";
    if (cstr(request.client_version)[0] != 0) body << ",\"client_version\":\"" << json_escape(cstr(request.client_version)) << "\"";
    else if (!client_version_.empty()) body << ",\"client_version\":\"" << json_escape(client_version_) << "\"";
    body << "}";
    return post_json("/client/register", body.str(), false, nullptr);
}

/* === 3. change password === */
XLM_Result Client::change_password(const xlm_change_passwordRequest& request) {
    if (cstr(request.username).empty() || cstr(request.old_password).empty() || cstr(request.new_password).empty()) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "username, old_password and new_password are required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::ostringstream body;
    body << "{\"username\":\"" << json_escape(cstr(request.username))
         << "\",\"old_password\":\"" << json_escape(cstr(request.old_password))
         << "\",\"new_password\":\"" << json_escape(cstr(request.new_password)) << "\"";
    if (cstr(request.email_or_phone)[0] != 0) body << ",\"email_or_phone\":\"" << json_escape(cstr(request.email_or_phone)) << "\"";
    if (cstr(request.verification_code)[0] != 0) body << ",\"verification_code\":\"" << json_escape(cstr(request.verification_code)) << "\"";
    if (cstr(request.device_id)[0] != 0) body << ",\"device_id\":\"" << json_escape(cstr(request.device_id)) << "\"";
    else if (!device_id_.empty()) body << ",\"device_id\":\"" << json_escape(device_id_) << "\"";
    if (cstr(request.device_info)[0] != 0) body << ",\"device_info\":\"" << json_escape(cstr(request.device_info)) << "\"";
    else if (!device_info_.empty()) body << ",\"device_info\":\"" << json_escape(device_info_) << "\"";
    if (cstr(request.client_version)[0] != 0) body << ",\"client_version\":\"" << json_escape(cstr(request.client_version)) << "\"";
    else if (!client_version_.empty()) body << ",\"client_version\":\"" << json_escape(client_version_) << "\"";
    body << "}";
    return post_json("/client/change-password", body.str(), false, nullptr);
}

/* === 4. reset password === */
XLM_Result Client::reset_request(const xlm_reset_requestInput& input) {
    if (cstr(input.username).empty()) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "username is required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::string body = "{\"username\":\"" + json_escape(cstr(input.username)) + "\"}";
    return post_json("/client/reset/request", body, false, nullptr);
}

XLM_Result Client::verify_reset(const xlm_verify_resetInput& input) {
    if (cstr(input.username).empty() || cstr(input.method).empty()) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "username and method are required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::ostringstream body;
    body << "{\"username\":\"" << json_escape(cstr(input.username))
         << "\",\"method\":\"" << json_escape(cstr(input.method)) << "\"}";
    std::string response_body;
    XLM_Result result = post_json("/client/reset/verify", body.str(), false, &response_body);
    if (result != XLM_OK) return result;
    const std::string reset_token = json_get_string(response_body, "data.reset_token");
    if (!reset_token.empty()) {
        reset_token_store_.set(reset_token);
    }
    return XLM_OK;
}

XLM_Result Client::set_password(const xlm_set_passwordInput& input) {
    if (cstr(input.username).empty() || cstr(input.reset_token).empty() || cstr(input.new_password).empty()) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "username, reset_token and new_password are required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::ostringstream body;
    body << "{\"username\":\"" << json_escape(cstr(input.username))
         << "\",\"reset_token\":\"" << json_escape(cstr(input.reset_token))
         << "\",\"new_password\":\"" << json_escape(cstr(input.new_password)) << "\"}";
    return post_json("/client/reset/password", body.str(), false, nullptr);
}

XLM_Result Client::reset_password(const std::string& username) {
    if (username.empty()) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "username is required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    xlm_reset_requestInput input{};
    input.username = username.c_str();
    return reset_request(input);
}

/* === 5. login === */
XLM_Result Client::login_account(const XLM_LoginRequest& request, XLM_Balance* balance) {
    if (cstr(request.username).empty() || cstr(request.password).empty()) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "username and password are required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::ostringstream body;
    body << "{\"authCode\":\"" << json_escape(cstr(request.username)) << "\","
         << "\"password\":\"" << json_escape(cstr(request.password)) << "\","
         << "\"device_id\":\"" << json_escape(device_id_) << "\","
         << "\"device_info\":\"" << json_escape(device_info_) << "\","
         << "\"client_version\":\"" << json_escape(client_version_) << "\"}";
    std::string response_body;
    XLM_Result result = post_json("/client/login", body.str(), false, &response_body);
    if (result != XLM_OK) return result;
    std::string parse_error;
    XLM_ErrorInfo parse_info{};
    std::string parsed_token;
    result = parse_login_response(response_body, &parsed_token, balance, &parse_error, &parse_info);
    if (result != XLM_OK) {
        set_last_error_info(parse_info.result, parse_info.category, parse_error, parse_info.http_status, parse_info.api_code);
    } else {
        std::lock_guard<std::mutex> lock(session_mutex_);
        session_token_store_.set(parsed_token);
        if (balance != nullptr && balance->heartbeat_interval > 0) {
            heartbeat_interval_seconds_ = balance->heartbeat_interval;
        }
    }
    return result;
}
/* === 6. authorize === */

XLM_Result Client::authorize(const xlm_authorizeRequest& request, XLM_AccessDecision* decision) {
    const std::string action = cstr(request.action);
    if (action != "run" && action != "feature") {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "action must be run or feature");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::ostringstream body;
    body << "{\"action\":\"" << json_escape(action) << "\"";
    if (action == "feature") {
        if (cstr(request.feature_code).empty()) {
            set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "feature_code is required");
            return XLM_ERROR_INVALID_ARGUMENT;
        }
        body << ",\"feature_code\":\"" << json_escape(cstr(request.feature_code)) << "\"";
        body << ",\"quantity\":" << (request.quantity > 0 ? request.quantity : 1);
    }
    if (cstr(request.reason)[0] != '\0') {
        body << ",\"reason\":\"" << json_escape(cstr(request.reason)) << "\"";
    }
    body << "}";
    std::string response_body;
    XLM_Result result = post_json("/client/access/decision", body.str(), true, &response_body);
    if (result != XLM_OK) return result;
    std::string parse_error;
    XLM_ErrorInfo parse_info{};
    result = parse_access_decision_response(response_body, decision, &parse_error, &parse_info);
    if (result != XLM_OK) {
        set_last_error_info(parse_info.result, parse_info.category, parse_error, parse_info.http_status, parse_info.api_code);
    }
    return result;
}

/* === 7. ping === */
XLM_Result Client::ping() {
    const std::string timestamp = std::to_string(unix_seconds());
    const std::string nonce = generate_nonce();
    std::map<std::string, std::string> headers;
    headers["X-App-ID"] = app_id_;
    headers["X-Timestamp"] = timestamp;
    headers["X-Nonce"] = nonce;
    std::string http_error;
    const HttpResponse response = http_get_json(base_url_, "/ping", headers, timeout_ms_, &http_error);
    if (!http_error.empty()) {
        set_last_error_info(XLM_ERROR_HTTP, "network", http_error);
        return XLM_ERROR_HTTP;
    }
    if (response.status_code != 200) {
        set_last_error_info(XLM_ERROR_HTTP, "http", "ping failed: " + std::to_string(response.status_code), response.status_code);
        return XLM_ERROR_HTTP;
    }
    return XLM_OK;
}

/* === 8. heartbeat === */
XLM_Result Client::heartbeat(XLM_HeartbeatStatus* status) {
    std::string response_body;
    XLM_Result result = post_json("/client/heartbeat", "{}", true, &response_body);
    if (result != XLM_OK) {
        heartbeat_failure_count_ += 1;
        notify_heartbeat_result(result, nullptr);
        return result;
    }
    std::string parse_error;
    XLM_ErrorInfo parse_info{};
    result = parse_heartbeat_response(response_body, status, &parse_error, &parse_info);
    if (result != XLM_OK) {
        set_last_error_info(parse_info.result, parse_info.category, parse_error, parse_info.http_status, parse_info.api_code);
        heartbeat_failure_count_ += 1;
        notify_heartbeat_result(result, nullptr);
    } else {
        if (status != nullptr && status->next_heartbeat > 0) {
            heartbeat_interval_seconds_ = status->next_heartbeat;
        }
        heartbeat_failure_count_ = 0;
        notify_heartbeat_result(XLM_OK, status);
    }
    return result;
}

XLM_Result Client::set_heartbeat_callback(xlm_heartbeatCallback callback, void* user_data) {
    std::lock_guard<std::mutex> lock(heartbeat_mutex_);
    heartbeat_callback_ = callback;
    heartbeat_callback_user_data_ = user_data;
    return XLM_OK;
}

XLM_Result Client::start_heartbeat() {
    std::lock_guard<std::mutex> lock(heartbeat_mutex_);
    if (!heartbeat_running_ && heartbeat_thread_.joinable()) heartbeat_thread_.join();
    if (heartbeat_running_) {
        set_last_error_info(XLM_ERROR_STATE, "state", "heartbeat worker is already running");
        return XLM_ERROR_STATE;
    }
    heartbeat_stop_requested_ = false;
    heartbeat_failure_count_ = 0;
    heartbeat_running_ = true;
    heartbeat_thread_ = std::thread([this]() {
        std::unique_lock<std::mutex> lock(heartbeat_mutex_);
        while (!heartbeat_stop_requested_) {
            lock.unlock();
            (void)this->heartbeat(nullptr);
            lock.lock();
            if (heartbeat_stop_requested_) break;
            int interval_seconds = heartbeat_interval_seconds_.load();
            if (interval_seconds <= 0) interval_seconds = 30;
            const int b = heartbeat_backoff_seconds(interval_seconds, heartbeat_failure_count_.load());
            if (heartbeat_cv_.wait_for(lock, std::chrono::seconds(b), [this]() { return heartbeat_stop_requested_; })) break;
        }
        heartbeat_running_ = false;
    });
    return XLM_OK;
}

void Client::stop_heartbeat() {
    bool called_from_heartbeat_thread = false;
    {
        std::lock_guard<std::mutex> lock(heartbeat_mutex_);
        if (!heartbeat_running_ && !heartbeat_thread_.joinable()) return;
        heartbeat_stop_requested_ = true;
        called_from_heartbeat_thread = heartbeat_thread_.joinable() && heartbeat_thread_.get_id() == std::this_thread::get_id();
    }
    heartbeat_cv_.notify_all();
    if (heartbeat_thread_.joinable() && !called_from_heartbeat_thread) heartbeat_thread_.join();
    if (!called_from_heartbeat_thread) heartbeat_running_ = false;
}

bool Client::is_heartbeat_running() const { return heartbeat_running_; }

bool Client::is_logged_in() const {
    std::lock_guard<std::mutex> lock(session_mutex_);
    return !session_token_store_.empty();
}

/* === 9. recharge === */
XLM_Result Client::recharge_card(const char* card_code, XLM_Balance* balance) {
    if (cstr(card_code).empty()) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "card_code is required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::ostringstream body;
    body << "{\"cardCode\":\"" << json_escape(cstr(card_code)) << "\"}";
    std::string response_body;
    XLM_Result result = post_json("/client/recharge", body.str(), true, &response_body);
    if (result != XLM_OK) return result;
    std::string parse_error;
    XLM_ErrorInfo parse_info{};
    result = parse_balance_response(response_body, balance, &parse_error, &parse_info);
    if (result != XLM_OK) {
        set_last_error_info(parse_info.result, parse_info.category, parse_error, parse_info.http_status, parse_info.api_code);
    }
    return result;
}

/* === 10. unbind === */
XLM_Result Client::unbind_device() {
    std::string response_body;
    XLM_Result result = post_json("/client/unbind", "{}", true, &response_body);
    if (result != XLM_OK) return result;
    return XLM_OK;
}

/* === 11. logout === */
XLM_Result Client::logout() {
    stop_heartbeat();
    std::string response_body;
    XLM_Result result = post_json("/client/logout", "{}", true, &response_body);
    if (result == XLM_OK) {
        std::lock_guard<std::mutex> lock(session_mutex_);
        session_token_store_.clear();
    }
    return result;
}

/* === 12. deduct === */
XLM_Result Client::deduct_points(int points, const char* reason, XLM_Balance* balance) {
    if (points <= 0) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "points must be positive");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::ostringstream body;
    body << "{\"points\":" << points << ",\"reason\":\"" << json_escape(cstr(reason)) << "\"}";
    std::string response_body;
    XLM_Result result = post_json("/client/deduct", body.str(), true, &response_body);
    if (result != XLM_OK) return result;
    std::string parse_error;
    XLM_ErrorInfo parse_info{};
    result = parse_balance_response(response_body, balance, &parse_error, &parse_info);
    if (result != XLM_OK) {
        set_last_error_info(parse_info.result, parse_info.category, parse_error, parse_info.http_status, parse_info.api_code);
    }
    return result;
}

/* === 13. cloud save === */
XLM_Result Client::cloud_save(const char* key, const char* value) {
    if (cstr(key).empty() || cstr(value).empty()) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "key and value are required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::ostringstream body;
    body << "{\"key\":\"" << json_escape(cstr(key)) << "\",\"value\":\"" << json_escape(cstr(value)) << "\"}";
    std::string response_body;
    XLM_Result result = post_json("/client/storage", body.str(), true, &response_body);
    if (result != XLM_OK) return result;
    return XLM_OK;
}

/* === 14. cloud read === */
XLM_Result Client::cloud_read(const char* key, char* value, size_t value_size) {
    if (cstr(key).empty()) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "key is required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::string path = std::string("/client/storage/") + cstr(key);
    std::string response_body;
    XLM_Result result = get_request(path, true, &response_body);
    if (result != XLM_OK) return result;
    const int code = json_get_int(response_body, "code", -1);
    if (code != 100) {
        set_last_error_info(XLM_ERROR_API, "api", api_error_message(response_body));
        return XLM_ERROR_API;
    }
    const std::string stored_value = json_get_string(response_body, "data.value");
    copy_string(value, value_size, stored_value);
    return XLM_OK;
}

/* === 15. cloud list === */
XLM_Result Client::cloud_list(XLM_CloudEntry* entries, int* count, int max_count) {
    if (count == nullptr) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "count is required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::string response_body;
    XLM_Result result = get_request("/client/storage", true, &response_body);
    if (result != XLM_OK) return result;
    const int code = json_get_int(response_body, "code", -1);
    if (code != 100) {
        set_last_error_info(XLM_ERROR_API, "api", api_error_message(response_body));
        return XLM_ERROR_API;
    }
    *count = json_get_int(response_body, "data.total");
    if (entries != nullptr && max_count > 0) {
        const int fill = *count < max_count ? *count : max_count;
        for (int i = 0; i < fill; ++i) {
            std::string idx = std::to_string(i);
            std::string item_key = json_get_string(response_body, "data.items[" + idx + "].key");
            copy_string(entries[i].key, sizeof(entries[i].key), item_key);
            entries[i].size = json_get_int64(response_body, "data.items[" + idx + "].size");
            entries[i].updated_at = json_get_int64(response_body, "data.items[" + idx + "].updated_at");
        }
    }
    return XLM_OK;
}

/* === helpers === */
XLM_Result Client::clear_session() {
    stop_heartbeat();
    std::lock_guard<std::mutex> lock(session_mutex_);
    session_token_store_.clear();
    return XLM_OK;
}

void Client::notify_heartbeat_result(XLM_Result result, const XLM_HeartbeatStatus* status) {
    xlm_heartbeatCallback callback = nullptr;
    void* user_data = nullptr;
    {
        std::lock_guard<std::mutex> lock(heartbeat_mutex_);
        callback = heartbeat_callback_;
        user_data = heartbeat_callback_user_data_;
    }
    if (callback == nullptr) return;
    XLM_ErrorInfo error{};
    const XLM_ErrorInfo* error_ptr = nullptr;
    if (result != XLM_OK) {
        error = last_error_info();
        error_ptr = &error;
    }
    callback(result, status, error_ptr, user_data);
}



/* === namespace-level parse helpers === */
XLM_Result parse_login_response(const std::string& body, std::string* token, XLM_Balance* balance, std::string* error, XLM_ErrorInfo* info) {
    const int code = json_get_int(body, "code", -1);
    if (code != 100) {
        const std::string message = api_error_message(body);
        if (error != nullptr) *error = message;
        if (info != nullptr) {
            *info = {};
            info->result = XLM_ERROR_API;
            info->api_code = code;
            copy_string(info->category, sizeof(info->category), "api");
            copy_string(info->message, sizeof(info->message), message);
        }
        return XLM_ERROR_API;
    }
    const std::string parsed_token = json_get_string(body, "data.token");
    if (parsed_token.empty()) {
        if (error != nullptr) *error = "login response missing data.token";
        if (info != nullptr) {
            *info = {};
            info->result = XLM_ERROR_JSON;
            copy_string(info->category, sizeof(info->category), "json");
            copy_string(info->message, sizeof(info->message), "login response missing data.token");
        }
        return XLM_ERROR_JSON;
    }
    if (token != nullptr) *token = parsed_token;
    fill_balance_from_data(body, balance);
    return XLM_OK;
}

XLM_Result parse_access_decision_response(const std::string& body, XLM_AccessDecision* decision, std::string* error, XLM_ErrorInfo* info) {
    const int code = json_get_int(body, "code", -1);
    if (code != 100) {
        const std::string message = api_error_message(body);
        if (error != nullptr) *error = message;
        if (info != nullptr) {
            *info = {};
            info->result = XLM_ERROR_API;
            info->api_code = code;
            copy_string(info->category, sizeof(info->category), "api");
            copy_string(info->message, sizeof(info->message), message);
        }
        return XLM_ERROR_API;
    }
    if (decision == nullptr) return XLM_OK;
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
    return XLM_OK;
}

XLM_Result parse_heartbeat_response(const std::string& body, XLM_HeartbeatStatus* status, std::string* error, XLM_ErrorInfo* info) {
    const int code = json_get_int(body, "code", -1);
    if (code != 100) {
        const std::string message = api_error_message(body);
        if (error != nullptr) *error = message;
        if (info != nullptr) {
            *info = {};
            info->result = XLM_ERROR_API;
            info->api_code = code;
            copy_string(info->category, sizeof(info->category), "api");
            copy_string(info->message, sizeof(info->message), message);
        }
        return XLM_ERROR_API;
    }
    fill_heartbeat_status_from_data(body, status);
    return XLM_OK;
}

XLM_Result parse_balance_response(const std::string& body, XLM_Balance* balance, std::string* error, XLM_ErrorInfo* info) {
    const int code = json_get_int(body, "code", -1);
    if (code != 100) {
        const std::string message = api_error_message(body);
        if (error != nullptr) *error = message;
        if (info != nullptr) {
            *info = {};
            info->result = XLM_ERROR_API;
            info->api_code = code;
            copy_string(info->category, sizeof(info->category), "api");
            copy_string(info->message, sizeof(info->message), message);
        }
        return XLM_ERROR_API;
    }
    fill_balance_from_data(body, balance);
    return XLM_OK;
}


std::map<std::string, std::string> Client::base_headers(const std::string& path,
                                                        const std::string& body,
                                                        bool requires_session,
                                                        const std::string& timestamp,
                                                        const std::string& nonce,
                                                        const std::string& response_pub_key) const {
    std::map<std::string, std::string> headers;
    std::string session_token;
    if (requires_session) {
        std::lock_guard<std::mutex> lock(session_mutex_);
        session_token = session_token_store_.get();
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
    if (!device_id_.empty()) {
        headers["X-Device-ID"] = device_id_;
    }
    if (!response_pub_key.empty()) {
        headers["X-Response-Pub-Key"] = response_pub_key;
    }
    if (mode_requires_sign(encryption_mode_) && !version_key_store_.empty()) {
        const std::string sign_body = response_pub_key.empty() ? body : response_pub_key;
        headers["X-Sign"] = calculate_request_sign(path, sign_body, timestamp, nonce, version_key_store_.get());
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

XLM_Result Client::post_json(const std::string& path, const std::string& body, bool requires_session, std::string* response_body) {
    if (requires_session) {
        std::lock_guard<std::mutex> lock(session_mutex_);
        if (session_token_store_.empty()) {
            set_last_error_info(XLM_ERROR_STATE, "state", "session token is missing");
            return XLM_ERROR_STATE;
        }
    }
    std::string request_body = body;
    const std::string timestamp = std::to_string(unix_seconds());
    const std::string nonce = generate_nonce();
    std::vector<uint8_t> static_private_key;
    std::vector<uint8_t> dynamic_private_key;
    if (is_lightweight_mode(encryption_mode_)) {
        std::string crypto_error;
        if (!lightweight_encrypt_base64(body, version_key_store_.get(), &request_body, &crypto_error)) {
            set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "crypto", crypto_error);
            return XLM_ERROR_INVALID_ARGUMENT;
        }
    } else if (is_static_mode(encryption_mode_)) {
        std::string crypto_error;
        if (!static_encrypt_base64(body, consult_key_store_.get(), app_id_, timestamp, &request_body, &static_private_key, &crypto_error)) {
            set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "crypto", crypto_error);
            return XLM_ERROR_INVALID_ARGUMENT;
        }
    } else if (is_dynamic_mode(encryption_mode_)) {
        std::string crypto_error;
        if (!dynamic_encrypt_base64(body, consult_key_store_.get(), app_id_, timestamp, &request_body, &dynamic_private_key, &crypto_error)) {
            set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "crypto", crypto_error);
            return XLM_ERROR_INVALID_ARGUMENT;
        }
    }
    std::string http_error;
    const HttpResponse response = http_post_json(base_url_, path, request_body, base_headers(path, body, requires_session, timestamp, nonce), timeout_ms_, &http_error);
    if (!http_error.empty()) {
        set_last_error_info(XLM_ERROR_HTTP, "network", http_error);
        return XLM_ERROR_HTTP;
    }
    if (response.status_code < 200 || response.status_code >= 300) {
        set_last_error_info(XLM_ERROR_HTTP, "http", "http status " + std::to_string(response.status_code) + ": " + response.body, response.status_code);
        return XLM_ERROR_HTTP;
    }
    std::string response_timestamp = timestamp;
    auto response_ts_it = response.headers.find("x-timestamp");
    if (response_ts_it == response.headers.end()) {
        response_ts_it = response.headers.find("X-Timestamp");
    }
    if (response_ts_it != response.headers.end() && !response_ts_it->second.empty()) {
        response_timestamp = response_ts_it->second;
    }
    if (response_body != nullptr) {
        if (is_lightweight_mode(encryption_mode_)) {
            std::string crypto_error;
            if (!lightweight_decrypt_base64(response.body, version_key_store_.get(), response_body, &crypto_error)) {
                set_last_error_info(XLM_ERROR_JSON, "crypto", crypto_error);
                return XLM_ERROR_JSON;
            }
        } else if (is_static_mode(encryption_mode_)) {
            std::string crypto_error;
            if (!static_decrypt_base64_with_private_key(response.body, static_private_key, app_id_, response_timestamp, response_body, &crypto_error)) {
                set_last_error_info(XLM_ERROR_JSON, "crypto", crypto_error);
                return XLM_ERROR_JSON;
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
                    if (!dynamic_shared_secret_from_private_key_and_peer_key(dynamic_private_key, consult_key_store_.get(), &shared_secret, &crypto_error)) {
                        set_last_error_info(XLM_ERROR_JSON, "crypto", crypto_error);
                        return XLM_ERROR_JSON;
                    }
                    if (!dynamic_decrypt_reuse_base64_with_shared_secret(response.body, shared_secret, app_id_, response_timestamp, response_body, &crypto_error)) {
                        set_last_error_info(XLM_ERROR_JSON, "crypto", crypto_error);
                        return XLM_ERROR_JSON;
                    }
                } else {
                    set_last_error_info(XLM_ERROR_JSON, "crypto", "session response missing request key");
                    return XLM_ERROR_JSON;
                }
            } else {
                if (dynamic_private_key.empty()) {
                    set_last_error_info(XLM_ERROR_JSON, "crypto", "request private key is missing");
                    return XLM_ERROR_JSON;
                }
                if (!dynamic_decrypt_base64_with_private_key(response.body, dynamic_private_key, app_id_, response_timestamp, response_body, &crypto_error)) {
                    set_last_error_info(XLM_ERROR_JSON, "crypto", crypto_error);
                    return XLM_ERROR_JSON;
                }
            }
        } else {
            *response_body = response.body;
        }
    }
    if (response_body && !response_body->empty()) {
        auto it = response.headers.find("x-response-sign");
        if (it == response.headers.end()) it = response.headers.find("X-Response-Sign");
        if (it != response.headers.end() && !it->second.empty() && !sign_key_store_.empty()) {
            if (hmac_sha256_hex(sign_key_store_.get(), *response_body) != it->second) {
                set_last_error_info(XLM_ERROR_JSON, "crypto", "response signature mismatch");
                return XLM_ERROR_JSON;
            }
        }
    }
    return XLM_OK;
}

XLM_Result Client::get_request(const std::string& path, bool requires_session, std::string* response_body) {
    if (requires_session) {
        std::lock_guard<std::mutex> lock(session_mutex_);
        if (session_token_store_.empty()) {
            set_last_error_info(XLM_ERROR_STATE, "state", "session token is missing");
            return XLM_ERROR_STATE;
        }
    }
    const std::string timestamp = std::to_string(unix_seconds());
    const std::string nonce = generate_nonce();
    std::vector<uint8_t> response_private_key;
    std::string response_pub_key;
    if (is_static_mode(encryption_mode_) || is_dynamic_mode(encryption_mode_)) {
        std::string crypto_error;
        std::string unused_payload;
        if (is_static_mode(encryption_mode_)) {
            if (!static_encrypt_base64("", consult_key_store_.get(), app_id_, timestamp, &unused_payload, &response_private_key, &crypto_error)) {
                set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "crypto", crypto_error);
                return XLM_ERROR_INVALID_ARGUMENT;
            }
        } else {
            if (!dynamic_encrypt_base64("", consult_key_store_.get(), app_id_, timestamp, &unused_payload, &response_private_key, &crypto_error)) {
                set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "crypto", crypto_error);
                return XLM_ERROR_INVALID_ARGUMENT;
            }
        }
        if (!static_public_key_base64_from_private_key_for_test(response_private_key, &response_pub_key, &crypto_error)) {
            set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "crypto", crypto_error);
            return XLM_ERROR_INVALID_ARGUMENT;
        }
    }
    std::string http_error;
    const HttpResponse response = http_get_json(base_url_, path, base_headers(path, "", requires_session, timestamp, nonce, response_pub_key), timeout_ms_, &http_error);
    if (!http_error.empty()) {
        set_last_error_info(XLM_ERROR_HTTP, "network", http_error);
        return XLM_ERROR_HTTP;
    }
    if (response.status_code < 200 || response.status_code >= 300) {
        set_last_error_info(XLM_ERROR_HTTP, "http", "http status " + std::to_string(response.status_code) + ": " + response.body, response.status_code);
        return XLM_ERROR_HTTP;
    }
    std::string response_timestamp = timestamp;
    auto response_ts_it = response.headers.find("x-timestamp");
    if (response_ts_it == response.headers.end()) {
        response_ts_it = response.headers.find("X-Timestamp");
    }
    if (response_ts_it != response.headers.end() && !response_ts_it->second.empty()) {
        response_timestamp = response_ts_it->second;
    }
    if (response_body != nullptr) {
        if (is_lightweight_mode(encryption_mode_)) {
            std::string crypto_error;
            if (!lightweight_decrypt_base64(response.body, version_key_store_.get(), response_body, &crypto_error)) {
                set_last_error_info(XLM_ERROR_JSON, "crypto", crypto_error);
                return XLM_ERROR_JSON;
            }
        } else if (is_static_mode(encryption_mode_)) {
            std::string crypto_error;
            if (!static_decrypt_base64_with_private_key(response.body, response_private_key, app_id_, response_timestamp, response_body, &crypto_error)) {
                set_last_error_info(XLM_ERROR_JSON, "crypto", crypto_error);
                return XLM_ERROR_JSON;
            }
        } else if (is_dynamic_mode(encryption_mode_)) {
            std::string crypto_error;
            if (!dynamic_decrypt_base64_with_private_key(response.body, response_private_key, app_id_, response_timestamp, response_body, &crypto_error)) {
                set_last_error_info(XLM_ERROR_JSON, "crypto", crypto_error);
                return XLM_ERROR_JSON;
            }
        } else {
            *response_body = response.body;
        }
    }
    if (response_body && !response_body->empty()) {
        auto it = response.headers.find("x-response-sign");
        if (it == response.headers.end()) it = response.headers.find("X-Response-Sign");
        if (it != response.headers.end() && !it->second.empty() && !sign_key_store_.empty()) {
            if (hmac_sha256_hex(sign_key_store_.get(), *response_body) != it->second) {
                set_last_error_info(XLM_ERROR_JSON, "crypto", "response signature mismatch");
                return XLM_ERROR_JSON;
            }
        }
        if (!response_body->empty()) {
            auto it = response.headers.find("x-response-sign");
            if (it == response.headers.end()) it = response.headers.find("X-Response-Sign");
            if (it != response.headers.end() && !it->second.empty() && !sign_key_store_.empty()) {
                if (hmac_sha256_hex(sign_key_store_.get(), *response_body) != it->second) {
                    set_last_error_info(XLM_ERROR_JSON, "crypto", "response signature mismatch");
                    return XLM_ERROR_JSON;
                }
            }
        }
    }
    return XLM_OK;
}

/* === 16. cloud delete === */
XLM_Result Client::cloud_del(const char* key) {
    if (cstr(key).empty()) {
        set_last_error_info(XLM_ERROR_INVALID_ARGUMENT, "argument", "key is required");
        return XLM_ERROR_INVALID_ARGUMENT;
    }
    std::string path = std::string("/client/storage/") + cstr(key);
    return get_request(path + "?method=delete", true, nullptr);
}

bool Client::verify_config_signature(const std::string& enc_mode, const std::string& consult_key, const std::string& billing_mode, const std::string& signature) {
    if (signature.empty() || version_key_store_.empty()) return true;
    std::string msg = enc_mode + "|" + consult_key + "|" + billing_mode;
    std::string exp = hmac_sha256_hex(version_key_store_.get(), msg);
    return !exp.empty() && exp == signature;
}

XLM_Result Client::set_key_lifecycle(const char* key_lifecycle) {
    std::lock_guard<std::mutex> lock(key_lifecycle_mutex_);
    key_lifecycle_ = (std::string(key_lifecycle ? key_lifecycle : "") == "session") ? "session" : "request";
    return XLM_OK;
}

} // namespace xlm
