# HexLM 部署文档

本文档说明 HexLM 的部署模式、启动命令和升级流程。

## 部署模式概览

| 模式 | 文件 | 适用场景 |
| --- | --- | --- |
| Docker 镜像部署 | `deploy/compose/docker-compose.yml` | 服务器或测试环境，直接使用预构建镜像 |
| PostgreSQL Docker 镜像部署 | `deploy/compose/docker-compose.postgres.yml` | PostgreSQL 服务端数据库与 Redis 必需模式 |
| 外部数据库部署 | `deploy/compose/docker-compose.external.yml` | 独立托管 MySQL/PostgreSQL 与 Redis |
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

脚本会选择部署模式、生成或增量更新 `.env`、使用固定版本镜像标签（默认对齐当前发行版本而非 `:latest`）并启动对应的 Compose 编排。再次运行 `bash deploy/deploy.sh` 时会自动备份旧 `.env`、保留既有 `JWT_SECRET` 与数据库/Redis 密码，并在已安装实例上先执行 `dbmigrate` 迁移再更新容器；若升级后健康检查失败或需回退，可执行 `bash deploy/deploy.sh rollback` 恢复上次配置与镜像。

## Docker 镜像部署

MySQL Compose 默认启动 Redis，并通过 `REDIS_REQUIRED=true` 让生产预检在 Redis 不可用时阻止启动。Redis 承担全部跨实例状态：终端会话与席位、去重与防重放、限流桶、来源闸与失败计数、一次性票据、后台登录的验证码与锁定、JWT 黑名单，以及云端函数的临时凭证（加密存放）。开了 Redis 时部署形态缺省为多实例（`deployment.shape: multi`），Redis 断了只报暂时不可用、不会切到内存；只有明写 `single` 的单机才在等满 `breaker_wait_seconds` 后切内存。Redis 请保持 `maxmemory-policy noeviction`：按最近最少用淘汰会悄悄挤掉防重放记录与锁定。

```bash
cp deploy/env/.env.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexlm
```

## 本地源码容器构建

本地 MySQL Compose 与镜像部署一致，也会启动 Redis，便于在接近生产的缓存拓扑下验证登录、心跳和限流链路。

```bash
cp deploy/env/.env.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml up -d --build
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml logs -f hexlm
```

## PostgreSQL Docker 镜像部署

PostgreSQL Compose 与 MySQL 服务端部署一样要求 Redis 可用。Compose 网络内的 PostgreSQL 默认不启用 TLS，因此样例设置 `DB_SSL_MODE=disable`；连接外部 PostgreSQL 时必须改为 `require` 或 `verify-full`，并配置相应证书与服务端校验。

```bash
cp deploy/env/.env.postgres.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.postgres.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.postgres.yml logs -f hexlm
```

## SQLite 轻量部署

SQLite 轻量部署仍默认使用进程内缓存，`.env.sqlite.example` 显式设置 `REDIS_REQUIRED=false`。这适合单实例低并发场景；当需要多实例、跨机器一致性或持续高在线时，应迁移到 MySQL 或 PostgreSQL Compose 并启用 Redis 必需模式。

SQLite 轻量部署的环境示例将 `QUEUE_WORKERS` 设为 `1`，让告警、Webhook 和登录日志等后台任务不与请求路径争抢单核 CPU。需要更高后台吞吐时，可按实际 CPU 核数提高该值。

生产 Compose 示例默认关闭 `DB_AUTO_MIGRATE`。首次安装仍会创建初始表结构；已安装实例升级前必须先备份，并通过 `migration` profile 执行版本化迁移。

```bash
cp deploy/env/.env.sqlite.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml logs -f hexlm
```

### Nginx/Caddy/直连

`deploy/deploy.sh` 会询问代理模式，默认 `auto`：优先选择已安装并由 systemd 管理的 Nginx；其次选择带 `http.handlers.rate_limit` 模块、且由 systemd 管理的 Caddy。脚本会在配置校验后启动或重载选中的服务；两者均不可用、缺少权限或校验失败时，输出警告并回退直连。反代模式会把 HexLM 容器端口仅绑定到本机，自动写入受管配置。

