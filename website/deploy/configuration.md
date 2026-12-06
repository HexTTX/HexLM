---
title: 配置与密钥管理
description: HexLM 核心配置文件、环境变量、服务端秘密文件管理，以及 allow_legacy_zero_iv_reissue、DataHost 并发/超时与 Redis 熔断配置参考。
---

# 配置与密钥管理

HexLM 的运行时配置按以下优先级叠加（环境变量覆盖同项 YAML 配置）：

1. Docker Compose 环境变量文件 `.env` 与容器 `environment`
2. 后端 YAML 配置文件（由 `CONFIG_PATH` 指定，参考 `deploy/config/config.example.yaml`）
3. 管理后台保存在数据库中的业务与软件线配置
4. 独立服务端秘密文件（`HEXLM_SECRETS_FILE`，默认 `/app/secrets/hexlm-secrets.json`）

## 核心环境变量速查

| 环境变量 | 默认值 / 示例 | 说明 |
| --- | --- | --- |
| `BIND_HOST` / `HEXLM_PORT` | `127.0.0.1` / `8080` | Compose 宿主机端口映射；反代模式下务必绑定 `127.0.0.1` |
| `HEXLM_IMAGE` | `ghcr.io/hexttx/hexlm:v3.8.3` | 锁定具体版本标签，避免意外拉取跨版本镜像 |
| `APP_ENV` / `GIN_MODE` | `production` / `release` | 生产模式强制启用启动安全预检 |
| `APP_PUBLIC_BASE_URL` | `https://lm.example.com` | 外部公开基址；**未配置时在线收款回调与第三方扫码登录均不可用** |
| `SERVER_PROXY_MODE` | `direct` / `nginx` / `caddy` | 反向代理模式，决定是否解析 `X-Forwarded-For` |
| `SERVER_TRUSTED_PROXIES` | `127.0.0.1,172.17.0.1` | 可信反代 IP/CIDR 白名单，仅在 `nginx`/`caddy` 模式下生效 |
| `DB_TYPE` | `sqlite` / `mysql` / `postgres` / `auto` | `auto` 仅探测 MySQL/PostgreSQL，绝不静默降级 SQLite；SQLite 须显式指定 |
| `DB_AUTO_MIGRATE` / `DB_AUTO_SEED` | `false` / `false` | 生产环境必须保持 `false`，通过独立 `dbmigrate` 执行迁移 |
| `REDIS_ENABLED` / `REDIS_REQUIRED` | `true` / `true`（服务端 DB） | 多实例必须开启 `REDIS_REQUIRED=true` 且配置 Redis `maxmemory-policy noeviction` |
| `DEPLOYMENT_SHAPE` | `multi` / `single` | 开启 Redis 时默认 `multi`（Redis 断联不回退内存）；显式 `single` 才允许熔断后降级 |
| `HEXLM_INSTANCE_ID` | `node-a` | 多实例唯一标识，用于分布式定时任务租约与状态监控 |
| `HEXLM_GOMEMLIMIT` | `320MiB`（384m 容器） | 传入容器内 `GOMEMLIMIT`，为 Go GC 留足内存余量防 cgroup OOM |
| `ADMISSION_ARGON2_POOL` | `2`（SQLite）/ `8`（默认） | 终端账号密码 Argon2id 并发哈希池上限（建议 `min(8, max(2, vCPU * 2))`） |
| `RATE_LIMIT_MEMORY_MAX_ENTRIES` | `16384`（384m）/ `0`（自动） | 单机内存限流桶上限；每在线终端占 IP 与 Session 双桶 |
| `QUEUE_DRIVER` / `QUEUE_WORKERS` | `memory` 或 `sqlite` / `1`–`5` | 异步任务队列驱动与并发 worker 数（1C1G 推荐 `1`） |
| `JWT_SECRET` | 32+ 字节强随机串 | 管理台 JWT 签名密钥，可用 `openssl rand -base64 32` 生成 |
| `HEXLM_SECRETS_FILE` | `/app/secrets/hexlm-secrets.json` | 服务端三把核心秘密文件路径，**必须独立于数据库备份** |

## 服务端密钥管理（`hexlm-secrets.json`）

首次通过安装向导初始化时，HexLM 会写出 `hexlm-secrets.json`，内含三把相互独立的密钥：

