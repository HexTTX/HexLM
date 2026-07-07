# Client SDK Billing Policy

本文定义 SDK 与后端协作完成计费闭环的策略。当前 HexLM 的底层授权余额是 `balance_time` 与 `balance_points`，应用通过 `billing_mode` 选择计时或计点作为主要有效性口径。SDK 的职责是把这些后端能力变成业务代码难以绕过的执行流程。

## 当前计费模型

当前模型可以概括为：

- 用户余额有两种：时长余额 `balance_time`、点数余额 `balance_points`。
- 应用配置有计费模式：`billing_mode = time` 或 `points`。
- 计时模式通过独立 usage settlement 边界扣减时长，心跳只提供在线活跃事实。
- 计点模式通过 `/client/deduct` 扣减点数。
- 商品、订单、卡密可以同时增加时长和点数。
- 用户有效状态按应用计费模式判断：计点看点数，其他模式看时长。

这是一套预付费余额制底座，不是后付费账单系统。

## 计费目标

SDK 计费闭环应满足：

- 业务功能执行前先完成授权判断。
- 扣费请求具备幂等性，避免重试重复扣费。
- 在线计时尽量准确，异常退出可由心跳超时确定最后可结算活跃区间。
- 点数扣减与功能码绑定，减少客户端自由传点数导致的绕过。
- 离线使用可回传、可核算、可拒绝。
- 后端日志能还原每次余额变化的来源和原因。

## 后端策略表：功能扣点

建议新增功能扣点策略。表或配置可命名为 `app_feature_policies`。

| 字段 | 类型 | 说明 |
|---|---|---|
| `app_id` | string | 应用 ID |
| `feature_code` | string | 功能码，如 `export_pdf` |
| `feature_name` | string | 后台显示名称 |
| `enabled` | bool | 是否启用该策略 |
| `billing_type` | string | `none`、`points`、`time`、`both` |
| `points_cost` | int | 单次点数成本 |
| `time_cost` | int | 单次时长成本，单位分钟 |
| `unit` | string | `call`、`item`、`page`、`minute` 等 |
| `allow_offline` | bool | 是否允许离线执行 |
| `offline_limit` | int | 离线执行上限 |
| `refund_policy` | string | `none`、`on_server_failure`、`manual_review` |
| `idempotency_window_seconds` | int | 幂等窗口 |
| `risk_level_required` | string | 允许执行的最高风险等级 |

SDK 不应硬编码“某功能扣几分”。SDK 只缓存后端下发的策略，并在执行前用 `feature_code` 请求授权。

## 功能授权流程

建议 SDK 对业务暴露：

```text
withAuthorizedFeature(feature_code, quantity, context, callback)
```

流程：

1. SDK 读取本地功能策略缓存。
2. 如果策略缺失或过期，优先联网刷新。
3. SDK 生成 `operation_id` 和 `idempotency_key`。
4. SDK 请求后端执行预授权或直接扣费。
5. 后端确认余额、风险、设备、会话和幂等状态。
6. SDK 收到允许结果后执行业务回调。
7. SDK 上报业务执行结果，供后端审计和必要补偿。

建议后端接口分两种阶段：

| 阶段 | 接口 | 说明 |
|---|---|---|
| 最小实现 | `/client/deduct` | 沿用当前扣点接口，SDK 封装功能码到 reason/context |
| 完整实现 | `/client/features/authorize` | 按功能策略授权并扣费 |
| 完整实现 | `/client/features/complete` | 上报业务执行结果 |

## 点数扣减策略

点数扣减应从“客户端传 points”逐步升级为“客户端传 feature_code，由后端查策略”。

短期兼容：

| 请求字段 | 说明 |
|---|---|
| `points` | 当前已有扣点数量 |
| `reason` | 建议填入 `feature:<feature_code>` |
| `operation_id` | 建议新增，业务操作 ID |
| `idempotency_key` | 建议新增，防重复扣费 |

完整形态：

| 请求字段 | 说明 |
|---|---|
| `feature_code` | 功能码 |
| `quantity` | 数量 |
| `context_hash` | 业务上下文摘要 |
| `idempotency_key` | 幂等键 |
| `client_started_at` | 客户端开始时间 |

后端响应：

| 字段 | 说明 |
|---|---|
| `authorized` | 是否允许执行 |
| `deducted_points` | 实际扣点 |
| `balance_points` | 当前点数 |
| `operation_id` | 服务端确认的操作 ID |
| `complete_required` | 是否要求执行结果回传 |
| `risk_action` | 风控处置 |

## 计时扣费策略

当前计时从 heartbeat handler 中拆出，改由 UsageSettlement / BillingSettlement 边界处理 `balance_time`。当前后端落地口径如下：

