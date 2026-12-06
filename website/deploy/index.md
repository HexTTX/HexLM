---
title: 快速部署
description: 3 分钟通过 Docker Compose 启动 HexLM，对比 SQLite 轻量单机与 MySQL / PostgreSQL + Redis 生产模式，以及安全升级与回滚流程。
---

# 快速部署

HexLM 将 Vue 3 管理后台、公开商城、代理门户与企业门户静态编译后直接嵌入 Go 服务端二进制，通过 Docker Compose 可在 3 分钟内拉起完整实例。

## 部署模式选型

| 模式 | Compose 文件 | 适用场景 | 共享状态 |
| --- | --- | --- | --- |
| **SQLite 轻量单机** | `deploy/compose/docker-compose.sqlite.yml` | 1C1G / 2C2G 起步、个人或中小规模单节点，零外部数据库依赖 | 进程内 O(1) LRU 缓存（`REDIS_REQUIRED=false`） |
| **MySQL + Redis 生产版** | `deploy/compose/docker-compose.yml` | **推荐**，中高并发、持续写路径或计划多实例扩展 | 强制 Redis（`REDIS_REQUIRED=true`） |
| **PostgreSQL + Redis 生产版** | `deploy/compose/docker-compose.postgres.yml` | 偏好 PostgreSQL 生态的生产与多副本集群 | 强制 Redis（`REDIS_REQUIRED=true`） |
| **托管外部 DB + Redis** | `deploy/compose/docker-compose.external.yml` | 连接云托管 RDS / Aurora / 独立 Redis 集群 | 外部 Redis（`REDIS_REQUIRED=true`） |
| **本地源码容器构建** | `deploy/compose/docker-compose.local.yml` / `.sqlite.local.yml` | 二次开发或源码改动后的容器化验收 | 按所选拓扑决定 |

::: tip 推荐方式：交互式部署脚本
官方提供 `deploy/deploy.sh`，自动完成模式选择、生成或增量更新 `.env`（重跑时自动备份并保留既有密钥与数据库密码）、锁定发行镜像标签、在升级前执行 `dbmigrate` 迁移、配置 Nginx / Caddy 反代以及健康探活；升级失败时支持一行回滚。
:::

```bash
git clone https://github.com/HexTTX/HexLM.git hexlm
cd hexlm
bash deploy/deploy.sh

# 若升级后健康检查失败需要回退上一版本配置与镜像：
bash deploy/deploy.sh rollback
```

## 3 分钟 Docker Compose 手动启动

以下示例均默认拉取固定版本标签（例如 `ghcr.io/hexttx/hexlm:v3.8.3`），不依赖飘移的 `:latest` 标签。

::: code-group

```bash [SQLite 轻量单机（1C1G+）]
git clone https://github.com/HexTTX/HexLM.git hexlm
cd hexlm

cp deploy/env/.env.sqlite.example .env
# 建议修改 .env 中的 JWT_SECRET 与 HEXLM_PORT，确认 HEXLM_IMAGE 指向目标版本
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml logs -f hexlm
```

```bash [MySQL + Redis 生产模式（推荐）]
git clone https://github.com/HexTTX/HexLM.git hexlm
cd hexlm

cp deploy/env/.env.example .env
# 编辑 .env：填写强随机 JWT_SECRET、DB_PASSWORD、MYSQL_ROOT_PASSWORD、REDIS_PASSWORD
docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexlm
```

```bash [PostgreSQL + Redis 生产模式]
git clone https://github.com/HexTTX/HexLM.git hexlm
cd hexlm

cp deploy/env/.env.postgres.example .env
# 编辑 .env：填写强随机 JWT_SECRET、DB_PASSWORD、REDIS_PASSWORD
# Compose 内网默认 DB_SSL_MODE=disable；连接外部 PostgreSQL 请务必改为 require 或 verify-full
docker compose --env-file .env -f deploy/compose/docker-compose.postgres.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.postgres.yml logs -f hexlm
```

:::

## 启动后验证与访问入口

容器自带 `HEALTHCHECK`（每 30 秒探活 `/health`）与 `35s` 优雅停机宽限（覆盖后端 30s 在途请求与登录日志微批刷盘预算）。

