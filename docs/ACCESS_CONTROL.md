# HexLM 权限边界

本文档记录 HexLM 当前的路由边界和敏感业务操作边界。它是给维护者和贡献者看的事实护栏：这里列出的公开入口是有意公开，不是漏加认证；受保护入口不能绕过对应中间件和业务作用域检查。

## 路由边界

| 边界 | 路由 | 调用方 | 保护方式 |
|---|---|---|---|
| 管理员 API | `/api/v1/*` | 管理后台管理员 | `AdminAuthMiddleware`、owner/app 作用域检查、写操作限流 |
| 代理门户 API | `/api/v1/agent/*` | 已登录代理 | `AgentAuthMiddleware`、代理身份、授权应用范围 |
| MCP | `/mcp` | 持有 MCP Token 的管理员或代理 | `MCPAuthMiddleware` 每次请求复核令牌与账户；按角色与令牌权限发现工具；作用域同后台与代理门户，见下文「MCP 工具」 |
| 公开商城 | `/api/shop/*` | 未登录购买页访问者 | 应用 active、商城启用、仅 active 记录、限流 |
| 支付回调 | `/payment/callback/*` | 支付平台 | 公开入口、渠道配置查询、平台通知验签、订单幂等处理 |
| 文档与健康检查 | `/api/docs/*`、`/ping`、`/health`、`/ready` | 浏览器、工具、探针 | 限流和最小响应字段 |

原有的 `/client`、`/public/client` 终端接口已经移除，新终端协议上线时再把它的边界补进这张表。

## 敏感操作清单

