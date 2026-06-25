#pragma once

#include <stddef.h>

#if defined(_WIN32)
#if defined(HEXLM_SDK_BUILD)
#define HEXLM_API __declspec(dllexport)
#else
#define HEXLM_API __declspec(dllimport)
#endif
#else
#define HEXLM_API
#endif

#ifdef __cplusplus
extern "C" {
#endif

/* handle */
typedef struct HexLM_Client* HexLM_ClientHandle;

/* result codes */
typedef enum HexLM_Result {
    HEXLM_OK = 0,
    HEXLM_ERROR_INVALID_ARGUMENT = 1,
    HEXLM_ERROR_HTTP = 2,
    HEXLM_ERROR_JSON = 3,
    HEXLM_ERROR_API = 4,
    HEXLM_ERROR_STATE = 5,
    HEXLM_ERROR_INTERNAL = 100
} HexLM_Result;

/* config */
typedef struct HexLM_Config {
    const char* base_url;
    const char* app_id;
    const char* device_id;
    const char* device_info;
    int timeout_ms;
    /* optional - HexLM_GetConfig fills these */
    const char* encryption_mode;
    const char* client_version;
    const char* sign_key;
    const char* version_key;
    const char* consult_key;
} HexLM_Config;

/* login request */
typedef struct HexLM_LoginRequest {
    const char* username;
    const char* password;
} HexLM_LoginRequest;

/* balance */
typedef struct HexLM_Balance {
    int balance_time;
    int balance_points;
    int heartbeat_interval;
} HexLM_Balance;

/* authorize request */
typedef struct HexLM_AuthorizeRequest {
    const char* action;
    const char* feature_code;
    int quantity;
    const char* reason;
} HexLM_AuthorizeRequest;

/* access decision */
typedef struct HexLM_AccessDecision {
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
} HexLM_AccessDecision;

/* register request */
typedef struct HexLM_RegisterRequest {
    const char* username;
    const char* password;
    const char* email;
    const char* phone;
    const char* verification_code;
    const char* device_id;
    const char* device_info;
    const char* client_version;
} HexLM_RegisterRequest;

/* change password request */
typedef struct HexLM_ChangePasswordRequest {
    const char* username;
    const char* old_password;
    const char* new_password;
    const char* email_or_phone;
    const char* verification_code;
    const char* device_id;
    const char* device_info;
    const char* client_version;
} HexLM_ChangePasswordRequest;

/* reset password inputs */
typedef struct HexLM_ResetRequestInput {
    const char* username;
} HexLM_ResetRequestInput;

typedef struct HexLM_VerifyResetInput {
    const char* username;
    const char* method;
    const char* code;
    const char* answer1;
    const char* answer2;
    const char* device_id;
    const char* card_code;
} HexLM_VerifyResetInput;

typedef struct HexLM_SetPasswordInput {
    const char* username;
    const char* reset_token;
    const char* new_password;
} HexLM_SetPasswordInput;

/* error info */
typedef struct HexLM_ErrorInfo {
    HexLM_Result result;
    int http_status;
    int api_code;
    char category[32];
    char message[256];
} HexLM_ErrorInfo;

/* cloud entry */
typedef struct HexLM_CloudEntry {
    char key[256];
    long long size;
    long long updated_at;
} HexLM_CloudEntry;

/* heartbeat callback */
typedef void (*HexLM_HeartbeatCallback)(HexLM_Result result, const HexLM_Balance* balance, const HexLM_ErrorInfo* error, void* user_data);

/* lifecycle */
HEXLM_API HexLM_ClientHandle HexLM_CreateClient(const HexLM_Config* config);
HEXLM_API void HexLM_DestroyClient(HexLM_ClientHandle client);

/* 1. get config */
HEXLM_API HexLM_Result HexLM_GetConfig(HexLM_ClientHandle client);

/* 2. register */
HEXLM_API HexLM_Result HexLM_Register(HexLM_ClientHandle client, const HexLM_RegisterRequest* request);

/* 3. change password */
HEXLM_API HexLM_Result HexLM_ChangePassword(HexLM_ClientHandle client, const HexLM_ChangePasswordRequest* request);

/* 4. reset password */
HEXLM_API HexLM_Result HexLM_ResetRequest(HexLM_ClientHandle client, const HexLM_ResetRequestInput* input);
HEXLM_API HexLM_Result HexLM_VerifyReset(HexLM_ClientHandle client, const HexLM_VerifyResetInput* input);
HEXLM_API HexLM_Result HexLM_SetPassword(HexLM_ClientHandle client, const HexLM_SetPasswordInput* input);
HEXLM_API HexLM_Result HexLM_ResetPassword(HexLM_ClientHandle client, const char* username);

/* 5. login */
HEXLM_API HexLM_Result HexLM_LoginAccount(HexLM_ClientHandle client, const HexLM_LoginRequest* request, HexLM_Balance* balance);

/* 6. authorize */
HEXLM_API HexLM_Result HexLM_Authorize(HexLM_ClientHandle client, const HexLM_AuthorizeRequest* request, HexLM_AccessDecision* decision);

/* 7. ping */
HEXLM_API HexLM_Result HexLM_Ping(HexLM_ClientHandle client);

/* 8. heartbeat */
HEXLM_API HexLM_Result HexLM_Heartbeat(HexLM_ClientHandle client, HexLM_Balance* balance);
HEXLM_API HexLM_Result HexLM_SetHeartbeatCallback(HexLM_ClientHandle client, HexLM_HeartbeatCallback callback, void* user_data);
HEXLM_API HexLM_Result HexLM_StartHeartbeat(HexLM_ClientHandle client, int interval_seconds);
HEXLM_API void HexLM_StopHeartbeat(HexLM_ClientHandle client);
HEXLM_API int HexLM_IsHeartbeatRunning(HexLM_ClientHandle client);
HEXLM_API int HexLM_IsLoggedIn(HexLM_ClientHandle client);

/* 9. recharge card */
HEXLM_API HexLM_Result HexLM_RechargeCard(HexLM_ClientHandle client, const char* card_code, HexLM_Balance* balance);

/* 10. unbind device */
HEXLM_API HexLM_Result HexLM_UnbindDevice(HexLM_ClientHandle client);

/* 11. logout */
HEXLM_API HexLM_Result HexLM_Logout(HexLM_ClientHandle client);

/* 12. deduct points */
HEXLM_API HexLM_Result HexLM_DeductPoints(HexLM_ClientHandle client, int points, const char* reason, HexLM_Balance* balance);

/* 13-15. cloud storage */
HEXLM_API HexLM_Result HexLM_CloudSave(HexLM_ClientHandle client, const char* key, const char* value);
HEXLM_API HexLM_Result HexLM_CloudRead(HexLM_ClientHandle client, const char* key, char* value, size_t value_size);
HEXLM_API HexLM_Result HexLM_CloudList(HexLM_ClientHandle client, HexLM_CloudEntry* entries, int* count, int max_count);
HEXLM_API HexLM_Result HexLM_CloudDel(HexLM_ClientHandle client, const char* key);

/* helpers */
HEXLM_API HexLM_Result HexLM_GetLastGlobalError(char* buffer, size_t buffer_size);
HEXLM_API HexLM_Result HexLM_GetLastError(HexLM_ClientHandle client, char* buffer, size_t buffer_size);
HEXLM_API HexLM_Result HexLM_SetKeyLifecycle(HexLM_ClientHandle client, const char* key_lifecycle);
HEXLM_API HexLM_Result HexLM_GetLastErrorInfo(HexLM_ClientHandle client, HexLM_ErrorInfo* info);
HEXLM_API HexLM_Result HexLM_ClearSession(HexLM_ClientHandle client);

#ifdef __cplusplus
}
#endif
