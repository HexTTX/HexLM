---
title: 单机容量边界与扩容
description: 基于 HexLM v3.8.3 真实 /term 协议压测标定与八维六字容量模型，给出 1C1G / 2C2G / 2C4G / 4C4G 单机承载边界、参数配置与升级触发条件。
---

# 单机容量边界与扩容指南

HexLM 是典型的**混合负载授权与云控服务**——心跳保活几乎不碰数据库，密码登录吃 Argon2id CPU 算力，日常云原语吃 SQLite 读池/写锁，下载和未复用 TLS 吃公网出向带宽。单纯用“注册总用户数”评估机器规格极易误判。

本页数据直接对齐仓库 `docs/SINGLE_NODE_CAPACITY.md` 与 `docs/CAPACITY_ASSESSMENT.md`（基于 `v3.8.3` 二进制终端协议 `/term`、SQLite WAL 读写分离、迁移 `000106` 覆盖索引与 `180s` 长连接保活实测标定）。

::: info 工程水位说明
下述区间均为 **70% 安全水位参考**，并非 SLA 承诺。**4C4G（`4C4G-40G-3Mbps`）** 已在 10 万存量成熟库 + 20,000 逻辑在线会话下完成真实 `/term` 协议标定；`1C1G` 与 `2C2G` 区间系基于实测数据按五轴木桶公式取下界推算。
:::

## 五轴木桶容量模型

不同物理资源的缩放规律相互独立，严禁把 4 核数据简单除以 4 推算单核表现。评估任意机型请按五轴分别求上限并留 30% 安全余量：

```text
C_safe = 0.7 × min(C_CPU, C_Mem, C_BW, C_Bucket, C_SQLite_Write)
```

- **长连接复用的决定性差异（120s 默认心跳）**：
  - 开启 `180s` Keep-Alive（HTTP/2 + TLS 1.3）：单次心跳双向仅 **`~0.4 KB`**（`395 B`），日均在线 8 小时的典型 DAU 月流量仅 **`~5–8 MB/月`**。
  - 未复用 TLS（超时 < 120s 每次重握）：单次心跳飙升至 **`~6.4 KB`**（**放大 16.5 倍**，延迟放大约 3.5 倍），月流量暴涨至 **`~80–120 MB/月/DAU`**。
- **直连 TLS vs 前置 LB 内存差异**：
  - `hexlm` 自身：20,000 逻辑在线会话 + 20,000+ 独立 IP 限流桶 + 128 MiB SQLite Cache 稳态总 RSS 仅 **`426–539 MB`**（单在线约 `10–17 KB`）。
  - 若客户端直连本机 Caddy 保持持久化 TLS 1.3，每条空闲连接在 Caddy + 内核 socket 上额外占 **`40–60 KB`**（总计 `60–80 KB/在线`）；前置云 LB/CDN 终结 TLS 并复用回源时可省去该开销。
- **单机限流桶硬顶**：每个活跃在线终端占用 `term:src:<ip>` 与 `term:session:<sid>` **2 个桶**，`RATE_LIMIT_MEMORY_MAX_ENTRIES=16384` 封顶 `~8,000` 在线，`65536` 封顶 `~3.2 万` 在线。

## 典型机型推荐参数与承载水位（SQLite 单机）

### 推荐运行参数

| 参数 | 入门：`1C1G-30G-3Mbps-200G` | 均衡：`2C2G-50G-5Mbps-400G` | 双容器/进阶：`2C4G` | 实测基准：`4C4G-40G-3Mbps-300G` |
| --- | --- | --- | --- | --- |
| `HEXLM_MEM_LIMIT` / `HEXLM_GOMEMLIMIT` | `384m`/`320MiB`（或 `512m`/`420MiB`） | `1400m` / `1200MiB` | `2560m` / `2200MiB`（独享） | `3000m` / `2600MiB` |
| `ADMISSION_ARGON2_POOL` | `2` | `4` | `4` | `8` |
| `RATE_LIMIT_MEMORY_MAX_ENTRIES` | `16384` | `65536` | `65536` | `65536` |
| SQLite `sqlite_cache_size` | `-20000`（~20 MiB） | `-65536`（~64 MiB） | `-131072`（~128 MiB） | `-131072`（~128 MiB） |

### 八维安全水位对照（已开启 180s 长连接复用）

