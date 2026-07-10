import { expect, test } from '@playwright/test';

const compensationRecords = [
  {
    record_id: 'e2e-compensation-1',
    created_at: '2026-05-18T08:30:00Z',
    app_id: 'e2e-app',
    license_user_id: 'e2e-user-1',
    username: 'DesktopUser',
    type: 'time',
    time_value: 120,
    points_value: 0,
    reason: '服务中断补偿',
    status: 'pending',
    operator_id: 0,
    operator_name: '',
    processed_at: null,
    user_id: 'e2e-admin',
  },
  {
    record_id: 'e2e-compensation-2',
    created_at: '2026-05-18T09:00:00Z',
    app_id: 'e2e-app',
    license_user_id: 'e2e-user-2',
    username: 'ProcessedUser',
    type: 'points',
    time_value: 0,
    points_value: 30,
    reason: '活动补发点数',
    status: 'approved',
    operator_id: 1,
    operator_name: 'Admin',
    processed_at: '2026-05-18T09:10:00Z',
    user_id: 'e2e-admin',
  },
];

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('token', 'e2e-test-token');
    localStorage.setItem('token_expires_at', String(Date.now() + 60 * 60 * 1000));
    localStorage.setItem('user', JSON.stringify({ username: 'E2E Admin', role: 'admin' }));
  });

  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname;

    if (path === '/api/install/status') {
      await route.fulfill({ json: { installed: true } });
      return;
    }

    if (path === '/api/v1/apps') {
      await route.fulfill({ json: [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }] });
      return;
    }

    if (path === '/api/v1/compensations') {
      await route.fulfill({ json: { items: compensationRecords } });
      return;
    }

    await route.fulfill({ json: {} });
  });
});

test('renders desktop compensation monitoring cards with mocked data', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 960 });
  await page.goto('/license/compensations');

  const cards = page.getByTestId('compensation-desktop-card');
  await expect(cards).toHaveCount(2);
  await expect(cards.nth(0).getByTestId('compensation-desktop-user')).toContainText('DesktopUser');
  await expect(cards.nth(0).getByTestId('compensation-desktop-value')).toContainText('+2 小时');
  await expect(cards.nth(0).getByTestId('compensation-desktop-actions')).toContainText('通过');
  await expect(cards.nth(1).getByTestId('compensation-desktop-audit')).toContainText('处理人 Admin');
  await expect(page.getByTestId('compensation-mobile-list')).toBeHidden();
});
