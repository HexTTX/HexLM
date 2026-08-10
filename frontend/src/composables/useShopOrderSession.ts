import { ref } from 'vue'

const tokenKey = (orderNo: string) => `hexlm-shop-order-token:${orderNo}`
const volatileTokens = new Map<string, string>()
const tokenVersion = ref(0)

/** Keeps only short-lived order bearer tokens in session storage. Order data and credentials never enter storage. */
export function saveShopOrderToken(orderNo: string, token: string): boolean {
  if (!orderNo || !token) return false
  volatileTokens.set(orderNo, token)
  tokenVersion.value += 1
  if (typeof sessionStorage === 'undefined') return false

  try {
    sessionStorage.setItem(tokenKey(orderNo), token)
    return true
  } catch {
    return false
  }
}

export function readShopOrderToken(orderNo: string): string {
  if (!orderNo) return ''
  // Track writes made through this module so route components can react to a new token.
  const currentTokenVersion = tokenVersion.value
  const volatileToken = volatileTokens.get(orderNo)
  if (currentTokenVersion >= 0 && volatileToken) return volatileToken
  if (typeof sessionStorage === 'undefined') return ''

  try {
    return sessionStorage.getItem(tokenKey(orderNo)) || ''
  } catch {
    return ''
  }
}

export function clearShopOrderToken(orderNo: string): void {
  if (!orderNo) return
  volatileTokens.delete(orderNo)
  tokenVersion.value += 1
  if (typeof sessionStorage === 'undefined') return

  try {
    sessionStorage.removeItem(tokenKey(orderNo))
  } catch {
    // Storage can be unavailable in privacy-restricted browser contexts.
  }
}
