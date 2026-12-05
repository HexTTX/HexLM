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
| `deploy/env/.env.postgres.example` | PostgreSQL 部署环境变量示例 |
| `deploy/env/.env.sqlite.example` | SQLite 部署环境变量示例 |
| `deploy/env/.env.standard.mysql.example` | 标准内部 MySQL 容量档环境变量示例 |
| `deploy/env/.env.standard.postgres.example` | 标准内部 PostgreSQL 容量档环境变量示例 |
| `deploy/env/.env.external.example` | 外部 MySQL/PostgreSQL 与 Redis 部署环境变量示例 |
| `deploy/compose/docker-compose.yml` | Docker 镜像 + MySQL 部署 |
| `deploy/compose/docker-compose.postgres.yml` | Docker 镜像 + PostgreSQL 部署 |
| `deploy/compose/docker-compose.external.yml` | Docker 镜像 + 外部数据库与 Redis 部署 |
| `deploy/compose/docker-compose.local.yml` | 本地源码构建 + MySQL 部署 |
| `deploy/compose/docker-compose.sqlite.yml` | Docker 镜像 + SQLite 部署 |
| `deploy/compose/docker-compose.sqlite.local.yml` | 本地源码构建 + SQLite 部署 |

## 常用环境变量

| 变量 | 说明 |
| --- | --- |
| `BIND_HOST` | Docker Compose 端口绑定地址 |
| `HEXLM_PORT` | Docker Compose 暴露的 HTTP 端口 |
| `HEXLM_IMAGE` | 镜像部署使用的 Docker 镜像 |
| `HEXLM_LOG_MAX_SIZE` | 生产 Compose 长驻服务的单个 json-file 日志最大大小，默认 `10m` |
| `HEXLM_LOG_MAX_FILE` | 生产 Compose 长驻服务保留的 json-file 文件数，默认 `3` |
| `CONFIG_PATH` | 后端运行配置文件路径 |
| `ASSET_DIR` | 静态资源与 IP 归属地库目录（Docker 镜像默认 `/app/assets`） |
| `GIN_MODE` | Gin 运行模式 |
| `APP_ENV` | 应用运行环境 |
| `APP_PUBLIC_BASE_URL` | 外部公开访问基址（用于支付回调与第三方 OAuth 回调 URL 生成） |
| `DB_PATH` | SQLite 数据库文件路径（默认 `data/hexlm.db`） |
| `SERVER_HOST` | 容器或进程内部的 HTTP 监听地址 |
| `SERVER_PORT` | 容器或进程内部的 HTTP 监听端口 |
| `SERVER_PROXY_MODE` | 代理模式：`direct`、`nginx` 或 `caddy` |
| `SERVER_TRUSTED_PROXIES` | 逗号分隔的可信反代地址/CIDR，仅在 `nginx`/`caddy` 模式下接受 `X-Forwarded-For` |
| `CSRF_SAME_SITE` / `CSRF_COOKIE_SECURE` | CSRF Cookie 的 `SameSite`（`lax`/`strict`/`none`）与 `Secure` 标志覆盖 |
| `JWT_ACCESS_TOKEN_EXPIRE` / `JWT_REFRESH_TOKEN_EXPIRE` | 管理员访问令牌 / 刷新令牌有效期覆盖（秒） |
| `SECURITY_PREFLIGHT_BYPASS` / `SECURITY_PREFLIGHT_BYPASS_REASON` | 临时绕过生产启动安全预检及强制记录原因（兼容 `PRODUCTION_SECURITY_PREFLIGHT_BYPASS*`） |
| `DEPLOYMENT_SHAPE` | 部署形态：`single` 或 `multi`（未启用 Redis 时强制为 `single`） |
| `HEXLM_INSTANCE_ID` | 实例唯一标识（多实例调度租约与系统状态页使用） |
| `HEXLM_GOMEMLIMIT` | Compose 传入容器内 `GOMEMLIMIT` 的内存软上限（SQLite 384m 容器默认 `320MiB`） |
| `ADMISSION_ARGON2_POOL` | 终端账号密码 Argon2id 并发哈希池上限（代码默认 `8`，SQLite 384m 容器默认 `2`） |
| `RATE_LIMIT_MEMORY_MAX_ENTRIES` | 进程内限流桶条目上限（`0` 按内存自动计算，SQLite 384m 容器默认 `16384`） |
| `QUEUE_DRIVER` / `QUEUE_WORKERS` / `QUEUE_SIZE` | 异步队列驱动（`memory`/`sqlite`）、worker 数与队列长度 |
| `LOG_LEVEL` | 日志级别 |
| `BCRYPT_COST` | 新生成密码使用的 bcrypt cost；非法值回退为 10 |
| `AUDIT_LOG_RETENTION_DAYS` | 数据库登录/注册审计日志保留天数；0 使用默认 90 天，负数停用清理 |
| `AUDIT_LOG_CLEANUP_INTERVAL` | 数据库登录/注册审计日志清理间隔（秒） |
| `TZ` | 时区 |

