import { expect, test } from '@playwright/test';

test('agent detail dialog presents desktop overview, metrics, and records', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('token', 'e2e-admin-token');
    localStorage.setItem('user', JSON.stringify({ username: 'e2e-admin', role: 'admin' }));
    localStorage.setItem('token_expires_at', String(Date.now() + 60 * 60 * 1000));
  });
  await page.route('**/api/v1/apps', route => route.fulfill({ json: [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }] }));
  await page.route('**/api/v1/apps/e2e-app', route => route.fulfill({ json: { app_id: 'e2e-app', name: 'E2E App', status: 'active', agent_enabled: true } }));
  await page.route('**/api/v1/agents*', route => route.fulfill({ json: { items: [{ id: 'agent-1', user_id: 'user-1', name: 'E2E Agent', contact: 'Alice', phone: '13800000001', email: 'alice@example.com', level: 'gold', status: 'active', discount_rate: 70, balance: 12345, total_sales: 98765, total_orders: 42, commission_rate: 15, authorized_apps: ['e2e-app'], username: 'e2e_agent', created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z', last_active_at: '2026-01-02T03:04:00Z' }] } }));
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/agent/list');
  await page.waitForLoadState('networkidle');

  await page.getByTestId('agent-desktop-row').getByRole('button', { name: '更多操作' }).click();
  await page.getByRole('menuitem', { name: '详情' }).click();

  const overview = page.getByTestId('agent-detail-overview-panel');
  const metrics = page.getByTestId('agent-detail-metrics-panel');
  const records = page.getByTestId('agent-detail-records-panel');
  await expect(overview).toBeVisible();
  await expect(metrics).toBeVisible();
  await expect(records).toBeVisible();
  await expect(page.getByTestId('agent-detail-desktop-status')).toContainText('正常');
  await expect(metrics).toContainText('账户余额');
  await expect(records).toContainText('E2E App');

  const [overviewBox, metricsBox] = await Promise.all([overview.boundingBox(), metrics.boundingBox()]);
  expect(overviewBox).not.toBeNull();
  expect(metricsBox).not.toBeNull();
  expect(metricsBox!.x).toBeGreaterThan(overviewBox!.x + overviewBox!.width);
});
