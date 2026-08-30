# Client SDK Protocol

本文定义 HexLM 客户端 SDK 与后端之间的协议蓝图。它面向后续 SDK 实现和后端策略补齐，不表示当前所有能力已经完成。当前后端已经具备客户端登录、会话、心跳、扣点、充值、设备绑定、响应加密等基础能力；SDK 的目标是把这些能力封装为不可绕过、可观测、可升级的授权执行层。

## 目标边界

SDK 不是简单的 HTTP 调用封装。它应当承担以下职责：

- 统一处理 `/client/*` 请求头、签名、加密、响应验签和错误码。
- 管理登录态、`session_token`、心跳周期、在线状态和本地短期缓存。
- 根据后端下发策略执行计时、计点、设备绑定、离线宽限和风控上报。
- 给业务代码提供“先授权后执行”的调用入口，避免业务代码绕过扣点或会话检查。

后端承担以下职责：

- 保存应用、用户、会话、余额、商品、卡密和风控策略的权威状态。
- 校验 SDK 请求签名、时间窗口、nonce、设备信息和 session token。
- 计算并返回当前授权状态、心跳间隔、计费结算结果、离线票据和风险处置。
- 记录授权、心跳、扣费、离线回传、设备切换和风险事件的审计日志。

## 当前基础能力

当前项目已经有这些可复用基础：

- 应用级客户端认证：`ClientAuth` 校验应用上下文、请求协议和响应加密路径。
- 会话级认证：`SessionAuth` 校验 `session_token`、会话状态、用户状态和超时。
- 登录接口：`/client/login` 创建客户端会话并返回用户余额、心跳间隔等数据。
- 心跳接口：`/client/heartbeat` 仅维持在线会话并返回心跳状态；计时扣费由独立 usage settlement 边界处理。
- 授权决策接口：`/client/access/decision` 在已登录会话下返回当前 `run` 或 `feature` 动作是否允许，首期只读，不扣减余额。
- 扣点接口：`/client/deduct` 扣减 `balance_points`。
- 充值接口：`/client/recharge` 通过卡密增加 `balance_time` 和 `balance_points`。
- 用户余额模型：`license_users.balance_time` 与 `license_users.balance_points`。
- 应用计费模式：`apps.billing_mode` 决定有效性主要看时长还是点数。

## SDK 生命周期

### 1. 初始化

SDK 初始化时读取固定配置：

| 字段 | 来源 | 用途 |
|---|---|---|
| `app_id` | 软件内置或安装配置 | 标识 HexLM 应用 |
| `client_version` | 软件版本 | 后端版本策略、风险分析 |
| `device_id` | SDK 生成或宿主提供 | 设备绑定和风险判断 |
| `api_base_url` | 软件配置 | 后端地址 |
| `protocol_version` | SDK 固定 | 协议兼容控制 |

初始化阶段不应直接信任本地缓存。SDK 可以读取上次 session 和离线票据，但必须在首次联网时向后端同步状态。

### 2. 配置拉取

SDK 启动后优先拉取公开客户端配置。该配置用于决定登录方式、加密模式、心跳范围、是否允许试用、是否允许离线宽限、可用功能扣点策略版本等。

建议配置响应至少包含：

| 字段 | 说明 |
|---|---|
| `app_id` | 应用 ID |
| `config_version` | 配置版本号，用于缓存和策略变更识别 |
| `billing_mode` | `time` 或 `points` |
| `login_mode` | 账号、卡密或混合 |
| `heartbeat_interval` | 默认心跳间隔 |
| `adaptive_heartbeat` | 是否允许后端动态调整心跳 |
| `min_heartbeat` / `max_heartbeat` | 心跳间隔边界 |
| `offline_policy_version` | 离线策略版本 |
| `risk_policy_version` | 风控策略版本 |
| `feature_policy_version` | 功能扣点策略版本 |

### 3. 登录

SDK 登录入口应隐藏具体登录方式差异：

- 账号密码登录：用户输入账号密码，SDK 发送 `/client/login`。
- 卡密登录：用户输入卡密，SDK 走卡密登录路径。
- 试用登录：SDK 先确认试用策略，再创建试用会话。

登录成功后 SDK 保存以下状态：

| 状态 | 持久化 | 说明 |
|---|---|---|
| `session_token` | 短期安全存储 | 会话 API 必需 |
| `session_id` | 可持久化 | 日志和排查使用 |
| `user_id` / `username` | 可持久化 | 本地展示和日志 |
| `balance_time` / `balance_points` | 可缓存 | 只作展示，后端为准 |
| `heartbeat_interval` | 可缓存 | 心跳调度 |
| `server_time` | 可缓存 | 时间漂移校准 |
| `offline_ticket` | 安全存储 | 离线宽限使用 |

SDK 不应把账号密码长期保存。需要自动登录时，应依赖短期 session、刷新型授权票据或平台安全凭据，而不是明文密码。

### 4. 心跳

SDK 应在登录成功后启动心跳调度。心跳是 liveness-only 接口：只证明 session 仍然在线、刷新服务端在线状态，并接收下一次心跳间隔和低频校验建议。

