<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import changelogData from '../data/changelogs.generated.json'

interface StoryAct {
  id: 'pain' | 'spark' | 'forge' | 'gift'
  num: string
  period: string
  tab: string
  title: string
  caption: string
  durationMs: number
}

const totalReleases = changelogData.totals?.releases ?? 45
const totalChanges = changelogData.totals?.changes ?? 302
const currentVer = changelogData.currentVersion ?? '3.8.3'

const acts: StoryAct[] = [
  {
    id: 'pain',
    num: '01',
    period: '2022 – 2025',
    tab: '隐忍',
    title: '授权费年年看涨，开发者却无处可迁',
    caption: '商业授权连年提价、接口黑盒、按流水抽成——用过市面上很多方案，总觉得差些意思，却只能继续续费。',
    durationMs: 4800,
  },
  {
    id: 'spark',
    num: '02',
    period: '2025.12',
    tab: '起步',
    title: 'AI 时代推开了门，从一份 Hello World 开始',
    caption: '2025 年底敲下第一行代码。策略几经变更、仓库重建过两次，哪怕数度濒临停摆，也不甘心做半成品。',
    durationMs: 4800,
  },
  {
    id: 'forge',
    num: '03',
    period: '2026.01 – 2026.12',
    tab: '一年淬炼',
    title: `365 个日夜、${totalReleases} 个正式版，一步步踩实`,
    caption: `从 2026 年 1 月架构重制，到 10 月全新 /term 二进制协议与四端 SDK 落地，再到 12 月 v${currentVer} 完成单机高并发压测。`,
    durationMs: 5200,
  },
  {
    id: 'gift',
    num: '04',
    period: '2026.12 · 开源',
    tab: '交付社区',
    title: '把它捧到你面前——网络授权，理应留给开源社区',
    caption: '如今状态足够扎实，也已在真实生产中稳定运行。现以 Apache 2.0 完全开源，欢迎借鉴，也期待共同完善。',
    durationMs: 6600,
  },
]

const invoices = [
  { year: '2022', item: '商业网络授权 · 基础版年费', note: '闭源黑盒', price: '¥ 999 / 年', high: false },
  { year: '2023', item: '标准版调价通知 · 接口并发收紧', note: '上调 200%', price: '¥ 2,999 / 年', high: false },
  { year: '2024', item: '商业版强制升级 · 绑定专有 SDK', note: '迁移受阻', price: '¥ 6,800 / 年', high: true },
  { year: '2025', item: '年度续费账单 · 附加交易流水抽成', note: '只能接受', price: '¥ 9,999+ / 年', high: true },
]

const milestones = [
  { date: '2025.12', ver: 'Init', label: 'Hello World' },
  { date: '2026.01', ver: 'v1.0.0', label: '架构重制' },
  { date: '2026.03', ver: 'v2.0.0', label: '多端演进' },
  { date: '2026.08', ver: 'v3.7.5', label: '全链路加固' },
  { date: '2026.10', ver: 'v3.8.0', label: '/term 与四端 SDK' },
  { date: '2026.12', ver: `v${currentVer}`, label: '压测落成开源' },
]

const activeIndex = ref(0)
const isPlaying = ref(true)
const letterOpen = ref(false)
const stageKey = ref(0)

const currentAct = computed(() => acts[activeIndex.value] ?? acts[0])

let timerId: number | null = null

function clearTimer() {
  if (timerId !== null) {
    window.clearTimeout(timerId)
    timerId = null
  }
}

function scheduleNext() {
  clearTimer()
  if (!isPlaying.value) return
  timerId = window.setTimeout(() => {
    activeIndex.value = (activeIndex.value + 1) % acts.length
    stageKey.value += 1
    scheduleNext()
  }, currentAct.value.durationMs)
}

function selectAct(idx: number) {
  activeIndex.value = idx
  stageKey.value += 1
  if (isPlaying.value) scheduleNext()
}

function togglePlay() {
  isPlaying.value = !isPlaying.value
  if (isPlaying.value) {
    scheduleNext()
  } else {
    clearTimer()
  }
}

