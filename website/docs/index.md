---
title: 文档导航总览
description: HexLM 完整技术文档索引：系统架构、/term 加密二进制终端协议、代码签名分发、云原语与商业计费、访问控制与风控排错。
---

# 技术文档总览

本区面向架构师、后端开发与运维人员，系统阐述 HexLM 的协议密码学设计、软件分发机制、商业计费与云原语模型，以及安全治理与运维排错方法。

## 文档导图

| 文档 | 核心内容 | 适合读者 |
| --- | --- | --- |
| **[系统架构与 `/term` 终端协议](/docs/architecture)** | 单二进制嵌入模型、启动编排与 19 个调度器、`/term` 二进制帧格式、RFC 9180 HPKE 引导、双向独立会话密钥、域分离 Ed25519 签名族与 `DogSignedMessageV2` | 架构师、安全审计、协议研究者 |
| **[代码签名与更新分发](/docs/codesign)** | 离线私钥模型、`hexlm-manifest-1` 与 `hexlm-manifest-2` 有效期/纪元/纯 HTTPS 强校验、`hexlm-codesign` CLI 全命令与换钥流程 | 发版负责人、客户端工程师 |
| **[云原语、企业席位与商业计费](/docs/cloud-and-commerce)** | 云变量/外链/凭证库/加密数据托管/云函数 `FuncCallerToken`、付费权益强门控、企业组织门户与 `shared`/`per_user` 席位池、商城收款对账与三级游商分销 | 产品负责人、全栈开发、商业运营 |
| **[访问控制、风控与运维排错](/docs/security-and-ops)** | 4 角色 RBAC 与 Passkey/TOTP MFA、MCP 工具权限边界、Redis 原子 Lua 多副本风控评分与在线申诉、`X-Request-ID` 排错指南 | 运维工程师、安全管理员 |

## 相关入口

- 需要直接启动服务器或规划双容器隔离与容量水位？前往 **[部署指南](/deploy/)**
- 需要对接 Go / C++ / C# / Python 客户端或加固加壳宿主？前往 **[SDK 接入与加壳安全清单](/integration/)**
- 需要查看各版本变更记录与 Release SHA-256 校验？前往 **[更新日志](/changelog/)**
- 需要在线体验后台或本地跑通 SDK 端到端测试？前往 **[在线测试与沙箱](/demo/)**

## 主仓库核心源码目录

```text
HexLM/
├── main.go                 # 服务入口、CLI 维护标志（-init-secrets / -seed-demo）与前端 go:embed
├── api/                    # HTTP 路由处理器、OpenAPI 元数据与版本常量（system_about.go）
├── assets/                 # changelogs.json 模板与运行期 IP 归属地库（ip2region*.xdb）
├── cmd/hexlm-codesign/     # 离线代码签名命令行工具（keygen / pubkey / sign / verify）
├── config/                 # 并发安全不可变配置快照、环境变量覆盖与生产安全预检
├── database/               # SQLite WAL 读写分离、MySQL/PostgreSQL、版本化迁移与 GORM 模型
├── deploy/                 # deploy.sh、Compose 编排、Nginx/Caddy 模板与容量档 .env 示例
├── frontend/               # Vue 3 管理台、代理门户、企业组织门户（/org-portal）与公开商城
├── internal/
│   ├── bootstrap/          # 严格初始化序列与 19 个受管后台调度器生命周期
│   ├── termauth/           # HPKE 首次认证、Reissue 会话重建、EntitlementLease / GraceGrant 签发
│   ├── termserver/         # /term 帧解析、防重放、认证拒绝帧与会话加密上下文缓存
│   ├── termops/            # 日常业务动作分发、云原语付费门控、Attest 与 FuncCallerToken
│   ├── services/           # 授权策略、风控评分（Redis Lua）、商城交易、对账与软件线缓存
│   └── mcp/                # 面向管理员与代理的 MCP 工具服务端（/mcp）
├── payment/                # 微信支付、支付宝与云购支付适配
├── proto/hexlm/term/v1/    # 终端协议 Protobuf 契约（term.proto）
└── sdk/                    # Go / C++ / C# / Python 四端原生 SDK 与共享测试向量（vectors/）
```
