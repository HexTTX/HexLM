/******************************************************************************
 *  File: frontend/src/views/Shop.vue
 *  Description: Vue component Shop for Shop, with script setup and template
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
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Headset, Megaphone, ShoppingCart } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import FilterTabs from '@/components/FilterTabs.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import ListErrorState from '@/components/ListErrorState.vue'
import ListLoadingState from '@/components/ListLoadingState.vue'
import ShopShell from '@/components/shop/ShopShell.vue'
import ShopCheckoutCard from './ShopCheckoutCard.vue'
import { productVisualIcon, productVisualStyle, productVisualTheme } from '@/components/shop/shopProductVisuals'
import { shopPromotionDescription, shopPromotionPresentation } from '@/components/shop/shopPromotionPresentation'
import { publicApi } from '@/lib/axios'
import { formatMoney, formatTime } from '@/utils/formatters'
import { hasRenderableShopAnnouncementHTML, renderShopAnnouncementHTML } from '@/utils/shopAnnouncementHtml'
import type { ShopParams, ShopProduct, ShopProductsResponse, ShopPromotion, ShopPromotionsResponse } from '@/types'
import HoverTooltip from '@/components/HoverTooltip.vue'

type ProductTypeFilter = 'all' | 'time' | 'points' | 'combo' | 'unbind'

const productTypeOptions = [
  { value: 'all', label: '全部' },
  { value: 'time', label: '时长' },
  { value: 'points', label: '点数' },
  { value: 'combo', label: '套餐' },
  { value: 'unbind', label: '换绑' },
] as const

const route = useRoute()
const router = useRouter()
const products = ref<ShopProduct[]>([])
const promotions = ref<ShopPromotion[]>([])
const loadingProducts = ref(true)
const productsError = ref('')
const checkoutAvailable = ref(false)
const promotionEnabled = ref<boolean | null>(null)
const productTypeFilter = ref<ProductTypeFilter>('all')
const viewportWidth = ref(typeof window === 'undefined' ? 0 : window.innerWidth)
const viewportHeight = ref(typeof window === 'undefined' ? 0 : window.innerHeight)

interface ShopAnnouncementInfo {
  enabled: boolean
  title: string
  content: string
  contact_enabled: boolean
  contact_mode: string
  contact_label: string
  contact_value: string
}

const announcement = ref<ShopAnnouncementInfo | null>(null)
const announcementLoading = ref(true)

function readRouteValue(value: unknown): string {
  if (typeof value === 'string') return value
  if (Array.isArray(value) && typeof value[0] === 'string') return value[0]
  return ''
}

function isProductTypeFilter(value: string): value is ProductTypeFilter {
  return productTypeOptions.some(option => option.value === value)
}

const shopParams = computed<ShopParams | null>(() => {
  const shopKey = readRouteValue(route.params.shopKey) || readRouteValue(route.query.shop_key)
  if (shopKey) return { shop_key: shopKey }
  const appId = readRouteValue(route.query.app_id)
  return appId ? { app_id: appId } : null
})

function shopParamsIdentity(params: ShopParams | null): string {
  if (!params) return ''
  if (params.shop_key) return `shop_key:${params.shop_key}`
  return params.app_id ? `app_id:${params.app_id}` : ''
}

const shopParamsKey = computed(() => shopParamsIdentity(shopParams.value))
const selectedProductID = computed(() => readRouteValue(route.query.product_id))
// Safari can report a 1280px viewport as 1279px after reserving the scrollbar.
// Keep that one-pixel case in the wide-desktop inline flow so the mode does not flip by engine.
const wideDesktopLayout = computed(() => viewportWidth.value >= 1279 && viewportWidth.value > viewportHeight.value)
const portraitDesktopLayout = computed(() => viewportWidth.value >= 640 && viewportHeight.value > viewportWidth.value)
const compactDesktopLayout = computed(() => (
  viewportWidth.value >= 640
  && !wideDesktopLayout.value
  && !portraitDesktopLayout.value
))
const inlineCheckout = computed(() => viewportWidth.value >= 640)
const inlineCheckoutOpen = computed(() => inlineCheckout.value && selectedProductID.value.length > 0)
const compactProductGrid = ref(false)
const productGridFrozen = ref(false)
const frozenProductGridStyle = ref<Record<string, string>>({})
const inlineProductCardHeight = ref('')
const visibleProducts = computed(() => {
  if (productTypeFilter.value === 'all') return products.value
  return products.value.filter(product => (product.type || 'combo') === productTypeFilter.value)
})
const hasProducts = computed(() => visibleProducts.value.length > 0)
const portraitCheckoutProductScroll = computed(() => (
  inlineCheckoutOpen.value
  && portraitDesktopLayout.value
  && visibleProducts.value.length > 4
))
const portraitProductGutter = computed(() => portraitDesktopLayout.value && visibleProducts.value.length > 4)
const productGridStyle = computed(() => {
  const columns = compactProductGrid.value ? 2 : 4
  const minimumRows = compactProductGrid.value ? 1 : 2
  return {
    '--shop-product-grid-rows': String(Math.min(Math.max(Math.ceil(visibleProducts.value.length / columns), minimumRows), 3)),
  }
})
const activeProductGridStyle = computed(() => ({
  ...productGridStyle.value,
  ...(inlineProductCardHeight.value ? { '--shop-product-grid-inline-card-height': inlineProductCardHeight.value } : {}),
  ...frozenProductGridStyle.value,
}))

let productsRequestID = 0
let promotionsRequestID = 0
let announcementRequestID = 0

// 公告展示条件：启用且正文或客服至少一项有效（服务端已过滤，此处兜底）
const announcementVisible = computed(() => {
  const info = announcement.value
  if (!info?.enabled) return false
  const hasContent = hasRenderableShopAnnouncementHTML(info.content)
  const hasContact = info.contact_enabled && info.contact_value.trim() !== ''
  return hasContent || hasContact
})

const announcementHasContent = computed(() => hasRenderableShopAnnouncementHTML(announcement.value?.content ?? ''))
const announcementContentHTML = computed(() => renderShopAnnouncementHTML(announcement.value?.content ?? ''))

// 图片型客服（upload / direct）与链接型客服（link）分别渲染
const announcementContactImage = computed(() => {
  const info = announcement.value
  if (!info?.contact_enabled || info.contact_mode === 'link') return ''
  return info.contact_value.trim()
})

const announcementContactHref = computed(() => {
  const info = announcement.value
  if (!info?.contact_enabled || info.contact_mode !== 'link') return ''
  const value = info.contact_value.trim()
  return /^https?:\/\//i.test(value) ? value : ''
})

const announcementContactLabel = computed(() => (announcement.value?.contact_label ?? '').trim() || '联系客服')

function openAnnouncementContact(): void {
  const href = announcementContactHref.value
  if (!href) return
  window.open(href, '_blank', 'noopener,noreferrer')
}

async function loadAnnouncement(): Promise<void> {
  const params = shopParams.value
  const paramsKey = shopParamsIdentity(params)
  const requestID = ++announcementRequestID
  announcementLoading.value = true
  announcement.value = null

  if (!params) {
    announcementLoading.value = false
    return
  }

  try {
    const response = await publicApi.get<ShopAnnouncementInfo>('/api/shop/announcement', {
      params,
      timeout: 15000,
    })
    if (requestID !== announcementRequestID || paramsKey !== shopParamsKey.value) return
    announcement.value = response.data
  } catch {
    // 公告加载失败不阻塞商城主流程，保持空态
    if (requestID === announcementRequestID && paramsKey === shopParamsKey.value) announcement.value = null
  } finally {
    if (requestID === announcementRequestID && paramsKey === shopParamsKey.value) announcementLoading.value = false
  }
}

function promotionForProduct(product: ShopProduct): ShopPromotion | undefined {
  const promotionID = product.promotion_id?.trim()
  if (!promotionID) return undefined
  return promotions.value.find(promotion => promotion.id === promotionID)
}

const visiblePromotions = computed(() => {
  if (promotionEnabled.value !== true) return []
  const seen = new Set<string>()
  return visibleProducts.value.reduce<ShopPromotion[]>((result, product) => {
    const promotion = promotionForProduct(product)
    if (!promotion || seen.has(promotion.id)) return result
    seen.add(promotion.id)
    result.push(promotion)
    return result
  }, [])
})

function promotionPresentation(type?: string) {
  return shopPromotionPresentation(type)
}

async function loadPromotions(): Promise<void> {
  if (promotionEnabled.value !== true) {
    promotions.value = []
    return
  }
  const params = shopParams.value
  const paramsKey = shopParamsIdentity(params)
  const requestID = ++promotionsRequestID
  promotions.value = []
  if (!params) return

  try {
    const response = await publicApi.get<ShopPromotionsResponse>('/api/shop/promotions', {
      params,
      timeout: 15000,
    })
    if (requestID !== promotionsRequestID || paramsKey !== shopParamsKey.value) return
    promotions.value = Array.isArray(response.data.promotions) ? response.data.promotions : []
  } catch {
    if (requestID === promotionsRequestID && paramsKey === shopParamsKey.value) promotions.value = []
  }
}

async function loadProducts(): Promise<void> {
  const params = shopParams.value
  const paramsKey = shopParamsIdentity(params)
  const requestID = ++productsRequestID
  loadingProducts.value = true
  productsError.value = ''
  products.value = []
  checkoutAvailable.value = false
  promotionEnabled.value = null

  if (!params) {
    loadingProducts.value = false
    productsError.value = '缺少商城参数'
    return
  }

  try {
    const response = await publicApi.get<ShopProductsResponse>('/api/shop/products', {
      params,
      timeout: 15000,
      headers: { 'Cache-Control': 'no-store' },
    })
    if (requestID !== productsRequestID || paramsKey !== shopParamsKey.value) return
    products.value = Array.isArray(response.data.products) ? response.data.products : []
    checkoutAvailable.value = response.data.checkout_available === true
    // Promotion state is a server-controlled security boundary. Missing or
    // malformed fields must fail closed instead of enabling promotion UI.
    promotionEnabled.value = response.data.promotion_enabled === true
  } catch {
    if (requestID === productsRequestID && paramsKey === shopParamsKey.value) productsError.value = '商品列表暂时不可用，请稍后重试'
  } finally {
    if (requestID === productsRequestID && paramsKey === shopParamsKey.value) loadingProducts.value = false
  }
}

function isProductCheckoutAvailable(product: ShopProduct): boolean {
  return checkoutAvailable.value && product.checkout_available !== false
}

function openCheckout(product: ShopProduct): void {
  const params = shopParams.value
  if (!params || !isProductCheckoutAvailable(product)) return
  const query: Record<string, string> = { product_id: product.id }
  if (params.shop_key) query.shop_key = params.shop_key
  if (params.app_id) query.app_id = params.app_id
  if (productTypeFilter.value !== 'all') query.filter = productTypeFilter.value
  if (inlineCheckout.value) {
    freezeProductGrid()
    router.push({ path: route.path, query }).catch(() => undefined)
    return
  }
  router.push({ path: '/shop/checkout', query }).catch(() => undefined)
}

function updateViewportWidth(): void {
  viewportWidth.value = window.innerWidth
  viewportHeight.value = window.innerHeight
}

function freezeProductGrid(): void {
  if (!wideDesktopLayout.value || productGridFrozen.value) return
  const grid = document.querySelector<HTMLElement>('[data-testid="shop-products-grid"]')
  const card = grid?.querySelector<HTMLElement>('[data-testid="shop-product-card"]')
  if (!grid || !card) return

  const gridStyle = getComputedStyle(grid)
  const columns = gridStyle.gridTemplateColumns.split(' ').filter(Boolean).length
  const rows = gridStyle.gridTemplateRows.split(' ').filter(Boolean).length
  const cardRect = card.getBoundingClientRect()
  if (columns === 0 || rows === 0 || cardRect.width === 0 || cardRect.height === 0) return

  frozenProductGridStyle.value = {
    '--shop-product-grid-frozen-columns': String(columns),
    '--shop-product-grid-frozen-rows': String(rows),
    '--shop-product-grid-frozen-card-width': `${cardRect.width}px`,
    '--shop-product-grid-frozen-card-height': `${cardRect.height}px`,
  }
  inlineProductCardHeight.value = `${cardRect.height}px`
  productGridFrozen.value = true
}

function releaseProductGrid(): void {
  productGridFrozen.value = false
  frozenProductGridStyle.value = {}
  if (!compactProductGrid.value) inlineProductCardHeight.value = ''
}

onMounted(() => {
  window.addEventListener('resize', updateViewportWidth)
})
onBeforeUnmount(() => window.removeEventListener('resize', updateViewportWidth))

function handleCheckoutAfterEnter(): void {
  compactProductGrid.value = wideDesktopLayout.value
  releaseProductGrid()
  if (!compactDesktopLayout.value) return

  const checkout = document.querySelector<HTMLElement>('[data-testid="shop-checkout-card"]')
  const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  checkout?.scrollIntoView({ behavior: reducedMotion ? 'auto' : 'smooth', block: 'start' })
}

function handleCheckoutAfterLeave(): void {
  compactProductGrid.value = false
  releaseProductGrid()
}

watch(inlineCheckoutOpen, (open, wasOpen) => {
  if (!open && wasOpen) freezeProductGrid()
})

watch([hasProducts, inlineCheckoutOpen, compactProductGrid], ([productsReady, checkoutOpen, compact]) => {
  if (productsReady && checkoutOpen && !compact) freezeProductGrid()
}, { immediate: true, flush: 'post' })

watch(shopParamsKey, () => {
  loadProducts().catch(() => undefined)
  loadAnnouncement().catch(() => undefined)
}, { immediate: true })

watch(promotionEnabled, enabled => {
  promotionsRequestID += 1
  if (enabled === true) {
    loadPromotions().catch(() => undefined)
    return
  }
  promotions.value = []
})

watch(() => readRouteValue(route.query.filter), value => {
  productTypeFilter.value = isProductTypeFilter(value) ? value : 'all'
}, { immediate: true })
</script>

<template>
  <ShopShell content-class="flex-col py-4">
    <template #default="{ surfaceStyle }">
      <div :class="{ 'shop-main-layout--checkout-open': inlineCheckoutOpen, 'shop-main-layout--compact': compactDesktopLayout }" class="shop-main-layout mx-auto flex min-h-0 w-full max-w-[1320px] flex-1 gap-4 px-4">
        <div class="shop-storefront-column flex min-w-0 min-h-0 flex-1 flex-col gap-4">
          <div data-testid="shop-card-top" :style="surfaceStyle" class="app-shell-panel flex min-h-0 flex-[3] flex-col overflow-hidden rounded-lg border border-border">
            <div data-testid="shop-card-top-header" class="flex h-10 shrink-0 items-center justify-between border-b border-border px-3">
              <div class="flex min-w-0 items-center text-sm font-bold tracking-tight text-foreground">
                <Megaphone class="mr-2 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                <span class="truncate">公告</span>
              </div>
            </div>
            <div data-testid="shop-card-top-body" class="flex min-h-0 flex-1 flex-col overflow-hidden">
              <div v-if="announcementVisible" data-testid="shop-announcement-content" class="custom-scrollbar min-h-0 flex-1 overflow-y-auto p-3">
                <h3 v-if="announcement?.title" data-testid="shop-announcement-title" class="mb-1.5 truncate text-sm font-bold text-foreground">{{ announcement.title }}</h3>
                <div v-if="announcementHasContent" data-testid="shop-announcement-body" class="shop-announcement-rich-content overflow-x-auto whitespace-nowrap text-sm leading-relaxed text-muted-foreground" v-html="announcementContentHTML" />
                <div
                  v-if="announcementContactImage || announcementContactHref"
                  data-testid="shop-announcement-contact"
                  class="mt-2 flex flex-wrap items-center gap-2"
                  :class="{ 'justify-center': !announcementHasContent && !announcement?.title }"
                >
                  <img
                    v-if="announcementContactImage"
                    :src="announcementContactImage"
                    :alt="announcementContactLabel"
                    data-testid="shop-announcement-contact-image"
                    class="h-24 w-24 rounded-md border border-border/60 bg-muted/10 object-contain p-1"
                    loading="lazy"
                  >
                  <Button
                    v-else-if="announcementContactHref"
                    variant="outline"
                    size="sm"
                    class="h-8 text-xs"
                    data-testid="shop-announcement-contact-button"
                    @click="openAnnouncementContact"
                  >
                    <Headset class="mr-1.5 h-3.5 w-3.5" aria-hidden="true" />
                    {{ announcementContactLabel }}
                  </Button>
                </div>
              </div>
              <div v-else class="flex min-h-0 flex-1 items-center justify-center">
                <ListLoadingState v-if="announcementLoading" data-testid="shop-announcement-loading" message="加载公告中..." />
                <ListEmptyState v-else data-testid="shop-announcement-empty" :icon="Megaphone" message="暂无公告" compact />
              </div>
            </div>
          </div>
          <div data-testid="shop-card-bottom" :style="surfaceStyle" :class="{ 'shop-card-bottom--checkout-open': inlineCheckoutOpen }" class="app-shell-panel flex min-h-0 flex-[7] flex-col overflow-hidden rounded-lg border border-border">
            <div data-testid="shop-card-bottom-header" class="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-border px-3">
              <div class="flex min-w-0 items-center gap-2">
                <div class="flex shrink-0 items-center text-sm font-bold tracking-tight text-foreground">
                  <ShoppingCart class="mr-2 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                  <span>商品</span>
                </div>
                <FilterTabs
                  v-model="productTypeFilter"
                  :options="productTypeOptions"
                  ariaLabel="商品类型"
                  test-id="shop-product-type-tabs"
                  option-test-id-prefix="shop-product-type"
                  class="min-w-0"
                  list-class="hexlm-filter-tabs-list--shop h-7 max-w-full overflow-x-auto rounded-md p-0.5"
                  trigger-class="h-6 shrink-0 px-2 py-0 text-[11px]"
                />
              </div>
              <div class="flex min-w-0 flex-1 items-center justify-end gap-2">
                <div v-if="visiblePromotions.length" data-testid="shop-promotions" class="shop-promotion-strip custom-scrollbar min-w-0 max-w-full overflow-x-auto overflow-y-hidden">
                  <HoverTooltip
                    v-for="promotion in visiblePromotions"
                    :key="promotion.id"
                    :content="shopPromotionDescription(promotion)"
                  >
                    <span
                      data-testid="shop-promotion"
                      :class="[promotionPresentation(promotion.type).surfaceClass, promotionPresentation(promotion.type).colorClass, { 'shop-product-promotion--compact': inlineCheckoutOpen }]"
                      class="shop-product-promotion shrink-0"
                    >
                      <component :is="promotionPresentation(promotion.type).icon" class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                      <span class="shop-product-promotion-text">{{ shopPromotionDescription(promotion) }}</span>
                    </span>
                  </HoverTooltip>
                </div>
                <span v-if="!loadingProducts && !productsError && !checkoutAvailable" data-testid="shop-checkout-unavailable" class="hidden shrink-0 text-xs text-muted-foreground md:block">商城购买功能暂未开放</span>
              </div>
            </div>
            <div data-testid="shop-card-bottom-body" class="flex min-h-0 flex-1 items-center justify-center">
              <ListLoadingState v-if="loadingProducts" data-testid="shop-products-loading" />
              <ListErrorState v-else-if="productsError" data-testid="shop-products-error" embedded title="商品列表暂时不可用" :message="productsError" @retry="loadProducts" />
              <Transition v-else-if="hasProducts" name="shop-product-grid-reflow" mode="out-in">
                <TransitionGroup :key="compactProductGrid ? 'inline' : 'full'" name="shop-product-card" tag="div" data-testid="shop-products-grid" :style="activeProductGridStyle" :class="{ 'shop-products-grid--inline': compactProductGrid, 'shop-products-grid--frozen': productGridFrozen, 'shop-products-grid--portrait-scroll': portraitCheckoutProductScroll, 'shop-products-grid--portrait-gutter': portraitProductGutter }" class="custom-scrollbar shop-products-grid grid h-full min-h-0 w-full gap-3 overflow-y-auto p-3 sm:grid-cols-2 lg:grid-cols-4">
                  <article
                    v-for="product in visibleProducts"
                    :key="product.id"
                    data-testid="shop-product-card"
                    :data-selected="product.id === selectedProductID || undefined"
                    :aria-current="product.id === selectedProductID ? 'true' : undefined"
                    class="group relative flex min-h-0 min-w-0 overflow-hidden rounded-xl border border-border/70 bg-background/40 shadow-sm transition-colors hover:border-primary/40"
                  >
                    <div data-testid="shop-product-visual" :data-product-visual-theme="productVisualTheme(product).id" :style="productVisualStyle(product)" class="shop-product-visual relative flex w-[36%] shrink-0 items-center justify-center">
                      <div class="absolute left-1/2 top-4 h-2 w-10 -translate-x-1/2 rounded-full bg-current opacity-25" aria-hidden="true" />
                      <component :is="productVisualIcon(product.type)" class="h-14 w-14 opacity-80 sm:h-16 sm:w-16" aria-hidden="true" />
                      <span class="absolute inset-x-2 bottom-3 truncate text-center text-[10px] font-semibold opacity-80">{{ productVisualTheme(product).label }}</span>
                    </div>
                    <div class="flex min-w-0 flex-1 flex-col justify-between p-3 sm:p-4">
                      <div class="min-w-0">
                        <div class="flex min-w-0 items-start justify-between gap-2">
                          <h3 data-testid="shop-product-name" class="min-w-0 flex-1 line-clamp-2 text-sm font-bold leading-5 text-foreground sm:text-base">{{ product.name }}</h3>
                        </div>
                        <p class="mt-1 line-clamp-2 text-xs leading-4 text-muted-foreground">{{ product.description || '未填写商品说明' }}</p>
                      </div>
                      <div class="mt-3 min-w-0">
                        <div class="flex min-w-0 items-baseline gap-2">
                          <span data-testid="shop-product-price" class="truncate text-lg font-semibold tabular-nums text-primary">{{ formatMoney(product.price) }}</span>
                          <span v-if="(product.original_price ?? 0) > product.price" class="truncate text-xs tabular-nums text-muted-foreground line-through">{{ formatMoney(product.original_price ?? 0) }}</span>
                        </div>
                        <div class="mt-2 flex min-w-0 items-center justify-between gap-2 text-[11px] text-muted-foreground">
                          <span class="flex min-w-0 items-center gap-1 truncate"><ShoppingCart class="h-3 w-3 shrink-0" aria-hidden="true" />{{ product.sold ?? 0 }} 已售</span>
                          <span class="shrink-0 truncate">{{ product.type === 'unbind' ? `${product.unbind_quota || 0}次换绑` : product.is_permanent ? '永久' : product.is_unlimited_points ? '无上' : product.time_value ? formatTime(product.time_value, '-') : product.points_value ? `${product.points_value}点` : '暂无权益' }}</span>
                        </div>
                        <Button data-testid="shop-product-buy" class="shop-product-buy mt-3 h-8 w-full text-xs" size="sm" :disabled="!isProductCheckoutAvailable(product)" @click="openCheckout(product)">
                          <ShoppingCart class="mr-1.5 h-3.5 w-3.5" aria-hidden="true" />
                          {{ isProductCheckoutAvailable(product) ? '立即购买' : '暂未开放' }}
                        </Button>
                      </div>
                    </div>
                    <div v-if="product.id === selectedProductID" data-testid="shop-product-current-overlay" class="pointer-events-none absolute inset-0 z-10 bg-background/55 backdrop-blur-[1px]" />
                  </article>
                </TransitionGroup>
              </Transition>
              <ListEmptyState v-else data-testid="shop-products-empty" :icon="ShoppingCart" message="暂无商品" compact />
            </div>
          </div>
        </div>
        <Transition appear name="shop-checkout-slide" @after-enter="handleCheckoutAfterEnter" @after-leave="handleCheckoutAfterLeave">
          <ShopCheckoutCard v-if="inlineCheckout && selectedProductID" :promotions="promotions" embedded :style="surfaceStyle" class="shop-inline-checkout" />
        </Transition>
      </div>
    </template>
  </ShopShell>
</template>

<style scoped>
.shop-announcement-rich-content :deep(p) {
  margin: 0 0 0.5rem;
}

.shop-announcement-rich-content :deep(p:last-child) {
  margin-bottom: 0;
}

.shop-announcement-rich-content :deep(ul),
.shop-announcement-rich-content :deep(ol) {
  margin: 0.35rem 0;
  padding-left: 1.25rem;
}

.shop-announcement-rich-content :deep(a) {
  color: hsl(var(--primary));
  text-decoration: underline;
  text-underline-offset: 2px;
}

.shop-product-visual {
  background: var(--shop-product-visual-background);
  border-right: 1px var(--shop-product-visual-border-style) var(--shop-product-visual-border);
  color: var(--shop-product-visual-foreground);
}

.shop-product-promotion {
  display: inline-flex;
  max-width: min(58%, 10rem);
  height: 1.75rem;
  align-items: center;
  gap: 0.3rem;
  overflow: hidden;
  border: 1px solid;
  border-radius: 0.375rem;
  padding: 0 0.45rem;
  font-size: 0.625rem;
  font-weight: 600;
  line-height: 1;
  transition: max-width 180ms ease, padding 180ms ease;
}

.shop-promotion-strip {
  display: flex;
  width: max-content;
  max-width: 100%;
  height: 1.75rem;
  align-items: center;
  gap: 0.5rem;
  align-self: center;
  scrollbar-width: none;
}

.shop-promotion-strip::-webkit-scrollbar {
  width: 0;
  height: 0;
}

.shop-promotion-strip .shop-product-promotion:not(.shop-product-promotion--compact) {
  max-width: 14rem;
}

.shop-product-promotion-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.shop-product-promotion--compact {
  width: 1.75rem;
  min-width: 1.75rem;
  max-width: 1.75rem;
  padding: 0;
  justify-content: center;
}

.shop-product-promotion--compact .shop-product-promotion-text {
  display: none;
}

.shop-inline-checkout {
  /* Keep two checkout-mode product columns the same width as four storefront columns. */
  flex: 0 0 calc(50% - 1.375rem);
  min-width: 360px;
  min-height: 0;
  overflow: hidden;
  border-radius: 0.5rem;
  background: hsl(var(--background) / 0.95);
}

