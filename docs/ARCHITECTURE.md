# HexLM 架构文档

本文档描述 HexLM 的整体架构、模块划分和部署形态。

## 架构概览

```text
Browser / Terminal SDK / Agent / Enterprise Admin / MCP Client
        |
        v
Go + Gin HTTP Service (IdleTimeout 180s)
        |
        +-- Embedded Vue console (admin / agent / org-portal / storefront)
        +-- Admin API (/api/v1/*, RBAC + Passkey/TOTP MFA)
        +-- Binary Terminal Protocol (POST /term) & Hosted Transfer (/api/xfer/:token)
        +-- Agent Portal API (/api/v1/agent/*) & Enterprise Portal API (/api/v1/org/*)
        +-- Public Storefront & Payment Callback APIs (/store/*, /api/store/*, /api/order/*, /pay/*)
        +-- Cloud Service API (/api/v1/cloud/*) & MCP Server (/mcp)
        +-- Health, Readiness (/ready), and System Docs
        |
        v
Database (SQLite WAL read/write split | MySQL | PostgreSQL)
  + SharedBackend (Redis with circuit breaker | O(1) LRU memory cache)
  + 19 Managed Background Schedulers (started after shared runtime init)
```

生产构建中，前端 `frontend/dist` 会通过根包 `main.go` 的 `go:embed` 声明嵌入 Go 服务。后端统一提供管理后台静态资源、API 路由、健康检查和系统文档入口。

## 核心目录

| 目录 | 说明 |
| --- | --- |
| `api/` | HTTP 处理器、接口文档元数据、公开/系统/云端/代理路由 |
| `assets/` | 后端运行资源（更新日志模板、IP 归属地库） |
| `cmd/` | 独立工具入口（如 `hexlm-codesign` 代码签名工具） |
| `config/` | 不可变快照配置加载、环境变量覆盖、安全预检 |
| `database/core/` | 数据库初始化、WAL 读写池分离、版本化迁移、缓存与运行核心 |
| `database/models/` | GORM 模型与角色权限矩阵定义 |
| `deploy/` | 部署脚本、Compose 编排、Nginx/Caddy 模板与环境示例 |
| `frontend/` | Vue 3 管理台、代理门户、企业门户与公开商城 |
| `internal/bootstrap/` | 启动顺序编排、路由注册与 19 个受管调度器生命周期 |
| `internal/middleware/` | 认证、RBAC 授权、限流、SQLite 写闸门、日志、安全响应头等中间件 |
| `internal/services/` | 核心业务服务（含软件线配置缓存与登录日志微批落盘） |
| `internal/termauth/`、`termserver/`、`termsession/`、`termops/`、`termkeys/` | 二进制终端协议（HPKE/Ed25519/AES-GCM）、会话存储与加密上下文缓存 |
| `internal/mcp/`、`storeguard/`、`delivery/`、`kit/` | MCP 服务、网店防刷、出站投递、共享后端（Redis 熔断 + O(1) LRU）与工具库 |
| `payment/` | 微信支付、支付宝与云购渠道适配 |
| `proto/`、`sdk/`、`scripts/` | 终端协议 Protobuf、Go/C++/C#/Python SDK 与发布辅助脚本 |

## 请求流与启动顺序

1. 启动序列（`main.go`）严格按顺序先初始化数据库、密钥、缓存/共享后端、队列与告警，再启动 19 个后台调度器（错峰延迟、分布式租约续期失败立即取消），最后监听 HTTP 服务。
2. HTTP 请求进入 Gin 服务后，按路由分组分发到管理端、二进制终端协议（`POST /term`）、托管直传、代理端、企业端、公开商城、MCP 或探针接口。
3. 中间件完成认证、RBAC 权限校验、限流、日志、安全头和异常恢复；终端热路径直接复用内存会话缓存的 `termcrypto.Session`、版本密钥与软件线配置，登录日志经 `login_log_batcher` 微批落盘。
4. 文件型 SQLite WAL 部署自动分离单写连接池与只读查询连接池，并发读不阻塞写事务。
5. 响应以二进制终端帧、JSON 或嵌入式静态资源返回。

## 部署形态

| 形态 | 说明 |
| --- | --- |
| Docker 镜像 + MySQL | 适合服务器或测试环境（默认带 Redis 必需模式） |
| Docker 镜像 + PostgreSQL | 适合 PostgreSQL 服务端数据库与 Redis 必需模式 |
| Docker 镜像 + 外部数据库 | `deploy/compose/docker-compose.external.yml`，连接托管 MySQL/PostgreSQL 与 Redis |
| 本地源码容器构建 + MySQL | 适合容器化验证源码改动 |
| Docker 镜像 + SQLite | 适合轻量单机部署（WAL 读写分离 + 内存缓存） |
| 本地源码容器构建 + SQLite | 适合轻量模式源码验证 |
| Go + Vite 本地开发 | 适合前后端联调 |

## 前端嵌入

`go:embed` 声明位于仓库根包的 `main.go` 中，因为 Go 的嵌入路径相对当前包解析。生产运行前需要先构建前端：

```bash
cd frontend
npm ci
npm run build
cd ..
go run .
```
