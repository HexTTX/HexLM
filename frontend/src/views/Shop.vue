<script setup lang="ts">
import { computed, ref, watch, type Component } from 'vue'
import { useColorMode } from '@vueuse/core'
import { useRoute } from 'vue-router'
import { Clock, Hexagon, Megaphone, Moon, Package, RefreshCw, ShoppingCart, Sun, Zap } from 'lucide-vue-next'
import { TooltipButton } from '@/components/ui/button'
import HexLMBrandMark from '@/components/HexLMBrandMark.vue'
import ListErrorState from '@/components/ListErrorState.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import ListLoadingState from '@/components/ListLoadingState.vue'
import {
  hasStoredAppearancePreferences,
  readAppearancePreferences,
} from '@/composables/useAppearancePreferences'
import type { ThemeSurface } from '@/composables/useThemePalette'
import { publicApi } from '@/lib/axios'
import { runThemeTransition } from '@/lib/theme-transition'
import { SHOP_COLOR_SCHEME_STORAGE_KEY } from '@/lib/color-scheme'
import { formatMoney, formatTime } from '@/utils/formatters'

interface ShopProduct {
  id: string
  name: string
  description?: string
  type?: string
  price: number
  original_price?: number
  time_value?: number
  points_value?: number
  is_permanent?: boolean
  is_unlimited_points?: boolean
  card_usage_type?: 'login' | 'recharge' | 'unbind'
  unbind_quota?: number
  stock?: number
  sold?: number
  has_discount?: boolean
}

interface ShopProductsResponse {
  products?: ShopProduct[]
}

type ShopParams = {
  shop_key?: string
  app_id?: string
}

const shopSurface: ThemeSurface = 'admin-shop'

// 浮动几何图形（与登录页背景一致）
const shapes = ref<Array<{ id: number; x: number; y: number; size: number; delay: number; duration: number; rotation: number }>>([])
for (let i = 0; i < 15; i++) {
  shapes.value.push({
    id: i,
    x: Math.random() * 100,
    y: Math.random() * 100,
    size: Math.random() * 60 + 20,
    delay: Math.random() * 5,
    duration: Math.random() * 10 + 15,
    rotation: Math.random() * 360,
  })
}

const shopAppearance = readAppearancePreferences(shopSurface)
const isShopAppearanceConfigured = hasStoredAppearancePreferences(shopSurface)

const shopSurfaceStyle = {
  '--surface-opacity': isShopAppearanceConfigured ? String(shopAppearance.panelOpacity) : '0.9',
  '--surface-blur': isShopAppearanceConfigured ? `${shopAppearance.blurIntensity}px` : '24px',
  '--surface-backdrop-filter': isShopAppearanceConfigured
    ? (shopAppearance.blurIntensity > 0 ? `blur(${shopAppearance.blurIntensity}px)` : 'none')
    : 'blur(24px)',
}

const mode = useColorMode({ storageKey: SHOP_COLOR_SCHEME_STORAGE_KEY })
const route = useRoute()
const products = ref<ShopProduct[]>([])
const loadingProducts = ref(true)
const productsError = ref('')
const hasProducts = computed(() => products.value.length > 0)
const productGridStyle = computed(() => ({
  '--shop-product-grid-rows': String(Math.min(Math.max(Math.ceil(products.value.length / 4), 2), 3)),
}))

function readRouteValue(value: unknown): string {
  if (typeof value === 'string') return value
  if (Array.isArray(value) && typeof value[0] === 'string') return value[0]
  return ''
}

const shopParams = computed<ShopParams | null>(() => {
  const shopKey = readRouteValue(route.params.shopKey) || readRouteValue(route.query.shop_key)
  if (shopKey) return { shop_key: shopKey }

  const appId = readRouteValue(route.query.app_id)
  return appId ? { app_id: appId } : null
})

let productsRequestId = 0

async function loadProducts(): Promise<void> {
  const requestId = ++productsRequestId
  loadingProducts.value = true
  productsError.value = ''
  products.value = []

  if (!shopParams.value) {
    loadingProducts.value = false
    productsError.value = '缺少商城参数'
    return
  }

  try {
    const response = await publicApi.get<ShopProductsResponse>('/api/shop/products', {
      params: shopParams.value,
      timeout: 15000,
    })
    if (requestId !== productsRequestId) return
    products.value = Array.isArray(response.data.products) ? response.data.products : []
  } catch {
    if (requestId === productsRequestId) {
      productsError.value = '商品列表暂时不可用，请稍后重试'
    }
  } finally {
    if (requestId === productsRequestId) loadingProducts.value = false
  }
}

type ProductVisualTheme = {
  id: string
  label: string
  background: string
  foreground: string
  border: string
  borderStyle?: 'solid' | 'dashed'
}

