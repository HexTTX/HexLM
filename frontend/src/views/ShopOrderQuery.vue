<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeft, Eye, EyeOff, Loader2 } from 'lucide-vue-next'
import { Button, TooltipButton } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { publicApi } from '@/lib/axios'
import { clearShopOrderToken, saveShopOrderToken } from '@/composables/useShopOrderSession'
import ShopShell from '@/components/shop/ShopShell.vue'

type QueryState = 'authorize' | 'recover' | 'reset'
type QueryTab = 'order' | 'email' | 'cache'

interface OrderAccessResponse {
  order_no?: string
  order_token?: string
}

interface RecoveryResponse {
  recovery_id?: string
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
const cachedOrderNos = ref<string[]>([])

function responseMessage(value: unknown, fallback: string): string {
  const data = (value as { response?: { data?: { error?: unknown } } } | undefined)?.response?.data
  return typeof data?.error === 'string' ? data.error : fallback
}

function unicodeScalarLength(value: string): number {
  return Array.from(value).length
}

function resetTransientState(): void {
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
}

function openRecovery(): void {
  state.value = 'recover'
  activeTab.value = 'email'
  queryPassword.value = ''
  error.value = ''
  notice.value = ''
}

function returnToAuthorization(): void {
  state.value = 'authorize'
  activeTab.value = 'order'
  recoveryCode.value = ''
  recoveryID.value = ''
  newPassword.value = ''
  confirmPassword.value = ''
  error.value = ''
  notice.value = ''
}

function refreshCachedOrders(): void {
  if (typeof sessionStorage === 'undefined') {
    cachedOrderNos.value = []
    return
  }

  const prefix = 'hexlm-shop-order-token:'
  const orders: string[] = []
  try {
    for (let index = 0; index < sessionStorage.length; index += 1) {
      const key = sessionStorage.key(index)
      if (key?.startsWith(prefix) && sessionStorage.getItem(key)) orders.push(key.slice(prefix.length))
    }
  } catch {
    cachedOrderNos.value = []
    return
  }
  cachedOrderNos.value = orders.sort()
}

function selectTab(tab: QueryTab): void {
  if (tab === 'order') returnToAuthorization()
  else if (tab === 'email') openRecovery()
  else {
    activeTab.value = 'cache'
    refreshCachedOrders()
  }
}

function openCachedOrder(orderNo: string): void {
  if (!orderNo) return
  router.push(orderResultPath(orderNo)).catch(() => undefined)
}

function clearCachedOrder(orderNo: string): void {
  clearShopOrderToken(orderNo)
  refreshCachedOrders()
}

function orderResultPath(authorizedOrderNo: string): string {
  let shopKey = ''
  if (typeof route.params.shopKey === 'string') {
    shopKey = route.params.shopKey
  } else if (typeof route.query.shop_key === 'string') {
    shopKey = route.query.shop_key
  }
  if (shopKey) return `/shop/${encodeURIComponent(shopKey)}/orders/${encodeURIComponent(authorizedOrderNo)}`
  return `/shop/result?order_no=${encodeURIComponent(authorizedOrderNo)}`
}

function shopPath(): string {
  const shopKey = typeof route.query.shop_key === 'string' ? route.query.shop_key : ''
  if (shopKey) return `/shop/${encodeURIComponent(shopKey)}`
  const appId = typeof route.query.app_id === 'string' ? route.query.app_id : ''
  return appId ? `/shop?app_id=${encodeURIComponent(appId)}` : '/shop'
}

function returnToShop(): void {
  router.push(shopPath()).catch(() => undefined)
}

async function authorize(): Promise<void> {
  if (submitting.value) return
  if (!orderNo.value.trim() || !queryPassword.value) {
    error.value = '请输入订单号和查询密码'
    return
  }
  error.value = ''
  notice.value = ''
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
    refreshCachedOrders()
    await router.push(orderResultPath(authorizedOrderNo))
  } catch (requestError: unknown) {
    error.value = responseMessage(requestError, '订单号或查询密码无效')
  } finally {
    submitting.value = false
  }
}

