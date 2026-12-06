---
title: 代码签名与更新分发
description: HexLM 离线代码签名工具 hexlm-codesign 使用指南，以及 hexlm-manifest-1 与 hexlm-manifest-2（有效期、撤销纪元、纯 HTTPS）安全规范对比。
---

# 代码签名与更新分发

HexLM 采用**严格离线私钥模型**保障商业软件升级供应链安全：

- **私钥永不触网、永不上传服务端**：Ed25519 代码签名私钥仅保留在发布者本地或离线硬件介质中；
- **服务端只存公钥、清单与签名**：在管理台「版本管理」登记公钥后，每次发版上传已签名的 `manifest.json` + `manifest.sig`，后台先验签并核对软件线、版本 ID、版本号、版本码与平台一致性，再允许推送给终端；
- **客户端强制端到端核验**：SDK 收到更新报价后，先用编译进客户端的 `CodeSignKey` 验签，再核验版本递增、平台匹配、有效期与撤销纪元，最后流式下载并逐字节校验安装包大小与 `SHA-256`。

## `hexlm-manifest-1` 与 `hexlm-manifest-2` 规范对比

为抵御升级包冻结攻击（无限期重放旧签名）与回滚降级攻击（强制把客户端降回含已知漏洞的旧版本），推荐所有新版本全面采用 **`hexlm-manifest-2`**：

| 维度 | `hexlm-manifest-1`（兼容旧版） | `hexlm-manifest-2`（生产推荐） |
| --- | --- | --- |
| **签名域前缀** | `"hexlm-manifest-1\x00" \|\| raw` | `"hexlm-manifest-2\x00" \|\| raw`（与 v1 严格域分离，防跨版本签名混淆） |
| **下载地址协议** | 允许 `http://` 或 `https://` | **强制仅允许纯 `https://`**（禁止 userinfo、空白/控制字符与反斜杠 authority 混淆） |
| **清单有效期** | 无（`issued_at` / `expires_at` 必须为 0） | **强制要求 `issued_at` 与 `expires_at`**（默认 `720h` 即 30 天；校验过期且前向时钟容忍上限 24h） |
| **单调撤销纪元** | 无（`min_epoch` 必须为 0） | 支持 **`min_epoch >= 0`**；配合客户端 `MinManifestEpoch > 0` 可直接封杀所有旧纪元与 v1 清单 |
| **文件体量与校验** | 清单 ≤ 4 KiB，URL ≤ 500 字符，校验 `size_bytes` 与小写十六进制 `sha256` | 同左，并叠加防降级 `min_version_code` 与 `CheckFreshness(nowMs, minEpoch)` |

## 获取 `hexlm-codesign` 工具

该 CLI 随每个 GitHub Release 服务端归档一并提供（Windows 为 `hexlm-codesign.exe`），也可在仓库根目录直接编译：

```bash
go build -o hexlm-codesign ./cmd/hexlm-codesign
```

## 完整发版与签名流程

### 1. 一次性：生成离线密钥并在后台登记公钥

```bash
hexlm-codesign keygen -out codesign.key
```

- 以 `0600` 权限写出单行 Base64 私钥种子 `codesign.key`（文件已存在时拒绝覆盖，防止误毁历史密钥），并在终端打印 `public key` 与 32 位十六进制 `fingerprint`。
- 登录管理台「版本管理 → 代码签名」卡片，点击「登记公钥」粘贴上述公钥；同时将同一公钥作为 `CodeSignKey` 嵌入客户端构建。

需要核对本地私钥对应哪把公钥时运行：

```bash
hexlm-codesign pubkey -key codesign.key
```

### 2. 每个版本：签发 `hexlm-manifest-2` 清单

1. 在管理台「版本管理」新建版本记录，将编译好的安装包上传至你的 HTTPS 对象存储 / CDN（例如 `https://cdn.example.com/releases/app-1.2.0.exe`）。
2. 使用 `-manifest-v2`（或 `-format v2`）签发清单：

```bash
hexlm-codesign sign \
  -key codesign.key \
  -software <软件线 ID> \
  -version <版本 ID> \
  -number 1.2.0 \
  -code 120 \
  -platform windows \
  -url https://cdn.example.com/releases/app-1.2.0.exe \
  -package ./dist/app-1.2.0.exe \
  -min 100 \
  -manifest-v2 \
  -expires-in 720h \
  -min-epoch 1 \
  -out manifest
```

关键参数说明：
- `-software`、`-version`、`-number`、`-code`、`-platform` 必须与管理台该版本记录完全一致。
- `-platform` 支持 `all`、`windows`、`macos`、`linux`、`android`、`ios`；`-platform all` 签出的通用包可被全平台 SDK（`1.0.1+`）接收。
- `-min`：该升级包允许覆盖安装的最低版本码（`0` 表示不限，必须小于 `-code`）。
- `-manifest-v2` / `-format v2`：启用 `hexlm-manifest-2` 格式，要求 `-url` 必须为 `https://`。
- `-expires-in`：v2 清单有效期，默认 `720h`（30 天）；清单过期后需重新签发，防止长期挂在镜像站的旧版本被无限重放。
- `-min-epoch`：非负单调撤销纪元；若历史上某版本存在严重安全问题或需要作废一批旧包，在下一个发布版本将 `-min-epoch` 与客户端硬编码的 `MinManifestEpoch` 同步加一。

命令将在当前目录输出 `manifest.json` 与 `manifest.sig`（标准 Base64 编码的 64 字节 Ed25519 签名）。

### 3. 本地自检后提交后台

提交前可按与终端完全一致的校验逻辑在本地预验一遍：

```bash
hexlm-codesign verify \
  -pub <后台登记的公钥 Base64> \
  -manifest manifest.json \
  -sig manifest.sig \
  -package ./dist/app-1.2.0.exe \
  -min-epoch 1
```

核验通过打印 `verified ...` 且退出码为 `0`；随后在管理台版本行点击「交清单」，上传 `manifest.json` 与 `manifest.sig` 即可上线推送。

## 密钥保管与应急换钥

::: danger 私钥泄露处置
1. **绝不**将 `codesign.key` 提交到 Git 仓库、网盘或聊天工具；建议使用加密 U 盘或硬件密码库（如 1Password）做离线备份。
2. 一旦怀疑私钥泄露，立即在管理台「代码签名」卡片点击「更换公钥」（需输入现用公钥指纹前 8 位二次确认）切换至新生成的密钥对。
3. 换钥后，旧密钥签发的版本不再推送，须用新私钥对新构建重新签名，并将新公钥与递增后的 `MinManifestEpoch` 随新安装包发布。
:::
