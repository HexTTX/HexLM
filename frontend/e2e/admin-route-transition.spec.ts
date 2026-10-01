/******************************************************************************
 *  File: frontend/e2e/admin-route-transition.spec.ts
 *  Description: Frontend module for admin-route-transition spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-23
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
import { endUserFixture } from './helpers/end-user-fixtures';
import { cardBatchFixture } from './helpers/card-batch-fixtures';

type RouteObservation = {
  minLayerCount: number;
  minOpaqueLayerCount: number;
  maxLayerCount: number;
  longTaskCount: number;
  longTaskDuration: number;
};

type FrameCadenceObservation = {
  switchWindowDuration: number;
  framesOver34ms: number;
  maxFrameInterval: number;
};

type CardResponseMode = 'data' | 'empty' | 'fail';

async function startRouteObservation(page: Page) {
  await page.evaluate(() => {
    const host = window as typeof window & {
      __adminRouteObservation?: {
        minLayerCount: number;
        minOpaqueLayerCount: number;
        maxLayerCount: number;
        longTasks: number[];
      };
      __adminRouteLayerObserver?: MutationObserver;
      __adminRouteLongTaskObserver?: PerformanceObserver;
      __adminRouteFrame?: number;
    };
    const stage = document.querySelector('[data-testid="admin-route-stage"]');
    if (!stage) throw new Error('admin route stage is unavailable');

    const observation = {
      minLayerCount: Number.POSITIVE_INFINITY,
      minOpaqueLayerCount: Number.POSITIVE_INFINITY,
      maxLayerCount: 0,
      longTasks: [] as number[],
    };
    const sampleLayers = () => {
      const layers = Array.from(stage.querySelectorAll<HTMLElement>('[data-testid="admin-route-layer"]'));
      const layerCount = layers.length;
      const opaqueLayerCount = layers.filter(layer => Number.parseFloat(getComputedStyle(layer).opacity) >= 0.99).length;
      observation.minLayerCount = Math.min(observation.minLayerCount, layerCount);
      observation.minOpaqueLayerCount = Math.min(observation.minOpaqueLayerCount, opaqueLayerCount);
      observation.maxLayerCount = Math.max(observation.maxLayerCount, layerCount);
    };

    sampleLayers();
    host.__adminRouteObservation = observation;
    host.__adminRouteLayerObserver?.disconnect();
    host.__adminRouteLayerObserver = new MutationObserver(sampleLayers);
    host.__adminRouteLayerObserver.observe(stage, { childList: true, subtree: true });
    if (host.__adminRouteFrame) cancelAnimationFrame(host.__adminRouteFrame);
    const sampleFrame = () => {
      sampleLayers();
      host.__adminRouteFrame = requestAnimationFrame(sampleFrame);
    };
    sampleFrame();
    host.__adminRouteLongTaskObserver?.disconnect();
    if (PerformanceObserver.supportedEntryTypes?.includes('longtask')) {
      host.__adminRouteLongTaskObserver = new PerformanceObserver(list => {
        observation.longTasks.push(...list.getEntries().map(entry => entry.duration));
      });
      host.__adminRouteLongTaskObserver.observe({ type: 'longtask', buffered: true });
    }
  });
}

async function readRouteObservation(page: Page): Promise<RouteObservation> {
  return page.evaluate(() => {
    const host = window as typeof window & {
      __adminRouteObservation?: { maxLayerCount: number; longTasks: number[] };
    };
    const observation = host.__adminRouteObservation;
    if (!observation) throw new Error('route observation was not started');

    return {
      minLayerCount: observation.minLayerCount,
      minOpaqueLayerCount: observation.minOpaqueLayerCount,
      maxLayerCount: observation.maxLayerCount,
      longTaskCount: observation.longTasks.length,
      longTaskDuration: observation.longTasks.reduce((total, duration) => total + duration, 0),
    };
  });
}

function expectContinuousRouteStage(observation: RouteObservation) {
  expect(observation.minLayerCount).toBeGreaterThanOrEqual(1);
  expect(observation.minOpaqueLayerCount).toBeGreaterThanOrEqual(1);
  expect(observation.maxLayerCount).toBe(1);
}

async function startFrameCadenceObservation(page: Page) {
  await page.evaluate(() => {
    const host = window as typeof window & {
      __adminFrameCadenceObservation?: {
        startedAt: number;
        previousFrameAt?: number;
        framesOver34ms: number;
        maxFrameInterval: number;
      };
      __adminFrameCadenceFrame?: number;
    };

    if (host.__adminFrameCadenceFrame) cancelAnimationFrame(host.__adminFrameCadenceFrame);
    const observation = {
      startedAt: performance.now(),
      previousFrameAt: undefined as number | undefined,
      framesOver34ms: 0,
      maxFrameInterval: 0,
    };
    const sampleFrame = (timestamp: number) => {
      if (observation.previousFrameAt !== undefined) {
        const frameInterval = timestamp - observation.previousFrameAt;
        observation.maxFrameInterval = Math.max(observation.maxFrameInterval, frameInterval);
        if (frameInterval > 34) observation.framesOver34ms += 1;
      }
      observation.previousFrameAt = timestamp;
      host.__adminFrameCadenceFrame = requestAnimationFrame(sampleFrame);
    };

    host.__adminFrameCadenceObservation = observation;
    host.__adminFrameCadenceFrame = requestAnimationFrame(sampleFrame);
  });
}

async function readFrameCadenceObservation(page: Page): Promise<FrameCadenceObservation> {
  return page.evaluate(() => {
    const host = window as typeof window & {
      __adminFrameCadenceObservation?: {
        startedAt: number;
        framesOver34ms: number;
        maxFrameInterval: number;
      };
      __adminFrameCadenceFrame?: number;
    };
    const observation = host.__adminFrameCadenceObservation;
    if (!observation) throw new Error('frame cadence observation was not started');

    if (host.__adminFrameCadenceFrame) cancelAnimationFrame(host.__adminFrameCadenceFrame);
    host.__adminFrameCadenceFrame = undefined;
    return {
      switchWindowDuration: performance.now() - observation.startedAt,
      framesOver34ms: observation.framesOver34ms,
      maxFrameInterval: observation.maxFrameInterval,
    };
  });
}

async function waitForNextPaint(page: Page) {
  await page.evaluate(() => new Promise<void>(resolve => {
    requestAnimationFrame(() => requestAnimationFrame(() => resolve()));
  }));
}

let cardRequestCount = 0;
let cardRequestObserved: Promise<void>;
let observeCardRequest: () => void;
let cardResponseReleased: Promise<void>;
let releaseCardResponse: () => void;
let cardResponseMode: CardResponseMode = 'data';
let delayCardResponse = true;

function collectBrowserErrors(page: Page) {
  const browserErrors: string[] = [];
  page.on('console', message => {
    if (message.type() === 'error') browserErrors.push(message.text());
  });
  page.on('pageerror', error => browserErrors.push(error.message));
  return browserErrors;
}

test.beforeEach(async ({ page }) => {
  cardRequestCount = 0;
  cardResponseMode = 'data';
  delayCardResponse = true;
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
        json: {
          app_id: 'e2e-app',
          name: 'E2E App',
          login_mode: 'card',
          agent_enabled: true,
          cloud_enabled: true,
          market_enabled: true,
          promotion_enabled: true,
        },
      });
      return;
    }

    if (path === '/api/v1/license/users') {
      await route.fulfill({
        json: {
          items: [endUserFixture()],
          total: 1,
        },
      });
      return;
    }

    if (path === '/api/v1/license/cards') {
      cardRequestCount += 1;
      observeCardRequest();
      if (cardResponseMode === 'fail') {
        await route.fulfill({ status: 500, json: { message: '加载卡密列表失败' } });
        return;
      }
      if (cardResponseMode === 'empty') {
        await route.fulfill({ json: { items: [], total: 0 } });
        return;
      }
      if (delayCardResponse) await cardResponseReleased;
      await route.fulfill({
        json: {
          items: [cardBatchFixture()],
          total: 1,
        },
      });
      return;
    }

    if (path === '/api/v1/system/merchant-configs') {
      await route.fulfill({
        json: {
          max_name_chars: 30,
          items: [{
            merchant_config_id: 'e2e-merchant',
            name: 'E2E 微信',
            pay_channel: 'WeChat',
            wallet: 'WeChat',
            merchant_id: '1900000001',
            app_id: 'wx1234567890abcdef',
            verify_mode: 'PubKey',
            merchant_key_serial: 'E2E-SERIAL',
            channel_key_id: 'PUB_KEY_ID_0000000000000000000000000000',
            channel_key: '-----BEGIN PUBLIC KEY-----',
            merchant_key_set: true,
            api_v3_key_set: true,
            platform_certs: [],
            is_default: true,
            status: 'Enabled',
            daily_cap_minor: null,
            test_status: 'pass',
            test_message: '',
            tested_at: '2026-10-02T12:00:00+08:00',
            used: false,
            picked_by: [],
            updated_at: '2026-10-02T12:00:00+08:00',
          }],
        },
      });
      return;
    }

    if (path === '/api/v1/system/pay-refs') {
      await route.fulfill({ json: { items: [] } });
      return;
    }

    if (path === '/api/v1/logs/operation') {
      await route.fulfill({
        json: {
          items: [{
            log_id: 'e2e-operation-log',
            created_at: '2026-07-23T00:00:00Z',
            app_id: 'e2e-app',
            user_id: 'e2e-admin',
            operator_username: 'e2e-admin',
            operator_display_name: 'E2E Admin',
            operator_role: 'admin',
            module: 'card',
            action: 'generate',
            target_id: 'e2e-card',
            detail: '生成测试卡密',
            ip: '127.0.0.1',
            location: '本地测试',
            carrier: '',
            user_agent: 'Playwright',
            success: true,
            error: '',
          }],
          total: 32,
        },
      });
      return;
    }

    await route.fulfill({ json: {} });
  });
});

test('keeps the admin route stage covered while license pages switch', async ({ page }, testInfo) => {
  const browserErrors = collectBrowserErrors(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/license/users');

  const routeStage = page.getByTestId('admin-route-stage');
  const routeLayer = routeStage.getByTestId('admin-route-layer');
  const headerActions = page.locator('#page-header-actions');
  const footerActions = page.locator('#page-footer-actions');

  await expect(routeStage).toBeVisible();
  await expect(page.getByTestId('end-user-page')).toBeVisible();
  await expect(page.getByText('E2E App', { exact: true })).toBeVisible();
  await startRouteObservation(page);
  await routeStage.screenshot({ path: testInfo.outputPath('users-before-intent.png') });

  const cardTab = page.locator('[data-page-tabs-list]').getByRole('tab', { name: '卡密管理' });
  await cardTab.hover();
  await cardRequestObserved;
  expect(cardRequestCount).toBe(1);
  await expect(page).toHaveURL(/\/license\/users$/);

  const prefetchedCardsResponse = page.waitForResponse(response =>
    new URL(response.url()).pathname === '/api/v1/license/cards' && response.status() === 200,
  );
  releaseCardResponse();
  await prefetchedCardsResponse;

  expect(await page.getByTestId('end-user-page').evaluate(element => getComputedStyle(element).animation)).toBe('none');

  await startFrameCadenceObservation(page);
  await cardTab.click();
  await expect(routeStage).toBeVisible();
  await waitForNextPaint(page);
  await routeStage.screenshot({ path: testInfo.outputPath('cards-during-transition.png') });

  await expect(page.getByTestId('card-batch-page')).toBeVisible();
  expect(await page.getByTestId('card-batch-page').evaluate(element => getComputedStyle(element).animation)).toBe('none');
  await expect(routeLayer).toHaveCount(1);
  await routeStage.screenshot({ path: testInfo.outputPath('cards-after-transition.png') });
  const usersToCardsCadence = await readFrameCadenceObservation(page);
  console.info('admin route frame cadence: users -> cards', usersToCardsCadence);
  await expect(headerActions.getByRole('button', { name: '按卡号查' })).toBeVisible();
  await expect(headerActions.getByRole('button', { name: '发试用卡' })).toBeVisible();
  await expect(headerActions.getByRole('button', { name: '刷新' })).toBeVisible();
  await expect(headerActions.getByRole('button')).toHaveCount(3);
  await expect(footerActions).toContainText('1 批');

  await startFrameCadenceObservation(page);
  await page.locator('[data-page-tabs-list]').getByRole('tab', { name: '用户档案' }).click();
  await expect(routeStage).toBeVisible();
  await waitForNextPaint(page);
  await routeStage.screenshot({ path: testInfo.outputPath('users-during-return-transition.png') });

  await expect(page.getByTestId('end-user-page')).toBeVisible();
  await expect(routeLayer).toHaveCount(1);
  await routeStage.screenshot({ path: testInfo.outputPath('users-after-return-transition.png') });
  await expect(headerActions.getByRole('button', { name: '新建账号' })).toBeVisible();
  await expect(headerActions.getByRole('button', { name: '登记硬件狗' })).toBeVisible();
  await expect(headerActions.getByRole('button')).toHaveCount(3);
  await expect(footerActions).toContainText('1 人');
  await expect(footerActions).not.toContainText('张');
  const cardsToUsersCadence = await readFrameCadenceObservation(page);
  console.info('admin route frame cadence: cards -> users', cardsToUsersCadence);
  const observation = await readRouteObservation(page);
  console.log('admin route observation', observation);
  expectContinuousRouteStage(observation);
  expect(browserErrors).toEqual([]);
});

test('keeps the route stage continuously covered through a list-detail-list path', async ({ page }) => {
  const browserErrors = collectBrowserErrors(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/license/users');
  await expect(page.getByTestId('end-user-page')).toBeVisible();
  await startRouteObservation(page);

  // Payment configs live on the 收款配置 tab of 系统设置; adding one opens a page under the settings path.
  await page.locator('button[aria-label="系统维护"]').click();
  await page.locator('[data-page-tabs-list]').getByRole('tab', { name: '系统设置' }).click();
  await expect(page).toHaveURL(/\/system\/settings/);
  await page.getByTestId('system-settings-tab-payments').click();
  await expect(page).toHaveURL(/\/system\/settings\?tab=payments$/);
  await expect(page.getByTestId('system-merchant-configs-page')).toBeVisible();

  await page.getByTestId('system-merchant-configs-add-button').click();
  await expect(page).toHaveURL(/\/system\/settings\?tab=payments&view=add$/);
  // The add form stays inside 系统设置, next to its settings list.
  await expect(page.getByTestId('system-settings-nav')).toBeVisible();
  await expect(page.getByTestId('system-merchant-add-page')).toBeVisible();
  await page.getByRole('button', { name: '返回列表' }).click();
  await expect(page).toHaveURL(/\/system\/settings\?tab=payments$/);
  await expect(page.getByTestId('system-merchant-configs-page')).toBeVisible();

  expectContinuousRouteStage(await readRouteObservation(page));
  expect(browserErrors).toEqual([]);
});

test('keeps the target list usable when it is empty or retries after a failure', async ({ page }) => {
  const browserErrors = collectBrowserErrors(page);
  cardResponseMode = 'empty';
  delayCardResponse = false;

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/license/users');
  await expect(page.getByTestId('end-user-page')).toBeVisible();
  await startRouteObservation(page);
  await page.locator('[data-page-tabs-list]').getByRole('tab', { name: '卡密管理' }).click();
  await expect(page.getByText('还没有卡密批次')).toBeVisible();
  expectContinuousRouteStage(await readRouteObservation(page));

  cardResponseMode = 'fail';
  cardRequestCount = 0;
  await page.goto('/license/cards');
  await expect(page.getByText('卡密批次暂时不可用')).toBeVisible();
  cardResponseMode = 'data';
  await page.getByRole('button', { name: '重新加载' }).click();
  await expect(page.getByTestId('card-batch-page')).toBeVisible();
  await expect(page.getByTestId('card-batch-row')).toHaveCount(1);
  expect(browserErrors.filter(message => !message.includes('status of 500'))).toEqual([]);
});

test('keeps restored desktop list routes free of horizontal overflow', async ({ page }) => {
  const listRoutes = [
    { path: '/agent/list', contentSelector: '#agent-search' },
    { path: '/agent/supply', contentSelector: '[data-testid="paused-page"]' },
    { path: '/agent/audit', contentSelector: '[data-testid="paused-page"]' },
    { path: '/agent/ledger', contentSelector: '[data-testid="paused-page"]' },
    { path: '/license/cards', contentSelector: '[data-testid="card-batch-page"]' },
    { path: '/license/monitor', contentSelector: '[data-testid="session-monitor-page"]' },
    { path: '/cloud/config', contentSelector: '[data-testid="cloud-config-page"]' },
    { path: '/cloud/functions', contentSelector: '[data-testid="cloud-functions-page"]' },
    { path: '/cloud/push', contentSelector: '[data-testid="push-page"]' },
    { path: '/cloud/storage', contentSelector: '[data-testid="cloud-storage-page"]' },
    { path: '/market/orders', contentSelector: '[data-testid="paused-page"]' },
    { path: '/market/promotions', contentSelector: '[data-testid="paused-page"]' },
  ];

  delayCardResponse = false;
  await page.setViewportSize({ width: 1440, height: 900 });

  for (const { path, contentSelector } of listRoutes) {
    await page.goto(path);
    await expect(page.getByTestId('admin-route-stage')).toBeVisible();
    await expect(page.locator(contentSelector)).toBeVisible();

    const viewport = await page.evaluate(() => ({
      clientWidth: document.documentElement.clientWidth,
      scrollWidth: document.documentElement.scrollWidth,
    }));
    expect(viewport.scrollWidth, path).toBe(viewport.clientWidth);
  }
});

test('mounts only the mobile operation-log list at a narrow viewport', async ({ page }) => {
  const browserErrors = collectBrowserErrors(page);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/audit/logs');

  await expect(page.getByTestId('operation-log-page')).toBeVisible();
  await expect(page.getByTestId('operation-log-mobile-card')).toHaveCount(1);
  await expect(page.getByTestId('operation-log-desktop-row')).toHaveCount(0);
  await expect(page.getByTestId('operation-log-scope-filter-select')).toBeVisible();
  await expect(page.getByTestId('operation-log-module-filter-select')).toBeVisible();
  const pageBox = await page.getByTestId('operation-log-page').boundingBox();
  const searchBox = await page.getByTestId('operation-log-search-row').boundingBox();
  const listBox = await page.getByTestId('operation-log-list-shell').boundingBox();
  expect(pageBox).not.toBeNull();
  expect(searchBox).not.toBeNull();
  expect(listBox).not.toBeNull();
  expect(listBox!.y).toBeGreaterThanOrEqual(searchBox!.y + searchBox!.height);
  expect(listBox!.x).toBeCloseTo(pageBox!.x, 0);
  expect(listBox!.x + listBox!.width).toBeCloseTo(pageBox!.x + pageBox!.width, 0);
  const mobilePagination = page.getByText('第 1 / 3 页').locator('..');
  await expect(mobilePagination.getByRole('button')).toHaveCount(2);

  await page.getByTestId('operation-log-mobile-detail-button').click();
  await expect(page.getByRole('heading', { name: '操作详情' })).toBeVisible();

  const viewport = await page.evaluate(() => ({
    clientWidth: document.documentElement.clientWidth,
    scrollWidth: document.documentElement.scrollWidth,
  }));
  expect(viewport.scrollWidth).toBe(viewport.clientWidth);
  expect(browserErrors).toEqual([]);
});

test('preserves continuous routing when reduced motion is enabled', async ({ page }) => {
  const browserErrors = collectBrowserErrors(page);
  delayCardResponse = false;

  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/license/users');
  await expect(page.getByTestId('end-user-page')).toBeVisible();
  await startRouteObservation(page);
  await page.locator('[data-page-tabs-list]').getByRole('tab', { name: '卡密管理' }).click();
  await expect(page.getByTestId('card-batch-page')).toBeVisible();

  expectContinuousRouteStage(await readRouteObservation(page));
  expect(browserErrors).toEqual([]);
});