const timeProductVisualThemes: Record<number, ProductVisualTheme> = {
  1440: { id: 'day', label: '天卡', background: 'linear-gradient(135deg, #DCEEFF 0%, #A8C7F0 100%)', foreground: '#1D344C', border: '#A8C7F0' },
  10080: { id: 'week', label: '周卡', background: 'linear-gradient(135deg, #FFD166 0%, #F4A261 100%)', foreground: '#3B2A1F', border: '#F4A261' },
  43200: { id: 'month', label: '月卡', background: 'linear-gradient(135deg, #E54863 0%, #C9362B 100%)', foreground: '#FFFFFF', border: '#C9362B' },
  129600: { id: 'quarter', label: '季卡', background: 'linear-gradient(135deg, #5B5BD6 0%, #6D3E98 100%)', foreground: '#FFFFFF', border: '#6D3E98' },
  525600: { id: 'year', label: '年卡', background: 'linear-gradient(135deg, #111827 0%, #26465F 100%)', foreground: '#F5C84C', border: '#34556D' },
}

const pointsProductVisualThemes: Record<number, ProductVisualTheme> = {
  64: { id: 'micro', label: '微型', background: 'linear-gradient(135deg, #20CFC3 0%, #20A899 100%)', foreground: '#0B2F32', border: '#20A899' },
  128: { id: 'standard', label: '标准', background: 'linear-gradient(135deg, #298EEB 0%, #007FBE 100%)', foreground: '#FFFFFF', border: '#007FBE' },
  256: { id: 'performance', label: '性能', background: 'linear-gradient(135deg, #08784A 0%, #146D55 100%)', foreground: '#FFFFFF', border: '#146D55' },
  512: { id: 'professional', label: '专业', background: 'linear-gradient(135deg, #E05D2E 0%, #C9471D 100%)', foreground: '#FFFFFF', border: '#C9471D' },
  1024: { id: 'peak', label: '巅峰', background: 'linear-gradient(135deg, #5D46D9 0%, #3E2A84 100%)', foreground: '#FFFFFF', border: '#3E2A84' },
}

const permanentProductVisualTheme: ProductVisualTheme = {
  id: 'permanent',
  label: '永久',
  background: 'linear-gradient(135deg, #F4F7FA 0%, #CBD5E1 100%)',
  foreground: '#374151',
  border: '#AEBBCB',
}

const supremePointsProductVisualTheme: ProductVisualTheme = {
  id: 'supreme',
  label: '无上',
  background: 'linear-gradient(135deg, #21131A 0%, #0F090D 100%)',
  foreground: '#E9C46A',
  border: '#6B5630',
}

const customTimeProductVisualTheme: ProductVisualTheme = {
  id: 'custom-time',
  label: '自定义',
  background: 'linear-gradient(135deg, #FDFBFB 0%, #EBEDEE 100%)',
  foreground: '#5C6A79',
  border: '#B8C6DB',
  borderStyle: 'dashed',
}

const customPointsProductVisualTheme: ProductVisualTheme = {
  id: 'custom-points',
  label: '自定义',
  background: 'linear-gradient(135deg, #2B2B2B 0%, #1E1E1E 100%)',
  foreground: '#A9B7C6',
  border: '#667085',
  borderStyle: 'dashed',
}

const comboProductVisualTheme: ProductVisualTheme = {
  id: 'combo',
  label: '套餐',
  background: 'linear-gradient(135deg, #365B8C 0%, #24425F 100%)',
  foreground: '#E5EDF7',
  border: '#355875',
}

const unbindProductVisualTheme: ProductVisualTheme = {
  id: 'unbind',
  label: '换绑',
  background: 'linear-gradient(135deg, #0F766E 0%, #155E75 100%)',
  foreground: '#FFFFFF',
  border: '#0E7490',
}

function productVisualTheme(product: ShopProduct): ProductVisualTheme {
  if (product.type === 'unbind') return unbindProductVisualTheme
  if (product.type === 'time') {
    if (product.is_permanent) return permanentProductVisualTheme
    return timeProductVisualThemes[product.time_value ?? 0] ?? customTimeProductVisualTheme
  }
  if (product.type === 'points') {
    if (product.is_unlimited_points) return supremePointsProductVisualTheme
    const points = product.points_value ?? 0
    return pointsProductVisualThemes[points] ?? customPointsProductVisualTheme
  }
  return comboProductVisualTheme
}

function productVisualStyle(product: ShopProduct): Record<string, string> {
  const theme = productVisualTheme(product)
  return {
    '--shop-product-visual-background': theme.background,
    '--shop-product-visual-foreground': theme.foreground,
    '--shop-product-visual-border': theme.border,
    '--shop-product-visual-border-style': theme.borderStyle ?? 'solid',
  }
}

