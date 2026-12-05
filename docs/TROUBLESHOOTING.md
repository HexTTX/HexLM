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
   - 收款：`merchant_config_id`、`out_trade_no`、`kind`、`error`
5. 再回到数据库或后台页面核对购买记录、收款配置和会话状态。

核心日志字段约定：

| 字段 | 含义 |
|---|---|
| `request_id` | 单次 HTTP 请求 ID，对应响应头 `X-Request-ID` |
| `operation_id` | 单次业务操作 ID，优先使用订单号、会话 ID、交易号等业务标识，没有自然 ID 时回退到 `request_id` |
| `error_code` | 后端业务错误码，便于和接口响应或错误码配置关联 |
| `app_id` / `user_id` / `session_id` | 客户端授权、会话和扣点排查字段 |
| `merchant_config_id` / `out_trade_no` | 收款配置 ID 与送给渠道的商户订单号，回调路径里带的就是前者 |
| `kind` | 收款差异的种类，例如平台有单本地缺单、金额不符、已关已付 |

日志中不应出现密码、密保答案、token、Authorization header、应用密钥、签名密钥、私钥、卡密明文、加密请求体或完整原始请求体。遇到这些内容应优先按安全问题处理。

## 接收运维告警

HexLM 默认关闭告警。可以通过启动配置中的 `alert.*` 兼容通道，或管理后台个人中心（头像菜单 → `/me/alerts`）中的“告警渠道”接收运维告警，支持事件筛选、投递日志、失败重试和失败投递重放（系统设置中的“网络钩子”用于软件线出站业务事件，与运维告警独立）。配置方式见 `docs/CONFIGURATION.md` 的“告警配置”节。

### 当前会告警的故障类型

告警事件会随版本增加，不能把下表当作完整枚举。当前主要覆盖：

| 类别 | 代表事件 | 常见级别 | 排查重点 |
| --- | --- | --- | --- |
| 认证与风控 | `auth.token_abuse`、`auth.admin_login_failed`、`auth.disabled_account_login` | warning | 来源 IP、账户、应用、锁定原因和 `retry_after` |
| 限流与写入保护 | `system.rate_limited`、`runtime.sqlite_write_backpressure` | warning | 规则、来源 IP、SQLite busy/locked 和资源压力 |
| 收款 | `payment.verify_failed`、`payment.case_opened`、`payment.merchant_config_changed`、`payment.recon_failed`、`payment.recon_closed` | warning | `user_id`、`merchant_config_id`、`out_trade_no`、`bill_date`、差异种类和验签错误 |
| 退款 | `refund.requested`、`refund.failed` | warning | `user_id`、`app_id`、`purchase_id`、`ask_id` |
| 后台开单 | `order.unpaid` | warning | `user_id`、`app_id`、`purchase_id` |
| 调度与系统运行 | `system.scheduler_panic`、`runtime.sqlite_capacity`、`runtime.database_pool` | warning/critical | `scheduler_name`、在线 session、缓存压力和连接池等待 |

### 收到告警后

1. 先在个人中心 `/me/alerts` 查看告警投递日志中的事件类型、渠道、尝试次数、下次重试时间和错误摘要；确认是否需要手动重放失败投递。
2. 再用告警 `fields` 中的 `merchant_config_id` / `out_trade_no` / `scheduler_name` / `app_id` / `user_id` 等标识查结构化日志（见上一节“按请求定位运行时故障”）。
3. 收款差异：同一笔同一类只告警一次；拿 `out_trade_no` 到渠道商户后台核对这笔钱，再决定退款或补发，然后在后台财务审计 › 对账差异写下结论结案。对账没对完（`payment.recon_failed`）说明那天的账单没拉到，次日自动再拉；连着几天都拉不到，先在收款配置里测通这套密钥。
4. 退款：收到申请（`refund.requested`）到营销商城 › 退款审批批准或驳回；退款没成功（`refund.failed`）在同一页看渠道的原话，补足商户余额后重新提交，或线下退了标记已退，决定不退就写明答复。
5. 后台开的单满一天还没登记收款（`order.unpaid`）：每单只提醒一次，单子不会自动关。到营销商城 › 交易订单找到这一单，钱到了就登记收款（填线下流水号），不付了就作废。
6. 调度器 panic：先确认对应服务状态和告警中的 `scheduler_name`；启动期 panic 会隔离并跳过单个调度器，运行期 goroutine 停止时按部署流程重启服务，并保留日志用于复盘。
7. SQLite 容量告警：检查在线 session、待结算、内存缓存和 SQLite locked/busy 指标；持续越线时按 `docs/SINGLE_NODE_CAPACITY.md` 规划 Redis 或服务端数据库。

### 防抖期间

同一故障在 `dedup_window`（默认 15 分钟）内只通知一次。防抖窗口内的重复故障仍记日志——排查时不要只数告警条数，要结合日志看全貌。

## 常见建议

- 修改部署模式后重新生成或检查 `.env`。
- 升级前备份数据库。
- 不要在未确认备份前删除 Compose 命名卷。
- 生产环境优先修复安全预检问题，不要默认绕过。