.shop-checkout-slide-enter-active {
  transition:
    flex-basis 400ms cubic-bezier(0.32, 0.72, 0, 1),
    transform 400ms cubic-bezier(0.32, 0.72, 0, 1),
    opacity 220ms ease;
  will-change: flex-basis, transform, opacity;
}

.shop-checkout-slide-leave-active {
  transition:
    flex-basis 320ms cubic-bezier(0.4, 0, 1, 1),
    opacity 180ms ease;
  will-change: flex-basis, opacity;
}

.shop-checkout-slide-enter-from {
  flex-basis: 0;
  min-width: 0;
  opacity: 0;
  transform: translate3d(0.75rem, 0, 0);
}

.shop-checkout-slide-leave-to {
  flex-basis: 0;
  min-width: 0;
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .shop-checkout-slide-enter-active,
  .shop-checkout-slide-leave-active,
  .shop-product-card-move,
  .shop-product-grid-reflow-enter-active,
  .shop-product-grid-reflow-leave-active {
    transition: none;
  }
}

@media (max-width: 639px) {
  .shop-products-grid { grid-auto-rows: 10rem; }

  .shop-product-buy { margin-top: 0.5rem; }
}

@media (min-width: 640px) and (orientation: portrait) {
  .shop-main-layout--checkout-open {
    --shop-portrait-checkout-height: min(56dvh, 34rem);
  }

  [data-testid='shop-card-top'] {
    flex: 2;
  }

  [data-testid='shop-card-bottom'] {
    flex: 8;
  }

  .shop-main-layout--checkout-open [data-testid='shop-card-top'] {
    flex: 0 0 calc(20% - 0.2rem);
  }

  .shop-card-bottom--checkout-open {
    flex: 0 0 calc(80% - var(--shop-portrait-checkout-height) - 1.8rem);
  }

  .shop-products-grid {
    grid-auto-rows: 12rem;
    align-content: start;
  }

  .shop-products-grid.shop-products-grid--portrait-gutter,
  .shop-products-grid.shop-products-grid--portrait-scroll {
    scrollbar-gutter: stable both-edges;
  }
}

