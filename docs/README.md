# HexLM 文档索引

本文档目录包含 HexLM 的公开项目文档。

## 文档列表

### 1. API 文档 ([API.md](API.md))

- API 分组与入口说明
- 认证方式与响应约定
- 管理端、终端协议、代理端和云服务接口概览
- 内置接口文档入口说明

### 2. 部署文档 ([DEPLOYMENT.md](DEPLOYMENT.md))

- 部署模式概览
- Docker 镜像部署
- PostgreSQL Docker 镜像部署
- 本地源码容器构建
- SQLite 轻量部署
- 本地开发与升级流程

### 3. 配置文档 ([CONFIGURATION.md](CONFIGURATION.md))

- 配置来源与优先级
- 环境变量说明
- 后端配置文件说明
- 数据库、密钥、日志和安全预检配置

### 4. 架构文档 ([ARCHITECTURE.md](ARCHITECTURE.md))

- 系统架构概览
- 后端模块划分
- 前端嵌入模型
- 数据与部署形态

### 5. 故障排查 ([TROUBLESHOOTING.md](TROUBLESHOOTING.md))

- 服务启动问题
- Docker Compose 问题
- 数据库连接问题
- 前端构建问题
- 常用诊断命令

### 6. 贡献指南 ([CONTRIBUTING.md](CONTRIBUTING.md))

- 开发环境准备
- 代码与文档规范
- 测试要求
- Pull Request 流程

### 7. 更新日志 ([CHANGELOG.md](CHANGELOG.md))

- 版本记录
- 重要变更
- 迁移注意事项

### 8. 权限边界 ([ACCESS_CONTROL.md](ACCESS_CONTROL.md))

- 路由访问边界
- 敏感操作审计清单
- 公开入口约束和回归测试期望

### 9. 单机容量边界 ([SINGLE_NODE_CAPACITY.md](SINGLE_NODE_CAPACITY.md))

- 1C1G + SQLite + 内存缓存的适用范围
- 注册量、峰值在线和请求并发的区别
- 需要升级 Redis、MySQL/PostgreSQL 或更高规格机器的触发条件

### 10. 日常能力评估体系 ([CAPACITY_ASSESSMENT.md](CAPACITY_ASSESSMENT.md))

- 八维六字项目日常能力评估模型
- 网络带宽、月度流量与 SQLite 内存/存储换算基准
- 1C1G / 2C2G-5Mbps / 4C4G-3Mbps 等典型机型对照测算与选型建议

### 11. 容量压测 ([CAPACITY_TESTING.md](CAPACITY_TESTING.md))

- 历史 `/client` 协议压测方法与安全前提（供 `/term` 新压测脚本参考）
- 3.6.x 历史鉴权、注册和在线会话阶梯基线结果
- 目标机资源采样和结果解读边界

### 12. 代码签名工具 ([CODE_SIGNING.md](CODE_SIGNING.md))

- 生成与登记代码签名密钥、换钥
- 给版本签升级清单并交给后台
- 本地核验与私钥保管

### 13. 审计日志留存与清理 ([AUDIT_LOG_RETENTION.md](AUDIT_LOG_RETENTION.md))

- 登录日志留存策略与索引
- 定时清理、分批删除、过期设备链回收与 SQLite 空间回收

### 14. 发布与构建说明 ([RELEASE.md](RELEASE.md) / [RELEASE_NOTES_GUIDE.md](RELEASE_NOTES_GUIDE.md))

- 发布前预检、二进制与容器镜像构建及校验流程
- GitHub Release 英文说明编写规范（模板位于 `docs/releases/`）

### 15. 前端工程与测试 ([browser-support.md](browser-support.md) / [performance-testing.md](performance-testing.md))

- 浏览器兼容基线（[browser-support.md](browser-support.md)）
- 性能与压测说明（[performance-testing.md](performance-testing.md)）
- 前端长驻视图资源与请求生命周期（[frontend/resource-lifecycle.md](frontend/resource-lifecycle.md)）
- 跨引擎视觉回归测试（[frontend/cross-engine-visual-regression.md](frontend/cross-engine-visual-regression.md)）

### 16. 仓库协作自动化 ([ISSUE_BOT.md](ISSUE_BOT.md))

- Issue 分拣与自动化协作说明

## 快速开始

1. 新用户先阅读根目录 [README.md](../README.md) 或 [README.zh-CN.md](../README.zh-CN.md)。
2. 部署前阅读 [DEPLOYMENT.md](DEPLOYMENT.md) 和 [CONFIGURATION.md](CONFIGURATION.md)。
3. 开发前阅读 [ARCHITECTURE.md](ARCHITECTURE.md)、[ACCESS_CONTROL.md](ACCESS_CONTROL.md) 和 [CONTRIBUTING.md](CONTRIBUTING.md)。
4. 对接终端协议或后台接口时阅读 [API.md](API.md)。