- **Nginx**：使用 [模板](../deploy/nginx/hexlm.conf)，每 IP 最多 10 个并发连接；公开、终端协议（`POST /term`）、托管直传（`/api/xfer/`）、第三方 OAuth 回调（`/api/oauth/callback/`）、认证、安装、商城、支付回调和健康检查接口共享每秒 20 次、突发 40 次的请求限制；注册在 `/term` 里走，没有单独的代理限流。托管直传的请求体上限是 10 MB，与应用允许的最大单文件一致；终端帧的请求体上限是 16 MB，与 `terminal_protocol.size_cap_bytes` 允许的最大值一致，实际上限由应用按配置判断。`/api/v1/*` 不受代理通用请求限流，仍由管理员认证和应用内端点限流保护。填写域名时，脚本会通过 Certbot 申请和续期证书。
- **Caddy**：使用 [模板](../deploy/caddy/Caddyfile)，要求 Caddy 已编译 `mholt/caddy-ratelimit`；其公开路径限流边界与 Nginx 一致，`/api/v1/*` 不受代理通用请求限流。填写域名时由 Caddy 自动申请证书。
- 新增公开路由时，必须同步更新两份代理模板的路径白名单及 `deploy` 模板测试；不要将管理 API 加入该低阈值来源 IP 桶。
- **直连**：应用不信任任何转发头，仅使用 TCP 对端 IP；部署者应使用防火墙、云 WAF 或上游清洗服务承担网络层防护。

反代模板只在边缘层压缩可压缩的文本响应：Caddy 通过 `@compressible not path /api/order/*` + `encode @compressible zstd gzip` 协商，Nginx 通过显式 MIME 白名单启用 gzip 并在 `location ^~ /api/order/` 显式设置 `gzip off`。包含兑换卡密的订单接口、图片、字体、压缩包、PDF、下载文件和加密载荷不会被模板主动压缩；直接 Go 部署保持未压缩，直到单独批准带缓冲/流式边界的应用层方案。完整 MIME、缓存和排除规则见 [`deploy/config/static-delivery-checklist.md`](../deploy/config/static-delivery-checklist.md)。

长连接保活对齐：应用内置 HTTP 服务设置 `IdleTimeout: 180s`（超过默认 `120s` 终端心跳周期），Nginx 模板同步配置 `keepalive_timeout 180s`、`upstream keepalive 32` 与 `proxy_http_version 1.1` + 空 `Connection` 头，Caddy 模板配置上游 `keepalive 180s`，避免终端每次心跳重建 TLS 握手。

容器健康与优雅停机：生产镜像与各 Compose 模板均内置 `HEALTHCHECK`（探活 `/health`）并设置 `stop_grace_period: 35s`（覆盖后端 `30s` 优雅停机预算，保证在途请求与登录日志微批刷盘完成）。

可选高精度 IPv6 归属地库：镜像已内置 `assets/ip2region.xdb` 与 `assets/ip2region_v6.xdb`。如需在国内运营商/高校 IPv6 地址上获得更高精度，可自行准备 `ipv6wry.db` 并以单文件只读挂载覆盖到容器路径 `/app/assets/ipv6wry.db:ro`（无需挂载整个 `assets/` 目录，避免遮盖镜像内建的 `changelogs.json` 与 `ip2region*.xdb`）。

部署后可用同一份带哈希的 JS 或 CSS 资源比较传输头：

```bash
curl -I --compressed https://example.invalid/assets/app-<hash>.js
curl -I -H 'Accept-Encoding: identity' https://example.invalid/assets/app-<hash>.js
curl -I https://example.invalid/
```

压缩协商的资源应返回 `Content-Encoding: gzip` 或 `zstd` 与 `Vary: Accept-Encoding`；identity 请求不应返回 `Content-Encoding`。两种资源请求都必须保留 `Cache-Control: public, max-age=31536000, immutable`，而索引页不应继承该哈希资源缓存头。

应用仅在 `SERVER_PROXY_MODE=nginx|caddy` 且 `SERVER_TRUSTED_PROXIES` 明确为脚本识别出的本机回环地址和 Docker 网关时接受 `X-Forwarded-For`。不要手工把未知公网地址或 `0.0.0.0/0` 写入可信代理列表。

## SQLite 本地源码构建

```bash
cp deploy/env/.env.sqlite.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.local.yml up -d --build
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.local.yml logs -f hexlm
```

## 访问入口

| 入口 | 地址 | 访问要求 |
| --- | --- | --- |
| 管理后台 | `http://localhost:8080/`（自动跳转 `/login`） | 控制台登录 |
| 健康检查 | `http://localhost:8080/health` | 公开 |
| 就绪检查 | `http://localhost:8080/ready` | 公开（同时校验数据库与必需 Redis） |
| 接口文档 | `http://localhost:8080/docs/api` | 需管理员登录并具备 `admin:docs:read` 权限 |

## 升级

推荐使用 `bash deploy/deploy.sh` 执行升级（自动备份 `.env`、保留既有密钥、先执行 `dbmigrate` 迁移再更新容器，并在失败时支持 `bash deploy/deploy.sh rollback`）。

手动镜像部署升级（所有生产 Compose 模板均锁定版本标签且默认 `DB_AUTO_MIGRATE=false`）：

