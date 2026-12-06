<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

interface Shot {
  id: string
  tab: string
  title: string
  caption: string
  src: string
}

const shots: Shot[] = [
  {
    id: 'dark',
    tab: '深色总览',
    title: '管理控制台 · 深色主题总览',
    caption: '内置 Vue 3 控制台嵌入 Go 单服务发布，覆盖仪表盘趋势、地区分布、应用线与实时运行状态。',
    src: '/screenshots/HexLM-Default-Desktop-Row-Dark.png',
  },
  {
    id: 'light',
    tab: '浅色总览',
    title: '管理控制台 · 浅色主题总览',
    caption: '独立浅色/深色主题与多套配色抽屉，管理台、代理门户与公开商城主题互不干扰。',
    src: '/screenshots/HexLM-Default-Desktop-Row-Light.png',
  },
  {
    id: 'layout',
    tab: '多布局视图',
    title: '桌面端横向与竖屏多布局',
    caption: '自适应宽屏、桌面竖屏、平板与移动端断点，兼顾高频运营表格与窄屏巡检体验。',
    src: '/screenshots/HexLM-Desktop-Row.png',
  },
  {
    id: 'theme',
    tab: '主题自定义',
    title: '主题色、字体与外观自定义',
    caption: '支持多套品牌配色方案、自定义字体、模糊与透明度调节，站点图标自动跟随主题色。',
    src: '/screenshots/HexLM-Theme.png',
  },
  {
    id: 'apidocs',
    tab: '内置接口文档',
    title: '后台内置接口契约与 OpenAPI 导出',
    caption: '按权限开放的接口指南、SDK 接入说明与标准 OpenAPI 3.0 YAML 契约导出。',
    src: '/screenshots/HexLM-APiDocs.png',
  },
  {
    id: 'apitools',
    tab: '联调工具',
    title: '内置协议联调与加解密调试工作台',
    caption: '直接在后台构造应用上下文、请求快照与客户端响应解密，缩短接入排错周期。',
    src: '/screenshots/HexLM-APiTools.png',
  },
  {
    id: 'responsive',
    tab: '平板与移动端',
    title: '平板与手机端全功能适配',
    caption: '支持相邻页签滑动导航与紧凑操作栏，随时处理审核、退款、冻结与卡密核查。',
    src: '/screenshots/HexLM-Tablet.png',
  },
]

const activeId = ref<string>('dark')
const lightboxOpen = ref(false)

const current = computed(() => shots.find((s) => s.id === activeId.value) ?? shots[0])

function onKeyDown(e: KeyboardEvent) {
  if (e.key === 'Escape' && lightboxOpen.value) {
    lightboxOpen.value = false
  }
}

onMounted(() => window.addEventListener('keydown', onKeyDown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeyDown))
</script>

<template>
  <div class="hexlm-gallery">
    <div class="hexlm-gallery-tabs" role="tablist" aria-label="HexLM 控制台界面预览">
      <button
        v-for="shot in shots"
        :key="shot.id"
        type="button"
        role="tab"
        :aria-selected="shot.id === activeId"
        :class="['hexlm-gallery-tab', { active: shot.id === activeId }]"
        @click="activeId = shot.id"
      >
        {{ shot.tab }}
      </button>
    </div>

    <figure class="hexlm-gallery-frame">
      <div class="hexlm-gallery-stage" @click="lightboxOpen = true">
        <img
          :src="current.src"
          :alt="current.title"
          loading="lazy"
          decoding="async"
        />
        <span class="hexlm-gallery-zoom-hint">点击查看大图</span>
      </div>
      <figcaption class="hexlm-gallery-caption">
        <strong>{{ current.title }}</strong>
        <span>{{ current.caption }}</span>
      </figcaption>
    </figure>

    <Teleport to="body">
      <div
        v-if="lightboxOpen"
        class="hexlm-lightbox"
        role="dialog"
        aria-modal="true"
        :aria-label="current.title"
        @click.self="lightboxOpen = false"
      >
        <div class="hexlm-lightbox-inner">
          <button
            type="button"
            class="hexlm-lightbox-close"
            aria-label="关闭预览"
            @click="lightboxOpen = false"
          >
            ✕
          </button>
          <img :src="current.src" :alt="current.title" />
          <p class="hexlm-lightbox-title">{{ current.title }} — {{ current.caption }}</p>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.hexlm-gallery {
  margin-top: 1.5rem;
}

