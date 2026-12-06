---
title: 加壳宿主安全接入清单
description: 面向商业加壳客户端的 HexLM 纵深安全指南：hexlm_static.lib 静态链接、动态 DLL 宿主内联 Ed25519 租约验签、DLL 劫持防护、严格 TLS Pinning、会话隔离、MinManifestEpoch 与 FuncCallerToken 鉴权。
---

# 加壳宿主安全接入清单

商业桌面软件通常会对主程序（EXE）实施加壳与代码虚拟化保护（如 VMProtect、Themida、Enigma 等）。但如果只保护了宿主外壳、却把授权信任边界留在了未受保护的外部动态库、未锁定的 TLS 通道或本地明文缓存里，攻击者完全无需脱壳即可通过 **替换 `hexlm.dll`、劫持中间人证书、伪造拒绝帧、重放旧更新包或复用共享 STS 凭证** 直接绕过授权。

本清单汇总 HexLM 服务端与 SDK（Wave P0–P2）落地的全部密码学与进程级安全机制，帮助你的加壳客户端真正封死旁路边界。

---

## 1. 封闭 DLL 替换边界：优先静态链接 `hexlm_static.lib`

### 威胁模型

当主程序动态加载未受保护的 `hexlm.dll` 时，攻击者无需触碰加壳主程序，只需放置一个导出同名 `hexlm_create` / `hexlm_call` 的伪造 DLL，让所有登录与查询直接返回 `HEXLM_OK` 和伪造权益 JSON，即可完整绕过客户端鉴权。

### 防御方案

- **C/C++ 原生宿主（首选）**：定义宏 `#define HEXLM_STATIC` 并直接静态链接 **`hexlm_static.lib`**（无需分发 `hexlm.dll`，且使用静态 CRT `/MT` 无 VC++ 运行库依赖）。链接后，整套 HPKE、AES-GCM、Ed25519 验签与版本公钥都将编译进宿主二进制中，随主程序一并接受加壳/虚拟化保护。
- **Go 原生宿主**：Go SDK 直接纯 Go 编译进单一可执行文件，天生无外部授权 DLL 替换面。
- **必须加载动态 `hexlm.dll` 的宿主（C# / Python / Delphi / 易语言等）**：严禁直接信任 DLL 返回的布尔值或 JSON 文本，**必须在加壳保护的宿主代码内独立执行第 2 节的 Ed25519 `EntitlementLease` 内联验签**。

---

## 2. 动态 DLL 宿主内联 Ed25519 `EntitlementLease` 验签

HexLM 服务端在首次认证、会话重建与 `ACTION_ATTEST` 中，都会使用该软件版本的 **Ed25519 私钥**对序列化后的 `EntitlementLease` Protobuf 字节签发域分离签名：

```text
signature = Ed25519.Sign(versionSignPriv, "hexlm/lease/v1\x00" || leaseBytes)
```

即使攻击者完全控制了 `hexlm.dll`，由于其手中没有服务端的版本私钥，也**无法伪造出能通过版本公钥验证、且回显本次随机 `host_nonce` 的有效签名租约**。

### 宿主内联验签四步规范

1. **在加壳宿主内部硬编码 32 字节版本验签公钥**：`VersionKey` 的格式固定为 `hlmv1:` + 标准 Base64（64 字节 = **前 32 字节 Ed25519 公钥** || 后 32 字节 X25519 公钥）。宿主只须保留前 32 字节 Ed25519 公钥（建议做混淆/拆分存储）。
2. **生成一次性高熵挑战 `hostNonce`（16–32 字节，上限 64 字节）**：通过 `Attest(hostNonce)` 请求服务端实时签发新租约。
3. **宿主独立验签（不调用 DLL 的 `verify_lease`）**：在加壳保护的宿主代码内，使用独立的轻量 Ed25519 实现（如单文件 Monocypher / TweetNaCl / .NET NSec / cryptography 库）校验：
   - `Ed25519.Verify(hardcodedSignPub, "hexlm/lease/v1\x00" || rawLeaseBytes, rawLeaseSig) == true`
