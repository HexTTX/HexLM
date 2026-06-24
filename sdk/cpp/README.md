# HexLM C++ SDK

这是 HexLM 客户端 SDK 的 C++ DLL 首版骨架。它面向 Windows 客户端集成，导出稳定 C ABI，内部使用 C++ 实现。

## 当前能力

首版只覆盖在线模式最小链路：

- 创建和销毁 SDK client。
- 账号登录：`POST /client/login`。
- 运行授权：`POST /client/access/decision`，`action=run`。
- 功能授权：`POST /client/access/decision`，`action=feature`。
- 点数扣减：`POST /client/deduct`。
- 心跳：`POST /client/heartbeat`。
- 后台心跳 worker：宿主登录后可调用 `HexLM_StartHeartbeat`，SDK 按固定间隔自动调用心跳接口。
- 登出：`POST /client/logout`。
- 获取最后错误文本。
- 获取最后错误详情：`HexLM_GetLastErrorInfo`。

## 当前限制

- 支持后端应用的 `plain` / `stone` 明文协议模式。
- 支持 `lightweight` 模式请求体加密和响应体解密。
- 暂不支持 `static`、`dynamic`、`advanced` 加密模式。
- 已支持 `X-Sign` Blake3 请求签名；暂不计算 `X-Pre-Sign`。
- 后台心跳 worker 仅负责固定间隔在线心跳，不包含离线票据、断网宽限、指数退避或事件回调。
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

## 心跳

SDK 同时提供手动心跳和后台心跳两种用法：

- `HexLM_Heartbeat(client, &balance)`：由宿主程序自行定时调用，适合已有主循环或任务调度器的客户端。
- `HexLM_StartHeartbeat(client, interval_seconds)`：启动 SDK 内部后台线程，按固定秒数调用 `HexLM_Heartbeat`。
- `HexLM_StopHeartbeat(client)`：停止后台线程并等待正在执行的心跳返回。
- `HexLM_IsHeartbeatRunning(client)`：返回后台线程是否处于运行状态。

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
- `crypto`：lightweight 加密或解密失败。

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

## 后续计划

建议下一步按顺序补齐：

1. 完整错误码映射。
2. 后台心跳失败回调和退避策略。
3. static / dynamic 加密模式。
4. 可选离线票据。
