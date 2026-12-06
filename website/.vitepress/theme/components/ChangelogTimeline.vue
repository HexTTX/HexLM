<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import rawData from '../data/changelogs.generated.json'

type ChangeType = 'feature' | 'security' | 'fix' | 'improve' | 'breaking'
type FilterKey = 'all' | 'feature' | 'security' | 'breaking'

interface ChangeItem {
  type: ChangeType
  desc: string
}

interface ReleaseEntry {
  id: string
  version: string
  date: string
  dateFull: string
  dateShort: string
  tag: string
  isLatest: boolean
  isMilestone: boolean
  seriesId: string
  seriesLabel: string
  headline: string
  summary: string
  counts: Record<ChangeType, number>
  changes: ChangeItem[]
}

interface SeriesInfo {
  id: string
  label: string
  count: number
}

interface ChangelogDataset {
  currentVersion: string
  buildDate: string
  totals: {
    releases: number
    changes: number
    feature: number
    fix: number
    improve: number
    security: number
    breaking: number
  }
  series: SeriesInfo[]
  releases: ReleaseEntry[]
}

const dataset = rawData as ChangelogDataset

const activeFilter = ref<FilterKey>('all')
const searchQuery = ref('')
const activeSeriesId = ref<string>(dataset.series[0]?.id ?? '')
// Expand the second and third most recent major items (e.g. 3.8.1 & 3.8.0) on click; start crisp like PixPin
const expandedIds = ref<Record<string, boolean>>({})
const latestExpanded = ref(false)
const copiedCmd = ref(false)

const typeMeta: Record<ChangeType, { label: string; cls: string }> = {
  feature: { label: '新增', cls: 'tag-feature' },
  security: { label: '安全', cls: 'tag-security' },
  fix: { label: '修复', cls: 'tag-fix' },
  improve: { label: '优化', cls: 'tag-improve' },
  breaking: { label: '破坏性', cls: 'tag-breaking' },
}

const filters: Array<{ key: FilterKey; label: string }> = [
  { key: 'all', label: '全部' },
  { key: 'feature', label: '含新特性' },
  { key: 'security', label: '含安全加固' },
  { key: 'breaking', label: '含重大变更' },
]

const latestRelease = computed(() => dataset.releases.find((r) => r.isLatest) ?? dataset.releases[0])

const showFeaturedLatest = computed(
  () => activeFilter.value === 'all' && searchQuery.value.trim() === '' && Boolean(latestRelease.value),
)

const filteredReleases = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return dataset.releases.filter((rel) => {
    if (showFeaturedLatest.value && rel.id === latestRelease.value?.id) {
      return false
    }
    if (activeFilter.value !== 'all' && rel.counts[activeFilter.value] === 0) {
      return false
    }
    if (!q) return true
    if (rel.version.toLowerCase().includes(q) || rel.date.includes(q)) return true
    return rel.changes.some((c) => c.desc.toLowerCase().includes(q))
  })
})

const groupedTimeline = computed(() => {
  const map = new Map<string, { id: string; label: string; items: ReleaseEntry[] }>()
  for (const rel of filteredReleases.value) {
    let group = map.get(rel.seriesId)
    if (!group) {
      group = { id: rel.seriesId, label: rel.seriesLabel, items: [] }
      map.set(rel.seriesId, group)
    }
    group.items.push(rel)
  }
  return Array.from(map.values())
})

const visibleSeriesCountMap = computed(() => {
  const counts: Record<string, number> = {}
  for (const s of dataset.series) counts[s.id] = 0
  if (showFeaturedLatest.value && latestRelease.value) {
    counts[latestRelease.value.seriesId] = (counts[latestRelease.value.seriesId] || 0) + 1
  }
  for (const rel of filteredReleases.value) {
    counts[rel.seriesId] = (counts[rel.seriesId] || 0) + 1
  }
  return counts
})

function toggleRelease(id: string) {
  expandedIds.value[id] = !expandedIds.value[id]
}

function isReleaseExpanded(id: string) {
  return Boolean(expandedIds.value[id])
}

function scrollToSeries(seriesId: string) {
  activeSeriesId.value = seriesId
  const target =
    document.getElementById(`series-${seriesId}`) ||
    (seriesId === latestRelease.value?.seriesId ? document.getElementById('latest-release') : null)
  if (target) {
    const top = target.getBoundingClientRect().top + window.scrollY - 88
    window.scrollTo({ top, behavior: 'smooth' })
  }
}

