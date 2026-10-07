/******************************************************************************
 *  File: frontend/e2e/docs-tools-mobile-actions.spec.ts
 *  Description: Frontend module for docs-tools-mobile-actions spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-17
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

const docsGroups = [
  {
    id: 'client-example',
    scope: 'client',
    endpoints: [
      { method: 'GET', path: '/api/example/items', name: '读取示例条目', auth: false },
    ],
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

    if (path === '/api/v1/docs/api') {
      await route.fulfill({ json: { groups: docsGroups } });
      return;
    }

    if (path === '/api/example/items') {
      await route.fulfill({ json: { code: 0, message: 'ok' } });
      return;
    }

    await route.fulfill({ json: {} });
  });
});

test('keeps docs tool response and history actions usable on mobile', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await page.goto('/docs/tools');

  await page.getByTestId('docs-request-send-button').click();

  const responseTitle = page.getByText('响应结果', { exact: true });
  const copyButton = page.getByTestId('docs-response-copy-button');
  const historyDeleteButton = page.getByTestId('docs-history-item-delete-button');

  await expect(responseTitle).toBeVisible();
  await expect(copyButton).toBeVisible();
  await expect(copyButton.getByTestId('docs-response-copy-label')).toBeHidden();
  await expect(historyDeleteButton).toBeVisible();

  const [titleBox, copyBox] = await Promise.all([
    responseTitle.boundingBox(),
    copyButton.boundingBox(),
  ]);
  expect(titleBox?.height).toBeLessThanOrEqual(24);
  expect(copyBox?.width).toBeLessThanOrEqual(32);

  await page.screenshot({ path: 'test-results/docs-tools-mobile-actions.png', fullPage: true });
  await page.getByTestId('docs-history-panel').screenshot({
    path: 'test-results/docs-tools-mobile-history.png',
  });
});

test('keeps the full copy control in the desktop header', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/docs/tools');

  await page.getByTestId('docs-request-send-button').click();

  await expect(page.getByTestId('docs-response-copy-label')).toBeVisible();
  await page.getByTestId('docs-response-header').screenshot({
    path: 'test-results/docs-tools-desktop-response-header.png',
  });
});