## Compose 容量档

生产 Compose profile 通过根目录 `.env` 选择资源与连接池预算；Compose 文件保留对应的安全内联默认值，避免遗漏变量时失去边界。每个档位默认只适合一个应用实例；增加实例前必须重新计算数据库连接总量和宿主机资源总量。

| 容量档 | 拓扑 | 应用 | 数据库 | Redis 容器 / 数据 | 每实例连接池 |
| --- | --- | ---: | ---: | ---: | --- |
| `embedded-micro` | SQLite，无 Redis | `384m` | 嵌入应用 | 禁用 | SQLite `1/1` |
| `embedded-lite` | 内置 MySQL 或 PostgreSQL + Redis | `384m` | `512m` | `192m` / `128mb` | idle `4`，open `10` |
| `embedded-standard` | 同一内置拓扑，使用标准模板 | `768m` | `1536m` | `384m` / `256mb` | idle `10`，open `25` |
| `external` | 应用容器，外部数据库与 Redis | `512m` | 外部管理 | 外部管理 | idle `4`，open `10` |

`embedded-micro` 仅面向 1C1G，必须使用 SQLite、关闭 Redis 且保持一个后台 worker。`embedded-lite` 面向 1C2G，默认模板是 `deploy/env/.env.example` 或 `deploy/env/.env.postgres.example`。`embedded-standard` 不新增 Compose 拓扑，而是使用对应 `standard` 模板显式覆盖资源和连接池值；使用前必须完成宿主机资源评估。

`HEXLM_MEM_LIMIT` 只限制 `hexlm`；SQLite 的 pager/page cache 与应用同在该 cgroup 内。内置服务端数据库由 `HEXLM_DATABASE_MEM_LIMIT` 限制，Redis 由 `REDIS_MEM_LIMIT` 与 `REDIS_MAX_MEMORY` 限制。一次性 `dbmigrate` 任务不继承这些容器内存预算。持续接近限制的 RSS、缓存压力、宿主机换页或容器重启循环表示需要扩容、调整缓存或迁移部署形态，而不是无限调高限制。默认值是故障隔离边界，不是任何工作负载下的容量 SLA。

## Compose 容器日志轮转

生产 Compose profile 对所有长驻服务使用 Docker `json-file` 日志驱动。`HEXLM_LOG_MAX_SIZE` 默认 `10m`，`HEXLM_LOG_MAX_FILE` 默认 `3`：SQLite profile 覆盖 `hexlm`，MySQL/PostgreSQL profile 同时覆盖 `hexlm`、数据库和 Redis。可在根目录 `.env` 覆盖这两个变量，Compose 文件保留相同的内联默认值。

这两个变量只限制 Docker 本地 json-file 日志，不限制应用、数据库或 Redis 的数据卷，也不提供集中日志、审计归档或容量 SLA。需要更长的诊断或审计窗口时，应根据宿主机磁盘余量调整保留边界，或接入集中日志收集；不能依赖无限增长的 `docker logs` 历史。

## Redis 配置