function visibleChanges(rel: ReleaseEntry) {
  const q = searchQuery.value.trim().toLowerCase()
  return rel.changes.filter((c) => {
    if (activeFilter.value !== 'all' && c.type !== activeFilter.value) {
      // Keep all changes visible when expanded so reader has full context; highlight filter match instead
      return true
    }
    if (!q) return true
    return c.desc.toLowerCase().includes(q) || rel.version.toLowerCase().includes(q)
  })
}

function releaseCountBadges(rel: ReleaseEntry) {
  const order: ChangeType[] = ['feature', 'security', 'breaking', 'fix', 'improve']
  return order
    .filter((type) => rel.counts[type] > 0)
    .map((type) => ({
      type,
      label: typeMeta[type].label,
      cls: typeMeta[type].cls,
      count: rel.counts[type],
    }))
}

async function copyPullCmd() {
  const cmd = `docker pull ghcr.io/hexttx/hexlm:v${dataset.currentVersion}`
  try {
    await navigator.clipboard.writeText(cmd)
    copiedCmd.value = true
    window.setTimeout(() => {
      copiedCmd.value = false
    }, 1800)
  } catch {
    copiedCmd.value = false
  }
}

let observer: IntersectionObserver | null = null

onMounted(() => {
  if (typeof IntersectionObserver === 'undefined') return
  observer = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (entry.isIntersecting) {
          const sid = entry.target.getAttribute('data-series-id')
          if (sid) activeSeriesId.value = sid
        }
      }
    },
    { rootMargin: '-120px 0px -65% 0px', threshold: 0 },
  )
  document.querySelectorAll('[data-series-id]').forEach((el) => observer?.observe(el))
})

onBeforeUnmount(() => {
  observer?.disconnect()
})
</script>

