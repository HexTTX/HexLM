# XLM C++ Runtime

这是 HexLM 客户端 SDK 的 C++ DLL。它面向 Windows 客户端集成，导出稳定 C ABI，内部使用 C++ 实现。

## 16 个核心业务方法

SDK 提供以下 16 个核心方法，按编号排列：

| # | 方法 | C ABI | 后端端点 | 需要 Session |
|---|---|---|---|---|
| 1 | 获取配置 | `xlm_get_config` | `GET /public/client/config` | 否 |
| 2 | 用户注册 | `xlm_register` | `POST /client/register` | 否 |
| 3 | 密码修改 | `xlm_change_password` | `POST /client/change-password` | 否 |
| 4 | 密码重置 | `xlm_reset_password` (简易) / `xlm_reset_request` + `xlm_verify_reset` + `xlm_set_password` (分段) | `POST /client/reset/*` | 否 |
| 5 | 用户登录 | `xlm_login_account` | `POST /client/login` | 否 |
| 6 | 授权验证 | `xlm_authorize` | `POST /client/access/decision` | 是 |
| 7 | Ping 测试 | `xlm_ping` | `GET /ping` | 否 |
| 8 | 心跳守护 | `xlm_heartbeat` / `xlm_start_heartbeat` | `POST /client/heartbeat` | 是 |
| 9 | 用户充值 | `xlm_recharge_card` | `POST /client/recharge` | 是 |
| 10 | 解绑当前 | `xlm_unbind_device` | `POST /client/unbind` | 是 |
| 11 | 退出登录 | `xlm_logout` | `POST /client/logout` | 是 |
| 12 | 扣减点数 | `xlm_deduct_points` | `POST /client/deduct` | 是 |
| 13 | 云端读取 | `xlm_cloud_read` | `GET /client/storage/:key` | 是 |
| 14 | 云端保存 | `xlm_cloud_save` | `POST /client/storage` | 是 |
| 15 | 云端列表 | `xlm_cloud_list` | `GET /client/storage` | 是 |

### 辅助函数

| 函数 | 说明 |
|---|---|
| `xlm_create_client` / `xlm_destroy_client` | SDK 生命周期 |
| `xlm_get_last_error` / `xlm_get_last_errorInfo` | 错误信息查询 |
| `xlm_start_heartbeat` / `xlm_stop_heartbeat` | 后台心跳线程管理 |
| `xlm_is_heartbeat_running` / `xlm_is_logged_in` | 状态查询 |
| `xlm_clear_session` | 清除本地会话（不请求后端） |
| `xlm_set_key_lifecycle` | Dynamic 模式下切换 request/session 生命周期 |

## 设计理念：配置发现优先

SDK 的设计理念是**客户端先通过"获取配置"发现服务端能力，再执行后续业务调用**。

典型的初始化流程：

```c
XLM_Config config;
config.base_url = "http://localhost:8000";
config.app_id = "your-app-id";
config.device_id = "demo-device-001";

XLM_ClientHandle client = xlm_create_client(&config);

// Step 1: 获取配置
// 自动从服务端获取 encryption_mode、consult_key、version_key、sign_key
// 后续所有请求自动使用配置中的加密参数
xlm_get_config(client);

// Step 2: 登录
XLM_LoginRequest login;
login.username = "your-username";
login.password = "your-password";
XLM_Balance balance;
xlm_login_account(client, &login, &balance);

// Step 3: 授权验证
xlm_authorizeRequest authReq;
authReq.action = "run";
XLM_AccessDecision decision;
xlm_authorize(client, &authReq, &decision);

// Step 4: 登出
xlm_logout(client);
xlm_destroy_client(client);
```