function replay() {
  activeIndex.value = 0
  stageKey.value += 1
  isPlaying.value = true
  scheduleNext()
}

onMounted(() => {
  const prefersReduced =
    typeof window !== 'undefined' &&
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  if (prefersReduced) {
    isPlaying.value = false
    activeIndex.value = 3
    return
  }
  scheduleNext()
})

onBeforeUnmount(() => {
  clearTimer()
})
</script>

<template>
  <section class="story-sec" aria-label="项目缘起">
    <div class="story-wrap">
      <div class="story-head">
        <div>
          <span class="story-kicker">项目缘起 · 2025.12 — 2026.12</span>
          <h2>为什么亲手做一套开源网络授权系统</h2>
        </div>
        <div class="story-actions">
          <button type="button" class="story-ctrl" @click="togglePlay">
            {{ isPlaying ? '暂停' : '播放' }}
          </button>
          <button type="button" class="story-ctrl" @click="replay">
            重播
          </button>
        </div>
      </div>

      <!-- Restrained Console-Grade Story Frame -->
      <div class="story-frame">
        <!-- Segmented Chapter Tabs (HexLM console aesthetic) -->
        <div class="story-tabs" role="tablist" aria-label="缘起章节">
          <button
            v-for="(act, idx) in acts"
            :key="act.id"
            type="button"
            role="tab"
            :aria-selected="activeIndex === idx"
            class="story-tab"
            :class="{ active: activeIndex === idx, passed: idx < activeIndex }"
            @click="selectAct(idx)"
          >
            <div class="story-tab-meta">
              <span class="story-tab-num">{{ act.num }}</span>
              <span class="story-tab-period">{{ act.period }}</span>
            </div>
            <div class="story-tab-name">{{ act.tab }}</div>
            <div class="story-tab-bar">
              <span
                v-if="activeIndex === idx"
                :key="`bar-${stageKey}`"
                class="story-tab-fill"
                :class="{ paused: !isPlaying }"
                :style="{ animationDuration: `${act.durationMs}ms` }"
              />
              <span v-else-if="idx < activeIndex" class="story-tab-fill done" />
            </div>
          </button>
        </div>

        <!-- Stage Canvas -->
        <div class="story-stage">
          <!-- ACT 1: Calm Escalating Renewal Ledger -->
          <div v-if="currentAct.id === 'pain'" :key="`pain-${stageKey}`" class="scene scene-fade">
            <div class="ledger-card">
              <div class="ledger-head">
                <span class="ledger-title">第三方授权商 · 历年续费记录</span>
                <span class="ledger-tag">闭源托管 · 被动续费</span>
              </div>
              <div class="ledger-rows">
                <div
                  v-for="(row, idx) in invoices"
                  :key="row.year"
                  class="ledger-row"
                  :class="{ high: row.high }"
                  :style="{ animationDelay: `${idx * 220}ms` }"
                >
                  <span class="ledger-year">{{ row.year }}</span>
                  <span class="ledger-item">{{ row.item }}</span>
                  <span class="ledger-note">{{ row.note }}</span>
                  <span class="ledger-price">{{ row.price }}</span>
                </div>
              </div>
            </div>
          </div>

          <!-- ACT 2: Hello World Terminal + Engineering Notes -->
          <div v-else-if="currentAct.id === 'spark'" :key="`spark-${stageKey}`" class="scene scene-fade">
            <div class="spark-grid">
              <div class="spark-term">
                <div class="spark-term-bar">
                  <span>2025-12 · hexlm / main.go</span>
                  <span>go 1.25+</span>
                </div>
                <pre class="spark-term-code"><code><span class="c-muted">$ git init hexlm</span>
<span class="c-muted">Initialized empty Git repository</span>

<span class="c-accent">package</span> main

<span class="c-accent">func</span> main() &#123;
    fmt.Println(<span class="c-str">"Hello, World"</span>)
