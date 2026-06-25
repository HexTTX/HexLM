# HexLM C++ SDK

这是 HexLM 客户端 SDK 的 C++ DLL。它面向 Windows 客户端集成，导出稳定 C ABI，内部使用 C++ 实现。

## 16 个核心业务方法

SDK 提供以下 16 个核心方法，按编号排列：

| # | 方法 | C ABI | 后端端点 | 需要 Session |
|---|---|---|---|---|
| 1 | 获取配置 | `HexLM_GetConfig` | `GET /public/client/config` | 否 |
| 2 | 用户注册 | `HexLM_Register` | `POST /client/register` | 否 |
| 3 | 密码修改 | `HexLM_ChangePassword` | `POST /client/change-password` | 否 |
| 4 | 密码重置 | `HexLM_ResetPassword` (简易) / `HexLM_ResetRequest` + `HexLM_VerifyReset` + `HexLM_SetPassword` (分段) | `POST /client/reset/*` | 否 |
| 5 | 用户登录 | `HexLM_LoginAccount` | `POST /client/login` | 否 |
| 6 | 授权验证 | `HexLM_Authorize` | `POST /client/access/decision` | 是 |
| 7 | Ping 测试 | `HexLM_Ping` | `GET /ping` | 否 |
| 8 | 心跳守护 | `HexLM_Heartbeat` / `HexLM_StartHeartbeat` | `POST /client/heartbeat` | 是 |
| 9 | 用户充值 | `HexLM_RechargeCard` | `POST /client/recharge` | 是 |
| 10 | 解绑当前 | `HexLM_UnbindDevice` | `POST /client/unbind` | 是 |
| 11 | 退出登录 | `HexLM_Logout` | `POST /client/logout` | 是 |
| 12 | 扣减点数 | `HexLM_DeductPoints` | `POST /client/deduct` | 是 |
| 13 | 云端读取 | `HexLM_CloudRead` | `GET /client/storage/:key` | 是 |
| 14 | 云端保存 | `HexLM_CloudSave` | `POST /client/storage` | 是 |
| 15 | 云端列表 | `HexLM_CloudList` | `GET /client/storage` | 是 |

### 辅助函数

| 函数 | 说明 |
|---|---|
| `HexLM_CreateClient` / `HexLM_DestroyClient` | SDK 生命周期 |
| `HexLM_GetLastError` / `HexLM_GetLastErrorInfo` | 错误信息查询 |
| `HexLM_StartHeartbeat` / `HexLM_StopHeartbeat` | 后台心跳线程管理 |
| `HexLM_IsHeartbeatRunning` / `HexLM_IsLoggedIn` | 状态查询 |
| `HexLM_ClearSession` | 清除本地会话（不请求后端） |
| `HexLM_SetKeyLifecycle` | Dynamic 模式下切换 request/session 生命周期 |

## 设计理念：配置发现优先

SDK 的设计理念是**客户端先通过"获取配置"发现服务端能力，再执行后续业务调用**。

典型的初始化流程：

```c
HexLM_Config config;
config.base_url = "http://localhost:8000";
config.app_id = "your-app-id";
config.device_id = "demo-device-001";

HexLM_ClientHandle client = HexLM_CreateClient(&config);

// Step 1: 获取配置
// 自动从服务端获取 encryption_mode、consult_key、version_key、sign_key
// 后续所有请求自动使用配置中的加密参数
HexLM_GetConfig(client);

// Step 2: 登录
HexLM_LoginRequest login;
login.username = "your-username";
login.password = "your-password";
HexLM_Balance balance;
HexLM_LoginAccount(client, &login, &balance);

// Step 3: 授权验证
HexLM_AuthorizeRequest authReq;
authReq.action = "run";
HexLM_AccessDecision decision;
HexLM_Authorize(client, &authReq, &decision);

// Step 4: 登出
HexLM_Logout(client);
HexLM_DestroyClient(client);
```

如果宿主需要手动覆盖加密参数，可以在 `HexLM_Config` 中预先填入，`GetConfig` 不会覆盖已设置的值。

## 当前支持的加密模式

| 模式 | 加密算法 | 密钥来源 |
|---|---|---|
| `plain` / `stone` | 无加密 | — |
| `lightweight` | Blake3 derive-key + XOR | GetConfig 自动获取 version_key |
| `static` | X25519 + AES-128-GCM | GetConfig 自动获取 consult_key |
| `dynamic` | X25519 + AES-128-GCM (request/session 生命周期) | GetConfig 自动获取 consult_key |

## 当前限制

- 暂不支持 `advanced` 加密模式。
- 暂不实现离线票据、风险评分、策略缓存和幂等扣点。
- 不支持转赠卡密（后端暂未提供对应端点）。

## 目录结构

```text
sdk/cpp/
  CMakeLists.txt
  include/hexmlm/hexmlm_sdk.h
  src/
  tests/
  examples/console_client/
```

## 构建

```powershell
cmake -S sdk/cpp -B sdk/cpp/build -A x64
cmake --build sdk/cpp/build --config Debug
ctest --test-dir sdk/cpp/build -C Debug --output-on-failure
```

构建产物位于：