| 变量 | 说明 |
| --- | --- |
| `REDIS_ENABLED` | 是否启用 Redis 缓存驱动 |
| `REDIS_REQUIRED` | 是否将 Redis 作为生产启动必需依赖 |
| `REDIS_ADDR` | Redis 地址，Docker Compose 内通常为 `redis:6379` |
| `REDIS_PASSWORD` | Redis 密码 |
| `REDIS_DB` | Redis DB 编号 |
| `REDIS_MAX_MEMORY` | Redis 容器内 `maxmemory` |
| `REDIS_MEM_LIMIT` | Redis 容器内存限制 |

MySQL 和 PostgreSQL Docker Compose 默认启动 Redis，并设置 `REDIS_ENABLED=true`、`REDIS_REQUIRED=true`、`REDIS_ADDR=redis:6379`。SQLite 轻量部署默认 `REDIS_ENABLED=false`、`REDIS_REQUIRED=false`，保留单实例进程内缓存兜底。

## 数据库配置

| 变量 | 说明 |
| --- | --- |
| `DB_TYPE` | 数据库类型，`mysql`、`postgres` / `postgresql`、`sqlite` 或 `auto`；类型名会自动忽略大小写和首尾空格 |
| `DB_HOST` | MySQL 或 PostgreSQL 主机 |
| `DB_PORT` | MySQL 或 PostgreSQL 端口 |
| `DB_USERNAME` | MySQL 或 PostgreSQL 应用用户 |
| `DB_PASSWORD` | MySQL 或 PostgreSQL 应用密码 |
| `DB_NAME` | 数据库名称 |
| `DB_CHARSET` | 数据库字符集 |
| `DB_SSL_MODE` | PostgreSQL TLS 模式：`disable`、`allow`、`prefer`、`require`、`verify-ca` 或 `verify-full`；缺省或非法值使用 `require` |
| `DB_AUTO_MIGRATE` | 启动时是否自动迁移表结构 |
| `DB_AUTO_SEED` | 启动时是否自动写入种子数据 |
| `DB_MAX_IDLE_CONNS` | 应用每实例保留的最大空闲数据库连接数，必须为正整数 |
| `DB_MAX_OPEN_CONNS` | 应用每实例允许的最大打开数据库连接数，必须为正整数 |
| `DB_CONN_MAX_LIFETIME` | 数据库连接最长生命周期（秒），必须为正整数 |
| `DB_CONN_MAX_IDLE_TIME` | 数据库连接最长空闲时间（秒），必须为正整数 |

设置为 `auto` 时，启动会按 MySQL（3306）、PostgreSQL（5432）的顺序探测；候选服务端数据库都不可达时启动失败，并保留诊断错误，绝不会改为创建或打开 SQLite 数据文件。SQLite 部署必须显式设置 `DB_TYPE=sqlite`。探测成功的驱动会写入当前进程配置。显式类型连接失败时同样不会静默切换后端。连接池配置支持 profile 默认值。`max_idle_conns`、`max_open_conns`、`conn_max_lifetime`、`conn_max_idle_time` 为 0 或缺省时，SQLite 轻量模式使用 `1/1/2h/10m`，MySQL/PostgreSQL 服务端数据库使用 `10/25/30m/5m`。只要配置文件显式写入正数，程序会保留用户配置，不用 profile 覆盖。SQLite 运行时会自动启用 `journal_mode=WAL`、`synchronous=NORMAL`、`auto_vacuum=INCREMENTAL`、`busy_timeout=5000` 和 `cache_size=-20000`，并对文件型 WAL 库自动挂载独立的只读连接池（2–4 个 `query_only=ON` 连接）与单写连接池分离，每日留存任务还会执行增量 `incremental_vacuum` 与非阻塞 `wal_checkpoint(PASSIVE)`。SQLite 还支持 `sqlite_max_open_conns`，用于单独限制 SQLite 写者并发。

环境变量中的正整数优先于配置文件：`DB_MAX_IDLE_CONNS`、`DB_MAX_OPEN_CONNS`、`DB_CONN_MAX_LIFETIME`、`DB_CONN_MAX_IDLE_TIME`。缺省、零、负数或非数字值会被忽略，继续使用配置文件或数据库 profile 的既有默认值。外部数据库部署应从 `deploy/env/.env.external.example` 开始：总连接预算必须至少覆盖 `应用实例数 x DB_MAX_OPEN_CONNS`，并额外保留数据库管理员、迁移任务和其他服务的连接容量。

