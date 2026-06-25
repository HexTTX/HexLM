# HexLM C++ SDK

这是 HexLM 客户端 SDK 的 C++ DLL 首版骨架。它面向 Windows 客户端集成，导出稳定 C ABI，内部使用 C++ 实现。

## 当前能力

首版只覆盖在线模式最小链路：

- 创建和销毁 SDK client。
- 账号登录：`POST /client/login`。
- 运行授权：`POST /client/access/decision`，`action=run`。
- 功能授权：`POST /client/access/decision`，`action=feature`。
- 点数扣减：`POST /client/deduct`。
- 卡密充值：`POST /client/recharge`。
- 心跳：`POST /client/heartbeat`。
- 后台心跳 worker：宿主登录后可调用 `HexLM_StartHeartbeat`，SDK 按固定间隔自动调用心跳接口。
- 登出：`POST /client/logout`。
- 会话状态查询和本地会话清理。
- 获取最后错误文本。
- 获取最后错误详情：`HexLM_GetLastErrorInfo`。

## 当前限制

- 支持后端应用的 `plain` / `stone` 明文协议模式。
- 支持 `lightweight` 模式请求体加密和响应体解密。
- 支持 `static` 模式 X25519 + AES-128-GCM 请求体加密和响应体解密。
- 支持 `dynamic` 模式 X25519 + AES-128-GCM 请求体加密和响应体解密，默认 request 生命周期，可显式启用 session 响应短格式。
- 暂不支持 `advanced` 加密模式。
- 已支持 `X-Sign` Blake3 请求签名；暂不计算 `X-Pre-Sign`。
- 后台心跳 worker 支持失败回调和有界退避，但不包含离线票据或断网宽限。
- 暂不实现离线票据、风险评分、策略缓存和幂等扣点。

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
$env:HEXLM_ENCRYPTION_MODE = "plain"
$env:HEXLM_SIGN_KEY = ""
$env:HEXLM_VERSION_KEY = ""
.\sdk\cpp\build\Debug\hexmlm_console_client.exe
```

示例会执行：

1. 创建 SDK client。
2. 账号登录。
3. 调用 `HexLM_AuthorizeRun`。
4. 登出并销毁 client。

如果要做真实后端 smoke，可额外设置：

```powershell
$env:HEXLM_SMOKE_MODE = "1"
.\sdk\cpp\build\Debug\hexmlm_console_client.exe
```

如果还要让 CTest 真正执行它，再补上 `HEXLM_SMOKE_RUN=1`。否则它会返回 `77` 并被 CTest 视为跳过。

这会让示例输出 `smoke ...` 标记，便于把它放进手动联调或外层脚本里；默认情况下它仍然只是普通示例，不会变成持续性集成依赖。

CTest 里包含三条真实后端 smoke：

- `hexmlm_console_smoke`：使用外部环境里的 `HEXLM_ENCRYPTION_MODE`。
- `hexmlm_console_dynamic_request_smoke`：强制 `HEXLM_ENCRYPTION_MODE=dynamic` 和 `HEXLM_KEY_LIFECYCLE=request`。
- `hexmlm_console_dynamic_session_smoke`：强制 `HEXLM_ENCRYPTION_MODE=dynamic` 和 `HEXLM_KEY_LIFECYCLE=session`。

三条 smoke 都需要外部提供 `HEXLM_BASE_URL`、`HEXLM_APP_ID`、`HEXLM_DEVICE_ID`、`HEXLM_USERNAME`、`HEXLM_PASSWORD`，以及对应模式所需的 `HEXLM_SIGN_KEY`、`HEXLM_VERSION_KEY` 或 `HEXLM_CONSULT_KEY`。未设置 `HEXLM_SMOKE_RUN=1` 时它们都会跳过。

## 心跳

SDK 同时提供手动心跳和后台心跳两种用法：

- `HexLM_Heartbeat(client, &balance)`：由宿主程序自行定时调用，适合已有主循环或任务调度器的客户端。
- `HexLM_SetHeartbeatCallback(client, callback, user_data)`：注册可选回调，接收手动心跳和后台心跳结果。
- `HexLM_StartHeartbeat(client, interval_seconds)`：启动 SDK 内部后台线程，按固定秒数调用 `HexLM_Heartbeat`。
- `HexLM_StopHeartbeat(client)`：停止后台线程并等待正在执行的心跳返回。
- `HexLM_IsHeartbeatRunning(client)`：返回后台线程是否处于运行状态。
- `HexLM_IsLoggedIn(client)`：返回 SDK 当前是否持有本地 session token。
- `HexLM_ClearSession(client)`：停止后台心跳并清除本地 session token，不请求后端 logout。

推荐流程：

```cpp
HexLM_Balance balance{};
HexLM_LoginAccount(client, &login, &balance);

int interval = balance.heartbeat_interval > 0 ? balance.heartbeat_interval : 30;
HexLM_StartHeartbeat(client, interval);

