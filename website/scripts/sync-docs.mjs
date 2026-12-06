import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const websiteDir = path.resolve(__dirname, '..')
const repoRoot = path.resolve(websiteDir, '..')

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

  for (const file of srcFiles) {
    fs.copyFileSync(path.join(srcDir, file), path.join(destDir, file))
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

function normalizeChangeType(raw) {
  switch (String(raw || '').toLowerCase()) {
    case 'feature':
    case 'feat':
      return 'feature'
    case 'security':
      return 'security'
    case 'fix':
      return 'fix'
    case 'breaking':
      return 'breaking'
    case 'perf':
    case 'refactor':
    case 'improve':
    default:
      return 'improve'
  }
}

function classifySeries(version) {
  const parts = String(version || '0.0.0').split('.').map((n) => Number.parseInt(n, 10) || 0)
  const [major, minor] = parts
  if (major >= 4) {
    return { id: `v${major}.${minor}`, label: `v${major}.${minor}` }
  }
  if (major === 3 && minor >= 6) {
    return { id: `v3.${minor}`, label: `v3.${minor}` }
  }
  if (major === 3 && minor >= 4) {
    return { id: 'v3.4-3.5', label: 'v3.4–3.5' }
  }
  if (major === 3) {
    return { id: 'v3.0-3.3', label: 'v3.0–3.3' }
  }
  return { id: `v${major}.x`, label: `v${major}.x` }
}

function formatZhDate(isoDate) {
  const match = String(isoDate || '').match(/^(\d{4})-(\d{2})-(\d{2})/)
  if (!match) return { full: isoDate || '', short: isoDate || '' }
  const year = Number(match[1])
  const month = Number(match[2])
  const day = Number(match[3])
  return {
    full: `${year} 年 ${month} 月 ${day} 日`,
    short: `${month} 月 ${day} 日`,
  }
}

const CURATED_HEADLINES = {
  '3.8.3': '热切换安装、会话归属地与发布链路修复',
  '3.8.2': '32 位 Windows C++ SDK 与容器构建稳定性修复',
  '3.8.1': 'Passkey / TOTP 双因素认证、细粒度 RBAC 与单机高并发优化',
  '3.8.0': '四端原生 SDK、全新 /term 终端协议与商业/企业体系上线',
  '3.7.5': '资产路径穿越防护与全栈发布质量治理',
  '3.7.4': '终端协议认证帧、路由权限边界与跨平台稳定修复',
  '3.7.3': '应用密钥保护升级、支付回调校验与跨库迁移修复',
  '3.7.2': '登录审计、严格 JSON 解析与越权校验加固',
  '3.7.1': '核心授权流程与稳定性维护更新',
  '3.7.0': '核心能力演进与平台体验升级',
}

function extractHeadline(version, changes) {
  if (CURATED_HEADLINES[version]) return CURATED_HEADLINES[version]
  if (!changes.length) return '维护更新'
  const lead =
    changes.find((c) => c.type === 'feature') ||
    changes.find((c) => c.type === 'security') ||
    changes.find((c) => c.type === 'breaking') ||
    changes[0]
  const raw = String(lead.desc || '').trim()
  const clause = raw.split(/[；。]/)[0].trim()
  if (clause.length <= 30) return clause
  const colonHead = clause.split(/[：:]/)[0].trim()
  if (colonHead.length >= 6 && colonHead.length <= 26) return colonHead
  return `${clause.slice(0, 26)}…`
}

function extractSummary(changes) {
  if (!changes.length) return ''
  const parts = changes.slice(0, 2).map((c) => String(c.desc || '').trim())
  const joined = parts.join(' ')
  return joined.length > 135 ? `${joined.slice(0, 132)}…` : joined
}

function isMajorMilestone(version) {
  const parts = String(version || '').split('.')
  return parts.length >= 3 && parts[2] === '0'
}

function syncChangelogData(versionInfo) {
  const srcPath = path.join(repoRoot, 'assets', 'changelogs.json')
  const destDir = path.join(websiteDir, '.vitepress', 'theme', 'data')
  const destPath = path.join(destDir, 'changelogs.generated.json')

  if (!fs.existsSync(srcPath)) {
    throw new Error(`Changelog source not found: ${srcPath}`)
  }

  const rawEntries = JSON.parse(fs.readFileSync(srcPath, 'utf8'))
  const totals = {
    releases: rawEntries.length,
    changes: 0,
    feature: 0,
    fix: 0,
    improve: 0,
    security: 0,
    breaking: 0,
  }

  const releases = rawEntries.map((entry) => {
    const changes = (entry.changes || []).map((item) => {
      const type = normalizeChangeType(item.type)
      totals.changes += 1
      totals[type] += 1
      return {
        type,
        desc: String(item.desc || '').trim(),
      }
    })

    const counts = { feature: 0, fix: 0, improve: 0, security: 0, breaking: 0 }
    for (const c of changes) counts[c.type] += 1

    const series = classifySeries(entry.version)
    const dates = formatZhDate(entry.date)

    return {
      id: entry.id || entry.version,
      version: entry.version,
      date: entry.date,
      dateFull: dates.full,
      dateShort: dates.short,
      tag: entry.tag || 'stable',
      isLatest: entry.tag === 'latest',
      isMilestone: isMajorMilestone(entry.version),
      seriesId: series.id,
      seriesLabel: series.label,
      headline: extractHeadline(entry.version, changes),
      summary: extractSummary(changes),
      counts,
      changes,
    }
  })

  // Build ordered series groups for the left sticky timeline stepper
  const seriesOrder = []
  const seriesMap = new Map()
  for (const rel of releases) {
    if (!seriesMap.has(rel.seriesId)) {
      const group = { id: rel.seriesId, label: rel.seriesLabel, count: 0 }
      seriesMap.set(rel.seriesId, group)
      seriesOrder.push(group)
    }
    seriesMap.get(rel.seriesId).count += 1
  }

  const payload = {
    currentVersion: versionInfo.version,
    buildDate: versionInfo.buildDate,
    totals,
    series: seriesOrder,
    releases,
  }

  fs.mkdirSync(destDir, { recursive: true })
  fs.writeFileSync(destPath, `${JSON.stringify(payload, null, 2)}\n`, 'utf8')
  return totals
}

const versionInfo = readCurrentVersion()
const screenshotCount = syncScreenshots()
syncLogo()
const totals = syncChangelogData(versionInfo)
console.log(
  `[sync-docs] synced ${screenshotCount} screenshots, logo, and ${totals.releases} releases (${totals.changes} changes, current v${versionInfo.version})`,
)
