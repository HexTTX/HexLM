<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import changelogData from '../data/changelogs.generated.json'

interface StoryAct {
  id: string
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
    tab: '涨价与隐忍',
    title: '授权商连年涨价，开发者却别无选择',
    caption: '商业授权按年暴涨、按流水抽成、协议黑盒闭源……用过市面上许多方案，总觉得哪里都差点意思，却只能一忍再忍。',
    durationMs: 4600,
  },
  {
    id: 'spark',
    num: '02',
    period: '2025 年 12 月',
    tab: 'AI 破局 · Hello World',
    title: 'AI 时代推开了门，从一份 Hello World 起步',
    caption: '不甘心受制于人。一位桌面开发兼产品经理借助 AI 编程浪潮，在 2025 年底敲下第一行代码——既然要做，就做到心目中理想的样子。',
    durationMs: 4600,
  },
  {
    id: 'forge',
    num: '03',
    period: '2026.01 – 2026.12',
    tab: '一年 45 版淬炼',
    title: `历经两度重建与 ${totalReleases} 个版本，365 天日夜打磨`,
    caption: `从 2026 年 1 月 v1.0.0 重制、历经流产风险与全栈重构，到 10 月 v3.8.0 四端原生 SDK 落地，再到 12 月 v${currentVer} 扛住 20,000+ 并发压测。`,
    durationMs: 5200,
  },
  {
    id: 'gift',
    num: '04',
    period: '2026 年 12 月 · 开源',
    tab: '双手奉上开源',
    title: '把它捧到你面前——网络授权，理应属于开源社区',
    caption: '如今它已足够硬核并稳跑于真实生产。我决定以 Apache 2.0 完全开源，欢迎借鉴、欢迎共建，把这个基础设施留给所有开发者。',
    durationMs: 6500,
  },
]

const milestones = [
  { date: '2025.12', ver: 'Init', label: 'Hello World' },
  { date: '2026.01', ver: 'v1.0.0', label: '前后端重制' },
  { date: '2026.03', ver: 'v2.0.0', label: '架构跃迁' },
  { date: '2026.08', ver: 'v3.7.5', label: '全链路加固' },
  { date: '2026.10', ver: 'v3.8.0', label: '/term + 四端 SDK' },
  { date: '2026.12', ver: `v${currentVer}`, label: '生产压测开源' },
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
  if (isPlaying.value) {
    scheduleNext()
  }
}

function togglePlay() {
  isPlaying.value = !isPlaying.value
  if (isPlaying.value) {
    scheduleNext()
  } else {
    clearTimer()
  }
}

