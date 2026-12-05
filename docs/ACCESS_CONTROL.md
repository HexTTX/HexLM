# HexLM 权限边界

本文档记录 HexLM 当前的路由边界和敏感业务操作边界。它是给维护者和贡献者看的事实护栏：这里列出的公开入口是有意公开，不是漏加认证；受保护入口不能绕过对应中间件和业务作用域检查。

## 路由边界

| 边界 | 路由 | 调用方 | 保护方式 |
|---|---|---|---|
| 管理员 API | `/api/v1/*` | 管理后台管理员 | `AdminAuthMiddleware`、`AdminAuthorizationMiddleware`（4 角色细粒度权限矩阵，见下文）、owner/app 作用域检查、写操作限流 |
| 控制台认证与 MFA | `/auth/*`（含 `/auth/login/mfa`、`/auth/passkey/login/*`、`/auth/me/mfa/*`）与 `/api/install/*` | 浏览器 / 管理员 | 登录、Passkey/TOTP 双因素认证与首次安装；登录与 MFA 校验受限流与失败退避保护；`/auth/me/mfa/*` 需已登录会话；`/api/install/*` 仅未安装前放行 |
| 第三方扫码回调 | `GET /api/oauth/callback/:issuer` | 微信/QQ/抖音开放平台回调浏览器 | 校验一次性 `state` 票据与有效期，按回调完成终端扫码登录/绑定/注册 |
| 代理门户 API | `/api/v1/agent/*` | 已登录代理 | `AgentAuthMiddleware`、代理身份、授权应用范围 |
| 企业门户 API | `/api/v1/org/*` | 已登录企业管理员（`org_admin`） | `AdminAuthMiddleware` + 企业归属校验；仅作用于本账号所属企业，详见下文「企业管理门户」 |
| MCP | `/mcp` | 持有 MCP Token 的管理员或代理 | `MCPAuthMiddleware` 每次请求复核令牌与账户；按角色与令牌权限发现工具；作用域同后台与代理门户，见下文「MCP 工具」 |
| 网店地址 | `GET /store/:storeId` | 浏览器 | 只回网店页面，不带会话：现用的专属链接给页面，换过或收回的 301 到同一归属方现用的那条（游商已没有链接的跳会长那条，查询串照带），查不到与已删的线一样回 404；按来源 IP 单独限流，超了回 429，不占后台写操作的额度 |
| 网店买家接口 | `GET /api/store/:storeId`、`POST /api/store/:storeId/quote`、`POST /api/store/:storeId/orders`、`GET /api/order/:purchaseId`、`POST /api/order/:purchaseId/pay`、`POST /api/order/:purchaseId/refund` | 网店买家（匿名） | 不带会话、不验 CSRF，订单页地址里的 PurchaseID 就是凭证；价格由服务端按价目现算、游商由链接定，请求里不收这两样；网店只卖开给网店的价目，分版本的只卖售卖中的版本，暂停营业（商城总闸关、线停用、游商总闸关时的游商链接）不收单；错误照接口契约回 `{ code, message }`，查不到回 50 配 404；订单的应答带 no-store、no-referrer、noindex，卡号只给还能兑换的卡，代理层不压缩 `/api/order/`；跟网店地址同一个按 IP 的桶；另按来源（IPv4 地址或 IPv6 的 /64）计下单与发起付款的次数和查不到的订单，下单或查不到的用到额度一半起要先答图形验证码（回 66 附题，答案放请求头 `X-Human-Proof`），满额回 64 带可以再试的时刻，同一来源看过的订单照常可查 |
| 商城公告 | `GET /api/store/:storeId/notice`、`GET /api/store/notice-image/:name` | 网店买家（匿名） | 只读；公告关着、没内容或商城关着都回空壳，草稿不外露；客服图的地址只有平台给的随机文件名，按已保存的公告找到所在的线，还没保存进公告的图不给；可缓存五分钟；跟网店地址同一个按 IP 的桶 |
| 订单页与付款回跳 | `GET /order/:purchaseId`、`GET /pay/back/:ticket` | 浏览器 | 订单页有这一单回页面、查不到回页面带 404，都带 no-store、no-referrer、noindex；查不到的跟订单接口一起计数，过半后页面不再查、交给订单接口问验证码，满额回页面带 429；手机网页付完带一次性短票回来，短票只存哈希、只在支付窗口内认，认得就 302 到订单页，渠道那边见不到 PurchaseID |
| 收款回调 | `POST /pay/notify/:merchant_config_id` | 微信支付、支付宝与云购的服务器 | 不带会话、不验 CSRF；按路径里的收款配置 ID 取那套配置的钥验签，支付宝另核 AppID 与卖家号，云购另核商户号；验不过、对不上或处理不了都回渠道认作失败的应答让它重发，只有入账或记下收款差异之后才回成功；请求体上限 1 MB；限流交给反向代理 |
| 终端协议 | `POST /term` | 终端（经平台出的 SDK） | 不带 Cookie 会话、不验 CSRF；每个请求是一个加密帧，首次认证与会话重建用软件版本的密钥，日常请求要过签名、时间窗、会话限流、防重放与解密，注册与找回也在帧里走；能认出是帧的一律回 200，结果写在帧里的状态码上，认不出的回 400 空体，不给探测的人线索；请求体超过 `terminal_protocol.size_cap_bytes` 回尺寸超限的帧；按来源 IP 每分钟限流，连续发坏帧的来源暂时挡住；反向代理另有每 IP 限流，请求体上限 16 MB |
| 托管直传 | `PUT /api/xfer/:token`、`GET /api/xfer/:token` | 终端（拿着终端协议里签出的地址） | 不带会话；地址里的签名凭证就是全部授权，只认签出时定的那一个文件、那一种方法，过期作废（默认 10 分钟）；上传的 Content-Length 必须等于签出时报的大小，落盘前加密；同时进行的传输有上限，满了直接拒绝、不排队；按来源 IP 限流；反向代理的请求体上限 10 MB |
| 健康检查 | `/ping`、`/health`、`/ready` | 工具、探针 | 限流和最小响应字段；`/ready` 同时校验数据库与 `redis.required=true` 时的 Redis 连通性 |