&#125;<span class="c-cursor" /></code></pre>
              </div>

              <div class="spark-notes">
                <div class="spark-note" style="animation-delay: 120ms">
                  <span>01</span>
                  <div>
                    <strong>AI 协作改变了工程边界</strong>
                    <p>一个人兼任桌面开发与产品经理，也能从零规划完整授权底座。</p>
                  </div>
                </div>
                <div class="spark-note" style="animation-delay: 280ms">
                  <span>02</span>
                  <div>
                    <strong>两度重建，拒绝凑合</strong>
                    <p>策略路线几轮推演，宁可推倒重来，也不留下凑合能用的半成品。</p>
                  </div>
                </div>
                <div class="spark-note" style="animation-delay: 440ms">
                  <span>03</span>
                  <div>
                    <strong>半个月定规划，半个月跑压测</strong>
                    <p>每一层协议加密、SQLite 锁边界与多副本容灾都经真实基准验证。</p>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <!-- ACT 3: Real Chronological Release Ruler -->
          <div v-else-if="currentAct.id === 'forge'" :key="`forge-${stageKey}`" class="scene scene-fade">
            <div class="forge-box">
              <div class="forge-metrics">
                <div>
                  <strong>365 天</strong>
                  <span>2025.12 — 2026.12</span>
                </div>
                <div>
                  <strong>{{ totalReleases }} 个正式版</strong>
                  <span>逐版可查演进记录</span>
                </div>
                <div>
                  <strong>{{ totalChanges }} 项变更</strong>
                  <span>架构 · 安全 · 性能压测</span>
                </div>
                <div>
                  <strong>20,000+</strong>
                  <span>单机稳态心跳标定</span>
                </div>
              </div>

              <div class="forge-ruler">
                <div class="forge-line" aria-hidden="true">
                  <div class="forge-sweep" />
                </div>
                <div class="forge-nodes">
                  <div
                    v-for="(m, idx) in milestones"
                    :key="m.ver"
                    class="forge-node"
                    :style="{ animationDelay: `${idx * 100}ms` }"
                  >
                    <span class="forge-date">{{ m.date }}</span>
                    <span class="forge-dot" />
                    <strong>{{ m.ver }}</strong>
                    <span class="forge-label">{{ m.label }}</span>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <!-- ACT 4: Minimalist Line-Art Hands Presenting HexLM Forward -->
          <div v-else :key="`gift-${stageKey}`" class="scene scene-fade">
            <div class="gift-grid">
              <div class="gift-stage">
                <svg
                  class="gift-svg"
                  viewBox="0 0 360 220"
                  fill="none"
                  role="img"
                  aria-label="开发者双手托起 HexLM 徽标向视角前方呈递"
                >
                  <!-- Subtle architectural concentric guide arcs -->
                  <circle cx="180" cy="100" r="82" stroke="currentColor" stroke-opacity="0.08" stroke-dasharray="3 4" />
                  <circle cx="180" cy="100" r="56" stroke="currentColor" stroke-opacity="0.1" />

                  <!-- Minimalist fine-line hands lifting forward from bottom edge -->
                  <g class="gift-hands" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
                    <!-- Left hand contour -->
                    <path d="M58 210 C76 172, 102 152, 130 150 C142 149, 154 155, 162 164" stroke-opacity="0.5" />
                    <path d="M108 164 C124 156, 144 158, 160 172 L152 184 C132 180, 110 186, 88 210" stroke-opacity="0.35" />
                    <!-- Right hand contour -->
                    <path d="M302 210 C284 172, 258 152, 230 150 C218 149, 206 155, 198 164" stroke-opacity="0.5" />
                    <path d="M252 164 C236 156, 216 158, 200 172 L208 184 C228 180, 250 186, 272 210" stroke-opacity="0.35" />
                  </g>

                  <!-- Levitating Product Plaque moving gently toward viewer -->
                  <g class="gift-plaque">
                    <rect
                      x="118"
                      y="38"
                      width="124"
                      height="112"
                      rx="18"
                      class="gift-plaque-bg"
                      stroke="#0d9b6a"
                      stroke-width="1.5"
                    />
                    <image href="/logo.svg" x="158" y="58" width="44" height="44" />
                    <text x="180" y="122" text-anchor="middle" class="gift-plaque-title" font-size="14" font-weight="700">HexLM</text>
                    <text x="180" y="138" text-anchor="middle" fill="#0d9b6a" font-size="10" font-family="monospace">v{{ currentVer }} · Apache 2.0</text>
                  </g>
                </svg>
              </div>

              <div class="gift-copy">
                <blockquote>
                  「网络授权在如今这个时代，应该属于开发者们，应该留给开源社区。」
                </blockquote>
                <p>
                  历经一年沉淀并已在真实生产落地。欢迎自由部署与借鉴设计，也欢迎社区共同完善四端 SDK、商城与生态。
                </p>
                <div class="gift-links">
                  <a class="gift-btn-primary" href="/changelog/">查看完整 {{ totalReleases }} 版历程 →</a>
                  <a
                    class="gift-btn-muted"
                    href="https://github.com/HexTTX/HexLM"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    GitHub 仓库 ↗
                  </a>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Calm Bottom Narrative Line -->
        <div class="story-caption">
          <strong>{{ currentAct.title }}</strong>
          <span>{{ currentAct.caption }}</span>
        </div>
      </div>

      <!-- Quiet Collapsible Author's Letter -->
      <div class="letter-box">
        <button
          type="button"
          class="letter-trigger"
          :aria-expanded="letterOpen"
          @click="letterOpen = !letterOpen"
        >
          <span>作者开源手记 · 2025 年 12 月至 2026 年 12 月</span>
          <span class="letter-icon">{{ letterOpen ? '收起' : '展开阅读' }}</span>
        </button>

        <div v-if="letterOpen" class="letter-body">
          <p>
            我是一名桌面开发兼产品经理。过去用过很多网络授权方案，总是觉得哪里都差点意思，于是有了 HexLM。
            项目起于 2025 年 12 月的一份 <code>Hello World</code>，路线经过几轮推演，仓库也推倒重建过两次，中间有过几次流产的风险。我不甘心凑合——要做，就做到心目中最好、最扎实的样子。
          </p>
          <p>
            这一年里借助 AI 编程工具不断迭代：花半个月做架构计划，又花半个月做性能与安全压测，中途也经历过停摆与波折，最终在 {{ totalReleases }} 个真实版本的打磨里成型。它凝聚着我对网络授权过去与未来的理解——我认为它本该如此，未来也一定是这样。
          </p>
          <p>
            如今决定以 Apache License 2.0 完全开源：一是系统已经足够硬核，也用在了我自己的生产里，拿出来不丢人；二是个人在 SDK、在线商城与更多生态细节上精力有限，希望与社区一起继续打磨。欢迎借鉴其中的设计——网络授权在今天，应该留给开发者和开源社区。
          </p>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.story-sec {
  padding: 4.25rem 0;
  border-top: 1px solid var(--hx-border);
  background: var(--hx-bg);
}

