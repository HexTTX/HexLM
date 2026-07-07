# Client SDK Implementation Roadmap

本文定义 HexLM 客户端 SDK 与后端策略闭环的实施路线。它不是单次迭代计划，而是把在线授权、协议安全、离线容错、计费闭环和风险策略拆成可验证阶段。

## 总体路线

建议分四个阶段推进：

1. **在线 SDK 最小闭环**：封装现有 `/client/*` 能力，形成稳定 SDK API。
2. **协议安全加固**：统一签名、响应验签、nonce、防重放和本地安全存储。
3. **策略化计费与离线宽限**：功能扣点策略、离线票据、离线回传。
4. **风险策略闭环**：风险事件、后端决策、管理端查询和策略调节。

每个阶段都应有 SDK、后端、测试和文档产物，不能只写客户端库。

## Phase 1: 在线 SDK 最小闭环

### 目标

把当前已有在线授权能力包装成 SDK，先保证商业软件能稳定登录、心跳、扣点、充值和处理会话失效。

### SDK 模块

| 模块 | 职责 |
|---|---|
| `ConfigClient` | 拉取客户端配置 |
| `AuthClient` | 账号、卡密、试用登录 |
| `SessionManager` | 保存 session、刷新状态、登出 |
| `HeartbeatWorker` | 定时心跳、会话保活、服务端 `next_heartbeat` 调度 |
| `BillingClient` | 封装扣点、充值、转赠 |
| `DeviceManager` | 设备 ID、换绑状态 |
| `ErrorMapper` | 后端错误码到 SDK 错误 |

### 后端工作

- 梳理现有 `/client/*` 响应字段，补齐 SDK 必需字段。
- 确认 `session_token` 生命周期和会话超时行为。
- 确认心跳返回 `server_time`、`session_status`、`next_heartbeat`，且不返回余额字段。
- 给扣点请求增加可选 `operation_id`、`idempotency_key`、`feature_code` 兼容字段。

### 验证

- 账号登录成功并持续心跳。
- 卡密登录成功并绑定设备。
- 计时模式通过 usage settlement 服务结算余额，heartbeat 不直接扣费。
- 计点模式功能扣点成功和余额不足失败。
- session 超时后 SDK 要求重新登录。
- 设备不匹配时 SDK 引导换绑。

## Phase 2: 协议安全加固

### 目标

让 SDK 请求不能被简单复制、篡改或降级，响应不能被客户端盲信。

### SDK 模块

| 模块 | 职责 |
|---|---|
| `RequestSigner` | canonical string 和请求签名 |
| `ResponseVerifier` | 响应验签 |
| `DynamicTransport` | `dynamic` 请求/响应加解密，默认 request 生命周期，可选 session 响应短格式 |
| `NonceStore` | 本地 nonce 和请求追踪 |
| `SecureStorage` | session、票据、设备密钥保存 |
| `DeviceKeyManager` | 设备密钥生成、注册、轮换 |
| `ClockSync` | 服务端时间校准 |

### 后端工作

- 定义统一签名 canonical string。
- 固化 `/public/client/config` 中 `consult_key` 对 `dynamic` 的 X25519 公钥含义。
- 增加响应签名字段或响应头。
- 落地 nonce/timestamp 重放校验。
- 增加设备公钥注册和轮换接口。
- 对签名失败、nonce 重放、协议降级写安全日志。

### 验证

- 修改请求体后后端拒绝。
- C++ SDK `dynamic` request 生命周期请求可被后端解密，响应可被 SDK 解密。
- 显式启用 `dynamic` session 生命周期时，请求发送 `X-Key-Lifecycle: session`，后端返回 session 响应短格式。
- 重放同一 nonce 后后端拒绝。
- 修改响应体后 SDK 拒绝。
- 本地时间偏移过大时 SDK 能同步或拒绝。
- session token 泄漏到日志的扫描测试不出现明文。

## Phase 3: 策略化计费与离线宽限

### 目标

把“客户端主动传点数扣费”升级为“后端策略驱动的功能授权”，并提供短期离线容错。

### SDK 模块

| 模块 | 职责 |
|---|---|
| `FeaturePolicyCache` | 缓存功能扣点策略 |
| `FeatureAuthorizer` | 执行前授权和扣费 |
| `IdempotencyManager` | 幂等键生成与重试 |
| `OfflineTicketStore` | 离线票据保存与验签 |
| `OfflineUsageLedger` | 离线使用事件记录 |
| `OfflineSyncWorker` | 恢复联网后同步 |

### 后端工作

- 新增功能扣点策略配置。
- 新增功能授权接口或扩展扣点接口。
- 新增扣费幂等记录。
- 新增离线策略配置。
- 登录/心跳响应签发离线票据。
- 新增离线同步接口。
- 将离线同步转换为余额扣减和审计日志。