## 管理端角色权限矩阵（RBAC）

`AdminAuthorizationMiddleware` 对 `/api/v1/*` 按账号角色执行细粒度权限校验，前端管理台同步按角色隐藏无权限菜单与写操作：

| 角色 | 定位 | 核心权限边界 |
|---|---|---|
| `super_admin` | 超级管理员（安装向导创建的首个账号） | 全量权限，含系统账户管理、收款配置变更（`payment:update`）、退款写入（`refund:write`）、系统诊断（`system:diagnostic`）等高危操作 |
| `admin` | 普通管理员 | 日常业务运营与 `system:update`，**默认禁止** `payment:update`（收款配置修改）、`refund:write`（退款审批/执行）与 `system:diagnostic` |
| `auditor` | 审计员 | 仅限仪表盘（`dashboard:view`）、审计日志（`audit:view`）、账本/对账差异只读（`ledger:read`，不可结案）与退款只读（`refund:view`） |
| `readonly_ops` | 只读运维 | 全站只读查询及运行诊断（`system:diagnostic`），禁止所有业务写操作与结案/退款 |

原有的 `/client`、`/public/client` 终端接口已经移除，由上表的终端协议与托管直传取代。开发文档 `/api/v1/docs/*`（接口文档、SDK 下载、接入指南）属于管理员 API，要登录并有 `admin:docs:read`，原来公开的 `/api/docs/*` 已经下线。旧网店（`/api/shop/*`）连同原来的公告图片地址都随商城改版下线，网店由上表的网店地址、网店买家接口与订单页接管；旧支付回调（`/payment/callback/*`）由上表的收款回调取代。

## 敏感操作清单