.story-wrap {
  max-width: 1120px;
  margin: 0 auto;
  padding: 0 1.5rem;
}

.story-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 1.5rem;
}

.story-kicker {
  display: block;
  font-size: 0.78rem;
  font-weight: 500;
  color: var(--hx-ink-3);
  margin-bottom: 0.35rem;
}

.story-head h2 {
  margin: 0;
  font-size: clamp(1.35rem, 2.4vw, 1.75rem);
  font-weight: 650;
  letter-spacing: -0.02em;
  color: var(--hx-ink);
}

.story-actions {
  display: inline-flex;
  gap: 0.45rem;
}

.story-ctrl {
  padding: 0.34rem 0.72rem;
  border-radius: var(--hx-radius-sm);
  font-size: 0.78rem;
  font-weight: 500;
  color: var(--hx-ink-2);
  background: var(--hx-surface);
  border: 1px solid var(--hx-border);
  cursor: pointer;
  transition: color 140ms ease, border-color 140ms ease;
}

.story-ctrl:hover {
  color: var(--hx-ink);
  border-color: var(--hx-border-hover);
}

/* Frame */
.story-frame {
  border-radius: var(--hx-radius-lg);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
  overflow: hidden;
}

.story-tabs {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  border-bottom: 1px solid var(--hx-border);
  background: var(--hx-card);
}

