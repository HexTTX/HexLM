<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Eye, EyeOff, Loader2, Megaphone, ShoppingCart } from 'lucide-vue-next'
import { Button, TooltipButton } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import ListErrorState from '@/components/ListErrorState.vue'
import ListEmptyState from '@/components/ListEmptyState.vue'
import ListLoadingState from '@/components/ListLoadingState.vue'
import FilterTabs from '@/components/FilterTabs.vue'
import { publicApi } from '@/lib/axios'
import { formatMoney, formatTime } from '@/utils/formatters'
import { clearShopOrderToken, readShopOrderToken, saveShopOrderToken } from '@/composables/useShopOrderSession'
import ShopPaymentQRCode from '@/components/shop/ShopPaymentQRCode.vue'
import ShopShell from '@/components/shop/ShopShell.vue'
import {
  isSuccessfulShopOrder,
  isTerminalShopOrder,
  shopOrderStatusLabel,
} from '@/components/shop/shopOrderPresentation'
import {
  productVisualIcon,
  productVisualStyle,
  productVisualTheme,
} from '@/components/shop/shopProductVisuals'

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
  max_quantity_per_order?: number
  stock?: number
  sold?: number
  has_discount?: boolean
  promotion_id?: string
  display_amount_minor?: number
  currency?: string
  quote_expires_at?: string
  checkout_available?: boolean
  checkout_unavailable_code?: string
}

interface ShopProductsResponse {
  products?: ShopProduct[]
  checkout_available?: boolean
}

interface ShopChannel {
  id: string
  name: string
  code: string
  icon?: string
  min_amount?: string
  max_amount?: string
}

interface ShopChannelsResponse {
  channels?: ShopChannel[]
}

interface ShopOrderCreateResponse {
  order_no: string
  shop_key?: string
  currency?: string
  total_amount_minor?: number
  total_amount?: string
  payment_init_status?: string
  order_token?: string
  token?: string
  pay_url?: string
  qr_code?: string
  expires_at?: string
  status?: string
  fulfillment_status?: string
  card_code?: string
  notifications?: Record<string, string>
  notification_status?: string
}

interface ShopCheckoutChallengeResponse {
  challenge_id: string
  image: string
  expires_in: number
}

interface ShopCheckoutChallengePassResponse {
  checkout_pass: string
  expires_in: number
}

interface ShopQuoteChangedError {
  error?: string
  code?: string
  promotion_id?: string
  display_amount_minor?: number
  currency?: string
  quote_expires_at?: string
  checkout_available?: boolean
  checkout_unavailable_code?: string
}

type ProductTypeFilter = 'all' | 'time' | 'points' | 'combo' | 'unbind'

const productTypeOptions = [
  { value: 'all', label: '全部' },
  { value: 'time', label: '时长' },
  { value: 'points', label: '点数' },
  { value: 'combo', label: '套餐' },
  { value: 'unbind', label: '换绑' },
] as const

function responseErrorMessage(error: unknown, fallback: string): string {
  if (!error || typeof error !== 'object') return fallback
  const response = (error as { response?: { data?: { error?: unknown } } }).response
  const message = response?.data?.error
  if (typeof message === 'string' && message) return message
  if (error instanceof Error && error.message) return error.message
  return fallback
}

function responseStatus(error: unknown): number | undefined {
  if (!error || typeof error !== 'object') return undefined
  const status = (error as { response?: { status?: unknown } }).response?.status
  return typeof status === 'number' ? status : undefined
}

function responseErrorCode(error: unknown): string {
  if (!error || typeof error !== 'object') return ''
  const code = (error as { response?: { data?: { code?: unknown } } }).response?.data?.code
  return typeof code === 'string' ? code : ''
}

function responseErrorData(error: unknown): ShopQuoteChangedError | undefined {
  if (!error || typeof error !== 'object') return undefined
  const data = (error as { response?: { data?: unknown } }).response?.data
  if (!data || typeof data !== 'object') return undefined
  return data as ShopQuoteChangedError
}

type ShopParams = {
  shop_key?: string
  app_id?: string
}

