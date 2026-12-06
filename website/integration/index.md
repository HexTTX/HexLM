---
title: 接入总览与快速开始
description: HexLM 四端原生 SDK（Go / C++ / C# / Python）统一生命周期与并排代码示例：初始化、会话恢复与登录、日常动作与 Ed25519 租约验签（Attest）。
---

# 接入总览与快速开始

HexLM 所有客户端统一通过加密二进制终端协议 **`POST /term`** 与服务端通信，官方提供 **Go / C++ / C# / Python** 四套共享同一协议规范与密码学测试向量的原生 SDK（当前统一版本 `v1.0.1`）。

## 客户端统一生命周期

```text
1. New / Create     校验 ServerURL / SoftwareID / VersionID / VersionKey 与 CertPins
       │
2. Resume           尝试复用本机同线共享会话（先向服务端活体验证）或用设备链 Reissue 续签
       │  ├─ 成功 ──► 进入在线状态，SDK 后台自动按 120s±10% 抖动维持心跳
       │  └─ 返回 sign_in_required
       ▼
3. SignIn           账密 / 卡密 / 硬件狗 / 第三方 OAuth 首次认证（HPKE 加密身份帧）
       │
4. Attest & Action  调用 Attest(hostNonce) 校验服务端签名租约，再执行云变量、扣点、升级校验等日常动作
       │
5. Close / Destroy  冲刷遥测缓冲；最后一个退出实例自动通知服务端结束会话，保留设备链供下次免登
```

::: warning 重要原则：`Rights()` 仅用于展示，`Attest()` 才用于验权
`Rights()` 返回的是客户端本地缓存的上一次权益快照，适合渲染到期时间、剩余点数或套餐名称；**涉及商业功能解锁的关键入口，请使用服务端 Ed25519 签名的 `Attest(hostNonce)` / `EntitlementLease`，并参考 [加壳宿主安全接入清单](/integration/packed-host-security)**。
:::

## 接入前准备（管理台获取三元组）

在管理后台「应用管理 → 版本管理」中新建或选择目标版本，复制以下固定构建常量嵌入客户端代码：

- `ServerURL`：例如 `https://lm.example.com`（SDK 自动拼接 `/term`，非回环地址默认强制 HTTPS）
- `SoftwareID` 与 `VersionID`：软件线 ID 与版本 ID（带或不带连字符均可）
- `VersionKey`：形如 `hlmv1:<88 字符标准 Base64>`，包含该版本的 32 字节 Ed25519 验签公钥与 32 字节 X25519 HPKE 交换公钥
- `CodeSignKey`（可选但推荐）：在「代码签名」卡片登记的 32 字节标准 Base64 Ed25519 公钥，用于校验签名升级清单

## 四端并排快速开始（初始化 · 登录 · 动作 · `Attest` 验签）

下面展示 **Go / C++ / C# / Python** 四端完整的最小安全闭环：严格证书锁定、会话恢复与登录、读取受付费门控的云变量，以及带随机 `hostNonce` 的 `Attest` 服务端租约验签。

::: code-group

```go [Go]
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"slices"

	"github.com/HexTTX/HexLM/sdk/go/hexlm"
)

func main() {
	ctx := context.Background()

	client, err := hexlm.New(hexlm.Config{
		ServerURL:        "https://lm.example.com",
		SoftwareID:       "Hex-LINE-ID",
		VersionID:        "Hex-VER-ID",
		VersionKey:       "hlmv1:YOUR_VERSION_PUBLIC_KEY_BASE64",
		AppVersion:       "1.2.0",
		Platform:         "windows",
		VersionCode:      120,
		CodeSignKey:      "YOUR_CODESIGN_PUBLIC_KEY_BASE64",
		MinManifestEpoch: 1, // 强制仅接受 hexlm-manifest-2 且 min_epoch >= 1
		CertPins:         []string{"sha256/PRIMARY_INTERMEDIATE_SPKI_BASE64", "sha256/BACKUP_CA_SPKI_BASE64"},
		PinMode:          "strict",
		IsolateSession:   true, // 高安全场景可禁用跨进程命名共享内存
		OnSessionEnd: func(ev hexlm.SessionEnd) {
			log.Printf("session ended: status=%d signInRequired=%v", ev.Status, ev.SignInRequired)
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	// 1. 尝试恢复设备链；首次运行或链失效时执行登录
	if err := client.Resume(ctx); errors.Is(err, hexlm.ErrSignInRequired) {
		if err := client.SignInAccount(ctx, "alice@example.com", "StrongPass123", hexlm.SignInOptions{}); err != nil {
			log.Fatal(err)
		}
	} else if err != nil {
		log.Fatal(err)
	}

	// 2. 携带随机挑战请求服务端 Ed25519 签名租约并验签
	hostNonce := make([]byte, 16)
	if _, err := rand.Read(hostNonce); err != nil {
		log.Fatal(err)
	}
	att, err := client.Attest(ctx, hostNonce)
	if err != nil {
		log.Fatalf("attest failed: %v", err)
	}
	if !slices.Contains(att.Claims.GetRights().GetFeatCodes(), "pro_export") {
		log.Fatal("missing pro_export entitlement")
	}

	// 3. 调用日常云原语（服务端实时校验活跃权益与功能锁）
	vars, err := client.FetchVars(ctx, "runtime_policy")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("lease expires=%d policy=%s\n", att.Claims.GetExpiresAtMs(), vars["runtime_policy"])
}
```

