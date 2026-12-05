<p align="center">
  <img src="frontend/public/HexLM.svg" alt="HexLM" width="128">
</p>

<p align="center">
  <a href="README.md">English</a> | <b>中文</b>
</p>

<h1 align="center">HexLM</h1>

<p align="center">
  <b>面向商业软件的自托管授权、激活、交易与客户端云服务平台。</b>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/Gin-1.11-00ACD7?style=for-the-badge" alt="Gin">
  <img src="https://img.shields.io/badge/Vue-3-42B883?style=for-the-badge&logo=vue.js&logoColor=white" alt="Vue">
  <img src="https://img.shields.io/badge/Vite-7-646CFF?style=for-the-badge&logo=vite&logoColor=white" alt="Vite">
  <img src="https://img.shields.io/badge/DB-MySQL%20%7C%20PostgreSQL%20%7C%20SQLite-336791?style=for-the-badge" alt="Database">
  <img src="https://img.shields.io/badge/Docker-Ready-2496ED?style=for-the-badge&logo=docker&logoColor=white" alt="Docker">
</p>

**HexLM 帮助软件团队用一套统一后端运营授权与客户端服务。** 它覆盖软件线、终端用户身份与权益、兑换卡、代理分销、订单支付、版本分发、云函数、推送、存储和操作审计。

项目可以使用完整的 **MySQL** 或 **PostgreSQL** 部署形态，也可以使用 **SQLite** 作为轻量单机部署。Vue 管理后台在生产环境中由 Go 服务统一承载，因此可以作为紧凑的单服务或容器栈发布。

<table>
<tr><td width="210"><b>授权运营</b></td><td>管理软件线、终端用户身份（账号、一卡通、硬件狗与第三方登录）、按日历计时或按点数计的权益、兑换卡批次、会话和版本发布。</td></tr>
<tr><td><b>交易流程</b></td><td>运营商品、订单、支付通道、退款、促销、代理批发单和销售链佣金结算。</td></tr>
<tr><td><b>客户端云服务</b></td><td>通过加密二进制终端协议（<code>POST /term</code>）及 Go/C++/C#/Python SDK 提供客户端认证、心跳、权益校验、云变量、云函数、推送与数据托管服务，并在后台按软件线统一管理。</td></tr>
<tr><td><b>可视化管理后台</b></td><td>内置 Vue 控制台，支持细粒度角色权限（<code>super_admin</code> / <code>admin</code> / <code>auditor</code> / <code>readonly_ops</code>）、Passkey/TOTP 双因素认证、企业组织门户（<code>/org-portal</code>）、MCP 服务（<code>/mcp</code>）、审计查看和运行状态监控。</td></tr>
<tr><td><b>灵活部署</b></td><td>支持 Docker 镜像、本地源码容器构建、SQLite 轻量模式，以及 Go + Vite 本地开发。</td></tr>
</table>

---

## 目录

