#pragma once

#include "hexmlm/hexmlm_sdk.h"

#include <map>
#include <string>

namespace hexmlm {

struct HttpResponse {
    int status_code = 0;
    std::string body;
};

class Client {
public:
    explicit Client(const HexLM_Config& config);

    HexLM_Result login_account(const HexLM_LoginRequest& request, HexLM_Balance* balance);
    HexLM_Result authorize_run(HexLM_AccessDecision* decision);
    HexLM_Result authorize_feature(const char* feature_code, int quantity, HexLM_AccessDecision* decision);
    HexLM_Result deduct_points(int points, const char* reason, HexLM_Balance* balance);
    HexLM_Result heartbeat(HexLM_Balance* balance);
    HexLM_Result logout();

    const std::string& last_error() const;
    void set_last_error(std::string message);

private:
    std::string base_url_;
    std::string app_id_;
    std::string device_id_;
    std::string device_info_;
    std::string client_version_;
    std::string encryption_mode_;
    std::string sign_key_;
    std::string session_token_;
    int timeout_ms_ = 10000;
    std::string last_error_;

    HexLM_Result post_json(const std::string& path, const std::string& body, bool requires_session, std::string* response_body);
    std::map<std::string, std::string> base_headers(const std::string& path, const std::string& body, bool requires_session) const;
};

bool config_has_required_fields(const HexLM_Config* config, std::string* error);
void copy_string(char* buffer, size_t buffer_size, const std::string& value);
HexLM_Result parse_login_response(const std::string& body, std::string* token, HexLM_Balance* balance, std::string* error);
HexLM_Result parse_access_decision_response(const std::string& body, HexLM_AccessDecision* decision, std::string* error);
HexLM_Result parse_balance_response(const std::string& body, HexLM_Balance* balance, std::string* error);

HttpResponse http_post_json(const std::string& base_url,
                            const std::string& path,
                            const std::string& body,
                            const std::map<std::string, std::string>& headers,
                            int timeout_ms,
                            std::string* error);

} // namespace hexmlm