```cpp [C++ (C ABI · 静态库)]
// 推荐定义 HEXLM_STATIC 并链接 hexlm_static.lib（与主程序一同加壳保护）
#define HEXLM_STATIC
#include <hexlm/hexlm.h>
#include <windows.h>
#include <cstdio>
#include <string>

static void HEXLM_CALL OnEvent(void* /*user*/, const char* event_json) {
  std::printf("[event] %s\n", event_json);
}

int main() {
  // 入口尽早收窄 DLL 搜索路径，避免 CWD DLL 劫持
  SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32);

  const char* cfg = R"({
    "server_url": "https://lm.example.com",
    "software_id": "Hex-LINE-ID",
    "version_id": "Hex-VER-ID",
    "version_key": "hlmv1:YOUR_VERSION_PUBLIC_KEY_BASE64",
    "app_version": "1.2.0",
    "platform": "windows",
    "version_code": 120,
    "code_sign_key": "YOUR_CODESIGN_PUBLIC_KEY_BASE64",
    "min_manifest_epoch": 1,
    "cert_pins": ["sha256/PRIMARY_INTERMEDIATE_SPKI_BASE64", "sha256/BACKUP_CA_SPKI_BASE64"],
    "pin_mode": "strict",
    "isolate_session": true
  })";

  hexlm_hooks hooks{};
  hooks.on_event = OnEvent;

  hexlm_client* client = nullptr;
  char* err_json = nullptr;
  if (hexlm_create(cfg, &hooks, &client, &err_json) != HEXLM_OK) {
    std::fprintf(stderr, "create failed: %s\n", err_json ? err_json : "");
    hexlm_free(err_json);
    return 1;
  }

  // 1. 恢复会话或首次账密登录
  char* resp = nullptr;
  int rc = hexlm_call(client, "resume", "{}", &resp);
  hexlm_free(resp);
  if (rc == HEXLM_E_SIGN_IN_REQUIRED) {
    rc = hexlm_call(client, "sign_in_account",
                    R"({"user_name":"alice@example.com","password":"StrongPass123"})", &resp);
    hexlm_free(resp);
  }
  if (rc != HEXLM_OK) {
    hexlm_destroy(client);
    return 1;
  }

  // 2. 带随机 Base64 hostNonce 请求服务端签名租约（返回 lease / lease_sig / parsed）
  // 生产请用 BCryptGenRandom 生成 16 字节随机 nonce 并编码为标准 Base64
  rc = hexlm_call(client, "attest", R"({"nonce":"RANDOM_16B_NONCE_BASE64=="})", &resp);
  if (rc == HEXLM_OK) {
    std::printf("attest ok: %s\n", resp);
  }
  hexlm_free(resp);

  // 3. 拉取云变量（服务端强验活跃权益）
  rc = hexlm_call(client, "var_fetch", R"({"keys":["runtime_policy"]})", &resp);
  if (rc == HEXLM_OK) {
    std::printf("vars: %s\n", resp);
  }
  hexlm_free(resp);

  hexlm_destroy(client);
  return 0;
}
```