| 评估维度 | `1C1G-3Mbps-200G`（推算） | `2C2G-5Mbps-400G`（推算） | `4C4G-3Mbps-300G`（真实 `/term` 标定） |
| --- | --- | --- | --- |
| **稳定在线容量**（120s 心跳） | 3千 – 5千直连在线（前置 LB 可达 ~7.5千） | 8千 – 1.2万直连在线（前置 LB 可达 1.5万–2.5万） | **1.5万 – 2.5万**并发在线（实测 20,000 会话心跳 P99 `33.2ms`） |
| **业务峰值吞吐**（`KindDaily`） | ~120 – 180 RPS | ~260 – 380 RPS | **~450 – 550 RPS**（3M 出口实测 600 RPS P99 `195.7ms`，硬顶 721 RPS） |
| **冷启认证洪峰** | Reissue ~100–150/s · 密码 ~5–7/s | Reissue ~220–320/s · 密码 ~14–18/s | Reissue **~450–500/s**（硬顶 709.5/s）· 密码 **~32–40/s**（硬顶 45.7/s） |
| **新客注册速率** | 密码 ~5–7/s · 卡密/OAuth ~55–85/s | 密码 ~14–18/s · 卡密/OAuth ~100–140/s | 密码 **~32–35/s** · 卡密/OAuth **~165–200/s**（硬顶 236.9/s） |
| **存量数据体量** | 精简 8万–15万 / 全功能 2万–4万 | 精简 15万–30万 / 全功能 4万–8万 | 精简 **30万–50万** / 全功能 **8万–15万**（10 万库仅 ~204 MB） |
| **月度流量配额**（8h/天） | 200 GB → ~1.5万–2.2万 DAU | 400 GB → ~4万–5.5万 DAU | 300 GB → **~3万–4万 DAU**（安装包与静态资源须卸载至 CDN/OSS） |

## Compose 容量档对照

HexLM 针对不同机器规格预置了四套 Compose 容量模板（位于 `deploy/env/`）：

| 容量档 | 拓扑 | 应用内存 | 数据库内存 | Redis 容器 / 数据 | 每实例连接池 |
| --- | --- | ---: | ---: | ---: | --- |
| `embedded-micro` | SQLite，无 Redis（1C1G） | `384m` | 嵌入应用 | 禁用 | SQLite `1/1` |
| `embedded-lite` | 内置 MySQL / PostgreSQL + Redis（1C2G） | `384m` | `512m` | `192m` / `128mb` | idle `4`，open `10` |
| `embedded-standard` | 内置 MySQL / PostgreSQL + Redis（2C4G+） | `768m` | `1536m` | `384m` / `256mb` | idle `10`，open `25` |
| `external` | 应用容器 + 托管外部 DB & Redis | `512m` | 外部管理 | 外部管理 | idle `4`，open `10` |

## 架构升级触发条件

当以下任一信号持续出现时，请按对应瓶颈精准升级，而不要盲目拉高容器 `mem_limit`：

1. **撞带宽 / 月流量墙**：优先检查反代与服务端 `keepalive >= 180s` 是否生效，并将更新安装包、前端静态资源与大文件下载卸载至对象存储 + CDN。
2. **撞在线容量 / 内存缓存告警**：SQLite 轻量模式下收到持续的 `runtime.sqlite_capacity` 告警（`online_sessions` 或 `memory_cache_usage >= 80%`）、应用 RSS 持续贴近 `HEXLM_MEM_LIMIT` 或出现宿主机换页，先调大 `RATE_LIMIT_MEMORY_MAX_ENTRIES`（最高 `65536`）并规划启用 **Redis**。
3. **撞 SQLite 写锁墙**：高峰期持续出现 `database is locked`、`busy_timeout` 或扣点/订单/重连写路径 P95 抖动，或 `/api/v1/system/runtime-stats` 中数据库连接池 `WaitCount` / `WaitDurationMS` 连续上升，应迁移至 **MySQL 或 PostgreSQL**。
4. **需要多实例高可用 / 滚动发布**：启用 **MySQL/PostgreSQL + Redis（`REDIS_REQUIRED=true`, `DEPLOYMENT_SHAPE=multi`）**，为每个节点配置唯一 `HEXLM_INSTANCE_ID`，并将 `data_host.root` 挂载至共享存储卷。

::: tip 平滑迁移路径
推荐升级顺序：**先确认 180s 长连接与 CDN 卸载 → 启用 Redis 承载热态/防重放/风控 → 在维护窗口冷备 SQLite 并通过 `dbmigrate` 迁移至 PostgreSQL / MySQL → 横向扩展多副本**。完整迁移与回滚步骤见主仓库 `docs/DEPLOYMENT.md`。
:::
