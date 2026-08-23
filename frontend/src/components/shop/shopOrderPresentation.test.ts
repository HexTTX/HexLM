/******************************************************************************
 *  File: frontend/src/components/shop/shopOrderPresentation.test.ts
 *  Description: Frontend module for shopOrderPresentation test, with helpers and types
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

import { describe, expect, it } from 'vitest'

import {
  shopOrderStatusLabel,
  shopOrderStatusMessage,
} from './shopOrderPresentation'

describe('shop order presentation', () => {
  it('presents recharging as an independent processing state', () => {
    const order = {
      status: 'recharging',
      payment_init_status: 'ready',
    }

    expect(shopOrderStatusLabel(order)).toBe('充值中')
    expect(shopOrderStatusMessage(order, 'fallback')).toBe('系统正在处理充值，请稍候刷新查看结果。')
  })
})