function replayStory() {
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
  <section class="os-section" aria-label="HexLM 诞生故事">
    <div class="os-container">
      <div class="os-head">
        <span class="os-eyebrow">Origin Story · 2025.12 → 2026.12</span>
        <h2>为什么我们要亲手写一套开源授权系统？</h2>
        <p>一个关于隐忍、AI 破局、365 天反复推倒重来，最终双手交还给开源社区的真实故事。</p>
      </div>

      <!-- Cinema Stage -->
      <div class="os-cinema">
        <!-- Top Status Bar -->
        <div class="os-cinema-bar">
          <div class="os-act-indicator">
            <span class="os-act-num">ACT {{ currentAct.num }} / 04</span>
            <span class="os-act-period">{{ currentAct.period }}</span>
          </div>
          <div class="os-cinema-controls">
            <button type="button" class="os-ctrl-btn" @click="togglePlay">
              {{ isPlaying ? '暂停播放' : '继续播放' }}
            </button>
            <button type="button" class="os-ctrl-btn" @click="replayStory">
              重播 ↻
            </button>
          </div>
        </div>

        <!-- Animated Visual Stage -->
        <div class="os-stage" :class="`scene-${currentAct.id}`">
          <!-- ACT 1: Vendor Price Hikes vs Indie Developer -->
          <div v-if="currentAct.id === 'pain'" :key="`pain-${stageKey}`" class="os-scene os-scene-pain">
            <div class="os-scene-visual">
              <svg class="os-svg" viewBox="0 0 760 300" fill="none" role="img" aria-label="授权商连年涨价与开发者隐忍的动画场景">
                <defs>
                  <linearGradient id="painBar" x1="0" y1="1" x2="0" y2="0">
                    <stop offset="0%" stop-color="#f97316" stop-opacity="0.35" />
                    <stop offset="100%" stop-color="#ef4444" stop-opacity="0.95" />
                  </linearGradient>
                  <linearGradient id="painGlow" x1="0" y1="0" x2="1" y2="1">
                    <stop offset="0%" stop-color="#ef4444" stop-opacity="0.22" />
                    <stop offset="100%" stop-color="#ef4444" stop-opacity="0" />
                  </linearGradient>
                </defs>

                <!-- Subtle dark red warning aura behind vendor chart -->
                <circle cx="520" cy="140" r="145" fill="url(#painGlow)" />

                <!-- Left: Lone Developer at Desk -->
                <g class="anim-dev-sigh">
                  <!-- Desk -->
                  <rect x="68" y="232" width="210" height="10" rx="5" class="svg-surface-strong" />
                  <!-- Monitor -->
                  <rect x="122" y="154" width="116" height="72" rx="10" class="svg-card" stroke="#ef4444" stroke-opacity="0.45" stroke-width="1.8" />
                  <rect x="172" y="226" width="16" height="8" rx="2" class="svg-surface-strong" />
                  <!-- Invoice alert on monitor -->
                  <rect x="136" y="168" width="54" height="8" rx="4" fill="#ef4444" fill-opacity="0.7" />
                  <rect x="136" y="184" width="88" height="6" rx="3" class="svg-muted-bar" />
                  <rect x="136" y="196" width="70" height="6" rx="3" class="svg-muted-bar" />
                  <text x="136" y="216" fill="#ef4444" font-size="10" font-weight="700" font-family="monospace">RENEW +40% !</text>
                  <!-- Developer silhouette -->
                  <circle cx="96" cy="170" r="17" class="svg-figure" />
                  <path d="M68 232 C68 202, 82 192, 98 192 C114 192, 126 204, 130 232 Z" class="svg-figure" />
                  <!-- Sweat / sigh drop -->
                  <circle cx="118" cy="154" r="3" fill="#f97316" class="anim-pulse" />
                  <text x="86" y="264" class="svg-caption" font-size="12" font-weight="600">独立开发者 · 只能隐忍续费</text>
                </g>

                <!-- Right: Towering Vendor Price Hike Chart -->
                <g>
                  <line x1="350" y1="238" x2="700" y2="238" class="svg-axis" stroke-width="1.5" />
                  <!-- Bar 1 -->
                  <rect x="378" y="188" width="54" height="50" rx="8" fill="url(#painBar)" class="anim-bar-1" />
                  <text x="405" y="178" text-anchor="middle" class="svg-label-warn" font-size="12" font-weight="700">¥999</text>
                  <text x="405" y="256" text-anchor="middle" class="svg-caption" font-size="11">2022</text>

                  <!-- Bar 2 -->
                  <rect x="462" y="148" width="54" height="90" rx="8" fill="url(#painBar)" class="anim-bar-2" />
                  <text x="489" y="138" text-anchor="middle" class="svg-label-warn" font-size="12" font-weight="700">¥2,999</text>
                  <text x="489" y="256" text-anchor="middle" class="svg-caption" font-size="11">2023</text>

                  <!-- Bar 3 -->
                  <rect x="546" y="96" width="54" height="142" rx="8" fill="url(#painBar)" class="anim-bar-3" />
                  <text x="573" y="86" text-anchor="middle" class="svg-label-danger" font-size="13" font-weight="800">¥6,800</text>
                  <text x="573" y="256" text-anchor="middle" class="svg-caption" font-size="11">2024</text>

                  <!-- Bar 4 -->
                  <rect x="630" y="42" width="54" height="196" rx="8" fill="url(#painBar)" class="anim-bar-4" />
                  <text x="657" y="30" text-anchor="middle" class="svg-label-danger" font-size="13" font-weight="900">¥9,999+抽成</text>
                  <text x="657" y="256" text-anchor="middle" class="svg-caption" font-size="11">2025</text>

                  <!-- Floating vendor lock-in pill -->
                  <g class="anim-float-slow">
                    <rect x="364" y="44" width="164" height="32" rx="16" class="svg-danger-pill" />
                    <text x="446" y="64" text-anchor="middle" fill="#ef4444" font-size="11.5" font-weight="700">🔒 闭源黑盒 · 涨价通知</text>
                  </g>
                </g>
              </svg>
            </div>
          </div>

          <!-- ACT 2: AI Arrives + Hello World (2025.12) -->
          <div v-else-if="currentAct.id === 'spark'" :key="`spark-${stageKey}`" class="os-scene os-scene-spark">
            <div class="os-scene-visual">
              <svg class="os-svg" viewBox="0 0 760 300" fill="none" role="img" aria-label="AI 时代到来，2025年12月从 Hello World 启动 HexLM">
                <defs>
                  <radialGradient id="sparkHalo" cx="50%" cy="50%" r="50%">
                    <stop offset="0%" stop-color="#10b981" stop-opacity="0.38" />
                    <stop offset="65%" stop-color="#10b981" stop-opacity="0.08" />
                    <stop offset="100%" stop-color="#10b981" stop-opacity="0" />
                  </radialGradient>
                </defs>

                <!-- Orbiting AI rings -->
                <circle cx="535" cy="150" r="120" fill="url(#sparkHalo)" />
                <circle cx="535" cy="150" r="88" stroke="#10b981" stroke-opacity="0.35" stroke-width="1.5" stroke-dasharray="6 6" class="anim-spin-slow" />
                <circle cx="535" cy="150" r="56" stroke="#34d399" stroke-opacity="0.5" stroke-width="1.5" stroke-dasharray="3 5" class="anim-spin-rev" />

                <!-- Glowing HexLM Seed Node -->
                <g class="anim-pop-in">
                  <rect x="497" y="112" width="76" height="76" rx="22" fill="#059669" fill-opacity="0.18" stroke="#10b981" stroke-width="2" />
                  <path d="M535 127 C546 138, 553 148, 553 158 C553 168, 545 175, 535 175 C525 175, 517 168, 517 158 C517 148, 526 140, 535 127 Z" fill="#10b981" />
                  <path d="M535 144 C541 150, 544 155, 544 160 C544 165, 540 169, 535 169 C530 169, 526 165, 526 160 C526 155, 530 150, 535 144 Z" fill="#ecfdf5" />
                </g>

                <!-- AI Sparkle Stars -->
                <g fill="#34d399" class="anim-pulse">
                  <circle cx="448" cy="96" r="4" />
                  <circle cx="622" cy="108" r="5" />
                  <circle cx="604" cy="218" r="3.5" />
                  <circle cx="468" cy="212" r="4" />
                </g>
                <text x="535" y="264" text-anchor="middle" fill="#10b981" font-size="12" font-weight="700">AI 协作赋能 · 重新定义网络授权</text>

                <!-- Left: Terminal Window Typing Hello World -->
                <g class="anim-slide-up">
                  <rect x="56" y="48" width="356" height="202" rx="16" fill="#09110d" stroke="#10b981" stroke-opacity="0.45" stroke-width="1.6" />
                  <circle cx="80" cy="70" r="5" fill="#ff5f56" />
                  <circle cx="96" cy="70" r="5" fill="#ffbd2e" />
                  <circle cx="112" cy="70" r="5" fill="#27c93f" />
                  <text x="136" y="74" fill="#6ee7b7" font-size="11" font-family="monospace">2025-12 · hexlm/main.go</text>
                  <line x1="56" y1="88" x2="412" y2="88" stroke="#10b981" stroke-opacity="0.2" />

                  <text x="78" y="120" fill="#6ee7b7" font-size="13" font-family="monospace">$ git init hexlm</text>
                  <text x="78" y="148" fill="#9ca3af" font-size="12.5" font-family="monospace">Initialized empty Git repository</text>
                  <text x="78" y="180" fill="#34d399" font-size="13" font-family="monospace">func main() &#123;</text>
                  <text x="98" y="204" fill="#ecfdf5" font-size="13" font-family="monospace">fmt.Println("Hello, World!")</text>
                  <text x="78" y="228" fill="#34d399" font-size="13" font-family="monospace">&#125;</text>
                  <rect x="326" y="191" width="8" height="16" fill="#10b981" class="anim-blink" />
                </g>

                <!-- Energy connector beam -->
                <path d="M412 150 L495 150" stroke="#10b981" stroke-width="2.2" stroke-dasharray="6 6" class="anim-dash-flow" />
              </svg>
            </div>
          </div>

          <!-- ACT 3: One Year, 45 Real Versions Forged -->
          <div v-else-if="currentAct.id === 'forge'" :key="`forge-${stageKey}`" class="os-scene os-scene-forge">
            <div class="os-forge-wrap">
              <div class="os-forge-stats">
                <div class="os-forge-pill">
                  <strong>365 天</strong>
                  <span>2025.12 → 2026.12</span>
                </div>
                <div class="os-forge-pill">
                  <strong>{{ totalReleases }} 个正式版</strong>
                  <span>真实可查的演进记录</span>
                </div>
                <div class="os-forge-pill">
                  <strong>{{ totalChanges }} 项打磨</strong>
                  <span>架构 · 安全 · 压测</span>
                </div>
              </div>

              <!-- Real Chronological Milestone Track -->
              <div class="os-track">
                <div class="os-track-line" aria-hidden="true">
                  <div class="os-track-beam" />
                </div>
                <div class="os-track-nodes">
                  <div
                    v-for="(m, idx) in milestones"
                    :key="m.ver"
                    class="os-node"
                    :style="{ animationDelay: `${idx * 85}ms` }"
                  >
                    <span class="os-node-date">{{ m.date }}</span>
                    <span class="os-node-dot" />
                    <strong class="os-node-ver">{{ m.ver }}</strong>
                    <span class="os-node-label">{{ m.label }}</span>
                  </div>
                </div>
              </div>

              <div class="os-forge-tags">
                <span>✓ 两度推倒重建仓库</span>
                <span>✓ HPKE 二进制终端协议</span>
                <span>✓ 四端原生 SDK 同源测试</span>
                <span>✓ 20,000+ 并发压测标定</span>
              </div>
            </div>
          </div>

          <!-- ACT 4: Developer Presenting HexLM Forward With Both Hands -->
          <div v-else :key="`gift-${stageKey}`" class="os-scene os-scene-gift">
            <div class="os-gift-layout">
              <div class="os-gift-visual">
                <svg class="os-svg os-svg-gift" viewBox="0 0 540 310" fill="none" role="img" aria-label="开发者历经一年打磨，双手将 HexLM 捧到镜头前献给开源社区">
                  <defs>
                    <radialGradient id="giftAura" cx="50%" cy="46%" r="50%">
                      <stop offset="0%" stop-color="#10b981" stop-opacity="0.48" />
                      <stop offset="55%" stop-color="#34d399" stop-opacity="0.14" />
                      <stop offset="100%" stop-color="#10b981" stop-opacity="0" />
                    </radialGradient>
                    <linearGradient id="shieldGrad" x1="0" y1="0" x2="1" y2="1">
                      <stop offset="0%" stop-color="#34d399" />
                      <stop offset="55%" stop-color="#10b981" />
                      <stop offset="100%" stop-color="#059669" />
                    </linearGradient>
                  </defs>

                  <!-- Radiant light halo -->
                  <circle cx="270" cy="144" r="142" fill="url(#giftAura)" class="anim-aura-breathe" />

                  <!-- Subtle light rays -->
                  <g stroke="#10b981" stroke-opacity="0.24" stroke-width="1.5" stroke-linecap="round">
                    <line x1="270" y1="14" x2="270" y2="38" />
                    <line x1="172" y1="42" x2="190" y2="62" />
                    <line x1="368" y1="42" x2="350" y2="62" />
                    <line x1="128" y1="118" x2="152" y2="124" />
                    <line x1="412" y1="118" x2="388" y2="124" />
                  </g>

                  <!-- Developer Silhouette Behind (Warm & Proud) -->
                  <g opacity="0.42">
                    <circle cx="270" cy="108" r="24" class="svg-figure" />
                    <path d="M188 262 C194 188, 224 156, 270 156 C316 156, 346 188, 352 262 Z" class="svg-figure" />
                  </g>

                  <!-- Both Hands Reaching Forward Toward Viewer Perspective -->
                  <g class="anim-hands-present">
                    <!-- Left cupped hand reaching forward -->
                    <path
                      d="M112 268 C134 222, 166 196, 198 192 C214 190, 232 198, 246 212 L238 232 C218 228, 198 232, 174 268 Z"
                      class="svg-hand"
                      stroke="#10b981"
                      stroke-opacity="0.55"
                      stroke-width="2"
                    />
                    <path
                      d="M178 202 C194 184, 212 182, 226 194"
                      stroke="#10b981"
                      stroke-opacity="0.6"
                      stroke-width="2.2"
                      stroke-linecap="round"
                    />

                    <!-- Right cupped hand reaching forward -->
                    <path
                      d="M428 268 C406 222, 374 196, 342 192 C326 190, 308 198, 294 212 L302 232 C322 228, 342 232, 366 268 Z"
                      class="svg-hand"
                      stroke="#10b981"
                      stroke-opacity="0.55"
                      stroke-width="2"
                    />
                    <path
                      d="M362 202 C346 184, 328 182, 314 194"
                      stroke="#10b981"
                      stroke-opacity="0.6"
                      stroke-width="2.2"
                      stroke-linecap="round"
                    />

                    <!-- Luminous HexLM Product Emblem Floating Forward Toward Camera -->
                    <g class="anim-emblem-present">
                      <!-- Outer crystal card -->
                      <rect x="200" y="62" width="140" height="146" rx="30" fill="#07150f" stroke="url(#shieldGrad)" stroke-width="2.5" />
                      <!-- Inner shield glow -->
                      <path
                        d="M270 84 L312 102 V134 C312 162, 294 181, 270 190 C246 181, 228 162, 228 134 V102 L270 84 Z"
                        fill="url(#shieldGrad)"
                        fill-opacity="0.22"
                        stroke="#34d399"
                        stroke-width="2"
                      />
                      <!-- Flame core -->
                      <path
                        d="M270 104 C283 117, 290 128, 290 139 C290 151, 281 160, 270 160 C259 160, 250 151, 250 139 C250 128, 259 118, 270 104 Z"
                        fill="url(#shieldGrad)"
                      />
                      <path
                        d="M270 124 C276 130, 280 136, 280 142 C280 148, 275 152, 270 152 C265 152, 260 148, 260 142 C260 136, 265 130, 270 124 Z"
                        fill="#ecfdf5"
                      />
                      <text x="270" y="180" text-anchor="middle" fill="#ecfdf5" font-size="13" font-weight="800" letter-spacing="0.06em">HexLM</text>
                    </g>

                    <!-- Floating sparkles -->
                    <circle cx="176" cy="116" r="3.5" fill="#34d399" class="anim-pulse" />
                    <circle cx="364" cy="108" r="4" fill="#34d399" class="anim-pulse" />
                    <circle cx="356" cy="176" r="3" fill="#2dd4bf" class="anim-pulse" />
                    <circle cx="186" cy="172" r="3" fill="#2dd4bf" class="anim-pulse" />
                  </g>

                  <!-- Open Source Pill -->
                  <rect x="174" y="274" width="192" height="26" rx="13" fill="#10b981" fill-opacity="0.16" stroke="#10b981" stroke-opacity="0.45" />
                  <text x="270" y="291" text-anchor="middle" fill="#10b981" font-size="11.5" font-weight="700">Apache 2.0 · 属于每一位开发者</text>
                </svg>
              </div>

              <div class="os-gift-quote">
                <blockquote>
                  「网络授权在如今这个时代，应该属于每一位开发者，应该留给开源社区。」
                </blockquote>
                <p>
                  从 2025 年 12 月的 Hello World 到今天稳跑于真实生产的 v{{ currentVer }}，
                  欢迎借鉴设计，更期待与你一起完善四端 SDK、商城与生态。
                </p>
                <div class="os-gift-actions">
                  <a class="os-gift-btn-primary" href="/changelog/">
                    浏览完整 {{ totalReleases }} 版历程 →
                  </a>
                  <a
                    class="os-gift-btn-ghost"
                    href="https://github.com/HexTTX/HexLM"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    ★ GitHub 一起共建
                  </a>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Caption & 4-Act Interactive Scrub Timeline -->
        <div class="os-cinema-foot">
          <div class="os-caption-block">
            <h3>{{ currentAct.title }}</h3>
            <p>{{ currentAct.caption }}</p>
          </div>

          <div class="os-acts-nav" role="tablist" aria-label="故事章节切换">
            <button
              v-for="(act, idx) in acts"
              :key="act.id"
              type="button"
              role="tab"
              :aria-selected="activeIndex === idx"
              class="os-act-tab"
              :class="{ active: activeIndex === idx, passed: idx < activeIndex }"
              @click="selectAct(idx)"
            >
              <div class="os-act-tab-top">
                <span class="os-tab-num">{{ act.num }}</span>
                <span class="os-tab-period">{{ act.period }}</span>
              </div>
              <div class="os-tab-label">{{ act.tab }}</div>
              <div class="os-tab-progress">
                <span
                  v-if="activeIndex === idx"
                  :key="`prog-${stageKey}`"
                  class="os-tab-fill"
                  :class="{ paused: !isPlaying }"
                  :style="{ animationDuration: `${act.durationMs}ms` }"
                />
                <span v-else-if="idx < activeIndex" class="os-tab-fill done" />
              </div>
            </button>
          </div>
        </div>
      </div>

      <!-- Expandable Author's Open-Source Letter -->
      <div class="os-letter-wrap">
        <button
          type="button"
          class="os-letter-toggle"
          :aria-expanded="letterOpen"
          @click="letterOpen = !letterOpen"
        >
          <span>读一读作者的开源手记（2025.12 – 2026.12）</span>
          <span class="os-letter-arrow" :class="{ open: letterOpen }">↓</span>
        </button>

        <article v-if="letterOpen" class="os-letter-body">
          <p>
            我是一名桌面开发兼产品经理。过去用过很多网络授权方案，总是觉得哪里都差点意思，于是有了 HexLM。
            项目曾数次面临流产的风险，起于 <strong>2025 年 12 月</strong>的一份 <code>Hello World</code>，路线历经几轮推演，仓库也推倒重建过两次。
            我不甘心半途而废——要做，就做到心目中最好、最硬核的样子。
          </p>
          <p>
            这一年里，我借助不同的 AI 编程工具不断探索：花半个月打磨架构计划，又花半个月做单机与多实例性能压测，
            中途也经历过停摆与波折，最终在 <strong>{{ totalReleases }} 个真实版本</strong>的迭代里把它打磨成形。
            它凝聚着我过去以及未来对商业软件授权系统的理解——我认为它本该如此，未来也一定是这样。
          </p>
          <p>
            如今决定以 <strong>Apache License 2.0</strong> 彻底开源：一是项目状态足够扎实，已经应用在我自己的真实生产里，拿出来不丢人；
            二是个人精力终归有限，在四端 SDK、在线商城和更多生态细节上，期待志同道合的开发者一起参与优化。
            欢迎借鉴其中的任何设计，也欢迎提交 PR 与建议——<strong>网络授权在如今时代，应该属于开发者们，应该留给开源社区。</strong>
          </p>
        </article>
      </div>
    </div>
  </section>
</template>

<style scoped>
.os-section {
  padding: 4.5rem 0;
  background: var(--vp-c-bg);
  border-bottom: 1px solid var(--hexlm-border);
}

.os-container {
  max-width: 1200px;
  margin: 0 auto;
  padding: 0 1.5rem;
}

.os-head {
  text-align: center;
  max-width: 720px;
  margin: 0 auto 2.25rem;
}

.os-eyebrow {
  display: inline-block;
  font-size: 0.76rem;
  font-weight: 700;
  letter-spacing: 0.1em;
  text-transform: uppercase;
  color: var(--vp-c-brand-1);
  margin-bottom: 0.55rem;
}

.os-head h2 {
  margin: 0;
  font-size: clamp(1.65rem, 3.2vw, 2.3rem);
  font-weight: 800;
  letter-spacing: -0.03em;
  line-height: 1.24;
  color: var(--hexlm-ink);
}

.os-head p {
  margin: 0.7rem 0 0;
  font-size: 0.96rem;
  line-height: 1.65;
  color: var(--hexlm-ink-muted);
}

/* Cinema Card */
.os-cinema {
  border-radius: 26px;
  overflow: hidden;
  border: 1px solid var(--hexlm-border-strong);
  background: var(--hexlm-surface-elevated);
  box-shadow: 0 26px 68px -34px rgba(16, 185, 129, 0.25);
}

.os-cinema-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 0.85rem 1.35rem;
  border-bottom: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface);
}

