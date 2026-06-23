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
- 登出：`POST /client/logout`。
- 获取最后错误文本。

## 当前限制

- 只支持后端应用的 `plain` / `stone` 明文协议模式。
- 暂不支持 `lightweight`、`static`、`dynamic`、`advanced` 加密模式。
- 暂不计算 `X-Sign` / `X-Pre-Sign`。
- 暂不提供后台心跳线程；宿主程序需要自行定时调用 `HexLM_Heartbeat`。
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
.\sdk\cpp\build\Debug\hexmlm_console_client.exe
```

示例会执行：

1. 创建 SDK client。
2. 账号登录。
3. 调用 `HexLM_AuthorizeRun`。
4. 登出并销毁 client。

## C ABI 设计

公共头文件是 `include/hexmlm/hexmlm_sdk.h`。宿主程序只持有 `HexLM_ClientHandle`，不直接依赖 C++ 类。

DLL 不跨边界分配返回字符串。所有文本结果写入调用方提供的缓冲区，避免不同运行时之间释放内存的问题。

## 后续计划

建议下一步按顺序补齐：

1. 后台心跳 worker。
2. `X-Sign` Blake3 签名。
3. lightweight 模式响应解密。
4. 完整错误码映射。
5. 可选离线票据。