外部数据库或集群的应用侧告警预算为：应用、数据库和 Redis 的内存达到各自资源边界 80% 时告警；当 `InUse / MaxOpenConnections` 达到 80%，或 `WaitCount`、`WaitDuration` 在连续两个采样周期增长时告警。外部数据库与 Redis 的 cgroup、实例规格和告警接入由其平台负责，HexLM Compose 不会修改它们。

## 密钥配置

| 变量 | 说明 |
| --- | --- |
| `JWT_SECRET` | JWT 签名密钥 |
| `HEXLM_SECRETS_FILE` | 服务端秘密文件路径，默认是 `config.yaml` 同目录下的 `hexlm-secrets.json` |

生产部署应使用足够长的随机密钥。交互式部署脚本会自动生成 JWT 密钥并写入 `.env`。

服务端秘密文件由安装向导生成，里面是三把互相独立的密钥：口令 pepper、静态加密密钥、卡号派生密钥。服务启动时读不到它或内容不完整就拒绝启动，不会自动补一份新的——新密钥会让旧口令验不过、旧密文解不开。

- 这个文件必须跟数据库分开备份、分开存放。跟库放在一起，拖走一次备份就同时拿到了密钥和密文。
- 丢了口令 pepper 或静态加密密钥，所有口令哈希和加密字段都无法恢复；丢了卡号派生密钥只是订单页再显示不了旧卡号。
- Docker 部署把它放在单独的 `/app/secrets` 卷上，不在 `/app/runtime` 里。
- 从没生成过秘密文件、库里也还没有口令哈希和密文的部署，可以运行一次 `hexlm --init-secrets` 生成；文件已存在时这个命令拒绝覆盖。

## 密码和审计日志

运行配置文件中的 `password.bcrypt_cost` 控制新生成账号和密保答案的 bcrypt cost，默认值为 10。bcrypt 哈希自带 cost，修改配置不会使历史哈希失效。

终端用户口令用 Argon2id：`password.kdf_memory` 是每次哈希占用的内存（MiB，8 到 1024，默认 32），`password.kdf_time` 是迭代次数（1 到 10，默认 3），越界取默认值。改了参数之后，旧哈希在用户下次登录校验通过时按新参数重算。

`audit_log.retention_days` 和 `audit_log.cleanup_interval` 控制数据库登录/注册审计日志清理；两者也可用上表中的环境变量覆盖。保留窗口应先按部署的审计与合规要求确定。

## 卡密发放

- `card_issue.trial_cap`：一条软件线同时在外的试用卡上限，只数没兑换、没吊销、没过兑换期限的，默认 200。发试用卡时超过上限即拒绝。
- `store_payment.redeem_ttl_paid_days` 与 `store_payment.redeem_ttl_trial_days`：卡从发出到必须兑换的天数，逾期作废，默认付费卡 90 天、试用卡 7 天。

三项缺省或越界时都取默认值。

## 游商佣金

- `commission.guard_period_days`：退款保护期，游商佣金从订单履约那一刻起锁定的天数，1 到 365，默认 30。期间原单退款，佣金直接冲销；熬过保护期才转可结，在下个月初进待打款。各线的退款时限不要超过它。

## 在线收款

- `store_payment.pay_window_minutes`：买家选定支付方式之后多久没付就关单，送给渠道的单同时失效，1 到 1440 分钟，默认 15。还没选支付方式的单从建单起算，到时间在本地直接关。
- `store_payment.query_after_minutes`：等回调多久之后开始每分钟向渠道主动查单，默认 2 分钟；不短于支付窗口时取窗口的一半。
- `store_payment.buyer_day_cap`：每个买家一天在一条软件线上最多付多少元，按北京时间的自然日算，0 为不限，默认 10000，最大 1 亿。只算网店与端内的在线支付；网店的匿名单没有买家身份，只受收款配置自己的日上限约束。

每天上午 10 点（北京时间）之后，逐套微信、支付宝直连的收款配置拉前一天的账单与本地逐笔对账，没拉到的次日再拉，最多回看 7 天；云购聚合只给结算单，不对账。对不上的记进后台财务审计 › 对账差异。这两个时点不可配置。这个地址下单时随单送给渠道，不用另到渠道后台登记；没配 `app.public_base_url` 时不能在线收款。

