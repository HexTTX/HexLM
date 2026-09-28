# HexLM 权限边界

本文档记录 HexLM 当前的路由边界和敏感业务操作边界。它是给维护者和贡献者看的事实护栏：这里列出的公开入口是有意公开，不是漏加认证；受保护入口不能绕过对应中间件和业务作用域检查。

## 路由边界

| 边界 | 路由 | 调用方 | 保护方式 |
|---|---|---|---|
| 管理员 API | `/api/v1/*` | 管理后台管理员 | `AdminAuthMiddleware`、owner/app 作用域检查、写操作限流 |
| 代理门户 API | `/api/v1/agent/*` | 已登录代理 | `AgentAuthMiddleware`、代理身份、授权应用范围 |
| MCP | `/mcp` | 持有 MCP Token 的管理员或代理 | `MCPAuthMiddleware` 每次请求复核令牌与账户；按角色与令牌权限发现工具；作用域同后台与代理门户，见下文「MCP 工具」 |
| 客户端公开 API | `/client/register`、`/client/login`、公开账号/卡密查询、重置流程 | 带应用凭据的 SDK 客户端 | `ClientAuth`，按应用配置走响应加密 |
| 客户端会话 API | `/client/user`、`/client/access/decision`、`/client/recharge`、`/client/deduct`、云配置、云推送、用户存储 | 带应用凭据和 session token 的 SDK 客户端 | `ClientAuth`、`SessionAuth`，按应用配置走响应加密 |
| 公开商城 | `/api/shop/*` | 未登录购买页访问者 | 应用 active、商城启用、仅 active 记录、限流 |
| 支付回调 | `/payment/callback/*` | 支付平台 | 公开入口、渠道配置查询、平台通知验签、订单幂等处理 |
| 文档与健康检查 | `/api/docs/*`、`/ping`、`/health`、`/ready` | 浏览器、工具、探针 | 限流和最小响应字段 |

## 敏感操作清单

| 操作类型 | 代表路由 | 必要 guard 或追踪 |
|---|---|---|
| 应用删除与密钥 | `DELETE /api/v1/apps/:id`、`POST /api/v1/apps/:id/secrets`、`POST /api/v1/apps/:id/regenerate` | 管理员认证、owner 作用域、必要时显式确认，破坏性或密钥操作写入 `OperationLog` |
| 用户档案 | `/api/v1/license/users/*`、`/api/v1/agent/license/users/*` | 管理员 owner 作用域；新建账号、重置口令、人工冻结与解冻、挂失硬件狗、注销和单人导出都写入 `OperationLog`；注销需在请求体里重复身份 ID。代理只看授权应用上兑换过自己批次卡密的身份，未授权的应用回 403，别人的用户与不存在一样回 404；兑换记录只含自己批次的卡；重置口令与挂失硬件狗分别要会长在代理的 `granted_cfg` 里开 `UserPwdReset`、`DogSwap`，否则回 403，成功时写入以代理为操作人的 `OperationLog` |
| 卡密 | `/api/v1/license/cards/*`、`/api/v1/agent/license/cards/*` | 管理员 owner 作用域；后台不显示卡号，卡号只在发试用卡当次的响应里出现；发试用卡受试用卡上限约束（按线算，会长与游商合计）；吊销整批要在请求体里重复订单号；发卡与吊销写入 `OperationLog`。代理只看授权应用上自己的批次（订单记着这个代理），别的批次与不存在一样回 404；代理可以发试用卡、按卡号查自己批次的卡，不能吊销 |
| 商品、订单、促销 | `/api/v1/market/*`、`/api/v1/promotions/*`、`/api/shop/*` | 写操作需要管理员 owner 作用域；公开商城只读 active 且启用商城的数据；订单状态变化使用 `OrderAuditLog` 或等价服务记录 |
| 支付渠道 | `/api/v1/payment/channels/*` | 管理员 owner 作用域；证书、配置、删除操作不能暴露其他 owner 的渠道 |
| 代理与供货订单 | `/api/v1/agents/*`、`/api/v1/agent/supply/orders/*` | 管理员 owner 作用域管理代理；委托权限 `granted_cfg` 只接受 `UserPwdReset`、`DogSwap`；代理门户只能操作自身和授权应用；余额变化写入 `BalanceLog`。供货单响应不含卡号，只有批次号与各状态张数；代理按单取还能兑换的卡号（`POST /api/v1/agent/supply/orders/:id/codes`），每次取到卡号都写一行提卡记录（`/api/v1/agents/audit` 列出，不含卡号）和以代理为操作人的 `OperationLog` |
| 系统安全 | `/api/v1/system/security*`、`/api/v1/system/configs/*`、`/api/v1/system/error-code-mappings/*` | 管理员认证、限流，安全配置和密钥动作需要操作日志 |
| 后台账户管理 | `/api/v1/system/accounts/*` | 管理员认证；角色、状态、密码、会话和验证邮件等敏感操作写入 `OperationLog`，禁止绕过最后管理员保护 |
| 系统网络钩子 | `/api/v1/system/webhooks/*`、`/api/v1/system/webhook-deliveries/*` | 管理员认证、限流；敏感渠道配置脱敏，测试、重放和删除操作写入 `OperationLog` |
| 客户端账号状态 | `/client/access/decision`、`/client/recharge`、`/client/deduct`、`/client/unbind`、`/client/storage/*` | 应用认证、会话认证、用户/app 作用域，授权决策只读；充值、扣点、解绑需要业务记录 |