async function requestRecovery(): Promise<void> {
  if (submitting.value) return
  if (!orderNo.value.trim() || !email.value.trim()) {
    error.value = '请输入订单号和预留邮箱'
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
    error.value = '请输入验证码和新查询密码'
    return
  }
  if (unicodeScalarLength(newPassword.value) < 8 || unicodeScalarLength(newPassword.value) > 64) {
    error.value = '查询密码需为 8-64 个字符'
    return
  }
  if (newPassword.value !== confirmPassword.value) {
    error.value = '两次输入的查询密码不一致'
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
    refreshCachedOrders()
    notice.value = '查询密码已更新，请使用新密码查询订单。'
  } catch (requestError: unknown) {
    error.value = responseMessage(requestError, '验证码或新密码无效')
  } finally {
    submitting.value = false
  }
}

watch([() => route.query.shop_key, () => route.query.app_id], resetTransientState)
onMounted(refreshCachedOrders)
</script>

<template>
  <ShopShell page-test-id="shop-order-query-page" header-test-id="shop-order-query-header" :show-order-query="false" content-class="flex-col items-stretch p-4 lg:p-0 lg:py-4">
    <template #header-actions>
      <Button variant="ghost" size="sm" class="h-9 gap-1.5 px-2" @click="returnToShop"><ArrowLeft class="h-4 w-4" />返回商城</Button>
    </template>
    <template #default="{ surfaceStyle }">
      <div class="mx-auto flex min-h-0 w-full max-w-[1320px] flex-1 flex-col gap-4 lg:px-4">
        <aside data-testid="shop-order-query-notice" :style="surfaceStyle" class="app-shell-panel shrink-0 rounded-lg border border-border px-5 py-4 text-sm text-muted-foreground sm:px-6">
          注意：最多只能查询近5笔订单。
        </aside>
        <section data-testid="shop-order-query-card" :style="surfaceStyle" class="app-shell-panel flex min-h-0 w-full flex-1 flex-col overflow-hidden rounded-lg border border-border shadow-xl">
          <div data-testid="shop-order-query-header-row" class="shrink-0 border-b border-border px-5 pt-5 sm:px-6 sm:pt-6">
            <div role="tablist" aria-label="订单查询方式" class="flex h-10 items-end gap-1">
              <button data-testid="shop-order-query-tab-order" type="button" role="tab" :aria-selected="activeTab === 'order'" :class="{ 'border-primary bg-muted text-foreground': activeTab === 'order', 'border-transparent text-muted-foreground hover:text-foreground': activeTab !== 'order' }" class="h-10 rounded-t-md border-b-2 px-5 text-sm font-semibold transition-colors" @click="selectTab('order')">订单</button>
              <button data-testid="shop-order-query-tab-email" type="button" role="tab" :aria-selected="activeTab === 'email'" :class="{ 'border-primary bg-muted text-foreground': activeTab === 'email', 'border-transparent text-muted-foreground hover:text-foreground': activeTab !== 'email' }" class="h-10 rounded-t-md border-b-2 px-5 text-sm font-semibold transition-colors" @click="selectTab('email')">邮箱</button>
              <button data-testid="shop-order-query-tab-cache" type="button" role="tab" :aria-selected="activeTab === 'cache'" :class="{ 'border-primary bg-muted text-foreground': activeTab === 'cache', 'border-transparent text-muted-foreground hover:text-foreground': activeTab !== 'cache' }" class="h-10 rounded-t-md border-b-2 px-5 text-sm font-semibold transition-colors" @click="selectTab('cache')">缓存</button>
            </div>
          </div>
          <div class="custom-scrollbar flex min-h-0 flex-1 items-start overflow-y-auto p-5 sm:p-6">
            <div class="w-full">
              <form v-if="activeTab === 'order' && state === 'authorize'" data-testid="shop-order-query-authorize-form" class="w-full max-w-none space-y-5" @submit.prevent="authorize">
                <div class="space-y-2">
                  <Label for="shop-order-query-no">订单号</Label>
                  <Input id="shop-order-query-no" v-model="orderNo" placeholder="请输入订单编号" autocomplete="off" />
                </div>
                <div class="space-y-2">
                  <Label for="shop-order-query-password">查询密码</Label>
                  <div class="relative">
                    <Input id="shop-order-query-password" v-model="queryPassword" placeholder="请输入查询密码" :type="passwordVisible ? 'text' : 'password'" autocomplete="current-password" class="pr-10" />
                    <TooltipButton :label="passwordVisible ? '隐藏查询密码' : '显示查询密码'" variant="ghost" size="icon" class="absolute right-0 top-0 h-9 w-9" type="button" @click="passwordVisible = !passwordVisible">
                      <EyeOff v-if="passwordVisible" class="h-4 w-4" /><Eye v-else class="h-4 w-4" />
                    </TooltipButton>
                  </div>
                </div>
                <p v-if="notice" class="text-sm text-muted-foreground">{{ notice }}</p>
                <p v-if="error" data-testid="shop-order-query-error" class="text-sm text-destructive">{{ error }}</p>
                <div class="flex flex-wrap items-center gap-2 pt-2">
                  <Button type="submit" :disabled="submitting"><Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />立即查询</Button>
                  <Button type="button" variant="outline" :disabled="submitting" @click="resetTransientState">重置</Button>
                  <Button data-testid="shop-order-forgot-password" type="button" variant="link" class="ml-1 h-9 px-0" @click="openRecovery">忘记查询密码</Button>
                </div>
              </form>

              <form v-else-if="activeTab === 'email' && state === 'recover'" data-testid="shop-order-query-recovery-form" class="w-full max-w-none space-y-5" @submit.prevent="requestRecovery">
                <div class="space-y-2"><Label for="shop-order-recovery-no">订单号</Label><Input id="shop-order-recovery-no" v-model="orderNo" placeholder="请输入订单编号" autocomplete="off" /></div>
                <div class="space-y-2"><Label for="shop-order-recovery-email">预留邮箱</Label><Input id="shop-order-recovery-email" v-model="email" placeholder="请输入预留邮箱地址" type="email" autocomplete="email" /></div>
                <p v-if="error" data-testid="shop-order-query-error" class="text-sm text-destructive">{{ error }}</p>
                <div class="flex justify-start gap-2 pt-2"><Button type="submit" :disabled="submitting"><Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />发送验证码</Button><Button type="button" variant="outline" @click="returnToAuthorization">返回订单查询</Button></div>
              </form>

              <form v-else-if="activeTab === 'email' && state === 'reset'" data-testid="shop-order-query-reset-form" class="w-full max-w-none space-y-5" @submit.prevent="resetPassword">
                <p v-if="notice" class="text-sm text-muted-foreground">{{ notice }}</p>
                <div class="space-y-2"><Label for="shop-order-recovery-code">验证码</Label><Input id="shop-order-recovery-code" v-model="recoveryCode" inputmode="numeric" autocomplete="one-time-code" /></div>
                <div class="space-y-2"><Label for="shop-order-new-password">新查询密码</Label><Input id="shop-order-new-password" v-model="newPassword" :type="passwordVisible ? 'text' : 'password'" autocomplete="new-password" /></div>
                <div class="space-y-2"><Label for="shop-order-confirm-password">确认新查询密码</Label><Input id="shop-order-confirm-password" v-model="confirmPassword" :type="passwordVisible ? 'text' : 'password'" autocomplete="new-password" /></div>
                <p v-if="error" data-testid="shop-order-query-error" class="text-sm text-destructive">{{ error }}</p>
                <div class="flex justify-start gap-2 pt-2"><Button type="button" variant="outline" @click="openRecovery">重新发送</Button><Button type="submit" :disabled="submitting"><Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />更新密码</Button></div>
              </form>

              <div v-else data-testid="shop-order-query-cache" class="space-y-4">
                <p class="text-sm text-muted-foreground">当前浏览器中保存的订单授权会话仅在本次会话有效。</p>
                <div v-if="cachedOrderNos.length" class="divide-y divide-border rounded-md border border-border">
                  <div v-for="cachedOrderNo in cachedOrderNos" :key="cachedOrderNo" class="flex items-center justify-between gap-3 px-4 py-3">
                    <span class="font-mono text-sm text-foreground">{{ cachedOrderNo }}</span>
                    <div class="flex shrink-0 items-center gap-2"><Button size="sm" @click="openCachedOrder(cachedOrderNo)">查看订单</Button><Button size="sm" variant="ghost" @click="clearCachedOrder(cachedOrderNo)">清除</Button></div>
                  </div>
                </div>
                <p v-else class="rounded-md border border-dashed border-border p-8 text-center text-sm text-muted-foreground">暂无缓存订单</p>
              </div>
            </div>
          </div>
        </section>
      </div>
    </template>
  </ShopShell>
</template>
