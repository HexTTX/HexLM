#pragma once

#include <stddef.h>

#if defined(XLM_STATIC_LIB)
#define XLM_API
#elif defined(_WIN32)
#if defined(XLM_RUNTIME_BUILD)
#define XLM_API __declspec(dllexport)
#else
#define XLM_API __declspec(dllimport)
#endif
#else
#define XLM_API
#endif

#ifdef __cplusplus
extern "C" {
#endif

/* handle */
typedef struct XLM_Client* XLM_ClientHandle;

/* result codes */
typedef enum XLM_Result {
    XLM_OK = 0,
    XLM_ERROR_INVALID_ARGUMENT = 1,
    XLM_ERROR_HTTP = 2,
    XLM_ERROR_JSON = 3,
    XLM_ERROR_API = 4,
    XLM_ERROR_STATE = 5,
    XLM_ERROR_INTERNAL = 100
} XLM_Result;

/* config */
typedef struct XLM_Config {
    const char* base_url;
    const char* app_id;
    const char* device_id;
    const char* device_info;
    int timeout_ms;
    /* optional - xlm_get_config fills these */
    const char* encryption_mode;
    const char* client_version;
    const char* sign_key;
    const char* version_key;
    const char* consult_key;
} XLM_Config;

/* login request */
typedef struct XLM_LoginRequest {
    const char* username;
    const char* password;
} XLM_LoginRequest;

/* balance */
typedef struct XLM_Balance {
    int balance_time;
    int balance_points;
    int heartbeat_interval;
} XLM_Balance;

/* heartbeat status */
typedef struct XLM_HeartbeatStatus {
    long long server_time;
    char session_status[32];
    int next_heartbeat;
} XLM_HeartbeatStatus;

/* authorize request */
typedef struct xlm_authorizeRequest {
    const char* action;
    const char* feature_code;
    int quantity;
    const char* reason;
} xlm_authorizeRequest;

/* access decision */
typedef struct XLM_AccessDecision {
    int allowed;
    char reason[64];
    char message[256];
    char action[32];
    char billing_mode[32];
    int balance_time;
    int balance_points;
    char session_status[32];
    char feature_code[128];
    int quantity;
    long long server_time;
} XLM_AccessDecision;

/* register request */
typedef struct xlm_registerRequest {
    const char* username;
    const char* password;
    const char* email;
    const char* phone;
    const char* verification_code;
    const char* device_id;
    const char* device_info;
    const char* client_version;
} xlm_registerRequest;

/* change password request */
typedef struct xlm_change_passwordRequest {
    const char* username;
    const char* old_password;
    const char* new_password;
    const char* email_or_phone;
    const char* verification_code;
    const char* device_id;
    const char* device_info;
    const char* client_version;
} xlm_change_passwordRequest;

/* reset password inputs */
typedef struct xlm_reset_requestInput {
    const char* username;
} xlm_reset_requestInput;

typedef struct xlm_verify_resetInput {
    const char* username;
    const char* method;
    const char* code;
    const char* answer1;
    const char* answer2;
    const char* device_id;
    const char* card_code;
} xlm_verify_resetInput;

typedef struct xlm_set_passwordInput {
    const char* username;
    const char* reset_token;
    const char* new_password;
} xlm_set_passwordInput;

/* error info */
typedef struct XLM_ErrorInfo {
    XLM_Result result;
    int http_status;
    int api_code;
    char category[32];
    char message[256];
} XLM_ErrorInfo;

/* cloud entry */
typedef struct XLM_CloudEntry {
    char key[256];
    long long size;
    long long updated_at;
} XLM_CloudEntry;

/* heartbeat callback */
typedef void (*xlm_heartbeatCallback)(XLM_Result result, const XLM_HeartbeatStatus* status, const XLM_ErrorInfo* error, void* user_data);

/* lifecycle */
XLM_API XLM_ClientHandle xlm_create_client(const XLM_Config* config);
XLM_API void xlm_destroy_client(XLM_ClientHandle client);

/* 1. get config */
XLM_API XLM_Result xlm_get_config(XLM_ClientHandle client);

/* 2. register */
XLM_API XLM_Result xlm_register(XLM_ClientHandle client, const xlm_registerRequest* request);

/* 3. change password */
XLM_API XLM_Result xlm_change_password(XLM_ClientHandle client, const xlm_change_passwordRequest* request);

/* 4. reset password */
XLM_API XLM_Result xlm_reset_request(XLM_ClientHandle client, const xlm_reset_requestInput* input);
XLM_API XLM_Result xlm_verify_reset(XLM_ClientHandle client, const xlm_verify_resetInput* input);
XLM_API XLM_Result xlm_set_password(XLM_ClientHandle client, const xlm_set_passwordInput* input);
XLM_API XLM_Result xlm_reset_password(XLM_ClientHandle client, const char* username);

/* 5. login */
XLM_API XLM_Result xlm_login_account(XLM_ClientHandle client, const XLM_LoginRequest* request, XLM_Balance* balance);

/* 6. authorize */
XLM_API XLM_Result xlm_authorize(XLM_ClientHandle client, const xlm_authorizeRequest* request, XLM_AccessDecision* decision);

/* 7. ping */
XLM_API XLM_Result xlm_ping(XLM_ClientHandle client);

/* 8. heartbeat */
XLM_API XLM_Result xlm_heartbeat(XLM_ClientHandle client, XLM_HeartbeatStatus* status);
XLM_API XLM_Result xlm_set_heartbeat_callback(XLM_ClientHandle client, xlm_heartbeatCallback callback, void* user_data);
XLM_API XLM_Result xlm_start_heartbeat(XLM_ClientHandle client);
XLM_API void xlm_stop_heartbeat(XLM_ClientHandle client);
XLM_API int xlm_is_heartbeat_running(XLM_ClientHandle client);
XLM_API int xlm_is_logged_in(XLM_ClientHandle client);

/* 9. recharge card */
XLM_API XLM_Result xlm_recharge_card(XLM_ClientHandle client, const char* card_code, XLM_Balance* balance);

/* 10. unbind device */
XLM_API XLM_Result xlm_unbind_device(XLM_ClientHandle client);

/* 11. logout */
XLM_API XLM_Result xlm_logout(XLM_ClientHandle client);

/* 12. deduct points */
XLM_API XLM_Result xlm_deduct_points(XLM_ClientHandle client, int points, const char* reason, XLM_Balance* balance);

/* 13-15. cloud storage */
XLM_API XLM_Result xlm_cloud_save(XLM_ClientHandle client, const char* key, const char* value);
XLM_API XLM_Result xlm_cloud_read(XLM_ClientHandle client, const char* key, char* value, size_t value_size);
XLM_API XLM_Result xlm_cloud_list(XLM_ClientHandle client, XLM_CloudEntry* entries, int* count, int max_count);
XLM_API XLM_Result xlm_cloud_del(XLM_ClientHandle client, const char* key);

/* helpers */
XLM_API XLM_Result xlm_get_last_global_error(char* buffer, size_t buffer_size);
XLM_API XLM_Result xlm_get_last_error(XLM_ClientHandle client, char* buffer, size_t buffer_size);
XLM_API XLM_Result xlm_set_key_lifecycle(XLM_ClientHandle client, const char* key_lifecycle);
XLM_API XLM_Result xlm_get_last_errorInfo(XLM_ClientHandle client, XLM_ErrorInfo* info);
XLM_API XLM_Result xlm_clear_session(XLM_ClientHandle client);

#ifdef __cplusplus
}
#endif
