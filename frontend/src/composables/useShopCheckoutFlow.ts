import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { publicApi } from '@/lib/axios'
import { saveShopOrderToken } from '@/composables/useShopOrderSession'
import type {
  ShopChannel,
  ShopChannelsResponse,
  ShopCheckoutChallengePassResponse,
  ShopCheckoutChallengeResponse,
  ShopOrderCreateResponse,
  ShopParams,
  ShopProduct,
  ShopProductsResponse,
  ShopQuoteChangedError,
} from '@/types'

type CheckoutSubmission = {
  params: ShopParams
  product: ShopProduct
  email: string
  channelID: string
  quantity: number
  displayAmountMinor: number
  promotionCode: string
}

function readRouteValue(value: unknown): string {
  if (typeof value === 'string') return value
  if (Array.isArray(value) && typeof value[0] === 'string') return value[0]
  return ''
}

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
  return data && typeof data === 'object' ? data as ShopQuoteChangedError : undefined
}

function shopParamsIdentity(params: ShopParams | null): string {
  if (!params) return ''
  if (params.shop_key) return `shop_key:${params.shop_key}`
  return params.app_id ? `app_id:${params.app_id}` : ''
}

export function shopPathFromParams(params: ShopParams | null, productType = ''): string {
  if (params?.shop_key) return `/shop/${encodeURIComponent(params.shop_key)}${productType ? `?filter=${encodeURIComponent(productType)}` : ''}`
  const query = new URLSearchParams()
  if (params?.app_id) query.set('app_id', params.app_id)
  if (productType) query.set('filter', productType)
  const suffix = query.toString()
  return `/shop${suffix ? `?${suffix}` : ''}`
}

