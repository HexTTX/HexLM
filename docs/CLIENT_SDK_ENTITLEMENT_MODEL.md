# Client SDK Entitlement Model

本文定义 HexLM 后续可吸收的权益模型。它借鉴 Ghost 的 tier、member、offer、content access 思路，但落地目标不是内容站会员系统，而是更适合 HexLM 的软件授权、SDK 执行、余额扣减、离线票据和风控闭环。

当前 HexLM 已经有应用、用户、商品、订单、卡密、代理供货、时长余额、点数余额和会话扣费。缺口在于：这些资产和交易还没有统一抽象成“用户当前拥有什么权益”。SDK 如果只看余额，会难以表达套餐、版本、功能权限、离线能力、赠送权益、代理专供权益和未来订阅。

## 设计目标

- 保留现有 `balance_time` / `balance_points`，不推翻预付费余额底座。
- 在余额之上增加权益层，让 SDK 判断“能不能用”，而不是只判断“还有多少钱”。
- 让商品、卡密、订单、代理供货、促销、试用和人工补偿都能授予统一的权益。
- 支持计时、计点、功能授权、离线宽限、多设备策略和风险策略组合。
- 为未来订阅、套餐升级、渠道专属套餐和企业授权预留模型。

## 核心概念

### Plan / Tier

`Plan` 或 `Tier` 表示一个可购买、可发放、可展示的授权套餐。它回答“用户买到的是什么档位”。

示例：

| Plan | 适用场景 |
|---|---|
| `trial` | 新用户试用 |
| `basic` | 基础功能、低价入门 |
| `pro` | 完整功能、允许离线 |
| `enterprise` | 多设备、长离线、强审计 |
| `agent_supply` | 代理渠道专属供货 |

建议字段：

| 字段 | 说明 |
|---|---|
| `plan_id` | 套餐 ID |
| `app_id` | 所属应用 |
| `code` | 稳定编码，如 `pro` |
| `name` | 展示名称 |
| `description` | 套餐说明 |
| `visibility` | `public`、`hidden`、`agent_only`、`admin_only` |
| `status` | `active`、`inactive`、`archived` |
| `sort_order` | 展示排序 |
| `created_at` / `updated_at` | 审计时间 |

Plan 不直接等于商品。一个 Plan 可以被多个商品售卖，也可以由卡密、代理供货、试用或后台人工授予。

### Benefit

`Benefit` 表示 Plan 包含的权益项。它回答“这个套餐包含什么能力”。

建议类型：

| 类型 | 说明 |
|---|---|
| `time_balance` | 授予时长余额 |
| `points_balance` | 授予点数余额 |
| `feature_access` | 授予某些功能 |
| `offline_access` | 允许离线宽限 |
| `device_policy` | 设备数、多开、换绑策略 |
| `risk_policy` | 风险阈值或安全等级 |
| `support_level` | 客服或企业支持级别 |
| `version_channel` | 可访问的版本通道 |

建议字段：

| 字段 | 说明 |
|---|---|
| `benefit_id` | 权益项 ID |
| `plan_id` | 所属 Plan |
| `type` | 权益类型 |
| `value` | 结构化 JSON，例如点数、分钟、功能列表 |
| `merge_policy` | 多个权益叠加时如何合并 |
| `expires_with_grant` | 是否随授权授予记录过期 |

### LicenseGrant

`LicenseGrant` 表示一次具体授权授予。它回答“这个用户为什么拥有这项权益”。

授予来源可以是：

| 来源 | 说明 |
|---|---|
| `order` | 用户购买商品后发放 |
| `card` | 卡密激活或充值 |
| `trial` | 试用发放 |
| `agent_supply` | 代理供货 |
| `admin_adjust` | 后台人工调整 |
| `promotion` | 促销赠送 |
| `compensation` | 补偿发放 |
| `subscription` | 未来订阅周期发放 |

建议字段：

| 字段 | 说明 |
|---|---|
| `grant_id` | 授权授予 ID |
| `app_id` | 应用 ID |
| `user_id` | 授予给哪个授权用户 |
| `plan_id` | 关联 Plan，可为空 |
| `source_type` | 来源类型 |
| `source_id` | 来源对象 ID |
| `status` | `active`、`expired`、`revoked`、`pending` |
| `starts_at` | 生效时间 |
| `expires_at` | 过期时间，可为空 |
| `issued_by` | 系统、管理员、代理或订单 |
| `metadata` | 额外上下文 |

LicenseGrant 是审计核心。后续客服排查时，不只看余额，还能看到用户权益来自哪张订单、哪张卡、哪个代理或哪次补偿。

### Entitlement

`Entitlement` 是系统计算出来的当前有效权益。它回答“此刻用户实际能用什么”。

它可以由一个或多个 `LicenseGrant` 汇总而来，也可以包含余额、设备、风险和应用策略的最终结果。

示例：

```json
{
  "can_login": true,
  "can_run": true,
  "can_offline": true,
  "allowed_features": ["basic_query", "export_pdf"],
  "billing_mode": "points",
  "balance_time": 120,
  "balance_points": 300,
  "max_devices": 2,
  "risk_level": "low"
}
```

