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
  it('presents a paid order as still being delivered', () => {
    const order = {
      status: 'paid',
      payment_init_status: 'ready',
    }

    expect(shopOrderStatusLabel(order)).toBe('支付成功，正在发货')
    expect(shopOrderStatusMessage(order, 'fallback')).toBe('付款已确认，系统正在处理发货。')
  })
})
