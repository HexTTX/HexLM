# HexLM 贡献指南

感谢你愿意参与 HexLM 的改进。

## 开发环境

基础依赖：

- Go 1.27.4+（见 `go.mod`）
- Node.js 24+
- npm
- Docker 和 Docker Compose

## 本地运行

```bash
go mod download
cd frontend
npm ci
npm run build
cd ..
go run .
```

前端开发：

```bash
cd frontend
npm run dev
```

示例数据：在浏览器里完成安装后，停掉服务，运行一次下面的命令，往开发库里写入两条示例软件线（一条按时、一条按点）以及它们的注册设置、商城公告、推送文案与一条推送、版本记录、各种登录方式和权益状态的终端身份、体验卡批次、商城订单（已付、待付、已关闭）、一个游商和它的批发单与体验卡，然后再启动服务。终端会话只存在于运行中服务的内存里，示例数据不会写入在线会话，只记下身份的最近登录时间。它只在还没有任何软件线的库上运行，已有软件线时拒绝。示例游商的登录名是 `testagent`，口令取环境变量 `HEXLM_DEMO_AGENT_PASSWORD`；不设置时生成一个不显示的随机口令，要登录就在后台重置。

```bash
HEXLM_DEMO_AGENT_PASSWORD=<口令> go run . --seed-demo
```

## 测试

提交前建议至少运行相关测试。准备发布或合并发布候选时，运行完整发布前检查：

```bash
make release-preflight
```

如果当前机器没有 `make`，手动运行等价命令：

```bash
cd frontend
npm run build
npm run test -- --run --maxWorkers=1 --no-file-parallelism

cd ..
go test ./...
(cd sdk/go && go test ./...)
go test ./api -run TestReleaseFactsStayInSync -count=1
golangci-lint run --enable-only depguard ./api/...
git diff --check
```

发布流程和人工门禁详见 [RELEASE.md](RELEASE.md)。

## 代码规范

- Go 代码保持 `gofmt` 格式。
- 前端组件遵循现有 Vue 3 + TypeScript 项目结构。
- 新增业务逻辑优先补充聚焦测试。
- 修改用户可见界面时补充截图或说明。
- 不提交本地配置、密钥、数据库、日志、构建产物和参考资料。

## Pull Request

PR 描述建议包含：

- 变更目的。
- 主要实现点。
- 测试结果。
- 部署或迁移影响。
- UI 变更截图。