.os-act-indicator {
  display: inline-flex;
  align-items: center;
  gap: 0.65rem;
}

.os-act-num {
  padding: 0.2rem 0.6rem;
  border-radius: 7px;
  font-family: var(--vp-font-family-mono);
  font-size: 0.74rem;
  font-weight: 800;
  color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
}

.os-act-period {
  font-size: 0.84rem;
  font-weight: 700;
  color: var(--hexlm-ink);
}

.os-cinema-controls {
  display: inline-flex;
  gap: 0.45rem;
}

.os-ctrl-btn {
  padding: 0.26rem 0.72rem;
  border-radius: 8px;
  font-size: 0.76rem;
  font-weight: 600;
  color: var(--hexlm-ink-muted);
  background: var(--hexlm-surface-elevated);
  border: 1px solid var(--hexlm-border);
  cursor: pointer;
  transition: color 0.14s ease, border-color 0.14s ease;
}

.os-ctrl-btn:hover {
  color: var(--hexlm-ink);
  border-color: var(--hexlm-border-strong);
}

/* Stage Viewport */
.os-stage {
  min-height: 336px;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 1.5rem 2rem;
  transition: background 0.4s ease;
}

.os-stage.scene-pain {
  background: radial-gradient(620px 280px at 72% 30%, rgba(239, 68, 68, 0.08), transparent 68%), var(--hexlm-surface-elevated);
}
.os-stage.scene-spark {
  background: radial-gradient(620px 280px at 70% 50%, rgba(16, 185, 129, 0.12), transparent 68%), var(--hexlm-surface-elevated);
}
.os-stage.scene-forge {
  background: radial-gradient(680px 260px at 50% 45%, rgba(16, 185, 129, 0.1), transparent 72%), var(--hexlm-surface-elevated);
}
.os-stage.scene-gift {
  background: radial-gradient(680px 320px at 32% 50%, rgba(16, 185, 129, 0.16), transparent 68%), var(--hexlm-surface-elevated);
}