<template>
  <div class="cl-page">
    <!-- Editorial Hero Header (PixPin-inspired crisp grid + giant typography + 3 stats) -->
    <header class="cl-hero">
      <div class="cl-hero-bg" aria-hidden="true">
        <div class="cl-grid-bg" />
        <div class="cl-orb cl-orb-1" />
        <div class="cl-orb cl-orb-2" />
      </div>

      <div class="cl-container cl-hero-inner">
        <nav class="cl-breadcrumb" aria-label="面包屑导航">
          <a href="/">首页</a>
          <span>/</span>
          <span>更新日志</span>
        </nav>

        <h1 class="cl-title">
          HexLM <span class="cl-title-accent">更新日志</span>
        </h1>

        <p class="cl-subtitle">
          每个正式版加了什么、修了什么、加固了什么，都按时间排在这里。最新版本
          <strong>v{{ latestRelease.version }}</strong> 于 {{ latestRelease.dateFull }} 发布。
        </p>

        <div class="cl-stats-row">
          <div class="cl-stat">
            <strong>{{ dataset.totals.releases }}</strong>
            <span>个正式版</span>
          </div>
          <div class="cl-stat">
            <strong>{{ dataset.totals.feature }}</strong>
            <span>项新增特性</span>
          </div>
          <div class="cl-stat">
            <strong>{{ dataset.totals.fix + dataset.totals.security }}</strong>
            <span>项修复与安全加固</span>
          </div>
        </div>
      </div>
    </header>

    <!-- Main 2-Column Layout: Sticky Left Rail + Right Timeline -->
    <div class="cl-body">
      <div class="cl-container cl-layout">
        <!-- Sticky Left Rail -->
        <aside class="cl-sidebar">
          <div class="cl-sidebar-sticky">
            <div class="cl-side-block">
              <div class="cl-side-label">按版本线</div>
              <ul class="cl-stepper">
                <li
                  v-for="series in dataset.series"
                  :key="series.id"
                  class="cl-stepper-item"
                  :class="{
                    active: activeSeriesId === series.id,
                    empty: (visibleSeriesCountMap[series.id] || 0) === 0,
                  }"
                >
                  <button type="button" @click="scrollToSeries(series.id)">
                    <span class="cl-stepper-dot" aria-hidden="true" />
                    <span class="cl-stepper-name">{{ series.label }}</span>
                    <span class="cl-stepper-count">{{ visibleSeriesCountMap[series.id] || 0 }} 个版本</span>
                  </button>
                </li>
              </ul>
            </div>

            <div class="cl-side-block">
              <div class="cl-side-label">筛选</div>
              <div class="cl-filter-pills">
                <button
                  v-for="item in filters"
                  :key="item.key"
                  type="button"
                  class="cl-filter-pill"
                  :class="{ active: activeFilter === item.key }"
                  @click="activeFilter = item.key"
                >
                  {{ item.label }}
                </button>
              </div>
              <div class="cl-search-wrap">
                <input
                  v-model="searchQuery"
                  type="search"
                  class="cl-search-input"
                  placeholder="搜索版本号或关键词…"
                  aria-label="搜索更新日志"
                />
              </div>
            </div>

            <div class="cl-side-card">
              <div class="cl-side-card-title">HexLM v{{ dataset.currentVersion }}</div>
              <div class="cl-side-card-meta">Docker · 单二进制 · Apache 2.0</div>
              <a class="cl-side-cta" href="/deploy/">立即部署</a>
              <div class="cl-side-links">
                <a href="https://demo.hexlm.org/login" target="_blank" rel="noopener noreferrer">在线演示 ↗</a>
                <a href="https://github.com/HexTTX/HexLM/releases" target="_blank" rel="noopener noreferrer">Releases ↗</a>
              </div>
            </div>
          </div>
        </aside>

        <!-- Right Release Stream -->
        <main class="cl-stream">
          <!-- Featured Latest Release Split Card -->
          <section
            v-if="showFeaturedLatest && latestRelease"
            id="latest-release"
            :data-series-id="latestRelease.seriesId"
            class="cl-featured-section"
          >
            <h2 class="cl-section-heading">最新版本</h2>

            <article class="cl-featured-card">
              <div class="cl-featured-left">
                <div class="cl-version-marquee">
                  <span class="cl-marquee-tag">v{{ latestRelease.version }} · /term</span>
                  <span class="cl-corner tl" aria-hidden="true" />
                  <span class="cl-corner tr" aria-hidden="true" />
                  <span class="cl-corner bl" aria-hidden="true" />
                  <span class="cl-corner br" aria-hidden="true" />
                  <div class="cl-version-giant">{{ latestRelease.version }}</div>
                </div>
                <div class="cl-featured-badges">
                  <span class="cl-badge-outline">正式版</span>
                  <span class="cl-badge-solid">最新</span>
                </div>
              </div>

              <div class="cl-featured-right">
                <div class="cl-featured-meta">
                  {{ latestRelease.dateFull }} · Go / Docker / 四端 SDK
                </div>
                <h3 class="cl-featured-headline">{{ latestRelease.headline }}</h3>
                <p v-if="!latestExpanded" class="cl-featured-summary">{{ latestRelease.summary }}</p>

                <div class="cl-pill-row">
                  <span
                    v-for="badge in releaseCountBadges(latestRelease)"
                    :key="badge.type"
                    class="cl-type-pill"
                    :class="badge.cls"
                  >
                    {{ badge.label }} {{ badge.count }}
                  </span>
                </div>

                <div class="cl-featured-actions">
                  <button
                    type="button"
                    class="cl-link-btn"
                    @click="latestExpanded = !latestExpanded"
                  >
                    {{ latestExpanded ? '收起本版详情 ↑' : '展开本版详情 ↓' }}
                  </button>
                  <a
                    class="cl-link-muted"
                    :href="`https://github.com/HexTTX/HexLM/releases/tag/v${latestRelease.version}`"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    GitHub Release ↗
                  </a>
                </div>

                <ul v-if="latestExpanded" class="cl-change-list cl-featured-list">
                  <li v-for="(item, idx) in latestRelease.changes" :key="idx">
                    <span class="cl-item-badge" :class="typeMeta[item.type].cls">
                      {{ typeMeta[item.type].label }}
                    </span>
                    <span class="cl-item-text">{{ item.desc }}</span>
                  </li>
                </ul>
              </div>
            </article>
          </section>

          <!-- Empty filter state -->
          <div v-if="groupedTimeline.length === 0 && !showFeaturedLatest" class="cl-empty">
            <p>没有找到匹配的更新记录。</p>
            <button
              type="button"
              class="cl-filter-pill active"
              @click="activeFilter = 'all'; searchQuery = ''"
            >
              重置筛选条件
            </button>
          </div>

          <!-- Series-Grouped Vertical Dashed Timeline -->
          <section
            v-for="group in groupedTimeline"
            :id="`series-${group.id}`"
            :key="group.id"
            :data-series-id="group.id"
            class="cl-series-section"
          >
            <div class="cl-series-header">
              <div class="cl-series-title-wrap">
                <h2 class="cl-series-title">{{ group.label }}</h2>
                <span class="cl-series-count">
                  {{
                    showFeaturedLatest && group.id === latestRelease?.seriesId
                      ? `另外 ${group.items.length} 个正式版`
                      : `${group.items.length} 个正式版`
                  }}
                </span>
              </div>
            </div>

            <div class="cl-timeline">
              <article
                v-for="rel in group.items"
                :key="rel.id"
                class="cl-timeline-row"
              >
                <div class="cl-timeline-node" aria-hidden="true" />

                <div class="cl-release-card" :class="{ expanded: isReleaseExpanded(rel.id) }">
                  <button
                    type="button"
                    class="cl-release-trigger"
                    :aria-expanded="isReleaseExpanded(rel.id)"
                    @click="toggleRelease(rel.id)"
                  >
                    <div class="cl-rel-col-ver">
                      <div class="cl-rel-ver">{{ rel.version }}</div>
                      <div class="cl-rel-date-row">
                        <span>{{ rel.dateShort }}</span>
                        <span v-if="rel.isMilestone" class="cl-milestone-tag">大版本</span>
                      </div>
                    </div>

                    <div class="cl-rel-col-body">
                      <div class="cl-rel-headline">{{ rel.headline }}</div>
                      <p class="cl-rel-summary">{{ rel.summary }}</p>
                      <div class="cl-pill-row">
                        <span
                          v-for="badge in releaseCountBadges(rel)"
                          :key="badge.type"
                          class="cl-type-pill"
                          :class="badge.cls"
                        >
                          {{ badge.label }} {{ badge.count }}
                        </span>
                      </div>
                    </div>

                    <div class="cl-rel-col-arrow" aria-hidden="true">
                      <span class="cl-arrow-circle" :class="{ open: isReleaseExpanded(rel.id) }">→</span>
                    </div>
                  </button>

                  <div v-if="isReleaseExpanded(rel.id)" class="cl-release-detail">
                    <ul class="cl-change-list">
                      <li v-for="(item, idx) in visibleChanges(rel)" :key="idx">
                        <span class="cl-item-badge" :class="typeMeta[item.type].cls">
                          {{ typeMeta[item.type].label }}
                        </span>
                        <span class="cl-item-text">{{ item.desc }}</span>
                      </li>
                    </ul>
                    <div class="cl-detail-footer">
                      <span class="cl-detail-date">发布日期：{{ rel.dateFull }}</span>
                      <a
                        :href="`https://github.com/HexTTX/HexLM/releases/tag/v${rel.version}`"
                        target="_blank"
                        rel="noopener noreferrer"
                      >
                        在 GitHub 查看 v{{ rel.version }} ↗
                      </a>
                    </div>
                  </div>
                </div>
              </article>
            </div>
          </section>

          <!-- Compact Release Verification Strip -->
          <section class="cl-verify-strip">
            <div class="cl-verify-copy">
              <strong>镜像与发行包校验</strong>
              <span>每个正式版均同步推送锁定版本标签与 SHA-256 校验文件，生产升级请优先固定版本号并通过 <code>dbmigrate</code> 迁移。</span>
            </div>
            <div class="cl-verify-cmd">
              <code>docker pull ghcr.io/hexttx/hexlm:v{{ dataset.currentVersion }}</code>
              <button type="button" @click="copyPullCmd">
                {{ copiedCmd ? '已复制 ✓' : '复制' }}
              </button>
            </div>
          </section>
        </main>
      </div>
    </div>
  </div>
