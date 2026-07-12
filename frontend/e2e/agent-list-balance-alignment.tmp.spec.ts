import { expect, test } from '@playwright/test';

test('agent balance divider aligns with the search and filter midpoint after reloads', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('token', 'e2e-admin-token');
    localStorage.setItem('user', JSON.stringify({ username: 'e2e-admin', role: 'admin' }));
    localStorage.setItem('token_expires_at', String(Date.now() + 60 * 60 * 1000));
  });
  await page.route('**/api/v1/apps', route => route.fulfill({ json: [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }] }));
  await page.route('**/api/v1/apps/e2e-app', route => route.fulfill({ json: { app_id: 'e2e-app', name: 'E2E App', status: 'active', agent_enabled: true } }));
  await page.route('**/api/v1/agents*', route => route.fulfill({ json: { items: [{ id: 'agent-1', user_id: 'user-1', name: 'E2E Agent', contact: 'Alice', phone: '13800000001', email: 'alice@example.com', level: 'gold', status: 'active', discount_rate: 70, balance: 12345, total_sales: 98765, total_orders: 42, commission_rate: 15, authorized_apps: [], username: 'e2e_agent', created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z' }] } }));
  await page.setViewportSize({ width: 1440, height: 900 });

  for (let attempt = 0; attempt < 3; attempt += 1) {
    await page.goto('/agent/list');
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(250);
    const row = page.getByTestId('agent-desktop-row');
    await expect(row).toBeVisible();
    const [search, filters, balance] = await Promise.all([
      page.getByTestId('list-search-field').boundingBox(),
      page.getByTestId('list-search-filters').boundingBox(),
      row.locator(':scope > div').nth(4).boundingBox()
    ]);
    expect(search).not.toBeNull();
    expect(filters).not.toBeNull();
    expect(balance).not.toBeNull();
    const midpoint = (search!.x + search!.width + filters!.x) / 2;
    expect(Math.abs(balance!.x - midpoint)).toBeLessThan(1);
  }
});
