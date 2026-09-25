/******************************************************************************
 *  File: frontend/e2e/payment-channel-scrollbar-layout.spec.ts
 *  Description: Frontend module for payment-channel-scrollbar-layout spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-01
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { test } from '@playwright/test'
import { expectScrollbarContentAlignment, mockScrollbarContentAlignmentApi } from './helpers/scrollbar-content-alignment'

test.beforeEach(async ({ page }) => { await mockScrollbarContentAlignmentApi(page) })

test('aligns payment channel panels with header actions when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  // The list lives on the 收款配置 tab, so its boundary is the 系统设置 content panel under the header actions.
  await expectScrollbarContentAlignment(page, { contentTestId: 'system-settings-content', pageTestId: 'system-settings-page', path: '/system/settings?tab=payments' })
})
