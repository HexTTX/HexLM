# XLM Go Runtime

HexLM 客户端 SDK 的 Go 实现。

## 16 个核心业务方法

| # | 方法 | 后端端点 | 需要 Session |
|---|---|---|---|
| 1 | 获取配置 | GetConfig | GET /public/client/config | 否 |
| 2 | 用户注册 | Register | POST /client/register | 否 |
| 3 | 密码修改 | ChangePassword | POST /client/change-password | 否 |
| 4 | 密码重置 | ResetPassword (简易) / ResetRequest + VerifyReset + SetPassword (分段) | POST /client/reset/* | 否 |
| 5 | 用户登录 | LoginAccount | POST /client/login | 否 |
| 6 | 授权验证 | Authorize | POST /client/access/decision | 是 |
| 7 | Ping 测试 | Ping | GET /ping | 否 |
| 8 | 心跳守护 | Heartbeat / StartHeartbeat | POST /client/heartbeat | 是 |
| 9 | 用户充值 | RechargeCard | POST /client/recharge | 是 |
| 10 | 解绑当前 | UnbindDevice | POST /client/unbind | 是 |
| 11 | 退出登录 | Logout | POST /client/logout | 是 |
| 12 | 扣减点数 | DeductPoints | POST /client/deduct | 是 |
| 13 | 云端读取 | CloudRead | GET /client/storage/:key | 是 |
| 14 | 云端保存 | CloudSave | POST /client/storage | 是 |
| 15 | 云端列表 | CloudList | GET /client/storage | 是 |

### 辅助方法

| 方法 | 说明 |
|---|---|
| NewClient / Close | SDK 生命周期 |
| SetHeartbeatCallback / StartHeartbeat / StopHeartbeat | 后台心跳线程管理 |
| IsHeartbeatRunning / IsLoggedIn | 状态查询 |

> 心跳接口只返回 `server_time`、`session_status` 和 `next_heartbeat`。余额刷新请使用登录、授权决策、充值或扣点相关接口。

| ClearSession | 清除本地会话 |
| CloudDel | 云端删除 |

## 设计理念：配置发现优先

```go
import "github.com/hexlm/xlm-runtime/xlm"

client := xlm.NewClient(xlm.XlmConfig{
    BaseUrl: "http://localhost:8000",
    AppId:   "your-app-id",
    DeviceId: "demo-device-001",
})
client.GetConfig()  // 自动获取加密参数
client.LoginAccount(xlm.LoginRequest{Username: "user", Password: "pass"})
client.Authorize(xlm.AuthorizeRequest{Action: "run"})
```

同一 `XlmClient` 实例上的并发 `GetConfig` 调用会复用正在进行的请求；请求结束后再次调用仍会向服务端刷新配置。

## 当前支持的加密模式

| 模式 | 加密算法 | 密钥来源 |
|---|---|---|
| plain / stone | 无加密 | - |
| lightweight | Blake3 derive-key + XOR | 宿主预置 VersionKey；GetConfig 不返回 version_key |
| static | X25519 + AES-128-GCM | GetConfig 获取 consult_key |
| dynamic | X25519 + AES-128-GCM | GetConfig 获取 consult_key |

## 目录结构

```
sdk/go/
  go.mod
  xlm/
    client.go       # 主实现
    crypto.go       # Lightweight / Static / Dynamic 加密
    models.go       # 数据模型
    sign.go         # Blake3 请求签名；SignKey 由宿主预置
    transport.go    # HTTP 传输
    json_helper.go  # JSON 路径提取
    keystore.go     # XOR 密钥保护
    xlm_test.go     # 12 个单元测试
  examples/
```

## 构建与测试

```bash
go test ./xlm/...
```

## 运行示例

```bash
export XLM_BASE_URL=http://localhost:8000
export XLM_APP_ID=your-app
export XLM_USERNAME=user
export XLM_PASSWORD=pass
# examples/console_client.go
```

## 授权验证

```go
result, decision := client.Authorize(xlm.AuthorizeRequest{Action: "run"})
result, decision = client.Authorize(xlm.AuthorizeRequest{
    Action: "feature", FeatureCode: "export", Quantity: 1,
})
```

## 错误处理

```go
result, balance := client.LoginAccount(req)
if result != xlm.ResultOk {
    fmt.Println(client.LastError())
}
```

## X-Sign

Blake3(path + body + X-Timestamp + X-Nonce + SignKey)


## SignKey / VersionKey 分发

`SignKey` 用于生成 `X-Sign`，`VersionKey` 用于 lightweight 加解密和配置签名校验。二者都属于客户端秘密，不从 `/public/client/config` 的公共响应中默认下发。宿主应通过安装包、环境变量或安全配置预置到 `XlmConfig`。`GetConfig` 只拉取 `encryption_mode`、`consult_key`、计费模式、心跳间隔等公开配置；如果兼容旧服务端返回了 `data.sign_key` / `data.version_key`，SDK 会读取，但新集成不应依赖该行为。
