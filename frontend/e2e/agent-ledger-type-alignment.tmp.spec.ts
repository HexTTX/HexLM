/******************************************************************************
 *  File: frontend/e2e/agent-ledger-type-alignment.tmp.spec.ts
 *  Description: Frontend module for agent-ledger-type-alignment tmp spec, with helpers and types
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

test('agent ledger type divider aligns with the search and filter midpoint after reloads', async ({ page }) => {
  await mockAuthenticatedAdminSession(page);
  await page.route('**/api/v1/apps', route => route.fulfill({ json: [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }] }));
  await page.route('**/api/v1/apps/e2e-app', route => route.fulfill({ json: { app_id: 'e2e-app', name: 'E2E App', status: 'active', agent_enabled: true } }));
  await page.route('**/api/v1/agents/ledger*', route => route.fulfill({ json: { items: [{ log_id: 'ledger-1', created_at: '2026-07-10T19:00:00Z', license_user_id: 'agent-1', username: 'E2E Agent', type: 'admin', money_change: 500, before_money: 4700, after_money: 5200, related_type: 'admin_adjustment', related_id: 'DEMO-ADJUST-001' }] } }));
  await page.setViewportSize({ width: 1440, height: 900 });

  for (let attempt = 0; attempt < 3; attempt += 1) {
    await page.goto('/agent/ledger');
    await page.waitForLoadState('networkidle');
    const row = page.getByTestId('agent-ledger-desktop-row');
    await expect(row).toBeVisible();
    await expect(row).toHaveAttribute('data-grid-template', /\S+/);
    const [search, filters, type, time, rowBox] = await Promise.all([
      page.getByTestId('list-search-field').boundingBox(),
      page.getByTestId('list-search-filters').boundingBox(),
      row.locator(':scope > div').nth(5).boundingBox(),
      row.locator(':scope > div').nth(6).boundingBox(),
      row.boundingBox(),
    ]);
    expect(search).not.toBeNull();
    expect(filters).not.toBeNull();
    expect(type).not.toBeNull();
    expect(time).not.toBeNull();
    expect(rowBox).not.toBeNull();
    const midpoint = (search!.x + search!.width + filters!.x) / 2;
    expect(Math.abs(type!.x - midpoint)).toBeLessThan(1);
    expect(Math.abs(time!.x + time!.width - (rowBox!.x + rowBox!.width))).toBeLessThan(1);
  }
});
