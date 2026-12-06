---
title: 四端原生 SDK 速查
description: HexLM Go / C++ / C# / Python 四端 SDK 平台支持、构建与打包命令、配置项映射表与核心方法速查。
---

# 四端原生 SDK 速查

HexLM 四套客户端 SDK 共用同一版本号（当前 **`v1.0.1`**）、同一套 Protobuf 协议定义（`proto/hexlm/term/v1/term.proto`）以及同一套跨语言密码学与协议帧测试向量（`sdk/vectors/`）。

## 支持矩阵与底层实现

| SDK | 包 / 产物 | 目标平台与运行要求 | 底层实现 |
| --- | --- | --- | --- |
| **Go** | `github.com/HexTTX/HexLM/sdk/go/hexlm` | 全平台（Windows / Linux / macOS），Go 1.25+ | 纯 Go 标准库 + `crypto/hpke` / `ed25519`；Windows 下自动支持共享内存 v2，非 Windows 使用文件锁 |
| **C++ / C ABI** | `hexlm.dll` + `hexlm.lib`、`hexlm_static.lib`、`hexlm.h` | Windows 10+（x64 / x86），MSVC（静态 CRT `/MT`，**零 VC++ Redist 依赖**） | Windows CNG + Monocypher (Ed25519) + WinHTTP + DPAPI，开启 CFG/CET/ASLR/DEP 与 `/DEPENDENTLOADFLAG:0x800` |
| **C# (.NET)** | `HexLM.Sdk`（NuGet `.nupkg`） | Windows 10+（x64 / x86），同时面向 **`net8.0`** 与 **`net462`** | 零第三方依赖托管封装，按进程位数自动加载对应 `runtimes/win-{x64,x86}/native/hexlm.dll`，方法不抛异常统一返回 `HexlmResult` |
| **Python** | `hexlm-sdk`（`win_amd64` / `win32` wheel） | Windows 10+（x64 / x86），Python **`>= 3.10`** | 零第三方依赖 `ctypes` 封装，内嵌对应位数 `hexlm.dll`，调用期间自动释放 GIL，异常统一抛出 `HexlmError` |

::: info 关于易语言、Delphi、Rust、VB 等其他 Windows 语言
C++ SDK 导出的 `hexlm.h` 为纯 C ABI（x86 统一 `__stdcall` 无修饰名导出，x64 使用标准调用约定），全部入参与出参均为 UTF-8 JSON 字符串（字符串由 `hexlm_free` 释放）。任何支持调用 Windows DLL 的语言均可直接集成 `hexlm.dll`。
:::

## 本地源码构建与打包命令

::: code-group

```bash [Go SDK]
cd sdk/go
go test ./...
```

```cmd [C++ SDK (MSVC x64 / x86)]
:: 自动通过 vswhere 定位 Visual Studio 工具链，编译 hexlm.dll + hexlm_static.lib 并跑完单元 + 真实服务端 E2E
call sdk\cpp\build.cmd x64 release
call sdk\cpp\build.cmd x86 release

:: 如需仅在开发/测试阶段启用软件狗模拟器，可传 CMake 选项 -DHEXLM_ENABLE_SOFTDOG=ON（生产默认 OFF）
```

```cmd [C# SDK (net8.0 + net462)]
:: 完整构建（若已编好 C++ 产物可设置 SKIP_NATIVE=1 复用）
set SKIP_NATIVE=1
call sdk\csharp\build.cmd
:: 产物输出至 sdk\csharp\build\packages\HexLM.Sdk.1.0.1.nupkg
```

```cmd [Python SDK (Wheels)]
:: 构建 win_amd64 与 win32 双 wheel 并在独立 venv 中对真实服务端执行测试
set SKIP_NATIVE=1
call sdk\python\build.cmd
:: 打包全部四端发布归档：
py -3 sdk\package.py --out sdk-dist
```

:::

## 四端配置项精确对照表

