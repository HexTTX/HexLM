/******************************************************************************
 *  File: frontend/src/components/shop/shopPromotionPresentation.ts
 *  Description: Frontend module for shopPromotionPresentation, exporting ShopPromotionPresentation, shopPromotionPresentation, shopPromotionDescription
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-19
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import type { Component } from 'vue'
import { Gift, Package, Percent, Ticket, Timer } from 'lucide-vue-next'
import type { ShopPromotion } from '@/types'

export interface ShopPromotionPresentation {
  label: string
  icon: Component
  colorClass: string
  surfaceClass: string
}

const presentations: Record<string, ShopPromotionPresentation> = {
  gift: {
    label: '赠送活动',
    icon: Gift,
    colorClass: 'text-blue-500',
    surfaceClass: 'border-blue-500/30 bg-blue-500/10',
  },
  discount: {
    label: '限时折扣',
    icon: Timer,
    colorClass: 'text-green-500',
    surfaceClass: 'border-green-500/30 bg-green-500/10',
  },
  bundle: {
    label: '组合活动',
    icon: Package,
    colorClass: 'text-orange-500',
    surfaceClass: 'border-orange-500/30 bg-orange-500/10',
  },
  coupon: {
    label: '优惠代码',
    icon: Ticket,
    colorClass: 'text-violet-500',
    surfaceClass: 'border-violet-500/30 bg-violet-500/10',
  },
}

const fallbackPresentation: ShopPromotionPresentation = {
  label: '优惠活动',
  icon: Percent,
  colorClass: 'text-primary',
  surfaceClass: 'border-primary/30 bg-primary/10',
}

export function shopPromotionPresentation(type?: string): ShopPromotionPresentation {
  return presentations[type ?? ''] ?? fallbackPresentation
}

function giftDescription(presentation: ShopPromotionPresentation, promotion: ShopPromotion): string {
  const time = Number(promotion.gift_time || 0)
  const points = Number(promotion.gift_points || 0)
  if (!time && !points) return presentation.label

  const rewards: string[] = []
  if (time) rewards.push(`${time}分钟`)
  if (points) rewards.push(`${points}点`)
  return `${presentation.label} · ${rewards.join(' / ')}`
}

export function shopPromotionDescription(promotion: ShopPromotion): string {
  const description = promotion.description?.trim()
  if (description) return description

  const presentation = shopPromotionPresentation(promotion.type)
  switch (promotion.type) {
    case 'discount':
      if (promotion.discount_type === 'percent' && typeof promotion.discount_value === 'number') {
        return `${presentation.label} · 减${promotion.discount_value}%`
      }
      if (typeof promotion.discount_value === 'number') {
        return `${presentation.label} · 立减¥${promotion.discount_value.toFixed(2)}`
      }
      break
    case 'gift': {
      return giftDescription(presentation, promotion)
    }
    case 'bundle':
      return `${presentation.label} · 组合优惠`
    case 'coupon':
      return `${presentation.label} · 输入后自动核验`
  }
  return presentation.label
}
