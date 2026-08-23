/******************************************************************************
 *  File: frontend/src/components/shop/shopPromotionPresentation.test.ts
 *  Description: Frontend module for shopPromotionPresentation test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { describe, expect, it } from 'vitest'
import { shopPromotionDescription } from './shopPromotionPresentation'
import type { ShopPromotion } from '@/types'

const promotion = (overrides: Partial<ShopPromotion> = {}): ShopPromotion => ({
  id: 'promotion-1',
  name: '测试活动',
  type: 'gift',
  ...overrides,
})

describe('shopPromotionDescription', () => {
  it('formats gift rewards without nested template branches', () => {
    expect(shopPromotionDescription(promotion({ gift_time: 30 }))).toBe('赠送活动 · 30分钟')
    expect(shopPromotionDescription(promotion({ gift_points: 500 }))).toBe('赠送活动 · 500点')
    expect(shopPromotionDescription(promotion({ gift_time: 30, gift_points: 500 }))).toBe('赠送活动 · 30分钟 / 500点')
  })

  it('keeps explicit descriptions and fallback promotion labels', () => {
    expect(shopPromotionDescription(promotion({ description: '自定义说明' }))).toBe('自定义说明')
    expect(shopPromotionDescription(promotion({ type: 'bundle' }))).toBe('组合活动 · 组合优惠')
    expect(shopPromotionDescription(promotion({ type: 'unknown' }))).toBe('优惠活动')
  })
})