// 宿主业务逻辑...

HexLM_StopHeartbeat(client);
HexLM_Logout(client);
HexLM_DestroyClient(client);
```

`HexLM_Logout` 和 `HexLM_DestroyClient` 会自动停止后台心跳；显式调用 `HexLM_StopHeartbeat` 仍然推荐，因为宿主可以更清楚地控制线程停止时机。后台心跳不会在未登录状态下建立会话，调用前应先完成 `HexLM_LoginAccount`。

心跳回调是由后台线程直接调用的。回调里不要同步调用 `HexLM_DestroyClient`，也不要在同一个回调栈里阻塞等待 `HexLM_StopHeartbeat` 返回；如果宿主需要停表，应该先让回调退出，再在外层线程调用停止/销毁接口。

如果宿主检测到账户切换、会话失效、用户主动回到登录页，且不希望请求后端 logout，可以调用 `HexLM_ClearSession` 清掉本地 session。该操作会先停止后台心跳，避免清除 token 后后台线程继续发起会话请求。

心跳回调示例：

```cpp
void OnHeartbeat(HexLM_Result result, const HexLM_Balance* balance, const HexLM_ErrorInfo* error, void* user_data) {
    if (result == HEXLM_OK && balance != nullptr) {
        // 使用 balance->balance_time / balance->balance_points 更新宿主状态。
        return;
    }
    if (error != nullptr) {
        // 使用 error->category / error->message 记录或提示心跳失败。
    }
}

