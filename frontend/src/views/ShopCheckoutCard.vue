/******************************************************************************
 *  File: frontend/src/views/ShopCheckoutCard.vue
 *  Description: Vue component ShopCheckoutCard for ShopCheckoutCard, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-16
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
import { AlertCircle, ArrowLeft, Eye, EyeOff, Loader2, Minus, Plus, ShoppingCart, Tag } from 'lucide-vue-next'
import { useRoute } from 'vue-router'
import { Button, TooltipButton } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import ListLoadingState from '@/components/ListLoadingState.vue'
import { productVisualIcon, productVisualStyle } from '@/components/shop/shopProductVisuals'
import { shopPromotionPresentation } from '@/components/shop/shopPromotionPresentation'
import { useShopCheckoutFlow } from '@/composables/useShopCheckoutFlow'
import { publicApi } from '@/lib/axios'
import { formatMoney } from '@/utils/formatters'
import type { ShopPromotion, ShopPromotionsResponse } from '@/types'
import HoverTooltip from '@/components/HoverTooltip.vue'

const props = withDefaults(defineProps<{ embedded?: boolean; promotions?: ShopPromotion[] }>(), { embedded: false })
const emit = defineEmits<{ close: [] }>()
const route = useRoute()

const {
  channelID,
  channels,
  channelsError,
  challenge,
  challengeAnswer,
  challengeLoading,
  checkoutDisplayAmount,
  email,
  error,
  isCheckoutAvailable,
  loadingChannels,
  loadingProduct,
  maxQuantity,
  password,
  product,
  productError,
  promotionEnabled,
  quantity,
  promotionCode,
  promotionError,
  promotionLoading,
	  promotionQuoteState,
	  promotionAmountTransitionKey,
  promotionAmountDiscounted,
  refreshChallenge,
  refreshChannelsForQuantity,
  returnToShop,
  setQuantity,
  showPassword,
  submit,
  submitting,
  updatePromotionCode,
  updateQueryPassword,
  verifyChallenge,
} = useShopCheckoutFlow()

const loadedPromotions = ref<ShopPromotion[]>([])
const promotions = computed(() => props.promotions ?? loadedPromotions.value)
const currentPromotion = computed(() => {
  if (promotionEnabled.value !== true) return undefined
  const promotionID = product.value?.promotion_id?.trim()
  if (!promotionID) return undefined
  return promotions.value.find(promotion => promotion.id === promotionID)
})
const currentPromotionDiscount = computed(() => {
  const promotion = currentPromotion.value
  const discountValue = promotion?.discount_value
  if (!promotion || typeof discountValue !== 'number' || !Number.isFinite(discountValue) || discountValue <= 0) return ''

  const formattedValue = String(Number(discountValue.toFixed(2)))
  return promotion.discount_type === 'percent' ? `-${formattedValue}%` : `-${formattedValue}¥`
})

function readRouteValue(value: unknown): string {
  if (typeof value === 'string') return value
  if (Array.isArray(value) && typeof value[0] === 'string') return value[0]
  return ''
}

async function loadPromotions(): Promise<void> {
  if (props.promotions) return
  const params = {
    ...(readRouteValue(route.params.shopKey) || readRouteValue(route.query.shop_key)
      ? { shop_key: readRouteValue(route.params.shopKey) || readRouteValue(route.query.shop_key) }
      : {}),
    ...(readRouteValue(route.query.app_id) ? { app_id: readRouteValue(route.query.app_id) } : {}),
  }
  if (!params.shop_key && !params.app_id) return
  try {
    const response = await publicApi.get<ShopPromotionsResponse>('/api/shop/promotions', { params, timeout: 15000 })
    loadedPromotions.value = Array.isArray(response.data.promotions) ? response.data.promotions : []
  } catch {
    loadedPromotions.value = []
  }
}

watch(promotionEnabled, enabled => {
  if (enabled === true) {
    void loadPromotions()
    return
  }
  loadedPromotions.value = []
})

function closeCard(): void {
  emit('close')
  returnToShop()
}
</script>

<template>
  <section
    data-testid="shop-checkout-card"
    :class="embedded ? 'shop-checkout-card shop-checkout-card--embedded' : 'shop-checkout-card'"
  >
    <div class="app-shell-panel flex h-full min-h-0 flex-col overflow-hidden rounded-lg border border-border">
      <header data-testid="shop-checkout-header" class="flex h-10 shrink-0 items-center justify-between gap-3 border-b border-border px-3">
        <div class="flex min-w-0 items-center gap-2">
          <ShoppingCart class="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
          <h2 class="truncate text-sm font-semibold text-foreground">确认订单</h2>
        </div>
        <TooltipButton label="返回商城" variant="ghost" size="icon" class="h-8 w-8 shrink-0" type="button" @click="closeCard">
          <ArrowLeft class="shop-checkout-dismiss-icon h-4 w-4" />
        </TooltipButton>
      </header>

      <div class="custom-scrollbar min-h-0 flex-1 overflow-y-auto p-3 sm:p-4">
        <ListLoadingState v-if="loadingProduct && !product" data-testid="shop-checkout-loading" class="min-h-[220px]" />

        <div v-else-if="!product" class="flex min-h-[220px] flex-col items-center justify-center text-center">
          <AlertCircle class="mb-3 h-9 w-9 text-muted-foreground" />
          <h3 class="text-base font-semibold">暂时无法继续结算</h3>
          <p data-testid="shop-checkout-product-error" class="mt-2 text-sm text-muted-foreground">{{ productError || '商品信息不可用，请返回商城重新选择。' }}</p>
          <Button class="mt-4" variant="outline" @click="closeCard">返回商城</Button>
        </div>

        <form v-else data-testid="shop-checkout-form" class="min-w-0" novalidate @submit.prevent="submit">
          <div data-testid="shop-checkout-summary" class="shop-checkout-summary min-w-0 pb-2">
            <div class="shop-checkout-total-row min-w-0">
              <div class="shop-checkout-total-actions">
                <HoverTooltip v-if="currentPromotion" :content="shopPromotionPresentation(currentPromotion.type).label">
                  <output
                    data-testid="shop-checkout-promotion-applied"
                    class="shop-checkout-promotion-applied"
                    :class="[shopPromotionPresentation(currentPromotion.type).surfaceClass, shopPromotionPresentation(currentPromotion.type).colorClass]"
                    aria-live="polite"
                  >
                    <component :is="shopPromotionPresentation(currentPromotion.type).icon" class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                    <span class="min-w-0 truncate">{{ shopPromotionPresentation(currentPromotion.type).label }}</span>
                  </output>
                </HoverTooltip>
                <div class="shop-checkout-total-field">
                  <span class="shop-checkout-currency-label">CNY</span>
                  <p data-testid="shop-checkout-total" class="shop-checkout-total relative h-7 w-full overflow-hidden text-center text-lg font-semibold tabular-nums" :class="promotionAmountDiscounted ? 'text-orange-500' : 'text-primary'" aria-live="polite">
                    <Transition name="shop-total-roll">
                      <span :key="promotionAmountTransitionKey" class="absolute inset-x-0 block">{{ formatMoney(checkoutDisplayAmount ?? product.price, '') }}</span>
                    </Transition>
                  </p>
                </div>
              </div>
            </div>

            <div class="shop-checkout-summary-content grid min-w-0 items-center gap-3">
              <div class="shop-checkout-product-overview min-w-0">
                <div data-testid="shop-checkout-cart-stage" class="shop-checkout-cart-stage" aria-hidden="true">
                  <article data-testid="shop-checkout-cart-product" :style="productVisualStyle(product)" class="shop-checkout-cart-product">
                    <component :is="productVisualIcon(product.type)" class="h-5 w-5 shrink-0 opacity-90" />
                    <span data-testid="shop-checkout-cart-product-name" class="truncate text-[10px] font-semibold leading-3">{{ product.name }}</span>
                  </article>
                  <img data-testid="shop-checkout-cart-illustration" class="shop-checkout-cart-illustration" src="/shop-shopping-cart.svg" alt="" draggable="false" />
                </div>
              </div>
              <div class="min-w-0">
                <div class="flex items-center justify-between gap-2">
                  <Label for="shop-checkout-quantity" class="shrink-0 text-sm font-medium">购买数量</Label>
                  <span class="text-[11px] text-muted-foreground">最多 {{ maxQuantity }} 件</span>
                </div>
                <div class="shop-checkout-quantity-controls mt-2 grid grid-cols-[36px_minmax(72px,1fr)_36px] gap-1.5">
                  <TooltipButton label="减少数量" variant="outline" size="icon" class="h-9 w-9" type="button" :disabled="quantity <= 1" @click="setQuantity(quantity - 1)"><Minus class="h-3.5 w-3.5" /></TooltipButton>
                  <Input id="shop-checkout-quantity" v-model.number="quantity" type="number" min="1" :max="maxQuantity" step="1" class="h-9 text-center tabular-nums" @change="refreshChannelsForQuantity" />
                  <TooltipButton label="增加数量" variant="outline" size="icon" class="h-9 w-9" type="button" :disabled="quantity >= maxQuantity" @click="setQuantity(quantity + 1)"><Plus class="h-3.5 w-3.5" /></TooltipButton>
                </div>
              </div>
            </div>
          </div>

          <section v-if="promotionEnabled === true" class="mt-2 border-t border-border/60 pt-4">
            <div class="flex items-center justify-between gap-3">
              <div class="flex min-w-0 items-center gap-2">
                <Tag class="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                <Label for="shop-checkout-promotion-code">优惠代码</Label>
              </div>
              <p v-if="promotionError" data-testid="shop-checkout-promotion-error" class="min-w-0 max-w-[60%] text-right text-xs leading-4 text-destructive" aria-live="polite">{{ promotionError }}</p>
            </div>
            <div class="mt-2 flex min-w-0 items-center gap-2">
              <div class="relative min-w-0 flex-1">
                <Input id="shop-checkout-promotion-code" :model-value="promotionCode" class="h-9 min-w-0" placeholder="优惠代码若无可不填" autocomplete="off" maxlength="64" @update:model-value="updatePromotionCode" @keydown.enter.prevent />
                <span v-if="promotionQuoteState !== 'idle'" class="pointer-events-none absolute shop-promotion-progress" :class="`shop-promotion-progress--${promotionQuoteState}`" aria-hidden="true" />
              </div>
              <div
                v-if="currentPromotionDiscount"
                data-testid="shop-checkout-promotion-discount"
                class="flex h-9 min-w-[4.5rem] shrink-0 items-center justify-center rounded-md border border-orange-500/40 bg-orange-500/10 px-2 text-sm font-semibold tabular-nums text-orange-500"
              >
                {{ currentPromotionDiscount }}
              </div>
            </div>
          </section>

          <section class="mt-4 border-t border-border/60 pt-4">
            <h3 class="text-sm font-semibold text-foreground">订单联系信息</h3>
            <div class="shop-checkout-contact-fields mt-3 flex flex-col gap-3">
              <div class="space-y-1.5">
                <Label for="shop-checkout-email">邮箱地址</Label>
                <Input id="shop-checkout-email" v-model="email" class="h-9" type="email" autocomplete="email" placeholder="请输入您的邮箱地址" />
              </div>
              <div class="space-y-1.5">
                <Label for="shop-checkout-password">查询密码</Label>
                <div class="relative">
                  <Input id="shop-checkout-password" :model-value="password" class="h-9 pr-10" :type="showPassword ? 'text' : 'password'" autocomplete="new-password" placeholder="设置查询订单的密码" @update:model-value="updateQueryPassword" />
                  <TooltipButton :label="showPassword ? '隐藏查询密码' : '显示查询密码'" variant="ghost" size="icon" class="absolute right-0 top-0 h-9 w-10" type="button" @click="showPassword = !showPassword"><EyeOff v-if="showPassword" class="h-4 w-4" /><Eye v-else class="h-4 w-4" /></TooltipButton>
                </div>
              </div>
            </div>
          </section>

          <section class="mt-4 border-t border-border/60 pt-4">
            <div class="flex items-center justify-between gap-2">
              <Label for="shop-checkout-channel">支付方式</Label>
              <Button v-if="channelsError" type="button" variant="ghost" size="sm" class="h-7 px-1.5 text-xs" :disabled="loadingChannels" @click="refreshChannelsForQuantity">重试</Button>
            </div>
            <div class="shop-checkout-payment-actions mt-2 flex min-w-0 items-stretch gap-2">
              <div class="min-w-0 flex-1">
                <Select id="shop-checkout-channel" v-model="channelID" :disabled="loadingChannels || channels.length === 0">
                  <SelectTrigger id="shop-checkout-channel-trigger" class="h-10 w-full"><SelectValue :placeholder="loadingChannels ? '正在加载支付方式...' : '请选择支付方式'" /></SelectTrigger>
                  <SelectContent><SelectItem v-for="channel in channels" :key="channel.id" :value="channel.id">{{ channel.name }}</SelectItem></SelectContent>
                </Select>
              </div>
              <Button type="submit" data-testid="shop-checkout-submit" class="h-10 shrink-0 px-3" :disabled="submitting || promotionLoading || loadingChannels || channels.length === 0 || !isCheckoutAvailable">
                <Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />
                {{ submitting ? '提交中...' : '提交订单' }}
              </Button>
            </div>
            <p v-if="channelsError" data-testid="shop-checkout-channels-error" class="mt-2 text-xs text-destructive" aria-live="polite">{{ channelsError }}</p>
          </section>

          <section v-if="challenge" data-testid="shop-checkout-challenge" class="mt-4 border-t border-border/60 pt-4" aria-live="polite">
            <div class="flex items-center justify-between gap-2"><Label for="shop-checkout-challenge-answer">图形验证码</Label><Button type="button" variant="ghost" size="sm" class="h-7 px-1.5 text-xs" :disabled="challengeLoading" @click="refreshChallenge">刷新</Button></div>
            <img :src="challenge.image" alt="图形验证码" class="mt-2 h-11 w-36 rounded border border-border bg-background object-contain" />
            <Input id="shop-checkout-challenge-answer" v-model="challengeAnswer" class="mt-2 h-10" autocomplete="off" maxlength="8" placeholder="输入图中字符" />
            <Button type="button" class="mt-2 h-10 w-full" :disabled="challengeLoading" @click="verifyChallenge"><Loader2 v-if="challengeLoading" class="mr-2 h-4 w-4 animate-spin" />验证并继续</Button>
          </section>

          <p v-if="error" data-testid="shop-checkout-error" class="mt-4 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2 text-xs text-destructive" role="alert">{{ error }}</p>
          <p v-if="productError" data-testid="shop-checkout-product-warning" class="mt-4 rounded-md border border-border/60 bg-muted/20 px-3 py-2 text-xs text-muted-foreground" aria-live="polite">{{ productError }}</p>

        </form>
      </div>
    </div>
  </section>
</template>

<style scoped>
@font-face {
  font-family: 'DSEG7 Classic Mini';
  src: url('/fonts/DSEG7ClassicMini-Regular.woff2') format('woff2');
  font-display: block;
}

.shop-checkout-card {
  min-width: 0;
}

.shop-checkout-card--embedded {
  height: 100%;
}

.shop-checkout-card .custom-scrollbar {
  scrollbar-gutter: stable both-edges;
}

.shop-checkout-product-overview {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 0.75rem;
}

.shop-checkout-total-row {
  display: grid;
  min-height: 3rem;
  grid-template-columns: 11.5rem minmax(0, 1fr);
  align-items: end;
}

.shop-checkout-total-actions {
  grid-column: 2;
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 0.5rem;
  transform: translateY(-0.5rem);
}

.shop-checkout-promotion-applied {
  display: flex;
  min-width: 0;
  max-width: min(14rem, 52%);
  height: 2.25rem;
  flex: 0 0 auto;
  align-items: center;
  gap: 0.375rem;
  overflow: hidden;
  border: 1px solid;
  border-radius: 0.375rem;
  padding: 0 0.625rem;
  font-size: 0.75rem;
  font-weight: 600;
  line-height: 1;
}

.shop-checkout-currency-label {
  position: absolute;
  z-index: 1;
  top: 50%;
  left: 0.5rem;
  color: hsl(var(--muted-foreground));
  font-family: var(--theme-font-family, var(--appearance-font-family, sans-serif));
  font-size: 0.75rem;
  font-weight: 600;
  line-height: 1;
  transform: translateY(-50%);
}

.shop-checkout-total-field {
  position: relative;
  display: flex;
  min-width: 0;
  width: 100%;
  flex: 1 1 auto;
  height: 2.25rem;
  align-items: center;
  justify-self: stretch;
  border: 1px solid hsl(var(--input));
  border-radius: 0.375rem;
  background: hsl(var(--background) / 0.7);
  padding: 0 0.5rem;
}

.shop-checkout-total {
  font-family: 'DSEG7 Classic Mini', var(--theme-font-family, var(--appearance-font-family, sans-serif));
  font-weight: 400;
}

@media (min-width: 480px) {
  .shop-checkout-summary-content {
    grid-template-columns: 10.75rem minmax(0, 1fr);
  }
}

@media (min-width: 640px) and (max-aspect-ratio: 1/1) {
  .shop-checkout-contact-fields {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .shop-checkout-dismiss-icon {
    transform: rotate(-90deg);
  }
}

.shop-checkout-cart-stage {
  position: relative;
  margin-top: -3.375rem;
  width: 10.75rem;
  height: 8.25rem;
  flex: 0 0 auto;
}

.shop-checkout-cart-product {
  position: absolute;
  z-index: 1;
  top: 1rem;
  left: 3.25rem;
  display: flex;
  width: 6.5rem;
  height: 4.75rem;
  align-items: center;
  gap: 0.5rem;
  overflow: hidden;
  border: 1px solid var(--shop-product-visual-border);
  border-radius: 0.5rem;
  background: var(--shop-product-visual-background);
  box-shadow: 0 0.75rem 1.25rem hsl(var(--background) / 0.3);
  color: var(--shop-product-visual-foreground);
  padding: 0.625rem;
  transform: rotate(-5deg);
  transform-origin: 50% 100%;
}

.shop-checkout-cart-illustration {
  position: absolute;
  z-index: 2;
  right: -0.25rem;
  bottom: 0;
  width: 11.5rem;
  height: auto;
  pointer-events: none;
  user-select: none;
}

.shop-promotion-progress--pending {
  transform-origin: left;
  background: hsl(var(--primary));
  animation: shop-promotion-progress 1.1s ease-in-out infinite;
}

.shop-promotion-progress {
  right: 1px;
  bottom: 1px;
  left: 1px;
  height: 1px;
  border-radius: 0 0 0.3rem 0.3rem;
}

.shop-promotion-progress--valid {
  background: hsl(var(--primary));
}

.shop-promotion-progress--invalid {
  background: hsl(var(--destructive));
}

.shop-total-roll-enter-active,
.shop-total-roll-leave-active {
  transition: transform 220ms ease, opacity 220ms ease;
}

.shop-total-roll-enter-from {
  transform: translateY(100%);
  opacity: 0;
}

.shop-total-roll-leave-to {
  transform: translateY(-100%);
  opacity: 0;
}

@keyframes shop-promotion-progress {
  0% { transform: scaleX(0); }
  70% { transform: scaleX(1); }
  100% { transform: scaleX(1); }
}

@media (prefers-reduced-motion: reduce) {
  .shop-promotion-progress--pending,
  .shop-total-roll-enter-active,
  .shop-total-roll-leave-active {
    animation: none;
    transition-duration: 0ms;
  }

  .shop-promotion-progress--pending { transform: scaleX(1); }
}

@media (max-width: 479px) {
  .shop-checkout-summary {
    display: grid;
    grid-template-columns: clamp(5rem, 28vw, 7rem) minmax(0, 1fr);
    column-gap: 0.5rem;
    row-gap: 0.5rem;
  }

  .shop-checkout-total-row {
    grid-column: 2;
    grid-row: 1;
    min-height: 2.25rem;
    grid-template-columns: minmax(0, 1fr);
  }

  .shop-checkout-total-field {
    grid-column: 1;
    transform: none;
  }

  .shop-checkout-total-actions {
    grid-column: 1;
    min-width: 0;
    transform: none;
  }

  .shop-checkout-promotion-applied {
    flex: 0 1 auto;
    max-width: 52%;
    padding: 0 0.5rem;
    font-size: 0.6875rem;
  }

  .shop-checkout-summary-content {
    display: contents;
  }

  .shop-checkout-product-overview {
    grid-column: 1;
    grid-row: 1 / span 2;
    align-self: center;
    justify-content: flex-start;
    gap: 0;
  }

  .shop-checkout-summary-content > :last-child {
    grid-column: 2;
    grid-row: 2;
    min-width: 0;
  }

  .shop-checkout-summary-content > :last-child > .flex.items-center.justify-between {
    align-items: center;
    flex-direction: row;
    gap: 0.25rem;
  }

  .shop-checkout-cart-stage {
    margin-top: 0;
    width: clamp(5rem, 28vw, 7rem);
    height: clamp(4rem, 20vw, 5.75rem);
  }

  .shop-checkout-cart-product {
    top: clamp(0.5rem, 2.5vw, 0.75rem);
    left: clamp(1.5rem, 8vw, 2.25rem);
    width: clamp(3.25rem, 17.5vw, 4.5rem);
    height: clamp(2.5rem, 13vw, 3.5rem);
    gap: 0.375rem;
    padding: 0.5rem;
  }

  .shop-checkout-cart-illustration {
    width: clamp(5rem, 28vw, 7rem);
    right: 0;
  }

  .shop-checkout-payment-actions {
    flex-direction: column;
  }

  .shop-checkout-payment-actions > .flex-1,
  .shop-checkout-payment-actions > button {
    width: 100%;
  }
}

@media (max-width: 359px) {
  .shop-checkout-quantity-controls {
    grid-template-columns: 1.75rem minmax(2rem, 1fr) 1.75rem;
    gap: 0.25rem;
  }

  .shop-checkout-quantity-controls > button {
    width: 1.75rem;
    height: 2rem;
  }

  .shop-checkout-quantity-controls > input {
    height: 2rem;
  }
}
</style>