- **口令 Pepper**：参与终端用户口令哈希计算；丢失后所有既有口令哈希无法验证。
- **静态加密密钥**：用于对数据库内敏感字段（如支付私钥、短信/邮件凭据、版本私钥种子等）按域派生密钥并绑定表/行/列 AAD 加密；丢失后既有密文无法解密。
- **卡号派生密钥**：用于在买家订单页重新派生未兑换的卡号明文；丢失后历史订单页无法再次展示卡号。

::: danger 安全边界与备份纪律
1. 启动时若缺失或损坏 `hexlm-secrets.json`，HexLM 会**拒绝启动**而不会自动覆盖重建，避免无声破坏全量历史密文。
2. Docker Compose 将其挂载在独立卷 `/app/secrets`，与运行时卷 `/app/runtime` 物理隔离。
3. **绝对不要**将 `hexlm-secrets.json` 与数据库备份打包放在同一对象存储目录中；若数据库备份与密钥同处泄露，静态加密保护即失效。
4. 仅在全新空库且尚未生成过秘密文件时，可通过 `hexlm -init-secrets` 命令行预生成（目标文件已存在时命令拒绝覆盖）。
:::

## 终端协议与安全迁移动态开关

### `terminal_auth.allow_legacy_zero_iv_reissue`

会话重建（`KindReissue`）在新版 SDK 中采用带随机 IV 的加密载荷。为兼容尚未升级的存量旧客户端，`config.yaml` 提供显式日落开关：

```yaml
terminal_auth:
  backoff_window_seconds: 900
  backoff_source_threshold: 5
  backoff_account_threshold: 20
  backoff_base_seconds: 30
  backoff_max_seconds: 900
  miss_floor_ms: 300
  auth_window_seconds: 300
  # 缺省（省略）时默认为 true，便于在迁移观察期兼容旧版 32 字节 zero-IV 重建载荷；
  # 确认所有线上客户端已升级至新版 SDK 后，强烈建议显式设为 false 彻底关闭旧回退路径。
  allow_legacy_zero_iv_reissue: false
```

::: tip 迁移建议
新部署的全新软件线无需兼容历史客户端，建议上线首日即配置 `allow_legacy_zero_iv_reissue: false`。
:::

### 终端帧窗口与并发准入

```yaml
terminal_session:
  heartbeat_interval: 120       # 秒，默认 120s；超过 2 倍无心跳即判离线
  session_ttl: 360              # 秒，单次续期 TTL（叠加默认 10% 随机抖动）
  reissue_ttl: 2592000          # 秒，设备链续签有效期（默认 30 天）
  reissue_replay_seconds: 60    # 秒，会话重建网络重试重放窗口；超时旧密钥再出现按被盗吊销

terminal_protocol:
  time_window_seconds: 300      # 日常帧时钟偏差上限（±5 分钟）
  dedupe_ttl_seconds: 600       # 序号防重放记忆窗口（须 >= 2 × time_window_seconds）
  size_cap_bytes: 262144        # 单帧默认上限 256 KiB（协议硬上限 16 MiB）
  unzip_cap_bytes: 1048576      # 解压后明文上限 1 MiB
  boot_time_window_hours: 48    # 首次认证时钟偏差与内层 Nonce 去重窗
  op_id_ttl_hours: 24           # 写操作幂等 OpID 记忆时长

admission:
  admit_cap_account: 16         # 账密认证并发槽位（Argon2id 慢哈希路径）
  admit_cap_lookup: 64          # 卡密 / 硬件狗 / OAuth / Reissue 查表路径并发槽位
  trial_admit: 8                # 试用身份独立小配额，防止试用洪峰挤占付费用户
  argon2_pool: 8                # 同时执行的 Argon2id 槽位（不得大于 admit_cap_account）
  pool_cap: 128                 # 解密前总闸（须高于 admit_cap_account + admit_cap_lookup）
  per_line: 32                  # 单条软件线解密前并发份额
```

## 数据托管（`data_host`）与预签名直传（`presign`）

终端数据托管采用「`/term` 签发短期预签名 URL → 直传 `PUT/GET /api/xfer/:token`」的两阶段架构，上传文件落盘前自动加密，且校验精确 `Content-Length`。

