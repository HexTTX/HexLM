# HexLM 故障排查

本文档收集 HexLM 常见部署和运行问题的检查方法。

## 查看服务状态

```bash
docker compose --env-file .env -f deploy/compose/docker-compose.yml ps
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexlm
```

SQLite 模式请替换为对应 Compose 文件：

```bash
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml logs -f hexlm
```

PostgreSQL 模式请使用对应的环境文件和 Compose 文件：

```bash
docker compose --env-file .env -f deploy/compose/docker-compose.postgres.yml ps
docker compose --env-file .env -f deploy/compose/docker-compose.postgres.yml logs -f hexlm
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
- MySQL 或 PostgreSQL 容器是否已经启动。
- 应用日志中是否存在认证失败、网络失败或迁移失败。
- 切换 MySQL、PostgreSQL 与 SQLite 模式前是否替换了对应的 `.env` 示例。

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

## 按请求定位运行时故障

接口响应头会返回 `X-Request-ID`。排查“支付了没到账”“创建订单失败”“客户端扣点失败”“会话登出异常”等问题时，先记录这个响应头，再结合响应里的业务 `code` / `reason` 和相关业务 ID 查后端日志。

推荐排查顺序：

1. 从浏览器网络面板、客户端日志或反向代理日志拿到 `X-Request-ID`。
2. 用 `request_id` 搜索后端结构化日志，确认 HTTP 状态、路径和错误节点。
3. 如果日志里有 `operation_id`，继续用它串起同一业务操作。
4. 按业务场景补充搜索对应字段：
   - 客户端授权、会话、扣点：`app_id`、`user_id`、`session_id`、`error_code`
   - 商城订单：`app_id`、`product_id`、`order_no`、`payment_channel_id`、`error_code`
   - 支付回调：`order_no`、`trade_no`、`payment_channel_id`、`payment_status`、`error_code`
5. 再回到数据库或后台页面核对订单、用户余额、支付渠道配置和会话状态。

核心日志字段约定：

| 字段 | 含义 |
|---|---|
| `request_id` | 单次 HTTP 请求 ID，对应响应头 `X-Request-ID` |
| `operation_id` | 单次业务操作 ID，优先使用订单号、会话 ID、交易号等业务标识，没有自然 ID 时回退到 `request_id` |
| `error_code` | 后端业务错误码，便于和接口响应或错误码配置关联 |
| `app_id` / `user_id` / `session_id` | 客户端授权、会话和扣点排查字段 |
| `product_id` / `order_no` / `payment_channel_id` | 商城订单和支付链路排查字段 |
| `trade_no` / `payment_status` | 支付平台交易号和回调状态 |

日志中不应出现密码、密保答案、token、Authorization header、应用密钥、签名密钥、私钥、卡密明文、加密请求体或完整原始请求体。遇到这些内容应优先按安全问题处理。

## 接收运维告警

HexLM 默认关闭告警。可以通过启动配置中的 `alert.*` 兼容通道，或管理后台系统设置中的“网络钩子”渠道接收告警。网络钩子还提供事件筛选、投递日志、失败重试和失败投递重放。配置方式见 `docs/CONFIGURATION.md` 的“告警配置”节。

### 当前会告警的故障类型

告警事件会随版本增加，不能把下表当作完整枚举。当前主要覆盖：

| 类别 | 代表事件 | 常见级别 | 排查重点 |
| --- | --- | --- | --- |
| 认证与风控 | `auth.token_abuse`、`auth.admin_login_failed`、`auth.client_login_locked`、`auth.disabled_account_login` | warning | 来源 IP、账户、应用、锁定原因和 `retry_after` |
| 限流与写入保护 | `system.rate_limited`、SQLite 写入准入拒绝 | warning | 规则、来源 IP、SQLite busy/locked 和资源压力 |
| 支付与订单 | `payment.callback_failed`、`payment.verify_failed`、`order.delivery_failed` | warning/critical | `order_no`、`trade_no`、渠道和回调验签结果 |
| 退款与对账 | `refund.exhausted`、`reconciliation.mismatch` | warning/critical | `refund_no`、订单状态、渠道返回和账务差异 |
| 调度与系统运行 | `system.scheduler_panic`、`system.script_error`、`runtime.sqlite_capacity` | warning/critical | `scheduler_name`、脚本错误、在线 session、待结算和缓存压力 |

### 收到告警后

1. 先查看网络钩子投递日志中的事件类型、渠道、尝试次数、下次重试时间和错误摘要；确认是否需要手动重放失败投递。
2. 再用告警 `fields` 中的 `order_no` / `refund_no` / `scheduler_name` / `app_id` / `user_id` 等标识查结构化日志（见上一节“按请求定位运行时故障”）。
3. 退款耗尽：在后台手动重试退款，或联系支付平台确认退款状态。
4. 调度器 panic：先确认对应服务状态和告警中的 `scheduler_name`；启动期 panic 会隔离并跳过单个调度器，运行期 goroutine 停止时按部署流程重启服务，并保留日志用于复盘。
5. SQLite 容量告警：检查在线 session、待结算、内存缓存和 SQLite locked/busy 指标；持续越线时按 `docs/SINGLE_NODE_CAPACITY.md` 规划 Redis 或服务端数据库。

### 防抖期间

同一故障在 `dedup_window`（默认 15 分钟）内只通知一次。防抖窗口内的重复故障仍记日志——排查时不要只数告警条数，要结合日志看全貌。

## 清理商城软删除残留

商城里的商品、支付渠道、优惠活动默认走软删除。正常管理后台删除成功后，这些记录会从常规列表和详情查询中消失，但数据库里仍会保留 `deleted_at IS NOT NULL` 的记录，直到显式清理。

如需物理清理这些商城 soft-delete 残留，使用仓库内维护工具：

```bash
go run ./internal/tools/marketpurge -config ./config.yaml
```

工具会输出本次实际清理的数量：

- `products`
- `payment_channels`
- `promotions`

使用前建议先备份数据库。该工具只用于物理清理已软删的商城记录，不替代日常管理后台删除操作。

## 常见建议

- 修改部署模式后重新生成或检查 `.env`。
- 升级前备份数据库。
- 不要在未确认备份前删除 Compose 命名卷。
- 生产环境优先修复安全预检问题，不要默认绕过。