## MCP 工具

MCP 令牌只做后台与代理门户本来就能做的事，作用域相同：管理员只到自己名下的应用，代理只到授权应用上自己带来的客户与自己的批次，别人的用户或卡与不存在一样回"未找到"。`read_only` 令牌只能发现读工具；写工具要 `operations` 令牌，代理的写工具与门户共用限流；标为破坏性的工具要 `confirm:true` 和 `reason`。每次调用都写一行 `mcp`/`tools_call` 的 `OperationLog`（不记参数），写工具成功后另写一行与后台同样的业务 `OperationLog`（详情带"（MCP）"），代理的这两行都进会长的操作日志。

后台需要重新认证的能力（吊销卡密、注销用户、退款、登记收款、轮换应用密钥、重置应用密钥）不对 MCP 令牌开放。

| 工具 | 角色 | 级别 | 说明 |
|---|---|---|---|
| `list_users`、`get_user`、`search_user` | 管理员、代理 | 读 | 用户档案，联系方式打码，不显示卡号 |
| `list_card_batches`、`card_stats` | 管理员、代理 | 读 | 按批次列卡、按状态计张数，不含卡号 |
| `query_card` | 管理员、代理 | 读 | 按卡号查状态与所在批次，不回卡号 |
| `audit_records` | 管理员 | 读 | 提卡记录（`card_fetch_records`），不含卡号 |
| `list_supply_orders` | 管理员、代理 | 读 | 供货单，不含卡号 |
| `dashboard_stats`、`sales_stats`、`balance_records`、`system_status` | 按工具 | 读 | 统计与状态 |
| `agent_dashboard_stats`、`list_apps`、`list_products`、`product_stats`、`supply_order_stats`、`sales_records`、`balance_stats` | 代理 | 读 | 只算这个代理自己的数据 |
| `create_user` | 管理员 | 低风险 | 同后台新建账号，不带权益；不传口令时生成一个，只在返回里给一次 |
| `reset_password` | 管理员、代理 | 低风险 | 仅账号；新口令由服务端生成，只在返回里给一次；代理要有 `UserPwdReset` 委托权限 |
| `issue_trial_cards` | 管理员、代理 | 低风险 | 发试用卡，计入试用卡上限，卡号只在返回里给一次；代理只在授权应用上发，批次记在他名下 |
| `hold_user` | 管理员 | 破坏性 | 人工冻结并下线会话，写处置记录 |
| `release_user` | 管理员 | 低风险 | 解除人工冻结 |
| `create_supply_order` | 代理 | 低风险 | 用余额下供货单 |
| `reconcile_payment`、`cancel_order` | 管理员 | 破坏性 | 按支付渠道结果核对订单、取消未付订单 |

## 公开入口规则

公开不等于无保护：

- 商城路由必须先确认应用存在、状态 active 且已启用商城。
- 商城商品、促销、支付渠道读取必须排除 inactive 或 soft-deleted 记录。
- 商城订单状态响应必须保持最小字段，不能返回渠道配置、支付密钥、卡密、管理员备注、token 或私钥。
- 支付回调保持无登录访问，因为调用方是支付平台；它依赖平台验签和订单幂等，不依赖登录态。
- 健康检查和文档接口不能返回密钥、token、卡密、数据库凭据，或非公开部署事实的文件系统路径。

## 回归测试期望

新增受保护路由时，至少覆盖以下边界之一：

- 缺少凭据时，请求在 handler 修改数据前被拒绝。
- 其他角色的有效凭据不能跨入口使用。
- 同角色但不同 owner、agent、app、card、order 或 channel 作用域不能互相修改。
- 公开读取保持最小字段，并排除 inactive 或 soft-deleted 记录。