| 操作类型 | 代表路由 | 必要 guard 或追踪 |
|---|---|---|
| 应用删除与密钥 | `DELETE /api/v1/apps/:id`、`POST /api/v1/apps/:id/secrets`、`POST /api/v1/apps/:id/regenerate` | 管理员认证、owner 作用域、必要时显式确认，破坏性或密钥操作写入 `OperationLog` |
| 版本与代码签名 | `/api/v1/apps/:id/versions`、`/api/v1/apps/:id/code-sign-key`、`/api/v1/apps/versions/:id/*` | 管理员 owner 作用域，软件线必须属于调用者，列表、发布与登记公钥对别人的线回 403，别人的版本与不存在一样回 404；发布、吊销、删除、登记与更换代码签名公钥、交清单都写入 `OperationLog`；更换代码签名公钥要在请求体里重复现用公钥指纹的前 8 位；平台只存会长的代码签名公钥与会长签好的清单，从不经手私钥；清单交上来先验签，再核对线、版本、版本号、版本码与平台，验不过回 400，先验接口（`/manifest/check`）不保存 |
| 用户档案 | `/api/v1/license/users/*`、`/api/v1/agent/license/users/*` | 管理员 owner 作用域；新建账号、重置口令、给纯第三方身份设置账密、解绑第三方、人工冻结与解冻、解除风控处置、挂失硬件狗、注销和单人导出都写入 `OperationLog`；解除处置只给会长，只解生效中的风控处置与吊销换机码留下的限制（人工冻结仍走解冻，其余回 409）；解绑第三方不许解掉最后一种登录方式（回 409，先设置账密）；注销需在请求体里重复身份 ID。代理只看授权应用上兑换过自己批次卡密的身份，未授权的应用回 403，别人的用户与不存在一样回 404；兑换记录只含自己批次的卡；重置口令与设置账密要会长在代理的 `granted_cfg` 里开 `UserPwdReset`，挂失硬件狗要开 `DogSwap`，解绑第三方要开 `OAuthUnbind`，否则回 403，成功时写入以代理为操作人的 `OperationLog` |
| 卡密 | `/api/v1/license/cards/*`、`/api/v1/agent/license/cards/*` | 管理员 owner 作用域；后台不显示卡号，卡号只在发试用卡当次的响应里出现；发试用卡受试用卡上限约束（按线算，会长与游商合计）；吊销整批要在请求体里重复订单号；发卡与吊销写入 `OperationLog`。代理只看授权应用上自己的批次（订单记着这个代理），别的批次与不存在一样回 404；代理可以发试用卡、按卡号查自己批次的卡，不能吊销 |
| 企业用户 | `/api/v1/license/enterprises/*` | 管理员 owner 作用域，企业所在的线必须属于调用者，别人的企业回 403；共用账号与重置口令的口令、共用卡号都由服务端生成，只在当次响应里出现；删除企业要先停用并在请求体里重复企业名，注销单套共用凭据要重复它的名字（用户名、狗号或身份 ID 前八位），处置未到期回 409；移出名单只断这家企业的会话；企业管理账号（`/admins`）是 `users` 里角色为 `org_admin`、带 `organization_id` 的后台账号，口令由服务端生成、只在当次响应里出现，重置、停用与删除都当场让它退出后台，系统账号页看不到也改不了它们；删除企业或软件线时一并删除；开企业、改席位与到期、停用启用、删除、建与注销共用凭据、重置口令、名单增删、删除设备与管理账号的增删改都写入 `OperationLog`，目标是企业 ID；会长的操作日志（`/api/v1/logs/operation`）也列出名下各线企业管理账号做的事，带 `organization_id` 时只看这家企业，企业不属于调用者回 403 |
| 企业管理门户 | `/api/v1/org/*` | 角色为 `org_admin` 的后台账号，走同一个 `/auth/login` 与后台会话；只作用于账号所属的那一家企业，路径里不带企业 ID；别的角色的 token 回 403；所属企业停用照样能进，企业已删除回 403；看不到机器的 IP 与归属地；能重置共用口令、名单增删、删除设备、看席位记录，不能建或注销共用凭据、不能改企业；写操作的 `OperationLog` 操作人是这个账号，目标是企业 ID；本企业的操作日志（`/enterprise/logs`）列出会长与企业管理对这家企业做的事，不含 IP |
| 动态配置 | `/api/v1/cloud/vars/*` | 管理员 owner 作用域，软件线必须属于调用者，列表与新建对别人的线回 403，别人的键与不存在一样回 404；只管线级云变量，终端用户自己存的用户级键后台看不到，`/user-keys` 只报同名用户级键的人数；功能锁只收这条线用到的功能码；新建、修改、删除写入 `OperationLog`，说明只写键名不写值 |
| 直链托管 | `/api/v1/cloud/links/*` | 管理员 owner 作用域，软件线必须属于调用者，列表与新建对别人的线回 403，别人的直链与不存在一样回 404；只收完整的 http 或 https 地址（不带账号口令），平台只存这串地址、从不访问它；功能锁只收这条线用到的功能码；新建、修改、删除写入 `OperationLog`，说明只写键名 |
| 遥测查询 | `/api/v1/cloud/telemetry/*` | 管理员 owner 作用域，只读，软件线必须属于调用者，别人的线回 403；只列这条线上终端报的事件，每条带用户名或凭据名与用户 ID，不带 IP；游标喂错回 400，不从头静默重来 |
| 商品、订单、促销 | `/api/v1/market/*`、`/api/v1/promotions/*`、`/api/shop/*` | 写操作需要管理员 owner 作用域；公开商城只读 active 且启用商城的数据；订单状态变化使用 `OrderAuditLog` 或等价服务记录 |
| 支付渠道 | `/api/v1/payment/channels/*` | 管理员 owner 作用域；证书、配置、删除操作不能暴露其他 owner 的渠道 |
| 代理与供货订单 | `/api/v1/agents/*`、`/api/v1/agent/supply/orders/*` | 管理员 owner 作用域管理代理；委托权限 `granted_cfg` 只接受 `UserPwdReset`、`DogSwap`、`OAuthUnbind`；代理门户只能操作自身和授权应用；余额变化写入 `BalanceLog`。供货单响应不含卡号，只有批次号与各状态张数；代理按单取还能兑换的卡号（`POST /api/v1/agent/supply/orders/:id/codes`），每次取到卡号都写一行提卡记录（`/api/v1/agents/audit` 列出，不含卡号）和以代理为操作人的 `OperationLog` |
| 系统安全 | `/api/v1/system/security*`、`/api/v1/system/configs/*` | 管理员认证、限流，安全配置和密钥动作需要操作日志 |
| 后台账户管理 | `/api/v1/system/accounts/*` | 管理员认证；角色、状态、密码、会话和验证邮件等敏感操作写入 `OperationLog`，禁止绕过最后管理员保护 |
| 系统网络钩子 | `/api/v1/system/webhooks/*`、`/api/v1/system/webhook-deliveries/*` | 管理员认证、限流；敏感渠道配置脱敏，测试、重放和删除操作写入 `OperationLog` |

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