Entitlement 不一定需要长期落表。早期可以实时计算；后续为性能和审计可增加缓存表。

### FeatureAccess

`FeatureAccess` 定义某个功能如何授权和扣费。它回答“这个功能谁能用、怎么扣、能不能离线”。

建议字段：

| 字段 | 说明 |
|---|---|
| `feature_code` | 稳定功能码 |
| `required_plan` | 需要的 Plan，可为空 |
| `required_benefit` | 需要的 Benefit，可为空 |
| `billing_type` | `none`、`points`、`time`、`both` |
| `points_cost` | 点数成本 |
| `time_cost` | 时长成本 |
| `allow_offline` | 是否允许离线 |
| `risk_max_level` | 允许的最高风险等级 |
| `complete_required` | 是否要求 SDK 回传执行结果 |

SDK 不应该直接暴露“扣几点”的自由接口给业务代码。更好的入口是：

```text
authorizeFeature(feature_code, quantity, context)
```

后端根据 Entitlement 和 FeatureAccess 返回 AccessDecision。

### BalanceAsset

`BalanceAsset` 是余额资产。当前项目已经有：

- `balance_time`
- `balance_points`

后续可以把余额资产概念化，但不一定马上拆表。关键是明确：余额是资产，不是完整权益。

余额能回答：

- 还有多少分钟？
- 还有多少点？

余额不能单独回答：

- 是否允许离线？
- 是否允许多设备？
- 是否允许使用企业功能？
- 是否处于高风险限制？
- 这个余额来自哪里？

### AccessDecision

`AccessDecision` 是 SDK 每次关键动作前拿到的最终决策。它回答“现在能不能做这件事”。

建议响应：

| 字段 | 说明 |
|---|---|
| `allowed` | 是否允许 |
| `reason` | 稳定原因码 |
| `message` | 用户可见文案 |
| `decision_id` | 决策 ID，便于审计 |
| `feature_code` | 功能码 |
| `settled_time` | 本次结算时长（由 usage settlement 返回，不由 heartbeat 返回） |
| `deducted_points` | 本次扣点 |
| `balance_time` | 最新时长余额 |
| `balance_points` | 最新点数余额 |
| `offline_ticket` | 可选，刷新后的离线票据 |
| `risk_action` | 风控动作 |
| `complete_required` | 是否需要执行结果回传 |

SDK 应以 AccessDecision 为准，而不是本地自行拼接余额和策略。

当前已落地的最小版本是只读 `AccessDecision` service/API：

- `POST /client/access/decision` 已在客户端会话路由中注册，需要 `ClientAuth + SessionAuth + ResponseEncryption`。
- 当前决策依据包括应用状态、用户状态、会话状态、`billing_mode`、`balance_time`、`balance_points` 和 `allow_expired_login`。
- 当前支持 `run` 与 `feature` 两类动作；`feature` 必须传 `feature_code`。
- 当前接口不扣减余额、不写会话、不生成 `decision_id`、不签发 `offline_ticket`，也不执行风险评分。
- Plan、Benefit、LicenseGrant、FeatureAccess、离线票据和风险动作仍是后续能力，不能按已实现能力对外承诺。

## 与现有模型的关系

### App

当前 `App` 仍然是授权策略的根：

- `billing_mode` 决定默认计费口径。
- `login_mode` 决定登录方式。
- `heartbeat_interval` 决定在线心跳。
- `allow_multi_device`、`allow_multi_instance` 决定并发边界。
- `allow_trial`、`trial_time`、`trial_points` 决定试用发放。

后续 Plan 可以覆盖或细化部分策略。例如应用默认不允许离线，但 `pro` Plan 可以允许 60 分钟离线宽限。

### LicenseUser

当前 `LicenseUser` 保留：

- 账号身份。
- 设备绑定。
- 用户状态。
- 时长余额。
- 点数余额。
- 试用标记。

后续新增权益层后，LicenseUser 不需要承载所有授权细节。用户是否能用某个功能，应由 `LicenseUser + App + Grants + Plan + Risk + Balance` 共同计算。

### Product

当前 Product 有 `type`、`price`、`time_value`、`points_value`。后续可以增加 `plan_id` 或 `grant_template_id`。

推荐演进：

| 当前商品 | 后续语义 |
|---|---|
| 时长商品 | 购买后授予 `time_balance` Benefit |
| 点数商品 | 购买后授予 `points_balance` Benefit |
| 组合商品 | 购买后授予多个 Benefit |
| 套餐商品 | 购买后授予某个 Plan 的 LicenseGrant |

这样商品可以继续卖余额，也可以卖套餐权益。

### Card

卡密可以分成两类：

| 类型 | 说明 |
|---|---|
| 余额卡 | 增加时长或点数 |
| 权益卡 | 授予某个 Plan 或 FeatureAccess |

