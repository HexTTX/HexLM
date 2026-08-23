/******************************************************************************
 *  File: frontend/e2e/compensation-record.spec.ts
 *  Description: Frontend module for compensation-record spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-11
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test, type Page } from '@playwright/test';
import { mockAuthenticatedAdminSession } from './helpers/auth';

async function expectNoPageHorizontalOverflow(page: Page) {
  const viewport = await page.evaluate(() => ({
    clientWidth: document.documentElement.clientWidth,
    scrollWidth: document.documentElement.scrollWidth,
  }));

  expect(viewport.scrollWidth).toBe(viewport.clientWidth);
}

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
  await mockAuthenticatedAdminSession(page);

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
  await expectNoPageHorizontalOverflow(page);
});

test('keeps compensation records on the desktop tree at compact widths', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/license/compensations');

  await expect(page.getByTestId('compensation-mobile-list')).toBeVisible();
  await expect(page.getByTestId('compensation-desktop-card')).toHaveCount(0);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/license/compensations');

  const compactCards = page.getByTestId('compensation-desktop-card');
  const compactSearch = page.getByTestId('compensation-search-field');
  const compactFilters = page.getByTestId('compensation-status-filters');
  const compactGrid = compactCards.nth(1).getByTestId('compensation-desktop-main');
  await expect(compactCards).toHaveCount(2);
  const compactToolbarGeometry = await Promise.all([
    compactSearch.boundingBox(),
    compactFilters.boundingBox(),
  ]);
  expect(compactToolbarGeometry[0]).not.toBeNull();
  expect(compactToolbarGeometry[1]).not.toBeNull();
  expect(compactToolbarGeometry[1]!.x).toBeGreaterThan(compactToolbarGeometry[0]!.x);
  expect(compactToolbarGeometry[1]!.y).toBeLessThan(
    compactToolbarGeometry[0]!.y + compactToolbarGeometry[0]!.height,
  );
  expect(compactToolbarGeometry[1]!.y + compactToolbarGeometry[1]!.height).toBeGreaterThan(
    compactToolbarGeometry[0]!.y,
  );
  await expect(compactCards.nth(0).getByTestId('compensation-desktop-actions')).toContainText('通过');
  const compactGridColumns = await compactGrid.evaluate(element =>
    getComputedStyle(element).gridTemplateColumns.split(' ').map(parseFloat),
  );
  expect(compactGridColumns).toHaveLength(5);
  expect(compactGridColumns[1]).toBeGreaterThan(220);
  expect(compactGridColumns[3]).toBeCloseTo(72, 0);
  expect(compactGridColumns[4]).toBeCloseTo(72, 0);
  await expect(page.getByTestId('compensation-mobile-list')).toBeHidden();
  await expectNoPageHorizontalOverflow(page);
});