```text
sdk/cpp/build/Debug/hexmlm_sdk.dll
sdk/cpp/build/Debug/hexmlm_sdk.lib
sdk/cpp/build/Debug/hexmlm_console_client.exe
```

## 控制台示例

控制台示例通过环境变量读取配置：

```powershell
$env:HEXLM_BASE_URL = "http://localhost:8000"
$env:HEXLM_APP_ID = "your-app-id"
$env:HEXLM_DEVICE_ID = "demo-device-001"
$env:HEXLM_USERNAME = "your-username"
$env:HEXLM_PASSWORD = "your-password"
.\sdk\cpp\build\Debug\hexmlm_console_client.exe
```

示例会执行：

1. 调用 `HexLM_GetConfig` 获取服务端配置。
2. 账号登录。
3. 调用 `HexLM_Authorize`（action=run）。
4. 登出并销毁 client。

如果要做真实后端 smoke，可设置 `HEXLM_SMOKE_MODE=1` 和 `HEXLM_SMOKE_RUN=1`。

CTest 里包含三条真实后端 smoke（默认跳过，需设置 `HEXLM_SMOKE_RUN=1`）：

- `hexmlm_console_smoke`：使用外部环境配置。
- `hexmlm_console_dynamic_request_smoke`：`HEXLM_ENCRYPTION_MODE=dynamic` + `HEXLM_KEY_LIFECYCLE=request`。
- `hexmlm_console_dynamic_session_smoke`：`HEXLM_ENCRYPTION_MODE=dynamic` + `HEXLM_KEY_LIFECYCLE=session`。

## 心跳

SDK 同时提供手动心跳和后台心跳两种用法：

- `HexLM_Heartbeat(client, &balance)` — 由宿主程序自行定时调用。
- `HexLM_SetHeartbeatCallback(client, callback, user_data)` — 注册心跳结果回调。
- `HexLM_StartHeartbeat(client, interval_seconds)` — 启动后台心跳线程。
- `HexLM_StopHeartbeat(client)` — 停止后台线程。

后台 worker 对连续失败使用有界退避：第 1 次失败后按原间隔重试，第 2 次后使用 `interval * 2`，第 3 次及以后最多使用 `interval * 4`。

## 授权验证

授权验证使用统一入口 `HexLM_Authorize`，通过 `action` 参数区分：

```c
// 运行授权
HexLM_AuthorizeRequest req;
req.action = "run";
HexLM_AccessDecision decision;
HexLM_Authorize(client, &req, &decision);

// 功能授权
req.action = "feature";
req.feature_code = "export";
req.quantity = 1;
HexLM_Authorize(client, &req, &decision);
```

## 密码重置

提供两种接口：

```c
// 简易接口：SDK 自动走 request → send-code → verify → reset 流程
HexLM_ResetPassword(client, username);

// 分段接口：灵活控制每步
HexLM_ResetRequest(client, &input);
HexLM_VerifyReset(client, &verifyInput);  // 返回 reset_token
HexLM_SetPassword(client, &setInput);     // 传入 reset_token + 新密码
```

## 云端存储

```c
// 保存
HexLM_CloudSave(client, "my-key", "my-value");

// 读取
char value[1024];
HexLM_CloudRead(client, "my-key", value, sizeof(value));

// 列表
HexLM_CloudEntry entries[64];
int count = 0;
HexLM_CloudList(client, entries, &count, 64);
```

## C ABI 设计

公共头文件是 `include/hexmlm/hexmlm_sdk.h`。宿主程序只持有 `HexLM_ClientHandle`，不直接依赖 C++ 类。

DLL 不跨边界分配返回字符串。所有文本结果写入调用方提供的缓冲区。

## 错误处理

SDK 调用以 `HexLM_Result` 作为主返回值。需要更细诊断时调用 `HexLM_GetLastErrorInfo`：

```c
HexLM_ErrorInfo info{};
if (HexLM_GetLastErrorInfo(client, &info) == HEXLM_OK) {
    // info.result: SDK 结果码
    // info.category: argument / state / network / http / api / json / crypto / internal
    // info.http_status: HTTP 状态码
    // info.api_code: 后端业务 code
    // info.message: 可读错误消息
}
```

## X-Sign

当加密模式不是 `plain`/`stone` 且 `sign_key` 非空时，SDK 自动写入 `X-Sign`：

```text
Blake3(path + body + X-Timestamp + X-Nonce + SignKey)
```

单元测试包含来自 Go 后端 `github.com/zeebo/blake3` 的固定向量，用于确认 C++ 侧输出一致。

## GetConfig 详细说明

`HexLM_GetConfig` 请求 `GET /public/client/config`，解析响应中的以下字段：

| 响应字段 | SDK 内部配置 |
|---|---|
| `data.encryption_mode` | 设置 `encryption_mode_` |
| `data.consult_key` | 设置 `consult_key_`（用于 static/dynamic 模式） |
| `data.sign_key` | 设置 `sign_key_`（用于签名） |
| `data.version_key` | 设置 `version_key_`（用于 lightweight 模式） |

如果宿主在 `HexLM_Config` 中预先设置了这些字段，`GetConfig` 不会覆盖它们。
