/******************************************************************************
 *  File: frontend/e2e/agent-supply-amount-alignment.tmp.spec.ts
 *  Description: Frontend module for agent-supply-amount-alignment tmp spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-12
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test } from '@playwright/test';
import { mockAuthenticatedAdminSession } from './helpers/auth';

test('supply amount divider aligns with the search and filter midpoint after reloads', async ({ page }) => {
  await mockAuthenticatedAdminSession(page);
  await page.route('**/api/v1/apps', route => route.fulfill({ json: [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }] }));
  await page.route('**/api/v1/apps/e2e-app', route => route.fulfill({ json: { app_id: 'e2e-app', name: 'E2E App', status: 'active', agent_enabled: true } }));
  await page.route('**/api/v1/agents/supply*', route => route.fulfill({ json: { items: [{ id: 'supply-1', order_no: 'SUP-001', agent_name: 'E2E Agent', product_name: 'E2E Product', product_type: 'time', quantity: 20, total_price: 12345, unit_price: 617.25, status: 'pending', cards: [], remark: '', created_at: '2026-01-01T00:00:00Z', completed_at: null }] } }));
  await page.setViewportSize({ width: 1440, height: 900 });

  for (let attempt = 0; attempt < 3; attempt += 1) {
    await page.goto('/agent/supply');
    await page.waitForLoadState('networkidle');
    const row = page.getByTestId('agent-supply-desktop-row');
    await expect(row).toBeVisible();
    await expect(row).toHaveAttribute('data-grid-template', /\S+/);
    const [search, filters, amount] = await Promise.all([
      page.getByTestId('list-search-field').boundingBox(),
      page.getByTestId('list-search-filters').boundingBox(),
      row.locator(':scope > div').nth(4).boundingBox()
    ]);
    expect(search).not.toBeNull();
    expect(filters).not.toBeNull();
    expect(amount).not.toBeNull();
    const midpoint = (search!.x + search!.width + filters!.x) / 2;
    expect(Math.abs(amount!.x - midpoint)).toBeLessThan(1);
  }
});