.story-tab {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  padding: 0.85rem 1rem 0.9rem;
  border: none;
  border-right: 1px solid var(--hx-border);
  background: transparent;
  text-align: left;
  cursor: pointer;
  transition: background 150ms ease;
}

.story-tab:last-child {
  border-right: none;
}

.story-tab:hover {
  background: var(--hx-surface);
}

.story-tab.active {
  background: var(--hx-surface);
}

.story-tab-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-family: var(--vp-font-family-mono);
  font-size: 0.72rem;
  color: var(--hx-ink-3);
}

.story-tab-num {
  color: var(--hx-primary);
  font-weight: 600;
}

.story-tab-name {
  font-size: 0.88rem;
  font-weight: 600;
  color: var(--hx-ink-2);
}

.story-tab.active .story-tab-name {
  color: var(--hx-ink);
}

.story-tab-bar {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: 2px;
  background: transparent;
}

.story-tab-fill {
  display: block;
  height: 100%;
  width: 0;
  background: var(--hx-primary);
  animation-name: barFill;
  animation-timing-function: linear;
  animation-fill-mode: forwards;
}

.story-tab-fill.paused {
  animation-play-state: paused;
}

.story-tab-fill.done {
  width: 100%;
  opacity: 0.35;
  animation: none;
}

/* Stage */
.story-stage {
  min-height: 296px;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 1.75rem 2rem;
}

.scene {
  width: 100%;
}

.scene-fade {
  animation: sceneIn 320ms var(--hx-ease) both;
}

/* Act 1: Ledger */
.ledger-card {
  max-width: 760px;
  margin: 0 auto;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
  overflow: hidden;
}

.ledger-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.7rem 1rem;
  border-bottom: 1px solid var(--hx-border);
  font-size: 0.8rem;
}

.ledger-title {
  font-weight: 600;
  color: var(--hx-ink);
}

.ledger-tag {
  font-size: 0.74rem;
  color: var(--hx-ink-3);
}

.ledger-rows {
  display: flex;
  flex-direction: column;
}

.ledger-row {
  display: grid;
  grid-template-columns: 56px minmax(0, 1fr) 92px 116px;
  align-items: center;
  gap: 0.75rem;
  padding: 0.72rem 1rem;
  border-bottom: 1px solid var(--hx-border);
  font-size: 0.84rem;
  opacity: 0;
  transform: translateY(6px);
  animation: rowUp 380ms var(--hx-ease) forwards;
}

.ledger-row:last-child {
  border-bottom: none;
}

.ledger-year {
  font-family: var(--vp-font-family-mono);
  font-weight: 600;
  color: var(--hx-ink-3);
}

.ledger-item {
  color: var(--hx-ink);
}

.ledger-note {
  font-size: 0.75rem;
  color: var(--hx-ink-3);
  text-align: right;
}

.ledger-price {
  font-family: var(--vp-font-family-mono);
  font-weight: 650;
  color: var(--hx-ink);
  text-align: right;
}

.ledger-row.high .ledger-price {
  color: #c2410c;
}

:global(.dark) .ledger-row.high .ledger-price {
  color: #fb923c;
}

/* Act 2: Terminal + Notes */
.spark-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 1.5rem;
  align-items: center;
  max-width: 920px;
  margin: 0 auto;
}

.spark-term {
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-code-bg);
  overflow: hidden;
}

.spark-term-bar {
  display: flex;
  justify-content: space-between;
  padding: 0.52rem 0.9rem;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  font-family: var(--vp-font-family-mono);
  font-size: 0.73rem;
  color: #8a8a8a;
}

