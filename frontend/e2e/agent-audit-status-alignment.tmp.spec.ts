/******************************************************************************
 *  File: frontend/e2e/agent-audit-status-alignment.tmp.spec.ts
 *  Description: Frontend module for agent-audit-status-alignment tmp spec, with helpers and types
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

test('audit status divider aligns with the search and filter midpoint after reloads', async ({ page }) => {
  await mockAuthenticatedAdminSession(page);
  await page.route('**/api/v1/apps', route => route.fulfill({ json: [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }] }));
  await page.route('**/api/v1/apps/e2e-app', route => route.fulfill({ json: { app_id: 'e2e-app', name: 'E2E App', status: 'active', agent_enabled: true } }));
  await page.route('**/api/v1/agents/audit*', route => route.fulfill({ json: { items: [{ record_id: 'audit-1', card_code: 'sample_alice', app_id: 'e2e-app', agent_id: 'agent-1', agent_name: 'Alice', product_name: 'Sample', supply_order: 'SUP-001', fetch_time: '2026-01-01T00:00:00Z', use_time: '2026-01-01T01:00:00Z', use_user: 'alice', status: 'used' }] } }));
  await page.setViewportSize({ width: 1440, height: 900 });

  for (let attempt = 0; attempt < 3; attempt += 1) {
    await page.goto('/agent/audit');
    await page.waitForLoadState('networkidle');
    const row = page.getByTestId('agent-audit-desktop-row');
    await expect(row).toBeVisible();
    await expect(row).toHaveAttribute('data-grid-template', /\S+/);
    const [search, filters, status] = await Promise.all([
      page.getByTestId('list-search-field').boundingBox(),
      page.getByTestId('list-search-filters').boundingBox(),
      row.locator(':scope > div').nth(3).boundingBox()
    ]);
    expect(search).not.toBeNull();
    expect(filters).not.toBeNull();
    expect(status).not.toBeNull();
    const midpoint = (search!.x + search!.width + filters!.x) / 2;
    expect(Math.abs(status!.x - midpoint)).toBeLessThan(1);
  }
});