## 网店防刷

网店按来源计数，来源是 IPv4 地址或 IPv6 地址的前 64 位。下单与查不到的次数用到额度一半起，再下单、再打开没看过的订单都要先答一道图形验证码；任一项用满了回 429，带可以再试的时刻。

- `store_rate.order_per_minute`：每分钟最多下几单，默认 6。端内下单也用这个额度，但按登录的身份计数、不出验证码，满额直接回限流与可以再试的时刻。
- `store_rate.pay_per_minute`：每分钟最多发起几次付款，默认 12，不要验证码。
- `store_rate.lookup_miss_per_10_minutes`：订单页、订单接口、发起付款与付款回跳每 10 分钟最多查不到几次，默认 20；查得到的不算。
- `store_rate.shared_exits` 与 `store_rate.shared_exit_multiplier`：很多买家共用的出口（单个地址或网段），三项额度都乘这个倍数，默认不列、倍数 10。

## 终端会话

- `terminal_session.heartbeat_interval`：终端心跳间隔，单位秒，默认 `120`（范围 `1–3600`）。超过两个间隔没有心跳的会话算离线，后台各处的在线数与会话状态都按它算。
- `terminal_session.session_ttl`：会话单次续期 TTL，默认 `360` 秒（自动附加 `ttl_jitter_percent`，默认 `10%` 抖动以防同时过期）。
- `terminal_session.reissue_ttl`：设备链续签有效期，默认 `30` 天。
- `terminal_session.reissue_replay_seconds`：续签应答防重放重发窗口，默认 `60` 秒。

## 安全预检

生产环境启动时会检查关键安全配置。若预检失败，应优先修正配置，而不是绕过检查。只有在明确理解风险时才使用安全预检绕过变量。

## 注册风控

终端的账号注册与找回口令，要验证码之前先过平台自带的图形验证码；`verify_code.daily_cap` 是同一个邮箱或手机号在同一位会长名下每个业务日最多要几次码，号码存不存在都计数，默认 5，缺省或不在 1–100 之间时取默认值。不按 IP 限次。

## 第三方扫码登录

终端用微信、QQ、抖音扫码登录、绑定与扫码注册时，开放平台把浏览器送回 `app.public_base_url` 下的 `/api/oauth/callback/<平台>`，这个地址要登记到会长的开放平台应用里；没配 `app.public_base_url` 时终端扫码一律不可用。`terminal_auth.auth_window_seconds` 是一次扫码授权的有效期，默认 300 秒，缺省或不在 60–1800 之间时取默认值。

## 告警配置

HexLM 默认关闭运维告警。当前有两条告警投递路径：`alert.*` 是启动配置提供的兼容通道；个人中心（头像菜单 → `/me/alerts`）中的“告警渠道”是数据库管理的多渠道通道，支持事件订阅、测试发送、投递日志、失败重试和失败投递重放。注意：系统设置中的“网络钩子”用于配置每条软件线的**业务出站事件 Webhook**（`/api/v1/system/webhooks`），与运维告警渠道相互独立。

### 配置项

```yaml
alert:
    enabled: true
    webhook_url: "https://oapi.dingtalk.com/robot/send?access_token=xxx"
    source: hexlm
    dedup_window: 900   # 防抖窗口（秒），同一故障在此窗口内只通知一次
    send_timeout: 5     # 单次 HTTP 发送超时（秒）
```

或用环境变量（优先级高于配置文件）：

| 环境变量 | 说明 |
| --- | --- |
| `ALERT_ENABLED` | `true` / `false` |
| `ALERT_WEBHOOK_URL` | webhook 地址 |
| `ALERT_SOURCE` | 告警来源标识 |
| `ALERT_DEDUP_WINDOW` | 防抖窗口（秒） |
| `ALERT_SEND_TIMEOUT` | 发送超时（秒） |

### 兼容的 webhook

`alert` 通道发送的是通用 JSON（`POST`，`Content-Type: application/json`），字段：`level`、`title`、`message`、`fields`、`timestamp`、`source`。兼容：

