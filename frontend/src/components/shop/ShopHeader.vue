<script setup lang="ts">
import { useColorMode } from '@vueuse/core'
import { Moon, Sun } from 'lucide-vue-next'
import HexLMBrandMark from '@/components/HexLMBrandMark.vue'
import { TooltipButton } from '@/components/ui/button'
import { SHOP_COLOR_SCHEME_STORAGE_KEY } from '@/lib/color-scheme'
import { runThemeTransition } from '@/lib/theme-transition'

withDefaults(defineProps<{
  testId?: string
  brandClickable?: boolean
}>(), {
  testId: 'shop-header',
  brandClickable: false,
})

const emit = defineEmits<{
  brandClick: []
}>()

const mode = useColorMode({ storageKey: SHOP_COLOR_SCHEME_STORAGE_KEY })

function setMode(value: 'light' | 'dark'): void {
  runThemeTransition(() => {
    mode.value = value
  })
}
</script>

<template>
  <header
    :data-testid="testId"
    class="app-shell-panel relative z-navigation h-12 shrink-0 border-b border-border bg-card backdrop-blur"
  >
    <div data-testid="shop-header-frame" class="mx-auto flex h-full w-full max-w-[1320px] items-stretch px-4">
      <button
        v-if="brandClickable"
        data-testid="shop-header-brand-zone"
        type="button"
        class="app-shell-divider flex h-full w-12 shrink-0 items-center justify-center"
        aria-label="返回在线商城"
        @click="emit('brandClick')"
      >
        <HexLMBrandMark data-testid="shop-header-logo" class="h-9 w-9 shrink-0 animate-heartbeat" />
      </button>
      <div v-else data-testid="shop-header-brand-zone" class="app-shell-divider flex h-full w-12 shrink-0 items-center justify-center">
        <HexLMBrandMark data-testid="shop-header-logo" class="h-9 w-9 shrink-0 animate-heartbeat" />
      </div>
      <div data-testid="shop-header-content" class="flex min-w-0 flex-1 items-center justify-between gap-2 py-1.5 pl-0 pr-0 md:py-0">
        <div data-testid="shop-header-module" class="flex min-w-0 items-center text-base font-bold tracking-tight text-foreground md:text-lg">
          <span class="truncate">在线商城</span>
        </div>
        <div class="flex shrink-0 items-center gap-1">
          <slot name="actions" />
          <TooltipButton v-if="mode === 'light'" label="切换到暗色模式" variant="ghost" size="icon" @click="setMode('dark')">
            <Moon class="h-[1.2rem] w-[1.2rem]" />
            <span class="sr-only">切换到暗色模式</span>
          </TooltipButton>
          <TooltipButton v-else label="切换到亮色模式" variant="ghost" size="icon" @click="setMode('light')">
            <Sun class="h-[1.2rem] w-[1.2rem]" />
            <span class="sr-only">切换到亮色模式</span>
          </TooltipButton>
        </div>
      </div>
    </div>
  </header>
</template>

<style scoped>
.animate-heartbeat {
  animation: heartbeat 2s ease-in-out infinite;
  transform-origin: center;
}

@keyframes heartbeat {
  0%, 100% { transform: scale(1); }
  14% { transform: scale(1.15); }
  28% { transform: scale(1); }
  42% { transform: scale(1.1); }
  56% { transform: scale(1); }
}

@media (prefers-reduced-motion: reduce) {
  .animate-heartbeat { animation: none; }
}
</style>
