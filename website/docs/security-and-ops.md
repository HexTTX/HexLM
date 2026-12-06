---
title: 访问控制、风控与运维排错
description: HexLM 四角色 RBAC 权限矩阵、Passkey/TOTP MFA、MCP 权限边界、Redis 原子 Lua 多副本风控评分体系，以及 X-Request-ID 与告警排查手册。
---

# 访问控制、风控与运维排错

## 管理端 RBAC 权限矩阵与双因素认证

HexLM 管理台与 `/api/v1/*` 接口由 `AdminAuthMiddleware` 和 `AdminAuthorizationMiddleware` 双层守护，内置四档控制台管理员角色，前端同步按角色隐藏无权菜单与写按钮：

| 角色 | 定位 | 权限边界 |
| --- | --- | --- |
| **`super_admin`** | 超级管理员（安装向导首个账号） | 全量权限，含后台账户管理、收款配置变更（`payment:update`）、退款审批执行（`refund:write`）、系统运行诊断（`system:diagnostic`） |
| **`admin`** | 普通管理员 | 日常业务运营与软件线管理；**默认禁止**修改收款配置、执行退款与系统诊断 |
| **`auditor`** | 审计员 | 仅限仪表盘、操作/审计日志、账本与对账差异只读（不可结案）与退款只读 |
| **`readonly_ops`** | 只读运维 | 全站只读查询 + 系统运行诊断（`system:diagnostic`），禁止任何业务写入、结案或退款 |

此外，控制台支持 **Passkey 通行密钥（WebAuthn）** 与 **TOTP 认证器** 双因素登录保护；登录与 MFA 校验受限流与失败退避保护。离线或未配置发信通道时默认关闭登录验证码。

## MCP 工具接口（`/mcp`）权限边界

HexLM 内置面向 AI 运维与自动化助手的 MCP 服务端（`/mcp`），每次请求均实时复核令牌与账户状态，并严格沿用调用方的 owner/agent 应用作用域：

- **`read_only` 令牌**：仅可发现与调用只读查询工具（`list_users`、`get_user`、`search_user`、`list_card_batches`、`card_stats`、`query_card`、`dashboard_stats`、`system_status` 等，联系方式打码且绝不暴露卡号）。
- **`operations` 令牌**：额外开放低风险业务操作（`create_user`、`reset_password`、`issue_trial_cards`、`release_user`）与需显式传 `confirm: true` 和 `reason` 的冻结动作（`hold_user`）。
- **强制隔离高危能力**：吊销卡密、注销用户、退款审批、登记收款与密钥/收款配置修改**永不对 MCP 令牌开放**。每次工具调用均写入 `OperationLog` 审计追踪。

---

## 多副本风控评分体系（Redis 原子 Lua）

HexLM 对每个终端身份维护动态**信誉分**，并在开启 Redis 时通过原子 Lua 脚本（`riskProvinceScript`、`riskSlidingSetScript`、`riskPatternAddScript`、`sharedIncrScript`）在所有副本间共享滑动窗口与异常计数；无 Redis 或短暂断联时自动降级为有界进程内缓存（单映射上限 `100,000` 键），保证风控逻辑不断裂。

### 信誉分基线、信号扣分与自动处置线

| 分类 | 默认配置项与数值 | 说明 |
| --- | --- | --- |
| **身份起点分** | `account: 100` · `hardkey: 90` · `onecard: 80` · `trial: 60` | 试用与匿名身份容忍度天然更低 |
| **并发设备 (`-10`)** | `device_cap: 4` | 同时在线会话数超限（每 5 分钟心跳采样一次） |
| **请求节律 (`-15`)** | `pattern_min_requests: 20` · `pattern_max_cv: 0.1` | 识别脚本定频轮询、突发高频与带抖动聚簇的自动化流量 |
| **异地跳变 (`-5`)** | `geo_window_minutes: 60` · 同会话 IP 漂移 ≥ 3 | 短时跨省市跳变或单会话来源地址频繁漂移 |
| **关联密度 (`-5`)** | 同设备 ≥ 5 身份 / 同 IP 24h ≥ 20 身份 | 识别批量注册黑产或共享打码机 |
| **付款风险 (`-15`)** | 30 天内退款 ≥ 2 次 | 识别恶意白嫖与高频争议订单 |
| **三档处置阈值** | `notify < 60` · `restrict < 40` · `drop < 20` | 软件线可选严格/宽松档位（阈值上下平移 `level_shift: 10`）；扣分默认 7 天衰减回升 |

- **协议级来源闸门**：连续协议失败满 `anomaly_streak × src_gate_factor`（默认 `5 × 4 = 20` 次/分钟），直接丢弃该来源 IP 5 分钟。
- **在线申诉闭环**：被限制或驱逐的身份在端内收到携带 `record_id` 的处置通知后，可通过 SDK `SubmitAppeal(recordID, reason)` 在线提交申诉，由管理员在后台审阅并解除处置。

---

## 运维日志串联与故障排查清单

### 按 `X-Request-ID` 快速定位单笔故障

所有 HTTP 响应均带 `X-Request-ID` 头。排查「支付未到账」「扣点异常」「登录失败」等问题时建议按以下四步检索结构化日志：

1. 从浏览器 DevTools、反代日志或客户端捕获响应头 `X-Request-ID`；
2. 以 `request_id` 搜索后端日志，确认具体路由、状态码与出错节点；
3. 若日志带有 `operation_id`（优先绑定订单号、会话 ID 或交易号），继续用它串联完整异步链路；
4. 按业务域补充筛选：`app_id` / `user_id` / `session_id` / `error_code`（终端授权），或 `merchant_config_id` / `out_trade_no` / `kind`（支付与对账）。

::: info 零明文日志脱敏规范
结构化日志严禁输出密码、密保答案、JWT、Authorization 头、私钥、卡密明文或原始请求体。
:::

### 常见故障速查

| 现象 | 首选排查点 |
| --- | --- |
| **容器启动即退出** | 检查 `docker logs hexlm` 是否触发生产安全预检（默认/空 `JWT_SECRET`、`DB_AUTO_MIGRATE=true`、`hexlm-secrets.json` 缺失或 `REDIS_REQUIRED=true` 但 Redis 不可达） |
| **前端页面空白 / 静态资源 404** | 本地源码运行时未先构建嵌入式前端：先执行 `cd frontend && npm ci && npm run build`，再回根目录运行 `go run .` |
| **心跳延迟飙升或流量异常暴涨** | 检查 Nginx / Caddy 是否对齐 **`keepalive 180s`**（大于默认 120s 心跳周期），确认每次心跳未重建 TLS |
| **支付回调或扫码登录不可用** | 确认 `APP_PUBLIC_BASE_URL` 已正确填写为外部可访问的 `https://` 域名，且反代放行 `/pay/notify/*` 与 `/api/oauth/callback/*` |
| **SQLite `database is locked` / 容量告警** | 核对 `/api/v1/system/runtime-stats` 中的连接池等待与在线会话数，确认未在单机上跑超规格写负载；持续越线请按 [容量边界与扩容](/deploy/capacity) 迁移 Redis + PostgreSQL/MySQL |
| **收到支付对账差异告警** | 进入后台「财务审计 → 对账差异」，凭 `out_trade_no` 到微信/支付宝商户后台核实实付状态后补权益或退款，并填写文字结论结案 |
| **未收到重复告警通知** | 同一告警 Key 在 `dedup_window`（默认 15 分钟）内仅推送一次防风暴，可在个人中心 `/me/alerts` 投递日志核查状态并手动重放失败投递 |
