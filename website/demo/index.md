---
title: 在线演示与评估沙箱
description: 使用公开只读体验账号登录 demo.hexlm.org 浏览 HexLM 完整控制台，或在本地 1 分钟用 Docker 拉起带示例数据的测试沙箱并运行四端 SDK E2E 测试。
---

# 在线演示与评估沙箱

无需部署服务器，使用下方公开体验账号即可立即进入官方演示控制台，浏览真实数据驱动的仪表盘、多态授权身份、卡密批次、商城订单与 50 个交互式接口文档。

<DemoCredentialsCard />

## 演示站预置场景一览

登录 `https://demo.hexlm.org/login` 后，你将看到一套开箱即用的商业软件授权与运营数据集：

| 模块 | 预置数据 | 可直接体验的内容 |
| --- | --- | --- |
| **数据概况** | 7 天全国/海外仿真流量 + 2 条软件线 | 中国地区热力图、Top 10 区域排行、24H/7D 多维请求曲线与用户状态分布 |
| **应用与版本** | `绘图工坊`（按时计费）/ `译文助手`（点卡计费） | 2 条典型商业软件线、4 个版本配置与多种认证方式开关 |
| **用户档案** | 18 个多态终端身份 | 硬锁（`HK-3A7F-*`）、账号密码与卡密用户混合视图，含有效/试用/暂停/人工冻结/过期状态 |
| **卡密与批次** | 16 个多来源卡密批次 | 试用发放、自助商城与游商批发批次，直观查看未兑/已兑/吊销/过期计数 |
| **营销商城与订单** | 14 条全流程订单 + 示范游商 | 月卡/周卡/点卡/永久套餐履约状态与三级游商批发流转 |
| **开发文档** | 50 个终端与管理接口 | 内置 `/term` 协议文档、常见错误码排查建议与可复制 JSON 示例 |

## 公开沙箱使用须知

::: info 安全与复位规则
1. **只读体验角色（`readonly_ops`）**：公开账号开放全站全部业务与诊断模块浏览权限，默认禁止新建、修改或删除数据；边缘层同时拦截修改体验账号密码及绑定 MFA 的请求，确保所有访客随时可用。
2. **每 6 小时自动复位**：沙箱在每日 `00:00 / 06:00 / 12:00 / 18:00`（UTC+8）自动从干净快照还原并刷新时间轴，保持演示图表常新。
3. **请勿录入任何敏感信息**：公开演示站供全网访客共享，切勿输入真实商户密钥、私钥或个人隐私数据。
4. **需要完整写入与联调体验？** 请按下方步骤 1 分钟在本地 Docker 启动独立实例并注入官方种子数据，自由测试发卡、改配、支付回调与 SDK 联调。
:::

---

## 本地 1 分钟 Docker 评估（含官方演示数据）

如果你希望在本地无限制体验新建应用、签发测试卡、配置代码签名与跑通四端 SDK 终端协议，推荐用 SQLite 轻量模板快速拉起实例并运行 `-seed-demo`：

```bash
# 1. 拉取仓库并用 SQLite 轻量模板快速启动
git clone https://github.com/HexTTX/HexLM.git hexlm
cd hexlm
cp deploy/env/.env.sqlite.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml up -d

# 2. 浏览器访问 http://127.0.0.1:8080/install 完成 30 秒初始化向导
# 3. 向已安装的空库一键注入示例软件线、版本、身份、卡批次与订单
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml exec \
  -e HEXLM_DEMO_AGENT_PASSWORD="DemoAgent#2026" \
  hexlm /app/hexlm -seed-demo
```

::: tip `devseed` 安全保护
`hexlm -seed-demo` 仅在已完成安装且尚未创建任何软件线的开发/测试库上执行；如果库里已经存在业务软件线，命令会直接拒绝写入，避免污染已有数据。
:::

### 本地源码开发联调（`DB_AUTO_SEED=true`）

```bash
cd frontend && npm ci && npm run build && cd ..
APP_ENV=development DB_TYPE=sqlite DB_AUTO_MIGRATE=true DB_AUTO_SEED=true go run .
```

---

## 四端 SDK 端到端（E2E）自测命令

HexLM 内置独立测试终端服务 `internal/sdktest/cmd/testserver`，无需搭建外部数据库即可在本地验证全部密码学向量、会话重建、`Attest` 租约验签、认证拒绝帧、TLS Pinning、托管传输与签名更新端到端用例：

::: code-group

```bash [Go SDK（全平台）]
go test ./...
(cd sdk/go && go test -v ./...)
```

```cmd [C++ SDK（Windows MSVC x64 & x86）]
call sdk\cpp\build.cmd x64 release
call sdk\cpp\build.cmd x86 release
```

```cmd [C# SDK（.NET 8 x64 & .NET Framework 4.6.2 x86）]
set SKIP_NATIVE=1
call sdk\csharp\build.cmd
```

```cmd [Python SDK（Python 3.10+ x64 & x86）]
set SKIP_NATIVE=1
call sdk\python\build.cmd
```

:::
