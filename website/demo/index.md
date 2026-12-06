---
title: 在线测试与评估沙箱
description: 体验官方在线演示环境 demo.hexlm.org、使用 Docker 本地 1 分钟拉起带示例数据的测试沙箱，以及运行 Go / C++ / C# / Python 四端 SDK 端到端测试。
---

# 在线测试与评估沙箱

无论你想在 30 秒内浏览管理控制台与公开商城，还是在本地用真实客户端跑通 `/term` 协议与四端 SDK，都可以在这里找到对应入口。

<div class="hexlm-demo-hero">
  <span class="hexlm-eyebrow">Official Live Sandbox</span>
  <h2>在线体验 · demo.hexlm.org</h2>
  <p>
    官方托管的独立隔离演示实例，预置完整软件线、版本、测试卡批次、商品价目与模拟订单，
    可完整体验管理后台、代理门户、企业组织门户（<code>/org-portal</code>）与公开商城流程。
  </p>
  <div class="hexlm-demo-actions">
    <a class="hexlm-btn-primary" href="https://demo.hexlm.org" target="_blank" rel="noopener noreferrer">
      打开在线演示站 (demo.hexlm.org) ↗
    </a>
    <a class="hexlm-btn-secondary" href="/deploy/dual-instance">
      查看同机生产 + Demo 隔离部署方案
    </a>
  </div>
</div>

## 公开沙箱使用须知与安全边界

为保障所有访客的稳定评估体验并彻底消除外发滥用风险，`https://demo.hexlm.org` 遵循以下硬性运行约束：

::: warning 访问与评估前请知悉
1. **每 6 小时自动重置**：系统按 `00:00 / 06:00 / 12:00 / 18:00` 定时从只读黄金快照恢复，所有在演示站中新建的软件线、卡密、用户与配置变更都会在下一周期清空。
2. **彻底禁用对外出站通道**：演示容器运行在出站阻断网络中，**禁用真实邮件/短信发信、真实支付通道外呼、业务 Webhook 外发与云函数出站调用**。
3. **禁止修改默认演示管理员密码与账户安全项**：反向代理边缘层会拦截修改共享演示管理员密码、绑定/重置 MFA 与篡改管理员账户的写请求，确保后续访客始终可正常登录。
4. **严禁存放任何敏感数据**：公开沙箱供全网访客共用，**切勿**在其中填入真实商户密钥、生产私钥、个人手机号/邮箱或任何商业机密。
:::

---

## 本地一键 Docker 沙箱评估（含内置演示数据）

如果你希望在自己电脑或测试服务器上无限制地调试真实发信、支付沙盒、代码签名与 `/term` 客户端接入，推荐 1 分钟拉起独立的 SQLite 容器并注入官方演示种子数据。

### 方式 A：SQLite 生产镜像 + `-seed-demo` 注入完整演示数据集

```bash
# 1. 拉取仓库并用 SQLite 轻量模板快速拉起实例
git clone https://github.com/HexTTX/HexLM.git hexlm
cd hexlm
cp deploy/env/.env.sqlite.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml up -d

# 2. 浏览器访问 http://127.0.0.1:8080/ 完成 30 秒首次安装向导
# 3. 向已安装的空库一键注入演示软件线、版本、身份、卡批次与购买记录（refuses non-empty lines）
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml exec \
  -e HEXLM_DEMO_AGENT_PASSWORD="DemoAgent#2026" \
  hexlm /app/hexlm -seed-demo
```

::: tip `devseed` 安全保护
`hexlm -seed-demo` 仅在已完成安装且尚未创建任何软件线的开发/测试库上执行；如果库里已经存在业务软件线，命令会直接拒绝写入，避免污染已有数据。
:::

### 方式 B：本地源码开发模式（`DB_AUTO_SEED=true`）

适合参与源码调试或二次开发前后端联调：

```bash
# 后端开启开发自动迁移与种子初始化（仅限本地开发，生产环境安全预检会强制阻断）
cd frontend && npm ci && npm run build && cd ..
APP_ENV=development DB_TYPE=sqlite DB_AUTO_MIGRATE=true DB_AUTO_SEED=true go run .
```

---

## 四端 SDK 端到端（E2E）自测命令

HexLM 内置独立测试终端服务 `internal/sdktest/cmd/testserver`，无需手工搭建 MySQL 或配置外部环境，即可在本地跑通全部密码学向量、会话重建、`Attest` 租约验签、认证拒绝帧、TLS Pinning、托管传输与签名更新端到端用例。

::: code-group

```bash [Go SDK（全平台）]
# 运行主后端测试与 Go SDK 完整单元/协议/客户端测试
go test ./...
(cd sdk/go && go test -v ./...)
```

```cmd [C++ SDK（Windows MSVC x64 & x86）]
:: 自动构建 hexlm.dll、hexlm_static.lib 与 hexlm-testserver.exe，并跑完单元测试 + 真实服务端 E2E
call sdk\cpp\build.cmd x64 release
call sdk\cpp\build.cmd x86 release
```

```cmd [C# SDK（.NET 8 x64 & .NET Framework 4.6.2 x86）]
:: 复用上述 C++ 编译出的 hexlm.dll 与 hexlm-testserver.exe，双运行时执行端到端测试并打包 NuGet
set SKIP_NATIVE=1
call sdk\csharp\build.cmd
```

```cmd [Python SDK（Python 3.10+ x64 & x86）]
:: 在全新虚拟环境中安装生成的 wheel，并对真实 hexlm-testserver 执行完整客户端 E2E
set SKIP_NATIVE=1
call sdk\python\build.cmd
```

:::

::: info 发布预检全套命令
在仓库根目录运行 `make release-preflight`（或依次执行前端构建/单测、`go test ./...`、`sdk/go` 测试、版本事实源同步测试与 `golangci-lint` 边界检查）即可完成全栈本地验收。
:::
