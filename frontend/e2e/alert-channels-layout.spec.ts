/******************************************************************************
 *  File: frontend/e2e/alert-channels-layout.spec.ts
 *  Description: The alert channel page keeps its three panels stacked below xl and side by side above
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-24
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

type PanelPosition = {
  x: number;
  y: number;
};

async function mockSystemWebhookApi(page: Page) {
  await page.route('**/api/**', async route => {
    const { pathname } = new URL(route.request().url());

    if (pathname === '/api/install/status') {
      await route.fulfill({ json: { installed: true } });
      return;
    }

    if (pathname === '/api/v1/me/alert-channels') {
      await route.fulfill({ json: { total: 0, items: [] } });
      return;
    }

    if (pathname === '/api/v1/me/alert-deliveries') {
      await route.fulfill({ json: { total: 0, items: [] } });
      return;
    }

    await route.fulfill({ json: {} });
  });
}

async function readWebhooksLayout(page: Page) {
  return page.evaluate(() => {
    const channel = document.querySelector<HTMLElement>('[data-testid="webhook-channel-panel"]');
    const config = document.querySelector<HTMLElement>('[data-testid="webhook-config-panel"]');
    const logs = document.querySelector<HTMLElement>('[data-testid="webhook-log-panel"]');

    if (!channel || !config || !logs || !channel.parentElement) {
      throw new Error('告警渠道布局面板未就绪');
    }

    const position = (element: HTMLElement): PanelPosition => {
      const rect = element.getBoundingClientRect();
      return { x: Math.round(rect.x), y: Math.round(rect.y) };
    };

    return {
      direction: getComputedStyle(channel.parentElement).flexDirection,
      channel: position(channel),
      config: position(config),
      logs: position(logs),
      clientWidth: document.documentElement.clientWidth,
      scrollWidth: document.documentElement.scrollWidth,
    };
  });
}

test.beforeEach(async ({ page }) => {
  await mockSystemWebhookApi(page);
  await mockAuthenticatedAdminSession(page);
});

test('keeps the alert channel workspace stacked below xl and aligned on wide desktops', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/me/alerts');
  await expect(page.getByTestId('webhook-channel-panel')).toBeVisible();

  const mobileLayout = await readWebhooksLayout(page);
  expect(mobileLayout.direction).toBe('column');
  expect(mobileLayout.scrollWidth).toBe(mobileLayout.clientWidth);

  await page.setViewportSize({ width: 990, height: 1560 });
  const compactLayout = await readWebhooksLayout(page);
  expect(compactLayout.direction).toBe('column');
  expect(compactLayout.scrollWidth).toBe(compactLayout.clientWidth);

  await page.setViewportSize({ width: 1279, height: 900 });
  expect((await readWebhooksLayout(page)).direction).toBe('column');

  await page.setViewportSize({ width: 1440, height: 900 });
  const desktopLayout = await readWebhooksLayout(page);

  expect(desktopLayout.direction).toBe('row');
  expect(desktopLayout.channel.y).toBe(desktopLayout.config.y);
  expect(desktopLayout.config.y).toBe(desktopLayout.logs.y);
  expect(desktopLayout.channel.x).toBeLessThan(desktopLayout.config.x);
  expect(desktopLayout.config.x).toBeLessThan(desktopLayout.logs.x);
  expect(desktopLayout.scrollWidth).toBe(desktopLayout.clientWidth);
});

test('opens from the avatar menu as its own page', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/dashboard/overview');
  await page.getByTestId('admin-profile-menu-trigger').click();
  await page.getByTestId('admin-alert-channels').click();
  await expect(page).toHaveURL(/\/me\/alerts$/);
  await expect(page.getByTestId('webhook-channel-title')).toHaveText('告警渠道');
  await expect(page.getByTestId('alert-channels-content')).toBeVisible();
});
