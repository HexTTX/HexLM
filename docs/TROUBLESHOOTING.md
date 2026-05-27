# HexLM 故障排查

本文档收集 HexLM 常见部署和运行问题的检查方法。

## 查看服务状态

```bash
docker compose --env-file .env -f deploy/compose/docker-compose.yml ps
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexmlm
```

SQLite 模式请替换为对应 Compose 文件：

```bash
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml logs -f hexmlm
```

## 端口无法访问

检查项：

- `.env` 中的 `HEXLM_PORT` 是否为预期端口。
- `BIND_HOST` 是否符合访问方式。
- 服务器防火墙或云安全组是否放行端口。
- Compose 服务是否已经启动并处于 healthy 或 running 状态。

## 数据库连接失败

检查项：

- `.env` 中数据库变量是否和所选 Compose 文件匹配。
- MySQL 容器是否已经启动。
- 应用日志中是否存在认证失败、网络失败或迁移失败。
- 切换 MySQL 与 SQLite 模式前是否替换了对应的 `.env` 示例。

## 前端页面空白或资源 404

本地直接运行后端前，先构建前端：

```bash
cd frontend
npm ci
npm run build
cd ..
go run .
```

如果使用容器构建，确认 Dockerfile 或 Compose 构建日志中前端构建成功。

## 构建检查

```bash
cd frontend
npm run build
npm run test -- --run

cd ..
go test ./...
go build .
```

## 常见建议

- 修改部署模式后重新生成或检查 `.env`。
- 升级前备份数据库。
- 不要在未确认备份前删除 Compose 命名卷。
- 生产环境优先修复安全预检问题，不要默认绕过。

