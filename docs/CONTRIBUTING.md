# HexLM 贡献指南

感谢你愿意参与 HexLM 的改进。

## 开发环境

基础依赖：

- Go 1.25+
- Node.js 20+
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

## 测试

提交前建议运行：

```bash
cd frontend
npm run build
npm run test -- --run

cd ..
go test ./...
```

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

