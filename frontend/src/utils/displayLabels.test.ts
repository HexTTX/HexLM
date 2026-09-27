/******************************************************************************
 *  File: frontend/src/utils/displayLabels.test.ts
 *  Description: Frontend module for displayLabels test, with helpers and types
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

import { describe, expect, it } from 'vitest'
import {
  getActivationSourceLabel,
  getCardTypeLabel,
  getLicenseUserStatusLabel,
  getOrderSourceLabel,
  getScriptErrorLevelLabel,
  getWebhookDeliveryStatusLabel
} from './displayLabels'

describe('display labels', () => {
  it('localizes card types while preserving custom Chinese names', () => {
    expect(getCardTypeLabel('time')).toBe('时卡')
    expect(getCardTypeLabel('points')).toBe('点卡')
    expect(getCardTypeLabel('month')).toBe('月卡')
    expect(getCardTypeLabel('unbind')).toBe('换绑卡')
    expect(getCardTypeLabel('自定义套餐')).toBe('自定义套餐')
  })

  it('localizes activation and order sources', () => {
    expect(getActivationSourceLabel('manual')).toBe('手动激活')
    expect(getActivationSourceLabel('card')).toBe('卡密激活')
    expect(getOrderSourceLabel('shop')).toBe('商城')
    expect(getOrderSourceLabel('')).toBe('官方商城')
  })

  it('localizes statuses and script warning aliases', () => {
    expect(getScriptErrorLevelLabel('warning')).toBe('警告')
    expect(getWebhookDeliveryStatusLabel('success')).toBe('成功')
    expect(getWebhookDeliveryStatusLabel('processing')).toBe('投递中')
    expect(getLicenseUserStatusLabel('active')).toBe('正常')
    expect(getLicenseUserStatusLabel('banned')).toBe('封禁')
    expect(getLicenseUserStatusLabel('locked')).toBe('已锁定')
  })
})
