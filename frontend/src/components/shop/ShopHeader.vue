/******************************************************************************
 *  File: frontend/src/components/shop/ShopHeader.vue
 *  Description: Vue component ShopHeader for ShopHeader, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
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
import { Moon, Search, Sun } from 'lucide-vue-next'
import HexLMBrandMark from '@/components/HexLMBrandMark.vue'
import { Button, TooltipButton } from '@/components/ui/button'
import { SHOP_COLOR_SCHEME_STORAGE_KEY } from '@/lib/color-scheme'
import { runThemeTransition } from '@/lib/theme-transition'

withDefaults(defineProps<{
  testId?: string
  brandClickable?: boolean
  showOrderQuery?: boolean
}>(), {
  testId: 'shop-header',
  brandClickable: false,
  showOrderQuery: true,
})

const emit = defineEmits<{
  brandClick: []
  queryOrders: []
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
          <Button
            v-if="showOrderQuery"
            data-testid="shop-order-query-entry"
            variant="ghost"
            size="sm"
            class="h-9 gap-1.5 px-2 max-sm:h-11 max-sm:w-11 max-sm:px-0"
            aria-label="查询订单"
            @click="emit('queryOrders')"
          >
            <Search class="h-4 w-4 shrink-0" aria-hidden="true" />
            <span class="max-sm:sr-only">查询订单</span>
          </Button>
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