如果宿主需要手动覆盖加密参数，可以在 `XLM_Config` 中预先填入，`GetConfig` 不会覆盖已设置的值。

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
  include/hexmlm/xlm_runtime.h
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
sdk/cpp/build/Debug/xlm_runtime.dll
sdk/cpp/build/Debug/xlm_runtime.lib
sdk/cpp/build/Debug/xlm_console_client.exe
```

## 控制台示例

控制台示例通过环境变量读取配置：

```powershell
$env:HEXLM_BASE_URL = "http://localhost:8000"
$env:HEXLM_APP_ID = "your-app-id"
$env:HEXLM_DEVICE_ID = "demo-device-001"
$env:HEXLM_USERNAME = "your-username"
$env:HEXLM_PASSWORD = "your-password"
.\sdk\cpp\build\Debug\xlm_console_client.exe
```

示例会执行：

1. 调用 `xlm_get_config` 获取服务端配置。
2. 账号登录。
3. 调用 `xlm_authorize`（action=run）。
4. 登出并销毁 client。

如果要做真实后端 smoke，可设置 `HEXLM_SMOKE_MODE=1` 和 `HEXLM_SMOKE_RUN=1`。

CTest 里包含三条真实后端 smoke（默认跳过，需设置 `HEXLM_SMOKE_RUN=1`）：

- `hexmlm_console_smoke`：使用外部环境配置。
- `hexmlm_console_dynamic_request_smoke`：`HEXLM_ENCRYPTION_MODE=dynamic` + `HEXLM_KEY_LIFECYCLE=request`。
- `hexmlm_console_dynamic_session_smoke`：`HEXLM_ENCRYPTION_MODE=dynamic` + `HEXLM_KEY_LIFECYCLE=session`。

## 心跳

SDK 同时提供手动心跳和后台心跳两种用法。心跳不返回余额，也不表示扣费；余额请通过登录、授权决策、充值或扣点接口获取：

- `xlm_heartbeat(client, &status)` — 由宿主程序自行调用，返回 `server_time`、`session_status` 和 `next_heartbeat`。
- `xlm_set_heartbeat_callback(client, callback, user_data)` — 注册心跳结果回调。
- `xlm_start_heartbeat(client)` — 启动后台心跳线程，SDK 使用服务端返回的 `next_heartbeat` 调度后续心跳。
- `xlm_stop_heartbeat(client)` — 停止后台线程。

后台 worker 对连续失败使用有界退避：第 1 次失败后按原间隔重试，第 2 次后使用 `interval * 2`，第 3 次及以后最多使用 `interval * 4`。

## 授权验证

授权验证使用统一入口 `xlm_authorize`，通过 `action` 参数区分：

```c
// 运行授权
xlm_authorizeRequest req;
req.action = "run";
XLM_AccessDecision decision;
xlm_authorize(client, &req, &decision);

// 功能授权
req.action = "feature";
req.feature_code = "export";
req.quantity = 1;
xlm_authorize(client, &req, &decision);
```

## 密码重置

提供两种接口：

```c
// 简易接口：SDK 自动走 request → send-code → verify → reset 流程
xlm_reset_password(client, username);

// 分段接口：灵活控制每步
xlm_reset_request(client, &input);
xlm_verify_reset(client, &verifyInput);  // 返回 reset_token
xlm_set_password(client, &setInput);     // 传入 reset_token + 新密码
```

## 云端存储

```c
// 保存
xlm_cloud_save(client, "my-key", "my-value");

// 读取
char value[1024];
xlm_cloud_read(client, "my-key", value, sizeof(value));

// 列表
XLM_CloudEntry entries[64];
int count = 0;
xlm_cloud_list(client, entries, &count, 64);
```

## C ABI 设计

公共头文件是 `include/hexmlm/xlm_runtime.h`。宿主程序只持有 `XLM_ClientHandle`，不直接依赖 C++ 类。

DLL 不跨边界分配返回字符串。所有文本结果写入调用方提供的缓冲区。

## 错误处理

SDK 调用以 `XLM_Result` 作为主返回值。需要更细诊断时调用 `xlm_get_last_errorInfo`：

```c
XLM_ErrorInfo info{};
if (xlm_get_last_errorInfo(client, &info) == XLM_OK) {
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

`xlm_get_config` 请求 `GET /public/client/config`，解析响应中的以下字段：

| 响应字段 | SDK 内部配置 |
|---|---|
| `data.encryption_mode` | 设置 `encryption_mode_` |
| `data.consult_key` | 设置 `consult_key_`（用于 static/dynamic 模式） |
| `data.sign_key` | 设置 `sign_key_`（用于签名） |
| `data.version_key` | 设置 `version_key_`（用于 lightweight 模式） |

如果宿主在 `XLM_Config` 中预先设置了这些字段，`GetConfig` 不会覆盖它们。