4. **逐项核验 `EntitlementLease` 明文字段**：
   - `software_id` 与 `version_id`（去掉连字符后）必须与当前构建完全一致；
   - `host_nonce` 必须按常量时间逐字节等于本次发出的随机挑战；
   - `expires_at_ms > 当前时间`（单次租约有效期与服务端 `terminal_session.session_ttl` 一致，默认 360 秒，防止长期离线重放）；
   - 按 `rights.feat_codes`、`rights.active_tier` 或 `rights.coin_balance` 放行受控商业功能。

```cpp
// 伪代码：在加壳宿主受保护区域内独立复验动态 DLL 返回的租约
bool VerifyLeaseInProtectedHost(
    const uint8_t hardcoded_ed25519_pub[32],
    const std::string& expected_software_id,
    const std::string& expected_version_id,
    const std::vector<uint8_t>& expected_nonce,
    const std::vector<uint8_t>& lease_bytes,
    const std::vector<uint8_t>& lease_sig) {
  if (lease_sig.size() != 64 || lease_bytes.empty()) return false;

  // 1. 严格构造域分离输入："hexlm/lease/v1\0" || lease_bytes
  static constexpr char kDomain[] = "hexlm/lease/v1"; // sizeof(kDomain) 含末尾 '\0' 共 15 字节
  std::vector<uint8_t> msg;
  msg.reserve(sizeof(kDomain) + lease_bytes.size());
  msg.insert(msg.end(), kDomain, kDomain + sizeof(kDomain));
  msg.insert(msg.end(), lease_bytes.begin(), lease_bytes.end());

  // 2. 用宿主内联 Ed25519（不经由 hexlm.dll）验证签名
  if (!HostInlineEd25519Verify(hardcoded_ed25519_pub, msg.data(), msg.size(), lease_sig.data())) {
    return false;
  }

  // 3. 解析 EntitlementLease Protobuf，核验 software_id / version_id / host_nonce / expires_at_ms / rights
  EntitlementLease claims;
  if (!ParseEntitlementLease(lease_bytes, &claims)) return false;
  if (claims.software_id != expected_software_id || claims.version_id != expected_version_id) return false;
  if (claims.host_nonce != expected_nonce) return false;
  if (claims.expires_at_ms <= CurrentUnixMs()) return false;
  return claims.HasRequiredFeature("pro_export");
}
```

---

## 3. 封闭 Windows DLL 搜索路径与二进制加固

官方构建的 `hexlm.dll` 已在链接期默认启用全套 PE 缓解选项：

- `/DEPENDENTLOADFLAG:0x800`（限制依赖系统 DLL 仅从 `System32` 加载，杜绝伪造 `winhttp.dll` / `bcrypt.dll` / `crypt32.dll` 侧加载）
- `/GUARD:CF`（Control Flow Guard）+ `/CETCOMPAT`（Intel CET 影子栈兼容）
- `/DYNAMICBASE`（ASLR）+ `/NXCOMPAT`（DEP）

**宿主程序自身也必须补齐同一道防线**：

1. 在宿主链接器选项添加 `/DEPENDENTLOADFLAG:0x800 /GUARD:CF /CETCOMPAT /DYNAMICBASE /NXCOMPAT`。
2. 在 `main()` / `WinMain()` 的最前端调用 `SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32)`。
3. 若动态加载 `hexlm.dll`，使用 `LoadLibraryExW(fullExeDirPath, nullptr, LOAD_LIBRARY_SEARCH_APPLICATION_DIR | LOAD_LIBRARY_SEARCH_SYSTEM32)` 指定绝对路径，**绝不**从当前工作目录（CWD）或 `PATH` 查找，并可在加载前对 `hexlm.dll` 执行 SHA-256 或 Authenticode 签名预校验。

---

## 4. 严格 TLS 证书锁定（`PinMode: "strict"`）与 HTTPS 强制

所有 SDK 对非回环地址（非 `localhost` / `127.0.0.1` / `::1`）默认强制要求 `https://`，并禁止 `/term` 与 `/api/xfer/*` 跟随 HTTP 重定向，以及禁止升级下载发生 `https:// → http://` 协议降级。

为彻底阻断本机安装自签根证书（Fiddler / Charles / mitmproxy）进行流量窥探与中间人篡改：

1. 使用 `openssl` 提取服务端证书链中**中级 CA 与备用中级 CA**的 SPKI SHA-256 指纹（切忌只锁频繁轮换的叶证书）：

