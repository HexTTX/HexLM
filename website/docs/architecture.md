---
title: 系统架构与 /term 终端协议
description: HexLM 单二进制嵌入式架构、启动顺序、SQLite WAL 读写分离、Redis 熔断共享后端，以及 /term 二进制终端协议的 HPKE 引导、会话密钥派生与域分离 Ed25519 签名设计。
---

# 系统架构与 `/term` 终端协议

## 整体服务架构

HexLM 采用单服务聚合架构：前端管理台、代理门户、企业门户与公开商城在生产构建时打包至 `frontend/dist`，再由根包 `main.go` 通过 `go:embed` 嵌入 Go 服务端二进制，实现单文件或单镜像交付。

```text
Browser / Terminal SDK (Go·C++·C#·Python) / Agent / Enterprise Admin / MCP Client
                              │
                              ▼
             Go + Gin HTTP Service (IdleTimeout 180s)
              ├── Embedded Vue Console (admin / agent / /org-portal / /store)
              ├── Admin API (/api/v1/*, 4 角色 RBAC + Passkey/TOTP MFA)
              ├── Binary Terminal Protocol (POST /term) & Hosted Transfer (/api/xfer/:token)
              ├── Agent API (/api/v1/agent/*) & Enterprise API (/api/v1/org/*)
              ├── Storefront & Payment Callbacks (/store/*, /api/store/*, /api/order/*, /pay/*)
              ├── Cloud Services (/api/v1/cloud/*) & MCP Server (/mcp)
              └── Health (/health), Readiness (/ready), OpenAPI & Runtime Diagnostics
                              │
                              ▼
    Database (SQLite WAL 读写分离 | MySQL | PostgreSQL)
      + SharedBackend (Redis 带熔断器 | 进程内 O(1) LRU 内存缓存)
      + 19 个受管后台调度器（错峰启动、分布式租约续期失败即中止）
```

### 启动序列与热路径优化

1. **严格初始化顺序**：进程启动后依次加载不可变配置快照 → 校验 `hexlm-secrets.json` → 初始化数据库与连接池 → 初始化共享后端（Redis 熔断器或 O(1) LRU 内存缓存）、异步队列与告警通道 → 启动 19 个受管后台调度器 → 监听 HTTP 端口。
2. **终端热路径零多余落库**：
   - 心跳帧（`KindHeartbeat`）仅更新内存/Redis 热态中的活跃时间，不写 SQLite；
   - `termcrypto.Session`、软件线配置与版本密钥均按写时失效策略缓存于热态；
   - 登录日志经 `login_log_batcher` 微批聚合落盘，35s 容器优雅停机宽限保证关闭前完整刷盘；
   - 文件型 SQLite WAL 部署自动挂载独立的 2–4 个 `query_only=ON` 只读查询池与单写连接池分离，并发读不阻塞写事务。

---

## `/term` 二进制终端协议详解

所有旧版 JSON 客户端接口（`/client`、`/public/client`）均已移除，当前客户端统一走 **`POST /term`** 二进制帧协议（Protobuf 契约位于 `proto/hexlm/term/v1/term.proto`）。

### 1. 固定 70 字节帧头与四类请求路径

每一帧以固定 **70 字节帧头**起始（前 **38 字节**参与全部签名、MAC 与 AEAD 关联数据 AAD，后 **32 字节**为帧头签名/MAC）：

- 4 字节魔数：`HLMX`
- 协议版本：`1`
- 1 字节控制标志 `Flag`（保留高位 `0xF0` 必须为 0）：

| 标志组合 | 路径类型 | 用途 | 压缩标志 `FlagComp` |
| --- | --- | --- | --- |
| `FlagBoot` | `KindFirstAuth` | 账密、一卡通、硬件狗、第三方 OAuth 首次认证与注册/找回 | 禁止 |
| `FlagBoot \| FlagReis` | `KindReissue` | 凭本地设备链密钥静默重建在线会话 | 禁止 |
| `FlagPing` | `KindHeartbeat` | 极简存活心跳与消息拉取提示（双向 ~0.4 KB） | 允许（无载荷） |
| 无 `Boot`/`Ping` | `KindDaily` | 权益、扣点、卡密、云原语、内购、升级检查与 `Attest` | 可选 zlib 压缩 |

服务端能识别为合法帧的请求一律返回 HTTP `200`（真实业务结果写在帧内 `Status` 码上）；畸形非帧探针一律返回 HTTP `400` 空体，不泄露探测线索。

### 2. RFC 9180 HPKE 引导握手（`KindFirstAuth`）

每个软件版本在后台拥有一对服务端私钥种子，经 HKDF-SHA256 派生出：
- **Ed25519 签名密钥对**（标签 `hexlm/ed25519/v1`）
- **X25519 交换密钥对**（标签 `hexlm/x25519/v1`）

对外嵌入客户端的 `VersionKey` 仅包含公开部分：`hlmv1:` + Base64(`Ed25519Pub[32] || X25519Pub[32]`)。