- 心跳请求必须携带 `session_token`；其他设备、版本、风险等上下文应通过登录、授权决策或后续风险接口承载，避免把业务状态塞入 heartbeat。
- SDK 应避免多个实例重复心跳。多开允许时，每个实例必须有稳定 `instance_id`，并由后续策略接口表达。
- SDK 应处理应用休眠、系统睡眠、网络断开和恢复后的补偿逻辑。
- 后端返回服务端时间、会话状态、下一次心跳建议和低频校验建议；不返回余额，也不在 heartbeat handler 中扣费。
- SDK 不应固定 30 秒轮询 `/client/verify`；应按 `verify_interval` 或更低频率执行兜底校验。
- SDK 不应固定轮询 `/client/access/decision`；当 `access_decision_mode=event_driven` 时，仅在启动校验、功能入口、付费动作或本地策略需要时调用。

当前心跳响应字段：

| 字段 | 说明 |
|---|---|
| `server_time` | 服务端时间 |
| `session_status` | 当前会话状态 |
| `next_heartbeat` | 服务端建议的下一次心跳间隔 |
| `verify_interval` | 服务端建议的低频授权校验间隔 |
| `access_decision_mode` | 授权决策调用模式，`event_driven` 表示事件触发而非固定轮询 |

### 5. 功能授权与扣点

SDK 应提供统一的功能授权入口，而不是让业务代码直接调用 `/client/deduct`。当前后端已提供最小在线授权决策接口 `/client/access/decision`，SDK 应先请求该接口取得 `allowed`、`reason`、余额和会话状态；只有在决策允许且功能策略要求扣点时，才继续调用 `/client/deduct`。

建议 SDK API：

```text
authorizeFeature(feature_code, quantity, context) -> AuthorizedExecution
```

执行流程：

1. SDK 请求 `/client/access/decision`，传入 `action=feature`、`feature_code` 和 `quantity`。
2. 后端根据应用状态、用户状态、会话状态、计费模式和余额返回只读授权结论。
3. SDK 根据本地或后端功能策略判断该功能是否需要扣点。
4. 需要扣点时，SDK 请求 `/client/deduct` 扣减对应点数。
5. 后端返回扣点成功、余额和幂等结果。
6. SDK 才允许业务功能继续执行。
7. 如果业务功能失败，是否补偿由功能策略决定，不能由客户端自由决定。

后端应提供功能策略表，让 SDK 不硬编码扣点规则。

### 6. 离线宽限

离线能力不应默认开启。只有后端策略允许、SDK 持有有效离线票据、设备状态未触发高风险时，SDK 才能进入离线宽限。

离线期间 SDK 必须本地记录使用日志，并在恢复联网后回传。后端根据票据、设备、时间窗口和使用记录决定是否继续信任该设备。

### 7. 登出与会话结束

SDK 应在用户主动退出、软件正常关闭、账号切换、设备解绑、密码重置后主动结束会话。异常退出无法保证上报，因此后端仍以心跳超时作为最终离线判断。

建议 SDK 在下次启动时上报上次退出状态：

| 字段 | 说明 |
|---|---|
| `last_shutdown_type` | `normal`、`crash`、`killed`、`unknown` |
| `last_seen_at` | 本地记录的最后活跃时间 |
| `pending_events_count` | 未回传事件数量 |

## 协议版本

SDK 每个请求应携带协议版本，例如：

| Header | 说明 |
|---|---|
| `X-Client-Protocol` | SDK 协议版本，如 `2026-06-24` |
| `X-Client-Version` | 客户端软件版本 |
| `X-SDK-Version` | SDK 版本 |
| `X-Device-ID` | 设备 ID |
| `X-Instance-ID` | 运行实例 ID |
| `X-Timestamp` | Unix 秒或毫秒 |
| `X-Nonce` | 单次请求随机值 |
| `X-Sign` | 当前客户端请求签名头 |
| `X-Pre-Sign` | 可选预签名，用于部分加密模式快速拒绝非法请求 |
| `X-Key-Lifecycle` | `dynamic` 模式可选，`request` 或 `session`；缺省按 `request` 处理 |
| `X-Response-Pub-Key` | static/dynamic 的 GET/DELETE 等无请求体接口使用；值为客户端本次响应用 X25519 临时公钥 |

后端应允许一段时间内多个协议版本并存，并在响应里返回 `min_supported_protocol` 和 `latest_protocol`，方便 SDK 提示升级。

当前 Go SDK 使用 `X-Client-Protocol: 2`。协议 v2 对签名字段和 AEAD 关联数据使用长度定界编码，并为 lightweight 模式提供认证加密；服务端在完成版本识别、长度检查和认证验证前不会处理业务 payload。篡改、截断、未知版本和字段边界碰撞均应失败关闭。

未携带 `X-Client-Protocol` 的存量客户端按 v1 处理。v1 兼容仅适用于既有协议路径，服务端不得把 v1 的无认证 lightweight 变换当作 v2 安全保证；关闭 v1 前应先通过版本协商和迁移指标确认客户端已升级。

