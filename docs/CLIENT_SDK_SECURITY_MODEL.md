# Client SDK Security Model

本文定义 HexLM 客户端 SDK 的安全模型。它的核心目标不是“绝对防破解”，而是提高攻击成本、减少协议绕过、保证服务端可审计，并让授权失败能被清晰定位。

## 安全目标

SDK 与后端协作时应满足以下目标：

- 请求不可被简单复制后重复使用。
- 请求内容被篡改后能被后端识别。
- 响应内容被篡改后能被 SDK 识别。
- session token、离线票据和本地缓存不以明文长期暴露。
- 设备身份、运行实例和用户会话之间有稳定绑定。
- 发生风险时，后端能看到足够的上下文并给出统一处置。

## 信任边界

| 组件 | 信任程度 | 说明 |
|---|---|---|
| 后端数据库 | 最高 | 授权状态、余额、会话、策略的真相源 |
| 后端服务 | 高 | 负责签发、校验、扣费、风控和审计 |
| SDK 运行进程 | 中 | 能执行策略，但运行环境可能被调试或注入 |
| 本地磁盘缓存 | 低 | 只能保存可验证、可过期的数据 |
| 业务代码 | 中低 | 应通过 SDK 授权入口访问受控功能 |
| 用户设备环境 | 不可信 | 设备指纹、时间、网络、进程环境都可能被伪造 |

因此，SDK 本地判断只能作为体验优化，最终授权应以服务端确认或服务端签发的可验证票据为准。

## 请求签名

每个关键请求应携带签名。签名覆盖范围建议包括：

| 字段 | 说明 |
|---|---|
| HTTP method | 防止方法被替换 |
| path + canonical query | 防止路径或查询被篡改 |
| request body hash | 防止请求体被篡改 |
| `app_id` | 绑定应用 |
| `session_token` hash | 会话接口绑定 session |
| `device_id` | 绑定设备 |
| `instance_id` | 区分多开实例 |
| `timestamp` | 限制时间窗口 |
| `nonce` | 防重放 |
| `protocol_version` | 防降级 |

建议 canonical string：

```text
METHOD
PATH
CANONICAL_QUERY
BODY_SHA256
APP_ID
SESSION_TOKEN_SHA256
DEVICE_ID
INSTANCE_ID
TIMESTAMP
NONCE
PROTOCOL_VERSION
```

签名算法沿用当前后端 `ClientAuth` 契约：请求头使用 `X-Sign`；算法随协议版本区分——协议 v1 对 `path + body + X-Timestamp + X-Nonce + SignKey` 组合后计算 Blake3 十六进制摘要；协议 v2 改为对 `['hexlm-client-protocol-v2','request-sign',path,body,timestamp,nonce]` 五个字段长度定界编码后计算 HMAC-SHA256。部分加密模式还支持 `X-Pre-Sign` 快速拒绝。`SignKey` 是 `plain`/`stone` 模式的请求签名秘密，`VersionKey` 是 lightweight 模式的秘密，二者都不属于公共客户端配置默认下发字段，应由宿主通过安装包、环境变量或安全配置预置。

## Nonce 与时间窗口

后端应拒绝以下请求：

- `timestamp` 超出允许窗口，例如超过服务端时间前后 300 秒。
- 同一 `app_id + device_id + nonce` 在窗口内重复出现。
- 同一 `session_id + nonce` 在窗口内重复出现。
- 协议版本低于应用允许的最小版本。

`/public/client/config` 使用数据库保存 `app_id` 与 nonce 的 SHA-256 摘要，并以唯一约束在 5 分钟窗口内跨实例拒绝重放；不保存或记录原始 nonce，数据库错误时该公开配置请求失败关闭。其他 `/client/*` 认证中间件的 nonce 存储仍采用短 TTL 缓存：单机轻量部署可使用进程内缓存兜底，多实例生产环境必须配置共享缓存/Redis，否则这些 nonce 被路由到不同实例时无法跨实例拒绝重放。SQLite 持久化 nonce 会带来写放大，因此应只将其用于低频的公开配置入口，而不作为高频认证请求的主路径。

## 响应验签

响应加密只能保护传输内容，不能单独证明“响应来自可信后端”。SDK 应校验响应签名。

建议响应签名覆盖：

| 字段 | 说明 |
|---|---|
| HTTP status | 防止状态被替换 |
| response body hash | 防止内容被改 |
| request nonce | 绑定请求 |
| server_time | 防止旧响应复用 |
| response_sequence | 可选，服务端递增序号 |
| session_id | 会话接口绑定 |

SDK 发现响应验签失败时，应丢弃响应、记录本地安全事件，并在下一次可联网时上报。不能把验签失败降级为普通网络错误。

## 密钥生命周期

建议把密钥分成四层：