```bash
# 1. 将 .env 中的 HEXLM_IMAGE 更新为目标发行标签（如 v3.8.3）
docker compose --env-file .env -f deploy/compose/docker-compose.yml pull
# 2. 启动新容器前先检查并执行版本化迁移
docker compose --env-file .env -f deploy/compose/docker-compose.yml --profile migration run --rm dbmigrate --check
docker compose --env-file .env -f deploy/compose/docker-compose.yml --profile migration run --rm dbmigrate
# 3. 更新并观察容器启动
docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexlm
```

源码构建部署升级：

```bash
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml up -d --build
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml logs -f hexlm
```

升级前建议备份数据库和运行配置。不要在未确认备份可用前删除命名卷或运行态数据目录。

如果目标版本包含 `database/core/migrations` 下的新增 SQL 迁移，先完成备份，再通过对应 Compose profile 执行：

```bash
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml --profile migration run --rm dbmigrate --check
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml --profile migration run --rm dbmigrate
```

`000002_unique_order_payment_no.sql` 会为非空 `orders.payment_no` 增加唯一约束；若历史库存在重复支付流水号，需要先清理重复数据后再迁移。

## SQLite 到服务端数据库迁移

当 `docs/SINGLE_NODE_CAPACITY.md` 中的升级触发条件持续出现时，应从 SQLite 轻量模式迁移到服务端数据库。运行时代码支持 MySQL 和 PostgreSQL；两者均需先完成备份、预生产演练与版本化迁移，再切换生产流量。

### 迁移前置条件

- 选择维护窗口，提前通知用户，迁移期间停止写入。
- 确认目标版本、当前版本、数据库 schema 版本和回滚版本。
- 准备目标 MySQL/PostgreSQL 实例、独立账号、备份策略和监控。
- 多实例或跨机器部署同时启用 Redis，并设置 `redis.required: true`；每个实例用 `HEXLM_INSTANCE_ID` 起一个不重复的名字（系统状态页与定时任务租约都用它），数据托管目录（`data_host.root`）挂同一个共享卷，各实例挂不同目录时会在启动时报警并停掉数据托管（核对靠目录里的 `.hexlm-root` 标记，别删它）。
- 在预生产环境用最近一次 SQLite 备份完整演练迁移、启动、后台登录、商城下单付款与发卡、回滚。

### 备份

停应用后做冷备份最稳妥：

```bash
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml stop hexlm
cp data/hexlm.db data/backups/hexlm-before-db-migration.db
cp .env data/backups/env-before-db-migration
```

如果不能直接停止容器，应使用 SQLite backup API 或 `sqlite3` 的 `.backup` 命令生成一致性备份，不要只复制正在写入的 `.db` 文件：

```bash
sqlite3 data/hexlm.db ".backup 'data/backups/hexlm-before-db-migration.db'"
```

备份完成后记录文件大小、校验和、生成时间和保存位置。若存在 WAL/SHM 文件，冷备份时一并保留原始数据目录，便于完整回滚排查。

### 迁移执行

1. 停止 HexLM 应用进程，确认没有后台任务继续写 SQLite。
2. 在目标数据库上创建库和应用账号，限制为应用所需权限。
3. 切换配置到目标数据库，例如 `DB_TYPE=postgres`、`DB_HOST`、`DB_PORT`、`DB_USERNAME`、`DB_PASSWORD`、`DB_NAME` 和 `DB_SSL_MODE=require`。
4. 对目标数据库执行版本化迁移检查和迁移：

```bash
docker compose --env-file .env -f deploy/compose/docker-compose.postgres.yml --profile migration run --rm dbmigrate --check
docker compose --env-file .env -f deploy/compose/docker-compose.postgres.yml --profile migration run --rm dbmigrate
```

5. 使用经过人工审查的数据导出/导入方案迁移业务数据。不要在生产库上直接运行未演练的自动转换脚本。
6. 对关键表做行数、订单金额汇总、订单状态、终端身份与权益、兑换卡状态抽样校验。
7. 只启动一个 HexLM 实例，观察启动安全预检、慢查询、Redis 必需模式和关键 API。
8. 验证管理后台、商城下单付款、发卡与兑换卡状态、订单和退款路径，以及 `/term` 终端协议的首次认证、心跳与会话重建后，再恢复对外流量。

### 回滚

回滚必须回到同一个写入来源，不能让 SQLite 和目标数据库同时承担读写：

1. 立即停止新数据库上的 HexLM 应用实例。
2. 恢复迁移前 `.env` 和 SQLite 备份。
3. 启动原 SQLite 部署，验证 `/health`、管理后台登录和客户端登录。
4. 如果切换后已经产生新写入，必须先决定是否丢弃、冻结或人工补录；没有明确补录方案时不要混合两边数据。
5. 保留失败迁移的目标数据库快照和日志，用于复盘，不要直接覆盖或手工修补半迁移状态。

迁移完成后，保留 SQLite 备份至少一个完整账务周期，并把新数据库备份恢复演练加入发布检查清单。
