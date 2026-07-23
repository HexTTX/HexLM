import { expect, test } from '@playwright/test';
import { mockAuthenticatedAdminSession } from './helpers/auth';

let cardRequestCount = 0;
let cardRequestObserved: Promise<void>;
let observeCardRequest: () => void;
let cardResponseReleased: Promise<void>;
let releaseCardResponse: () => void;

test.beforeEach(async ({ page }) => {
  cardRequestCount = 0;
  cardRequestObserved = new Promise(resolve => {
    observeCardRequest = resolve;
  });
  cardResponseReleased = new Promise(resolve => {
    releaseCardResponse = resolve;
  });
  await mockAuthenticatedAdminSession(page);

  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname;

    if (path === '/api/install/status') {
      await route.fulfill({ json: { installed: true } });
      return;
    }

    if (path === '/api/v1/apps') {
      await route.fulfill({
        json: [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      });
      return;
    }

    if (path === '/api/v1/apps/e2e-app') {
      await route.fulfill({
        json: { app_id: 'e2e-app', name: 'E2E App', login_mode: 'card' },
      });
      return;
    }

    if (path === '/api/v1/license/users') {
      await route.fulfill({
        json: {
          items: [{
            id: 'e2e-user',
            username: 'E2E User',
            email: 'e2e@example.com',
            status: 'active',
            balance_time: 120,
            balance_points: 20,
            vip_level: 0,
            device_id: '',
            register_time: '2026-07-23T00:00:00Z',
            last_login: null,
          }],
          total: 1,
        },
      });
      return;
    }

    if (path === '/api/v1/license/cards') {
      cardRequestCount += 1;
      observeCardRequest();
      await cardResponseReleased;
      await route.fulfill({
        json: {
          items: [{
            id: 'e2e-card',
            code: 'E2E-CARD-0001',
            type: 'trial',
            time_value: 1440,
            points_value: 0,
            status: 'unused',
            used_by_name: '',
            expires_at: null,
            created_at: '2026-07-23T00:00:00Z',
          }],
          total: 1,
        },
      });
      return;
    }

    await route.fulfill({ json: {} });
  });
});

test('keeps the admin route stage covered while license pages switch', async ({ page }, testInfo) => {
  const browserErrors: string[] = [];
  page.on('console', message => {
    if (message.type() === 'error') browserErrors.push(message.text());
  });
  page.on('pageerror', error => browserErrors.push(error.message));

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/license/users');

  const routeStage = page.getByTestId('admin-route-stage');
  const routeLayer = routeStage.getByTestId('admin-route-layer');
  const headerActions = page.locator('#page-header-actions');
  const footerActions = page.locator('#page-footer-actions');

  await expect(routeStage).toBeVisible();
  await expect(page.getByTestId('license-user-page')).toBeVisible();
  await expect(page.getByText('E2E App', { exact: true })).toBeVisible();
  await routeStage.screenshot({ path: testInfo.outputPath('users-before-intent.png') });

  const cardTab = page.locator('[data-page-tabs-list]').getByRole('tab', { name: '卡密管理' });
  await cardTab.hover();
  await page.waitForTimeout(80);
  expect(cardRequestCount).toBe(0);
  await cardRequestObserved;
  expect(cardRequestCount).toBe(1);
  await expect(page).toHaveURL(/\/license\/users$/);

  const prefetchedCardsResponse = page.waitForResponse(response =>
    new URL(response.url()).pathname === '/api/v1/license/cards' && response.status() === 200,
  );
  releaseCardResponse();
  await prefetchedCardsResponse;

  await cardTab.click();
  await expect(routeStage).toBeVisible();
  await page.waitForTimeout(80);
  await routeStage.screenshot({ path: testInfo.outputPath('cards-during-transition.png') });

  await expect(page.getByTestId('license-card-page')).toBeVisible();
  await expect(routeLayer).toHaveCount(1);
  await routeStage.screenshot({ path: testInfo.outputPath('cards-after-transition.png') });
  await expect(headerActions.getByRole('button', { name: '导出' })).toBeVisible();
  await expect(headerActions.getByRole('button', { name: '刷新' })).toBeVisible();
  await expect(headerActions.getByRole('button')).toHaveCount(2);
  await expect(footerActions).toContainText('1 张');

  await page.locator('[data-page-tabs-list]').getByRole('tab', { name: '用户档案' }).click();
  await expect(routeStage).toBeVisible();
  await page.waitForTimeout(80);
  await routeStage.screenshot({ path: testInfo.outputPath('users-during-return-transition.png') });

  await expect(page.getByTestId('license-user-page')).toBeVisible();
  await expect(routeLayer).toHaveCount(1);
  await routeStage.screenshot({ path: testInfo.outputPath('users-after-return-transition.png') });
  await expect(headerActions.getByRole('button')).toHaveCount(2);
  await expect(footerActions).toContainText('1 人');
  await expect(footerActions).not.toContainText('张');
  expect(browserErrors).toEqual([]);
});
