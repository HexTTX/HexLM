# 单机容量边界

本文档说明 `1C1G + SQLite + 内存缓存` 轻量部署的合理承载边界。这里的用户量指注册用户规模，不等同于同时在线人数，更不等同于 HTTP 并发请求数。

> 重要：下述注册用户区间是基于当前运行策略和容量告警阈值的工程估算，不是已经完成完整 k6 压测后的 SLA 承诺。在真实压测报告发布前，不应把 `3,000-5,000` 解释为已验证的固定容量；应同时观察在线 session、待结算、缓存压力、SQLite locked/busy 和接口延迟。

## 结论

在当前服务端策略下，轻量单机适合小规模商业软件授权服务：

| 口径 | 工程估算范围 | 说明 |
| --- | --- | --- |
| 注册用户 | 3,000-5,000 | 正常工作日峰值可承载的保守区间 |
| 注册用户观察上限 | 5,000-8,000 | 需要持续监控 CPU、内存、SQLite 锁等待和慢查询 |
| 必须规划升级 | 8,000-12,000 | 应启用 Redis，并评估 MySQL/PostgreSQL 或更高规格机器 |
| 不建议继续单机轻量模式 | 12,000+ | SQLite 写锁、内存缓存容量和单核 CPU 都会成为稳定性风险 |

以上估算假设中国常见办公时间集中使用：`08:00-12:00`、`14:00-16:00`、`17:00-21:00`。如果软件存在上班打卡式启动、短时间批量登录、强制更新后集中重连，实际临界值要向下修正。

## 前提条件

这个容量区间依赖以下服务端和 SDK 行为同时成立：

- 心跳接口只做 liveness，不扣余额、不返回余额。
- 心跳数据库写入已降频，缓存命中时不会每次心跳都写 `last_heartbeat_at`。
- SDK 按 `next_heartbeat` 调度心跳，常规间隔不低于 60 秒。
- SDK 按 `verify_interval` 做低频兜底校验，不固定 30 秒轮询 `/client/verify`。
- SDK 对 `/client/access/decision` 采用事件触发，而不是固定轮询。
- SQLite 使用 WAL、busy timeout、受控连接池和合理 cache size。
- nonce 防重放使用专用内存 store，不挤占通用 session/user/app 缓存。

如果任一条件不成立，尤其是 SDK 固定轮询 verify/access decision，注册用户临界值应按 1,000-3,000 重新评估。

## 瓶颈

主要瓶颈不是单一物理硬件，而是物理资源与逻辑写放大的叠加：

- SQLite 单写者模型：突发登录、扣点、会话更新和结算会排队。
- 单核 CPU：签名校验、JSON、GORM、日志和 TLS 共享同一个核心。
- 1G 内存：缓存、连接、Go runtime、SQLite page cache 和前后端进程共同占用。
- 内存缓存一致性：单实例可用，多实例不可共享 nonce、限流和 session 热状态。

## 升级触发条件

出现以下任一情况时，不应继续按轻量模式扩容用户：

- 峰值在线持续超过 500-800。
- 登录或心跳高峰出现 SQLite `database is locked`、busy timeout 或明显慢查询。
- 工作日开工后 10 分钟内 CPU 长时间超过 70%。
- 进程 RSS 接近 700MB，或系统开始频繁换页。
- 需要多实例部署、跨机容灾或滚动升级。
- 扣点、充值、转账、订单等写路径成为主要流量。

推荐升级顺序：

1. 启用 Redis，承载 session、nonce、限流和热点缓存。
2. 把数据库迁移到 MySQL/PostgreSQL，避免 SQLite 写锁成为主瓶颈。
3. 机器升级到至少 2C4G，并为数据库、Redis 和应用进程分别设置监控。

## 观测指标

轻量部署至少应观察：

- API P95/P99 延迟，按登录、心跳、verify、access decision、扣点分组。
- SQLite locked/busy 错误、慢查询次数和写事务耗时。
- `GetMemoryCachePressureStats` 暴露的通用缓存压力。
- `GetNonceStoreStats` 暴露的 nonce store 使用率。
- 在线 session 数、每分钟心跳数、每分钟登录数。
- CPU、RSS、磁盘 I/O 和可用内存。

## SQLite light-mode guardrails

SQLite 轻量模式启动后会定期采集 `runtime.sqlite_capacity` 指标并通过告警通道发送 warning。默认阈值面向 `1C1G + SQLite + 内存缓存` 的保守运行边界：

| Guardrail | 默认阈值 | 含义 | 处理建议 |
| --- | ---: | --- | --- |
| `online_sessions` | 800 | `status = online` 的 session 行数接近轻量模式上限 | 检查 SDK 心跳间隔、登录峰值和陈旧 session 清理 |
| `due_settlements` | 500 | 时间计费 session 的待结算行数开始积压 | 检查结算调度器、SQLite busy/locked 和写事务耗时 |
| `memory_cache_usage` | 80% | 通用内存缓存接近 LRU 淘汰压力线 | 启用 Redis，或降低热点缓存/nonce/会话状态对内存的占用 |

这些告警不是硬性熔断。它们表示轻量部署已经进入需要观察或升级的区间：短时触发可先确认业务峰值；持续触发应按“升级触发条件”规划 Redis、外部数据库或更高规格机器。

本文档给的是工程边界，不是压测承诺。上线前仍应使用真实 SDK 行为、真实心跳间隔和真实业务写入比例做压测。
