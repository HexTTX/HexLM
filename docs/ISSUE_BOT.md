# 🤖 HexLM AI Issue Assistant Bot

这是一个为 HexLM 项目定制的、跨平台（支持 GitHub 与 Forgejo）的 Issue 智能助手机器人。它能够：

1. **自动过滤垃圾/低质量 Issue** 并自动关闭，引导用户提供充足的排查信息，减少开发者的心智负担。
2. **多语言智能诊断与回复**。当遇到中文、日文、越南文等非英语 Issue 时，会自动使用**“母语关怀 + 社区英语”的双语混合回复**。
3. **紧急故障瞬时报警**。如果 Issue 涉及安全漏洞、严重崩溃或大规模服务瘫痪，它会直接绕过定时汇总，向开发者的即时通讯工具（企业微信、飞书、钉钉等）推送秒级告警。
4. **定时需求/缺陷自动分类汇总**。脚本支持定期将新 Issue 汇总成 Markdown 格式的待办清单推送给开发者。

---

## 📂 目录结构

所有核心逻辑均位于 `scripts/issue-bot/` 下，具备零第三方依赖（纯原生 Node.js API）特征，轻量且极易部署：

* `rules.mjs`: 内置的系统诊断规则（人设、多语言回复规则、Spam 判定条件和 Critical 分级，附加隐私脱敏、相似度分析和复现用例提炼设计）。
* `triage.mjs`: 调用 LLM 接口获取结构化 Triage 结果的核心函数（并自动注入 Git Commit 记录供大模型作相似度分析）。
* `adapter.mjs`: 统一解析 Webhook Payload 以及调用 GitHub/Forgejo 的 REST API 适配层（支持 Issue body 更新和评论发布）。
* `reporter.mjs`: IM 机器人通道（企业微信/飞书/钉钉）的 Webhook 发送以及定时摘要编译脚本。
* `release-notifier.mjs`: 发版 Issue 联动通知脚本。在项目发布新版本时自动扫描 changelogs 并给已解决的 Issue 发送通知。
* `bot-server.mjs`: Webhook 接收网关（微服务守护进程）。

---

## 🚀 部署与运行方法

您可以通过容器（如 Docker）、PM2 或直接以 Systemd 服务运行 `bot-server.mjs`：

### 1. 环境变量配置

在启动 Bot 服务前，需要配置以下环境变量：

| 变量名 | 必填 | 默认值 | 说明 |
| :--- | :--- | :--- | :--- |
| `CPA_API_KEY` | 是 | - | 大模型 API 密钥（可填写 OpenAI Key 或 CPA 代理 Key；兼容 `OPENAI_API_KEY` 兜底） |
| `GIT_TOKEN` | 是 | - | 具备 Issue 写入/修改权限的 GitHub Token 或 Forgejo Token |
| `FORGEJO_URL` | 是 (仅自建端) | - | 自建 Forgejo 的访问基址（例如 `https://forgejo.example.com`） |
| `BOT_PORT` | 否 | `3000` | Bot Webserver 监听的端口 |
| `WEBHOOK_SECRET` | 否 | - | 可选 Webhook HMAC-SHA256 验签密钥（校验 `X-Hub-Signature-256` / `X-Gitea-Signature` / `X-Forgejo-Signature`） |
| `CPA_BASE_URL` | 是 | - | 大模型 API 接口基址（无默认值；缺失时请求直接报错。兼容 `OPENAI_BASE_URL` 兜底） |
| `CPA_MODEL` | 否 | `gemini-3.5-flash-extra-low` | 大模型 ID（兼容 `OPENAI_MODEL` 兜底） |
| `IM_WEBHOOK_URL` | 否 | - | 即时通讯软件机器人的 Webhook 地址（配置后才能触发紧急告警与发版广播） |
| `IM_TYPE` | 否 | `raw` | IM 机器人类型：`wecom`（企业微信）、`feishu`（飞书）、`dingtalk`（钉钉）或 `raw` |

### 2. 启动服务

