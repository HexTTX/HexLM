<script setup lang="ts">
import { ref } from 'vue'
import { Hexagon } from 'lucide-vue-next'
import ShopHeader from '@/components/shop/ShopHeader.vue'
import ShopOrderQueryDialog from '@/components/shop/ShopOrderQueryDialog.vue'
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
  contentClass?: string
}>(), {
  pageTestId: 'shop-page',
  headerTestId: 'shop-header',
  brandClickable: false,
  contentClass: '',
})

const emit = defineEmits<{
  brandClick: []
}>()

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

// NOSONAR: decorative positions only; these values never identify or authorize a shopper.
const visualRandom = (): number => Math.random()
const shapes = ref(Array.from({ length: 15 }, (_, id) => ({
  id,
  x: visualRandom() * 100,
  y: visualRandom() * 100,
  size: visualRandom() * 60 + 20,
  delay: visualRandom() * 5,
  duration: visualRandom() * 10 + 15,
  rotation: visualRandom() * 360,
})))
const orderQueryOpen = ref(false)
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
      :style="surfaceStyle"
      @brand-click="emit('brandClick')"
      @query-orders="orderQueryOpen = true"
    >
      <template #actions><slot name="header-actions" /></template>
    </ShopHeader>

    <ShopOrderQueryDialog :open="orderQueryOpen" @update:open="orderQueryOpen = $event" />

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