| 入口 | 默认地址 | 说明 |
| --- | --- | --- |
| 首次安装 / 管理后台 | `http://127.0.0.1:8080/` | 未安装时引导至安装向导，完成后跳转 `/login` |
| 存活探针 | `http://127.0.0.1:8080/health` | 公开，最小字段返回进程存活状态 |
| 就绪探针 | `http://127.0.0.1:8080/ready` | 公开，同时校验数据库与 `REDIS_REQUIRED=true` 时的 Redis 连通性 |
| 企业组织门户 | `http://127.0.0.1:8080/org-portal` | 供企业管理员（`org_admin`）管理本企业席位与名单 |
| 内置接口文档 | `http://127.0.0.1:8080/docs/api` | 需管理员登录且具备 `admin:docs:read` 权限 |

::: warning 首次安装后请立即异地备份密钥文件
安装向导会自动生成服务端秘密文件 `hexlm-secrets.json`（容器内位于独立挂载卷 `/app/secrets`）。其中包含口令 pepper、静态加密密钥与卡号派生密钥，**必须与数据库分开备份、分开存放**。详见 [配置与密钥管理](/deploy/configuration)。
:::

## 反向代理关键要求（Nginx / Caddy）

生产环境请通过 Nginx（`deploy/nginx/hexlm.conf`）或 Caddy（`deploy/caddy/Caddyfile`）终结 TLS，并将 HexLM 监听绑定到 `127.0.0.1`：

1. **长连接保活对齐 `180s`**：HexLM 服务端 `IdleTimeout` 为 `180s`（覆盖默认 `120s` 终端心跳周期）。Nginx 须设置 `keepalive_timeout 180s`、`upstream keepalive 32` 与 `proxy_http_version 1.1`；Caddy 须配置 `transport http { keepalive 180s }`。否则终端每次心跳都会重新握手 TLS，带宽放大 **16.5 倍**。
2. **禁止压缩敏感订单响应**：`/api/order/*` 返回兑换卡密，Caddy 模板通过 `@compressible not path /api/order/*` 排除，Nginx 模板在 `location ^~ /api/order/` 显式设置 `gzip off`，避免 BREACH 侧信道风险。
3. **可信代理白名单**：仅当 `SERVER_PROXY_MODE=nginx|caddy` 且 `SERVER_TRUSTED_PROXIES` 明确指向本机回环 / Docker 网关时才信任 `X-Forwarded-For`；**切勿**将 `0.0.0.0/0` 写入可信代理列表。
4. **请求体与边缘限流**：`/term` 代理请求体上限 `16 MB`、托管直传 `/api/xfer/` 上限 `10 MB`、支付回调 `/pay/notify/` 上限 `1 MB`；公开与终端路径受代理每 IP 限流保护，管理 API `/api/v1/*` 由后台认证与应用内限流守护。

## 生产版本升级流程

生产 Compose 模板默认设置 `DB_AUTO_MIGRATE=false`。升级镜像前请先备份数据库，再通过 `migration` profile 执行版本化迁移：

```bash
# 1. 将 .env 中的 HEXLM_IMAGE 修改为目标发行标签（例如 ghcr.io/hexttx/hexlm:v3.8.3）
docker compose --env-file .env -f deploy/compose/docker-compose.yml pull

# 2. 先预检待执行的版本化 SQL 迁移，再正式迁移
docker compose --env-file .env -f deploy/compose/docker-compose.yml --profile migration run --rm dbmigrate --check
docker compose --env-file .env -f deploy/compose/docker-compose.yml --profile migration run --rm dbmigrate

# 3. 滚动重建并观察启动自检日志
docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexlm
```

SQLite 部署只需将 `-f` 参数替换为 `deploy/compose/docker-compose.sqlite.yml`，并在执行迁移前使用 `sqlite3 data/hexlm.db ".backup '...'"` 或停容器冷备。

## 下一步

- 了解全部环境变量、密钥备份与最新安全开关：[配置与密钥管理](/deploy/configuration)
- 在一台 2C4G 服务器上同时安全隔离运行生产实例与公开 Demo：[2C4G 生产 + Demo 双容器隔离部署](/deploy/dual-instance)
- 核对不同规格云主机的真实压测水位与扩容红线：[单机容量边界与扩容](/deploy/capacity)