| 操作类型 | 代表路由 | 必要 guard 或追踪 |
|---|---|---|
| 应用删除 | `DELETE /api/v1/apps/:id` | 管理员认证、owner 作用域、必要时显式确认，级联删除并清理缓存与关联会话，写入 `OperationLog` |
| 版本与代码签名 | `/api/v1/apps/:id/versions`、`/api/v1/apps/:id/code-sign-key`、`/api/v1/apps/versions/:id/*` | 管理员 owner 作用域，软件线必须属于调用者，列表、发布与登记公钥对别人的线回 403，别人的版本与不存在一样回 404；发布、吊销、删除、登记与更换代码签名公钥、交清单都写入 `OperationLog`；更换代码签名公钥要在请求体里重复现用公钥指纹的前 8 位；平台只存会长的代码签名公钥与会长签好的清单，从不经手私钥；清单交上来先验签，再核对线、版本、版本号、版本码与平台，验不过回 400，先验接口（`/manifest/check`）不保存 |
| 用户档案 | `/api/v1/license/users/*`、`/api/v1/agent/license/users/*` | 管理员 owner 作用域；新建账号、重置口令、给纯第三方身份设置账密、解绑第三方、人工冻结与解冻、解除风控处置、挂失硬件狗、注销和单人导出都写入 `OperationLog`；解除处置只给会长，只解生效中的风控处置与吊销换机码留下的限制（人工冻结仍走解冻，其余回 409）；解绑第三方不许解掉最后一种登录方式（回 409，先设置账密）；注销需在请求体里重复身份 ID。代理只看授权应用上兑换过自己批次卡密的身份，未授权的应用回 403，别人的用户与不存在一样回 404；兑换记录只含自己批次的卡；重置口令与设置账密要会长在代理的 `granted_cfg` 里开 `UserPwdReset`，挂失硬件狗要开 `DogSwap`，解绑第三方要开 `OAuthUnbind`，否则回 403，成功时写入以代理为操作人的 `OperationLog` |
| 卡密 | `/api/v1/license/cards/*`、`/api/v1/agent/license/cards/*` | 管理员 owner 作用域；后台不显示卡号，卡号只在发试用卡当次的响应里出现；发试用卡受试用卡上限约束（按线算，会长与游商合计）；吊销整批要在请求体里重复订单号；发卡与吊销写入 `OperationLog`。代理只看授权应用上自己的批次（购买记录记着这个代理：他发的试用卡、他批发进的卡），别的批次与不存在一样回 404；代理可以发试用卡、按卡号查自己批次的卡，不能吊销 |
| 企业用户 | `/api/v1/license/enterprises/*` | 管理员 owner 作用域，企业所在的线必须属于调用者，别人的企业回 403；共用账号与重置口令的口令、共用卡号都由服务端生成，只在当次响应里出现；删除企业要先停用并在请求体里重复企业名，注销单套共用凭据要重复它的名字（用户名、狗号或身份 ID 前八位），处置未到期回 409；移出名单只断这家企业的会话；企业管理账号（`/admins`）是 `users` 里角色为 `org_admin`、带 `organization_id` 的后台账号，口令由服务端生成、只在当次响应里出现，重置、停用与删除都当场让它退出后台，系统账号页看不到也改不了它们；删除企业或软件线时一并删除；开企业、改席位与到期、停用启用、删除、建与注销共用凭据、重置口令、名单增删、删除设备与管理账号的增删改都写入 `OperationLog`，目标是企业 ID；会长的操作日志（`/api/v1/logs/operation`）也列出名下各线企业管理账号做的事，带 `organization_id` 时只看这家企业，企业不属于调用者回 403 |
| 企业管理门户 | `/api/v1/org/*` | 角色为 `org_admin` 的后台账号，走同一个 `/auth/login` 与后台会话；只作用于账号所属的那一家企业，路径里不带企业 ID；别的角色的 token 回 403；所属企业停用照样能进，企业已删除回 403；看不到机器的 IP 与归属地；能重置共用口令、名单增删、删除设备、看席位记录，不能建或注销共用凭据、不能改企业；写操作的 `OperationLog` 操作人是这个账号，目标是企业 ID；本企业的操作日志（`/enterprise/logs`）列出会长与企业管理对这家企业做的事，不含 IP |
| 动态配置 | `/api/v1/cloud/vars/*` | 管理员 owner 作用域，软件线必须属于调用者，列表与新建对别人的线回 403，别人的键与不存在一样回 404；只管线级云变量，终端用户自己存的用户级键后台看不到，`/user-keys` 只报同名用户级键的人数；功能锁只收这条线用到的功能码；新建、修改、删除写入 `OperationLog`，说明只写键名不写值 |
| 直链托管 | `/api/v1/cloud/links/*` | 管理员 owner 作用域，软件线必须属于调用者，列表与新建对别人的线回 403，别人的直链与不存在一样回 404；只收完整的 http 或 https 地址（不带账号口令），平台只存这串地址、从不访问它；功能锁只收这条线用到的功能码；新建、修改、删除写入 `OperationLog`，说明只写键名 |
| 遥测查询 | `/api/v1/cloud/telemetry/*` | 管理员 owner 作用域，只读，软件线必须属于调用者，别人的线回 403；只列这条线上终端报的事件，每条带用户名或凭据名与用户 ID，不带 IP；游标喂错回 400，不从头静默重来 |
| 商品定价 | `/api/v1/market/prices/*`、`/api/v1/market/tier-features`、`/api/v1/lines/:sid/feat-codes` | 管理员 owner 作用域，软件线必须属于调用者，列表、新建与档位功能对别人的线回 403，别人的价目与不存在一样回 404；只收这条线现在能卖的类别与合法的发放写法，版本只收售卖版本；一行建好只改价格与销售入口；按点计费的线不设档位功能；新建、修改、删除价目与修改档位功能写入 `OperationLog`；`/feat-codes` 只读，列出这条线用到的功能码 |
| 收款配置 | `/api/v1/system/merchant-configs/*`、`/api/v1/system/pay-refs/*` | 管理员 owner 作用域，权限是 `payment:view` 与 `payment:update`；别人的配置与不存在一样回 404，别人的线回 404；签请求的密钥与 APIv3 密钥只加密保存、从不返回，只回微信支付公钥与支付宝公钥这类公开的钥；渠道、钱包、商户号与 AppID 建好不能改，收过款或被线挑着的配置不能删（回 409）；测通只用这套密钥查一笔不存在的单，不产生交易；各线只能挑本人名下、钱包对得上、正在启用的配置；新建、修改、删除、测通与挑用写入 `OperationLog`，并经告警渠道通知会长本人 |
| 对账差异 | `/api/v1/ledger/pay-cases/*`、`/api/v1/ledger/recon-runs` | 管理员 owner 作用域，查看需 `ledger:read`，结案（`POST /api/v1/ledger/pay-cases/:id/resolve`）需 `ledger:resolve`（`auditor` 与 `readonly_ops` 无结案权限）；只列本人名下收款配置上的差异与对账进度，别人的差异与不存在一样回 404；结案必填纯文字结论（最多 200 字），结了不能重开（回 409）；结案只记结论，不改那一单的状态，补权益走后台开单、退钱走退款；结案写入 `OperationLog` |
| 商城公告 | `/api/v1/lines/:sid/store-notice`、`/api/v1/lines/:sid/store-notice/image` | 管理员 owner 作用域，软件线必须属于调用者，别人的线与不存在一样回 404；正文按白名单清洗后保存，客服地址只收 http 与 https，上传图只收 png、jpg、webp（按文件头认）且 5MB 以内，存成随机文件名；公告开着要有正文或客服入口；保存写入 `OperationLog`，上传不写（图要保存进公告才对外） |
| 专属链接 | `/api/v1/lines/:sid/store-links`、`/api/v1/lines/:sid/store-links/:storeId/*` | 管理员 owner 作用域，软件线必须属于调用者，别人的线与别人的链接都与不存在一样回 404；只能给本人名下启用中的游商开链接（停用或不是本人的回 400，已有链接回 409），每位游商与会长在一条线上同一时刻只有一条现用的链接；会长那条建线时就开，只能换、不能收回（回 400）；已换过或收回的链接不能再换或收回（回 409）；换与收回不删旧记录，旧地址照常 301 到现用的那条；停用或删除游商时一并收回他的链接；开、换、收回写入 `OperationLog` |
| 代理 | `/api/v1/agents/*` | 管理员 owner 作用域管理代理（型号、上级、费率阶梯与批发条款）；`PUT /api/v1/agents/program`（分销方案）要 `pricing:update`；批发单 `/api/v1/agents/wholesale*` 读走 `ledger:read`、开单走 `pricing:update`，可批发的游商与价目读走 `pricing:view`，登记收款沿用交易订单的 `order:mark-paid`；佣金 `/api/v1/agents/commissions*` 读走 `ledger:read`，标已打款（`POST /api/v1/agents/commissions/payouts`）走 `payout:mark`，带上队列里看到的笔数与金额、对不上回 409，每次落操作日志；游商门户 `/api/v1/agent/wholesale/*` 只给游商看自己的批发单、取自己已履约单的卡号（每次记取卡记录）与授权线上的批发价目；游商档位 `/api/v1/agents/grades*` 读走代理的查看权限，只列会长名下的游商；游商门户 `/api/v1/agent/commissions*` 、`/api/v1/agent/ledger/sales` 与 `/api/v1/agent/grade` 只给游商看自己的佣金、打款记录、记给自己的单的收支与自己的档位（下级只给合计），下级卖出的单不带订单号与商品；上级只能是同一会长名下的别的游商，链不超过三级；委托权限 `granted_cfg` 只接受 `UserPwdReset`、`DogSwap`、`OAuthUnbind`；代理门户只能操作自身和授权应用 |
| 系统安全 | `/api/v1/system/security*`、`GET /api/v1/system/configs` | 管理员认证与 RBAC 权限校验、限流，安全配置和密钥动作需要操作日志 |
| 后台账户管理 | `/api/v1/system/accounts/*` | 管理员认证；角色、状态、密码、会话和验证邮件等敏感操作写入 `OperationLog`，禁止绕过最后管理员保护 |
| 告警渠道 | `/api/v1/me/alert-channels/*`、`/api/v1/me/alert-deliveries/*` | 管理员认证、限流；只读写本人建的渠道；敏感渠道配置脱敏，测试、重放和删除操作写入 `OperationLog` |

