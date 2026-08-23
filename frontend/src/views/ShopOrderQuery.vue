/******************************************************************************
 *  File: frontend/src/views/ShopOrderQuery.vue
 *  Description: Vue component ShopOrderQuery for ShopOrderQuery, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-23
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
import { ArrowLeft, Eye, EyeOff, FileCheck2, Loader2, RefreshCw, Search } from 'lucide-vue-next'
import { Button, TooltipButton } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { publicApi } from '@/lib/axios'
import { clearShopOrderToken, readShopOrderTokens, saveShopOrderToken, type ShopOrderTokenEntry } from '@/composables/useShopOrderSession'
import { isSuccessfulShopOrder, shopOrderStatusLabel, shopOrderStatusMessage } from '@/components/shop/shopOrderPresentation'
import ShopPaymentQRCode from '@/components/shop/ShopPaymentQRCode.vue'
import ShopShell from '@/components/shop/ShopShell.vue'

type QueryState = 'authorize' | 'recover' | 'reset'
type QueryTab = 'order' | 'email'

interface OrderAccessResponse {
  order_no?: string
  order_token?: string
}

interface RecoveryResponse {
  recovery_id?: string
}

interface EmailOrderAccess {
  order_no: string
  product_name?: string
  data?: string
  status?: string
  fulfillment_status?: string
  card_code?: string
  created_at?: string
  total_amount_minor?: number
  total_amount?: number | string
  currency?: string
  order_token?: string
  expires_at?: string
}

interface EmailOrderAccessResponse {
  orders?: EmailOrderAccess[]
}

interface InlineOrderResult {
  order_no: string
  order_token?: string
  product_name?: string
  data?: string
  total_amount?: number | string
  currency?: string
  status?: string
  payment_init_status?: string
  fulfillment_status?: string
  card_code?: string
  pay_url?: string
  qr_code?: string
}

const route = useRoute()
const router = useRouter()
const state = ref<QueryState>('authorize')
const orderNo = ref('')
const queryPassword = ref('')
const email = ref('')
const recoveryCode = ref('')
const recoveryID = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const error = ref('')
const notice = ref('')
const submitting = ref(false)
const passwordVisible = ref(false)
const activeTab = ref<QueryTab>('order')
const emailOrders = ref<EmailOrderAccess[]>([])
const inlineOrderInfo = ref<InlineOrderResult | null>(null)
const inlineOrderNo = ref('')
const inlineOrderToken = ref('')
const inlineOrderLoading = ref(false)
const inlineOrderError = ref('')
const inlineCardVisible = ref(false)
const cachedOrders = ref<InlineOrderResult[]>([])
let inlineRequestID = 0
let cachedRequestID = 0
let validationErrorTimer: number | undefined

const inlineOrderSuccess = computed(() => isSuccessfulShopOrder(inlineOrderInfo.value))
const inlineOrderStatus = computed(() => inlineOrderInfo.value ? shopOrderStatusLabel(inlineOrderInfo.value) : '')
const inlineOrderMessage = computed(() => shopOrderStatusMessage(inlineOrderInfo.value, '请输入查询信息后查看订单结果。'))
const inlinePaymentAvailable = computed(() => {
  const order = inlineOrderInfo.value
  return order?.status === 'pending' && order.payment_init_status === 'ready' && !!order.pay_url
})

function normalizeEmailOrder(order: EmailOrderAccess): InlineOrderResult {
  const totalAmount = order.total_amount ?? getMinorUnitAmount(order.total_amount_minor)
  return { ...order, total_amount: totalAmount }
}

function getMinorUnitAmount(amountMinor: number | undefined): number | undefined {
  if (typeof amountMinor !== 'number') return undefined
  return amountMinor / 100
}

const resultOrders = computed<InlineOrderResult[]>(() => {
  if (emailOrders.value.length) {
    return emailOrders.value.map(normalizeEmailOrder)
  }
  if (inlineOrderInfo.value) return [inlineOrderInfo.value]
  return cachedOrders.value
})

function showValidationError(message: string): void {
  error.value = message
  if (validationErrorTimer !== undefined) window.clearTimeout(validationErrorTimer)
  validationErrorTimer = window.setTimeout(() => {
    if (error.value === message) error.value = ''
    validationErrorTimer = undefined
  }, 4000)
}

function clearValidationErrorTimer(): void {
  if (validationErrorTimer !== undefined) window.clearTimeout(validationErrorTimer)
  validationErrorTimer = undefined
}

function responseMessage(value: unknown, fallback: string): string {
  const data = (value as { response?: { data?: { error?: unknown } } } | undefined)?.response?.data
  return typeof data?.error === 'string' ? data.error : fallback
}

function responseStatus(value: unknown): number | undefined {
  return (value as { response?: { status?: number } } | undefined)?.response?.status
}

function unicodeScalarLength(value: string): number {
  return Array.from(value).length
}

function resetTransientState(): void {
  clearValidationErrorTimer()
  state.value = 'authorize'
  activeTab.value = 'order'
  orderNo.value = ''
  queryPassword.value = ''
  email.value = ''
  recoveryCode.value = ''
  recoveryID.value = ''
  newPassword.value = ''
  confirmPassword.value = ''
  error.value = ''
  notice.value = ''
  passwordVisible.value = false
  emailOrders.value = []
  clearCachedOrders()
  clearInlineResult()
}

function openRecovery(): void {
  clearValidationErrorTimer()
  state.value = 'recover'
  activeTab.value = 'email'
  queryPassword.value = ''
  emailOrders.value = []
  clearCachedOrders()
  error.value = ''
  notice.value = ''
  clearInlineResult()
}

function selectTab(tab: QueryTab): void {
  clearValidationErrorTimer()
  state.value = 'authorize'
  activeTab.value = tab
  queryPassword.value = ''
  emailOrders.value = []
  clearCachedOrders()
  error.value = ''
  notice.value = ''
  clearInlineResult()
}

function shopScopePayload(): { shop_key?: string; app_id?: string } {
  let shopKey = ''
  if (typeof route.params.shopKey === 'string' && route.params.shopKey) {
    shopKey = route.params.shopKey
  } else if (typeof route.query.shop_key === 'string') {
    shopKey = route.query.shop_key
  }
  if (shopKey) return { shop_key: shopKey }
  const appID = typeof route.query.app_id === 'string' ? route.query.app_id : ''
  return appID ? { app_id: appID } : {}
}

function shopPath(): string {
  const shopKey = typeof route.query.shop_key === 'string' ? route.query.shop_key : ''
  if (shopKey) return `/shop/${encodeURIComponent(shopKey)}`
  const appId = typeof route.query.app_id === 'string' ? route.query.app_id : ''
  if (appId) return `/shop?app_id=${encodeURIComponent(appId)}`
  return '/shop'
}

function returnToShop(): void {
  router.push(shopPath()).catch(() => undefined)
}

function clearInlineResult(): void {
  inlineRequestID += 1
  inlineOrderInfo.value = null
  inlineOrderNo.value = ''
  inlineOrderToken.value = ''
  inlineOrderLoading.value = false
  inlineOrderError.value = ''
  inlineCardVisible.value = false
}

function clearCachedOrders(): void {
  cachedRequestID += 1
  cachedOrders.value = []
}

async function loadCachedOrders(): Promise<void> {
  const entries = readShopOrderTokens()
  if (entries.length === 0) return
  const requestID = ++cachedRequestID
  const orders: Array<InlineOrderResult | null> = await Promise.all(entries.map(async (entry: ShopOrderTokenEntry): Promise<InlineOrderResult | null> => {
    try {
      const response = await publicApi.get<InlineOrderResult>(`/api/shop/orders/${encodeURIComponent(entry.orderNo)}`, {
        headers: { Authorization: `Bearer ${entry.token}`, 'Cache-Control': 'no-store' },
      })
      return { ...response.data, order_no: response.data.order_no || entry.orderNo, order_token: entry.token }
    } catch (requestError: unknown) {
      if (responseStatus(requestError) === 401) clearShopOrderToken(entry.orderNo)
      return null
    }
  }))
  if (requestID !== cachedRequestID || inlineOrderInfo.value || emailOrders.value.length > 0) return
  cachedOrders.value = orders.filter((order): order is InlineOrderResult => order !== null)
}

async function loadInlineOrder(orderNoValue: string, token: string): Promise<void> {
  const requestID = ++inlineRequestID
  inlineOrderNo.value = orderNoValue
  inlineOrderToken.value = token
  inlineOrderInfo.value = null
  inlineOrderError.value = ''
  inlineOrderLoading.value = true
  inlineCardVisible.value = false
  try {
    const response = await publicApi.get<InlineOrderResult>(`/api/shop/orders/${encodeURIComponent(orderNoValue)}`, {
      headers: { Authorization: `Bearer ${token}`, 'Cache-Control': 'no-store' },
    })
    if (requestID !== inlineRequestID) return
    inlineOrderInfo.value = { ...response.data, order_token: token }
  } catch (requestError: unknown) {
    if (requestID !== inlineRequestID) return
    inlineOrderError.value = responseMessage(requestError, '订单结果暂时不可用，请稍后重试')
  } finally {
    if (requestID === inlineRequestID) inlineOrderLoading.value = false
  }
}

function refreshInlineOrder(): void {
  if (!inlineOrderNo.value || !inlineOrderToken.value || inlineOrderLoading.value) return
  loadInlineOrder(inlineOrderNo.value, inlineOrderToken.value).catch(() => undefined)
}

function inlineOrderAmount(order: InlineOrderResult): string {
  if (order.total_amount === undefined || order.total_amount === null) return '--'
  const prefix = order.currency === 'CNY' || !order.currency ? '¥' : `${order.currency} `
  return `${prefix}${order.total_amount}`
}

function inlineOrderAmountDigits(order: InlineOrderResult): string {
  if (order.total_amount === undefined || order.total_amount === null) return '--'
  const amount = Number(order.total_amount)
  return Number.isFinite(amount) ? amount.toFixed(2) : String(order.total_amount)
}

function openInlinePayment(): void {
  const payURL = inlineOrderInfo.value?.pay_url
  if (!payURL || !/^https:\/\//i.test(payURL)) return
  window.open(payURL, '_blank', 'noopener,noreferrer')
}

async function authorize(): Promise<void> {
  if (submitting.value) return
  if (!orderNo.value.trim() || !queryPassword.value) {
    showValidationError('请输入订单编号和查询密码')
    return
  }
  error.value = ''
  notice.value = ''
  clearCachedOrders()
  submitting.value = true
  try {
    const response = await publicApi.post<OrderAccessResponse>(`/api/shop/orders/${encodeURIComponent(orderNo.value.trim())}/access`, {
      query_password: queryPassword.value,
    }, { timeout: 15000, headers: { 'Cache-Control': 'no-store' } })
    const authorizedOrderNo = response.data.order_no || orderNo.value.trim()
    const token = response.data.order_token || ''
    if (!token || !saveShopOrderToken(authorizedOrderNo, token)) {
      error.value = '订单授权暂时不可用，请稍后重试'
      return
    }
    await loadInlineOrder(authorizedOrderNo, token)
  } catch (requestError: unknown) {
    error.value = responseMessage(requestError, '订单编号或查询密码无效')
  } finally {
    submitting.value = false
  }
}

async function authorizeByEmail(): Promise<void> {
  if (submitting.value) return
  if (!email.value.trim() || !queryPassword.value) {
    showValidationError('请输入邮箱地址和查询密码')
    return
  }
  error.value = ''
  notice.value = ''
  emailOrders.value = []
  clearCachedOrders()
  submitting.value = true
  try {
    const response = await publicApi.post<EmailOrderAccessResponse>('/api/shop/orders/email-access', {
      ...shopScopePayload(),
      email: email.value.trim(),
      query_password: queryPassword.value,
    }, { timeout: 15000, headers: { 'Cache-Control': 'no-store' } })
    const orders = Array.isArray(response.data.orders) ? response.data.orders.filter(order => order?.order_no && order?.order_token) : []
    if (orders.length === 0) {
      error.value = '邮箱或查询密码无效'
      return
    }
    const detailedOrders = await Promise.all(orders.map(async order => {
      try {
        const detail = await publicApi.get<InlineOrderResult>(`/api/shop/orders/${encodeURIComponent(order.order_no)}`, {
          headers: { Authorization: `Bearer ${order.order_token}`, 'Cache-Control': 'no-store' },
        })
        return { ...order, ...detail.data, order_token: order.order_token }
      } catch {
        return order
      }
    }))
    emailOrders.value = detailedOrders
    notice.value = `已找到 ${orders.length} 笔订单，请选择要查看的订单。`
  } catch (requestError: unknown) {
    error.value = responseMessage(requestError, '邮箱或查询密码无效')
  } finally {
    submitting.value = false
  }
}

async function openEmailOrder(order: { order_no?: string; order_token?: string }): Promise<void> {
  if (!order.order_no || !order.order_token || submitting.value) return
  if (!saveShopOrderToken(order.order_no, order.order_token)) {
    error.value = '订单授权暂时不可用，请稍后重试'
    return
  }
  await loadInlineOrder(order.order_no, order.order_token)
}

async function requestRecovery(): Promise<void> {
  if (submitting.value) return
  if (!orderNo.value.trim() || !email.value.trim()) {
    showValidationError('请输入订单编号和预留邮箱')
    return
  }
  error.value = ''
  notice.value = ''
  submitting.value = true
  try {
    const response = await publicApi.post<RecoveryResponse>(`/api/shop/orders/${encodeURIComponent(orderNo.value.trim())}/recover`, {
      email: email.value.trim(),
    }, { timeout: 15000, headers: { 'Cache-Control': 'no-store' } })
    recoveryID.value = response.data.recovery_id || ''
    recoveryCode.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    state.value = 'reset'
    notice.value = '如订单信息匹配，验证码已发送至预留邮箱。'
  } catch {
    // Only a server acceptance advances to reset; transport failures remain
    // retryable without revealing whether the order or email exists.
    error.value = '请求暂时不可用，请稍后重试'
  } finally {
    submitting.value = false
  }
}

async function resetPassword(): Promise<void> {
  if (submitting.value) return
  if (!recoveryCode.value || !newPassword.value || !confirmPassword.value) {
    showValidationError('请输入验证码和新查询密码')
    return
  }
  if (unicodeScalarLength(newPassword.value) < 8 || unicodeScalarLength(newPassword.value) > 64) {
    showValidationError('查询密码需为 8-64 个字符')
    return
  }
  if (newPassword.value !== confirmPassword.value) {
    showValidationError('两次输入的查询密码不一致')
    return
  }
  error.value = ''
  submitting.value = true
  try {
    await publicApi.post(`/api/shop/orders/${encodeURIComponent(orderNo.value.trim())}/reset-query-password`, {
      recovery_id: recoveryID.value,
      code: recoveryCode.value,
      password: newPassword.value,
    }, { timeout: 15000, headers: { 'Cache-Control': 'no-store' } })
    queryPassword.value = ''
    recoveryCode.value = ''
    recoveryID.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    state.value = 'authorize'
    activeTab.value = 'order'
    notice.value = '查询密码已更新，请使用新密码查询订单。'
  } catch (requestError: unknown) {
    error.value = responseMessage(requestError, '验证码或新密码无效')
  } finally {
    submitting.value = false
  }
}

watch([() => route.params.shopKey, () => route.query.shop_key, () => route.query.app_id], resetTransientState)

onMounted(() => {
  loadCachedOrders().catch(() => undefined)
})
onBeforeUnmount(clearValidationErrorTimer)
</script>

<template>
  <ShopShell page-test-id="shop-order-query-page" header-test-id="shop-order-query-header" :show-order-query="false" content-class="flex-col items-stretch p-4 lg:p-0 lg:py-4">
    <template #header-actions>
      <Button variant="ghost" size="sm" class="h-9 gap-1.5 px-2" @click="returnToShop"><ArrowLeft class="h-4 w-4" />返回商城</Button>
    </template>
    <template #default="{ surfaceStyle }">
      <div class="mx-auto flex min-h-0 w-full max-w-[1320px] flex-1 flex-col gap-4 lg:px-4">
        <aside data-testid="shop-order-query-notice" :style="surfaceStyle" class="app-shell-panel shop-order-query-notice relative shrink-0 rounded-lg border border-border px-5 py-4 text-sm text-muted-foreground sm:px-6">
          注意：最多只能查询近5笔订单。
          <div data-testid="shop-order-query-mode-switcher" role="tablist" aria-label="订单查询方式" class="absolute right-2 top-1/2 flex -translate-y-1/2 items-center rounded-lg border border-border bg-background/40 p-1 sm:right-3">
            <button data-testid="shop-order-query-tab-order" type="button" role="tab" :aria-selected="activeTab === 'order'" :class="{ 'bg-primary text-primary-foreground shadow-sm': activeTab === 'order', 'text-muted-foreground hover:text-foreground': activeTab !== 'order' }" class="h-8 min-w-16 rounded-md px-3 text-sm font-medium transition-colors" @click="selectTab('order')">订单</button>
            <button data-testid="shop-order-query-tab-email" type="button" role="tab" :aria-selected="activeTab === 'email'" :class="{ 'bg-primary text-primary-foreground shadow-sm': activeTab === 'email', 'text-muted-foreground hover:text-foreground': activeTab !== 'email' }" class="h-8 min-w-16 rounded-md px-3 text-sm font-medium transition-colors" @click="selectTab('email')">邮箱</button>
          </div>
        </aside>
        <section data-testid="shop-order-query-card" :style="surfaceStyle" class="app-shell-panel flex min-h-0 w-full flex-1 flex-col overflow-hidden rounded-lg border border-border shadow-xl">
          <div data-testid="shop-order-query-header-row" class="flex h-10 shrink-0 items-center border-b border-border px-3">
            <div data-testid="shop-order-query-title" class="flex min-w-0 items-center text-sm font-bold tracking-tight text-foreground">
              <Search data-testid="shop-order-query-title-icon" class="mr-2 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
              <span>查询</span>
            </div>
          </div>
          <div data-testid="shop-order-query-scroll" class="custom-scrollbar shop-order-query-scroll flex min-h-0 flex-1 items-start overflow-y-auto p-2 sm:px-3 sm:pb-3 sm:pt-[17px]">
            <div class="flex min-h-full w-full flex-col">
              <form v-if="activeTab === 'order' && state === 'authorize'" data-testid="shop-order-query-authorize-form" class="-mt-2 w-full max-w-none space-y-3" @submit.prevent="authorize">
                <div class="space-y-2">
                  <Label for="shop-order-query-no">订单编号</Label>
                  <Input id="shop-order-query-no" v-model="orderNo" placeholder="请输入订单编号" autocomplete="off" />
                </div>
                <div class="space-y-2">
                  <Label for="shop-order-query-password">查询密码</Label>
                  <div class="flex items-center gap-2">
                    <div class="relative min-w-0 flex-1">
                      <p v-if="error" data-testid="shop-order-query-error" class="absolute -top-5 right-0 whitespace-nowrap text-xs text-destructive">{{ error }}</p>
                      <Input id="shop-order-query-password" v-model="queryPassword" placeholder="请输入查询密码" :type="passwordVisible ? 'text' : 'password'" autocomplete="current-password" class="pr-10" />
                      <TooltipButton :label="passwordVisible ? '隐藏查询密码' : '显示查询密码'" variant="ghost" size="icon" class="absolute right-0 top-0 h-9 w-9" type="button" @click="passwordVisible = !passwordVisible">
                        <EyeOff v-if="passwordVisible" class="h-4 w-4" /><Eye v-else class="h-4 w-4" />
                      </TooltipButton>
                    </div>
                    <Button type="submit" :disabled="submitting" class="shrink-0"><Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />立即查询</Button>
                  </div>
                </div>
                <p v-if="notice" class="text-sm text-muted-foreground">{{ notice }}</p>
              </form>

              <form v-else-if="activeTab === 'email' && state === 'authorize'" data-testid="shop-order-query-email-form" class="-mt-2 w-full max-w-none space-y-3" @submit.prevent="authorizeByEmail">
                <div class="space-y-2"><Label for="shop-email-query-email">邮箱地址</Label><Input id="shop-email-query-email" v-model="email" placeholder="请输入您的邮箱地址" type="email" autocomplete="email" /></div>
                <div class="space-y-2">
                  <Label for="shop-email-query-password">查询密码</Label>
                  <div class="flex items-center gap-2">
                    <div class="relative min-w-0 flex-1">
                      <p v-if="error" data-testid="shop-order-query-error" class="absolute -top-5 right-0 whitespace-nowrap text-xs text-destructive">{{ error }}</p>
                      <Input id="shop-email-query-password" v-model="queryPassword" placeholder="请输入查询密码" :type="passwordVisible ? 'text' : 'password'" autocomplete="current-password" class="pr-10" />
                      <TooltipButton :label="passwordVisible ? '隐藏查询密码' : '显示查询密码'" variant="ghost" size="icon" class="absolute right-0 top-0 h-9 w-9" type="button" @click="passwordVisible = !passwordVisible">
                        <EyeOff v-if="passwordVisible" class="h-4 w-4" /><Eye v-else class="h-4 w-4" />
                      </TooltipButton>
                    </div>
                    <Button type="submit" :disabled="submitting" class="shrink-0"><Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />立即查询</Button>
                  </div>
                </div>
                <p v-if="notice" class="text-sm text-muted-foreground">{{ notice }}</p>
              </form>

              <form v-else-if="activeTab === 'email' && state === 'recover'" data-testid="shop-order-query-recovery-form" class="-mt-2 w-full max-w-none space-y-5" @submit.prevent="requestRecovery">
                <div class="space-y-2"><Label for="shop-order-recovery-no">订单编号</Label><Input id="shop-order-recovery-no" v-model="orderNo" placeholder="请输入订单编号" autocomplete="off" /></div>
                <div class="space-y-2"><Label for="shop-order-recovery-email">预留邮箱</Label><Input id="shop-order-recovery-email" v-model="email" placeholder="请输入预留邮箱地址" type="email" autocomplete="email" /></div>
                <p v-if="error" data-testid="shop-order-query-error" class="text-sm text-destructive">{{ error }}</p>
                <div class="flex justify-start gap-2 pt-2"><Button type="submit" :disabled="submitting"><Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />发送验证码</Button><Button type="button" variant="outline" @click="selectTab('email')">返回邮箱查询</Button></div>
              </form>

              <form v-else-if="activeTab === 'email' && state === 'reset'" data-testid="shop-order-query-reset-form" class="-mt-2 w-full max-w-none space-y-5" @submit.prevent="resetPassword">
                <p v-if="notice" class="text-sm text-muted-foreground">{{ notice }}</p>
                <div class="space-y-2"><Label for="shop-order-recovery-code">验证码</Label><Input id="shop-order-recovery-code" v-model="recoveryCode" inputmode="numeric" autocomplete="one-time-code" /></div>
                <div class="space-y-2"><Label for="shop-order-new-password">新查询密码</Label><Input id="shop-order-new-password" v-model="newPassword" :type="passwordVisible ? 'text' : 'password'" autocomplete="new-password" /></div>
                <div class="space-y-2"><Label for="shop-order-confirm-password">确认新查询密码</Label><Input id="shop-order-confirm-password" v-model="confirmPassword" :type="passwordVisible ? 'text' : 'password'" autocomplete="new-password" /></div>
                <p v-if="error" data-testid="shop-order-query-error" class="text-sm text-destructive">{{ error }}</p>
                <div class="flex justify-start gap-2 pt-2"><Button type="button" variant="outline" @click="openRecovery">重新发送</Button><Button type="submit" :disabled="submitting"><Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />更新密码</Button></div>
              </form>

              <section v-if="state === 'authorize' && (resultOrders.length || inlineOrderLoading || inlineOrderError)" data-testid="shop-order-query-result" class="mt-3 flex min-h-[220px] flex-1 flex-col border-t border-border/60 pt-4">
                <div class="flex items-center gap-2 text-sm font-semibold text-foreground"><FileCheck2 class="h-4 w-4 text-primary" aria-hidden="true" />结果</div>
                <div v-if="inlineOrderLoading" class="flex flex-1 items-center justify-center gap-2 text-sm text-muted-foreground"><Loader2 class="h-4 w-4 animate-spin text-primary" />正在加载订单信息</div>
                <div v-else-if="inlineOrderError" class="flex flex-1 flex-col items-center justify-center gap-3 text-sm text-destructive">
                  <span>{{ inlineOrderError }}</span>
                  <Button variant="outline" size="sm" @click="refreshInlineOrder"><RefreshCw class="mr-2 h-4 w-4" />重新查询</Button>
                </div>
                <div v-else-if="resultOrders.length" class="mt-4 space-y-4">
                  <div class="overflow-x-auto rounded-md border border-border/70">
                  <div class="min-w-[940px] text-sm">
                    <div class="grid grid-cols-[1fr_1.45fr_0.75fr_1fr_1.55fr_0.7fr] gap-3 bg-muted/30 px-3 py-2 text-xs text-muted-foreground">
                      <span>商品</span><span class="text-center">单号</span><span class="text-center">数据</span><span class="text-center">状态</span><span class="text-center">卡密</span><span class="text-center">金额</span>
                    </div>
                    <button v-for="order in resultOrders" :key="order.order_no" type="button" class="grid w-full grid-cols-[1fr_1.45fr_0.75fr_1fr_1.55fr_0.7fr] items-center gap-3 border-t border-border/60 px-3 py-2 text-left transition-colors hover:bg-primary/5 disabled:cursor-default" :disabled="!order.order_token" @click="openEmailOrder(order)">
                      <span class="truncate font-medium text-foreground">{{ order.product_name }}</span>
                      <span class="truncate text-center font-mono text-xs text-muted-foreground">{{ order.order_no }}</span>
                      <span class="truncate text-center text-muted-foreground">{{ order.data }}</span>
                      <span class="text-center"><span class="inline-flex max-w-full truncate rounded border border-border/70 bg-background/50 px-2 py-0.5 text-xs text-muted-foreground">{{ shopOrderStatusLabel(order) }}</span></span>
                      <span class="truncate text-center font-mono text-xs text-muted-foreground">{{ order.card_code || '未发放' }}</span>
                      <span class="flex h-7 min-w-[112px] items-center justify-between rounded border border-border/70 bg-background/50 px-2 text-center">
                        <span class="text-xs font-semibold text-muted-foreground">{{ order.currency || 'CNY' }}</span>
                        <span class="font-mono text-sm tracking-[0.08em] text-primary" style="font-family: 'DSEG7 Classic Mini', ui-monospace, monospace">{{ inlineOrderAmountDigits(order) }}</span>
                      </span>
                    </button>
                  </div>
                </div>
                  <div v-if="inlineOrderInfo" class="rounded-md border border-border bg-muted/30 p-4 text-sm">
                    <div class="flex flex-wrap items-center justify-between gap-3"><span class="font-medium text-foreground">{{ inlineOrderStatus }}</span><Button variant="ghost" size="sm" :disabled="inlineOrderLoading" @click="refreshInlineOrder"><RefreshCw class="mr-2 h-4 w-4" />刷新结果</Button></div>
                    <p class="mt-2 text-muted-foreground">{{ inlineOrderMessage }}</p>
                    <div class="mt-4 grid gap-3 border-t border-border/60 pt-3 sm:grid-cols-2">
                      <div><span class="block text-xs text-muted-foreground">订单编号</span><span class="mt-1 block font-mono text-xs text-foreground">{{ inlineOrderInfo.order_no }}</span></div>
                      <div><span class="block text-xs text-muted-foreground">应付金额</span><span class="mt-1 block font-semibold text-primary">{{ inlineOrderAmount(inlineOrderInfo) }}</span></div>
                      <div v-if="inlineOrderInfo.product_name" class="sm:col-span-2"><span class="block text-xs text-muted-foreground">商品</span><span class="mt-1 block text-foreground">{{ inlineOrderInfo.product_name }}</span></div>
                    </div>
                  </div>
                  <div v-if="inlineOrderSuccess && inlineOrderInfo?.card_code" class="rounded-md border border-primary/30 bg-primary/5 p-4">
                    <div class="flex items-center justify-between gap-3"><span class="text-sm font-medium text-foreground">卡密</span><TooltipButton :label="inlineCardVisible ? '隐藏卡密' : '显示卡密'" variant="ghost" size="icon" class="h-8 w-8" @click="inlineCardVisible = !inlineCardVisible"><EyeOff v-if="inlineCardVisible" class="h-4 w-4" /><Eye v-else class="h-4 w-4" /></TooltipButton></div>
                    <code class="mt-3 block break-all rounded bg-background/70 p-3 text-center text-sm tracking-wider text-foreground">{{ inlineCardVisible ? inlineOrderInfo.card_code : '•••• •••• •••• ••••' }}</code>
                  </div>
                  <div v-if="inlinePaymentAvailable || inlineOrderInfo?.qr_code" class="flex flex-wrap items-start justify-center gap-3">
                    <Button v-if="inlinePaymentAvailable" @click="openInlinePayment">打开支付入口</Button>
                    <div v-if="inlineOrderInfo?.qr_code" class="rounded-md border border-border p-3 text-center text-xs text-muted-foreground"><ShopPaymentQRCode :value="inlineOrderInfo.qr_code" /></div>
                  </div>
                </div>
                <div v-else class="flex flex-1 items-center justify-center text-sm text-muted-foreground">暂无查询结果</div>
              </section>

            </div>
          </div>
        </section>
      </div>
    </template>
  </ShopShell>
</template>

<style scoped>
@font-face {
  font-family: 'DSEG7 Classic Mini';
  src: url('/fonts/DSEG7ClassicMini-Regular.woff2') format('woff2');
  font-display: block;
}

.shop-order-query-scroll {
  scrollbar-gutter: stable;
}

.shop-order-query-notice {
  overflow-y: auto;
  scrollbar-gutter: stable;
}
</style>