</template>

<style scoped>
.cl-page {
  color: var(--hexlm-ink);
  min-height: 100vh;
}

.cl-container {
  max-width: 1180px;
  margin: 0 auto;
  padding: 0 1.5rem;
}

/* Editorial Hero */
.cl-hero {
  position: relative;
  overflow: hidden;
  padding: 3.75rem 0 3.25rem;
  border-bottom: 1px solid var(--hexlm-border);
  background: var(--vp-c-bg);
}

.cl-hero-bg {
  position: absolute;
  inset: 0;
  pointer-events: none;
}

.cl-grid-bg {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(to right, rgba(16, 185, 129, 0.06) 1px, transparent 1px),
    linear-gradient(to bottom, rgba(16, 185, 129, 0.06) 1px, transparent 1px);
  background-size: 40px 40px;
}

.cl-orb {
  position: absolute;
  border-radius: 999px;
}

.cl-orb-1 {
  width: 440px;
  height: 440px;
  top: -110px;
  right: 6%;
  background: radial-gradient(circle, rgba(16, 185, 129, 0.14), rgba(20, 184, 166, 0.04) 68%, transparent 72%);
}

.cl-orb-2 {
  width: 280px;
  height: 280px;
  bottom: -90px;
  right: -40px;
  background: radial-gradient(circle, rgba(56, 189, 248, 0.13), transparent 70%);
}

.cl-hero-inner {
  position: relative;
  z-index: 1;
}

.cl-breadcrumb {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  font-size: 0.84rem;
  color: var(--hexlm-ink-muted);
  margin-bottom: 1.15rem;
}

.cl-breadcrumb a {
  color: var(--hexlm-ink-muted);
  text-decoration: none;
}

.cl-breadcrumb a:hover {
  color: var(--vp-c-brand-1);
}

