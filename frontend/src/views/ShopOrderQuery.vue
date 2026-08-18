<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeft, Eye, EyeOff, Loader2 } from 'lucide-vue-next'
import { Button, TooltipButton } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { publicApi } from '@/lib/axios'
import { saveShopOrderToken } from '@/composables/useShopOrderSession'
import ShopShell from '@/components/shop/ShopShell.vue'

type QueryState = 'authorize' | 'recover' | 'reset'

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

const title = computed(() => {
  if (state.value === 'recover') return '找回查询密码'
  if (state.value === 'reset') return '验证并重置查询密码'
  return '查询订单'
})

function responseMessage(value: unknown, fallback: string): string {
  const data = (value as { response?: { data?: { error?: unknown } } } | undefined)?.response?.data
  return typeof data?.error === 'string' ? data.error : fallback
}

function unicodeScalarLength(value: string): number {
  return Array.from(value).length
}

function resetTransientState(): void {
  state.value = 'authorize'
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
  queryPassword.value = ''
  error.value = ''
  notice.value = ''
}

function returnToAuthorization(): void {
  state.value = 'authorize'
  recoveryCode.value = ''
  recoveryID.value = ''
  newPassword.value = ''
  confirmPassword.value = ''
  error.value = ''
  notice.value = ''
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
    notice.value = '查询密码已更新，请使用新密码查询订单。'
  } catch (requestError: unknown) {
    error.value = responseMessage(requestError, '验证码或新密码无效')
  } finally {
    submitting.value = false
  }
}

watch([() => route.query.shop_key, () => route.query.app_id], resetTransientState)
</script>

<template>
  <ShopShell page-test-id="shop-order-query-page" header-test-id="shop-order-query-header" :show-order-query="false" content-class="items-start justify-center p-4 lg:items-stretch">
    <template #header-actions>
      <Button variant="ghost" size="sm" class="h-9 gap-1.5 px-2" @click="returnToShop"><ArrowLeft class="h-4 w-4" />返回商城</Button>
    </template>
    <template #default="{ surfaceStyle }">
      <section data-testid="shop-order-query-card" :style="surfaceStyle" class="app-shell-panel flex w-full max-w-[1320px] flex-col overflow-hidden rounded-lg border border-border shadow-xl">
        <header class="border-b border-border px-5 py-4 sm:px-6">
          <div class="mx-auto w-full max-w-[440px]">
            <h1 class="text-lg font-semibold text-foreground">{{ title }}</h1>
            <p class="mt-1 text-sm text-muted-foreground">
              <span v-if="state === 'authorize'">使用订单号和查询密码查看订单状态与已发放的卡密。</span>
              <span v-else-if="state === 'recover'">验证预留邮箱后，系统会发送一次性验证码。</span>
              <span v-else>验证码仅用于本次重置，更新后所有旧订单会话将失效。</span>
            </p>
          </div>
        </header>
        <div class="flex min-h-0 flex-1 items-center p-5 sm:p-6">
          <div class="mx-auto w-full max-w-[440px]">

      <form v-if="state === 'authorize'" data-testid="shop-order-query-authorize-form" class="space-y-4" @submit.prevent="authorize">
        <div class="space-y-2">
          <Label for="shop-order-query-no">订单号</Label>
          <Input id="shop-order-query-no" v-model="orderNo" autocomplete="off" />
        </div>
        <div class="space-y-2">
          <Label for="shop-order-query-password">查询密码</Label>
          <div class="relative">
            <Input id="shop-order-query-password" v-model="queryPassword" :type="passwordVisible ? 'text' : 'password'" autocomplete="current-password" class="pr-10" />
            <TooltipButton :label="passwordVisible ? '隐藏查询密码' : '显示查询密码'" variant="ghost" size="icon" class="absolute right-0 top-0 h-9 w-9" type="button" @click="passwordVisible = !passwordVisible">
              <EyeOff v-if="passwordVisible" class="h-4 w-4" /><Eye v-else class="h-4 w-4" />
            </TooltipButton>
          </div>
        </div>
        <p v-if="notice" class="text-sm text-muted-foreground">{{ notice }}</p>
        <p v-if="error" data-testid="shop-order-query-error" class="text-sm text-destructive">{{ error }}</p>
        <div class="flex flex-wrap items-center justify-between gap-3 pt-2">
          <Button data-testid="shop-order-forgot-password" type="button" variant="link" class="h-9 px-0" @click="openRecovery">忘记查询密码</Button>
          <Button type="submit" :disabled="submitting"><Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />查询订单</Button>
        </div>
      </form>

      <form v-else-if="state === 'recover'" data-testid="shop-order-query-recovery-form" class="space-y-4" @submit.prevent="requestRecovery">
        <div class="space-y-2"><Label for="shop-order-recovery-no">订单号</Label><Input id="shop-order-recovery-no" v-model="orderNo" autocomplete="off" /></div>
        <div class="space-y-2"><Label for="shop-order-recovery-email">预留邮箱</Label><Input id="shop-order-recovery-email" v-model="email" type="email" autocomplete="email" /></div>
        <p v-if="error" data-testid="shop-order-query-error" class="text-sm text-destructive">{{ error }}</p>
        <div class="flex justify-end gap-2 pt-2"><Button type="button" variant="outline" @click="returnToAuthorization">返回</Button><Button type="submit" :disabled="submitting"><Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />发送验证码</Button></div>
      </form>

      <form v-else data-testid="shop-order-query-reset-form" class="space-y-4" @submit.prevent="resetPassword">
        <p v-if="notice" class="text-sm text-muted-foreground">{{ notice }}</p>
        <div class="space-y-2"><Label for="shop-order-recovery-code">验证码</Label><Input id="shop-order-recovery-code" v-model="recoveryCode" inputmode="numeric" autocomplete="one-time-code" /></div>
        <div class="space-y-2"><Label for="shop-order-new-password">新查询密码</Label><Input id="shop-order-new-password" v-model="newPassword" :type="passwordVisible ? 'text' : 'password'" autocomplete="new-password" /></div>
        <div class="space-y-2"><Label for="shop-order-confirm-password">确认新查询密码</Label><Input id="shop-order-confirm-password" v-model="confirmPassword" :type="passwordVisible ? 'text' : 'password'" autocomplete="new-password" /></div>
        <p v-if="error" data-testid="shop-order-query-error" class="text-sm text-destructive">{{ error }}</p>
        <div class="flex justify-end gap-2 pt-2"><Button type="button" variant="outline" @click="openRecovery">重新发送</Button><Button type="submit" :disabled="submitting"><Loader2 v-if="submitting" class="mr-2 h-4 w-4 animate-spin" />更新密码</Button></div>
      </form>
          </div>
        </div>
      </section>
    </template>
  </ShopShell>
</template>