function productVisualIcon(type?: string): Component {
  if (type === 'time') return Clock
  if (type === 'points') return Zap
  if (type === 'unbind') return RefreshCw
  return Package
}

watch(shopParams, () => {
  void loadProducts()
}, { immediate: true })

function setLight(): void {
  runThemeTransition(() => {
    mode.value = 'light'
  })
}

function setDark(): void {
  runThemeTransition(() => {
    mode.value = 'dark'
  })
}
</script>

<template>
  <div data-testid="shop-page" class="app-shell flex h-dvh flex-col overflow-hidden bg-background font-sans text-foreground">
    <!-- 静态渐变背景 -->
    <div data-testid="shop-background" class="public-entry-visual-backdrop fixed inset-0 pointer-events-none bg-gradient-to-br from-background via-background to-muted"></div>

    <!-- 浮动几何图形 -->
    <div data-testid="shop-background-shapes" class="public-entry-visual-decorations fixed inset-0 overflow-hidden pointer-events-none">
      <div
        v-for="shape in shapes"
        :key="shape.id"
        class="shop-background-shape absolute opacity-10"
        :style="{
          left: shape.x + '%',
          top: shape.y + '%',
          width: shape.size + 'px',
          height: shape.size + 'px',
          animation: `float ${shape.duration}s ease-in-out infinite`,
          animationDelay: shape.delay + 's',
          transform: `rotate(${shape.rotation}deg)`,
        }"
      >
        <Hexagon class="w-full h-full text-slate-400 dark:text-white" />
      </div>
    </div>

    <header
      data-testid="shop-header"
      class="app-shell-panel relative z-navigation min-h-12 shrink-0 border-b border-border bg-card backdrop-blur md:h-12"
      :style="shopSurfaceStyle"
    >
      <div data-testid="shop-header-frame" class="mx-auto flex min-h-12 w-full max-w-[1320px] items-stretch px-4 md:h-full">
        <div data-testid="shop-header-brand-zone" class="app-shell-divider flex h-12 w-12 shrink-0 items-center justify-center md:h-full">
          <HexLMBrandMark data-testid="shop-header-logo" class="h-9 w-9 shrink-0 animate-heartbeat" />
        </div>
        <div data-testid="shop-header-content" class="flex min-w-0 flex-1 items-center justify-between gap-2 pl-0 pr-0 py-1.5 md:pl-0 md:py-0 md:pr-0">
          <div data-testid="shop-header-module" class="flex min-w-0 items-center text-base font-bold tracking-tight text-foreground md:text-lg">
            <span class="truncate">在线商城</span>
          </div>
          <TooltipButton v-if="mode === 'light'" label="切换到暗色模式" variant="ghost" size="icon" @click="setDark">
            <Moon class="h-[1.2rem] w-[1.2rem]" />
            <span class="sr-only">切换到暗色模式</span>
          </TooltipButton>
          <TooltipButton v-else label="切换到亮色模式" variant="ghost" size="icon" @click="setLight">
            <Sun class="h-[1.2rem] w-[1.2rem]" />
            <span class="sr-only">切换到亮色模式</span>
          </TooltipButton>
        </div>
      </div>
    </header>

    <main data-testid="shop-content" class="custom-scrollbar relative z-10 flex min-h-0 flex-1 flex-col overflow-x-hidden overflow-y-auto py-4">
      <div class="mx-auto flex min-h-0 w-full max-w-[1320px] flex-1 flex-col gap-4 px-4">
      <div data-testid="shop-card-top" :style="shopSurfaceStyle" class="app-shell-panel flex min-h-0 flex-[3] flex-col overflow-hidden rounded-lg border border-border">
        <div data-testid="shop-card-top-header" class="flex h-10 shrink-0 items-center justify-between border-b border-border px-3">
          <div class="flex min-w-0 items-center text-sm font-bold tracking-tight text-foreground">
            <Megaphone class="mr-2 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
            <span class="truncate">公告</span>
          </div>
        </div>
        <div data-testid="shop-card-top-body" class="flex min-h-0 flex-1 items-center justify-center">
          <ListEmptyState
            data-testid="shop-announcement-empty"
            :icon="Megaphone"
            message="暂无公告"
            compact
          />
        </div>
      </div>
      <div data-testid="shop-card-bottom" :style="shopSurfaceStyle" class="app-shell-panel flex min-h-0 flex-[7] flex-col overflow-hidden rounded-lg border border-border">
        <div data-testid="shop-card-bottom-header" class="flex h-10 shrink-0 items-center justify-between border-b border-border px-3">
          <div class="flex min-w-0 items-center text-sm font-bold tracking-tight text-foreground">
            <ShoppingCart class="mr-2 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
            <span class="truncate">商品</span>
          </div>
        </div>
        <div data-testid="shop-card-bottom-body" class="flex min-h-0 flex-1 items-center justify-center">
          <ListLoadingState v-if="loadingProducts" data-testid="shop-products-loading" />
          <ListErrorState
            v-else-if="productsError"
            data-testid="shop-products-error"
            embedded
            title="商品列表暂时不可用"
            :message="productsError"
            @retry="loadProducts"
          />
          <div v-else-if="hasProducts" data-testid="shop-products-grid" :style="productGridStyle" class="custom-scrollbar shop-products-grid grid h-full min-h-0 w-full gap-3 overflow-y-auto p-3 sm:grid-cols-2 lg:grid-cols-4">
            <article
              v-for="product in products"
              :key="product.id"
              data-testid="shop-product-card"
              class="group flex min-h-0 min-w-0 overflow-hidden rounded-xl border border-border/70 bg-background/40 shadow-sm transition-colors hover:border-primary/40"
            >
              <div
                data-testid="shop-product-visual"
                :data-product-visual-theme="productVisualTheme(product).id"
                :style="productVisualStyle(product)"
                class="shop-product-visual relative flex w-[36%] shrink-0 items-center justify-center"
              >
                <div class="absolute left-1/2 top-4 h-2 w-10 -translate-x-1/2 rounded-full bg-current opacity-25" aria-hidden="true" />
                <component :is="productVisualIcon(product.type)" class="h-14 w-14 opacity-80 sm:h-16 sm:w-16" aria-hidden="true" />
                <span class="absolute inset-x-2 bottom-3 truncate text-center text-[10px] font-semibold opacity-80">{{ productVisualTheme(product).label }}</span>
              </div>
              <div class="flex min-w-0 flex-1 flex-col justify-between p-3 sm:p-4">
                <div class="min-w-0">
                  <h3 data-testid="shop-product-name" class="line-clamp-2 text-sm font-bold leading-5 text-foreground sm:text-base">{{ product.name }}</h3>
                  <p class="mt-1 line-clamp-2 text-xs leading-4 text-muted-foreground">{{ product.description || '未填写商品说明' }}</p>
                </div>
                <div class="mt-3 min-w-0">
                  <div class="flex min-w-0 items-baseline gap-2">
                    <span data-testid="shop-product-price" class="truncate text-lg font-semibold tabular-nums text-primary">{{ formatMoney(product.price) }}</span>
                    <span v-if="(product.original_price ?? 0) > product.price" class="truncate text-xs tabular-nums text-muted-foreground line-through">{{ formatMoney(product.original_price ?? 0) }}</span>
                  </div>
                  <div class="mt-2 flex min-w-0 items-center justify-between gap-2 text-[11px] text-muted-foreground">
                    <span class="flex min-w-0 items-center gap-1 truncate">
                      <ShoppingCart class="h-3 w-3 shrink-0" aria-hidden="true" />
                      {{ product.sold ?? 0 }} 已售
                    </span>
                    <span class="shrink-0 truncate">
                      {{ product.type === 'unbind' ? `${product.unbind_quota || 0}次换绑` : product.is_permanent ? '永久' : product.is_unlimited_points ? '无上' : product.time_value ? formatTime(product.time_value, '-') : product.points_value ? `${product.points_value}点` : '暂无权益' }}
                    </span>
                  </div>
                </div>
              </div>
            </article>
          </div>
          <ListEmptyState
            v-else
            data-testid="shop-products-empty"
            :icon="ShoppingCart"
            message="暂无商品"
            compact
          />
        </div>
      </div>
      </div>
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

.shop-product-visual {
  background: var(--shop-product-visual-background);
  border-right: 1px var(--shop-product-visual-border-style) var(--shop-product-visual-border);
  color: var(--shop-product-visual-foreground);
}

@media (min-width: 1024px) {
  .shop-products-grid {
    grid-template-rows: repeat(var(--shop-product-grid-rows), minmax(0, 1fr));
    grid-auto-rows: 10rem;
  }
}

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
</style>

<style>
/* 浮动几何图形动画（全局，供模板内联 animation 引用，与登录页一致） */
@keyframes float {
  0%, 100% {
    transform: translateY(0) rotate(0deg);
    opacity: 0.1;
  }
  25% {
    transform: translateY(-20px) rotate(90deg);
    opacity: 0.15;
  }
  50% {
    transform: translateY(-10px) rotate(180deg);
    opacity: 0.1;
  }
  75% {
    transform: translateY(-30px) rotate(270deg);
    opacity: 0.2;
  }
}

@media (prefers-reduced-motion: reduce) {
  .shop-background-shape {
    animation: none !important;
  }
}
</style>
