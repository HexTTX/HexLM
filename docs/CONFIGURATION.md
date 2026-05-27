# HexLM 配置说明

本文档说明 HexLM 的配置来源、常用环境变量和运行配置文件。

## 配置来源

HexLM 常见配置来源包括：

1. Docker Compose 使用的 `.env`。
2. 后端运行配置文件，例如 `deploy/config/config.example.yaml` 复制后的实际配置。
3. 管理后台保存到数据库中的系统设置。
4. 程序运行时生成或维护的状态。

## 配置文件

| 文件 | 用途 |
| --- | --- |
| `deploy/config/config.example.yaml` | 后端运行配置示例 |
| `deploy/env/.env.example` | MySQL 部署环境变量示例 |
| `deploy/env/.env.sqlite.example` | SQLite 部署环境变量示例 |
| `deploy/compose/docker-compose.yml` | Docker 镜像 + MySQL 部署 |
| `deploy/compose/docker-compose.local.yml` | 本地源码构建 + MySQL 部署 |
| `deploy/compose/docker-compose.sqlite.yml` | Docker 镜像 + SQLite 部署 |
| `deploy/compose/docker-compose.sqlite.local.yml` | 本地源码构建 + SQLite 部署 |

## 常用环境变量

| 变量 | 说明 |
| --- | --- |
| `BIND_HOST` | Docker Compose 端口绑定地址 |
| `HEXLM_PORT` | Docker Compose 暴露的 HTTP 端口 |
| `HEXLM_IMAGE` | 镜像部署使用的 Docker 镜像 |
| `CONFIG_PATH` | 后端运行配置文件路径 |
| `GIN_MODE` | Gin 运行模式 |
| `APP_ENV` | 应用运行环境 |
| `SERVER_HOST` | 容器或进程内部的 HTTP 监听地址 |
| `SERVER_PORT` | 容器或进程内部的 HTTP 监听端口 |
| `LOG_LEVEL` | 日志级别 |
| `TZ` | 时区 |

## 数据库配置

| 变量 | 说明 |
| --- | --- |
| `DB_TYPE` | 数据库类型，`mysql` 或 `sqlite` |
| `DB_HOST` | MySQL 主机 |
| `DB_PORT` | MySQL 端口 |
| `DB_USERNAME` | MySQL 应用用户 |
| `DB_PASSWORD` | MySQL 应用密码 |
| `DB_NAME` | 数据库名称 |
| `DB_CHARSET` | 数据库字符集 |
| `DB_AUTO_MIGRATE` | 启动时是否自动迁移表结构 |
| `DB_AUTO_SEED` | 启动时是否自动写入种子数据 |

## 密钥配置

| 变量 | 说明 |
| --- | --- |
| `JWT_SECRET` | JWT 签名密钥 |
| `HEXLM_MASTER_SALT` | 敏感运行逻辑使用的主盐值 |

生产部署应使用足够长的随机密钥。交互式部署脚本会自动生成密钥并写入 `.env`。

## 安全预检

生产环境启动时会检查关键安全配置。若预检失败，应优先修正配置，而不是绕过检查。只有在明确理解风险时才使用安全预检绕过变量。

