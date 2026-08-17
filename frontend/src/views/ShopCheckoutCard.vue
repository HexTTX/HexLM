<script setup lang="ts">
import { AlertCircle, ArrowLeft, Eye, EyeOff, Loader2, Minus, Plus, ShoppingCart, Tag } from 'lucide-vue-next'
import { Button, TooltipButton } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import ListLoadingState from '@/components/ListLoadingState.vue'
import { useShopCheckoutFlow } from '@/composables/useShopCheckoutFlow'
import { formatMoney, formatTime } from '@/utils/formatters'
import type { ShopProduct } from '@/types'

withDefaults(defineProps<{ embedded?: boolean }>(), { embedded: false })
const emit = defineEmits<{ close: [] }>()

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
  quantity,
  promotionCode,
  promotionError,
  promotionLoading,
	  promotionQuoteState,
	  promotionAmountTransitionKey,
  requiresPromotionConfirmation,
  refreshChallenge,
  refreshChannelsForQuantity,
  returnToShop,
  setQuantity,
  showPassword,
  submit,
  submitting,
  updatePromotionCode,
  verifyChallenge,
} = useShopCheckoutFlow()

function productBenefit(currentProduct: ShopProduct): string {
  if (currentProduct.type === 'unbind') return `${currentProduct.unbind_quota || 0} 次换绑`
  if (currentProduct.is_permanent) return '永久授权'
  if (currentProduct.is_unlimited_points) return '无上点数'
  if (currentProduct.time_value) return formatTime(currentProduct.time_value, '-')
  if (currentProduct.points_value) return `${currentProduct.points_value} 点`
  return '数字授权卡'
}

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
          <ArrowLeft class="h-4 w-4" />
        </TooltipButton>
      </header>

      <div class="custom-scrollbar min-h-0 flex-1 overflow-y-auto p-4">
        <ListLoadingState v-if="loadingProduct" data-testid="shop-checkout-loading" class="min-h-[220px]" />

        <div v-else-if="!product" class="flex min-h-[220px] flex-col items-center justify-center text-center">
          <AlertCircle class="mb-3 h-9 w-9 text-muted-foreground" />
          <h3 class="text-base font-semibold">暂时无法继续结算</h3>
          <p data-testid="shop-checkout-product-error" class="mt-2 text-sm text-muted-foreground">{{ productError || '商品信息不可用，请返回商城重新选择。' }}</p>
          <Button class="mt-4" variant="outline" @click="closeCard">返回商城</Button>
        </div>

        <form v-else data-testid="shop-checkout-form" class="min-w-0" novalidate @submit.prevent="submit">
          <div data-testid="shop-checkout-summary" class="min-w-0 pb-2">
            <div class="flex min-w-0 items-start justify-between gap-3">
              <p class="text-xs text-muted-foreground">正在购买</p>
              <div class="shrink-0 text-right">
                <p class="text-xs text-muted-foreground">应付</p>
                <p data-testid="shop-checkout-total" class="relative mt-1 h-7 w-[7.5rem] overflow-hidden text-lg font-semibold tabular-nums text-primary" aria-live="polite">
                  <Transition name="shop-total-roll">
                    <span :key="promotionAmountTransitionKey" class="absolute inset-x-0 block">{{ formatMoney(checkoutDisplayAmount ?? product.price) }}</span>
                  </Transition>
                </p>
              </div>
            </div>

            <div class="mt-3 grid min-w-0 items-start gap-3 sm:grid-cols-[minmax(0,1fr)_auto]">
              <div class="min-w-0">
                <h1 data-testid="shop-checkout-product-name" class="truncate text-lg font-semibold text-foreground">{{ product.name }}</h1>
                <div class="mt-2 flex items-center gap-4 text-xs text-muted-foreground sm:mt-2 sm:gap-8">
                  <p class="shrink-0">{{ productBenefit(product) }}</p>
                  <p class="shrink-0">
                    <span>单价 </span><span class="font-medium tabular-nums text-foreground">{{ formatMoney(product.price) }}</span>
                  </p>
                </div>
              </div>
              <div class="min-w-0 sm:w-[153px]">
                <div class="flex items-center justify-between gap-2">
                  <Label for="shop-checkout-quantity" class="shrink-0 text-sm font-medium">购买数量</Label>
                  <span class="text-[11px] text-muted-foreground">最多 {{ maxQuantity }} 件</span>
                </div>
                <div class="mt-2 grid grid-cols-[36px_minmax(72px,1fr)_36px] gap-1.5">
                  <TooltipButton label="减少数量" variant="outline" size="icon" class="h-9 w-9" type="button" :disabled="quantity <= 1" @click="setQuantity(quantity - 1)"><Minus class="h-3.5 w-3.5" /></TooltipButton>
                  <Input id="shop-checkout-quantity" v-model.number="quantity" type="number" min="1" :max="maxQuantity" step="1" class="h-9 text-center tabular-nums" @change="refreshChannelsForQuantity" />
                  <TooltipButton label="增加数量" variant="outline" size="icon" class="h-9 w-9" type="button" :disabled="quantity >= maxQuantity" @click="setQuantity(quantity + 1)"><Plus class="h-3.5 w-3.5" /></TooltipButton>
                </div>
              </div>
            </div>
          </div>

          <section class="mt-2 border-t border-border/60 pt-4">
            <div class="flex items-center justify-between gap-3">
              <div class="flex min-w-0 items-center gap-2">
                <Tag class="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                <Label for="shop-checkout-promotion-code">优惠代码</Label>
              </div>
              <p v-if="promotionError" data-testid="shop-checkout-promotion-error" class="min-w-0 max-w-[60%] text-right text-xs leading-4 text-destructive" aria-live="polite">{{ promotionError }}</p>
            </div>
            <div class="relative mt-2">
              <Input id="shop-checkout-promotion-code" :model-value="promotionCode" class="h-9 min-w-0" placeholder="优惠代码若无可不填" autocomplete="off" maxlength="64" @update:model-value="updatePromotionCode" @keydown.enter.prevent />
              <span v-if="promotionQuoteState !== 'idle'" class="pointer-events-none absolute inset-x-0 bottom-0 h-px shop-promotion-progress" :class="`shop-promotion-progress--${promotionQuoteState}`" aria-hidden="true" />
            </div>
          </section>

          <section class="mt-4 border-t border-border/60 pt-4">
            <h3 class="text-sm font-semibold text-foreground">订单联系信息</h3>
            <div class="mt-3 space-y-3">
              <div class="space-y-1.5">
                <Label for="shop-checkout-email">邮箱地址</Label>
                <Input id="shop-checkout-email" v-model="email" class="h-9" type="email" autocomplete="email" placeholder="请输入您的邮箱地址" />
              </div>
              <div class="space-y-1.5">
                <Label for="shop-checkout-password">查询密码</Label>
                <div class="relative">
                  <Input id="shop-checkout-password" v-model="password" class="h-9 pr-10" :type="showPassword ? 'text' : 'password'" autocomplete="new-password" placeholder="设置查询订单的密码" />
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
            <div class="mt-2 flex min-w-0 items-stretch gap-2">
              <div class="min-w-0 flex-1">
                <Select id="shop-checkout-channel" v-model="channelID" :disabled="loadingChannels || channels.length === 0">
                  <SelectTrigger id="shop-checkout-channel-trigger" class="h-10 w-full"><SelectValue :placeholder="loadingChannels ? '正在加载支付方式...' : '请选择支付方式'" /></SelectTrigger>
                  <SelectContent><SelectItem v-for="channel in channels" :key="channel.id" :value="channel.id">{{ channel.name }}</SelectItem></SelectContent>
                </Select>
              </div>
              <Button type="submit" data-testid="shop-checkout-submit" class="h-10 shrink-0 px-3" :disabled="submitting || promotionLoading || loadingChannels || channels.length === 0 || !isCheckoutAvailable">
                <Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />
                {{ submitting ? '提交中...' : requiresPromotionConfirmation ? '确认优惠并继续' : `提交订单 · ${formatMoney(checkoutDisplayAmount ?? product.price)}` }}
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
.shop-checkout-card {
  min-width: 0;
}

.shop-checkout-card--embedded {
  height: 100%;
}

.shop-checkout-card--embedded .custom-scrollbar {
  scrollbar-gutter: stable both-edges;
}

.shop-promotion-progress--pending {
  transform-origin: left;
  background: hsl(var(--primary));
  animation: shop-promotion-progress 1.1s ease-in-out infinite;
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
</style>
