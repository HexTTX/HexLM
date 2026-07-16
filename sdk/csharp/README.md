# XLM C# Runtime

这是 HexLM 客户端 SDK 的 C# 实现，适用于 .NET 10 应用集成，内部使用 C# 实现。

## 16 个核心业务方法

SDK 提供以下 16 个核心方法，按编号排列：

| # | 方法 | 实现 | 后端端点 | 需要 Session |
|---|---|---|---|---|
| 1 | 获取配置 | `GetConfig` | `GET /public/client/config` | 否 |
| 2 | 用户注册 | `Register` | `POST /client/register` | 否 |
| 3 | 密码修改 | `ChangePassword` | `POST /client/change-password` | 否 |
| 4 | 密码重置 | `ResetPassword` (简易) / `ResetRequest` + `VerifyReset` + `SetPassword` (分段) | `POST /client/reset/*` | 否 |
| 5 | 用户登录 | `LoginAccount` | `POST /client/login` | 否 |
| 6 | 授权验证 | `Authorize` | `POST /client/access/decision` | 是 |
| 7 | Ping 测试 | `Ping` | `GET /ping` | 否 |
| 8 | 心跳守护 | `Heartbeat` / `StartHeartbeat` | `POST /client/heartbeat` | 是 |
| 9 | 用户充值 | `RechargeCard` | `POST /client/recharge` | 是 |
| 10 | 解绑当前 | `UnbindDevice` | `POST /client/unbind` | 是 |
| 11 | 退出登录 | `Logout` | `POST /client/logout` | 是 |
| 12 | 扣减点数 | `DeductPoints` | `POST /client/deduct` | 是 |
| 13 | 云端读取 | `CloudRead` | `GET /client/storage/:key` | 是 |
| 14 | 云端保存 | `CloudSave` | `POST /client/storage` | 是 |
| 15 | 云端列表 | `CloudList` | `GET /client/storage` | 是 |
| 16 | 云端删除 | `CloudDel` | `DELETE /client/storage/:key` | 是 |

### 辅助方法

| 方法 | 说明 |
|---|---|
| `new XlmClient` / `Dispose` | SDK 生命周期 |
| `SetHeartbeatCallback` / `StartHeartbeat` / `StopHeartbeat` | 后台心跳线程管理 |
| `IsHeartbeatRunning` / `IsLoggedIn` | 状态查询 |
| `ClearSession` | 清除本地会话（不请求后端） |

## 设计理念：配置发现优先

SDK 的设计理念是**客户端先通过"获取配置"发现服务端能力，再执行后续业务调用**。

```csharp
var config = new XlmConfig
{
    BaseUrl = "http://localhost:8000",
    AppId = "your-app-id",
    DeviceId = "demo-device-001",
};

using var client = new XlmClient(config);

// Step 1: 获取配置
// 自动从服务端获取 encryption_mode、consult_key；SignKey / VersionKey 由宿主预置
// 后续所有请求自动使用配置中的加密参数
client.GetConfig();

// Step 2: 登录
var loginResult = client.LoginAccount(new LoginRequest
{
    Username = "your-username",
    Password = "your-password"
}, out var balance);

// Step 3: 授权验证
var authResult = client.Authorize(new AuthorizeRequest
{
    Action = "run"
}, out var decision);

// Step 4: 登出
client.Logout();
```

如果宿主需要手动覆盖加密参数，可以在 `XlmConfig` 中预先填入，`GetConfig` 不会覆盖已设置的值。

## 当前支持的加密模式

| 模式 | 加密算法 | 密钥来源 |
|---|---|---|
| `plain` / `stone` | 无加密 | — |
| `lightweight` | Blake3 derive-key + XOR | 宿主预置 VersionKey；GetConfig 不返回 version_key |
| `static` | X25519 + AES-128-GCM | GetConfig 自动获取 consult_key |
| `dynamic` | X25519 + AES-128-GCM (request/session 生命周期) | GetConfig 自动获取 consult_key |

## 当前限制

- 暂不支持 `advanced` 加密模式。
- 暂不实现离线票据、风险评分、策略缓存和幂等扣点。
- 不支持转赠卡密（后端暂未提供对应端点）。

## 目录结构

```text
sdk/csharp/
  XlmRuntime.slnx
  XlmRuntime/
    XlmRuntime.csproj
    IXlmClient.cs
    XlmClient.cs
    Models/
    Internal/
  XlmRuntime.Tests/
  XlmRuntime.Example/
```

## 构建

```powershell
dotnet build sdk/csharp
dotnet test sdk/csharp
```

## 控制台示例