export function useShopCheckoutFlow() {
  const route = useRoute()
  const router = useRouter()
  const product = ref<ShopProduct | null>(null)
  const loadingProduct = ref(true)
  const productError = ref('')
  const checkoutAvailable = ref(false)
  const channels = ref<ShopChannel[]>([])
  const loadingChannels = ref(false)
  const channelsError = ref('')
  const email = ref('')
  const password = ref('')
  const channelID = ref('')
  const quantity = ref(1)
  const checkoutPass = ref('')
  const promotionCode = ref('')
  const appliedPromotionCode = ref('')
  const promotionError = ref('')
  const promotionLoading = ref(false)
  const challenge = ref<ShopCheckoutChallengeResponse | null>(null)
  const challengeAnswer = ref('')
  const challengeLoading = ref(false)
  const error = ref('')
  const submitting = ref(false)
  const showPassword = ref(false)

  const shopParams = computed<ShopParams | null>(() => {
    const shopKey = readRouteValue(route.params.shopKey) || readRouteValue(route.query.shop_key)
    if (shopKey) return { shop_key: shopKey }
    const appId = readRouteValue(route.query.app_id)
    return appId ? { app_id: appId } : null
  })
  const shopParamsKey = computed(() => shopParamsIdentity(shopParams.value))
  const productID = computed(() => readRouteValue(route.query.product_id))
  const productType = computed(() => readRouteValue(route.query.filter))
  const routeKey = computed(() => `${shopParamsKey.value}|${productID.value}`)
  const maxQuantity = computed(() => product.value ? productMaximumQuantity(product.value) : 1)
  const checkoutDisplayAmount = computed(() => {
    const unitAmountMinor = product.value ? productDisplayAmountMinor(product.value) : undefined
    const requestedQuantity = Number(quantity.value)
    if (unitAmountMinor === undefined || !Number.isSafeInteger(requestedQuantity) || requestedQuantity < 1) return undefined
    const amount = unitAmountMinor * requestedQuantity
    return Number.isSafeInteger(amount) ? amount / 100 : undefined
  })
  const isCheckoutAvailable = computed(() => checkoutAvailable.value && product.value?.checkout_available !== false)

  let productRequestID = 0
  let channelsRequestID = 0
  let submissionRequestID = 0

  function productMaximumQuantity(currentProduct: ShopProduct): number {
    const maximum = Number(currentProduct.max_quantity_per_order ?? 1)
    return Number.isSafeInteger(maximum) && maximum > 0 ? maximum : 1
  }

  function productDisplayAmountMinor(currentProduct: ShopProduct): number | undefined {
    if (typeof currentProduct.display_amount_minor === 'number'
      && Number.isSafeInteger(currentProduct.display_amount_minor)
      && currentProduct.display_amount_minor >= 0) return currentProduct.display_amount_minor
    if (!Number.isFinite(currentProduct.price) || currentProduct.price < 0) return undefined
    const fallback = Math.round(currentProduct.price * 100)
    return Number.isSafeInteger(fallback) && fallback >= 0 ? fallback : undefined
  }

  function resetForRouteChange(): void {
    const retainedEmail = email.value
    productRequestID += 1
    channelsRequestID += 1
    submissionRequestID += 1
    product.value = null
    loadingProduct.value = true
    productError.value = ''
    checkoutAvailable.value = false
    channels.value = []
    loadingChannels.value = false
    channelsError.value = ''
    email.value = retainedEmail
    password.value = ''
    channelID.value = ''
    quantity.value = 1
    checkoutPass.value = ''
    promotionCode.value = ''
    appliedPromotionCode.value = ''
    promotionError.value = ''
    promotionLoading.value = false
    challenge.value = null
    challengeAnswer.value = ''
    challengeLoading.value = false
    error.value = ''
    submitting.value = false
    showPassword.value = false
  }

  async function loadProduct(): Promise<void> {
    const params = shopParams.value
    const requestedProductID = productID.value
    const paramsKey = shopParamsIdentity(params)
    const requestID = ++productRequestID
    loadingProduct.value = true
    productError.value = ''

    if (!params || !requestedProductID) {
      loadingProduct.value = false
      product.value = null
      productError.value = '缺少商城或商品参数'
      return
    }

    try {
      const response = await publicApi.get<ShopProductsResponse>('/api/shop/products', {
        params,
        timeout: 15000,
      })
      if (requestID !== productRequestID || paramsKey !== shopParamsKey.value || requestedProductID !== productID.value) return
      const products = Array.isArray(response.data.products) ? response.data.products : []
      const nextProduct = products.find(item => item.id === requestedProductID) ?? null
      checkoutAvailable.value = response.data.checkout_available === true
      product.value = nextProduct
      if (!nextProduct) {
        channels.value = []
        channelID.value = ''
        productError.value = '商品已下架或暂不可购买'
        return
      }
      if (!checkoutAvailable.value || nextProduct.checkout_available === false) {
        productError.value = '商城购买功能暂未开放'
        return
      }
      if (quantity.value > productMaximumQuantity(nextProduct)) quantity.value = productMaximumQuantity(nextProduct)
      await loadChannels(nextProduct)
    } catch {
      if (requestID === productRequestID && paramsKey === shopParamsKey.value && requestedProductID === productID.value) {
        product.value = null
        channels.value = []
        channelID.value = ''
        productError.value = '商品信息暂时不可用，请稍后重试'
      }
    } finally {
      if (requestID === productRequestID && paramsKey === shopParamsKey.value && requestedProductID === productID.value) loadingProduct.value = false
    }
  }

  async function loadChannels(currentProduct: ShopProduct | null = product.value): Promise<void> {
    const params = shopParams.value
    const paramsKey = shopParamsIdentity(params)
    const currentProductID = currentProduct?.id || ''
    const requestID = ++channelsRequestID

    if (!params || !currentProductID) {
      channels.value = []
      channelID.value = ''
      loadingChannels.value = false
      return
    }

    loadingChannels.value = true
    channelsError.value = ''
    try {
      const response = await publicApi.get<ShopChannelsResponse>('/api/shop/channels', {
        params: { ...params, product_id: currentProductID, quantity: quantity.value, promotion_code: appliedPromotionCode.value || undefined },
        timeout: 10000,
      })
      if (requestID !== channelsRequestID || paramsKey !== shopParamsKey.value || product.value?.id !== currentProductID) return
      const nextChannels = Array.isArray(response.data.channels) ? response.data.channels : []
      channels.value = nextChannels
      if (!nextChannels.some(channel => channel.id === channelID.value)) channelID.value = nextChannels[0]?.id || ''
    } catch {
      if (requestID !== channelsRequestID || paramsKey !== shopParamsKey.value || product.value?.id !== currentProductID) return
      channelsError.value = '收款渠道暂时不可用，请稍后重试'
      channels.value = []
      channelID.value = ''
    } finally {
      if (requestID === channelsRequestID && paramsKey === shopParamsKey.value && product.value?.id === currentProductID) loadingChannels.value = false
    }
  }

  function refreshChannelsForQuantity(): void {
    if (appliedPromotionCode.value) {
      appliedPromotionCode.value = ''
      promotionError.value = '数量已变化，请重新应用优惠代码'
      loadProduct().catch(() => undefined)
      return
    }
    if (product.value) loadChannels(product.value).catch(() => undefined)
  }

  function setQuantity(nextQuantity: number): void {
    if (!Number.isSafeInteger(nextQuantity)) return
    quantity.value = Math.min(Math.max(nextQuantity, 1), maxQuantity.value)
    refreshChannelsForQuantity()
  }

  function unicodeScalarLength(value: string): number {
    return Array.from(value).length
  }

  function prepareSubmission(): CheckoutSubmission | null {
    const params = shopParams.value
    const currentProduct = product.value
    if (!currentProduct || !params || submitting.value) return null
    if (!isCheckoutAvailable.value) {
      error.value = '商城购买功能暂未开放'
      return null
    }
    error.value = ''
    const trimmedEmail = email.value.trim()
    if (!trimmedEmail || !trimmedEmail.includes('@')) {
      error.value = '请输入有效的邮箱地址'
      return null
    }
    const passwordLength = unicodeScalarLength(password.value)
    if (passwordLength < 8 || passwordLength > 64) {
      error.value = '查询密码需为 8-64 个字符'
      return null
    }
    if (!channelID.value) {
      error.value = '请选择收款渠道'
      return null
    }
    const requestedQuantity = Number(quantity.value)
    if (!Number.isSafeInteger(requestedQuantity) || requestedQuantity < 1 || requestedQuantity > productMaximumQuantity(currentProduct)) {
      error.value = '购买数量超过商品单笔上限'
      return null
    }
    const unitAmountMinor = productDisplayAmountMinor(currentProduct)
    if (unitAmountMinor === undefined || unitAmountMinor > Number.MAX_SAFE_INTEGER / requestedQuantity) {
      error.value = '商品报价暂不可用，请刷新商品信息后重试'
      return null
    }
    return {
      params,
      product: currentProduct,
      email: trimmedEmail,
      channelID: channelID.value,
      quantity: requestedQuantity,
      displayAmountMinor: unitAmountMinor * requestedQuantity,
      promotionCode: appliedPromotionCode.value,
    }
  }

  function challengePayload(submission: CheckoutSubmission): Record<string, string | number | undefined> {
    return {
      ...submission.params,
      product_id: submission.product.id,
      buyer_email: submission.email,
      promotion_id: submission.product.promotion_id || '',
      promotion_code: submission.promotionCode,
      display_amount_minor: submission.displayAmountMinor,
      quantity: submission.quantity,
    }
  }

  async function requestChallenge(submission: CheckoutSubmission): Promise<void> {
    challengeLoading.value = true
    checkoutPass.value = ''
    try {
      const response = await publicApi.post<ShopCheckoutChallengeResponse>('/api/shop/checkout-challenges', challengePayload(submission), {
        timeout: 10000,
        headers: { 'Cache-Control': 'no-store' },
      })
      challenge.value = response.data
      challengeAnswer.value = ''
      error.value = '请完成图形验证后继续下单'
    } catch (requestError: unknown) {
      challenge.value = null
      error.value = responseErrorMessage(requestError, '暂时无法获取图形验证码，请稍后重试')
    } finally {
      challengeLoading.value = false
    }
  }

  async function applyPromotionCode(): Promise<void> {
    const code = promotionCode.value.trim()
    promotionError.value = ''
    if (!code) {
      clearPromotionCode()
      return
    }
    if (!product.value || !shopParams.value) return
    promotionLoading.value = true
    try {
      const response = await publicApi.post<{
        promotion_id?: string
        display_amount_minor?: number
        currency?: string
        quote_expires_at?: string
        price?: number
        original_price?: number
        has_discount?: boolean
        discount_rate?: number
      }>('/api/shop/quote', {
        ...shopParams.value,
        product_id: product.value.id,
        quantity: quantity.value,
        promotion_code: code,
      }, { timeout: 10000, headers: { 'Cache-Control': 'no-store' } })
      const quote = response.data
      if (typeof quote.display_amount_minor !== 'number' || !Number.isSafeInteger(quote.display_amount_minor)) throw new Error('优惠报价不可用')
      const unitMinor = Math.floor(quote.display_amount_minor / Math.max(1, quantity.value))
      product.value = {
        ...product.value,
        promotion_id: quote.promotion_id || '',
        display_amount_minor: unitMinor,
        price: typeof quote.price === 'number' ? quote.price : unitMinor / 100,
        original_price: typeof quote.original_price === 'number' ? quote.original_price : product.value.original_price,
        has_discount: quote.has_discount ?? true,
        discount_rate: quote.discount_rate ?? product.value.discount_rate,
        currency: quote.currency || product.value.currency,
        quote_expires_at: quote.quote_expires_at || product.value.quote_expires_at,
      }
      appliedPromotionCode.value = code
      await loadChannels(product.value)
    } catch (requestError: unknown) {
      appliedPromotionCode.value = ''
      promotionError.value = responseErrorMessage(requestError, '优惠代码无效或暂不可用')
    } finally {
      promotionLoading.value = false
    }
  }

  function clearPromotionCode(): void {
    promotionCode.value = ''
    appliedPromotionCode.value = ''
    promotionError.value = ''
    if (product.value) loadProduct().catch(() => undefined)
  }

  async function refreshChallenge(): Promise<void> {
    const submission = prepareSubmission()
    if (submission) await requestChallenge(submission)
  }

  async function verifyChallenge(): Promise<void> {
    const submission = prepareSubmission()
    const currentChallenge = challenge.value
    if (!submission || !currentChallenge || challengeLoading.value) return
    if (!challengeAnswer.value.trim()) {
      error.value = '请输入图形验证码'
      return
    }
    challengeLoading.value = true
    try {
      const response = await publicApi.post<ShopCheckoutChallengePassResponse>('/api/shop/checkout-challenges/verify', {
        ...challengePayload(submission),
        challenge_id: currentChallenge.challenge_id,
        answer: challengeAnswer.value,
      }, { timeout: 10000, headers: { 'Cache-Control': 'no-store' } })
      checkoutPass.value = response.data.checkout_pass
      challenge.value = null
      challengeAnswer.value = ''
      await submit()
    } catch (requestError: unknown) {
      checkoutPass.value = ''
      error.value = responseErrorMessage(requestError, '验证码错误或已过期，请刷新后重试')
    } finally {
      challengeLoading.value = false
    }
  }

  function withLatestQuote(currentProduct: ShopProduct, quote: ShopQuoteChangedError): ShopProduct {
    return {
      ...currentProduct,
      promotion_id: quote.promotion_id ?? currentProduct.promotion_id,
      display_amount_minor: typeof quote.display_amount_minor === 'number' ? quote.display_amount_minor : currentProduct.display_amount_minor,
      currency: quote.currency ?? currentProduct.currency,
      quote_expires_at: quote.quote_expires_at ?? currentProduct.quote_expires_at,
      checkout_available: quote.checkout_available ?? currentProduct.checkout_available,
      checkout_unavailable_code: quote.checkout_unavailable_code ?? currentProduct.checkout_unavailable_code,
    }
  }

  async function refreshQuote(requestID: number, paramsKey: string, quote: ShopQuoteChangedError | undefined): Promise<void> {
    const currentProduct = product.value
    const currentProductID = currentProduct?.id
    // A server-side price conflict invalidates the coupon quote as well as the base amount.
    // Clear it before reloading so a stale promotion cannot be submitted against the new quote.
    promotionCode.value = ''
    appliedPromotionCode.value = ''
    promotionError.value = ''
    promotionLoading.value = false
    error.value = '商品价格已变化，正在刷新最新报价，请重新提交'
    await loadProduct()
    if (requestID !== submissionRequestID || paramsKey !== shopParamsKey.value) return
    if (!product.value && currentProduct && quote && currentProductID === productID.value) {
      product.value = withLatestQuote(currentProduct, quote)
      error.value = '商品价格已变化，已刷新最新报价，请确认后重新提交'
      await loadChannels(product.value)
      return
    }
    if (product.value) {
      error.value = '商品价格已变化，已刷新最新报价，请确认后重新提交'
      return
    }
    error.value = '商品已下架，请返回商城重新选择商品'
  }

  async function goToOrder(result: ShopOrderCreateResponse): Promise<void> {
    const orderToken = result.order_token || result.token || ''
    const resultShopKey = result.shop_key || shopParams.value?.shop_key
    if (!result.order_no || !orderToken || !resultShopKey) {
      error.value = '订单已创建，但订单访问暂时不可用，请使用订单号和查询密码查询。'
      return
    }
    saveShopOrderToken(result.order_no, orderToken)
    await router.push(`/shop/${encodeURIComponent(resultShopKey)}/orders/${encodeURIComponent(result.order_no)}`)
  }

  async function submit(): Promise<void> {
    const submission = prepareSubmission()
    if (!submission) return
    const paramsKey = shopParamsIdentity(submission.params)
    const requestID = ++submissionRequestID
    submitting.value = true
    try {
      const response = await publicApi.post<ShopOrderCreateResponse>('/api/shop/orders', {
        ...submission.params,
        product_id: submission.product.id,
        buyer_email: submission.email,
        query_password: password.value,
        payment_channel_id: submission.channelID,
        promotion_id: submission.product.promotion_id || '',
        promotion_code: submission.promotionCode,
        display_amount_minor: submission.displayAmountMinor,
        quantity: submission.quantity,
        checkout_pass: checkoutPass.value || undefined,
      }, { timeout: 15000, headers: { 'Cache-Control': 'no-store' } })
      if (requestID === submissionRequestID && paramsKey === shopParamsKey.value) await goToOrder(response.data)
    } catch (requestError: unknown) {
      if (requestID !== submissionRequestID || paramsKey !== shopParamsKey.value) return
      if (responseStatus(requestError) === 503 && responseErrorCode(requestError) === 'checkout_unavailable') {
        checkoutAvailable.value = false
        error.value = '商城购买功能暂未开放'
        return
      }
      if (responseStatus(requestError) === 409 && responseErrorCode(requestError) === 'price_changed') {
        await refreshQuote(requestID, paramsKey, responseErrorData(requestError))
        return
      }
      if (responseStatus(requestError) === 403 && responseErrorCode(requestError) === 'checkout_challenge_required') {
        await requestChallenge(submission)
        return
      }
      error.value = responseErrorMessage(requestError, '暂时无法创建订单，请稍后重试')
    } finally {
      if (requestID === submissionRequestID) submitting.value = false
    }
  }

  function returnToShop(): void {
    router.push(shopPathFromParams(shopParams.value, productType.value)).catch(() => undefined)
  }

  watch(routeKey, () => {
    resetForRouteChange()
    loadProduct().catch(() => undefined)
  }, { immediate: true })

  return {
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
    promotionCode,
    promotionError,
    promotionLoading,
    quantity,
    applyPromotionCode,
    clearPromotionCode,
    refreshChallenge,
    refreshChannelsForQuantity,
    returnToShop,
    setQuantity,
    showPassword,
    submit,
    submitting,
    verifyChallenge,
  }
}