| 能力说明 | Go (`hexlm.Config`) | C++ C ABI (JSON Key) | C# (`HexlmConfig`) | Python (`HexlmConfig`) |
| --- | --- | --- | --- | --- |
| 服务端基址（自动拼 `/term`） | `ServerURL` | `server_url` | `ServerUrl` | `server_url` |
| 软件线 ID / 版本 ID | `SoftwareID` / `VersionID` | `software_id` / `version_id` | `SoftwareId` / `VersionId` | `software_id` / `version_id` |
| 版本公钥（`hlmv1:...`） | `VersionKey` | `version_key` | `VersionKey` | `version_key` |
| 客户端版本号 / 平台 / 版本码 | `AppVersion` / `Platform` / `VersionCode` | `app_version` / `platform` / `version_code` | `AppVersion` / `Platform` / `VersionCode` | `app_version` / `platform` / `version_code` |
| 代码签名公钥（Base64） | `CodeSignKey` | `code_sign_key` | `CodeSignKey` | `code_sign_key` |
| 最低更新撤销纪元（v2） | `MinManifestEpoch` | `min_manifest_epoch` | —（当前需走 C ABI 或底层配置） | —（当前需走 C ABI 或底层配置） |
| 企业 OIDC SSO 映射 | `SSO` | `sso` | `Sso` | `sso` |
| TLS SPKI 证书锁定列表 | `CertPins` | `cert_pins` | `CertPins` | `cert_pins` |
| 锁定模式（`strict` / `report`） | `PinMode` | `pin_mode` | `PinMode` | `pin_mode` |
| 进程隔离（禁用共享内存） | `IsolateSession` | `isolate_session` | `IsolateSession` | `isolate_session` |
| 允许非回环明文 HTTP（默认 `false`） | `AllowInsecureHTTP` | `allow_insecure_http` | `AllowInsecureHttp` | `allow_insecure_http` |
| 允许未签名拒绝帧（默认 `false`） | `AllowUnauthenticatedRejects` | `allow_unauthenticated_rejects` | `AllowUnauthenticatedRejects` | `allow_unauthenticated_rejects` |
| 自定义设备 ID / 设备链目录 | `DeviceID` / `StoreDir` | `device_id` / `store_dir` | `DeviceId` / `StoreDir` | `device_id` / `store_dir` |
| 硬件狗回调 / 自定义链存储 | `Dog` / `Store` | `dog` + `hooks` | `Dog` / `Store` | `dog` / `store` |
| 启动随机抖动（默认 3s） | `StartJitter` | `start_jitter_ms` | `StartJitter` | `start_jitter` |

## 核心方法分类速查

### 会话与租约验权

| 能力 | Go | C++ C ABI `method` | C# | Python |
| --- | --- | --- | --- | --- |
| 恢复共享会话或设备链续签 | `Resume(ctx)` | `resume` | `ResumeAsync()` | `resume()` |
| 主动登出并清除本地链 | `SignOut(ctx)` | `sign_out` | `SignOutAsync()` | `sign_out()` |
| 请求服务端 Ed25519 签名租约 | `Attest(ctx, nonce)` | `attest` | `AttestAsync(nonce)` | `attest(host_nonce)` |
| 获取最新已验签租约缓存 | `LatestLease()` | `lease` | `LatestLease()` | `latest_lease()` |
| 校验原始租约字节与签名 | `termcrypto.VerifyLease` | `verify_lease` | `VerifyLease(...)` | `verify_lease(...)` |
| 硬件狗离线宽限评估 | `Offline(ctx)` | `offline` | `OfflineAsync()` | `offline()` |
| 获取最新展示用权益快照 | `Rights()` | `rights` | `Rights()` | `rights()` |

### 身份登录、注册与 OAuth