```bash
openssl x509 -in intermediate.pem -pubkey -noout \
  | openssl pkey -pubin -outform der \
  | openssl dgst -sha256 -binary \
  | base64
```

2. 将主备至少 **2 个** SPKI 指纹填入 `CertPins`（`sha256/...`），并保持 **`PinMode: "strict"`**（默认）。一旦握手链路不匹配任何 Pin，SDK 在发出任何协议字节之前即中断连接并返回 `ErrCertPinMismatch` / `HEXLM_E_CERT_PIN_MISMATCH`。
3. 生产构建**严禁**开启 `AllowInsecureHTTP`。

---

## 5. 认证拒绝帧与抗降级防护

HexLM 对破坏性拒绝帧（状态码 `20` 吊销版本、`21` 闸门关闭、`23` 链无法重建、`29` 踢下线、`62` 冻结、`67` 风控驱逐，以及 OAuth `27`）均由服务端使用版本私钥在域 `"hexlm/reject/v1\x00"` 下签发 Ed25519 签名（位于 `RejectPayload.sig` 字段 17）。

- SDK 默认 `AllowUnauthenticatedRejects: false`：未通过签名校验的拒绝帧绝不会触发删除本地设备链、结束会话或弹出 OAuth 链接，防止中间人伪造断线或诱导跳转钓鱼页。
- 生产构建**严禁**开启 `AllowUnauthenticatedRejects`。

---

## 6. Windows 共享内存 v2 与 `IsolateSession`

默认情况下，同一 Windows 登录会话内同软件线的多开实例会通过命名共享内存 `Local\HexLM-<line>-session` 与命名互斥锁共享单个在线席位。该共享区域采用 **layout v2** 加固设计：

- 内核安全描述符锁定 `D:P(A;;GA;;;<CurrentUserSID>)S:(ML;;NW;;;ME)`（仅当前用户 SID 且带 Medium Integrity `NO_WRITE_UP` 标签，拒绝沙箱低完整性进程与跨用户访问）；
- 会话密钥经每会话随机 32 字节 Salt 派生掩码异或存储，整个 320 字节结构由绑定用户 SID 与软件线 ID 的 `HMAC-SHA256` 校验；
- 兄弟进程接管共享会话前，强制先向服务端发起活体验证。

**何时开启 `IsolateSession: true`**：如果你的软件不支持单机多开，或属于高抗逆向加壳宿主、希望彻底消除任何可被同权限本地工具枚举的 `Local\HexLM-*` 命名内核对象，请在配置中设置 **`IsolateSession: true`**（Go / C++ / C# / Python 四端均支持），将会话状态 100% 锁死在当前进程私有内存内。

---

## 7. 升级防降级：`hexlm-manifest-2` 与 `MinManifestEpoch`

仅验证签名而无有效期与撤销纪元的清单，在攻击者截获历史带漏洞旧版本签名清单时可能遭受冻结或回滚攻击：

1. 使用 `hexlm-codesign sign -manifest-v2 -expires-in 720h -min-epoch 1 ...` 签发 **`hexlm-manifest-2`** 清单（强制纯 `https://` 下载地址、携带 `issued_at` / `expires_at` 有效期与单调递增 `min_epoch`，且签名域与 v1 严格隔离为 `"hexlm-manifest-2\x00" || raw`）。
2. 在 Go (`Config.MinManifestEpoch`) 或 C++/C ABI (`"min_manifest_epoch"`) 中设置大于 0 的硬编码下限（如 `1`）。开启后，SDK 会**自动拒收**不带纪元的旧版 `hexlm-manifest-1` 以及 `min_epoch` 低于下限的旧清单；一旦发生历史版本严重漏洞或应急换钥，只需将新版本的 `-min-epoch` 与客户端内嵌下限同步递增即可永久作废旧包。

---

## 8. 云函数 `FuncCallerToken` 鉴权与云原语付费门控

### 云原语服务端强门控（防本地跳过）

在 HexLM 服务端（`internal/termops/cloud.go`），**全部云原语**（云变量读写、托管外链、凭证库、数据托管预签名/列举/删除、云函数票据、遥测上报）都统一经过 `cloudLine` 付费权益门控：