## Dynamic 加密模式

`dynamic` 模式使用公开客户端配置中的 `consult_key`。该字段来自 `/public/client/config`，对 `static` 和 `dynamic` 都表示应用 X25519 公钥。

当前 dynamic 请求使用客户端临时私钥与服务端长期 X25519 私钥协商，因此请求方向不提供应用协议层的前向保密；响应方向每次生成服务端临时密钥对。不得将当前模式描述为双向 PFS。

请求级生命周期是默认值：

1. SDK 为每个请求生成临时 X25519 密钥对。
2. SDK 用临时私钥和 `consult_key` 做 X25519，派生 `HEXLM-DYNAMIC-AES-128-GCM` AES-128-GCM 密钥。
3. 请求体格式为 `base64(client_ephemeral_public_key + nonce12 + ciphertext + tag16)`。
4. SDK 发送 `X-Key-Lifecycle: request`。
5. 后端响应体格式为 `base64(server_ephemeral_public_key + nonce12 + ciphertext + tag16)`。
6. 响应解密必须使用响应头 `X-Timestamp` 作为 AAD 时间戳；如果旧服务端没有返回该头，SDK 才回退到请求时间戳。

会话级生命周期必须由 SDK 宿主显式开启：

1. SDK 仍为每个请求发送完整 dynamic 请求体，以便后端获得本次请求的客户端临时公钥。
2. SDK 发送 `X-Key-Lifecycle: session`，请求后端使用本次请求协商出的 shared secret 返回短格式响应。
3. 会话级响应体格式为 `base64(nonce12 + ciphertext + tag16)`。
4. 当前 C++ SDK 不跨请求保留 dynamic 密钥状态；如后续扩展为跨请求复用，SDK 必须在 logout、本地 clear session 或 destroy client 时清理会话级动态密钥状态。

默认使用请求级生命周期。只有对吞吐或低延迟有明确需求，并且宿主能接受会话级密钥复用的安全取舍时，才应启用 `session`。

## 错误处理原则

SDK 不应把所有失败都简化为“网络错误”。建议分层处理：

| 类别 | 示例 | SDK 行为 |
|---|---|---|
| 认证失败 | 签名错误、session 无效 | 清理会话并要求重新登录 |
| 余额不足 | 时长或点数为 0 | 阻止功能，提示充值 |
| 设备问题 | 设备不匹配、黑名单 | 阻止登录或引导换绑 |
| 网络问题 | 超时、DNS、TLS 失败 | 尝试离线宽限或重试 |
| 策略拒绝 | 风险过高、版本过低 | 展示后端处置文案 |
| 服务异常 | 5xx、维护中 | 短期重试并保留本地事件 |

## 与现有后端的衔接

短期 SDK 可先只封装现有在线能力：

1. 应用认证和响应解密。
2. 账号/卡密登录。
3. `session_token` 保存和会话接口调用。
4. 心跳调度和独立余额/授权刷新。
5. 点数扣减 API 封装。
6. 设备切换和充值接口封装。

后续再补齐离线票据、功能策略表、风险事件表、SDK 策略配置接口和离线回传接口。


## 客户端秘密预置

`SignKey` / `VersionKey` 不属于公共配置自动下发内容。SDK 宿主必须在创建客户端时预置：`SignKey` 用于 `plain`/`stone` 模式的 `X-Sign`（协议 v2 请求签名），`VersionKey` 用于 `lightweight` 模式和配置签名校验。`/public/client/config` 只提供公开配置和 `static` / `dynamic` 所需的 `consult_key`。

`X-Sign` 的签名算法随协议版本区分：v1 对 `path + body + X-Timestamp + X-Nonce + SignKey` 做 Blake3 拼接摘要；协议 v2 对 `['hexlm-client-protocol-v2','request-sign',path,body,timestamp,nonce]` 五个字段做长度定界编码后计算 HMAC-SHA256（见上文"协议版本"节）。SDK 应按服务端 `X-Client-Protocol` 协商结果选择对应算法。

`config_signature` v1 的固定载荷为 UTF-8 字节串 `encryption_mode|consult_key|billing_mode`。SDK 只有在响应携带该签名且宿主已预置 `VersionKey` 时才可把这三个字段视为已校验；签名缺失或没有 VersionKey 时仍可为兼容读取配置，但不得声称配置已验证。由于 VersionKey 随客户端分发，v1 不能抵抗提取客户端密钥后的全配置伪造。


## 无请求体接口的响应密钥

`static` / `dynamic` 模式下，GET/DELETE 等无请求体接口仍需要响应加密密钥。SDK 必须为这类请求生成本次响应用 X25519 临时密钥对，把公钥放入 `X-Response-Pub-Key`。当该头存在时，`X-Sign` 的 body 部分使用 `X-Response-Pub-Key` 的原始字符串替代空请求体，以防止响应公钥被中间人替换。服务端验证签名后才把该公钥写入响应加密上下文。
