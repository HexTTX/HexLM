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
  getScriptErrorLevelLabel,
  getWebhookDeliveryStatusLabel
} from './displayLabels'

describe('display labels', () => {
  it('localizes statuses and script warning aliases', () => {
    expect(getScriptErrorLevelLabel('warning')).toBe('警告')
    expect(getWebhookDeliveryStatusLabel('success')).toBe('成功')
    expect(getWebhookDeliveryStatusLabel('processing')).toBe('投递中')
  })
})