```csharp [C# (.NET 8 / .NET 4.6.2)]
using System;
using System.Security.Cryptography;
using System.Threading.Tasks;
using HexLM;

var config = new HexlmConfig
{
    ServerUrl = "https://lm.example.com",
    SoftwareId = "Hex-LINE-ID",
    VersionId = "Hex-VER-ID",
    VersionKey = "hlmv1:YOUR_VERSION_PUBLIC_KEY_BASE64",
    AppVersion = "1.2.0",
    Platform = "windows",
    VersionCode = 120,
    CodeSignKey = "YOUR_CODESIGN_PUBLIC_KEY_BASE64",
    PinMode = HexlmConfig.PinModeStrict,
    IsolateSession = true,
};
config.CertPins.Add("sha256/PRIMARY_INTERMEDIATE_SPKI_BASE64");
config.CertPins.Add("sha256/BACKUP_CA_SPKI_BASE64");

var created = HexlmClient.Create(config);
if (!created.Ok)
{
    Console.Error.WriteLine($"create failed: {created.Error?.Detail}");
    return;
}

using var client = created.Value!;
client.SessionEnded += (_, ev) => Console.WriteLine($"session ended: {ev.Status}");

// 1. 恢复会话或登录（所有方法不抛异常，统一返回 HexlmResult）
var resumed = await client.ResumeAsync();
if (!resumed.Ok && resumed.Error?.Code == "sign_in_required")
{
    var signedIn = await client.SignInAccountAsync("alice@example.com", "StrongPass123");
    if (!signedIn.Ok)
    {
        Console.Error.WriteLine($"sign-in failed: {signedIn.Error?.Code}");
        return;
    }
}

// 2. 请求带随机挑战的 Ed25519 签名租约（宿主可额外在托管层独立复验 Lease + LeaseSig）
var hostNonce = RandomNumberGenerator.GetBytes(16);
var att = await client.AttestAsync(hostNonce);
if (!att.Ok || att.Value == null)
{
    Console.Error.WriteLine($"attest failed: {att.Error?.Detail}");
    return;
}
Console.WriteLine($"lease expires={att.Value.Claims.ExpiresAtMs}, feats={string.Join(",", att.Value.Claims.Rights?.FeatCodes ?? [])}");

// 3. 拉取云变量
var vars = await client.FetchVarsAsync(new[] { "runtime_policy" });
if (vars.Ok)
{
    Console.WriteLine($"policy={vars.Value?.GetValueOrDefault("runtime_policy")}");
}
```

```python [Python 3.10+]
import os
from hexlm import HexlmClient, HexlmConfig, HexlmError

config = HexlmConfig(
    server_url="https://lm.example.com",
    software_id="Hex-LINE-ID",
    version_id="Hex-VER-ID",
    version_key="hlmv1:YOUR_VERSION_PUBLIC_KEY_BASE64",
    app_version="1.2.0",
    platform="windows",
    version_code=120,
    code_sign_key="YOUR_CODESIGN_PUBLIC_KEY_BASE64",
    cert_pins=[
        "sha256/PRIMARY_INTERMEDIATE_SPKI_BASE64",
        "sha256/BACKUP_CA_SPKI_BASE64",
    ],
    pin_mode="strict",
    isolate_session=True,
)

with HexlmClient(config) as client:
    # 1. 恢复会话或首次登录
    try:
        client.resume()
    except HexlmError as err:
        if err.code == "sign_in_required":
            client.sign_in_account("alice@example.com", "StrongPass123")
        else:
            raise

    # 2. 携带随机 host_nonce 请求服务端 Ed25519 签名租约
    host_nonce = os.urandom(16)
    att = client.attest(host_nonce)
    print("lease expires:", att.claims.expires_at_ms)
    print("feat codes:", att.claims.rights.feat_codes if att.claims.rights else [])

    # 3. 读取云变量（服务端实时校验付费权益与功能锁）
    values = client.fetch_vars(["runtime_policy"])
    print("runtime_policy:", values.get("runtime_policy"))
```

:::

## 下一步

- 如果你的商业客户端需要加壳混淆或抵御逆向/DLL 劫持，请必读：**[加壳宿主安全接入清单](/integration/packed-host-security)**
- 查看各语言 SDK 的编译要求、配置字段对照与完整方法表：**[四端原生 SDK 速查](/integration/sdks)**