- 计时个人线 / 企业线：仅当 `TimeValid == true`（未过期、未冻结、企业组织有效）放行；
- 计点个人线：仅当 `CoinBalance > 0` 或持有独立购买的 `FeatCodes` 放行；
- 未付费、过期或冻结身份调用任何云原语，服务端均直接拒绝并返回 **`STATUS_FEATURE_LOCKED (53)`**。

**最佳实践**：把商业软件的核心规则表、算法参数、动态模板或关键计算分别放入带功能码锁定的 **线级云变量** 与 **云函数** 中，使未授权/脱壳爆破的客户端即使强行跳过本地判断，也无法从服务端取回运行必需的数据与算力。

### 云函数必须独立校验 `FuncCallerToken`

阿里云 STS 临时凭证在同软件线内按缓存周期共享。因此 `FuncTicketResp` 会额外签发一份 **120 秒短期有效、按用户绑定的 Ed25519 签名调用令牌**：

```text
caller_token_sig = Ed25519.Sign(versionSignPriv, "hexlm/func-caller/v1\x00" || caller_token)
```

其中 `caller_token` 为序列化的 `FuncCallerClaims`（含 `software_id`、`version_id`、`function_id`、`end_user_id`、`session_id`、`feat_codes`、`issued_at_ms`、`expires_at_ms`）。

**云函数入口强制校验规范**：
1. 客户端调用云函数时将 `caller_token` 与 `caller_token_sig`（Base64）放入请求头或请求体传入；
2. 云函数使用预置的对应版本 Ed25519 公钥（32 字节）验证 `"hexlm/func-caller/v1\x00" || caller_token` 签名；
3. 核验 `software_id`、`function_id`、`expires_at_ms > now` 以及所需 `feat_codes`；
4. 按 `end_user_id` 记录审计、执行单用户限流与业务吊销黑名单——**切勿仅凭能通过阿里云 STS 调用就盲信调用方身份**。

---

## 9. 硬件狗抗重放与离线宽限

- **硬件狗 V2 域分离转录**：硬件狗首次认证签名输入采用 `DogSignedMessageV2`（`"hexlm/dog-auth/v2\x00" || softwareID || "\x00" || versionID || "\x00" || innerNonce || replyPub || timestamp_be`），将签名与软件线、版本和一次性回复公钥强绑定，防止跨线重放。
- **离线宽限签名令牌**：硬件狗离线宽限由服务端签发 Ed25519 保护的 `GraceGrant`（域 `"hexlm/grace/v1\x00"`），任何手工篡改本地 `chain.bin` 延长 `grace_window_ms` 或伪造 `anchor_ms` 的尝试都会在验签阶段直接失效。

---

## 上线前安全自检清单

| 检查项 | 推荐生产设置 | 风险说明 |
| --- | --- | --- |
| 链接方式 / 验签策略 | C++ 链接 `hexlm_static.lib`；动态 DLL 宿主必须内联 Ed25519 验签 `Attest(hostNonce)` | 防外部假 DLL 直接替换绕过 |
| 宿主 DLL 搜索路径 | `SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32)` + `/DEPENDENTLOADFLAG:0x800` | 防同目录系统 DLL 劫持 |
| TLS 证书锁定 | 配置主/备 ≥2 个中级 CA `CertPins`，`PinMode = "strict"` | 防本机自签根证书抓包与中间人 |
| 明文与未签名降级 | `AllowInsecureHTTP = false`、`AllowUnauthenticatedRejects = false` | 防降级窃听与伪造断线/清链 |
| 会话隔离 | 高安全加壳单实例开启 `IsolateSession = true` | 消除命名共享内存与互斥锁暴露 |
| 更新清单抗回滚 | `hexlm-manifest-2` + 客户端 `MinManifestEpoch >= 1` | 拒绝无纪元旧包与过期/HTTP 清单 |
| 云函数调用方鉴权 | 云函数入口验签 `FuncCallerToken`（`hexlm/func-caller/v1\x00`） | 防共享 STS 凭证被越权滥用或逃避限流 |
| 密钥与敏感信息 | 严禁在客户端内嵌任何私钥、管理 Token 或 `soft_dog` 种子；发布版关闭 `HEXLM_ENABLE_SOFTDOG` | 保持最小暴露面 |