.shop-products-grid {
  overflow-x: hidden;
}

.shop-product-card-move {
  transition: transform 360ms cubic-bezier(0.32, 0.72, 0, 1);
  will-change: transform;
}

.shop-product-grid-reflow-enter-active,
.shop-product-grid-reflow-leave-active {
  transition: opacity 160ms ease, transform 160ms ease;
}

.shop-product-grid-reflow-enter-from,
.shop-product-grid-reflow-leave-to {
  opacity: 0;
  transform: translate3d(0, 0.25rem, 0);
}

@media (min-width: 640px) and (max-width: 1278px) and (orientation: landscape) {
  .shop-main-layout--compact {
    flex: 0 0 auto;
    flex-direction: column;
    min-height: min-content;
  }

  .shop-main-layout--compact .shop-storefront-column {
    flex: 0 0 auto;
    width: 100%;
  }

  .shop-main-layout--compact [data-testid='shop-card-top'] {
    flex: 0 0 clamp(8.5rem, 20dvh, 12rem);
  }

  .shop-main-layout--compact [data-testid='shop-card-bottom'],
  .shop-main-layout--compact [data-testid='shop-card-bottom-body'] {
    flex: 0 0 auto;
  }

  .shop-main-layout--compact .shop-products-grid {
    height: auto;
    grid-template-rows: none;
    grid-auto-rows: minmax(10rem, max-content);
    align-content: start;
  }

  .shop-main-layout--compact .shop-inline-checkout {
    display: block;
    width: 100%;
    min-width: 0;
    height: auto;
    flex: 0 0 auto;
  }

  .shop-main-layout--compact .shop-checkout-slide-enter-active,
  .shop-main-layout--compact .shop-checkout-slide-leave-active {
    transition: transform 320ms cubic-bezier(0.32, 0.72, 0, 1), opacity 180ms ease;
  }

  .shop-main-layout--compact .shop-checkout-slide-enter-from,
  .shop-main-layout--compact .shop-checkout-slide-leave-to {
    min-width: 0;
    flex-basis: auto;
    opacity: 0;
    transform: translate3d(0, 1rem, 0);
  }
}

