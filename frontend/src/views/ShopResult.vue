/******************************************************************************
 *  File: frontend/src/views/ShopResult.vue
 *  Description: Vue component ShopResult for ShopResult, with script setup and template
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
import { CheckCircle, Copy, Eye, EyeOff, Home, Loader2, RefreshCw, XCircle } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import ShopPaymentQRCode from '@/components/shop/ShopPaymentQRCode.vue'
import ShopShell from '@/components/shop/ShopShell.vue'
import {
  isSuccessfulShopOrder,
  isTerminalShopOrder,
  shopOrderStatusLabel,
  shopOrderStatusMessage,
} from '@/components/shop/shopOrderPresentation'
import { publicApi } from '@/lib/axios'
import { clearShopOrderToken, readShopOrderToken } from '@/composables/useShopOrderSession'

interface ShopOrderResult {
  order_no: string
  product_name?: string
  total_amount?: number | string
  currency?: string
  status?: string
  payment_init_status?: string
  fulfillment_status?: string
  notifications?: Record<string, string>
  notification_status?: string
  card_code?: string
  card_status?: string
  card_expires_at?: string
  card_usage_type?: string
  pay_url?: string
  qr_code?: string
  expires_at?: string
}

const POLL_INTERVAL_MS = 2000
const DELIVERY_NOTIFICATION_POLL_INTERVAL_MS = 10000
const DELIVERY_NOTIFICATION_POLL_MAX_DURATION_MS = 120000
const POLL_MAX_BACKOFF_MS = 16000
const route = useRoute()
const router = useRouter()

const loading = ref(true)
const error = ref('')
const orderInfo = ref<ShopOrderResult | null>(null)
const cardVisible = ref(false)
const copied = ref(false)
let copiedTimer: number | undefined
let pollTimer: number | undefined
let notificationPollStartedAt = 0
let pollFailures = 0
let requestId = 0
let requestInFlight = false
let stopped = false

const shopKey = computed(() => typeof route.params?.shopKey === 'string' ? route.params.shopKey : '')
const orderNo = computed(() => {
  if (typeof route.params?.orderNo === 'string') return route.params.orderNo
  return typeof route.query?.order_no === 'string' ? route.query.order_no : ''
})
const isLegacyRoute = computed(() => route.path === '/shop/result' || !shopKey.value)
const token = computed(() => readShopOrderToken(orderNo.value))

const statusTitle = computed(() => orderInfo.value ? shopOrderStatusLabel(orderInfo.value) : '订单查询')

const statusMessage = computed(() => {
  return shopOrderStatusMessage(orderInfo.value, error.value || '请输入订单号和查询密码后查看订单详情。')
})

const success = computed(() => isSuccessfulShopOrder(orderInfo.value))
const terminal = computed(() => isTerminalShopOrder(orderInfo.value))

function requestStatus(requestError: unknown): number | undefined {
  if (!requestError || typeof requestError !== 'object') return undefined
  const status = (requestError as { response?: { status?: unknown } }).response?.status
  return typeof status === 'number' ? status : undefined
}

function clearPollTimer(): void {
  if (pollTimer !== undefined) window.clearTimeout(pollTimer)
  pollTimer = undefined
}

function stopPolling(): void {
  stopped = true
  clearPollTimer()
  notificationPollStartedAt = 0
  pollFailures = 0
}

function pendingOrderExpired(order: ShopOrderResult | null): boolean {
  if (order?.status !== 'pending' || !order.expires_at) return false
  const expiresAt = Date.parse(order.expires_at)
  return Number.isFinite(expiresAt) && Date.now() >= expiresAt
}

function deliveryNotificationStatus(order: ShopOrderResult): string {
  return order.notifications?.['order.delivered']
    || order.notifications?.delivery
    || order.notification_status
    || ''
}

function deliveryNotificationComplete(order: ShopOrderResult): boolean {
  return ['sent', 'manual_review'].includes(deliveryNotificationStatus(order))
}

function notificationPollingExpired(): boolean {
  return notificationPollStartedAt > 0
    && Date.now() - notificationPollStartedAt >= DELIVERY_NOTIFICATION_POLL_MAX_DURATION_MS
}

function clearPaymentPresentation(): void {
  const order = orderInfo.value
  if (!order || (!order.pay_url && !order.qr_code)) return
  const withoutPaymentPresentation = { ...order }
  delete withoutPaymentPresentation.pay_url
  delete withoutPaymentPresentation.qr_code
  orderInfo.value = withoutPaymentPresentation
}

function requiresManualRefresh(order: ShopOrderResult): boolean {
  if (order.status === 'paid') {
    return ['failed', 'manual_review'].includes(order.fulfillment_status || '')
  }
  return ['delivered', 'completed'].includes(order.status || '') && !isSuccessfulShopOrder(order)
}

function nextPollDelay(order: ShopOrderResult): number | undefined {
  if (requiresManualRefresh(order)) {
    notificationPollStartedAt = 0
    return undefined
  }
  if (!isSuccessfulShopOrder(order)) {
    notificationPollStartedAt = 0
    return POLL_INTERVAL_MS
  }
  if (notificationPollStartedAt === 0) notificationPollStartedAt = Date.now()
  if (deliveryNotificationComplete(order) || notificationPollingExpired()) return undefined
  return DELIVERY_NOTIFICATION_POLL_INTERVAL_MS
}

function schedulePoll(delay?: number): void {
  const order = orderInfo.value
  if (stopped || !orderNo.value || isLegacyRoute.value || !token.value || terminal.value) {
    stopPolling()
    return
  }
  if (order && pendingOrderExpired(order)) {
    clearPaymentPresentation()
    stopPolling()
    return
  }
  const phaseDelay = order ? nextPollDelay(order) : POLL_INTERVAL_MS
  if (phaseDelay === undefined) {
    stopPolling()
    return
  }
  const nextDelay = delay ?? phaseDelay
  if (pollTimer !== undefined) window.clearTimeout(pollTimer)
  pollTimer = window.setTimeout(() => { loadOrder(true).catch(() => undefined) }, nextDelay)
}

function resetOrderState(): void {
  stopPolling()
  requestId += 1
  requestInFlight = false
  orderInfo.value = null
  cardVisible.value = false
  copied.value = false
  error.value = ''
  stopped = false
  notificationPollStartedAt = 0
  pollFailures = 0
}

function currentRouteKey(): string {
  return `${shopKey.value}|${orderNo.value}|${isLegacyRoute.value}`
}

function hasCurrentOrderAccess(currentOrderNo: string, currentIsLegacyRoute: boolean, currentToken: string): boolean {
  return !!currentOrderNo && !currentIsLegacyRoute && !!currentToken
}

function markOrderAccessUnavailable(isLegacy: boolean): void {
  loading.value = false
  orderInfo.value = null
  cardVisible.value = false
  error.value = isLegacy
    ? '此订单链接已失效，请返回商城后使用订单号和查询密码查询。'
    : '订单访问已失效，请使用订单号和查询密码重新授权。'
  stopPolling()
}

function isCurrentOrderRequest(currentRequestId: number, routeKey: string, currentToken: string): boolean {
  return currentRequestId === requestId && currentRouteKey() === routeKey && token.value === currentToken
}

function handleOrderRequestFailure(requestError: unknown, currentOrderNo: string): void {
  if (requestStatus(requestError) === 401) {
    orderInfo.value = null
    cardVisible.value = false
    copied.value = false
    clearShopOrderToken(currentOrderNo)
    error.value = '订单访问已失效，请使用订单号和查询密码重新授权。'
    stopPolling()
    return
  }
  error.value = '订单信息暂时不可用，请稍后重试。'
  pollFailures += 1
  const baseInterval = isSuccessfulShopOrder(orderInfo.value)
    ? DELIVERY_NOTIFICATION_POLL_INTERVAL_MS
    : POLL_INTERVAL_MS
  const retryDelay = Math.min(baseInterval * 2 ** pollFailures, POLL_MAX_BACKOFF_MS)
  schedulePoll(retryDelay)
}

async function loadOrder(isPoll = false): Promise<void> {
  const currentOrderNo = orderNo.value
  const currentShopKey = shopKey.value
  const currentIsLegacyRoute = isLegacyRoute.value
  const currentToken = token.value
  const routeKey = `${currentShopKey}|${currentOrderNo}|${currentIsLegacyRoute}`

  if (!hasCurrentOrderAccess(currentOrderNo, currentIsLegacyRoute, currentToken)) return markOrderAccessUnavailable(currentIsLegacyRoute)
  if (isPoll && requestInFlight) return

  const currentRequestId = ++requestId
  requestInFlight = true
  if (!isPoll) loading.value = true
  try {
    const response = await publicApi.get<ShopOrderResult>(`/api/shop/orders/${encodeURIComponent(currentOrderNo)}`, {
      headers: { Authorization: `Bearer ${currentToken}`, 'Cache-Control': 'no-store' },
    })
    if (!isCurrentOrderRequest(currentRequestId, routeKey, currentToken)) return

    orderInfo.value = response.data
    error.value = ''
    pollFailures = 0
    schedulePoll()
  } catch (requestError: unknown) {
    if (currentRequestId !== requestId || currentRouteKey() !== routeKey) return
    handleOrderRequestFailure(requestError, currentOrderNo)
  } finally {
    if (currentRequestId === requestId) {
      requestInFlight = false
      loading.value = false
    }
  }
}

async function copyCard(): Promise<void> {
  if (!orderInfo.value?.card_code) return
  try {
    await navigator.clipboard.writeText(orderInfo.value.card_code)
    copied.value = true
    if (copiedTimer !== undefined) window.clearTimeout(copiedTimer)
    copiedTimer = window.setTimeout(() => { copied.value = false }, 1600)
  } catch {
    copied.value = false
  }
}

function continueShopping(): void { router.push(shopKey.value ? `/shop/${encodeURIComponent(shopKey.value)}` : '/shop').catch(() => undefined) }
function goHome(): void { router.push('/').catch(() => undefined) }
function hasActivePaymentPresentation(order: ShopOrderResult): boolean {
  return order.status === 'pending'
    && order.payment_init_status === 'ready'
    && !pendingOrderExpired(order)
    && !!(order.pay_url || order.qr_code)
}

function openPayment(): void {
  const order = orderInfo.value
  if (!order || !hasActivePaymentPresentation(order)) return
  const payURL = order.pay_url
  if (!payURL || !/^https:\/\//i.test(payURL)) return
  window.open(payURL, '_blank', 'noopener,noreferrer')
}

function refreshOrder(): void {
  stopped = false
  notificationPollStartedAt = 0
  pollFailures = 0
  loadOrder().catch(() => undefined)
}

function handleVisibilityChange(): void {
  if (document.visibilityState === 'visible' && !stopped && !requestInFlight) loadOrder(true).catch(() => undefined)
}

watch([shopKey, orderNo, isLegacyRoute, token], () => {
  resetOrderState()
  loadOrder().catch(() => undefined)
}, { immediate: true })

onMounted(() => {
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  stopPolling()
  if (copiedTimer !== undefined) window.clearTimeout(copiedTimer)
})
</script>

<template>
  <ShopShell
    page-test-id="shop-result-page"
    header-test-id="shop-result-header"
    brand-clickable
    content-class="items-center justify-center p-4"
    @brand-click="continueShopping"
  >
    <template #header-actions>
      <Button variant="ghost" size="sm" @click="continueShopping">继续购买</Button>
    </template>
    <template #default="{ surfaceStyle }">
      <Card :style="surfaceStyle" class="app-shell-panel w-full max-w-lg border-border/80 shadow-xl">
        <CardContent class="p-6 sm:p-8">
          <div v-if="loading" class="py-10 text-center">
            <Loader2 class="mx-auto mb-4 h-10 w-10 animate-spin text-primary" />
            <p class="text-sm text-muted-foreground">查询订单中...</p>
          </div>
          <div v-else-if="!orderInfo" class="py-6 text-center">
            <XCircle class="mx-auto mb-4 h-12 w-12 text-muted-foreground" />
            <h1 class="text-xl font-semibold">{{ statusTitle }}</h1>
            <p class="mt-2 text-sm text-muted-foreground">{{ statusMessage }}</p>
            <div class="mt-6 flex justify-center gap-2"><Button variant="outline" @click="goHome"><Home class="mr-2 h-4 w-4" />返回首页</Button><Button @click="continueShopping">返回商城</Button></div>
          </div>
          <div v-else class="space-y-5">
            <div class="text-center">
              <CheckCircle v-if="success" class="mx-auto mb-3 h-12 w-12 text-emerald-500" />
              <Loader2
                v-else-if="['pending', 'paid', 'recharging', 'refunding'].includes(orderInfo.status || '')"
                data-testid="shop-result-progress"
                class="mx-auto mb-3 h-12 w-12 animate-spin text-amber-500"
              />
              <XCircle v-else class="mx-auto mb-3 h-12 w-12 text-muted-foreground" />
              <h1 class="text-xl font-semibold">{{ statusTitle }}</h1>
              <p class="mt-2 text-sm text-muted-foreground">{{ statusMessage }}</p>
              <p v-if="error" data-testid="shop-result-refresh-error" class="mt-2 text-sm text-destructive">{{ error }}</p>
            </div>
            <div class="rounded-md border border-border bg-muted/30 p-4 text-sm">
              <div class="flex justify-between gap-3"><span class="text-muted-foreground">订单号</span><span class="font-mono text-xs">{{ orderInfo.order_no }}</span></div>
              <div v-if="orderInfo.product_name" class="mt-2 flex justify-between gap-3"><span class="text-muted-foreground">商品</span><span class="text-right">{{ orderInfo.product_name }}</span></div>
              <div v-if="orderInfo.total_amount !== undefined" class="mt-2 flex justify-between gap-3"><span class="text-muted-foreground">金额</span><span class="font-semibold text-primary">{{ orderInfo.currency === 'CNY' || !orderInfo.currency ? '¥' : orderInfo.currency }}{{ orderInfo.total_amount }}</span></div>
            </div>
            <div v-if="success && orderInfo.card_code" data-testid="shop-card-credential" class="rounded-md border border-primary/30 bg-primary/5 p-4">
              <div class="flex items-center justify-between gap-2"><span class="text-sm font-medium">卡密</span><div class="flex gap-1"><Button variant="ghost" size="icon" class="h-8 w-8" :aria-label="cardVisible ? '隐藏卡密' : '显示卡密'" @click="cardVisible = !cardVisible"> <EyeOff v-if="cardVisible" class="h-4 w-4" /><Eye v-else class="h-4 w-4" /></Button><Button variant="ghost" size="icon" class="h-8 w-8" aria-label="复制卡密" @click="copyCard"><Copy class="h-4 w-4" /></Button></div></div>
              <code class="mt-3 block break-all rounded bg-background/70 p-3 text-center text-base tracking-wider">{{ cardVisible ? orderInfo.card_code : '•••• •••• •••• ••••' }}</code>
              <p v-if="copied" class="mt-2 text-center text-xs text-emerald-600">已复制</p>
            </div>
            <div v-if="orderInfo.pay_url && hasActivePaymentPresentation(orderInfo)" class="flex justify-center"><Button @click="openPayment">打开支付入口</Button></div>
            <div v-if="orderInfo.qr_code && hasActivePaymentPresentation(orderInfo)" data-testid="shop-result-payment-qr" class="rounded-md border border-border p-3 text-center text-xs text-muted-foreground">
              <p>请使用支付应用扫描二维码完成支付</p>
              <ShopPaymentQRCode class="mt-2" :value="orderInfo.qr_code" />
            </div>
            <div class="flex justify-center gap-2"><Button variant="outline" @click="goHome"><Home class="mr-2 h-4 w-4" />返回首页</Button><Button variant="ghost" @click="refreshOrder"><RefreshCw class="mr-2 h-4 w-4" />刷新状态</Button></div>
          </div>
        </CardContent>
      </Card>
    </template>
  </ShopShell>
</template>
