/******************************************************************************
 *  File: frontend/src/components/shop/ShopShell.vue
 *  Description: Vue component ShopShell for ShopShell, with script setup and template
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
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Hexagon } from 'lucide-vue-next'
import ShopHeader from '@/components/shop/ShopHeader.vue'
import {
  hasStoredAppearancePreferences,
  readAppearancePreferences,
  useAppearancePreferences,
} from '@/composables/useAppearancePreferences'
import { useThemePalette, type ThemeSurface } from '@/composables/useThemePalette'

withDefaults(defineProps<{
  pageTestId?: string
  headerTestId?: string
  brandClickable?: boolean
  showOrderQuery?: boolean
  contentClass?: string
}>(), {
  pageTestId: 'shop-page',
  headerTestId: 'shop-header',
  brandClickable: false,
  showOrderQuery: true,
  contentClass: '',
})

const emit = defineEmits<{
  brandClick: []
}>()

const route = useRoute()
const router = useRouter()

const shopSurface: ThemeSurface = 'admin-shop'
useThemePalette(shopSurface)
useAppearancePreferences(shopSurface)

const shopAppearance = readAppearancePreferences(shopSurface)
const isShopAppearanceConfigured = hasStoredAppearancePreferences(shopSurface)
const configuredSurfaceBlur = shopAppearance.blurIntensity > 0
  ? `blur(${shopAppearance.blurIntensity}px)`
  : 'none'
const surfaceStyle = {
  '--surface-opacity': isShopAppearanceConfigured ? String(shopAppearance.panelOpacity) : '0.9',
  '--surface-blur': isShopAppearanceConfigured ? `${shopAppearance.blurIntensity}px` : '24px',
  '--surface-backdrop-filter': isShopAppearanceConfigured ? configuredSurfaceBlur : 'blur(24px)',
}

const visualRandom = (): number => Math.random() // NOSONAR: decorative positions only; these values never identify or authorize a shopper.
const shapes = ref(Array.from({ length: 15 }, (_, id) => ({
  id,
  x: visualRandom() * 100,
  y: visualRandom() * 100,
  size: visualRandom() * 60 + 20,
  delay: visualRandom() * 5,
  duration: visualRandom() * 10 + 15,
  rotation: visualRandom() * 360,
})))
function openOrderQuery(): void {
  const routeShopKey = typeof route.params.shopKey === 'string' ? route.params.shopKey : ''
  const queryShopKey = typeof route.query.shop_key === 'string' ? route.query.shop_key : ''
  const shopKey = routeShopKey || queryShopKey
  const appId = typeof route.query.app_id === 'string' ? route.query.app_id : ''
  const query: Record<string, string> = {}
  if (shopKey) query.shop_key = shopKey
  else if (appId) query.app_id = appId
  router.push({ path: '/shop/query', query }).catch(() => undefined)
}
</script>

<template>
  <div :data-testid="pageTestId" class="app-shell flex h-dvh flex-col overflow-hidden bg-background font-sans text-foreground">
    <div data-testid="shop-background" class="public-entry-visual-backdrop pointer-events-none fixed inset-0 bg-gradient-to-br from-background via-background to-muted" />
    <div data-testid="shop-background-shapes" class="public-entry-visual-decorations pointer-events-none fixed inset-0 overflow-hidden">
      <div
        v-for="shape in shapes"
        :key="shape.id"
        class="shop-background-shape absolute opacity-10"
        :style="{
          left: `${shape.x}%`,
          top: `${shape.y}%`,
          width: `${shape.size}px`,
          height: `${shape.size}px`,
          animation: `shop-float ${shape.duration}s ease-in-out infinite`,
          animationDelay: `${shape.delay}s`,
          transform: `rotate(${shape.rotation}deg)`,
        }"
      >
        <Hexagon class="h-full w-full text-slate-400 dark:text-white" />
      </div>
    </div>

    <ShopHeader
      :test-id="headerTestId"
      :brand-clickable="brandClickable"
      :show-order-query="showOrderQuery"
      :style="surfaceStyle"
      @brand-click="emit('brandClick')"
      @query-orders="openOrderQuery"
    >
      <template #actions><slot name="header-actions" /></template>
    </ShopHeader>

    <main
      data-testid="shop-content"
      class="custom-scrollbar relative z-10 flex min-h-0 flex-1 overflow-x-hidden overflow-y-auto"
      :class="contentClass"
    >
      <slot :surface-style="surfaceStyle" />
    </main>
  </div>
</template>

<style scoped>
.custom-scrollbar {
  scrollbar-width: thin;
  scrollbar-color: hsl(var(--muted-foreground) / 0.2) transparent;
}

.custom-scrollbar::-webkit-scrollbar { width: 3px; }
.custom-scrollbar::-webkit-scrollbar-track { background: transparent; }
.custom-scrollbar::-webkit-scrollbar-thumb {
  background: hsl(var(--muted-foreground) / 0.2);
  border-radius: 2px;
}
.custom-scrollbar::-webkit-scrollbar-thumb:hover {
  background: hsl(var(--muted-foreground) / 0.4);
}
</style>

<style>
@keyframes shop-float {
  0%, 100% { transform: translateY(0) rotate(0deg); opacity: 0.1; }
  25% { transform: translateY(-20px) rotate(90deg); opacity: 0.15; }
  50% { transform: translateY(-10px) rotate(180deg); opacity: 0.1; }
  75% { transform: translateY(-30px) rotate(270deg); opacity: 0.2; }
}

@media (prefers-reduced-motion: reduce) {
  .shop-background-shape { animation: none !important; }
}
</style>