| 层级 | 用途 | 生命周期 |
|---|---|---|
| 应用公开标识 | `app_id`、协议版本 | 长期 |
| 应用签名基础材料 | 用于派生请求签名密钥 | 应用配置级 |
| 会话密钥 | 登录后派生，绑定 session | session 生命周期 |
| 离线票据密钥材料 | 验证离线票据与本地记录 | 票据有效期内 |

SDK 不应在日志中输出密钥、session token、完整签名、离线票据明文、卡密明文或密码。

## 本地安全存储

SDK 本地可以保存：

- `session_token`：短期存储，退出或失效时清除。
- `offline_ticket`：加密存储，必须带过期时间和服务端签名。
- `device_id`：持久保存，但应能检测重装、迁移和复制。
- `last_server_time`：用于粗略判断本地时间回拨。
- `pending_events`：离线期间的使用记录和风险事件。

不同平台的存储实现应独立适配：

| 平台 | 建议 |
|---|---|
| Windows | DPAPI 或用户级受保护存储 |
| macOS | Keychain |
| Linux | libsecret/系统密钥环，缺失时使用加密文件并降低信任等级 |
| Android | Keystore |
| iOS | Keychain + Secure Enclave 能力 |

如果平台没有安全存储，SDK 应降低离线宽限等级，并在风险事件中标记 `storage_security=weak`。

## 设备指纹

设备指纹不应只依赖单一硬件字段。建议采用多因子摘要：

| 因子 | 稳定性 | 风险 |
|---|---|---|
| 安装 ID | 高 | 可复制 |
| 系统用户 ID | 中 | 重装或换用户变化 |
| 主板/磁盘/CPU 摘要 | 中 | 隐私和虚拟机兼容问题 |
| MAC 地址 | 低 | 易变且隐私敏感 |
| OS 版本和架构 | 低 | 只能辅助 |
| SDK 生成密钥对 | 高 | 需要安全存储 |

推荐做法是生成 SDK 设备密钥对，公钥注册到后端，后续请求用设备私钥参与签名。硬件信息只作为风险因子，不作为唯一身份。

## 防调试与防注入

SDK 可以上报运行时风险，但不应把客户端检测当成不可绕过的安全边界。

建议风险字段：

| 字段 | 说明 |
|---|---|
| `debugger_detected` | 是否检测到调试器 |
| `hook_framework_detected` | 是否检测到常见注入框架 |
| `binary_integrity` | SDK/宿主关键文件完整性 |
| `process_count` | 同应用实例数量 |
| `virtualized_environment` | 是否可能运行在虚拟化环境 |
| `storage_security` | 本地安全存储等级 |

后端不必对所有风险立即封禁。更合理的是分级处理：允许、告警、要求二次验证、缩短离线票据、禁止离线、拒绝登录。

## 降级与失败策略

安全相关失败必须有明确处置：

| 失败 | SDK 行为 | 后端行为 |
|---|---|---|
| 请求签名失败 | 不适用 | 拒绝并记录安全日志 |
| 响应验签失败 | 丢弃响应，停止授权状态更新 | 等待 SDK 上报 |
| nonce 重放 | 不适用 | 拒绝并提高风险分 |
| 时间漂移过大 | 尝试同步服务端时间 | 可要求重新登录 |
| session token 失效 | 清理本地会话 | 返回重新登录原因 |
| 离线票据验签失败 | 禁止离线使用 | 记录票据异常 |
| 本地缓存损坏 | 清理缓存并联网恢复 | 不信任离线记录 |

## 日志脱敏

SDK 和后端日志都应遵守脱敏规则：

- 可以记录：`request_id`、`operation_id`、`app_id`、`user_id`、`session_id`、设备摘要、错误码、风险类别。
- 不记录：密码、卡密明文、session token、签名密钥、离线票据明文、完整请求体、完整加密载荷。
- 对卡密、token、签名只记录前后短摘要，例如 `abcd...wxyz`。

## 与现有项目的衔接

当前项目已有客户端请求签名、`X-Timestamp`、`X-Nonce` 防重放、客户端响应加密、应用加密模式等基础。后续 SDK 安全闭环应优先补齐：

1. 统一请求 canonical string。
2. 响应验签契约。
3. session 级签名密钥派生。
4. nonce 存储与重放拒绝证据。
5. 设备密钥注册和轮换。
6. SDK 风险事件上报。


### SignKey 与 VersionKey 分发

`/public/client/config` 是公开配置入口，默认只返回 `encryption_mode`、`consult_key`、计费模式、心跳间隔、公告和升级信息等可公开字段。`SignKey` 用于请求签名，`VersionKey` 用于 lightweight 加解密和配置签名校验，二者都应按客户端秘密处理。SDK 可以保留读取旧响应中 `data.sign_key` / `data.version_key` 的兼容逻辑，但新文档和示例必须要求宿主预置这两个密钥，而不是从公共配置接口自动获取。
