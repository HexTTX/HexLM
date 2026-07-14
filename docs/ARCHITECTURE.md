# HexLM 架构文档

本文档描述 HexLM 的整体架构、模块划分和部署形态。

## 架构概览

```text
Browser / Client / Agent
        |
        v
Go + Gin HTTP Service
        |
        +-- Embedded Vue admin console
        +-- Admin API
        +-- Client API
        +-- Agent API
        +-- Cloud service API
        +-- System docs and health endpoints
        |
        v
Database and runtime services
```

生产构建中，前端 `frontend/dist` 会通过根包 `main.go` 的 `go:embed` 声明嵌入 Go 服务。后端统一提供管理后台静态资源、API 路由、健康检查和系统文档入口。

## 核心目录

| 目录 | 说明 |
| --- | --- |
| `api/` | HTTP 处理器、接口文档元数据、系统接口 |
| `assets/` | 后端运行资源 |
| `config/` | 配置加载、环境变量覆盖、安全预检 |
| `database/core/` | 数据库初始化、缓存、安装流程、运行核心 |
| `database/models/` | GORM 模型 |
| `frontend/` | Vue 3 管理后台 |
| `internal/bootstrap/` | 启动流程与路由注册 |
| `internal/middleware/` | 认证、语言、日志、安全响应头等中间件 |
| `internal/services/` | 业务服务 |
| `internal/kit/` | 应用共享辅助代码 |
| `payment/` | 支付渠道适配 |

## 请求流

1. HTTP 请求进入 Gin 服务。
2. 路由注册层将请求分发到管理端、客户端、代理端、云服务或系统接口。
3. 中间件处理认证、语言、日志、安全头和异常恢复。
4. API handler 调用服务层和数据库模型。
5. 响应以 JSON 或嵌入式静态资源返回。

## 部署形态

| 形态 | 说明 |
| --- | --- |
| Docker 镜像 + MySQL | 适合服务器或测试环境 |
| Docker 镜像 + PostgreSQL | 适合 PostgreSQL 服务端数据库与 Redis 必需模式 |
| 本地源码容器构建 + MySQL | 适合容器化验证源码改动 |
| Docker 镜像 + SQLite | 适合轻量单机部署 |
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