.spark-term-code {
  margin: 0;
  padding: 1rem 1.1rem;
  font-family: var(--vp-font-family-mono);
  font-size: 0.82rem;
  line-height: 1.65;
  color: #e5e5e5;
}

.c-muted { color: #7a7a7a; }
.c-accent { color: #34d399; }
.c-str { color: #a7f3d0; }
.c-cursor {
  display: inline-block;
  width: 7px;
  height: 14px;
  margin-left: 4px;
  vertical-align: middle;
  background: #10b981;
  animation: blink 1s steps(1) infinite;
}

.spark-notes {
  display: flex;
  flex-direction: column;
  gap: 0.85rem;
}

.spark-note {
  display: flex;
  gap: 0.75rem;
  padding: 0.75rem 0.9rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
  opacity: 0;
  transform: translateY(6px);
  animation: rowUp 380ms var(--hx-ease) forwards;
}

.spark-note span {
  font-family: var(--vp-font-family-mono);
  font-size: 0.76rem;
  font-weight: 700;
  color: var(--hx-primary);
  margin-top: 2px;
}

.spark-note strong {
  display: block;
  font-size: 0.88rem;
  color: var(--hx-ink);
}

.spark-note p {
  margin: 0.2rem 0 0;
  font-size: 0.8rem;
  line-height: 1.55;
  color: var(--hx-ink-2);
}

/* Act 3: Chronological Ruler */
.forge-box {
  max-width: 940px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 1.75rem;
}

.forge-metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 0.75rem;
}

.forge-metrics > div {
  padding: 0.8rem 0.95rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
}

.forge-metrics strong {
  display: block;
  font-size: 1.15rem;
  font-weight: 700;
  color: var(--hx-ink);
}

.forge-metrics span {
  font-size: 0.76rem;
  color: var(--hx-ink-3);
}

.forge-ruler {
  position: relative;
  padding: 0.5rem 0;
}

.forge-line {
  position: absolute;
  left: 5%;
  right: 5%;
  top: 36px;
  height: 2px;
  background: var(--hx-border);
  overflow: hidden;
}

.forge-sweep {
  height: 100%;
  width: 0;
  background: var(--hx-primary);
  animation: sweep 1.1s var(--hx-ease) forwards;
}

.forge-nodes {
  position: relative;
  z-index: 1;
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 0.4rem;
}

.forge-node {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  opacity: 0;
  transform: translateY(6px);
  animation: rowUp 360ms var(--hx-ease) forwards;
}

.forge-date {
  font-family: var(--vp-font-family-mono);
  font-size: 0.72rem;
  color: var(--hx-ink-3);
  margin-bottom: 0.45rem;
}

.forge-dot {
  width: 10px;
  height: 10px;
  border-radius: 999px;
  background: var(--hx-primary);
  border: 2px solid var(--hx-surface);
  margin-bottom: 0.45rem;
}

.forge-node strong {
  font-size: 0.86rem;
  font-weight: 650;
  color: var(--hx-ink);
}

.forge-label {
  font-size: 0.74rem;
  color: var(--hx-ink-3);
  margin-top: 0.1rem;
}

/* Act 4: Minimalist Line-Art Presentation */
.gift-grid {
  display: grid;
  grid-template-columns: 360px minmax(0, 1fr);
  gap: 2rem;
  align-items: center;
  max-width: 920px;
  margin: 0 auto;
}

.gift-svg {
  display: block;
  width: 100%;
  height: auto;
  color: var(--hx-ink);
}

.gift-plaque-bg {
  fill: var(--hx-card);
}

.gift-plaque-title {
  fill: var(--hx-ink);
}

.gift-hands {
  transform-box: fill-box;
  transform-origin: center bottom;
  animation: handsLift 750ms var(--hx-ease) both;
}

.gift-plaque {
  transform-box: fill-box;
  transform-origin: center;
  animation:
    plaquePresent 850ms var(--hx-ease) both,
    plaqueFloat 3.6s ease-in-out 900ms infinite;
}

.gift-copy blockquote {
  margin: 0 0 0.75rem;
  padding: 0;
  border: none;
  font-size: clamp(1.15rem, 2vw, 1.42rem);
  font-weight: 650;
  line-height: 1.45;
  letter-spacing: -0.015em;
  color: var(--hx-ink);
}

.gift-copy p {
  margin: 0 0 1.25rem;
  font-size: 0.88rem;
  line-height: 1.7;
  color: var(--hx-ink-2);
}

.gift-links {
  display: flex;
  flex-wrap: wrap;
  gap: 0.65rem;
}

.gift-btn-primary {
  padding: 0.56rem 1.05rem;
  border-radius: var(--hx-radius);
  font-size: 0.86rem;
  font-weight: 600;
  text-decoration: none;
  color: #ffffff;
  background: var(--hx-primary);
  transition: background 150ms ease;
}

.gift-btn-primary:hover {
  background: var(--hx-primary-hover);
}

.gift-btn-muted {
  padding: 0.56rem 1.05rem;
  border-radius: var(--hx-radius);
  font-size: 0.86rem;
  font-weight: 500;
  text-decoration: none;
  color: var(--hx-ink);
  background: var(--hx-card);
  border: 1px solid var(--hx-border);
}

.gift-btn-muted:hover {
  border-color: var(--hx-border-hover);
}

/* Bottom Narrative Strip */
.story-caption {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0.35rem 0.9rem;
  padding: 0.95rem 1.35rem;
  border-top: 1px solid var(--hx-border);
  background: var(--hx-card);
  font-size: 0.86rem;
}

.story-caption strong {
  color: var(--hx-ink);
  font-weight: 650;
}

.story-caption span {
  color: var(--hx-ink-2);
}

/* Author Letter */
.letter-box {
  margin-top: 0.9rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
}

.letter-trigger {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.82rem 1.15rem;
  border: none;
  background: transparent;
  font-size: 0.86rem;
  font-weight: 600;
  color: var(--hx-ink);
  cursor: pointer;
}

.letter-icon {
  font-size: 0.78rem;
  font-weight: 500;
  color: var(--hx-primary);
}

.letter-body {
  padding: 0 1.15rem 1.15rem;
  border-top: 1px solid var(--hx-border);
}

.letter-body p {
  margin: 0.85rem 0 0;
  font-size: 0.88rem;
  line-height: 1.78;
  color: var(--hx-ink-2);
}

.letter-body code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.85em;
  padding: 0.08rem 0.32rem;
  border-radius: 4px;
  background: var(--hx-surface);
  color: var(--hx-ink);
}

@keyframes barFill {
  from { width: 0%; }
  to { width: 100%; }
}

@keyframes sceneIn {
  from { opacity: 0; }
  to { opacity: 1; }
}

@keyframes rowUp {
  to { opacity: 1; transform: translateY(0); }
}

@keyframes blink {
  0%, 49% { opacity: 1; }
  50%, 100% { opacity: 0; }
}

@keyframes sweep {
  from { width: 0%; }
  to { width: 100%; }
}

@keyframes handsLift {
  from { opacity: 0; transform: translateY(18px); }
  to { opacity: 1; transform: translateY(0); }
}

@keyframes plaquePresent {
  from { opacity: 0; transform: translateY(14px) scale(0.92); }
  to { opacity: 1; transform: translateY(0) scale(1); }
}

@keyframes plaqueFloat {
  0%, 100% { transform: translateY(0); }
  50% { transform: translateY(-4px); }
}

@media (max-width: 860px) {
  .story-tabs,
  .forge-metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .spark-grid,
  .gift-grid {
    grid-template-columns: 1fr;
  }

  .forge-nodes {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 1rem 0.5rem;
  }

  .forge-line {
    display: none;
  }
}

@media (max-width: 600px) {
  .story-stage {
    padding: 1.2rem;
  }

  .ledger-row {
    grid-template-columns: 48px minmax(0, 1fr);
  }

  .ledger-note,
  .ledger-price {
    text-align: left;
  }
}
</style>