- [快速开始](#快速开始)
- [完整文档](#完整文档)
- [升级与本地开发](#升级与本地开发)
- [环境配置](#环境配置)
- [对外接口](#对外接口)
- [管理后台](#管理后台)
- [核心能力](#核心能力)
- [目录结构](#目录结构)
- [开源协议](#开源协议)

---

## 快速开始

> 详细部署说明请参考：[DEPLOYMENT.md](docs/DEPLOYMENT.md)

### 交互式部署

```bash
git clone <repository-url> hexlm
cd hexlm
bash deploy/deploy.sh
```

交互式脚本会生成或增量更新 `.env`（重跑时自动备份并保留既有密钥）、锁定版本镜像标签、在升级前执行 `dbmigrate` 迁移、启动编排并校验健康状态，同时支持 `bash deploy/deploy.sh rollback` 回滚。

### 部署模式总览

| 模式 | 文件 | 适用场景 |
| --- | --- | --- |
| Docker 镜像部署 | `deploy/compose/docker-compose.yml` | **推荐**，服务器或测试环境，直接使用预构建镜像 |
| PostgreSQL Docker 镜像部署 | `deploy/compose/docker-compose.postgres.yml` | PostgreSQL 服务端数据库与 Redis |
| 外部数据库部署 | `deploy/compose/docker-compose.external.yml` | 连接托管外部 MySQL/PostgreSQL 与 Redis |
| 本地源码容器构建 | `deploy/compose/docker-compose.local.yml` | 本地改代码后做完整容器验证 |
| SQLite 轻量部署 | `deploy/compose/docker-compose.sqlite.yml` | 单机轻量部署，不依赖外部 MySQL 服务 |
| SQLite 本地源码构建 | `deploy/compose/docker-compose.sqlite.local.yml` | 本地改代码后验证 SQLite 轻量模式 |
| 本地开发 | `go run .` + `npm run dev` | 前后端联调与调试 |

### 部署命令速查

标准镜像版：

```bash
cp deploy/env/.env.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexlm
```

标准本地构建版：

```bash
cp deploy/env/.env.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml up -d --build
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml logs -f hexlm
```

SQLite 镜像版：

```bash
cp deploy/env/.env.sqlite.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml logs -f hexlm
```

SQLite 本地构建版：

```bash
cp deploy/env/.env.sqlite.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.local.yml up -d --build
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.local.yml logs -f hexlm
```

启动后访问：

- 管理后台：`http://localhost:8080/`（自动跳转 `/login`）
- 健康检查：`http://localhost:8080/health`
- 就绪检查：`http://localhost:8080/ready`

---

## 完整文档

| 文档 | 说明 | 路径 |
| --- | --- | --- |
| [English README](README.md) | 英文项目介绍、部署和后台功能概览 | `README.md` |
| [API 文档](docs/API.md) | 对外接口分类、入口和响应约定 | `docs/API.md` |
| [部署文档](docs/DEPLOYMENT.md) | 部署模式、启动命令和升级说明 | `docs/DEPLOYMENT.md` |
| [发布检查清单](docs/RELEASE.md) | 发布前检查命令、版本事实源和人工门禁 | `docs/RELEASE.md` |
| [配置文档](docs/CONFIGURATION.md) | 配置文件、环境变量和运行设置 | `docs/CONFIGURATION.md` |
| [日常能力评估](docs/CAPACITY_ASSESSMENT.md) | 八维六字项目日常能力模型与机型容量测算 | `docs/CAPACITY_ASSESSMENT.md` |
| [架构文档](docs/ARCHITECTURE.md) | 系统模块、存储布局和后台嵌入模型 | `docs/ARCHITECTURE.md` |
| [故障排查](docs/TROUBLESHOOTING.md) | 常见部署与运行检查 | `docs/TROUBLESHOOTING.md` |
| [贡献指南](docs/CONTRIBUTING.md) | 开发流程、测试和 PR 要求 | `docs/CONTRIBUTING.md` |
| [更新日志](docs/CHANGELOG.md) | 版本记录和重要变更 | `docs/CHANGELOG.md` |

---

## 升级与本地开发

升级镜像部署（或直接重跑 `bash deploy/deploy.sh`，自动保留密钥、执行迁移并支持回滚）：

```bash
# 1. 将 .env 中的 HEXLM_IMAGE 更新为目标版本标签（例如 v3.8.3）
docker compose --env-file .env -f deploy/compose/docker-compose.yml pull
# 2. 生产默认关闭 DB_AUTO_MIGRATE，启动新版本前须先执行版本化迁移
docker compose --env-file .env -f deploy/compose/docker-compose.yml --profile migration run --rm dbmigrate
# 3. 重建并观察容器启动
docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexlm
```

后端与嵌入式前端运行：

```bash
go mod download
cd frontend
npm ci
npm run build
cd ..
go run .
```

前端开发服务：

```bash
cd frontend
npm ci
npm run dev
```

构建检查：

```bash
make release-preflight
```

手动等价命令：

```bash
cd frontend
npm run build
npm run test -- --run --maxWorkers=1 --no-file-parallelism

cd ..
go test ./...
(cd sdk/go && go test ./...)
go test ./api -run TestReleaseFactsStayInSync -count=1
golangci-lint run --enable-only depguard ./api/...
git diff --check
```

---

## 环境配置

主要配置参考：

| 文件 | 用途 |
| --- | --- |
| `deploy/config/config.example.yaml` | 后端运行配置示例 |
| `deploy/env/.env.example` | MySQL 部署环境变量示例 |
| `deploy/env/.env.postgres.example` | PostgreSQL 部署环境变量示例 |
| `deploy/env/.env.sqlite.example` | SQLite 部署环境变量示例 |
| `deploy/env/.env.external.example` | 外部数据库与 Redis 部署环境变量示例 |
| `deploy/compose/docker-compose.yml` | Docker 镜像 + MySQL 部署 |
| `deploy/compose/docker-compose.postgres.yml` | Docker 镜像 + PostgreSQL 部署 |
| `deploy/compose/docker-compose.external.yml` | Docker 镜像 + 外部数据库与 Redis |
| `deploy/compose/docker-compose.local.yml` | 本地源码构建 + MySQL 部署 |
| `deploy/compose/docker-compose.sqlite.yml` | Docker 镜像 + SQLite 部署 |
| `deploy/compose/docker-compose.sqlite.local.yml` | 本地源码构建 + SQLite 部署 |

常用环境变量：

| 变量 | 说明 |
| --- | --- |
| `BIND_HOST` | Docker Compose 端口绑定地址 |
| `HEXLM_PORT` | Docker Compose 暴露的 HTTP 端口 |
| `HEXLM_IMAGE` | 镜像部署使用的 Docker 镜像 |
| `CONFIG_PATH` | 后端运行配置文件路径 |
| `APP_ENV` | 运行环境，例如 `production` |
| `SERVER_HOST` | 容器或进程内部的 HTTP 监听地址 |
| `SERVER_PORT` | 容器或进程内部的 HTTP 监听端口 |
| `DB_TYPE` | 数据库类型，`mysql`、`postgres` / `postgresql`、`sqlite` 或 `auto`；类型名会自动忽略大小写和首尾空格 |
| `DB_HOST` | MySQL 或 PostgreSQL 地址 |
| `DB_PORT` | MySQL 或 PostgreSQL 端口 |
| `DB_USERNAME` | MySQL 或 PostgreSQL 应用用户 |
| `DB_PASSWORD` | MySQL 或 PostgreSQL 应用密码 |
| `DB_NAME` | 数据库名称 |
| `JWT_SECRET` | 可选 JWT 签名密钥 |
| `HEXLM_SECRETS_FILE` | 安装时生成的服务端秘密文件，须跟数据库分开备份 |

---

## 对外接口

HexLM 为管理后台、代理端、公开商店页提供后端接口，并通过加密二进制终端协议（`POST /term`）服务客户端应用。主要接口组包括：

| 区域 | 能力 |
| --- | --- |
| 管理端 | 仪表盘、软件线、终端用户、卡批次、订单、支付、代理、审计日志、系统设置 |
| 终端 | 加密二进制终端协议（`POST /term`），覆盖认证、心跳、授权、交易与云端运行调用 |
| 代理端 | 代理账号、批发单、客户与卡批次视图、佣金结算、取卡号记录 |
| 企业端 | 企业组织门户（`/org-portal`）、席位池管理、共享凭据、OIDC 成员登录 |
| 云服务 | 云配置、云函数、推送消息、存储与遥测 |
| 系统 | 健康与就绪检查、更新日志、接口指南、OpenAPI 元数据、MCP 服务（`/mcp`）、运行诊断 |

---

## 管理后台

管理后台基于 Vue 3 和 Vite 构建，生产构建中由 Go 后端统一提供访问。

| 区域 | 能力 |
| --- | --- |
| 仪表盘 | 总览、趋势面板、运行状态 |
| 应用 | 应用设置、版本、公告 |
| 用户档案 | 身份、凭据、权益、会话、人工冻结、数据导出 |
| 卡密管理 | 卡批次、发试用卡、按卡号查找、吊销 |
| 商店 | 商品、订单、支付通道、促销 |
| 代理 | 代理账号、批发单、佣金结算、审计 |
| 云服务 | 云配置、云函数、推送、存储 |
| 系统 | 运行状态、更新日志、通知、接口文档 |

---

## 核心能力

### 应用与授权生命周期

HexLM 将每个软件产品建模为一条软件线。每条线有自己的登录方式、计费方式、设备与会话策略、注册设置、版本记录和经营开关。

### 身份、权益与兑换卡

每条线有自己的终端用户身份。身份用账号、一卡通卡号、硬件狗或第三方账号登录，持有一份权益：按日历计时（最高到永久档），或者一个点数余额。卡号从不入库，只存哈希；卡号只在发卡当次显示一次，之后只能在买家订单页重新派生。免费试用卡按线设上限，付费卡来自商城订单或代理批发。

### 交易与代理运营

HexLM 包含商品、订单、支付通道、退款处理、促销、代理账号、代理批发单和销售链佣金结算。

### 云端运行服务

云配置、云函数、推送消息和存储在后台按线管理，客户端应用通过 `/term` 终端协议按需调用。

### 单服务部署

前端可以构建为静态资源并嵌入 Go 后端，使系统可以以紧凑的服务或容器镜像发布。

---

## 目录结构

```text
HexLM/
|- main.go                     # 根目录服务入口，并嵌入生产前端 frontend/dist
|- Dockerfile                  # 多阶段生产镜像构建
|- Makefile                    # 常用开发和构建命令
|- api/                        # HTTP 处理器与接口文档
|- assets/                     # 后端运行资源
|- cmd/                        # 独立命令行工具（hexlm-codesign）
|- config/                     # 配置加载
|- database/                   # 数据库核心、版本化迁移与 GORM 模型
|- deploy/                     # 部署脚本、Compose 文件、反代模板和示例配置
|- docs/                       # 公开项目文档
|- frontend/                   # Vue 3 管理台、代理门户、企业门户与公开商城
|- internal/                   # 启动、中间件、服务、终端协议、MCP 与 dbmigrate 工具
|- payment/                    # 支付适配
|- proto/                      # 终端协议 Protobuf 定义
|- scripts/                    # 发布说明生成与辅助脚本
`- sdk/                        # Go、C++、C#、Python 客户端 SDK 与协议测试向量
```

---

## 开源协议

Apache License 2.0

---

## 社区与链接

- [LINUX DO](https://linux.do/) · [NodeSeek](https://nodeseek.com/) · [V2EX](https://v2ex.com/) · [明经通道](https://mjtd.com/) · [吾爱破解](https://52pojie.cn/) · [吾爱汇编](https://52hb.com/) · [PYG](https://chinapyg.com/)
