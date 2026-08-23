/******************************************************************************
 *  File: frontend/src/components/shop/shopProductVisuals.ts
 *  Description: Frontend module for shopProductVisuals, exporting ShopProductVisualSource, ProductVisualTheme, productVisualTheme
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

import type { Component } from 'vue'
import { Clock, Package, RefreshCw, Zap } from 'lucide-vue-next'

export interface ShopProductVisualSource {
  type?: string
  time_value?: number
  points_value?: number
  is_permanent?: boolean
  is_unlimited_points?: boolean
}

export interface ProductVisualTheme {
  id: string
  label: string
  background: string
  foreground: string
  border: string
  borderStyle?: 'solid' | 'dashed'
}

const timeProductVisualThemes: Record<number, ProductVisualTheme> = {
  1440: { id: 'day', label: '天卡', background: 'linear-gradient(135deg, #DCEEFF 0%, #A8C7F0 100%)', foreground: '#1D344C', border: '#A8C7F0' },
  10080: { id: 'week', label: '周卡', background: 'linear-gradient(135deg, #FFD166 0%, #F4A261 100%)', foreground: '#3B2A1F', border: '#F4A261' },
  43200: { id: 'month', label: '月卡', background: 'linear-gradient(135deg, #E54863 0%, #C9362B 100%)', foreground: '#FFFFFF', border: '#C9362B' },
  129600: { id: 'quarter', label: '季卡', background: 'linear-gradient(135deg, #5B5BD6 0%, #6D3E98 100%)', foreground: '#FFFFFF', border: '#6D3E98' },
  525600: { id: 'year', label: '年卡', background: 'linear-gradient(135deg, #111827 0%, #26465F 100%)', foreground: '#F5C84C', border: '#34556D' },
}

const pointsProductVisualThemes: Record<number, ProductVisualTheme> = {
  64: { id: 'micro', label: '微型', background: 'linear-gradient(135deg, #20CFC3 0%, #20A899 100%)', foreground: '#0B2F32', border: '#20A899' },
  128: { id: 'standard', label: '标准', background: 'linear-gradient(135deg, #298EEB 0%, #007FBE 100%)', foreground: '#FFFFFF', border: '#007FBE' },
  256: { id: 'performance', label: '性能', background: 'linear-gradient(135deg, #08784A 0%, #146D55 100%)', foreground: '#FFFFFF', border: '#146D55' },
  512: { id: 'professional', label: '专业', background: 'linear-gradient(135deg, #E05D2E 0%, #C9471D 100%)', foreground: '#FFFFFF', border: '#C9471D' },
  1024: { id: 'peak', label: '巅峰', background: 'linear-gradient(135deg, #5D46D9 0%, #3E2A84 100%)', foreground: '#FFFFFF', border: '#3E2A84' },
}

const permanentProductVisualTheme: ProductVisualTheme = {
  id: 'permanent',
  label: '永久',
  background: 'linear-gradient(135deg, #F4F7FA 0%, #CBD5E1 100%)',
  foreground: '#374151',
  border: '#AEBBCB',
}

const supremePointsProductVisualTheme: ProductVisualTheme = {
  id: 'supreme',
  label: '无上',
  background: 'linear-gradient(135deg, #21131A 0%, #0F090D 100%)',
  foreground: '#E9C46A',
  border: '#6B5630',
}

const customTimeProductVisualTheme: ProductVisualTheme = {
  id: 'custom-time',
  label: '自定义',
  background: 'linear-gradient(135deg, #FDFBFB 0%, #EBEDEE 100%)',
  foreground: '#5C6A79',
  border: '#B8C6DB',
  borderStyle: 'dashed',
}

const customPointsProductVisualTheme: ProductVisualTheme = {
  id: 'custom-points',
  label: '自定义',
  background: 'linear-gradient(135deg, #2B2B2B 0%, #1E1E1E 100%)',
  foreground: '#A9B7C6',
  border: '#667085',
  borderStyle: 'dashed',
}

const comboProductVisualTheme: ProductVisualTheme = {
  id: 'combo',
  label: '套餐',
  background: 'linear-gradient(135deg, #365B8C 0%, #24425F 100%)',
  foreground: '#E5EDF7',
  border: '#355875',
}

const unbindProductVisualTheme: ProductVisualTheme = {
  id: 'unbind',
  label: '换绑',
  background: 'linear-gradient(135deg, #0F766E 0%, #155E75 100%)',
  foreground: '#FFFFFF',
  border: '#0E7490',
}

export function productVisualTheme(product: ShopProductVisualSource): ProductVisualTheme {
  if (product.type === 'unbind') return unbindProductVisualTheme
  if (product.type === 'time') {
    if (product.is_permanent) return permanentProductVisualTheme
    return timeProductVisualThemes[product.time_value ?? 0] ?? customTimeProductVisualTheme
  }
  if (product.type === 'points') {
    if (product.is_unlimited_points) return supremePointsProductVisualTheme
    return pointsProductVisualThemes[product.points_value ?? 0] ?? customPointsProductVisualTheme
  }
  return comboProductVisualTheme
}

export function productVisualStyle(product: ShopProductVisualSource): Record<string, string> {
  const theme = productVisualTheme(product)
  return {
    '--shop-product-visual-background': theme.background,
    '--shop-product-visual-foreground': theme.foreground,
    '--shop-product-visual-border': theme.border,
    '--shop-product-visual-border-style': theme.borderStyle ?? 'solid',
  }
}

export function productVisualIcon(type?: string): Component {
  if (type === 'time') return Clock
  if (type === 'points') return Zap
  if (type === 'unbind') return RefreshCw
  return Package
}