- 定时任务每分钟扫描 `online` / `offline` 且 `last_heartbeat_at > last_settled_at` 的计时会话，按服务端记录的活跃区间扣减 `balance_time`。
- 客户端主动 `logout` 时，后端会先把当前会话活跃时间推进到登出时间并补结算，再将会话置为离线。
- 结算把余额扣到 0 时，用户状态更新为 `expired`；如果应用未开启 `allow_expired_login`，该用户在线会话同步置为 `offline` 并清理会话缓存。
- 如果应用开启 `allow_expired_login`，余额耗尽后会话可保持在线，但授权决策应进入受限状态。
- `last_settled_at` 是计时结算的幂等游标。后端结算时必须以数据库中的 session 游标重新计算，并在推进游标成功后才扣减余额，避免缓存旧值或并发触发导致重复扣费。
- 定时任务也会扫描已经 `offline` 但仍满足 `last_heartbeat_at > last_settled_at` 的会话，用于兜底处理超时、踢下线、强制离线等路径留下的收尾区间。

SDK 应配合后端提高准确性：

- SDK 按后端返回 `next_heartbeat` 发送心跳，但心跳本身不触发余额扣减语义。
- SDK 不允许客户端自行上报“本次扣几分钟”。
- 后端以服务端时间、session `last_heartbeat_at` 和 `last_settled_at` 结算游标计算可扣减区间。
- SDK 异常退出后，后端通过心跳超时确定最后可结算活跃区间。

建议 usage settlement 策略字段：

| 字段 | 说明 |
|---|---|
| `min_settle_minutes` | 最小结算分钟 |
| `max_settle_minutes_per_run` | 单次最大结算 |
| `sleep_policy` | 系统睡眠是否计费 |
| `idle_policy` | 空闲是否计费 |
| `multi_instance_policy` | 多实例是否分别计费 |

当前后端已经具备独立 usage settlement 服务边界和 logout 补结算触发点。后续 SDK 如需上报运行状态，应通过策略/风险接口扩展，而不是重新塞回 heartbeat。

## 幂等与重试

扣费类请求必须幂等。否则网络超时重试会导致重复扣费。

建议幂等键组成：

```text
app_id:user_id:session_id:feature_code:client_operation_uuid
```

后端幂等记录建议包含：

| 字段 | 说明 |
|---|---|
| `idempotency_key` | 唯一键 |
| `operation_id` | 业务操作 ID |
| `request_hash` | 请求摘要 |
| `result_hash` | 响应摘要 |
| `status` | `pending`、`succeeded`、`failed` |
| `expires_at` | 幂等记录过期时间 |

同一幂等键、同一请求摘要应返回第一次结果；同一幂等键但请求摘要不同，应拒绝。

## 失败与补偿

扣费与业务执行之间存在失败窗口。需要明确规则：

| 场景 | 建议处理 |
|---|---|
| 扣费失败 | 不执行业务功能 |
| 扣费成功，业务成功 | 上报完成 |
| 扣费成功，业务本地失败 | 根据策略决定是否允许补偿 |
| 扣费成功，回传完成失败 | SDK 缓存完成事件稍后重试 |
| 后端超时但实际扣费成功 | 通过幂等查询返回原结果 |
| 离线执行后同步失败 | 禁止继续离线，等待同步 |

补偿不能完全由客户端决定。客户端可以提交失败证据，后端按策略自动补偿或进入人工审核。

## 订单、卡密与余额到账

当前订单和卡密可以为用户增加时长和点数。SDK 侧应只展示后端返回结果，不在本地推断到账。

充值成功后 SDK 应刷新：

- 用户余额。
- 当前计费模式。
- 功能策略版本。
- 离线票据。
- 风控状态。

如果支付成功但余额未刷新，SDK 应提示用户保留订单号，并建议稍后刷新。后端排查应通过 `order_no`、`user_id`、`app_id`、`request_id` 串联。

## 并发会话计费

多设备、多实例和异常退出是计时扣费的核心风险。

建议策略：

| 场景 | 默认处理 |
|---|---|
| 不允许多设备 | 新登录踢掉旧设备或拒绝新设备 |
| 允许多设备 | 每个设备独立 session，后端聚合在线数 |
| 不允许多开 | 同设备只保留一个活跃实例 |
| 允许多开 | 每个实例有 `instance_id`，可按策略分别计费 |
| 心跳超时 | 标记离线，定时结算兜底处理最后未结算区间 |
| 主动登出 | 补结算到登出时间，然后标记离线 |
| 余额耗尽 | 用户过期；未开启过期登录时同步踢下线 |
| 异常退出 | 下次启动上报 `last_shutdown_type` |

计时扣费建议优先保守，避免异常情况下明显多扣；但对于恶意断网逃避扣费，应通过离线策略和风险分处理。

## 审计日志

每次余额变化都应能回答：

- 谁的余额变了？
- 哪个应用？
- 哪个 session 或订单？
- 因为什么功能或事件？
- 变动前后是多少？
- 请求 ID 和操作 ID 是什么？
- 是在线、离线同步、后台手动还是订单到账？

SDK 应在请求中提供 `operation_id`，后端在余额日志、充值日志、扣点日志和风险事件中保留关联。

## 落地阶段

第一阶段：

- SDK 封装现有 `/client/deduct`。
- 给 reason/context 加入功能码。
- 增加 SDK 侧幂等键生成和重试纪律。

第二阶段：

- 后端新增功能策略读取接口。
- SDK 按功能策略执行授权。
- 后端增加幂等记录和操作 ID。

第三阶段：

- 支持离线功能事件回传。
- 支持扣费完成回传和补偿策略。
- 支持按风险动态调整扣费/离线权限。