.os-scene {
  width: 100%;
  animation: fadeScene 0.42s ease both;
}

.os-scene-visual {
  max-width: 780px;
  margin: 0 auto;
}

.os-svg {
  display: block;
  width: 100%;
  height: auto;
}

/* SVG Theme-Aware Fills via global :root / .dark CSS variables */
.svg-surface-strong { fill: var(--os-surface-strong); }
.svg-card { fill: var(--os-card-fill); }
.svg-muted-bar { fill: var(--os-muted-bar); }
.svg-figure { fill: var(--os-figure-fill); }
.svg-hand { fill: var(--os-hand-fill); }
.svg-axis { stroke: var(--os-axis-stroke); }
.svg-caption { fill: var(--os-caption-fill); }
.svg-label-warn { fill: var(--os-label-warn); }
.svg-label-danger { fill: var(--os-label-danger); }
.svg-danger-pill { fill: var(--os-danger-bg); stroke: var(--os-danger-stroke); stroke-width: 1.2; }

/* Act 3 Forge Layout */
.os-forge-wrap {
  max-width: 960px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 1.85rem;
}

.os-forge-stats {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 1rem;
}

.os-forge-pill {
  padding: 0.7rem 1.25rem;
  border-radius: 14px;
  border: 1px solid var(--hexlm-border-strong);
  background: var(--hexlm-surface);
  text-align: center;
  min-width: 175px;
}