.cl-title {
  margin: 0;
  font-size: clamp(2.3rem, 4.5vw, 3.35rem);
  font-weight: 900;
  letter-spacing: -0.035em;
  line-height: 1.12;
  color: var(--hexlm-ink);
}

.cl-title-accent {
  background: linear-gradient(115deg, #059669 0%, #10b981 50%, #0ea5e9 100%);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}

:global(.dark) .cl-title-accent {
  background: linear-gradient(115deg, #34d399 0%, #10b981 48%, #38bdf8 100%);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}

.cl-subtitle {
  margin: 1rem 0 0;
  max-width: 660px;
  font-size: 1rem;
  line-height: 1.7;
  color: var(--hexlm-ink-muted);
}

.cl-subtitle strong {
  color: var(--hexlm-ink);
  font-weight: 700;
}

.cl-stats-row {
  margin-top: 2rem;
  display: flex;
  flex-wrap: wrap;
  gap: 2.25rem;
}

.cl-stat {
  display: inline-flex;
  align-items: baseline;
  gap: 0.45rem;
}

.cl-stat strong {
  font-size: 1.9rem;
  font-weight: 800;
  letter-spacing: -0.03em;
  color: var(--hexlm-ink);
}

.cl-stat span {
  font-size: 0.88rem;
  color: var(--hexlm-ink-muted);
}

/* Body 2-Column Layout */
.cl-body {
  padding: 2.75rem 0 4.5rem;
  background: var(--hexlm-surface-elevated);
}

.cl-layout {
  display: grid;
  grid-template-columns: 224px minmax(0, 1fr);
  gap: 2.75rem;
  align-items: stretch;
}

/* Left Sticky Sidebar */
.cl-sidebar {
  align-self: stretch;
}

.cl-sidebar-sticky {
  position: sticky;
  top: 86px;
  display: flex;
  flex-direction: column;
  gap: 1.65rem;
}

.cl-side-label {
  font-size: 0.78rem;
  font-weight: 600;
  color: var(--hexlm-ink-muted);
  margin-bottom: 0.8rem;
}

.cl-stepper {
  position: relative;
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
}

.cl-stepper::before {
  content: '';
  position: absolute;
  left: 6px;
  top: 12px;
  bottom: 12px;
  width: 0;
  border-left: 1.5px dashed rgba(16, 185, 129, 0.45);
}

.cl-stepper-item button {
  position: relative;
  width: 100%;
  display: flex;
  align-items: center;
  gap: 0.7rem;
  padding: 0.38rem 0;
  border: none;
  background: transparent;
  cursor: pointer;
  text-align: left;
  color: var(--hexlm-ink-muted);
  transition: color 0.15s ease;
}

.cl-stepper-item button:hover {
  color: var(--hexlm-ink);
}

.cl-stepper-item.empty button {
  opacity: 0.42;
}

.cl-stepper-dot {
  position: relative;
  z-index: 1;
  width: 13px;
  height: 13px;
  border-radius: 999px;
  border: 2px solid #10b981;
  background: var(--hexlm-surface-elevated);
  flex-shrink: 0;
  transition: all 0.15s ease;
}

.cl-stepper-item.active .cl-stepper-dot {
  background: #10b981;
  box-shadow: 0 0 0 4px rgba(16, 185, 129, 0.2);
}

.cl-stepper-name {
  font-size: 0.94rem;
  font-weight: 700;
  color: var(--hexlm-ink);
  flex: 1;
}

.cl-stepper-item.active .cl-stepper-name {
  color: var(--vp-c-brand-1);
}

.cl-stepper-count {
  font-size: 0.76rem;
  color: var(--hexlm-ink-muted);
}

.cl-filter-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 0.45rem;
}

.cl-filter-pill {
  padding: 0.36rem 0.8rem;
  border-radius: 999px;
  font-size: 0.8rem;
  font-weight: 600;
  color: var(--hexlm-ink-muted);
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border-strong);
  cursor: pointer;
  transition: all 0.15s ease;
}

.cl-filter-pill:hover {
  color: var(--hexlm-ink);
  border-color: var(--hexlm-emerald);
}

.cl-filter-pill.active {
  color: #ffffff;
  background: #0f172a;
  border-color: #0f172a;
}

:global(.dark) .cl-filter-pill.active {
  color: #052e16;
  background: #34d399;
  border-color: #34d399;
}

.cl-search-wrap {
  margin-top: 0.75rem;
}

.cl-search-input {
  width: 100%;
  padding: 0.48rem 0.75rem;
  border-radius: 10px;
  font-size: 0.82rem;
  color: var(--hexlm-ink);
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border-strong);
  outline: none;
  transition: border-color 0.15s ease;
}

.cl-search-input:focus {
  border-color: var(--hexlm-emerald);
}

.cl-side-card {
  padding: 1.15rem;
  border-radius: 16px;
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border);
  box-shadow: 0 10px 28px -20px rgba(0, 0, 0, 0.14);
}