- **自建 HTTP 端点**：直接接收上述 JSON 即可。
- **钉钉/飞书/企业微信自定义机器人**：若机器人只接受特定格式（如钉钉的 `text` 字段），需在 webhook 端加一层转换（如用 n8n、自建薄转发服务）。首期不内置各平台专用 SDK，避免依赖膨胀。

### 防抖说明

同一故障类型（按告警 key 区分，如 `refund_exhausted:REF-123`）在 `dedup_window` 内只通知一次。这是**预期行为**——防止故障风暴刷屏。防抖窗口内的后续重复故障仍会正常记日志，排查时应结合日志看全貌，不要只依赖告警计数。

### 未配置时的行为

`enabled: false` 或 `webhook_url` 为空时，`alert.Send` 只记 `kit.Logger.Warn`，不 panic、不阻塞业务。对未配置告警的现有部署**零破坏**。

### 发送失败处理

告警发送是异步的，绝不阻塞业务主路径。队列已初始化时，兼容 `alert.*` 通道的任务默认最多重试 2 次；队列不可用时降级为异步直发，此时失败只记日志、不重试。个人中心（`/me/alerts`）中的告警渠道则按每个渠道配置的重试策略处理，并在告警投递日志中记录最终状态，失败记录可按权限重放。

### 个人中心告警渠道

管理后台的个人中心提供 `/api/v1/me/alert-channels` 和 `/api/v1/me/alert-deliveries` 对应的告警渠道与投递日志管理，每个后台账号只看得到自己建的渠道。渠道配置保存在数据库中，敏感字段读取时脱敏；可按事件类型和最低级别订阅告警。当前支持通用 Webhook、Telegram、Bark、Discord、钉钉、企业微信、飞书、Slack、Microsoft Teams 和 Matrix 等提供商，具体字段以后台表单和运行时接口文档为准。

## 终端运行时缓存建议

终端协议（`POST /term`）的会话、重放去重、限流桶与热点配置缓存优先使用 Redis；Redis 未启用时使用单机进程内缓存（O(1) LRU 与会话级加密上下文缓存），这些状态在多实例间不共享。单机与多机型容量边界详见 [CAPACITY_ASSESSMENT.md](CAPACITY_ASSESSMENT.md)；面向多实例部署或需要跨节点共享在线状态时，应把 Redis 视为生产必需依赖，并同时配置监控、备份和告警。

### 内存限流预算

内存令牌桶的全部“限流规则 + IP”状态共享一个进程级预算，避免代理 IP 池为每条规则分别撑大 map。默认配置会优先读取容器 cgroup 内存限制，再回退到系统内存，并在启动日志中输出最终条目预算。

```yaml
rate_limit:
    # 0 表示自动按运行环境内存计算；可按部署容量显式覆盖。
    memory_max_entries: 0
    # 限流状态多久未使用后可由后台增量清理。
    memory_entry_ttl_seconds: 300
    # 分片数影响清理和并发锁粒度，通常保持默认值即可。
    memory_shards: 32
```

预算耗尽时，新 IP 的限流状态会直接失败关闭并得到 `429`，不会扫描整个状态表或继续占用内存。Redis 模式仍以 Redis 为主，内存回退同样受此预算约束。

当部署已经依赖 Redis 提供跨实例一致性时，应显式开启必需模式：

```yaml
redis:
    enabled: true
    required: true
    addr: "127.0.0.1:6379"
```

也可以用环境变量 `REDIS_ENABLED=true`、`REDIS_REQUIRED=true`、`REDIS_ADDR=host:6379` 覆盖。`redis.required: true` 时，生产安全预检会直接检查 Redis 连通性；运行时也不会回退到进程内缓存，以免多实例部署误把节点本地状态当作共享状态。轻量单实例部署保持默认 `required: false`，Redis 不可用时仍允许回退到进程内缓存。

Redis + 进程内二级缓存只用于短暂故障降级：Redis 明确返回 key 不存在时，以 Redis 为准，不再读取本机二级缓存，避免其他实例已删除缓存后当前实例返回陈旧数据。多实例生产部署不应把内存缓存视为一致性来源。
