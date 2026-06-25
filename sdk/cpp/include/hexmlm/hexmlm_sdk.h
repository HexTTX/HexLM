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

typedef struct HexLM_Client* HexLM_ClientHandle;

typedef enum HexLM_Result {
    HEXLM_OK = 0,
    HEXLM_ERROR_INVALID_ARGUMENT = 1,
    HEXLM_ERROR_HTTP = 2,
    HEXLM_ERROR_JSON = 3,
    HEXLM_ERROR_API = 4,
    HEXLM_ERROR_STATE = 5,
    HEXLM_ERROR_INTERNAL = 100
} HexLM_Result;

typedef struct HexLM_Config {
    const char* base_url;
    const char* app_id;
    const char* device_id;
    const char* device_info;
    const char* client_version;
    const char* encryption_mode;
    const char* sign_key;
    const char* version_key;
    const char* consult_key;
    int timeout_ms;
} HexLM_Config;

typedef struct HexLM_LoginRequest {
    const char* username;
    const char* password;
} HexLM_LoginRequest;

typedef struct HexLM_Balance {
    int balance_time;
    int balance_points;
    int heartbeat_interval;
} HexLM_Balance;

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

typedef struct HexLM_ErrorInfo {
    HexLM_Result result;
    int http_status;
    int api_code;
    char category[32];
    char message[256];
} HexLM_ErrorInfo;

typedef void (*HexLM_HeartbeatCallback)(HexLM_Result result, const HexLM_Balance* balance, const HexLM_ErrorInfo* error, void* user_data);

HEXLM_API HexLM_ClientHandle HexLM_CreateClient(const HexLM_Config* config);
HEXLM_API void HexLM_DestroyClient(HexLM_ClientHandle client);
HEXLM_API HexLM_Result HexLM_GetLastGlobalError(char* buffer, size_t buffer_size);
HEXLM_API HexLM_Result HexLM_GetLastError(HexLM_ClientHandle client, char* buffer, size_t buffer_size);
HEXLM_API HexLM_Result HexLM_GetLastErrorInfo(HexLM_ClientHandle client, HexLM_ErrorInfo* info);
HEXLM_API HexLM_Result HexLM_SetKeyLifecycle(HexLM_ClientHandle client, const char* key_lifecycle);

HEXLM_API HexLM_Result HexLM_LoginAccount(HexLM_ClientHandle client, const HexLM_LoginRequest* request, HexLM_Balance* balance);
HEXLM_API HexLM_Result HexLM_AuthorizeRun(HexLM_ClientHandle client, HexLM_AccessDecision* decision);
HEXLM_API HexLM_Result HexLM_AuthorizeFeature(HexLM_ClientHandle client, const char* feature_code, int quantity, HexLM_AccessDecision* decision);
HEXLM_API HexLM_Result HexLM_DeductPoints(HexLM_ClientHandle client, int points, const char* reason, HexLM_Balance* balance);
HEXLM_API HexLM_Result HexLM_RechargeCard(HexLM_ClientHandle client, const char* card_code, HexLM_Balance* balance);
HEXLM_API HexLM_Result HexLM_Heartbeat(HexLM_ClientHandle client, HexLM_Balance* balance);
HEXLM_API HexLM_Result HexLM_SetHeartbeatCallback(HexLM_ClientHandle client, HexLM_HeartbeatCallback callback, void* user_data);
HEXLM_API HexLM_Result HexLM_StartHeartbeat(HexLM_ClientHandle client, int interval_seconds);
HEXLM_API void HexLM_StopHeartbeat(HexLM_ClientHandle client);
HEXLM_API int HexLM_IsHeartbeatRunning(HexLM_ClientHandle client);
HEXLM_API int HexLM_IsLoggedIn(HexLM_ClientHandle client);
HEXLM_API HexLM_Result HexLM_ClearSession(HexLM_ClientHandle client);
HEXLM_API HexLM_Result HexLM_Logout(HexLM_ClientHandle client);

#ifdef __cplusplus
}
#endif