const route = useRoute()
const router = useRouter()
const products = ref<ShopProduct[]>([])
const loadingProducts = ref(true)
const productsError = ref('')
const checkoutAvailable = ref(false)
const channels = ref<ShopChannel[]>([])
const loadingChannels = ref(false)
const channelsError = ref('')
const checkoutOpen = ref(false)
const checkoutProduct = ref<ShopProduct | null>(null)
const checkoutEmail = ref('')
const checkoutPassword = ref('')
const checkoutPasswordConfirm = ref('')
const checkoutChannel = ref('')
const checkoutQuantity = ref(1)
const checkoutPass = ref('')
const checkoutChallenge = ref<ShopCheckoutChallengeResponse | null>(null)
const checkoutChallengeAnswer = ref('')
const checkoutChallengeLoading = ref(false)
const checkoutError = ref('')
const checkoutSubmitting = ref(false)
const showCheckoutPassword = ref(false)
const checkoutResult = ref<ShopOrderCreateResponse | null>(null)
const checkoutOrderToken = ref('')
const productTypeFilter = ref<ProductTypeFilter>('all')
const visibleProducts = computed(() => {
  if (productTypeFilter.value === 'all') return products.value
  return products.value.filter(product => (product.type || 'combo') === productTypeFilter.value)
})
const hasProducts = computed(() => visibleProducts.value.length > 0)
const productGridStyle = computed(() => ({
  '--shop-product-grid-rows': String(Math.min(Math.max(Math.ceil(visibleProducts.value.length / 4), 2), 3)),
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

function shopParamsIdentity(params: ShopParams | null): string {
  if (!params) return ''
  if (params.shop_key) return `shop_key:${params.shop_key}`
  return params.app_id ? `app_id:${params.app_id}` : ''
}

const shopParamsKey = computed(() => shopParamsIdentity(shopParams.value))

let productsRequestId = 0

async function loadProducts(): Promise<void> {
  const params = shopParams.value
  const paramsKey = shopParamsIdentity(params)
  const requestId = ++productsRequestId
  loadingProducts.value = true
  productsError.value = ''
  products.value = []
  checkoutAvailable.value = false

  if (!params) {
    loadingProducts.value = false
    productsError.value = '缺少商城参数'
    return
  }

  try {
    const response = await publicApi.get<ShopProductsResponse>('/api/shop/products', {
      params,
      timeout: 15000,
    })
    if (requestId !== productsRequestId || paramsKey !== shopParamsKey.value) return
    products.value = Array.isArray(response.data.products) ? response.data.products : []
    checkoutAvailable.value = response.data.checkout_available === true
  } catch {
    if (requestId === productsRequestId && paramsKey === shopParamsKey.value) {
      productsError.value = '商品列表暂时不可用，请稍后重试'
    }
  } finally {
    if (requestId === productsRequestId && paramsKey === shopParamsKey.value) loadingProducts.value = false
  }
}

const PAYMENT_POLL_INTERVAL_MS = 2000
const DELIVERY_NOTIFICATION_POLL_INTERVAL_MS = 10000
const DELIVERY_NOTIFICATION_POLL_MAX_DURATION_MS = 120000
const PAYMENT_POLL_MAX_BACKOFF_MS = 16000

let channelsRequestId = 0
let checkoutSubmissionRequestId = 0
let checkoutPollRequestId = 0
let checkoutPollTimer: number | undefined
let checkoutNotificationPollStartedAt = 0
let checkoutPollFailures = 0
let checkoutPollInFlight = false
let checkoutPollingActive = false

function isTerminalOrder(result: Pick<ShopOrderCreateResponse, 'status'> | null): boolean {
  return isTerminalShopOrder(result)
}

function isSuccessfulOrder(result: ShopOrderCreateResponse | null): boolean {
  return isSuccessfulShopOrder(result)
}

const checkoutPaymentStatus = computed(() => {
  return checkoutResult.value ? shopOrderStatusLabel(checkoutResult.value) : ''
})

function stopCheckoutPolling(): void {
  if (checkoutPollTimer !== undefined) window.clearTimeout(checkoutPollTimer)
  checkoutPollTimer = undefined
  checkoutNotificationPollStartedAt = 0
  checkoutPollFailures = 0
  checkoutPollInFlight = false
  checkoutPollingActive = false
  checkoutPollRequestId += 1
}

function pendingOrderExpired(result: Pick<ShopOrderCreateResponse, 'status' | 'expires_at'>): boolean {
  if (result.status !== 'pending' || !result.expires_at) return false
  const expiresAt = Date.parse(result.expires_at)
  return Number.isFinite(expiresAt) && Date.now() >= expiresAt
}

function deliveryNotificationStatus(result: ShopOrderCreateResponse): string {
  return result.notifications?.['order.delivered']
    || result.notifications?.delivery
    || result.notification_status
    || ''
}

function deliveryNotificationComplete(result: ShopOrderCreateResponse): boolean {
  return ['sent', 'manual_review'].includes(deliveryNotificationStatus(result))
}

function checkoutNotificationPollingExpired(): boolean {
  return checkoutNotificationPollStartedAt > 0
    && Date.now() - checkoutNotificationPollStartedAt >= DELIVERY_NOTIFICATION_POLL_MAX_DURATION_MS
}

function clearCheckoutPaymentPresentation(): void {
  const result = checkoutResult.value
  if (!result || (!result.pay_url && !result.qr_code)) return
  const withoutPaymentPresentation = { ...result }
  delete withoutPaymentPresentation.pay_url
  delete withoutPaymentPresentation.qr_code
  checkoutResult.value = withoutPaymentPresentation
}

function hasActiveCheckoutPaymentPresentation(result: ShopOrderCreateResponse): boolean {
  return result.status === 'pending'
    && result.payment_init_status === 'ready'
    && !pendingOrderExpired(result)
    && !!(result.pay_url || result.qr_code)
}

function checkoutRequiresManualRefresh(result: ShopOrderCreateResponse): boolean {
  if (result.status === 'paid') {
    return ['failed', 'manual_review'].includes(result.fulfillment_status || '')
  }
  return ['delivered', 'completed'].includes(result.status || '') && !isSuccessfulOrder(result)
}

const checkoutPaymentPresentationAvailable = computed(() => {
  const result = checkoutResult.value
  return !!result && hasActiveCheckoutPaymentPresentation(result)
})

function nextCheckoutPollDelay(result: ShopOrderCreateResponse): number | undefined {
  if (checkoutRequiresManualRefresh(result)) {
    checkoutNotificationPollStartedAt = 0
    return undefined
  }
  if (!isSuccessfulOrder(result)) {
    checkoutNotificationPollStartedAt = 0
    return PAYMENT_POLL_INTERVAL_MS
  }
  if (checkoutNotificationPollStartedAt === 0) checkoutNotificationPollStartedAt = Date.now()
  if (deliveryNotificationComplete(result) || checkoutNotificationPollingExpired()) return undefined
  return DELIVERY_NOTIFICATION_POLL_INTERVAL_MS
}

function scheduleCheckoutPoll(delay?: number): void {
  const result = checkoutResult.value
  if (!checkoutPollingActive || !checkoutOpen.value || !result || isTerminalOrder(result)) {
    stopCheckoutPolling()
    return
  }
  if (pendingOrderExpired(result)) {
    clearCheckoutPaymentPresentation()
    stopCheckoutPolling()
    return
  }
  if (!checkoutOrderToken.value && !readShopOrderToken(result.order_no)) {
    stopCheckoutPolling()
    return
  }
  const phaseDelay = nextCheckoutPollDelay(result)
  if (phaseDelay === undefined) {
    stopCheckoutPolling()
    return
  }
  const nextDelay = delay ?? phaseDelay
  if (checkoutPollTimer !== undefined) window.clearTimeout(checkoutPollTimer)
  checkoutPollTimer = window.setTimeout(() => { refreshCheckoutOrder().catch(() => undefined) }, nextDelay)
}

function startCheckoutPolling(): void {
  stopCheckoutPolling()
  if (!checkoutResult.value || !checkoutOrderToken.value || !checkoutOpen.value) return
  checkoutPollingActive = true
  scheduleCheckoutPoll()
}

async function refreshCheckoutOrder(): Promise<void> {
  const result = checkoutResult.value
  const currentToken = checkoutOrderToken.value || (result ? readShopOrderToken(result.order_no) : '')
  if (!checkoutPollingActive || !result || !currentToken) {
    stopCheckoutPolling()
    return
  }

  const currentOrderNo = result.order_no
  const requestId = ++checkoutPollRequestId
  checkoutPollInFlight = true
  try {
    const response = await publicApi.get<ShopOrderCreateResponse>(`/api/shop/orders/${encodeURIComponent(currentOrderNo)}`, {
      headers: { Authorization: `Bearer ${currentToken}`, 'Cache-Control': 'no-store' },
    })
    const currentResult = checkoutResult.value
    if (requestId !== checkoutPollRequestId || !checkoutOpen.value || currentResult?.order_no !== currentOrderNo) return

    const currentWithoutPaymentPresentation = { ...currentResult }
    delete currentWithoutPaymentPresentation.pay_url
    delete currentWithoutPaymentPresentation.qr_code
    checkoutResult.value = { ...currentWithoutPaymentPresentation, ...response.data, order_no: currentOrderNo }
    checkoutPollFailures = 0
    checkoutError.value = ''
    scheduleCheckoutPoll()
  } catch (error: unknown) {
    if (requestId !== checkoutPollRequestId || checkoutResult.value?.order_no !== currentOrderNo) return

    if (responseStatus(error) === 401) {
      clearShopOrderToken(currentOrderNo)
      checkoutOrderToken.value = ''
      checkoutError.value = '订单访问已失效，请使用订单号和查询密码重新授权。'
      stopCheckoutPolling()
      return
    }

    checkoutPollFailures += 1
    checkoutError.value = '支付状态暂时不可用，正在重试。'
    const baseInterval = isSuccessfulOrder(checkoutResult.value)
      ? DELIVERY_NOTIFICATION_POLL_INTERVAL_MS
      : PAYMENT_POLL_INTERVAL_MS
    const retryDelay = Math.min(baseInterval * 2 ** checkoutPollFailures, PAYMENT_POLL_MAX_BACKOFF_MS)
    scheduleCheckoutPoll(retryDelay)
  } finally {
    if (requestId === checkoutPollRequestId) checkoutPollInFlight = false
  }
}

function resetCheckoutForShopChange(): void {
  checkoutSubmissionRequestId += 1
  channelsRequestId += 1
  stopCheckoutPolling()
  checkoutOpen.value = false
  checkoutSubmitting.value = false
  checkoutProduct.value = null
  checkoutEmail.value = ''
  checkoutPassword.value = ''
  checkoutPasswordConfirm.value = ''
  checkoutChannel.value = ''
  checkoutError.value = ''
  checkoutResult.value = null
  checkoutOrderToken.value = ''
  showCheckoutPassword.value = false
  channels.value = []
  channelsError.value = ''
  loadingChannels.value = false
}

async function loadChannels(product: ShopProduct | null = checkoutProduct.value): Promise<void> {
  const params = shopParams.value
  const paramsKey = shopParamsIdentity(params)
  const productID = product?.id || ''
  const requestId = ++channelsRequestId

  if (!params || !productID) {
    channels.value = []
    checkoutChannel.value = ''
    loadingChannels.value = false
    return
  }

  loadingChannels.value = true
  channelsError.value = ''
  try {
    const response = await publicApi.get<ShopChannelsResponse>('/api/shop/channels', {
      params: { ...params, product_id: productID, quantity: checkoutQuantity.value },
      timeout: 10000,
    })
    if (requestId !== channelsRequestId || paramsKey !== shopParamsKey.value || checkoutProduct.value?.id !== productID) return

    const nextChannels = Array.isArray(response.data.channels) ? response.data.channels : []
    channels.value = nextChannels
    if (!nextChannels.some(channel => channel.id === checkoutChannel.value)) {
      checkoutChannel.value = nextChannels[0]?.id || ''
    }
  } catch {
    if (requestId !== channelsRequestId || paramsKey !== shopParamsKey.value || checkoutProduct.value?.id !== productID) return
    channelsError.value = '收款渠道暂时不可用，请稍后重试'
    channels.value = []
    checkoutChannel.value = ''
  } finally {
    if (requestId === channelsRequestId && paramsKey === shopParamsKey.value && checkoutProduct.value?.id === productID) loadingChannels.value = false
  }
}

function openCheckout(product: ShopProduct): void {
  if (!isProductCheckoutAvailable(product)) return
  checkoutProduct.value = product
  checkoutEmail.value = ''
  checkoutPassword.value = ''
  checkoutPasswordConfirm.value = ''
  checkoutQuantity.value = 1
  checkoutPass.value = ''
  checkoutChallenge.value = null
  checkoutChallengeAnswer.value = ''
  checkoutChallengeLoading.value = false
  checkoutError.value = ''
  checkoutResult.value = null
  checkoutOrderToken.value = ''
  showCheckoutPassword.value = false
  channels.value = []
  checkoutChannel.value = ''
  checkoutOpen.value = true
  loadChannels(product).catch(() => undefined)
}

function isProductCheckoutAvailable(product: ShopProduct): boolean {
  return checkoutAvailable.value && product.checkout_available !== false
}

function productMaximumQuantity(product: ShopProduct): number {
  const maximum = Number(product.max_quantity_per_order ?? 1)
  return Number.isSafeInteger(maximum) && maximum > 0 ? maximum : 1
}

const checkoutDisplayAmount = computed(() => {
  const product = checkoutProduct.value
  const unitAmountMinor = product ? productDisplayAmountMinor(product) : undefined
  const quantity = Number(checkoutQuantity.value)
  if (unitAmountMinor === undefined || !Number.isSafeInteger(quantity) || quantity < 1) return undefined
  const amount = unitAmountMinor * quantity
  return Number.isSafeInteger(amount) ? amount / 100 : undefined
})

function productDisplayAmountMinor(product: ShopProduct): number | undefined {
  if (typeof product.display_amount_minor === 'number' && Number.isSafeInteger(product.display_amount_minor) && product.display_amount_minor >= 0) {
    return product.display_amount_minor
  }
  if (!Number.isFinite(product.price) || product.price < 0) return undefined
  const fallback = Math.round(product.price * 100)
  return Number.isSafeInteger(fallback) && fallback >= 0 ? fallback : undefined
}

function refreshChannelsForCheckoutQuantity(): void {
  if (checkoutProduct.value) loadChannels(checkoutProduct.value).catch(() => undefined)
}

function unicodeScalarLength(value: string): number {
  return Array.from(value).length
}

function closeCheckout(): void {
  if (checkoutSubmitting.value) return
  stopCheckoutPolling()
  checkoutOpen.value = false
}

interface CheckoutSubmission {
  params: ShopParams
  product: ShopProduct
  email: string
  channelID: string
  quantity: number
  displayAmountMinor: number
}

function challengePayload(submission: CheckoutSubmission): Record<string, string | number | undefined> {
  return {
    ...submission.params,
    product_id: submission.product.id,
    buyer_email: submission.email,
    promotion_id: submission.product.promotion_id || '',
    display_amount_minor: submission.displayAmountMinor,
    quantity: submission.quantity,
  }
}

async function requestCheckoutChallenge(submission: CheckoutSubmission): Promise<void> {
  checkoutChallengeLoading.value = true
  checkoutPass.value = ''
  try {
    const response = await publicApi.post<ShopCheckoutChallengeResponse>('/api/shop/checkout-challenges', challengePayload(submission), {
      timeout: 10000,
      headers: { 'Cache-Control': 'no-store' },
    })
    checkoutChallenge.value = response.data
    checkoutChallengeAnswer.value = ''
    checkoutError.value = '请完成图形验证后继续下单'
  } catch (error: unknown) {
    checkoutChallenge.value = null
    checkoutError.value = responseErrorMessage(error, '暂时无法获取图形验证码，请稍后重试')
  } finally {
    checkoutChallengeLoading.value = false
  }
}

async function verifyCheckoutChallenge(): Promise<void> {
  const submission = prepareCheckoutSubmission()
  const challenge = checkoutChallenge.value
  if (!submission || !challenge || checkoutChallengeLoading.value) return
  if (!checkoutChallengeAnswer.value.trim()) {
    checkoutError.value = '请输入图形验证码'
    return
  }
  checkoutChallengeLoading.value = true
  try {
    const response = await publicApi.post<ShopCheckoutChallengePassResponse>('/api/shop/checkout-challenges/verify', {
      ...challengePayload(submission),
      challenge_id: challenge.challenge_id,
      answer: checkoutChallengeAnswer.value,
    }, { timeout: 10000, headers: { 'Cache-Control': 'no-store' } })
    checkoutPass.value = response.data.checkout_pass
    checkoutChallenge.value = null
    checkoutChallengeAnswer.value = ''
    await submitCheckout()
  } catch (error: unknown) {
    checkoutPass.value = ''
    checkoutError.value = responseErrorMessage(error, '验证码错误或已过期，请刷新后重试')
  } finally {
    checkoutChallengeLoading.value = false
  }
}

function prepareCheckoutSubmission(): CheckoutSubmission | null {
  const params = shopParams.value
  const product = checkoutProduct.value
  if (!product || !params || checkoutSubmitting.value) return null
  if (!isProductCheckoutAvailable(product)) {
    checkoutError.value = '商城购买功能暂未开放'
    return null
  }
  checkoutError.value = ''
  const email = checkoutEmail.value.trim()
  if (!email || !email.includes('@')) {
    checkoutError.value = '请输入有效的邮箱地址'
    return null
  }
  const passwordLength = unicodeScalarLength(checkoutPassword.value)
  if (passwordLength < 8 || passwordLength > 64) {
    checkoutError.value = '查询密码需为 8-64 个字符'
    return null
  }
  if (checkoutPassword.value !== checkoutPasswordConfirm.value) {
    checkoutError.value = '两次输入的查询密码不一致'
    return null
  }
  if (!checkoutChannel.value) {
    checkoutError.value = '请选择收款渠道'
    return null
  }
  const quantity = Number(checkoutQuantity.value)
  if (!Number.isSafeInteger(quantity) || quantity < 1 || quantity > productMaximumQuantity(product)) {
    checkoutError.value = '购买数量超过商品单笔上限'
    return null
  }
  const unitAmountMinor = productDisplayAmountMinor(product)
  if (unitAmountMinor === undefined || unitAmountMinor > Number.MAX_SAFE_INTEGER / quantity) {
    checkoutError.value = '商品报价暂不可用，请刷新商品列表后重试'
    return null
  }
  return { params, product, email, channelID: checkoutChannel.value, quantity, displayAmountMinor: unitAmountMinor * quantity }
}

function isCurrentCheckoutSubmission(requestId: number, paramsKey: string): boolean {
  return requestId === checkoutSubmissionRequestId && paramsKey === shopParamsKey.value
}

function storeCheckoutResult(result: ShopOrderCreateResponse): void {
  checkoutResult.value = result
  const orderToken = result.order_token || result.token || ''
  if (!orderToken) return
  checkoutOrderToken.value = orderToken
  saveShopOrderToken(result.order_no, orderToken)
  startCheckoutPolling()
}

function withLatestQuote(product: ShopProduct, quote: ShopQuoteChangedError): ShopProduct {
  const next = { ...product }
  next.promotion_id = quote.promotion_id ?? product.promotion_id
  next.display_amount_minor = typeof quote.display_amount_minor === 'number'
    ? quote.display_amount_minor
    : product.display_amount_minor
  next.currency = quote.currency ?? product.currency
  next.quote_expires_at = quote.quote_expires_at ?? product.quote_expires_at
  next.checkout_available = quote.checkout_available ?? product.checkout_available
  next.checkout_unavailable_code = quote.checkout_unavailable_code ?? product.checkout_unavailable_code
  return next
}

function applyQuoteToCurrentCheckoutProduct(quote: ShopQuoteChangedError): boolean {
  const product = checkoutProduct.value
  if (!product) return false
  checkoutProduct.value = {
    ...withLatestQuote(product, quote),
    price: typeof quote.display_amount_minor === 'number' ? quote.display_amount_minor / 100 : product.price,
  }
  return true
}

async function refreshCheckoutQuote(requestId: number, paramsKey: string, quote: ShopQuoteChangedError | undefined): Promise<void> {
  const productID = checkoutProduct.value?.id
  checkoutError.value = '商品价格已变化，正在刷新最新报价，请重新提交'
  await loadProducts()
  if (!isCurrentCheckoutSubmission(requestId, paramsKey)) return

  const refreshedProduct = productID ? products.value.find(product => product.id === productID) : undefined
  if (refreshedProduct) {
    checkoutProduct.value = quote ? withLatestQuote(refreshedProduct, quote) : refreshedProduct
    checkoutError.value = '商品价格已变化，已刷新最新报价，请确认后重新提交'
    await loadChannels(checkoutProduct.value)
    return
  }
  if (quote && applyQuoteToCurrentCheckoutProduct(quote)) {
    checkoutError.value = '商品价格已变化，已刷新最新报价，请确认后重新提交'
    await loadChannels(checkoutProduct.value)
    return
  }
  checkoutProduct.value = null
  checkoutError.value = '商品已下架，请重新选择商品'
}

async function submitCheckout(): Promise<void> {
  const submission = prepareCheckoutSubmission()
  if (!submission) return
  const paramsKey = shopParamsIdentity(submission.params)
  const requestId = ++checkoutSubmissionRequestId
  checkoutSubmitting.value = true
  try {
    const response = await publicApi.post<ShopOrderCreateResponse>('/api/shop/orders', {
      ...submission.params,
      product_id: submission.product.id,
      buyer_email: submission.email,
      query_password: checkoutPassword.value,
      payment_channel_id: submission.channelID,
      promotion_id: submission.product.promotion_id || '',
      display_amount_minor: submission.displayAmountMinor,
      quantity: submission.quantity,
      checkout_pass: checkoutPass.value || undefined,
    }, { timeout: 15000, headers: { 'Cache-Control': 'no-store' } })
    if (isCurrentCheckoutSubmission(requestId, paramsKey)) storeCheckoutResult(response.data)
  } catch (error: unknown) {
    if (!isCurrentCheckoutSubmission(requestId, paramsKey)) return
    if (responseStatus(error) === 503 && responseErrorCode(error) === 'checkout_unavailable') {
      checkoutAvailable.value = false
      checkoutError.value = '商城购买功能暂未开放'
      return
    }
    if (responseStatus(error) === 409 && responseErrorCode(error) === 'price_changed') {
      await refreshCheckoutQuote(requestId, paramsKey, responseErrorData(error))
      return
    }
    if (responseStatus(error) === 403 && responseErrorCode(error) === 'checkout_challenge_required') {
      await requestCheckoutChallenge(submission)
      return
    }
    checkoutError.value = responseErrorMessage(error, '暂时无法创建订单，请稍后重试')
  } finally {
    if (requestId === checkoutSubmissionRequestId) checkoutSubmitting.value = false
  }
}

function openPayment(): void {
  const result = checkoutResult.value
  if (!result || !hasActiveCheckoutPaymentPresentation(result)) return
  const payURL = result.pay_url
  if (!payURL || !/^https:\/\//i.test(payURL)) return
  window.open(payURL, '_blank', 'noopener,noreferrer')
}

function viewCheckoutOrder(): void {
  if (!checkoutResult.value?.order_no) return
  const shopKey = checkoutResult.value.shop_key || shopParams.value?.shop_key
  if (!shopKey) return
  stopCheckoutPolling()
  checkoutOpen.value = false
  router.push(`/shop/${encodeURIComponent(shopKey)}/orders/${encodeURIComponent(checkoutResult.value.order_no)}`).catch(() => undefined)
}

watch(shopParamsKey, () => {
  resetCheckoutForShopChange()
  loadProducts().catch(() => undefined)
}, { immediate: true })

watch(checkoutOpen, isOpen => {
  if (!isOpen) stopCheckoutPolling()
})

function handleCheckoutVisibilityChange(): void {
  if (document.visibilityState !== 'visible' || !checkoutPollingActive || checkoutPollInFlight) return
  if (checkoutPollTimer !== undefined) window.clearTimeout(checkoutPollTimer)
  checkoutPollTimer = undefined
  refreshCheckoutOrder().catch(() => undefined)
}

onMounted(() => {
  document.addEventListener('visibilitychange', handleCheckoutVisibilityChange)
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', handleCheckoutVisibilityChange)
  stopCheckoutPolling()
})
</script>

<template>
  <ShopShell content-class="flex-col py-4">
    <template #default="{ surfaceStyle }">
      <div class="mx-auto flex min-h-0 w-full max-w-[1320px] flex-1 flex-col gap-4 px-4">
      <div data-testid="shop-card-top" :style="surfaceStyle" class="app-shell-panel flex min-h-0 flex-[3] flex-col overflow-hidden rounded-lg border border-border">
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
      <div data-testid="shop-card-bottom" :style="surfaceStyle" class="app-shell-panel flex min-h-0 flex-[7] flex-col overflow-hidden rounded-lg border border-border">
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
          <span v-if="!loadingProducts && !productsError && !checkoutAvailable" data-testid="shop-checkout-unavailable" class="hidden shrink-0 text-xs text-muted-foreground md:block">商城购买功能暂未开放</span>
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
              v-for="product in visibleProducts"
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
                  <Button
                    data-testid="shop-product-buy"
                    class="mt-3 h-8 w-full text-xs"
                    size="sm"
                    :disabled="loadingChannels || !isProductCheckoutAvailable(product)"
                    @click="openCheckout(product)"
                  >
                    <ShoppingCart class="mr-1.5 h-3.5 w-3.5" aria-hidden="true" />
                    {{ isProductCheckoutAvailable(product) ? '立即购买' : '暂未开放' }}
                  </Button>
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
    </template>
  </ShopShell>

  <Dialog :open="checkoutOpen" @update:open="value => value ? (checkoutOpen = true) : closeCheckout()">
      <DialogContent
        data-testid="shop-checkout-dialog"
        class="max-w-[520px] max-sm:bottom-0 max-sm:top-auto max-sm:w-full max-sm:max-w-none max-sm:translate-y-0 max-sm:rounded-t-lg max-sm:rounded-b-none sm:max-w-[560px]"
      >
        <DialogHeader>
          <DialogTitle>购买商品</DialogTitle>
          <DialogDescription>一单一件，支付后自动发放卡密。订单号和查询密码请妥善保存。</DialogDescription>
        </DialogHeader>

        <div v-if="checkoutResult" data-testid="shop-checkout-result" class="space-y-4">
            <div class="rounded-md border border-border bg-muted/30 p-4 text-sm">
              <div class="flex items-center justify-between"><span class="text-muted-foreground">订单号</span><span class="font-mono">{{ checkoutResult.order_no }}</span></div>
            <div class="mt-2 flex items-center justify-between gap-3"><span class="text-muted-foreground">支付状态</span><span class="text-right">{{ checkoutPaymentStatus }}</span></div>
            <div v-if="checkoutResult.total_amount" class="mt-2 flex items-center justify-between"><span class="text-muted-foreground">应付金额</span><span class="font-semibold text-primary">¥{{ checkoutResult.total_amount }}</span></div>
          </div>
          <div v-if="checkoutPaymentPresentationAvailable" class="space-y-3">
            <Button v-if="checkoutResult.pay_url" class="w-full" @click="openPayment">打开支付入口</Button>
            <div v-if="checkoutResult.qr_code" data-testid="shop-checkout-payment-qr" class="rounded-md border border-border p-3 text-center text-xs text-muted-foreground">
              <p>请使用支付应用扫描二维码完成支付</p>
              <ShopPaymentQRCode class="mt-2" :value="checkoutResult.qr_code" />
            </div>
          </div>
          <p v-else-if="checkoutResult.status === 'pending' && !pendingOrderExpired(checkoutResult)" class="text-sm text-muted-foreground">支付入口确认中，请稍后在订单结果页查看。</p>
          <p v-if="checkoutError" data-testid="shop-checkout-result-error" class="text-sm text-destructive">{{ checkoutError }}</p>
          <DialogFooter>
            <Button variant="outline" @click="checkoutOpen = false">关闭</Button>
            <Button @click="viewCheckoutOrder">查看订单</Button>
          </DialogFooter>
        </div>

        <form v-else class="space-y-4" @submit.prevent="submitCheckout">
          <div v-if="checkoutProduct" class="rounded-md border border-border bg-muted/30 p-3 text-sm">
            <div class="flex items-center justify-between gap-3"><span class="truncate font-medium">{{ checkoutProduct.name }}</span><span class="shrink-0 font-semibold text-primary">{{ checkoutDisplayAmount === undefined ? formatMoney(checkoutProduct.price) : formatMoney(checkoutDisplayAmount) }}</span></div>
            <p class="mt-1 text-xs text-muted-foreground">{{ checkoutProduct.description || '数字授权卡，支付后自动发货' }}</p>
          </div>
          <div v-if="checkoutProduct" class="space-y-2">
            <Label for="shop-checkout-quantity">购买数量</Label>
            <Input id="shop-checkout-quantity" v-model.number="checkoutQuantity" type="number" min="1" :max="productMaximumQuantity(checkoutProduct)" step="1" @change="refreshChannelsForCheckoutQuantity" />
            <p class="text-xs text-muted-foreground">单笔最多 {{ productMaximumQuantity(checkoutProduct) }} 件</p>
          </div>
          <div class="space-y-2">
            <Label for="shop-checkout-email">邮箱</Label>
            <Input id="shop-checkout-email" v-model="checkoutEmail" type="email" autocomplete="email" placeholder="用于接收订单找回信息" />
          </div>
          <div class="space-y-2">
            <Label for="shop-checkout-password">查询密码</Label>
            <div class="relative">
              <Input id="shop-checkout-password" v-model="checkoutPassword" :type="showCheckoutPassword ? 'text' : 'password'" autocomplete="new-password" placeholder="8-64 个字符" class="pr-10" />
              <TooltipButton :label="showCheckoutPassword ? '隐藏查询密码' : '显示查询密码'" variant="ghost" size="icon" class="absolute right-0 top-0 h-9 w-9" type="button" @click="showCheckoutPassword = !showCheckoutPassword">
                <EyeOff v-if="showCheckoutPassword" class="h-4 w-4" /><Eye v-else class="h-4 w-4" />
              </TooltipButton>
            </div>
          </div>
          <div class="space-y-2">
            <Label for="shop-checkout-password-confirm">确认查询密码</Label>
            <Input id="shop-checkout-password-confirm" v-model="checkoutPasswordConfirm" :type="showCheckoutPassword ? 'text' : 'password'" autocomplete="new-password" placeholder="再次输入查询密码" />
          </div>
          <div class="space-y-2">
            <Label for="shop-checkout-channel">收款渠道</Label>
            <Select id="shop-checkout-channel" v-model="checkoutChannel" :disabled="loadingChannels || channels.length === 0">
              <SelectTrigger id="shop-checkout-channel-trigger"><SelectValue :placeholder="loadingChannels ? '加载中...' : '请选择收款渠道'" /></SelectTrigger>
              <SelectContent>
                <SelectItem v-for="channel in channels" :key="channel.id" :value="channel.id">{{ channel.name }}</SelectItem>
              </SelectContent>
            </Select>
            <p v-if="channelsError" class="text-xs text-destructive">{{ channelsError }}</p>
            <p v-else-if="!loadingChannels && channels.length === 0" class="text-xs text-muted-foreground">暂无可用收款渠道</p>
          </div>
          <div v-if="checkoutChallenge" data-testid="shop-checkout-challenge" class="space-y-3 rounded-md border border-border bg-muted/30 p-3">
            <div class="flex items-center justify-between gap-3">
              <Label for="shop-checkout-challenge-answer">图形验证码</Label>
              <Button type="button" variant="ghost" size="sm" :disabled="checkoutChallengeLoading" @click="requestCheckoutChallenge(prepareCheckoutSubmission()!)">刷新</Button>
            </div>
            <img :src="checkoutChallenge.image" alt="图形验证码" class="h-12 w-40 rounded border border-border bg-background object-contain" />
            <Input id="shop-checkout-challenge-answer" v-model="checkoutChallengeAnswer" autocomplete="off" maxlength="8" placeholder="输入图中字符" />
            <Button type="button" class="w-full" :disabled="checkoutChallengeLoading" @click="verifyCheckoutChallenge">
              <Loader2 v-if="checkoutChallengeLoading" class="mr-2 h-4 w-4 animate-spin" />
              验证并继续
            </Button>
          </div>
          <p v-if="checkoutError" data-testid="shop-checkout-error" class="text-sm text-destructive">{{ checkoutError }}</p>
          <DialogFooter>
            <Button type="button" variant="outline" @click="closeCheckout">取消</Button>
            <Button type="submit" :disabled="checkoutSubmitting || loadingChannels || channels.length === 0 || !checkoutProduct || !isProductCheckoutAvailable(checkoutProduct)">
              <Loader2 v-if="checkoutSubmitting" class="mr-2 h-4 w-4 animate-spin" />
              {{ checkoutSubmitting ? '提交中...' : '立即支付' }}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
  </Dialog>
</template>

<style scoped>
.shop-product-visual {
  background: var(--shop-product-visual-background);
  border-right: 1px var(--shop-product-visual-border-style) var(--shop-product-visual-border);
  color: var(--shop-product-visual-foreground);
}

@media (max-width: 639px) {
  .shop-products-grid {
    grid-auto-rows: 10rem;
  }
}

@media (min-width: 1024px) {
  .shop-products-grid {
    grid-template-rows: repeat(var(--shop-product-grid-rows), minmax(0, 1fr));
    grid-auto-rows: 10rem;
  }
}

</style>
