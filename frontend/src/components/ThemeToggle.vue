/******************************************************************************
 *  File: frontend/src/components/ThemeToggle.vue
 *  Description: Vue component ThemeToggle for ThemeToggle, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { useColorMode } from '@vueuse/core'
import { Button, TooltipButton } from '@/components/ui/button'
import { Check, Moon, Palette, RotateCcw, Sun, X } from 'lucide-vue-next'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import FilterTabs from '@/components/FilterTabs.vue'
import ThemeAppearanceControls from '@/components/ThemeAppearanceControls.vue'
import { useConfirm } from '@/composables/useConfirm'
import { useScrollbarContentAlignment } from '@/composables/useScrollbarContentAlignment'
import {
  readAppearancePreferences,
  setStoredVisualStyle,
  useAppearancePreferences,
  type AppearanceVisualStyle,
} from '@/composables/useAppearancePreferences'
import { type ThemeSurface, useThemePalette } from '@/composables/useThemePalette'
import { runThemeTransition } from '@/lib/theme-transition'

interface Props {
  surface?: ThemeSurface
}

const props = withDefaults(defineProps<Props>(), {
  surface: 'admin',
})

const mode = useColorMode()
const isOpen = ref(false)
const selectedTargets = ref<ThemeSurface[]>([])
const { activePalette, allowedSyncTargets, palettes, selectPalette } = useThemePalette(props.surface)
const appearance = useAppearancePreferences(props.surface)
const {
  preferences: appearancePreferences,
  backgroundPreviewUrl,
  setFontFamily,
  setBlurIntensity,
  setPanelOpacity,
  setBackgroundUrl,
  setBackgroundFile,
  clearBackground,
} = appearance
const { confirm } = useConfirm()
const themeListScrollbarAlignment = useScrollbarContentAlignment()
const storedVisualStyles = ref<Record<ThemeSurface, AppearanceVisualStyle>>(
  Object.fromEntries(allowedSyncTargets.map(target => [target.id, readAppearancePreferences(target.id).visualStyle])) as Record<ThemeSurface, AppearanceVisualStyle>,
)
const visualStyleOptions = [
  { value: 'simple', label: '轻量' },
  { value: 'dynamic', label: '高级' },
] as const

selectedTargets.value = allowedSyncTargets.filter(t => !t.id.endsWith('-shop')).map(target => target.id)

const setLight = () => {
  runThemeTransition(() => {
    mode.value = 'light'
  })
}

const setDark = () => {
  runThemeTransition(() => {
    mode.value = 'dark'
  })
}

const toggleTarget = (target: ThemeSurface) => {
  if (selectedTargets.value.includes(target)) {
    selectedTargets.value = selectedTargets.value.filter(item => item !== target)
    return
  }
  selectedTargets.value = [...selectedTargets.value, target]
}

const applyPalette = (paletteId: string) => {
  const targets = selectedTargets.value.length > 0 ? selectedTargets.value : [props.surface]
  selectPalette(paletteId as typeof activePalette.value.id, targets)
}

const effectiveTargets = computed<ThemeSurface[]>(() => (
  selectedTargets.value.length > 0 ? selectedTargets.value : [props.surface]
))

const visualStyleForTarget = (target: ThemeSurface): AppearanceVisualStyle => (
  target === props.surface
    ? appearancePreferences.value.visualStyle
    : storedVisualStyles.value[target] ?? readAppearancePreferences(target).visualStyle
)

const selectedVisualStyle = computed<AppearanceVisualStyle | null>(() => {
  const values = effectiveTargets.value.map(target => visualStyleForTarget(target))
  const first = values[0]
  return values.every(value => value === first) ? first ?? 'dynamic' : null
})

const setSelectedVisualStyle = (value: AppearanceVisualStyle) => {
  const targets = effectiveTargets.value
  if (targets.every(target => visualStyleForTarget(target) === value)) return

  const activeSurfaceSelected = targets.includes(props.surface)
  const apply = () => {
    for (const target of targets) {
      if (target === props.surface) {
        appearance.setVisualStyle(value)
      } else {
        storedVisualStyles.value[target] = setStoredVisualStyle(target, value).visualStyle
      }
    }
  }

  if (activeSurfaceSelected) {
    runThemeTransition(apply)
  } else {
    apply()
  }
}

const resetAppearance = async () => {
  if (appearance.preferences.value.background.kind !== 'none') {
    const confirmed = await confirm({
      title: '恢复默认外观',
      message: '将清除背景图片并恢复字体、模糊和面板透明设置。',
      confirmText: '恢复默认',
      cancelText: '取消',
      type: 'warning',
    })
    if (!confirmed) return
  }
  await appearance.reset()
}

const handleKeydown = (event: KeyboardEvent) => {
  if (event.key === 'Escape') isOpen.value = false
}

onMounted(() => window.addEventListener('keydown', handleKeydown))
onUnmounted(() => window.removeEventListener('keydown', handleKeydown))
</script>

<template>
  <div class="flex items-center gap-1">
    <TooltipButton label="切换主题" variant="ghost" size="icon" @click="isOpen = true">
      <Palette class="h-[1.2rem] w-[1.2rem]" />
      <span class="sr-only">切换主题</span>
    </TooltipButton>

    <TooltipButton v-if="mode === 'light'" label="切换到暗色模式" variant="ghost" size="icon" @click="setDark">
      <Moon class="h-[1.2rem] w-[1.2rem]" />
      <span class="sr-only">切换到暗色模式</span>
    </TooltipButton>
    <TooltipButton v-else label="切换到亮色模式" variant="ghost" size="icon" @click="setLight">
      <Sun class="h-[1.2rem] w-[1.2rem]" />
      <span class="sr-only">切换到亮色模式</span>
    </TooltipButton>
  </div>

  <Teleport to="body">
    <Transition name="drawer">
      <div v-if="isOpen" class="fixed inset-0 z-50">
        <button class="absolute inset-0 bg-black/30 backdrop-blur-[1px]" aria-label="关闭主题抽屉" @click="isOpen = false" />
        <aside class="absolute right-0 top-0 flex h-[100dvh] min-h-0 w-[460px] max-w-[calc(100vw-16px)] flex-col border-l border-border bg-background shadow-2xl">
          <!-- Header -->
          <div class="flex h-12 shrink-0 items-center justify-between border-b border-border px-4">
            <div class="flex items-center gap-2 text-sm font-semibold text-foreground">
              <Palette class="h-4 w-4 text-primary" />
              主题风格
            </div>
            <TooltipButton label="关闭" variant="ghost" size="icon" @click="isOpen = false">
              <X class="h-4 w-4" />
            </TooltipButton>
          </div>

          <!-- Sync targets and visual style -->
          <div data-testid="theme-toolbar" class="grid shrink-0 grid-cols-3 items-center gap-1 border-b border-border px-4 py-2.5">
            <button
              v-for="target in allowedSyncTargets"
              :key="target.id"
              type="button"
              :data-testid="`theme-target-${target.id}`"
              class="min-w-0 w-full truncate rounded-md border px-1 py-1.5 text-center text-xs font-medium transition-colors"
              :class="selectedTargets.includes(target.id)
                ? 'border-primary/50 bg-primary/10 text-primary'
                : 'border-border bg-card text-muted-foreground hover:border-primary/30 hover:text-foreground'"
              @click="toggleTarget(target.id)"
            >
              {{ target.label }}
            </button>
            <FilterTabs
              :model-value="selectedVisualStyle ?? 'mixed'"
              :options="visualStyleOptions"
              ariaLabel="选中目标的视觉风格"
              test-id="appearance-style-tabs"
              option-test-id-prefix="appearance-style"
              class="flex min-w-0 self-stretch items-center w-full"
              list-class="grid h-[30px] w-full grid-cols-2 gap-1 rounded-lg"
              trigger-class="h-auto px-2 py-0.5 text-xs"
              @update:model-value="value => setSelectedVisualStyle(value as AppearanceVisualStyle)"
            />
            <span v-if="selectedVisualStyle === null" data-testid="appearance-style-mixed" class="sr-only">混合</span>
          </div>

          <ThemeAppearanceControls
            :surface="props.surface"
            :preferences="appearancePreferences"
            :background-preview-url="backgroundPreviewUrl"
            @update:font-family="setFontFamily"
            @update:blur-intensity="setBlurIntensity"
            @update:panel-opacity="setPanelOpacity"
            @set-background-url="setBackgroundUrl"
            @set-background-file="setBackgroundFile"
            @clear-background="clearBackground"
          />

          <!-- Theme grid -->
          <div
            :ref="themeListScrollbarAlignment.setScrollContainer"
            data-theme-list
            class="min-h-0 flex-1 overflow-y-auto px-4 py-2.5 [scrollbar-gutter:stable]"
          >
            <div :ref="themeListScrollbarAlignment.setContentContainer" class="grid grid-cols-2 gap-2.5">
              <button
                v-for="item in palettes"
                :key="item.id"
                type="button"
                :data-testid="`theme-card-${item.id}`"
                class="group rounded-lg border p-2 text-left shadow-sm outline-none transition-[transform,border-color,box-shadow] hover:-translate-y-0.5 hover:border-primary/40 hover:shadow-md focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/35"
                :class="item.id === activePalette.id
                  ? 'border-primary/55 ring-2 ring-primary/20 bg-card'
                  : 'border-border bg-card'"
                @click="applyPalette(item.id)"
              >
                <!-- Mini preview -->
                <div
                  class="relative aspect-[11/5] overflow-hidden rounded border shadow-inner"
                  :style="{ backgroundColor: item.previewBg, borderColor: item.previewMuted }"
                >
                  <!-- Sidebar mock -->
                  <div
                    class="absolute inset-y-0 left-0 w-[26%] border-r"
                    :style="{ backgroundColor: item.previewSurface, borderColor: item.previewMuted }"
                  >
                    <span class="mx-1 mt-1.5 block h-2 rounded-sm" :style="{ backgroundColor: item.previewPrimary }" />
                    <span class="mx-1 mt-1 block h-1 rounded-full" :style="{ backgroundColor: item.previewMuted }" />
                    <span class="mx-1 mt-0.5 block h-1 rounded-full" :style="{ backgroundColor: item.previewMuted }" />
                  </div>
                  <!-- Content mock -->
                  <div class="ml-[26%] p-1.5">
                    <span class="mb-1 block h-1.5 w-10 rounded-full" :style="{ backgroundColor: item.previewPrimary }" />
                    <div class="grid grid-cols-2 gap-0.5">
                      <span class="h-3.5 rounded-sm" :style="{ backgroundColor: item.previewSurface }" />
                      <span class="h-3.5 rounded-sm" :style="{ backgroundColor: item.previewMuted }" />
                    </div>
                    <span class="mt-1 block h-1 rounded-full" :style="{ backgroundColor: item.previewMuted }" />
                  </div>
                  <!-- Active check -->
                  <span
                    v-if="item.id === activePalette.id"
                    class="absolute right-1 top-1 inline-flex h-4 w-4 items-center justify-center rounded-full bg-primary text-primary-foreground shadow-sm"
                  >
                    <Check class="h-2.5 w-2.5" />
                  </span>
                </div>
                <!-- Label -->
                <div class="mt-1.5 flex items-center justify-between gap-1">
                  <span class="truncate text-[11px] font-medium text-foreground">{{ item.name }}</span>
                  <div class="flex shrink-0 items-center">
                    <span class="h-2.5 w-2.5 rounded-full border border-black/5 shadow-inner" :style="{ backgroundColor: item.previewPrimary }" />
                    <span class="-ml-0.5 h-2.5 w-2.5 rounded-full border border-black/5 shadow-inner" :style="{ backgroundColor: item.previewBg }" />
                  </div>
                </div>
              </button>
            </div>
          </div>

          <!-- Footer -->
          <div class="flex min-h-14 shrink-0 items-center justify-between gap-3 border-t border-border px-4 text-xs text-muted-foreground">
            <span class="min-w-0 truncate">当前主题：<span class="font-medium text-foreground">{{ activePalette.name }}</span></span>
            <Button variant="ghost" size="sm" data-testid="appearance-reset" class="h-8 shrink-0 px-2 text-xs text-muted-foreground" @click="resetAppearance">
              <RotateCcw class="h-3.5 w-3.5" />
              恢复默认
            </Button>
          </div>
        </aside>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.drawer-enter-active,
.drawer-leave-active {
  transition: opacity 0.25s ease;
}
.drawer-enter-from,
.drawer-leave-to {
  opacity: 0;
}
.drawer-enter-active aside,
.drawer-leave-active aside {
  transition: transform 0.25s cubic-bezier(0.4, 0, 0.2, 1);
}
.drawer-enter-from aside,
.drawer-leave-to aside {
  transform: translateX(100%);
}
.drawer-enter-active > button,
.drawer-leave-active > button {
  transition: opacity 0.2s ease;
}
.drawer-enter-from > button,
.drawer-leave-to > button {
  opacity: 0;
}

:deep([data-testid='appearance-style-tabs'] .hexlm-tabs-indicator) {
  inset-block-start: 0.3125rem;
}
</style>