.os-forge-pill strong {
  display: block;
  font-size: 1.35rem;
  font-weight: 900;
  color: var(--vp-c-brand-1);
}

.os-forge-pill span {
  font-size: 0.78rem;
  color: var(--hexlm-ink-muted);
}

.os-track {
  position: relative;
  padding: 0.5rem 0;
}

.os-track-line {
  position: absolute;
  left: 6%;
  right: 6%;
  top: 40px;
  height: 3px;
  border-radius: 999px;
  background: var(--hexlm-border);
  overflow: hidden;
}

.os-track-beam {
  height: 100%;
  width: 0;
  background: linear-gradient(90deg, #10b981, #34d399, #2dd4bf);
  animation: trackSweep 1.1s cubic-bezier(0.22, 1, 0.36, 1) forwards;
}

.os-track-nodes {
  position: relative;
  z-index: 1;
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 0.5rem;
}

.os-node {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  opacity: 0;
  transform: translateY(10px);
  animation: nodeAppear 0.45s ease forwards;
}

.os-node-date {
  font-family: var(--vp-font-family-mono);
  font-size: 0.74rem;
  color: var(--hexlm-ink-muted);
  margin-bottom: 0.45rem;
}

.os-node-dot {
  width: 14px;
  height: 14px;
  border-radius: 999px;
  background: #10b981;
  border: 3px solid var(--hexlm-surface);
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.28);
  margin-bottom: 0.55rem;
}

