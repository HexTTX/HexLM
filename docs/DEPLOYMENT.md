# HexLM 部署文档

本文档说明 HexLM 的部署模式、启动命令和升级流程。

## 部署模式概览

| 模式 | 文件 | 适用场景 |
| --- | --- | --- |
| Docker 镜像部署 | `deploy/compose/docker-compose.yml` | 服务器或测试环境，直接使用预构建镜像 |
| 本地源码容器构建 | `deploy/compose/docker-compose.local.yml` | 本地改代码后做完整容器验证 |
| SQLite 轻量部署 | `deploy/compose/docker-compose.sqlite.yml` | 单机轻量部署，不依赖外部 MySQL 服务 |
| SQLite 本地源码构建 | `deploy/compose/docker-compose.sqlite.local.yml` | 本地改代码后验证 SQLite 轻量模式 |
| 本地开发 | `go run .` + `npm run dev` | 前后端联调与调试 |

## 交互式部署

```bash
git clone <repository-url> hexlm
cd hexlm
bash deploy/deploy.sh
```

脚本会选择部署模式、生成 `.env`、写入运行密钥并启动对应的 Compose 编排。

## Docker 镜像部署

```bash
cp deploy/env/.env.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexlm
```

## 本地源码容器构建

```bash
cp deploy/env/.env.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml up -d --build
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml logs -f hexlm
```

## SQLite 轻量部署

```bash
cp deploy/env/.env.sqlite.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml logs -f hexlm
```

## SQLite 本地源码构建

```bash
cp deploy/env/.env.sqlite.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.local.yml up -d --build
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.local.yml logs -f hexlm
```

## 访问入口

| 入口 | 地址 |
| --- | --- |
| 管理后台 | `http://localhost:8080/admin/` |
| 健康检查 | `http://localhost:8080/health` |
| 接口文档 | `http://localhost:8080/docs/api` |

## 升级

镜像部署升级：

```bash
docker compose --env-file .env -f deploy/compose/docker-compose.yml pull
docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexlm
```

源码构建部署升级：

```bash
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml up -d --build
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml logs -f hexlm
```

升级前建议备份数据库和运行配置。不要在未确认备份可用前删除命名卷或运行态数据目录。

如果目标版本包含 `database/core/migrations` 下的新增 SQL 迁移，先在目标数据库上执行：

```bash
go run ./internal/tools/dbmigrate -check
go run ./internal/tools/dbmigrate
```

`000002_unique_order_payment_no.sql` 会为非空 `orders.payment_no` 增加唯一约束；若历史库存在重复支付流水号，需要先清理重复数据后再迁移。