```bash
# PM2 启动
pm2 start scripts/issue-bot/bot-server.mjs --name hexlm-issue-bot

# 或者使用 Node.js 直接运行
export CPA_API_KEY="your-api-key"
export CPA_BASE_URL="https://api.openai.com/v1"
export GIT_TOKEN="your-git-token"
export WEBHOOK_SECRET="your-webhook-secret"
export IM_WEBHOOK_URL="https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=xxx"
export IM_TYPE="wecom"
node scripts/issue-bot/bot-server.mjs
```

### 3. 配置 Git 平台 Webhook

在您的 GitHub 仓库或自建 Forgejo 仓库中配置 Webhook：

1. **Payload URL**: `http://<您的服务器IP>:<BOT_PORT>/`
2. **Content type**: `application/json`
3. **Trigger events**: 只需勾选 **Issues**。

---

## ⚙️ 新增高级诊断特性

助手在 Triage 过程中已被赋予更智能的开发者视角：

1. **日志隐私自动脱敏**：模型分析如果发现用户贴的 Issue 包含密码、Secret 密钥或 Token，会自动对其脱敏替换并保存回 Issue。
2. **生成最小复现用例草稿**：对于 Bug 报告，AI 会自动在回复下方追加一段可用的 Go（GORM / Test）或 Vue SFC 复现代码块，供您直接在本地复制运行调试。
3. **相似历史/提交搜索**：服务在拉起 Triage 时会自动注入最近 15 次 Git Commit 的日志，大模型可自动将其与新问题关联起来。
4. **发版 Issue 联动通知与广播**：您可以在发版脚本中配置运行 `release-notifier.mjs`，它会自动读取发版变更并逐一去已被解决的 Issue 下自动留言通知用户并进行 IM 发版通告。

---

## 📊 单元测试与开发验证

在本地，您可以通过以下命令验证 AI 判定逻辑与适配器代码是否正常工作：

```bash
# 运行全部单元测试 (包含 mock 离线测试与 Webhook 服务测试)
node --test scripts/issue-bot/*.test.mjs
```

如果需要在本地运行**真实大模型接口联调测试**，可以设置：

```bash
export CPA_API_KEY="your-real-key"
export RUN_LIVE_TESTS="true"
node scripts/issue-bot/triage.test.mjs
```

---

## 📈 定时汇总发送脚本示例

您可以编写一个极简的定时任务（例如每天下午 6 点执行），拉取仓库最新的 Issue 状态，生成一页汇总 Markdown 发送到您的工作群里。

**汇总任务配置示例 (`scripts/issue-bot/cron-digest.mjs`)**：

```javascript
import { generateDigestReport, sendImNotification } from "./reporter.mjs";

async function runCron() {
  const cpaApiKey = process.env.CPA_API_KEY;
  const gitToken = process.env.GIT_TOKEN;
  const platform = process.env.PLATFORM || "forgejo";
  const repo = process.env.REPO || "HexTTX/HexLM";
  const forgejoUrl = process.env.FORGEJO_URL;
  const imWebhookUrl = process.env.IM_WEBHOOK_URL;
  const imType = process.env.IM_TYPE;

  // 1. 调用 GitHub/Forgejo Issues 列表 API 获取最近 24 小时的开放中 Issue
  // （对单个 Issue 的评论/改正文/打标/关闭操作可使用 ./adapter.mjs 中的 createGitClient）
  const activeIssues = [
    { number: 12, title: "卡密批量导入超时", category: "NORMAL", summary: "数据量超 1w 条时后端事务锁超时", user: "customer-a" }
  ];

  // 2. 编译生成 AI 汇总 Markdown 报告
  const reportMarkdown = await generateDigestReport(activeIssues, cpaApiKey);

  // 3. 推送至即时通讯工具
  await sendImNotification({
    webhookUrl: imWebhookUrl,
    type: imType,
    title: "📋 HexLM 新增需求与缺陷分类汇总",
    markdownContent: reportMarkdown
  });
}

runCron();
```
