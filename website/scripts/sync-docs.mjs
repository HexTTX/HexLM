import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const websiteDir = path.resolve(__dirname, '..')
const repoRoot = path.resolve(websiteDir, '..')

const REPO_BLOB_BASE = 'https://github.com/HexTTX/HexLM/blob/main'
const REPO_RELEASES_URL = 'https://github.com/HexTTX/HexLM/releases'

function readCurrentVersion() {
  const aboutPath = path.join(repoRoot, 'api', 'system_about.go')
  if (!fs.existsSync(aboutPath)) {
    return { version: '3.8.3', buildDate: '' }
  }
  const source = fs.readFileSync(aboutPath, 'utf8')
  const verMatch = source.match(/Version\s*=\s*"([^"]+)"/)
  const dateMatch = source.match(/BuildDate\s*=\s*"([^"]+)"/)
  return {
    version: verMatch ? verMatch[1] : '3.8.3',
    buildDate: dateMatch ? dateMatch[1] : '',
  }
}

function syncScreenshots() {
  const srcDir = path.join(repoRoot, 'docs', 'screenshots')
  const destDir = path.join(websiteDir, 'public', 'screenshots')

  if (!fs.existsSync(srcDir)) {
    throw new Error(`Screenshots source directory not found: ${srcDir}`)
  }

  fs.mkdirSync(destDir, { recursive: true })

  const srcFiles = fs
    .readdirSync(srcDir)
    .filter((name) => /\.(png|jpe?g|webp|svg)$/i.test(name))
  const expected = new Set(srcFiles)

  for (const existing of fs.readdirSync(destDir)) {
    if (!expected.has(existing)) {
      fs.rmSync(path.join(destDir, existing), { force: true })
    }
  }

  for (const name of srcFiles) {
    fs.copyFileSync(path.join(srcDir, name), path.join(destDir, name))
  }

  return srcFiles.length
}

function syncLogo() {
  const srcLogo = path.join(repoRoot, 'frontend', 'public', 'HexLM.svg')
  const destLogo = path.join(websiteDir, 'public', 'logo.svg')
  if (fs.existsSync(srcLogo)) {
    fs.mkdirSync(path.dirname(destLogo), { recursive: true })
    fs.copyFileSync(srcLogo, destLogo)
  }
}

// Rewrites relative markdown links inside synced repository docs to GitHub blob URLs
// and escapes raw template delimiters outside code spans so VitePress never hits
// dead links or Vue template syntax errors on future changelog entries.
function sanitizeSyncedMarkdown(raw) {
  const lines = raw.replace(/\r\n/g, '\n').split('\n')
  const out = []
  let inFence = false

  for (const line of lines) {
    if (/^\s*```/.test(line)) {
      inFence = !inFence
      out.push(line)
      continue
    }
    if (inFence) {
      out.push(line)
      continue
    }

    // Split on inline code spans so code content stays untouched.
    const parts = line.split(/(`[^`]*`)/g)
    const processed = parts
      .map((part, idx) => {
        if (idx % 2 === 1) return part
        let text = part.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (full, label, href) => {
          if (
            href.startsWith('http://') ||
            href.startsWith('https://') ||
            href.startsWith('#') ||
            href.startsWith('/') ||
            href.startsWith('mailto:')
          ) {
            return full
          }
          const normalized = href.replace(/^\.\//, '').replace(/^(\.\.\/)+/, '')
          return `[${label}](${REPO_BLOB_BASE}/${normalized})`
        })
        text = text.replace(/\{\{/g, '&#123;&#123;').replace(/\}\}/g, '&#125;&#125;')
        return text
      })
      .join('')

    out.push(processed)
  }

  return out.join('\n')
}

function syncChangelog(versionInfo) {
  const srcChangelog = path.join(repoRoot, 'docs', 'CHANGELOG.md')
  const destDir = path.join(websiteDir, 'changelog')
  const destChangelog = path.join(destDir, 'index.md')

  if (!fs.existsSync(srcChangelog)) {
    throw new Error(`Changelog source file not found: ${srcChangelog}`)
  }

  const raw = fs.readFileSync(srcChangelog, 'utf8').replace(/\r\n/g, '\n')
  const stripped = raw
    .replace(/^#\s+HexLM Changelog\s*\n+/i, '')
    .replace(/^This changelog is generated from[^\n]*\n+/i, '')
    .trim()

  const sanitized = sanitizeSyncedMarkdown(stripped)
  const ver = versionInfo.version
  const tag = `v${ver}`
  const dateNote = versionInfo.buildDate ? ` · 构建日期 ${versionInfo.buildDate}` : ''

  const content = `---
title: 更新日志
description: HexLM 版本演进记录、发布包下载与 SHA-256 完整性校验指引（自动同步自 docs/CHANGELOG.md）
outline: [2, 2]
---

# 更新日志

::: tip 当前最新稳定版本：${tag}${dateNote}
本页在站点构建时由 \`scripts/sync-docs.mjs\` 自动从仓库 \`docs/CHANGELOG.md\` 同步生成，与主仓库版本记录保持零漂移。

- **GitHub Releases 发布页**：[查看全部版本与预编译资产](${REPO_RELEASES_URL})
- **Docker 官方镜像**：\`ghcr.io/hexttx/hexlm:${tag}\`（同时提供 \`ghcr.io/hexttx/hexlm:${ver}\`）
:::

## 发布包完整性校验

从 [GitHub Releases](${REPO_RELEASES_URL}) 下载服务端压缩包、\`hexlm-codesign\` 或多语言 SDK 归档后，建议在部署与集成前核对 \`SHA-256\` 校验清单：

::: code-group

\`\`\`bash [Linux / macOS]
# 下载对应版本的归档与 checksums.txt 后在同目录执行
sha256sum -c checksums.txt --ignore-missing
\`\`\`

\`\`\`powershell [Windows PowerShell]
# 计算单文件 SHA-256 并与 Release 页面 / checksums.txt 逐字符比对
Get-FileHash .\\hexlm_${ver}_windows_amd64.zip -Algorithm SHA256
\`\`\`

:::

---

${sanitized}
`

  fs.mkdirSync(destDir, { recursive: true })
  fs.writeFileSync(destChangelog, content, 'utf8')
}

const versionInfo = readCurrentVersion()
const screenshotCount = syncScreenshots()
syncLogo()
syncChangelog(versionInfo)

console.log(
  `[sync-docs] synced ${screenshotCount} screenshots, logo, and changelog (current version v${versionInfo.version})`
)