### 验证

- 同一幂等键重复请求不会重复扣费。
- SDK 未拿到授权时业务功能不执行。
- 离线票据过期后 SDK 禁止功能。
- 离线期间产生使用事件，联网后可同步。
- 后端拒绝冲突离线记录后 SDK 清理票据。

## Phase 4: 风险策略闭环

### 目标

把设备变化、异常心跳、多开、离线滥用、调试环境等风险纳入统一决策。

### SDK 模块

| 模块 | 职责 |
|---|---|
| `RiskCollector` | 收集运行时风险摘要 |
| `RiskReporter` | 批量上报风险事件 |
| `PolicyActionExecutor` | 执行后端风险动作 |
| `IntegrityChecker` | 基础完整性检查 |
| `RuntimeEnvironmentProbe` | 调试、注入、多开检测摘要 |

### 后端工作

- 新增风险事件表。
- 新增应用风险策略表。
- 登录、心跳、扣点、离线同步接入风险决策。
- 后台提供最小风险查询能力。
- 支持按风险等级禁用离线、缩短心跳、限制功能或拒绝登录。

### 验证

- 新设备登录触发风险事件。
- 超频心跳或时间回拨触发风险处置。
- 高风险设备不签发离线票据。
- 多开超过策略时后端拒绝或踢旧 session。
- 管理端可按用户、设备、风险类型查到事件。

## 后端建议新增能力清单

| 能力 | 阶段 | 说明 |
|---|---|---|
| SDK 协议版本返回 | Phase 1 | 便于兼容控制 |
| 扣点幂等键 | Phase 1-2 | 防重复扣费 |
| 响应验签 | Phase 2 | 防响应篡改 |
| nonce 重放存储 | Phase 2 | 防请求重放 |
| 设备密钥注册 | Phase 2 | 强化设备身份 |
| 功能扣点策略 | Phase 3 | 后端驱动功能授权 |
| 离线策略配置 | Phase 3 | 控制离线宽限 |
| 离线票据签发 | Phase 3 | 离线能力基础 |
| 离线同步接口 | Phase 3 | 回传离线使用 |
| 风险事件表 | Phase 4 | 风控闭环基础 |
| 风险策略表 | Phase 4 | 应用级可配置风控 |

## SDK 发布策略

SDK 应独立版本化：

| 版本类型 | 用途 |
|---|---|
| `sdk_version` | SDK 包版本 |
| `protocol_version` | 与后端协议契约对应 |
| `min_backend_version` | SDK 需要的最低后端版本 |
| `feature_policy_version` | 功能扣点策略版本 |
| `offline_policy_version` | 离线策略版本 |

后端应能拒绝过旧 SDK，也应能在一段兼容期内支持旧协议。

## 测试矩阵

| 场景 | 必测内容 |
|---|---|
| 正常在线登录 | 账号、卡密、试用 |
| 会话超时 | SDK 清理本地 session |
| 计时结算 | 正常结算、睡眠恢复、异常退出、重复结算防护 |
| 点数扣费 | 成功、余额不足、重复请求 |
| 网络中断 | 短重试、进入离线、恢复同步 |
| 签名异常 | 请求篡改、响应篡改、nonce 重放 |
| 设备变化 | 新设备、换绑、黑名单 |
| 多开多设备 | 允许与禁止两种策略 |
| 风险事件 | 调试、时间回拨、离线滥用 |
| 升级兼容 | 新旧 SDK 与后端协议版本 |

## 文档交付顺序

后续实施时，文档也要跟随更新：

1. `CLIENT_SDK_ENTITLEMENT_MODEL.md` 固化 Plan、Benefit、LicenseGrant、Entitlement 和 AccessDecision。
2. `CLIENT_SDK_PROTOCOL.md` 固化请求/响应契约。
3. `CLIENT_SDK_SECURITY_MODEL.md` 固化签名、验签和密钥生命周期。
4. `CLIENT_SDK_BILLING_POLICY.md` 固化功能扣点和幂等。
5. `CLIENT_SDK_OFFLINE_POLICY.md` 固化离线票据和同步。
6. `CLIENT_SDK_RISK_POLICY.md` 固化风险事件和处置。
7. `API.md` 更新用户可见接口说明。
8. OpenSpec 在真正改接口/新增表时开 change。

## 实施纪律

真正开始实现时应按 OpenSpec L2 流程开提案，因为会涉及新接口、新表、安全策略和 SDK 协议。每一阶段都需要写清：

- 数据模型变更。
- API 契约。
- SDK API。
- 向后兼容。
- 安全风险。
- 回滚策略。
- 验证矩阵。
