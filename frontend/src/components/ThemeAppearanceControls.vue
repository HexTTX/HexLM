/******************************************************************************
 *  File: frontend/src/components/ThemeAppearanceControls.vue
 *  Description: Vue component ThemeAppearanceControls for ThemeAppearanceControls, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-01
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ChevronDown, ImagePlus, Link2, Trash2 } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Slider } from '@/components/ui/slider'
import type { ThemeSurface } from '@/composables/useThemePalette'
import { APPEARANCE_FONT_OPTIONS, type AppearancePreferences } from '@/types/appearance'

interface Props {
  surface: ThemeSurface
  preferences: AppearancePreferences
  backgroundPreviewUrl: string | null
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:font-family': [value: string]
  'update:blur-intensity': [value: number]
  'update:panel-opacity': [value: number]
  'set-background-url': [value: string]
  'set-background-file': [file: File]
  'clear-background': []
}>()

const backgroundOpen = ref(false)
const backgroundUrl = ref(props.preferences.background.kind === 'url' ? props.preferences.background.url : '')
const fileInput = ref<HTMLInputElement | null>(null)

watch(
  () => props.preferences.background,
  (source) => {
    if (source.kind === 'url') backgroundUrl.value = source.url
    if (source.kind === 'none') backgroundUrl.value = ''
  },
  { deep: true },
)

const backgroundLabel = computed(() => {
  if (props.preferences.background.kind === 'local') {
    return props.preferences.background.name || '本地图片'
  }
  if (props.preferences.background.kind === 'url') return '网络图片'
  return '未设置'
})

const hasBackground = computed(() => props.preferences.background.kind !== 'none')

function applyBackgroundUrl(): void {
  emit('set-background-url', backgroundUrl.value)
}

function openFilePicker(): void {
  fileInput.value?.click()
}

function handleFileChange(event: Event): void {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (file) emit('set-background-file', file)
  input.value = ''
}
</script>

<template>
  <div
    data-appearance-controls
    :data-surface="surface"
    class="space-y-1.5 border-b border-border pl-4 pr-[26px] py-2.5"
  >
    <div data-appearance-collapsible>
      <Collapsible v-model:open="backgroundOpen">
        <div data-appearance-row="background" class="rounded-md border border-border/70 bg-card/40">
          <CollapsibleTrigger as-child>
            <button
              type="button"
              data-testid="background-toggle"
              class="flex min-h-9 w-full items-center gap-2 px-2.5 py-1.5 text-left text-xs font-medium text-foreground transition-colors hover:bg-accent/50"
              :aria-expanded="backgroundOpen"
            >
              <ImagePlus class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
              <span class="shrink-0">背景图片</span>
              <span class="min-w-0 flex-1 truncate text-right text-[11px] font-normal text-muted-foreground">{{ backgroundLabel }}</span>
              <ChevronDown class="h-3.5 w-3.5 shrink-0 text-muted-foreground transition-transform" :class="backgroundOpen ? 'rotate-180' : ''" />
            </button>
          </CollapsibleTrigger>

          <CollapsibleContent>
            <div data-testid="background-editor" class="space-y-2 border-t border-border/70 px-2.5 py-2">
              <div class="flex min-w-0 items-center gap-1.5">
                <Button variant="outline" size="sm" data-testid="background-file-trigger" class="h-8 shrink-0 px-2 text-xs" @click="openFilePicker">
                  <ImagePlus class="h-3.5 w-3.5" />
                  选择图片
                </Button>
                <div class="relative min-w-0 flex-1">
                  <label for="appearance-background-url" class="sr-only">图片地址</label>
                  <Link2 class="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
                  <Input
                    id="appearance-background-url"
                    v-model="backgroundUrl"
                    data-testid="background-url"
                    type="url"
                    placeholder="图片地址"
                    class="h-8 pl-8 text-xs"
                    @keyup.enter="applyBackgroundUrl"
                  />
                </div>
                <Button variant="outline" size="sm" data-testid="background-apply" class="h-8 shrink-0 px-2 text-xs" @click="applyBackgroundUrl">
                  应用地址
                </Button>
              </div>

              <div class="flex flex-wrap items-center gap-1.5">
                <Button v-if="hasBackground" variant="ghost" size="sm" data-testid="background-clear" class="h-8 px-2 text-xs text-muted-foreground" @click="emit('clear-background')">
                  <Trash2 class="h-3.5 w-3.5" />
                  清除背景
                </Button>
                <span v-if="backgroundPreviewUrl" class="ml-auto text-[11px] text-muted-foreground">已设置</span>
              </div>

              <img
                v-if="backgroundPreviewUrl"
                :src="backgroundPreviewUrl"
                alt="背景预览"
                class="h-20 w-full rounded border border-border/70 object-cover"
              >
              <input
                id="appearance-background-file"
                ref="fileInput"
                type="file"
                accept="image/*"
                hidden
                data-testid="background-file"
                @change="handleFileChange"
              >
              <label for="appearance-background-file" class="sr-only">选择背景图片</label>
            </div>
          </CollapsibleContent>
        </div>
      </Collapsible>
    </div>

    <div data-appearance-row="font" class="flex min-h-9 items-center gap-3 rounded-md border border-border/70 bg-card/40 px-2.5 py-1.5">
      <span class="shrink-0 text-xs font-medium text-foreground">字体设置</span>
      <Select
        :model-value="preferences.fontFamily"
        data-testid="appearance-font-select"
        aria-label="字体设置"
        @update:model-value="value => emit('update:font-family', String(value))"
      >
        <SelectTrigger data-testid="appearance-font-select" aria-label="字体设置" class="ml-auto h-8 w-40 text-xs">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem v-for="option in APPEARANCE_FONT_OPTIONS" :key="option.id" :value="option.id">
            {{ option.label }}
          </SelectItem>
        </SelectContent>
      </Select>
    </div>

    <div data-appearance-row="blur" class="flex min-h-9 items-center gap-3 rounded-md border border-border/70 bg-card/40 px-2.5 py-1.5">
      <span class="shrink-0 text-xs font-medium text-foreground">背景模糊</span>
      <div class="ml-auto flex min-w-0 flex-1 items-center gap-2">
        <Slider
          :model-value="preferences.blurIntensity"
          :min="0"
          :max="24"
          :step="1"
          ariaLabel="背景模糊"
          data-testid="appearance-blur-slider"
          @update:model-value="value => emit('update:blur-intensity', value)"
        />
        <span class="w-10 shrink-0 text-right text-[11px] tabular-nums text-muted-foreground">{{ preferences.blurIntensity }}px</span>
      </div>
    </div>

    <div data-appearance-row="opacity" class="flex min-h-9 items-center gap-3 rounded-md border border-border/70 bg-card/40 px-2.5 py-1.5">
      <span class="shrink-0 text-xs font-medium text-foreground">面板透明</span>
      <div class="ml-auto flex min-w-0 flex-1 items-center gap-2">
        <Slider
          :model-value="preferences.panelOpacity"
          :min="0.6"
          :max="1"
          :step="0.01"
          ariaLabel="面板透明"
          data-testid="appearance-opacity-slider"
          @update:model-value="value => emit('update:panel-opacity', value)"
        />
        <span class="w-10 shrink-0 text-right text-[11px] tabular-nums text-muted-foreground">{{ Math.round(preferences.panelOpacity * 100) }}%</span>
      </div>
    </div>
  </div>
</template>