.os-node-ver {
  font-size: 0.92rem;
  font-weight: 800;
  color: var(--hexlm-ink);
}

.os-node-label {
  margin-top: 0.15rem;
  font-size: 0.76rem;
  color: var(--hexlm-ink-muted);
}

.os-forge-tags {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.55rem;
}

.os-forge-tags span {
  padding: 0.28rem 0.72rem;
  border-radius: 999px;
  font-size: 0.78rem;
  font-weight: 600;
  color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
  border: 1px solid var(--hexlm-border);
}

/* Act 4 Finale Layout */
.os-gift-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 1fr);
  gap: 2rem;
  align-items: center;
  max-width: 1020px;
  margin: 0 auto;
}

.os-svg-gift {
  max-width: 480px;
  margin: 0 auto;
}

.os-gift-quote blockquote {
  margin: 0 0 0.85rem;
  padding: 0;
  border: none;
  font-size: clamp(1.25rem, 2.2vw, 1.6rem);
  font-weight: 800;
  line-height: 1.4;
  letter-spacing: -0.02em;
  color: var(--hexlm-ink);
}

.os-gift-quote p {
  margin: 0 0 1.4rem;
  font-size: 0.92rem;
  line-height: 1.72;
  color: var(--hexlm-ink-muted);
}

.os-gift-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.7rem;
}

