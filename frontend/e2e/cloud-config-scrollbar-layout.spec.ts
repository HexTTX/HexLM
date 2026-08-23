/******************************************************************************
 *  File: frontend/e2e/cloud-config-scrollbar-layout.spec.ts
 *  Description: Frontend module for cloud-config-scrollbar-layout spec, with helpers and types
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
import {
  expectScrollbarContentAlignment,
  mockScrollbarContentAlignmentApi,
} from './helpers/scrollbar-content-alignment'

test.beforeEach(async ({ page }) => {
  await mockScrollbarContentAlignmentApi(page)
})

test('aligns cloud config panels with header actions when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')

  await expectScrollbarContentAlignment(page, {
    contentTestId: 'cloud-config-content',
    pageTestId: 'cloud-config-page',
    scrollContainerTestId: 'cloud-config-list-scroll',
    path: '/cloud/config',
  })
})
