/******************************************************************************
 *  File: frontend/src/composables/useShopCheckoutFlow.ts
 *  Description: Frontend module for useShopCheckoutFlow, exporting shopPathFromParams, useShopCheckoutFlow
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

type PromotionQuoteState = 'idle' | 'pending' | 'valid' | 'invalid'

type ShopPromotionQuoteResponse = {
  promotion_id?: string
  quote_token?: string
  display_amount_minor?: number
  currency?: string
  quote_expires_at?: string
  price?: number
  original_price?: number
  has_discount?: boolean
  discount_rate?: number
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

function isPromotionDisabledError(error: unknown): boolean {
  return responseStatus(error) === 403 && responseErrorCode(error) === 'promotion_disabled'
}

function unicodeScalarLength(value: string): number {
  return Array.from(value).length
}

function isCheckoutUnavailableError(requestError: unknown): boolean {
  return responseStatus(requestError) === 503 && responseErrorCode(requestError) === 'checkout_unavailable'
}

function isPriceChangedError(requestError: unknown): boolean {
  return responseStatus(requestError) === 409 && responseErrorCode(requestError) === 'price_changed'
}

function isChallengeRequiredError(requestError: unknown): boolean {
  return responseStatus(requestError) === 403 && responseErrorCode(requestError) === 'checkout_challenge_required'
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
  if (params?.shop_key) {
    const filter = productType ? `?filter=${encodeURIComponent(productType)}` : ''
    return `/shop/${encodeURIComponent(params.shop_key)}${filter}`
  }
  const query = new URLSearchParams()
  if (params?.app_id) query.set('app_id', params.app_id)
  if (productType) query.set('filter', productType)
  const suffix = query.toString()
  return suffix ? `/shop?${suffix}` : '/shop'
}

export function useShopCheckoutFlow() {
  const route = useRoute()
  const router = useRouter()
  const product = ref<ShopProduct | null>(null)
  const baseProduct = ref<ShopProduct | null>(null)
  const loadingProduct = ref(true)
  const productError = ref('')
  const checkoutAvailable = ref(false)
  const promotionEnabled = ref<boolean | null>(null)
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
	const promotionQuoteToken = ref('')
  const promotionError = ref('')
  const promotionLoading = ref(false)
	const promotionQuoteState = ref<PromotionQuoteState>('idle')
	const promotionAmountTransitionKey = ref(0)
  const promotionAmountDiscounted = ref(false)
  const promotionPasswordQuoteAttempted = ref(false)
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
  let promotionRequestID = 0
  let promotionInputVersion = 0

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

  function isProductRequestCurrent(requestID: number, paramsKey: string, requestedProductID: string): boolean {
    return requestID === productRequestID
      && paramsKey === shopParamsKey.value
      && requestedProductID === productID.value
  }

  async function applyProductResponse(
    response: ShopProductsResponse,
    requestedProductID: string,
    previousProductID: string | undefined,
  ): Promise<void> {
    const products = Array.isArray(response.products) ? response.products : []
    const nextProduct = products.find(item => item.id === requestedProductID) ?? null
    checkoutAvailable.value = response.checkout_available === true
    promotionEnabled.value = response.promotion_enabled === true
    baseProduct.value = nextProduct
    product.value = nextProduct

    if (promotionEnabled.value === false) {
      promotionInputVersion += 1
      promotionCode.value = ''
      promotionError.value = ''
      invalidatePromotionQuote()
      promotionQuoteState.value = 'idle'
    }
    if (previousProductID && nextProduct && previousProductID !== nextProduct.id) {
      promotionAmountTransitionKey.value += 1
    }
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
    const maximum = productMaximumQuantity(nextProduct)
    if (quantity.value > maximum) quantity.value = maximum
    await loadChannels(nextProduct)
  }

  function resetForRouteChange(preserveFormState = false): void {
    const retainedEmail = email.value
    const retainedPassword = password.value
    const retainedChannelID = channelID.value
    const retainedPromotionCode = promotionCode.value
    const retainedPasswordVisibility = showPassword.value
    productRequestID += 1
    channelsRequestID += 1
    submissionRequestID += 1
    promotionRequestID += 1
    promotionInputVersion += 1
    if (!preserveFormState) {
      product.value = null
      baseProduct.value = null
    }
    loadingProduct.value = true
    productError.value = ''
    if (!preserveFormState) {
      checkoutAvailable.value = false
      channels.value = []
    }
    promotionEnabled.value = null
    loadingChannels.value = false
    channelsError.value = ''
    email.value = retainedEmail
    password.value = preserveFormState ? retainedPassword : ''
    channelID.value = preserveFormState ? retainedChannelID : ''
    quantity.value = 1
    checkoutPass.value = ''
    promotionCode.value = preserveFormState ? retainedPromotionCode : ''
    appliedPromotionCode.value = ''
		promotionQuoteToken.value = ''
    promotionError.value = ''
    promotionLoading.value = false
	promotionQuoteState.value = 'idle'
		promotionAmountTransitionKey.value = 0
    promotionAmountDiscounted.value = false
    promotionPasswordQuoteAttempted.value = false
    challenge.value = null
    challengeAnswer.value = ''
    challengeLoading.value = false
    error.value = ''
    submitting.value = false
    showPassword.value = preserveFormState ? retainedPasswordVisibility : false
  }

  async function loadProduct(): Promise<void> {
    const params = shopParams.value
    const requestedProductID = productID.value
    const paramsKey = shopParamsIdentity(params)
    const requestID = ++productRequestID
    const previousProductID = product.value?.id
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
        headers: { 'Cache-Control': 'no-store' },
      })
      if (!isProductRequestCurrent(requestID, paramsKey, requestedProductID)) return
      await applyProductResponse(response.data, requestedProductID, previousProductID)
    } catch {
      if (isProductRequestCurrent(requestID, paramsKey, requestedProductID)) {
        product.value = null
        channels.value = []
        channelID.value = ''
        promotionEnabled.value = null
        productError.value = '商品信息暂时不可用，请稍后重试'
      }
    } finally {
      if (isProductRequestCurrent(requestID, paramsKey, requestedProductID)) loadingProduct.value = false
    }
  }

  function isChannelRequestCurrent(requestID: number, paramsKey: string, productIDValue: string, quoteToken: string): boolean {
    return requestID === channelsRequestID
      && paramsKey === shopParamsKey.value
      && product.value?.id === productIDValue
      && quoteToken === promotionQuoteToken.value
  }

  function handleChannelRequestError(requestError: unknown, quoteToken: string, background: boolean): boolean {
    if (quoteToken && responseErrorCode(requestError) === 'quote_reconfirmation_required') {
      invalidatePromotionQuote()
      promotionError.value = '优惠报价已失效，请重新确认'
      promotionQuoteState.value = 'invalid'
      if (product.value) void loadChannels(product.value)
      return true
    }
    if (isPromotionDisabledError(requestError)) {
      const hadPromotionQuote = disablePromotion()
      promotionError.value = '优惠活动已关闭，已恢复基础价格'
      if (hadPromotionQuote && product.value) void loadChannels(product.value, true)
      return true
    }
    return background
  }

  async function loadChannels(currentProduct: ShopProduct | null = product.value, background = false): Promise<void> {
    const params = shopParams.value
    const paramsKey = shopParamsIdentity(params)
    const currentProductID = currentProduct?.id || ''
    const quoteToken = promotionEnabled.value === true ? promotionQuoteToken.value : ''
    const requestID = ++channelsRequestID

    if (!params || !currentProductID) {
      channels.value = []
      channelID.value = ''
      loadingChannels.value = false
      return
    }

    if (!background) {
      loadingChannels.value = true
      channelsError.value = ''
    }
    try {
      const response = await publicApi.post<ShopChannelsResponse>('/api/shop/channels', {
        ...params,
        product_id: currentProductID,
        quantity: quantity.value,
        ...(quoteToken ? { quote_token: quoteToken } : {}),
      }, { timeout: 10000, headers: { 'Cache-Control': 'no-store' } })
      if (!isChannelRequestCurrent(requestID, paramsKey, currentProductID, quoteToken)) return
      const nextChannels = Array.isArray(response.data.channels) ? response.data.channels : []
      channels.value = nextChannels
      channelsError.value = ''
      if (!nextChannels.some(channel => channel.id === channelID.value)) channelID.value = nextChannels[0]?.id || ''
    } catch (requestError: unknown) {
      if (!isChannelRequestCurrent(requestID, paramsKey, currentProductID, quoteToken)) return
      if (handleChannelRequestError(requestError, quoteToken, background)) return
      channelsError.value = '支付方式暂时不可用，请稍后重试'
      channels.value = []
      channelID.value = ''
    } finally {
      if (requestID === channelsRequestID && paramsKey === shopParamsKey.value && product.value?.id === currentProductID) loadingChannels.value = false
    }
  }

  function refreshChannelsForQuantity(): void {
    promotionError.value = ''
	    promotionQuoteState.value = 'idle'
	    promotionPasswordQuoteAttempted.value = false
    invalidatePromotionQuote()
    if (product.value) loadChannels(product.value).catch(() => undefined)
  }

  function setQuantity(nextQuantity: number): void {
    if (!Number.isSafeInteger(nextQuantity)) return
    quantity.value = Math.min(Math.max(nextQuantity, 1), maxQuantity.value)
    refreshChannelsForQuantity()
  }

  function submissionValidationError(currentProduct: ShopProduct): string {
    if (promotionLoading.value) return '正在校验优惠代码，请稍候'
    if (!isCheckoutAvailable.value) return '商城购买功能暂未开放'
    const trimmedEmail = email.value.trim()
    if (!trimmedEmail?.includes('@')) return '请输入有效的邮箱地址'
    const passwordLength = unicodeScalarLength(password.value)
    if (passwordLength < 8 || passwordLength > 64) return '查询密码需为 8-64 个字符'
    if (!channelID.value) return '请选择支付方式'
    const requestedQuantity = Number(quantity.value)
    if (!Number.isSafeInteger(requestedQuantity) || requestedQuantity < 1 || requestedQuantity > productMaximumQuantity(currentProduct)) {
      return '购买数量超过商品单笔上限'
    }
    const unitAmountMinor = productDisplayAmountMinor(currentProduct)
    if (unitAmountMinor === undefined || unitAmountMinor > Number.MAX_SAFE_INTEGER / requestedQuantity) {
      return '商品报价暂不可用，请刷新商品信息后重试'
    }
    return ''
  }

  function prepareSubmission(): CheckoutSubmission | null {
    const params = shopParams.value
    const currentProduct = product.value
    if (!currentProduct || !params || submitting.value) return null
    const validationError = submissionValidationError(currentProduct)
    if (validationError) {
      error.value = validationError
      return null
    }
    error.value = ''
    const trimmedEmail = email.value.trim()
    const requestedQuantity = Number(quantity.value)
    const unitAmountMinor = productDisplayAmountMinor(currentProduct)
    return {
      params,
      product: currentProduct,
      email: trimmedEmail,
      channelID: channelID.value,
      quantity: requestedQuantity,
      displayAmountMinor: unitAmountMinor! * requestedQuantity,
      promotionCode: promotionEnabled.value === true ? appliedPromotionCode.value : '',
    }
  }

  function challengePayload(submission: CheckoutSubmission): Record<string, string | number | undefined> {
    const payload: Record<string, string | number | undefined> = {
      ...submission.params,
      product_id: submission.product.id,
      buyer_email: submission.email,
      display_amount_minor: submission.displayAmountMinor,
      quantity: submission.quantity,
    }
    if (promotionEnabled.value === true) {
      payload.promotion_id = submission.product.promotion_id || ''
      payload.promotion_code = submission.promotionCode
    }
    return payload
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
      if (isPromotionDisabledError(requestError)) {
        const hadPromotionQuote = disablePromotion()
        if (hadPromotionQuote && product.value) void loadChannels(product.value, true)
        error.value = '优惠活动已关闭，已恢复基础价格，请继续提交订单'
        return
      }
      error.value = responseErrorMessage(requestError, '暂时无法获取图形验证码，请稍后重试')
    } finally {
      challengeLoading.value = false
    }
  }

  function restoreBaseProduct(): void {
    if (!baseProduct.value || product.value === baseProduct.value) return
    product.value = baseProduct.value
  }

  function invalidatePromotionQuote(): boolean {
    const hadPromotionQuote = Boolean(appliedPromotionCode.value || promotionQuoteToken.value)
    promotionRequestID += 1
    appliedPromotionCode.value = ''
	promotionQuoteToken.value = ''
		promotionLoading.value = false
    promotionAmountDiscounted.value = false
    checkoutPass.value = ''
    challenge.value = null
    challengeAnswer.value = ''
    restoreBaseProduct()
		return hadPromotionQuote
  }

  function disablePromotion(): boolean {
    const hadPromotionQuote = Boolean(appliedPromotionCode.value || promotionQuoteToken.value)
    promotionEnabled.value = false
    promotionInputVersion += 1
    promotionCode.value = ''
    promotionError.value = ''
    invalidatePromotionQuote()
    promotionQuoteState.value = 'idle'
    promotionPasswordQuoteAttempted.value = false
    return hadPromotionQuote
  }

  function isPromotionQuoteRequestCurrent(
    requestID: number,
    inputVersion: number,
    paramsKey: string,
    currentProductID: string,
    requestedQuantity: number,
  ): boolean {
    return requestID === promotionRequestID
      && inputVersion === promotionInputVersion
      && paramsKey === shopParamsKey.value
      && currentProductID === productID.value
      && requestedQuantity === quantity.value
  }

  function applyPromotionQuote(currentProduct: ShopProduct, quote: ShopPromotionQuoteResponse): void {
    const requestedQuantity = Math.max(1, quantity.value)
    const unitMinor = Math.floor(quote.display_amount_minor! / requestedQuantity)
    product.value = {
      ...currentProduct,
      promotion_id: quote.promotion_id || '',
      display_amount_minor: unitMinor,
      price: typeof quote.price === 'number' ? quote.price : unitMinor / 100,
      original_price: typeof quote.original_price === 'number' ? quote.original_price : currentProduct.original_price,
      has_discount: quote.has_discount ?? true,
      discount_rate: quote.discount_rate ?? currentProduct.discount_rate,
      currency: quote.currency || currentProduct.currency,
      quote_expires_at: quote.quote_expires_at || currentProduct.quote_expires_at,
    }
  }

  function handlePromotionQuoteError(requestError: unknown): void {
    if (isPromotionDisabledError(requestError)) {
      const hadPromotionQuote = disablePromotion()
      promotionError.value = '优惠活动已关闭，已恢复基础价格'
      promotionQuoteState.value = 'idle'
      if (hadPromotionQuote && product.value) void loadChannels(product.value, true)
      return
    }
    const hadPromotionQuote = invalidatePromotionQuote()
    promotionError.value = responseErrorMessage(requestError, '优惠代码无效或暂不可用')
    promotionQuoteState.value = 'invalid'
    if (hadPromotionQuote && product.value) void loadChannels(product.value, true)
  }

  async function confirmPromotionQuote(): Promise<void> {
    const code = promotionCode.value.trim()
    const currentProduct = baseProduct.value
    const params = shopParams.value
    if (promotionEnabled.value !== true || !code || !currentProduct || !params) {
      return
    }

    const paramsKey = shopParamsIdentity(params)
    const currentProductID = currentProduct.id
    const requestedQuantity = quantity.value
    const inputVersion = promotionInputVersion
    const requestID = ++promotionRequestID
    promotionLoading.value = true
    promotionQuoteState.value = 'pending'
    promotionError.value = ''
    try {
      const response = await publicApi.post<ShopPromotionQuoteResponse>('/api/shop/quote', {
        ...params,
        product_id: currentProductID,
        quantity: requestedQuantity,
        promotion_code: code,
      }, { timeout: 10000, headers: { 'Cache-Control': 'no-store' } })
      if (!isPromotionQuoteRequestCurrent(requestID, inputVersion, paramsKey, currentProductID, requestedQuantity)) return
      const quote = response.data
      if (typeof quote.display_amount_minor !== 'number' || !Number.isSafeInteger(quote.display_amount_minor) || typeof quote.quote_token !== 'string' || !quote.quote_token) throw new Error('优惠报价不可用')
      const previousAmount = checkoutDisplayAmount.value
      applyPromotionQuote(currentProduct, quote)
      appliedPromotionCode.value = code
      promotionQuoteToken.value = quote.quote_token
      await loadChannels(product.value)
      if (!isPromotionQuoteRequestCurrent(requestID, inputVersion, paramsKey, currentProductID, requestedQuantity)
        || !promotionQuoteToken.value) return
      promotionQuoteState.value = 'valid'
      promotionAmountDiscounted.value = previousAmount !== checkoutDisplayAmount.value
      if (promotionAmountDiscounted.value) promotionAmountTransitionKey.value += 1
    } catch (requestError: unknown) {
      if (!isPromotionQuoteRequestCurrent(requestID, inputVersion, paramsKey, currentProductID, requestedQuantity)) return
      handlePromotionQuoteError(requestError)
    } finally {
      if (requestID === promotionRequestID && inputVersion === promotionInputVersion) promotionLoading.value = false
    }
  }

  function updatePromotionCode(value: string | number): void {
    if (promotionEnabled.value !== true) {
      promotionCode.value = ''
      return
    }
    promotionInputVersion += 1
    promotionCode.value = String(value)
    promotionError.value = ''
		promotionQuoteState.value = 'idle'
		promotionLoading.value = false
		promotionPasswordQuoteAttempted.value = false
		const hadPromotionQuote = invalidatePromotionQuote()
		if (hadPromotionQuote && product.value) void loadChannels(product.value, true)
  }

  function updateQueryPassword(value: string | number): void {
    const nextPassword = String(value)
    const wasEmpty = password.value.length === 0
    password.value = nextPassword

    if (!nextPassword) {
      promotionPasswordQuoteAttempted.value = false
      return
    }
    if (!wasEmpty || promotionPasswordQuoteAttempted.value) return

    const code = promotionCode.value.trim()
    if (!code) return
    if (promotionQuoteState.value === 'valid'
      && appliedPromotionCode.value === code
      && promotionQuoteToken.value) {
      promotionPasswordQuoteAttempted.value = true
      return
    }

    promotionPasswordQuoteAttempted.value = true
    void confirmPromotionQuote()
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
      if (isPromotionDisabledError(requestError)) {
        const hadPromotionQuote = disablePromotion()
        if (hadPromotionQuote && product.value) void loadChannels(product.value, true)
        error.value = '优惠活动已关闭，已恢复基础价格，请重新提交订单'
        return
      }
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
    promotionInputVersion += 1
    promotionCode.value = ''
    invalidatePromotionQuote()
    promotionError.value = ''
		promotionQuoteState.value = 'idle'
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

  function isSubmissionCurrent(requestID: number, paramsKey: string): boolean {
    return requestID === submissionRequestID && paramsKey === shopParamsKey.value
  }

  async function handleSubmissionError(
    requestError: unknown,
    requestID: number,
    paramsKey: string,
    submission: CheckoutSubmission,
  ): Promise<boolean> {
    if (isCheckoutUnavailableError(requestError)) {
      checkoutAvailable.value = false
      error.value = '商城购买功能暂未开放'
      return true
    }
    if (isPromotionDisabledError(requestError)) {
      const hadPromotionQuote = disablePromotion()
      if (hadPromotionQuote && product.value) void loadChannels(product.value, true)
      error.value = '优惠活动已关闭，已恢复基础价格，请重新提交订单'
      return true
    }
    if (isPriceChangedError(requestError)) {
      await refreshQuote(requestID, paramsKey, responseErrorData(requestError))
      return true
    }
    if (isChallengeRequiredError(requestError)) {
      await requestChallenge(submission)
      return true
    }
    return false
  }

  async function submit(): Promise<void> {
    const submission = prepareSubmission()
    if (!submission) return
    const paramsKey = shopParamsIdentity(submission.params)
    const requestID = ++submissionRequestID
    submitting.value = true
    try {
      const promotionFields = promotionEnabled.value === true
        ? {
            promotion_id: submission.product.promotion_id || '',
            promotion_code: submission.promotionCode,
          }
        : {}
      const response = await publicApi.post<ShopOrderCreateResponse>('/api/shop/orders', {
        ...submission.params,
        product_id: submission.product.id,
        buyer_email: submission.email,
        query_password: password.value,
        payment_channel_id: submission.channelID,
        ...promotionFields,
        display_amount_minor: submission.displayAmountMinor,
        quantity: submission.quantity,
        checkout_pass: checkoutPass.value || undefined,
      }, { timeout: 15000, headers: { 'Cache-Control': 'no-store' } })
      if (isSubmissionCurrent(requestID, paramsKey)) await goToOrder(response.data)
    } catch (requestError: unknown) {
      if (!isSubmissionCurrent(requestID, paramsKey)) return
      if (await handleSubmissionError(requestError, requestID, paramsKey, submission)) return
      error.value = responseErrorMessage(requestError, '暂时无法创建订单，请稍后重试')
    } finally {
      if (requestID === submissionRequestID) submitting.value = false
    }
  }

  function returnToShop(): void {
    router.push(shopPathFromParams(shopParams.value, productType.value)).catch(() => undefined)
  }

  watch([shopParamsKey, productID], ([nextShopParamsKey, nextProductID], previousValues) => {
    const [previousShopParamsKey, previousProductID] = previousValues ?? []
    const isProductSwitch = Boolean(previousProductID && nextProductID && nextShopParamsKey === previousShopParamsKey && nextProductID !== previousProductID)
    resetForRouteChange(isProductSwitch)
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
    promotionEnabled,
    promotionCode,
    promotionError,
    promotionLoading,
	    promotionQuoteState,
	    promotionAmountTransitionKey,
	    promotionAmountDiscounted,
    quantity,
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
  }
}