| 能力 | Go | C++ C ABI `method` | C# | Python |
| --- | --- | --- | --- | --- |
| 账密 / 一卡通 / 硬件狗登录 | `SignInAccount` / `SignInCard` / `SignInDog` | `sign_in_account` / `sign_in_card` / `sign_in_dog` | `SignInAccountAsync` / `SignInCardAsync` / `SignInDogAsync` | `sign_in_account` / `sign_in_card` / `sign_in_dog` |
| 第三方扫码或企业 OIDC 登录 | `SignInOAuth` / `BindOAuth` / `UnbindOAuth` | `sign_in_oauth` / `bind_oauth` / `oauth_unbind` | `SignInOAuthAsync` / `BindOAuthAsync` / `UnbindOAuthAsync` | `sign_in_oauth` / `bind_oauth` / `unbind_oauth` |
| 验证码注册 / 找回密码 | `RequestSignUpCode` / `SignUp` / `Recover` | `request_sign_up_code` / `sign_up` / `recover` | `RequestSignUpCodeAsync` / `SignUpAsync` / `RecoverAsync` | `request_sign_up_code` / `sign_up` / `recover` |

### 权益动作、商业与云原语

| 能力 | Go | C++ C ABI `method` | C# | Python |
| --- | --- | --- | --- | --- |
| 卡密兑换 / 扣点 / 提前解冻 | `Redeem` / `SpendCoins` / `Unfreeze` | `redeem` / `coin_spend` / `unfreeze` | `RedeemAsync` / `SpendCoinsAsync` / `UnfreezeAsync` | `redeem` / `spend_coins` / `unfreeze` |
| 云变量读写删 | `FetchVars` / `StoreVar` / `DeleteVar` | `var_fetch` / `var_store` / `var_delete` | `FetchVarsAsync` / `StoreVarAsync` / `DeleteVarAsync` | `fetch_vars` / `store_var` / `delete_var` |
| 托管外链 / 凭证保险箱 | `FetchLink` / `StoreCred` / `FetchCred` | `link_fetch` / `cred_store` / `cred_fetch` | `FetchLinkAsync` / `StoreCredAsync` / `FetchCredAsync` | `fetch_link` / `store_cred` / `fetch_cred` |
| 云函数临时凭证 + `CallerToken` | `FuncTicket(ctx, funcID)` | `func_ticket` | `FuncTicketAsync(funcId)` | `func_ticket(function_id)` |
| 数据托管上传 / 下载 / 列表 / 删除 | `Upload` / `Download` / `DataList` / `DataDelete` | `upload` / `download` / `data_list` / `data_delete` | `UploadAsync` / `DownloadAsync` / `DataListAsync` / `DataDeleteAsync` | `upload` / `download` / `data_list` / `data_delete` |
| 端内价目 / 下单 / 查单 / 邀请 | `PriceList` / `BuyInApp` / `OrderState` / `InviteInfo` | `price_list` / `buy_in_app` / `order_state` / `invite_info` | `PriceListAsync` / `BuyInAppAsync` / `OrderStateAsync` / `InviteInfoAsync` | `price_list` / `buy_in_app` / `order_state` / `invite_info` |
| 签名升级检查 / 校验 / 下载 | `CheckRelease` / `VerifyRelease` / `DownloadRelease` | `release_check` / `verify_release` / `download_release` | `CheckReleaseAsync` / `VerifyRelease` / `DownloadReleaseAsync` | `check_release` / `verify_release` / `download_release` |
| 遥测埋点 / 风控申诉 | `Track` / `SubmitAppeal` | `track` / `appeal_submit` | `Track` / `SubmitAppealAsync` | `track` / `submit_appeal` |

::: tip 写操作幂等保障（`OpID`）
所有改变状态的写动作（如 `Redeem`、`SpendCoins`、`BuyInApp`、`StoreVar` 等）均自带 16 字节随机 `op_id`；弱网重试期间 SDK 自动复用同一个 `op_id`，服务端记忆 24 小时（`op_id_ttl_hours: 24`）避免重复扣点或重复开单。需要跨进程重启保持幂等时，可通过 Go `hexlm.WithOpID(ctx, id)` 或各端 `op_id` 参数显式传入业务流水号。
:::