.os-gift-btn-primary {
  padding: 0.65rem 1.25rem;
  border-radius: 11px;
  font-size: 0.88rem;
  font-weight: 700;
  text-decoration: none;
  color: #ffffff;
  background: linear-gradient(135deg, #10b981 0%, #059669 100%);
  box-shadow: 0 10px 24px -10px rgba(16, 185, 129, 0.75);
}

.os-gift-btn-ghost {
  padding: 0.65rem 1.15rem;
  border-radius: 11px;
  font-size: 0.88rem;
  font-weight: 700;
  text-decoration: none;
  color: var(--hexlm-ink);
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border-strong);
}

/* Footer Caption + 4-Act Scrub Bar */
.os-cinema-foot {
  padding: 1.35rem 1.5rem 1.5rem;
  border-top: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface);
}

.os-caption-block {
  margin-bottom: 1.25rem;
}

.os-caption-block h3 {
  margin: 0 0 0.3rem;
  font-size: 1.12rem;
  font-weight: 800;
  color: var(--hexlm-ink);
}

.os-caption-block p {
  margin: 0;
  font-size: 0.88rem;
  line-height: 1.65;
  color: var(--hexlm-ink-muted);
}

.os-acts-nav {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 0.75rem;
}

.os-act-tab {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  padding: 0.75rem 0.9rem;
  border-radius: 13px;
  border: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface-elevated);
  text-align: left;
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease;
}

.os-act-tab:hover {
  border-color: var(--hexlm-border-strong);
}

.os-act-tab.active {
  border-color: var(--hexlm-emerald);
  background: var(--hexlm-surface);
}

.os-act-tab-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 0.72rem;
  color: var(--hexlm-ink-muted);
  font-family: var(--vp-font-family-mono);
}

.os-tab-num {
  font-weight: 800;
  color: var(--vp-c-brand-1);
}

.os-tab-label {
  font-size: 0.88rem;
  font-weight: 700;
  color: var(--hexlm-ink);
}

.os-tab-progress {
  margin-top: 0.35rem;
  height: 3px;
  border-radius: 999px;
  background: var(--hexlm-border);
  overflow: hidden;
}

.os-tab-fill {
  display: block;
  height: 100%;
  width: 0;
  background: #10b981;
  animation-name: progressFill;
  animation-timing-function: linear;
  animation-fill-mode: forwards;
}

.os-tab-fill.paused {
  animation-play-state: paused;
}

.os-tab-fill.done {
  width: 100%;
  animation: none;
}

/* Author Letter Drawer */
.os-letter-wrap {
  margin-top: 1.25rem;
  border-radius: 18px;
  border: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface-elevated);
  overflow: hidden;
}

.os-letter-toggle {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.95rem 1.35rem;
  border: none;
  background: transparent;
  font-size: 0.9rem;
  font-weight: 700;
  color: var(--hexlm-ink);
  cursor: pointer;
}

.os-letter-arrow {
  color: var(--vp-c-brand-1);
  transition: transform 0.18s ease;
}

