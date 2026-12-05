---
name: 部署问题
about: Docker、数据库、配置、启动失败、反向代理等部署问题
title: "[Deploy] "
labels: "type/deploy"
---

不要上传完整 `.env`、`config.yaml`、数据库备份或任何包含密码、Token 的文件。

## 提交前确认

- [ ] 我已打码所有密码、Token、Cookie、API Key 和数据库连接信息。
- [ ] 我已贴出关键错误日志，而不是只描述“启动不了”。

## 部署方式

- [ ] Docker SQLite
- [ ] Docker MySQL
- [ ] Docker PostgreSQL
- [ ] 外置数据库 (docker-compose.external.yml)
- [ ] 源码运行
- [ ] 其他：

## 环境信息

- 操作系统：
- Docker 版本：
- Compose 版本：
- 数据库：
- HexLM 版本或 commit：

## 执行的命令

```shell
# 例如：
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml up -d
```

## 关键日志

请只贴关键错误段，并打码敏感信息。

```text

```

## 期望结果

说明预期的启动、迁移或访问结果。
