#pragma once

#include "hexmlm/hexmlm_sdk.h"

#include <atomic>
#include <condition_variable>
#include <map>
#include <mutex>
#include <string>
#include <thread>
#include <vector>

namespace hexmlm {

struct HttpResponse {
    int status_code = 0;
    std::string body;
    std::map<std::string, std::string> headers;
};

class Client {
public:
    explicit Client(const HexLM_Config& config);
    ~Client();

    HexLM_Result login_account(const HexLM_LoginRequest& request, HexLM_Balance* balance);
    HexLM_Result authorize_run(HexLM_AccessDecision* decision);
    HexLM_Result authorize_feature(const char* feature_code, int quantity, HexLM_AccessDecision* decision);
    HexLM_Result deduct_points(int points, const char* reason, HexLM_Balance* balance);
    HexLM_Result recharge_card(const char* card_code, HexLM_Balance* balance);
    HexLM_Result heartbeat(HexLM_Balance* balance);
    HexLM_Result set_heartbeat_callback(HexLM_HeartbeatCallback callback, void* user_data);
    HexLM_Result start_heartbeat(int interval_seconds);
    void stop_heartbeat();
    bool is_heartbeat_running() const;
    bool is_logged_in() const;
    HexLM_Result clear_session();
    HexLM_Result logout();
    HexLM_Result set_key_lifecycle(const char* key_lifecycle);

    std::string last_error() const;
    HexLM_ErrorInfo last_error_info() const;
    void set_last_error(std::string message);
    void set_last_error_info(HexLM_Result result, const char* category, std::string message, int http_status = 0, int api_code = 0);

private:
    std::string base_url_;
    std::string app_id_;
    std::string device_id_;
    std::string device_info_;
    std::string client_version_;
    std::string encryption_mode_;
    std::string sign_key_;
    std::string version_key_;
    std::string consult_key_;
    std::string key_lifecycle_;
    mutable std::mutex key_lifecycle_mutex_;
    mutable std::mutex session_mutex_;
    std::string session_token_;
    int timeout_ms_ = 10000;
    mutable std::mutex error_mutex_;
    std::string last_error_;
    HexLM_ErrorInfo last_error_info_{};
    mutable std::mutex heartbeat_mutex_;
    std::condition_variable heartbeat_cv_;
    std::thread heartbeat_thread_;
    std::atomic<bool> heartbeat_running_{false};
    std::atomic<int> heartbeat_failure_count_{0};
    HexLM_HeartbeatCallback heartbeat_callback_ = nullptr;
    void* heartbeat_callback_user_data_ = nullptr;
    bool heartbeat_stop_requested_ = false;

    HexLM_Result post_json(const std::string& path, const std::string& body, bool requires_session, std::string* response_body);
    bool is_dynamic_session_mode() const;
    std::map<std::string, std::string> base_headers(const std::string& path,
                                                    const std::string& body,
                                                    bool requires_session,
                                                    const std::string& timestamp,
                                                    const std::string& nonce) const;
    void notify_heartbeat_result(HexLM_Result result, const HexLM_Balance* balance);
};

bool config_has_required_fields(const HexLM_Config* config, std::string* error);
int heartbeat_backoff_seconds(int interval_seconds, int consecutive_failures);
void copy_string(char* buffer, size_t buffer_size, const std::string& value);
HexLM_Result parse_login_response(const std::string& body, std::string* token, HexLM_Balance* balance, std::string* error, HexLM_ErrorInfo* info = nullptr);
HexLM_Result parse_access_decision_response(const std::string& body, HexLM_AccessDecision* decision, std::string* error, HexLM_ErrorInfo* info = nullptr);
HexLM_Result parse_balance_response(const std::string& body, HexLM_Balance* balance, std::string* error, HexLM_ErrorInfo* info = nullptr);

HttpResponse http_post_json(const std::string& base_url,
                            const std::string& path,
                            const std::string& body,
                            const std::map<std::string, std::string>& headers,
                            int timeout_ms,
                            std::string* error);

} // namespace hexmlm
