/******************************************************************************
 *  File: frontend/src/types/shop.ts
 *  Description: Frontend module for shop, exporting ShopProduct, ShopProductsResponse, ShopPrecheckResponse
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

export interface ShopProduct {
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
  discount_rate?: number
  promotion_id?: string
  display_amount_minor?: number
  currency?: string
  quote_expires_at?: string
  checkout_available?: boolean
  checkout_unavailable_code?: string
}

export interface ShopProductsResponse {
  products?: ShopProduct[]
  checkout_available?: boolean
  promotion_enabled?: boolean
}

export interface ShopPrecheckResponse {
  exists?: boolean
  active?: boolean
  market_enabled?: boolean
  promotion_enabled?: boolean
  checkout_available?: boolean
}

export type ShopPromotionType = 'discount' | 'gift' | 'coupon' | 'bundle'

export interface ShopPromotion {
  id: string
  name: string
  description?: string
  banner?: string
  type: ShopPromotionType | (string & {})
  discount_type?: string
  discount_value?: number
  gift_time?: number
  gift_points?: number
  min_purchase?: number
  end_at?: string
}

export interface ShopPromotionsResponse {
  promotions?: ShopPromotion[]
}

export interface ShopChannel {
  id: string
  name: string
  code: string
  icon?: string
  min_amount?: string
  max_amount?: string
}

export interface ShopChannelsResponse {
  channels?: ShopChannel[]
}

export interface ShopCheckoutChallengeResponse {
  challenge_id: string
  image: string
  expires_in: number
}

export interface ShopCheckoutChallengePassResponse {
  checkout_pass: string
  expires_in: number
}

export interface ShopOrderCreateResponse {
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

export interface ShopQuoteChangedError {
  error?: string
  code?: string
  promotion_id?: string
  display_amount_minor?: number
  currency?: string
  quote_expires_at?: string
  checkout_available?: boolean
  checkout_unavailable_code?: string
}

export interface ShopParams {
  shop_key?: string
  app_id?: string
}
