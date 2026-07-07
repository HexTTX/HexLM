#pragma once

#include "xlm/xlm_runtime.h"
#include "keystore.hpp"

#include <atomic>
#include <condition_variable>
#include <map>
#include <mutex>
#include <string>
#include <thread>
#include <vector>

namespace xlm {

struct HttpResponse {
    int status_code = 0;
    std::string body;
    std::map<std::string, std::string> headers;
};

class Client {
public:
    explicit Client(const XLM_Config& config);
    ~Client();

    /* 1. 获取配置 */
    XLM_Result get_config();

    /* 2. 注册 */
    XLM_Result register_account(const xlm_registerRequest& request);

    /* 3. 改密 */
    XLM_Result change_password(const xlm_change_passwordRequest& request);

    /* 4. 密码重置 */
    XLM_Result reset_request(const xlm_reset_requestInput& input);
    XLM_Result verify_reset(const xlm_verify_resetInput& input);
    XLM_Result set_password(const xlm_set_passwordInput& input);
    XLM_Result reset_password(const std::string& username);

    /* 5. 登录 */
    XLM_Result login_account(const XLM_LoginRequest& request, XLM_Balance* balance);

    /* 6. 授权（统一 action=run / feature） */
    XLM_Result authorize(const xlm_authorizeRequest& request, XLM_AccessDecision* decision);

    /* 7. Ping */
    XLM_Result ping();

    /* 8. 心跳 */
    XLM_Result heartbeat(XLM_HeartbeatStatus* status);
    XLM_Result set_heartbeat_callback(xlm_heartbeatCallback callback, void* user_data);
    XLM_Result start_heartbeat();
    void stop_heartbeat();
    bool is_heartbeat_running() const;
    bool is_logged_in() const;

    /* 9. 充值 */
    XLM_Result recharge_card(const char* card_code, XLM_Balance* balance);

    /* 10. 解绑 */
    XLM_Result unbind_device();

    /* 11. 登出 */
    XLM_Result logout();

    /* 12. 扣点 */
    XLM_Result deduct_points(int points, const char* reason, XLM_Balance* balance);

    /* 13-15. 云端 */
    XLM_Result cloud_save(const char* key, const char* value);
    XLM_Result cloud_read(const char* key, char* value, size_t value_size);
    XLM_Result cloud_list(XLM_CloudEntry* entries, int* count, int max_count);
    XLM_Result cloud_del(const char* key);

    /* 辅助 */
    XLM_Result clear_session();
    XLM_Result set_key_lifecycle(const char* key_lifecycle);
    std::string last_error() const;
    XLM_ErrorInfo last_error_info() const;
    bool verify_config_signature(const std::string& enc_mode, const std::string& consult_key, const std::string& sign_key, const std::string& billing_mode, const std::string& signature);
    void set_last_error(std::string message);
    void set_last_error_info(XLM_Result result, const char* category, std::string message, int http_status = 0, int api_code = 0);

private:
    std::string base_url_;
    std::string app_id_;
    std::string device_id_;
    std::string device_info_;
    std::string client_version_;
    std::string encryption_mode_;
    KeyStore sign_key_store_;
    KeyStore version_key_store_;
    KeyStore consult_key_store_;
    std::string key_lifecycle_;
    bool config_fetched_ = false;
    mutable std::mutex key_lifecycle_mutex_;
    mutable std::mutex session_mutex_;
    KeyStore session_token_store_;
    KeyStore reset_token_store_;
    int timeout_ms_ = 10000;
    mutable std::mutex error_mutex_;
    std::string last_error_;
    XLM_ErrorInfo last_error_info_{};
    mutable std::mutex heartbeat_mutex_;
    std::condition_variable heartbeat_cv_;
    std::thread heartbeat_thread_;
    std::atomic<bool> heartbeat_running_{false};
    std::atomic<int> heartbeat_failure_count_{0};
    std::atomic<int> heartbeat_interval_seconds_{30};
    xlm_heartbeatCallback heartbeat_callback_ = nullptr;
    void* heartbeat_callback_user_data_ = nullptr;
    bool heartbeat_stop_requested_ = false;

    /* internal */
    XLM_Result post_json(const std::string& path, const std::string& body, bool requires_session, std::string* response_body);
    XLM_Result get_request(const std::string& path, bool requires_session, std::string* response_body);
    bool is_dynamic_session_mode() const;
    std::map<std::string, std::string> base_headers(const std::string& path,
                                                    const std::string& body,
                                                    bool requires_session,
                                                    const std::string& timestamp,
                                                    const std::string& nonce,
                                                    const std::string& response_pub_key = "") const;
    void notify_heartbeat_result(XLM_Result result, const XLM_HeartbeatStatus* status);
};

/* namespace-level helpers */
bool config_has_required_fields(const XLM_Config* config, std::string* error);
int heartbeat_backoff_seconds(int interval_seconds, int consecutive_failures);
void copy_string(char* buffer, size_t buffer_size, const std::string& value);
XLM_Result parse_login_response(const std::string& body, std::string* token, XLM_Balance* balance, std::string* error, XLM_ErrorInfo* info = nullptr);
XLM_Result parse_access_decision_response(const std::string& body, XLM_AccessDecision* decision, std::string* error, XLM_ErrorInfo* info = nullptr);
XLM_Result parse_heartbeat_response(const std::string& body, XLM_HeartbeatStatus* status, std::string* error, XLM_ErrorInfo* info = nullptr);
XLM_Result parse_balance_response(const std::string& body, XLM_Balance* balance, std::string* error, XLM_ErrorInfo* info = nullptr);

HttpResponse http_get_json(const std::string& base_url,
                           const std::string& path,
                           const std::map<std::string, std::string>& headers,
                           int timeout_ms,
                           std::string* error);

HttpResponse http_post_json(const std::string& base_url,
                            const std::string& path,
                            const std::string& body,
                            const std::map<std::string, std::string>& headers,
                            int timeout_ms,
                            std::string* error);

} // namespace xlm
