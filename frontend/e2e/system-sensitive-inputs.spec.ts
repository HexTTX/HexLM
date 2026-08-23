/******************************************************************************
 *  File: frontend/e2e/system-sensitive-inputs.spec.ts
 *  Description: Frontend module for system-sensitive-inputs spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-26
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

async function mockSystemWebhookApi(page: Page) {
  await page.route('**/api/**', async route => {
    const { pathname } = new URL(route.request().url())

    if (pathname === '/api/install/status') {
      await route.fulfill({ json: { installed: true } })
      return
    }

    if (pathname === '/api/v1/system/webhooks' || pathname === '/api/v1/system/webhook-deliveries') {
      await route.fulfill({ json: { total: 0, items: [] } })
      return
    }

    await route.fulfill({ json: {} })
  })
}

test.beforeEach(async ({ page }) => {
  await mockSystemWebhookApi(page)
  await mockAuthenticatedAdminSession(page)
})

test('uses a native password input for hidden webhook credentials', async ({ page }) => {
  await page.goto('/system/settings?tab=webhooks')

  const botToken = page.getByTestId('webhook-config-field-botToken')
  await expect(botToken).toBeVisible()
  await expect(botToken).toHaveAttribute('type', 'password')

  await botToken.fill('e2e-webhook-secret')
  await expect(botToken).toHaveValue('e2e-webhook-secret')
})
