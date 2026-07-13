import { expect, test } from '@playwright/test';

test('script error detail keeps long stack content within the desktop dialog', async ({ page }) => {
  const longStack = Array.from({ length: 500 }, (_, index) => `at module.js:${index + 1}:1`).join('\n');
  await page.addInitScript(() => {
    localStorage.setItem('token', 'e2e-admin-token');
    localStorage.setItem('user', JSON.stringify({ username: 'e2e-admin', role: 'admin' }));
    localStorage.setItem('token_expires_at', String(Date.now() + 60 * 60 * 1000));
  });
  await page.route('**/api/v1/apps', route => route.fulfill({ json: [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }] }));
  await page.route('**/api/v1/apps/e2e-app', route => route.fulfill({ json: { app_id: 'e2e-app', name: 'E2E App', status: 'active' } }));
  await page.route('**/api/v1/logs/script-errors*', route => route.fulfill({ json: { items: [{ id: 1, created_at: '2026-07-10T19:00:00Z', app_id: 'e2e-app', license_user_id: 'user-1', username: 'E2E User', level: 'error', module: 'payment', error_code: 'PAY-500', message: '支付脚本异常', stack: longStack, file_name: 'module.js', line_no: 1, column_no: 1 }], total: 1 } }));
  await page.route('**/api/v1/logs/script-errors/stats*', route => route.fulfill({ json: { total: 1, error_count: 1, fatal_count: 0, warn_count: 0, today_count: 1, affected_users: 1 } }));
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/audit/script-errors');
  await page.waitForLoadState('networkidle');

  await page.getByRole('button', { name: '查看详情' }).click();
  const scrollArea = page.getByTestId('script-error-detail-scroll-area');
  const stack = page.getByTestId('script-error-detail-stack');
  await expect(scrollArea).toBeVisible();
  await expect(stack).toBeVisible();
  const [dialogBox, stackMetrics] = await Promise.all([
    scrollArea.locator('..').boundingBox(),
    stack.evaluate(element => ({ clientHeight: element.clientHeight, scrollHeight: element.scrollHeight })),
  ]);
  expect(dialogBox).not.toBeNull();
  expect(dialogBox!.height).toBeLessThanOrEqual(836);
  expect(stackMetrics.scrollHeight).toBeGreaterThan(stackMetrics.clientHeight);
});