```yaml
data_host:
  root: uploads/data-host       # 相对配置目录；多实例必须挂载同一共享卷（保留目录内 .hexlm-root 标记）
  max_file_bytes: 10485760      # 单文件上限（默认 & 硬顶 10 MiB）
  max_user_bytes: 52428800      # 单用户空间上限（默认 50 MiB）
  max_user_objects: 100         # 单用户最多文件数（默认 100）
  max_line_bytes: 2147483648    # 单条软件线总空间上限（默认 2 GiB）

presign:
  ttl_seconds: 600              # 预签名直传地址有效期（60–3600 秒，默认 600s）
  max_transfers: 16             # 单实例同时进行的传输并发上限（代码默认 16；小带宽单机可压至 2–4，满额直接拒载不排队）
  transfer_timeout_seconds: 60  # 单次传输 I/O 截止时间（秒，默认 60s），防止慢速连接长期占满传输槽位
```

::: info 多实例共享卷校验
当开启 Redis 多实例部署时，HexLM 启动阶段会核验各实例 `data_host.root` 中的 `.hexlm-root` 标记。若不同实例意外挂载了各自本地目录，服务端会触发告警并自动禁用数据托管，防止用户出现「上传在 A 节点、下载在 B 节点找不到」的数据割裂。
:::

## 数据库连接池与 SQLite 优化

未显式配置连接池正整数时，HexLM 自动套用方言默认档位：

| 数据库类型 | `max_idle_conns` | `max_open_conns` | `conn_max_lifetime` | `conn_max_idle_time` | 运行时特性 |
| --- | ---: | ---: | ---: | ---: | --- |
| **SQLite** | `1` | `1`（写池） | `2h` | `10m` | 自动启用 `WAL`、`synchronous=NORMAL`、`auto_vacuum=INCREMENTAL`、`busy_timeout=5000`，并自动分离 2–4 个 `query_only=ON` 只读查询连接池 |
| **MySQL / PostgreSQL** | `10` | `25` | `30m` | `5m` | 多实例总连接预算须满足 `实例数 × DB_MAX_OPEN_CONNS + 管理与迁移余量` |

## Redis 必需模式与熔断策略

```yaml
redis:
  enabled: true
  required: true                # true 时生产安全预检与 /ready 均校验 Redis 连通性
  addr: "redis:6379"
  password: "strong-password"
  db: 0

deployment:
  shape: multi                  # multi：Redis 断联报错拒载、绝不切本机内存；single：等满 breaker_wait_seconds 后降级内存
  breaker_threshold: 5          # 连续失败 5 次触发熔断
  breaker_wait_seconds: 30      # 单机模式等待 30 秒后切回内存兜底
  breaker_probe_seconds: 5      # 熔断后每 5 秒探测一次恢复
```

Redis 请务必配置 **`maxmemory-policy noeviction`**。若使用 LRU 淘汰策略，防重放 Nonce、会话撤销标记与登录锁定记录可能在内存逼近上限时被悄然驱逐。

## 生产安全预检与告警通道

- **启动安全预检**：当 `APP_ENV=production` 且已完成安装时，若检测到默认/空 `JWT_SECRET`、`DB_AUTO_MIGRATE=true`、`DB_AUTO_SEED=true`、缺失服务端秘密文件或 `REDIS_REQUIRED=true` 但 Redis 不可达等高危项，服务会直接阻断启动。请优先修正配置，仅在应急排障时通过 `SECURITY_PREFLIGHT_BYPASS=true` 与 `SECURITY_PREFLIGHT_BYPASS_REASON` 留痕放行。
- **运维告警**：支持启动配置兼容通道 `alert.*`（通用 Webhook JSON）与后台个人中心 `/me/alerts` 多渠道告警（通用 Webhook、Telegram、Bark、Discord、钉钉、企业微信、飞书、Slack、Microsoft Teams、Matrix），自带 15 分钟防抖窗口（`dedup_window: 900`）与失败投递重放。
- **可选高精度 IPv6 库**：镜像已内置 `assets/ip2region.xdb` 与 `assets/ip2region_v6.xdb`。如需国内高校/运营商更高精度 IPv6 归属地，可单文件只读挂载 `/app/assets/ipv6wry.db:ro`（**不要**覆盖挂载整个 `/app/assets` 目录）。