## MCP 工具

MCP 令牌只做后台与代理门户本来就能做的事，作用域相同：管理员只到自己名下的应用，代理只到授权应用上自己带来的客户与自己的批次，别人的用户或卡与不存在一样回"未找到"。`read_only` 令牌只能发现读工具；写工具要 `operations` 令牌，代理的写工具与门户共用限流；标为破坏性的工具要 `confirm:true` 和 `reason`。每次调用都写一行 `mcp`/`tools_call` 的 `OperationLog`（不记参数），写工具成功后另写一行与后台同样的业务 `OperationLog`（详情带"（MCP）"），代理的这两行都进会长的操作日志。

后台需要重新认证或高危审批的能力（吊销卡密、注销用户、退款、登记收款）不对 MCP 令牌开放。

| 工具 | 角色 | 级别 | 说明 |
|---|---|---|---|
| `list_users`、`get_user`、`search_user` | 管理员、代理 | 读 | 用户档案，联系方式打码，不显示卡号 |
| `list_card_batches`、`card_stats` | 管理员、代理 | 读 | 按批次列卡、按状态计张数，不含卡号 |
| `query_card` | 管理员、代理 | 读 | 按卡号查状态与所在批次，不回卡号 |
| `dashboard_stats`、`system_status` | 按工具 | 读 | 统计与状态 |
| `agent_dashboard_stats`、`list_apps` | 代理 | 读 | 只算这个代理自己的数据 |
| `create_user` | 管理员 | 低风险 | 同后台新建账号，不带权益；不传口令时生成一个，只在返回里给一次 |
| `reset_password` | 管理员、代理 | 低风险 | 仅账号；新口令由服务端生成，只在返回里给一次；代理要有 `UserPwdReset` 委托权限 |
| `issue_trial_cards` | 管理员、代理 | 低风险 | 发试用卡，计入试用卡上限，卡号只在返回里给一次；代理只在授权应用上发，批次记在他名下 |
| `hold_user` | 管理员 | 破坏性 | 人工冻结并下线会话，写处置记录 |
| `release_user` | 管理员 | 低风险 | 解除人工冻结 |

## 公开入口规则

公开不等于无保护：

- 商城公告的客服图只认平台给的随机文件名，按已保存的公告找到所在的线目录读图，不列目录，不跟随路径穿越；删除软件线时整个目录一起删掉。
- 网店地址只说这条专属链接现在去哪，跳转与页面都不带线、会长或游商的 ID；网店与订单的应答同样不带线的 ID 与渠道单号。
- 买家邮箱加密暂存在订单上，订单邮件发出即清空，一直发不出的到兑换期限清空；订单关闭时一并清空。
- 健康检查和文档接口不能返回密钥、token、卡密、数据库凭据，或非公开部署事实的文件系统路径。

## 回归测试期望

新增受保护路由时，至少覆盖以下边界之一：

- 缺少凭据时，请求在 handler 修改数据前被拒绝。
- 其他角色的有效凭据不能跨入口使用。
- 同角色但不同 owner、agent、app、card、order 或 channel 作用域不能互相修改。
- 公开读取保持最小字段，并排除 inactive 或 soft-deleted 记录。