.hexlm-gallery-tabs {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.5rem;
  margin-bottom: 1.25rem;
}

.hexlm-gallery-tab {
  padding: 0.42rem 0.9rem;
  border-radius: 999px;
  font-size: 0.86rem;
  font-weight: 500;
  color: var(--vp-c-text-2);
  background: var(--vp-c-bg-soft);
  border: 1px solid var(--hexlm-border);
  cursor: pointer;
  transition: all 0.16s ease;
}

.hexlm-gallery-tab:hover {
  color: var(--vp-c-text-1);
  border-color: var(--vp-c-brand-1);
}

.hexlm-gallery-tab.active {
  color: #ffffff;
  background: var(--vp-c-brand-1);
  border-color: var(--vp-c-brand-1);
}

:global(.dark) .hexlm-gallery-tab.active {
  color: #0b1120;
}

.hexlm-gallery-frame {
  margin: 0;
  border-radius: 16px;
  overflow: hidden;
  border: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface-elevated);
  box-shadow: 0 22px 50px -24px rgba(15, 23, 42, 0.28);
}

:global(.dark) .hexlm-gallery-frame {
  box-shadow: 0 24px 60px -20px rgba(0, 0, 0, 0.65);
}

.hexlm-gallery-stage {
  position: relative;
  background: var(--vp-c-bg-alt);
  cursor: zoom-in;
  overflow: hidden;
}

.hexlm-gallery-stage img {
  display: block;
  width: 100%;
  max-height: 580px;
  object-fit: contain;
  margin: 0 auto;
}

.hexlm-gallery-zoom-hint {
  position: absolute;
  right: 14px;
  bottom: 14px;
  font-size: 0.78rem;
  padding: 0.28rem 0.65rem;
  border-radius: 6px;
  background: rgba(15, 23, 42, 0.72);
  color: #f8fafc;
  backdrop-filter: blur(6px);
  opacity: 0.82;
  transition: opacity 0.16s ease;
}

.hexlm-gallery-stage:hover .hexlm-gallery-zoom-hint {
  opacity: 1;
}

.hexlm-gallery-caption {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  padding: 1rem 1.35rem;
  border-top: 1px solid var(--hexlm-border);
  font-size: 0.9rem;
  color: var(--vp-c-text-2);
}

.hexlm-gallery-caption strong {
  color: var(--vp-c-text-1);
  font-weight: 600;
}

.hexlm-lightbox {
  position: fixed;
  inset: 0;
  z-index: 1000;
  background: rgba(2, 6, 23, 0.86);
  backdrop-filter: blur(8px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 1.5rem;
}

.hexlm-lightbox-inner {
  position: relative;
  max-width: 92vw;
  max-height: 90vh;
  display: flex;
  flex-direction: column;
  align-items: center;
}

.hexlm-lightbox-inner img {
  max-width: 100%;
  max-height: 80vh;
  border-radius: 10px;
  border: 1px solid rgba(148, 163, 184, 0.25);
  background: #0f172a;
}

.hexlm-lightbox-close {
  position: absolute;
  top: -14px;
  right: -14px;
  width: 34px;
  height: 34px;
  border-radius: 999px;
  border: 1px solid rgba(148, 163, 184, 0.35);
  background: #0f172a;
  color: #f8fafc;
  font-size: 0.95rem;
  cursor: pointer;
}

.hexlm-lightbox-title {
  margin-top: 0.85rem;
  color: #e2e8f0;
  font-size: 0.88rem;
  text-align: center;
}
</style>