.os-letter-arrow.open {
  transform: rotate(180deg);
}

.os-letter-body {
  padding: 0 1.35rem 1.35rem;
  border-top: 1px dashed var(--hexlm-border);
}

.os-letter-body p {
  margin: 0.95rem 0 0;
  font-size: 0.9rem;
  line-height: 1.8;
  color: var(--hexlm-ink-muted);
}

.os-letter-body strong {
  color: var(--hexlm-ink);
}

.os-letter-body code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.85em;
  padding: 0.1rem 0.35rem;
  border-radius: 5px;
  background: var(--hexlm-surface);
  color: var(--vp-c-brand-1);
}

/* Animations */
@keyframes fadeScene {
  from { opacity: 0; transform: translateY(8px); }
  to { opacity: 1; transform: translateY(0); }
}

@keyframes progressFill {
  from { width: 0%; }
  to { width: 100%; }
}

@keyframes barGrow {
  from { transform: scaleY(0); }
  to { transform: scaleY(1); }
}

.anim-bar-1, .anim-bar-2, .anim-bar-3, .anim-bar-4 {
  transform-box: fill-box;
  transform-origin: bottom;
  animation: barGrow 0.65s cubic-bezier(0.22, 1, 0.36, 1) both;
}
.anim-bar-1 { animation-delay: 0.1s; }
.anim-bar-2 { animation-delay: 0.3s; }
.anim-bar-3 { animation-delay: 0.55s; }
.anim-bar-4 { animation-delay: 0.8s; }

@keyframes floatSlow {
  0%, 100% { transform: translateY(0); }
  50% { transform: translateY(-6px); }
}
.anim-float-slow { animation: floatSlow 2.6s ease-in-out infinite; }

@keyframes pulseSoft {
  0%, 100% { opacity: 0.45; }
  50% { opacity: 1; }
}
.anim-pulse { animation: pulseSoft 1.8s ease-in-out infinite; }

@keyframes blinkCursor {
  0%, 49% { opacity: 1; }
  50%, 100% { opacity: 0; }
}
.anim-blink { animation: blinkCursor 1s steps(1) infinite; }

@keyframes spinSlow {
  from { transform: rotate(0deg); }
  to { transform: rotate(360deg); }
}
.anim-spin-slow {
  transform-box: fill-box;
  transform-origin: center;
  animation: spinSlow 24s linear infinite;
}
.anim-spin-rev {
  transform-box: fill-box;
  transform-origin: center;
  animation: spinSlow 18s linear reverse infinite;
}

@keyframes dashFlow {
  from { stroke-dashoffset: 24; }
  to { stroke-dashoffset: 0; }
}
.anim-dash-flow { animation: dashFlow 1s linear infinite; }

@keyframes trackSweep {
  from { width: 0%; }
  to { width: 100%; }
}

@keyframes nodeAppear {
  to { opacity: 1; transform: translateY(0); }
}

/* Signature Act 4 Animation: Hands presenting HexLM emblem smoothly forward toward viewer */
@keyframes handsPresent {
  from { opacity: 0; transform: translateY(26px) scale(0.92); }
  to { opacity: 1; transform: translateY(0) scale(1); }
}
.anim-hands-present {
  transform-box: fill-box;
  transform-origin: center bottom;
  animation: handsPresent 0.85s cubic-bezier(0.22, 1, 0.36, 1) both;
}

@keyframes emblemPresent {
  0% { transform: translateY(20px) scale(0.84); opacity: 0; }
  55% { transform: translateY(-4px) scale(1.04); opacity: 1; }
  100% { transform: translateY(0) scale(1); opacity: 1; }
}
@keyframes emblemFloat {
  0%, 100% { transform: translateY(0) scale(1); }
  50% { transform: translateY(-6px) scale(1.025); }
}
.anim-emblem-present {
  transform-box: fill-box;
  transform-origin: center;
  animation:
    emblemPresent 0.95s cubic-bezier(0.22, 1, 0.36, 1) both,
    emblemFloat 3.2s ease-in-out 1s infinite;
}

@keyframes auraBreathe {
  0%, 100% { opacity: 0.72; transform: scale(0.96); }
  50% { opacity: 1; transform: scale(1.05); }
}
.anim-aura-breathe {
  transform-box: fill-box;
  transform-origin: center;
  animation: auraBreathe 3.4s ease-in-out infinite;
}

/* Responsive */
@media (max-width: 960px) {
  .os-gift-layout {
    grid-template-columns: 1fr;
    text-align: center;
  }

  .os-gift-actions {
    justify-content: center;
  }

  .os-acts-nav {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .os-track-nodes {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 1.25rem 0.5rem;
  }

  .os-track-line {
    display: none;
  }
}

@media (max-width: 640px) {
  .os-stage {
    padding: 1.1rem;
    min-height: 260px;
  }

  .os-acts-nav {
    grid-template-columns: 1fr;
  }
}
</style>