HexLM_SetHeartbeatCallback(client, OnHeartbeat, nullptr);
```

后台 worker 对连续失败使用有界退避：第 1 次失败后仍按原间隔重试，第 2 次失败后使用 `interval * 2`，第 3 次及以后最多使用 `interval * 4`。任意一次心跳成功后，失败计数清零并恢复原间隔。`HexLM_StopHeartbeat`、`HexLM_Logout` 和 `HexLM_DestroyClient` 仍会打断等待并停止线程。

## 充值

宿主登录成功后可以调用 `HexLM_RechargeCard` 使用充值卡为当前会话用户增加时长或点数：

```cpp
HexLM_Balance balance{};
HexLM_Result result = HexLM_RechargeCard(client, "CARD-CODE-001", &balance);
if (result == HEXLM_OK) {
    // 使用 balance.balance_time / balance.balance_points 刷新宿主显示。
}
```

该接口会请求 `/client/recharge`，并随请求发送当前设备 ID、设备信息和客户端版本。SDK 只信任后端返回的最终余额，不在本地推断卡密面值或到账结果。调用前必须已经通过 `HexLM_LoginAccount` 建立 session；空卡密会返回 `HEXLM_ERROR_INVALID_ARGUMENT`。

## C ABI 设计

公共头文件是 `include/hexmlm/hexmlm_sdk.h`。宿主程序只持有 `HexLM_ClientHandle`，不直接依赖 C++ 类。

DLL 不跨边界分配返回字符串。所有文本结果写入调用方提供的缓冲区，避免不同运行时之间释放内存的问题。

## 错误处理

SDK 调用仍以 `HexLM_Result` 作为主返回值。已有调用方可以继续使用 `HexLM_GetLastError` 获取最后错误文本。

需要更细诊断时，可以调用 `HexLM_GetLastErrorInfo`：

```cpp
HexLM_ErrorInfo info{};
if (HexLM_GetLastErrorInfo(client, &info) == HEXLM_OK) {
    // info.result: SDK 结果码
    // info.category: argument / state / network / http / api / json / crypto / internal
    // info.http_status: HTTP 状态码，仅 HTTP 状态错误时非 0
    // info.api_code: 后端业务 code，仅 API 错误时非 0
    // info.message: 可读错误消息
}
```

常见分类：

- `argument`：调用参数无效，例如缺少用户名、密码、功能码或 lightweight 版本密钥。
- `state`：SDK 状态不满足调用要求，例如未登录就访问会话接口，或重复启动后台心跳。
- `network`：WinHTTP、DNS、连接或超时等网络层错误。
- `http`：后端返回非 2xx HTTP 状态。
- `api`：后端 JSON `code` 非 `100`。
- `json`：响应 JSON 格式或必要字段不符合 SDK 预期。
- `crypto`：lightweight、static 或 dynamic 加密/解密失败。

## X-Sign

当 `HexLM_Config.encryption_mode` 不是 `plain`、`stone` 或 `stoneage`，且 `HexLM_Config.sign_key` 非空时，SDK 会自动写入 `X-Sign`。

签名内容与当前 Go 后端保持一致：

```text
Blake3(path + body + X-Timestamp + X-Nonce + SignKey)
```

单元测试里包含来自 Go 后端 `github.com/zeebo/blake3` 的固定向量，用来确认 C++ 侧输出一致。

## Lightweight 模式

`lightweight` 模式需要同时配置：

- `HexLM_Config.encryption_mode = "lightweight"`。
- `HexLM_Config.client_version`：发送为 `X-Version-ID`，后端用它查找版本密钥。
- `HexLM_Config.version_key`：当前版本的 base64 版本密钥，解码后至少 16 字节。
- `HexLM_Config.sign_key`：如果应用启用了签名，SDK 会用明文 JSON 请求体计算 `X-Sign`。

请求流程：

1. SDK 构造明文 JSON 请求体。
2. SDK 使用明文请求体计算 `X-Sign`。
3. SDK 使用后端兼容的 Blake3 derive-key + XOR 算法把请求体加密为 base64。
4. 后端解密后执行业务并返回 base64 加密响应。
5. SDK 解密响应后再执行现有 JSON 解析。

控制台示例启用 lightweight 时：

```powershell
$env:HEXLM_ENCRYPTION_MODE = "lightweight"
$env:HEXLM_SIGN_KEY = "your-app-sign-key"
$env:HEXLM_VERSION_KEY = "base64-version-key"
```

## Static 模式

`static` 模式需要配置：

- `HexLM_Config.encryption_mode = "static"`。
- `HexLM_Config.consult_key`：后端应用的 X25519 公钥，base64 编码后长度为 32 字节。
- `HexLM_Config.sign_key`：如果应用启用了签名，SDK 会用明文 JSON 请求体计算 `X-Sign`。

请求流程：

1. SDK 为每次请求生成临时 X25519 私钥和公钥。
2. SDK 使用临时私钥与 `consult_key` 做 X25519，派生共享密钥。
3. SDK 使用 `Blake3 DeriveKey("HEXLM-STATIC-AES-128-GCM", shared_secret)` 派生 AES-128-GCM 密钥。
4. SDK 使用 `app_id + X-Timestamp` 作为 AAD，加密明文 JSON 请求体。
5. 请求体格式为 `base64(client_ephemeral_public_key + aes_gcm_nonce + ciphertext + tag)`。
6. 后端响应会加密给本次请求的客户端临时公钥，SDK 用同一临时私钥解密。

控制台示例启用 static 时：

```powershell
$env:HEXLM_ENCRYPTION_MODE = "static"
$env:HEXLM_SIGN_KEY = "your-app-sign-key"
$env:HEXLM_CONSULT_KEY = "base64-x25519-public-key"
```

## Dynamic 模式

`dynamic` 模式需要配置：

- `HexLM_Config.encryption_mode = "dynamic"`。
- `HexLM_Config.consult_key`：来自 `/public/client/config` 的 `consult_key`，即后端应用 X25519 公钥，base64 编码后长度为 32 字节。
- `HexLM_Config.sign_key`：如果应用启用了签名，SDK 会用明文 JSON 请求体计算 `X-Sign`。

请求级生命周期是默认值：

1. SDK 每次请求生成临时 X25519 私钥和公钥。
2. SDK 使用临时私钥与 `consult_key` 派生 dynamic 共享密钥。
3. SDK 使用 `Blake3 DeriveKey("HEXLM-DYNAMIC-AES-128-GCM", shared_secret)` 派生 AES-128-GCM 密钥。
4. SDK 发送 `X-Key-Lifecycle: request`。
5. 请求体格式为 `base64(client_ephemeral_public_key + nonce + ciphertext + tag)`。
6. 后端响应体格式为 `base64(server_ephemeral_public_key + nonce + ciphertext + tag)`，SDK 用本次请求临时私钥解密。

session 生命周期需要显式启用：

```cpp
HexLM_Config config{};
config.encryption_mode = "dynamic";
config.consult_key = "base64-x25519-public-key";
HexLM_ClientHandle client = HexLM_CreateClient(&config);
HexLM_SetKeyLifecycle(client, "session");
```

控制台示例启用 dynamic request 生命周期时：

```powershell
$env:HEXLM_ENCRYPTION_MODE = "dynamic"
$env:HEXLM_SIGN_KEY = "your-app-sign-key"
$env:HEXLM_CONSULT_KEY = "base64-x25519-public-key"
$env:HEXLM_KEY_LIFECYCLE = "request"
```

如需测试 session 响应短格式，将 `HEXLM_KEY_LIFECYCLE` 设为 `"session"`。

启用后，SDK 会发送 `X-Key-Lifecycle: session`。当前实现仍为每个请求发送完整 dynamic 请求体，后端使用本次请求协商出的 shared secret 返回 `base64(nonce + ciphertext + tag)` 短格式响应；SDK 不跨请求保留 dynamic 密钥状态。request 生命周期安全边界更强，是默认推荐；session 响应短格式适合降低响应体开销。

## 后续计划

建议下一步按顺序补齐：

1. 可选离线票据。
2. 响应验签和更完整的协议降级保护。