控制台示例通过环境变量读取配置：

```powershell
$env:XLM_BASE_URL = "http://localhost:8000"
$env:XLM_APP_ID = "your-app-id"
$env:XLM_DEVICE_ID = "demo-device-001"
$env:XLM_USERNAME = "your-username"
$env:XLM_PASSWORD = "your-password"
dotnet run --project sdk/csharp/XlmRuntime.Example
```

示例会执行：

1. 调用 `GetConfig` 获取服务端配置。
2. 账号登录。
3. 调用 `Authorize`（action=run）。
4. 发送一次心跳并读取 `HeartbeatStatus`。
5. 登出并销毁 client。

## 心跳

SDK 同时提供手动心跳和后台心跳两种用法。心跳接口只返回 `server_time`、`session_status` 和 `next_heartbeat`，不返回余额也不扣费：

```csharp
// 手动心跳
client.Heartbeat(out var status);

// 注册回调
client.SetHeartbeatCallback((result, status, error) =>
{
    if (result == XlmResult.Ok && status != null)
    {
        // 使用 status.SessionStatus / status.NextHeartbeat 更新状态
    }
});

// 启动后台心跳线程
client.StartHeartbeat();
// ... 宿主业务逻辑 ...
client.StopHeartbeat();
```

后台 worker 对连续失败使用有界退避：第 1 次失败后按原间隔重试，第 2 次后使用 `interval * 2`，第 3 次及以后最多使用 `interval * 4`。

`Logout` 和 `Dispose` 会自动停止后台心跳。

## 授权验证

授权验证使用统一入口 `Authorize`，通过 `action` 参数区分：

```csharp
// 运行授权
var result = client.Authorize(new AuthorizeRequest
{
    Action = "run"
}, out var decision);

// 功能授权
result = client.Authorize(new AuthorizeRequest
{
    Action = "feature",
    FeatureCode = "export",
    Quantity = 1
}, out var decision);
```

## 密码重置

提供两种接口：

```csharp
// 简易接口：SDK 自动走 request 流程
client.ResetPassword(username);

// 分段接口：灵活控制每步
client.ResetRequest(input);              // POST /client/reset/request
client.VerifyReset(verifyInput);         // POST /client/reset/verify（返回 reset_token）
client.SetPassword(setInput);            // POST /client/reset/password（传入 reset_token + 新密码）
```

## 云端存储

```csharp
// 保存
client.CloudSave("my-key", "my-value");

// 读取
client.CloudRead("my-key", out var value);

// 列表
client.CloudList(out var entries, out var count);

// 删除
client.CloudDel("my-key");
```

## 错误处理

SDK 调用以 `XlmResult` 作为主返回值：

```csharp
var result = client.LoginAccount(new LoginRequest { Username = "u", Password = "p" }, out var balance);
if (result != XlmResult.Ok)
{
    Console.WriteLine($"Error: {client.LastError}");
    // 更详细的信息
    var info = client.LastErrorInfo;
    // info.Category: argument / state / network / http / api / json / crypto
    // info.HttpStatus: HTTP 状态码
    // info.ApiCode: 后端业务 code
    // info.Message: 可读错误消息
}
```

## X-Sign

当加密模式不是 `plain`/`stone` 且 `SignKey` 非空时，SDK 自动写入 `X-Sign`：

```
Blake3(path + body + X-Timestamp + X-Nonce + SignKey)
```

## GetConfig 详细说明

`GetConfig` 请求 `GET /public/client/config`，解析响应中的以下字段：

| 响应字段 | SDK 内部配置 |
|---|---|
| `data.encryption_mode` | 设置 `EncryptionMode` |
| `data.consult_key` | 设置 ConsultKey（用于 static/dynamic 模式） |
| `data.sign_key` | 兼容旧响应；当前公共配置默认不返回请求签名密钥 |
| `data.version_key` | 兼容旧响应；当前公共配置默认不返回版本密钥 |

## 配置签名 v1

`config_signature` v1 仅校验 `encryption_mode|consult_key|billing_mode`。SDK 只有在宿主预置 `VersionKey` 时验证该值；签名缺失或未预置 VersionKey 的配置不能视为已验证。VersionKey 随客户端分发，因此 v1 不提供抵抗密钥提取后的全配置不可伪造性。

`SignKey` 和 `VersionKey` 属于客户端秘密，应由宿主通过安装包、环境变量或安全配置预置。`GetConfig` 只负责拉取公开配置和协商公钥；如果兼容旧服务端返回了 `data.sign_key` / `data.version_key`，SDK 会读取，但新集成不应依赖公共配置下发这些秘密。