.cl-side-card-title {
  font-size: 0.96rem;
  font-weight: 800;
  color: var(--hexlm-ink);
}

.cl-side-card-meta {
  margin-top: 0.25rem;
  font-size: 0.76rem;
  color: var(--hexlm-ink-muted);
}

.cl-side-cta {
  display: block;
  margin-top: 0.9rem;
  padding: 0.56rem 0.9rem;
  border-radius: 10px;
  text-align: center;
  font-size: 0.86rem;
  font-weight: 700;
  text-decoration: none;
  color: #ffffff;
  background: linear-gradient(135deg, #10b981 0%, #059669 100%);
  box-shadow: 0 8px 20px -10px rgba(16, 185, 129, 0.75);
}

.cl-side-cta:hover {
  filter: brightness(1.05);
}

.cl-side-links {
  margin-top: 0.75rem;
  display: flex;
  justify-content: space-between;
  font-size: 0.76rem;
}

.cl-side-links a {
  color: var(--hexlm-ink-muted);
  text-decoration: none;
}

.cl-side-links a:hover {
  color: var(--vp-c-brand-1);
}

/* Featured Latest Card */
.cl-section-heading {
  margin: 0 0 1rem;
  font-size: 1.35rem;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: var(--hexlm-ink);
}

.cl-featured-section {
  margin-bottom: 2.75rem;
}

.cl-featured-card {
  display: grid;
  grid-template-columns: 300px minmax(0, 1fr);
  border-radius: 22px;
  overflow: hidden;
  border: 1px solid var(--hexlm-border-strong);
  background: var(--hexlm-surface);
  box-shadow: 0 20px 50px -30px rgba(16, 185, 129, 0.28);
}

.cl-featured-left {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 1.15rem;
  padding: 2.25rem 1.5rem;
  background: linear-gradient(160deg, rgba(16, 185, 129, 0.1) 0%, rgba(14, 165, 233, 0.08) 100%);
  border-right: 1px solid var(--hexlm-border);
}

:global(.dark) .cl-featured-left {
  background: linear-gradient(160deg, rgba(16, 185, 129, 0.14) 0%, rgba(6, 78, 59, 0.2) 100%);
}

.cl-version-marquee {
  position: relative;
  padding: 1.1rem 1.85rem;
  border: 1.5px dashed #10b981;
  border-radius: 4px;
}

.cl-marquee-tag {
  position: absolute;
  top: -24px;
  left: -1px;
  padding: 0.14rem 0.48rem;
  border-radius: 5px;
  font-family: var(--vp-font-family-mono);
  font-size: 0.7rem;
  font-weight: 700;
  color: #ffffff;
  background: #059669;
  white-space: nowrap;
}

.cl-corner {
  position: absolute;
  width: 7px;
  height: 7px;
  background: var(--hexlm-surface);
  border: 1.5px solid #10b981;
}

.cl-corner.tl { top: -4px; left: -4px; }
.cl-corner.tr { top: -4px; right: -4px; }
.cl-corner.bl { bottom: -4px; left: -4px; }
.cl-corner.br { bottom: -4px; right: -4px; }

.cl-version-giant {
  font-size: 3.1rem;
  font-weight: 900;
  letter-spacing: -0.04em;
  line-height: 1;
  background: linear-gradient(120deg, #0f172a 0%, #059669 58%, #0284c7 100%);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}

:global(.dark) .cl-version-giant {
  background: linear-gradient(120deg, #ecfdf5 0%, #34d399 55%, #38bdf8 100%);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}

.cl-featured-badges {
  display: inline-flex;
  gap: 0.45rem;
}

.cl-badge-outline {
  padding: 0.18rem 0.62rem;
  border-radius: 6px;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--vp-c-brand-1);
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border-strong);
}

.cl-badge-solid {
  padding: 0.18rem 0.62rem;
  border-radius: 6px;
  font-size: 0.75rem;
  font-weight: 700;
  color: #ffffff;
  background: #0f172a;
}

:global(.dark) .cl-badge-solid {
  color: #052e16;
  background: #34d399;
}

.cl-featured-right {
  padding: 1.75rem 1.9rem;
}

.cl-featured-meta {
  font-size: 0.82rem;
  color: var(--hexlm-ink-muted);
}

.cl-featured-headline {
  margin: 0.5rem 0 0.55rem;
  font-size: 1.32rem;
  font-weight: 800;
  letter-spacing: -0.02em;
  line-height: 1.35;
  color: var(--hexlm-ink);
}

.cl-featured-summary {
  margin: 0 0 1rem;
  font-size: 0.9rem;
  line-height: 1.65;
  color: var(--hexlm-ink-muted);
}

.cl-featured-actions {
  margin-top: 1rem;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 1.1rem;
}

.cl-link-btn {
  padding: 0;
  border: none;
  background: transparent;
  font-size: 0.88rem;
  font-weight: 700;
  color: var(--vp-c-brand-1);
  cursor: pointer;
}

.cl-link-btn:hover {
  text-decoration: underline;
}

.cl-link-muted {
  font-size: 0.84rem;
  font-weight: 600;
  color: var(--hexlm-ink-muted);
  text-decoration: none;
}

.cl-link-muted:hover {
  color: var(--vp-c-brand-1);
}

.cl-featured-list {
  margin-top: 1.15rem !important;
  padding-top: 1rem !important;
  border-top: 1px dashed var(--hexlm-border);
}

/* Series Timeline */
.cl-series-section {
  margin-bottom: 2.75rem;
}

.cl-series-header {
  margin-bottom: 1.15rem;
  display: flex;
  align-items: baseline;
  justify-content: space-between;
}

.cl-series-title-wrap {
  display: inline-flex;
  align-items: baseline;
  gap: 0.75rem;
}

.cl-series-title {
  margin: 0;
  font-size: 1.75rem;
  font-weight: 900;
  letter-spacing: -0.03em;
  color: var(--hexlm-ink);
}

.cl-series-count {
  font-size: 0.86rem;
  color: var(--hexlm-ink-muted);
}

.cl-timeline {
  position: relative;
  padding-left: 26px;
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.cl-timeline::before {
  content: '';
  position: absolute;
  left: 6px;
  top: 28px;
  bottom: 28px;
  width: 0;
  border-left: 1.5px dashed rgba(16, 185, 129, 0.45);
}

.cl-timeline-row {
  position: relative;
}

.cl-timeline-node {
  position: absolute;
  left: -26px;
  top: 26px;
  width: 13px;
  height: 13px;
  border-radius: 999px;
  border: 2px solid #10b981;
  background: var(--hexlm-surface-elevated);
  z-index: 1;
}

.cl-release-card {
  border-radius: 18px;
  border: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface);
  transition: border-color 0.16s ease, box-shadow 0.16s ease, transform 0.16s ease;
}

.cl-release-card:hover {
  border-color: var(--hexlm-border-strong);
  box-shadow: 0 12px 30px -22px rgba(16, 185, 129, 0.32);
}

.cl-release-card.expanded {
  border-color: var(--hexlm-border-strong);
}

.cl-release-trigger {
  width: 100%;
  display: grid;
  grid-template-columns: 126px minmax(0, 1fr) 40px;
  gap: 1.15rem;
  align-items: center;
  padding: 1.35rem 1.45rem;
  border: none;
  background: transparent;
  text-align: left;
  cursor: pointer;
}

.cl-rel-ver {
  font-size: 1.25rem;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: var(--hexlm-ink);
}

.cl-rel-date-row {
  margin-top: 0.25rem;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem;
  font-size: 0.78rem;
  color: var(--hexlm-ink-muted);
}

.cl-milestone-tag {
  padding: 0.08rem 0.42rem;
  border-radius: 5px;
  font-size: 0.68rem;
  font-weight: 700;
  color: #059669;
  background: rgba(16, 185, 129, 0.12);
}

:global(.dark) .cl-milestone-tag {
  color: #34d399;
}

.cl-rel-headline {
  font-size: 1.04rem;
  font-weight: 700;
  line-height: 1.4;
  color: var(--hexlm-ink);
}

.cl-rel-summary {
  margin: 0.35rem 0 0.75rem;
  font-size: 0.86rem;
  line-height: 1.62;
  color: var(--hexlm-ink-muted);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.cl-pill-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
}

.cl-type-pill {
  padding: 0.18rem 0.58rem;
  border-radius: 7px;
  font-size: 0.74rem;
  font-weight: 600;
}

.cl-arrow-circle {
  width: 34px;
  height: 34px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 0.92rem;
  color: var(--hexlm-ink-muted);
  border: 1px solid var(--hexlm-border-strong);
  background: var(--hexlm-surface-elevated);
  transition: transform 0.18s ease, color 0.15s ease, border-color 0.15s ease;
}

.cl-release-trigger:hover .cl-arrow-circle {
  color: var(--vp-c-brand-1);
  border-color: var(--hexlm-emerald);
}

.cl-arrow-circle.open {
  transform: rotate(90deg);
  color: var(--vp-c-brand-1);
  border-color: var(--hexlm-emerald);
}

/* Expanded Detail List */
.cl-release-detail {
  padding: 0 1.45rem 1.35rem;
  border-top: 1px dashed var(--hexlm-border);
}

.cl-change-list {
  list-style: none;
  margin: 1rem 0 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
}

.cl-change-list li {
  display: flex;
  align-items: flex-start;
  gap: 0.65rem;
  font-size: 0.88rem;
  line-height: 1.65;
  color: var(--hexlm-ink);
}

.cl-item-badge {
  flex-shrink: 0;
  margin-top: 3px;
  padding: 0.12rem 0.5rem;
  border-radius: 6px;
  font-size: 0.72rem;
  font-weight: 700;
}

.cl-item-text {
  flex: 1;
}

/* Semantic Type Colors (Crisp in Light + Dark) */
.tag-feature {
  color: #047857;
  background: rgba(16, 185, 129, 0.14);
}
.tag-improve {
  color: #0369a1;
  background: rgba(14, 165, 233, 0.14);
}
.tag-fix {
  color: #b45309;
  background: rgba(245, 158, 11, 0.15);
}
.tag-security {
  color: #be123c;
  background: rgba(244, 63, 94, 0.14);
}
.tag-breaking {
  color: #7e22ce;
  background: rgba(168, 85, 247, 0.15);
}

:global(.dark) .tag-feature { color: #34d399; background: rgba(16, 185, 129, 0.18); }
:global(.dark) .tag-improve { color: #38bdf8; background: rgba(14, 165, 233, 0.18); }
:global(.dark) .tag-fix { color: #fbbf24; background: rgba(245, 158, 11, 0.18); }
:global(.dark) .tag-security { color: #fb7185; background: rgba(244, 63, 94, 0.18); }
:global(.dark) .tag-breaking { color: #c084fc; background: rgba(168, 85, 247, 0.18); }

.cl-detail-footer {
  margin-top: 1rem;
  padding-top: 0.85rem;
  border-top: 1px solid var(--hexlm-border);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  font-size: 0.8rem;
  color: var(--hexlm-ink-muted);
}

.cl-detail-footer a {
  font-weight: 600;
  color: var(--vp-c-brand-1);
  text-decoration: none;
}

.cl-detail-footer a:hover {
  text-decoration: underline;
}

/* Empty State & Verification Strip */
.cl-empty {
  padding: 3rem 1.5rem;
  border-radius: 18px;
  border: 1px dashed var(--hexlm-border-strong);
  background: var(--hexlm-surface);
  text-align: center;
  color: var(--hexlm-ink-muted);
}

.cl-empty p {
  margin: 0 0 1rem;
}

.cl-verify-strip {
  margin-top: 2rem;
  padding: 1.35rem 1.5rem;
  border-radius: 18px;
  border: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
}

.cl-verify-copy {
  max-width: 500px;
}

.cl-verify-copy strong {
  display: block;
  font-size: 0.94rem;
  color: var(--hexlm-ink);
  margin-bottom: 0.25rem;
}

.cl-verify-copy span {
  font-size: 0.82rem;
  line-height: 1.6;
  color: var(--hexlm-ink-muted);
}

.cl-verify-cmd {
  display: inline-flex;
  align-items: center;
  gap: 0.65rem;
  padding: 0.5rem 0.75rem;
  border-radius: 10px;
  border: 1px solid var(--hexlm-border-strong);
  background: var(--hexlm-surface-elevated);
}

.cl-verify-cmd code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.8rem;
  color: var(--hexlm-ink);
}

.cl-verify-cmd button {
  padding: 0.22rem 0.58rem;
  border-radius: 6px;
  font-size: 0.74rem;
  font-weight: 600;
  color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
  border: 1px solid var(--hexlm-border);
  cursor: pointer;
}

/* Responsive */
@media (max-width: 960px) {
  .cl-layout {
    grid-template-columns: 1fr;
    gap: 2rem;
  }

  .cl-sidebar-sticky {
    position: static;
  }

  .cl-featured-card {
    grid-template-columns: 1fr;
  }

  .cl-featured-left {
    border-right: none;
    border-bottom: 1px solid var(--hexlm-border);
  }
}

@media (max-width: 640px) {
  .cl-release-trigger {
    grid-template-columns: 1fr 34px;
  }

  .cl-rel-col-ver {
    grid-column: 1 / -1;
    display: flex;
    align-items: baseline;
    gap: 0.65rem;
  }
}
</style>