当前卡密已有 `time_value` 和 `points_value`，可以先保持。后续如果要支持“专业版月卡”“企业离线卡”“功能解锁卡”，就需要卡密关联 Plan 或 Grant 模板。

### Order

订单不应该只表示支付成功，也应该能追踪最终授予了什么权益。

建议订单发货后记录：

- 充值了多少时长。
- 充值了多少点数。
- 授予了哪个 Plan。
- 创建了哪些 LicenseGrant。
- 是否刷新了离线票据。

### AgentSupply

代理供货最适合接入 Plan/Tier。

代理不应只能供货“多少点/多少分钟”，还可以供货：

- 基础版月卡。
- 专业版年卡。
- 某地区专供套餐。
- 指定功能包。
- 企业设备包。

供货订单扣代理余额，终端用户收到 LicenseGrant。

## 权益计算流程

建议服务端计算 AccessDecision：

1. 加载 App。
2. 加载 LicenseUser。
3. 加载用户 active LicenseGrant。
4. 汇总 Plan 和 Benefit。
5. 合并现有余额。
6. 应用设备策略。
7. 应用风险策略。
8. 应用功能策略。
9. 判断是否扣费。
10. 返回 AccessDecision。

伪流程：

```text
decision = evaluateAccess(app, user, action)
if action == "login":
    check user status, device policy, balance or grant
if action == "feature":
    check feature access, risk, balance, idempotency
if action == "offline":
    check offline benefit, ticket policy, risk
return decision
```

## 权益合并规则

用户可能同时拥有多个权益，例如试用 + 购买 + 补偿。必须明确合并规则。

| 权益 | 合并建议 |
|---|---|
| 时长余额 | 累加 |
| 点数余额 | 累加 |
| 功能访问 | 取并集 |
| 最大设备数 | 取最大值 |
| 离线宽限 | 取更严格或更高档，按应用策略决定 |
| 风险阈值 | 取更严格 |
| 版本通道 | 取并集，但高风险可降级 |

高价值安全策略不建议简单取最大值。例如企业 Plan 允许长离线，但设备风险高时仍应禁止离线。

## 状态模型

LicenseGrant 状态：

| 状态 | 说明 |
|---|---|
| `pending` | 已创建但未生效 |
| `active` | 当前有效 |
| `expired` | 已过期 |
| `revoked` | 被撤销 |
| `consumed` | 一次性权益已使用 |

Entitlement 状态：

| 状态 | 说明 |
|---|---|
| `valid` | 可用 |
| `limited` | 部分能力受限 |
| `expired` | 权益耗尽或过期 |
| `blocked` | 被风险或状态阻断 |
| `sync_required` | 需要联网同步 |

## SDK 视角

SDK 不需要理解全部数据库模型。SDK 只需要拿到：

- 当前用户摘要。
- 当前余额摘要。
- 可用功能策略。
- 离线票据。
- AccessDecision。
- 风险动作。

SDK 对业务代码暴露的理想 API：

```text
login(credentials)
getCurrentEntitlement()
authorizeFeature(feature_code, quantity, context)
startHeartbeat()
enterOfflineIfAllowed()
syncOfflineEvents()
logout()
```

业务代码不直接调用扣点，不直接判断套餐，不直接解析离线票据。

## 管理端视角

后续后台可以增加：

- 套餐管理。
- 套餐权益配置。
- 商品关联套餐。
- 卡密关联套餐。
- 用户权益详情。
- 权益发放记录。
- 权益撤销。
- 功能授权策略。
- 离线策略配置。

首期不需要全部做完。可以先在后端模型和 SDK 协议中预留，再逐步补 UI。

## 与 Ghost 思路的取舍

适合吸收：

- Tier/Plan 作为可购买档位。
- Benefit 作为权益描述。
- Offer/Promotion 围绕权益而不是只围绕价格。
- API 版本化和稳定响应契约。
- 用户权限与集成权限分离。

不适合照搬：

- 内容访问模型不能直接等同软件功能授权。
- 邮件免密登录不适合作为客户端软件主授权方式。
- 纯 Stripe subscription 状态不能替代本项目已有卡密、余额、代理供货和设备绑定。

HexLM 应吸收的是“权益层”思想，而不是 Ghost 的具体业务形态。

## 推荐落地顺序

1. 先写文档和 OpenSpec，确定 Entitlement 词汇和边界。
2. 在不改现有余额逻辑的情况下，新增只读 AccessDecision 服务。
3. 把 SDK 的功能授权入口改为请求 AccessDecision。
4. Product/Card/Order 逐步支持关联 Plan。
5. 新增 LicenseGrant 记录授权来源。
6. 后台增加用户权益详情页。
7. 最后再做订阅、Offer、企业套餐等高级能力。

## 风险

- 过早引入完整套餐系统会增加复杂度。
- 如果没有 SDK 执行层，权益模型只会停留在后台配置。
- 如果 Entitlement 与余额状态双写，容易产生不一致。
- 如果 Product、Card、Order 同时各自实现权益逻辑，会形成重复规则。

因此建议先做“决策服务”，再逐步迁移发放来源。