首次认证流程采用 **RFC 9180 Base Mode HPKE** 套件：**`DHKEM(X25519, HKDF-SHA256)` + `HKDF-SHA256` + `AES-128-GCM`**：

1. 客户端生成一次性 `replyKey`（X25519 密钥对）与 16 字节 `innerNonce`，将 `IdentityPlain`（含口令/卡密/硬件狗签名/OAuth 票据）使用版本 X25519 公钥以 `info = "hexlm/boot/v1"` 进行 `HPKESeal`，密文结构为 `enc[32] || aeadCiphertext`。
2. 服务端先检查时间窗（`boot_time_window_hours`，默认 ±48h）与内层 `innerNonce` 防重放，再完成准入槽位与身份验证。
3. 服务端签发新的 32 字节随机 `SessionKey`、`SignKey` 与设备链 `ReissueKey`，使用客户端发来的一次性 `replyPub` 以 `info = "hexlm/envelope/v1"` 封装成密钥信封。
4. 服务端用版本 Ed25519 私钥对完整 `FirstAuthResp` 响应字节与签名帧头进行签名（位于 field 1 `sig`），客户端逐字节剥离 `sig` 字段验签（绝不重新序列化）后再拆开密钥信封。

### 3. 双向独立会话密钥、防重放与设备链重建

建立会话后，两端分别从 32 字节 `SessionKey` 使用 HKDF-SHA256（空盐）派生独立的方向密钥与 12 字节写 IV：

| HKDF 标签 | 长度 | 用途 |
| --- | ---: | --- |
| `hexlm/key/c2s/v1` / `hexlm/iv/c2s/v1` | 16B / 12B | 客户端 → 服务端 AES-128-GCM 加密密钥与写 IV |
| `hexlm/key/s2c/v1` / `hexlm/iv/s2c/v1` | 16B / 12B | 服务端 → 客户端 AES-128-GCM 加密密钥与写 IV |
| `hexlm/resp-mac/v1` | 32B | 响应帧头 HMAC-SHA256 密钥 |
| `hexlm/reissue-req/v1` / `hexlm/reissue-resp/v1` | 16B / 16B | 设备链静默重建请求与应答的 AES-128-GCM 密钥 |

- **逐帧唯一 Nonce**：每条消息的 AES-GCM Nonce 由 `writeIV XOR bigEndian12(seq)` 生成；单方向序列号硬上限为 `SeqLimit = 2^24`（16,777,216），SDK 接近上限前自动触发 `Reissue` 轮换新会话密钥。
- **窗口与序号去重**：服务端校验请求时间戳在 `±time_window_seconds`（默认 ±300s）内，并在 `dedupe_ttl_seconds`（默认 600s）内按会话拒绝重复序列号。
- **防盗链续签保护**：每次 `Reissue` 会轮换设备链密钥；仅在 `reissue_replay_seconds`（默认 60s）网络重传窗内回放第一次结果，超过窗口后若旧链密钥再次出现，服务端立即判定为密钥被窃并吊销整条设备链。旧版 32 字节 zero-IV 重建兼容可通过 `terminal_auth.allow_legacy_zero_iv_reissue: false` 彻底关闭。

### 4. 域分离 Ed25519 签名族

服务端使用版本 Ed25519 私钥签发的四类独立凭证均以 **`\x00` 结尾的专属域前缀**强隔离，确保同一把签名密钥下不同类型的令牌永不可能发生跨类型伪造或混淆：

| 签名域前缀 | 签名载荷 | 核心防线 |
| --- | --- | --- |
| `hexlm/lease/v1\x00` | `EntitlementLease` | 绑定 `software_id`、`version_id`、`session_id`、`host_nonce`、`expires_at_ms` 与 `rights`，供加壳宿主独立验权 |
| `hexlm/grace/v1\x00` | `GraceGrant` | 绑定 `chain_id`、`dog_id`、`anchor_ms`、`grace_window_ms`，防止篡改本地 `chain.bin` 伪造离线宽限 |
| `hexlm/func-caller/v1\x00` | `FuncCallerClaims` | 120s 短期有效，随阿里云 STS 下发，供云函数校验真实调用者 `end_user_id` 与 `feat_codes` |
| `hexlm/reject/v1\x00` | `signedHeader \|\| RejectPayload(无 field 17)` | 认证拒绝帧，防止中间人伪造断线、删除本地链或劫持 OAuth 跳转地址 |

### 5. 硬件狗 V2 认证转录（`DogSignedMessageV2`）

硬件狗身份支持 **`ed25519`**、**`p256`** 与国密 **`sm2`** 三种算法（统一输出 64 字节原始签名或 `r || s`）。V2 转录格式将签名与软件线、版本和一次性回复公钥完整绑定：

```text
msg = "hexlm/dog-auth/v2\x00"
      || softwareID || "\x00"
      || versionID  || "\x00"
      || innerNonce[16]
      || replyPub[32]
      || timestamp_be[8]
```

即便攻击者在网络上截获该签名，也无法在另一条软件线、另一个版本或非对应 `replyPub` 的会话中重放。
