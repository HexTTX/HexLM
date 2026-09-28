/******************************************************************************
 *  File: frontend/src/utils/displayLabels.ts
 *  Description: Frontend module for displayLabels, exporting getOrderSourceLabel
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-10
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

const chineseTextPattern = /[\u4e00-\u9fff]/

function labelFrom(value: string | null | undefined, labels: Record<string, string>, fallback: string): string {
  const normalized = value?.trim()
  if (!normalized) return '-'
  return labels[normalized] ?? (chineseTextPattern.test(normalized) ? normalized : fallback)
}

export function getOrderSourceLabel(value: string | null | undefined): string {
  if (!value?.trim()) return '官方商城'
  return labelFrom(value, {
    admin: '后台',
    agent: '代理',
    card: '卡密支付',
    client: '客户端',
    manual: '手动创建',
    payment_callback: '支付回调',
    shop: '商城'
  }, '其他来源')
}

export function getWebhookDeliveryStatusLabel(value: string | null | undefined): string {
  return labelFrom(value, {
    failed: '失败',
    pending: '待发送',
    processing: '投递中',
    retrying: '重试中',
    success: '成功'
  }, '未知状态')
}

export function getScriptErrorLevelLabel(value: string | null | undefined): string {
  return labelFrom(value, {
    debug: '调试',
    error: '异常',
    fatal: '致命',
    info: '信息',
    warn: '警告',
    warning: '警告'
  }, '未知级别')
}