@media (max-width: 639px) {
  .shop-inline-checkout { display: none; }
}

@media (min-width: 640px) and (orientation: portrait) {
  .shop-inline-checkout {
    display: block;
    position: fixed;
    z-index: 30;
    right: 1rem;
    bottom: 1rem;
    left: 1rem;
    width: auto;
    min-width: 0;
    height: var(--shop-portrait-checkout-height, min(56dvh, 34rem));
    flex: none;
    box-shadow: 0 -1rem 3rem hsl(var(--background) / 0.35);
  }

  .shop-checkout-slide-enter-active,
  .shop-checkout-slide-leave-active {
    transition: transform 400ms cubic-bezier(0.32, 0.72, 0, 1), opacity 220ms ease;
  }

  .shop-checkout-slide-enter-from,
  .shop-checkout-slide-leave-to {
    min-width: 0;
    flex-basis: auto;
    opacity: 0;
    transform: translate3d(0, calc(100% + 1rem), 0);
  }
}

@media (min-width: 1024px) {
  .shop-products-grid {
    grid-template-rows: repeat(var(--shop-product-grid-rows), minmax(0, 1fr));
    grid-auto-rows: 10rem;
  }
}

@media (min-width: 1279px) and (orientation: landscape) {
  .shop-products-grid.shop-products-grid--frozen {
    grid-template-columns: repeat(var(--shop-product-grid-frozen-columns), var(--shop-product-grid-frozen-card-width)) !important;
    grid-template-rows: repeat(var(--shop-product-grid-frozen-rows), var(--shop-product-grid-frozen-card-height)) !important;
    grid-auto-rows: var(--shop-product-grid-frozen-card-height) !important;
    align-content: start !important;
    justify-content: start !important;
  }

  .shop-products-grid.shop-products-grid--inline {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    grid-template-rows: none;
    grid-auto-rows: var(--shop-product-grid-inline-card-height, minmax(10rem, max-content));
    align-content: start;
  }
}

@media (min-width: 1024px) and (orientation: portrait) {
  .shop-products-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    grid-template-rows: none;
  }
}
</style>
