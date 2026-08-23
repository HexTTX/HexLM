/******************************************************************************
 *  File: frontend/src/components/shop/shopOrderPresentation.ts
 *  Description: Frontend module for shopOrderPresentation, exporting ShopOrderPresentationSource, isSuccessfulShopOrder, isTerminalShopOrder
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

export interface ShopOrderPresentationSource {
  status?: string
  fulfillment_status?: string
  payment_init_status?: string
  card_code?: string
}

const terminalStatuses = new Set(['cancelled', 'refunded', 'refund_failed'])

export function isSuccessfulShopOrder(order: ShopOrderPresentationSource | null): boolean {
  return (order?.status === 'delivered' || order?.status === 'completed')
    && order.fulfillment_status === 'delivered'
    && typeof order.card_code === 'string'
    && order.card_code.trim() !== ''
}

export function isTerminalShopOrder(order: ShopOrderPresentationSource | null): boolean {
  return terminalStatuses.has(order?.status || '')
}

export function shopOrderStatusLabel(order: ShopOrderPresentationSource): string {
  if (isSuccessfulShopOrder(order)) return '支付成功，商品已发放'
  if (order.status === 'delivered' || order.status === 'completed') return '支付成功，发货待核对'
  if (order.status === 'recharging') return '充值中'
  if (order.status === 'paid') {
    return order.fulfillment_status === 'failed' || order.fulfillment_status === 'manual_review'
      ? '支付成功，发货待处理'
      : '支付成功，正在发货'
  }
  if (order.status === 'cancelled') {
    if (order.payment_init_status === 'manual_review') return '支付结果待核对'
    if (order.payment_init_status === 'closed') return '订单已关闭'
    return '支付初始化失败'
  }
  if (order.status === 'refunding') return '退款处理中'
  if (order.status === 'refunded') return '订单已退款'
  if (order.status === 'refund_failed') return '退款异常，等待处理'

  switch (order.payment_init_status) {
    case 'ready':
      return '等待支付'
    case 'manual_review':
      return '支付结果待核对'
    case 'failed':
      return '支付初始化失败'
    case 'closed':
      return '支付入口已关闭'
    default:
      return '支付入口确认中'
  }
}

export function shopOrderStatusMessage(order: ShopOrderPresentationSource | null, fallback: string): string {
  if (!order) return fallback
  if (isSuccessfulShopOrder(order)) return '订单已完成，请确认并保存下方卡密。'
  if (order.status === 'delivered' || order.status === 'completed') return '付款已确认，商品发放状态正在核对，请稍后手动刷新。'
  if (order.status === 'recharging') return '系统正在处理充值，请稍候刷新查看结果。'
  if (order.status === 'paid') return '付款已确认，系统正在处理发货。'
  if (order.status === 'pending') {
    return order.payment_init_status === 'ready'
      ? '请在订单过期前完成支付。'
      : '支付入口正在准备，请稍候刷新。'
  }
  if (order.status === 'cancelled') {
    return order.payment_init_status === 'manual_review'
      ? '支付结果仍需人工核对，请勿重复付款。'
      : '该订单未完成支付，请重新购买。'
  }
  if (order.status === 'refunding') return '退款申请正在处理，当前卡密不可继续使用。'
  if (order.status === 'refunded') return '订单款项已退回，相关卡密已撤销。'
  if (order.status === 'refund_failed') return '退款处理异常，工作人员会继续核对。'
  return '请稍后刷新查看最新状态。'
}
