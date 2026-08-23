/******************************************************************************
 *  File: frontend/src/composables/useShopOrderSession.ts
 *  Description: Frontend module for useShopOrderSession, exporting ShopOrderTokenEntry, saveShopOrderToken, readShopOrderToken
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { ref } from 'vue'

const tokenKey = (orderNo: string) => `hexlm-shop-order-token:${orderNo}`
const tokenPrefix = 'hexlm-shop-order-token:'
const volatileTokens = new Map<string, string>()
const tokenVersion = ref(0)

export interface ShopOrderTokenEntry {
  orderNo: string
  token: string
}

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

/** Returns the short-lived order tokens kept by this browser tab, newest entries last. */
export function readShopOrderTokens(limit = 5): ShopOrderTokenEntry[] {
  const entries = new Map<string, string>()
  if (typeof sessionStorage !== 'undefined') {
    try {
      for (let index = 0; index < sessionStorage.length; index += 1) {
        const key = sessionStorage.key(index)
        if (!key?.startsWith(tokenPrefix)) continue
        const orderNo = key.slice(tokenPrefix.length)
        const token = sessionStorage.getItem(key) || ''
        if (orderNo && token) entries.set(orderNo, token)
      }
    } catch {
      // Storage can be unavailable in privacy-restricted browser contexts.
    }
  }
  volatileTokens.forEach((token, orderNo) => {
    if (!entries.has(orderNo)) entries.set(orderNo, token)
  })
  const safeLimit = Number.isSafeInteger(limit) && limit > 0 ? limit : 5
  return Array.from(entries, ([orderNo, token]) => ({ orderNo, token })).slice(-safeLimit)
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
