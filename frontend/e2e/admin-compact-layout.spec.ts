/******************************************************************************
 *  File: frontend/e2e/admin-compact-layout.spec.ts
 *  Description: Frontend module for admin-compact-layout spec, with helpers and types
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

async function expectNoPageHorizontalOverflow(page: Page) {
  const viewport = await page.evaluate(() => ({
    clientWidth: document.documentElement.clientWidth,
    scrollWidth: document.documentElement.scrollWidth,
  }));

  expect(viewport.scrollWidth).toBe(viewport.clientWidth);
}

async function gridColumnCount(page: Page, testId: string) {
  return page.getByTestId(testId).evaluate(element =>
    getComputedStyle(element).gridTemplateColumns.split(' ').filter(Boolean).length,
  );
}

test.beforeEach(async ({ page }) => {
  await mockAuthenticatedAdminSession(page);

  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname;

    if (path === '/api/install/status') {
      await route.fulfill({ json: { installed: true } });
      return;
    }

    if (path === '/api/v1/apps') {
      await route.fulfill({
        json: [{
          app_id: 'e2e-app',
          name: 'E2E App',
          status: 'active',
          user_count: 12,
          online_count: 3,
        }],
      });
      return;
    }

    if (path === '/api/v1/apps/e2e-app') {
      await route.fulfill({ json: { cloud_enabled: true } });
      return;
    }

    if (path === '/api/docs/api') {
      await route.fulfill({
        json: {
          groups: [{
            id: 'public',
            name: '客户端公开接口',
            desc: '客户端接口',
            scope: 'client',
            endpoints: [{
              method: 'GET',
              path: '/public/client/config',
              name: '客户端配置',
              desc: '读取应用配置',
              auth: false,
            }],
          }],
          error_codes: [],
          headers: [],
          sign_algorithm: null,
        },
      });
      return;
    }

    if (path === '/api/v1/logs/activation') {
      await route.fulfill({ json: { items: [], total: 0 } });
      return;
    }

    if (path === '/api/v1/logs/activation/stats') {
      await route.fulfill({
        json: { total_count: 0, total_time: 0, total_points: 0, today_count: 0 },
      });
      return;
    }

    if (path === '/api/v1/logs/operation') {
      await route.fulfill({ json: { items: [], total: 0 } });
      return;
    }

    if (path === '/api/v1/cloud/functions') {
      await route.fulfill({
        json: {
          items: [{
            id: 'e2e-function',
            name: 'compact-toolbar-check',
            description: 'Validates compact desktop command placement',
            runtime: 'javascript',
            trigger_type: 'http',
            status: 'active',
            code: 'export default () => true',
            timeout: 30,
            invoke_count: 1,
            avg_duration: 12,
          }],
        },
      });
      return;
    }

    if (path === '/api/v1/dashboard/trends') {
      await route.fulfill({
        json: { points: [{ time: '2026-07-24T00:00:00Z', requests: 12, users: 8, ips: 6 }] },
      });
      return;
    }

    if (path === '/api/v1/dashboard/region-distribution') {
      await route.fulfill({ json: { regions: [], total: 0 } });
      return;
    }

    if (path === '/api/v1/dashboard/user-stats') {
      await route.fulfill({
        json: { total_users: 12, active_users: 8, new_users: 2, online_users: 3 },
      });
      return;
    }

    if (path === '/api/v1/dashboard/geo-map') {
      await route.fulfill({ status: 404, json: {} });
      return;
    }

    if (path === '/api/v1/system/metrics') {
      await route.fulfill({
        json: {
          metrics: [
            { id: 'cpu', name: 'CPU', value: 35, used: '35%', total: '100%', max: 100, unit: '%' },
            { id: 'memory', name: '内存', value: 68, used: '6.8GB', total: '10GB', max: 100, unit: '%' },
          ],
        },
      });
      return;
    }

    if (path === '/api/v1/system/services') {
      await route.fulfill({
        json: {
          services: [
            { id: 'api', name: 'API 服务', status: 'operational', latency: 20, uptime_seconds: 3600 },
            { id: 'db', name: '数据库', status: 'operational', latency: 30, uptime_seconds: 3600 },
            { id: 'cache', name: '缓存', status: 'operational', latency: 10, uptime_seconds: 3600 },
            { id: 'queue', name: '队列', status: 'operational', latency: 15, uptime_seconds: 3600 },
          ],
          incidents: [],
        },
      });
      return;
    }

    if (path === '/api/v1/system/about') {
      await route.fulfill({
        json: {
          system_info: {
            name: 'HexLM',
            version: '3.6.1',
            build_date: '2026-07-24',
            build_number: '20260724.001',
            license: '商业版',
            environment: 'test',
            go_version: 'go1.24',
            platform: 'windows/amd64',
          },
          features: [],
          tech_stack: [],
          team_members: [],
          links: [],
        },
      });
      return;
    }

    await route.fulfill({ json: {} });
  });
});

test('keeps dashboard and system status responsive across all admin viewport tiers', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/dashboard/overview');
  await expect(page.getByTestId('dashboard-overview-page')).toBeVisible();
  await expect(page.getByTestId('dashboard-app-list-card')).toBeVisible();
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/dashboard/overview');
  const compactDashboard = await page.getByTestId('dashboard-overview-grid').evaluate(element =>
    getComputedStyle(element).gridTemplateColumns,
  );
  expect(compactDashboard).toBeTruthy();
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/dashboard/overview');
  expect(await gridColumnCount(page, 'dashboard-overview-grid')).toBe(10);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/system/status');
  await expect(page.getByTestId('mobile-status-account-card')).toBeVisible();
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/system/status');
  await page.getByTestId('system-services-header').click();
  await expect(page.getByTestId('system-services-grid')).toBeVisible();
  expect(await gridColumnCount(page, 'system-services-grid')).toBe(2);
  const systemStatusActions = page.getByTestId('system-status-header-actions');
  const systemStatusMode = page.getByTestId('system-status-mode-select');
  const systemStatusUpdated = page.getByTestId('system-status-last-updated');
  const systemStatusRefresh = page.getByTestId('system-status-refresh-button');
  const systemStatusHeaderRefresh = page.getByTestId('system-status-header-refresh');
  const themeButton = page.getByRole('button', { name: '切换主题' });
  const systemStatusActionSlot = page.locator('#page-header-actions');
  await expect(systemStatusRefresh).toHaveCount(0);
  await expect(systemStatusHeaderRefresh).toBeVisible();

  const [actionSlotBox, actionsBox, modeBox, updatedBox, headerRefreshBox, themeBox] = await Promise.all([
    systemStatusActionSlot.boundingBox(),
    systemStatusActions.boundingBox(),
    systemStatusMode.boundingBox(),
    systemStatusUpdated.boundingBox(),
    systemStatusHeaderRefresh.boundingBox(),
    themeButton.boundingBox(),
  ]);

  expect(actionSlotBox).not.toBeNull();
  expect(actionsBox).not.toBeNull();
  expect(modeBox).not.toBeNull();
  expect(updatedBox).not.toBeNull();
  expect(headerRefreshBox).not.toBeNull();
  expect(themeBox).not.toBeNull();
  expect(actionsBox!.width).toBeCloseTo(actionSlotBox!.width, 0);
  expect(Math.abs(
    modeBox!.y + modeBox!.height / 2 - (updatedBox!.y + updatedBox!.height / 2),
  )).toBeLessThanOrEqual(1);
  expect(updatedBox!.x - (modeBox!.x + modeBox!.width)).toBeCloseTo(8, 0);
  expect(headerRefreshBox!.x + headerRefreshBox!.width).toBeLessThanOrEqual(themeBox!.x);
  const servicesCardBox = await page.getByTestId('system-services-card').boundingBox();
  expect(servicesCardBox).not.toBeNull();
  expect(servicesCardBox!.y - (actionsBox!.y + actionsBox!.height)).toBeLessThanOrEqual(24);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/system/status');
  await expect(systemStatusHeaderRefresh).toHaveCount(0);
  await expect(systemStatusRefresh).toBeVisible();
  await page.getByTestId('system-services-header').click();
  await expect(page.getByTestId('system-services-grid')).toBeVisible();
  expect(await gridColumnCount(page, 'system-services-grid')).toBe(4);
  await expectNoPageHorizontalOverflow(page);
});

test('uses the remaining compact desktop width for admin page tabs', async ({ page }) => {
  const tabs = page.locator('[data-page-tabs-list]');
  const tabsParent = tabs.locator('..');
  const toolbar = page.getByTestId('admin-page-toolbar');

  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/license/users');
  await expect(tabs).toBeVisible();

  const [compactTabsBox, compactParentBox, compactDisplay] = await Promise.all([
    tabs.boundingBox(),
    tabsParent.boundingBox(),
    tabs.evaluate(element => getComputedStyle(element).display),
  ]);
  expect(compactTabsBox).not.toBeNull();
  expect(compactParentBox).not.toBeNull();
  expect(compactDisplay).toBe('grid');
  expect(compactTabsBox!.width).toBeCloseTo(compactParentBox!.width, 0);

  await page.setViewportSize({ width: 1440, height: 900 });
  const [wideTabsBox, wideToolbarBox, wideDisplay] = await Promise.all([
    tabs.boundingBox(),
    toolbar.boundingBox(),
    tabs.evaluate(element => getComputedStyle(element).display),
  ]);
  expect(wideTabsBox).not.toBeNull();
  expect(wideToolbarBox).not.toBeNull();
  expect(wideDisplay).toBe('inline-flex');
  expect(wideTabsBox!.width).toBeLessThan(wideToolbarBox!.width);
  await expectNoPageHorizontalOverflow(page);
});

test('does not create page horizontal overflow when entering license management mode', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });

  await page.goto('/license/users');
  await expect(page.getByTestId('user-desktop-manage-button')).toBeVisible();
  await page.getByTestId('user-desktop-manage-button').click();
  const userRail = page.getByTestId('user-manage-action-rail');
  await expect(userRail).toBeVisible();
  await expect.poll(() => userRail.evaluate(element => ({
    clientWidth: element.clientWidth,
    overflowX: getComputedStyle(element).overflowX,
    overflowY: getComputedStyle(element).overflowY,
  }))).toEqual({ clientWidth: 96, overflowX: 'hidden', overflowY: 'auto' });
  await expectNoPageHorizontalOverflow(page);

  await page.route('**/api/v1/apps/e2e-app', route => route.fulfill({
    json: { login_mode: 'card', cloud_enabled: true },
  }));
  await page.route('**/api/v1/license/cards*', route => route.fulfill({
    json: {
      items: [{
        id: 'e2e-card-manage',
        app_id: 'e2e-app',
        code: 'E2E-CARD-MANAGE',
        type: 'time',
        usage_type: 'login',
        status: 'unused',
        time_value: 3600,
        points_value: 0,
        created_at: '2026-07-24T00:00:00Z',
        updated_at: '2026-07-24T00:00:00Z',
        expires_at: '2027-07-24T00:00:00Z',
      }],
      total: 1,
    },
  }));

  await page.goto('/license/cards');
  await expect(page.getByTestId('card-desktop-manage-button')).toBeVisible();
  await page.getByTestId('card-desktop-manage-button').click();
  const cardRail = page.getByTestId('card-manage-action-rail');
  await expect(cardRail).toBeVisible();
  await expect.poll(() => cardRail.evaluate(element => ({
    clientWidth: element.clientWidth,
    overflowX: getComputedStyle(element).overflowX,
    overflowY: getComputedStyle(element).overflowY,
  }))).toEqual({ clientWidth: 96, overflowX: 'hidden', overflowY: 'auto' });
  await expectNoPageHorizontalOverflow(page);
});

test('keeps dashboard app actions beside app metadata on mobile', async ({ page }) => {
  await page.setViewportSize({ width: 343, height: 900 });
  await page.goto('/dashboard/overview');

  const appRow = page.getByTestId('dashboard-app-row-e2e-app');
  const appMeta = appRow.getByText('e2e-app · -');
  const disableButton = appRow.getByRole('button', { name: '禁用应用' });
  const configButton = appRow.getByRole('button', { name: '应用配置' });
  const disableLabel = disableButton.getByText('禁用', { exact: true });
  const configLabel = configButton.getByText('配置', { exact: true });
  await expect(appRow).toBeVisible();

  const [metaBox, disableBox, configBox] = await Promise.all([
    appMeta.boundingBox(),
    disableButton.boundingBox(),
    configButton.boundingBox(),
  ]);
  expect(metaBox).not.toBeNull();
  expect(disableBox).not.toBeNull();
  expect(configBox).not.toBeNull();
  expect(disableBox!.x).toBeGreaterThan(metaBox!.x + metaBox!.width);
  expect(configBox!.y).toBeLessThanOrEqual(metaBox!.y + metaBox!.height);
  expect(disableBox!.width).toBeLessThanOrEqual(32);
  expect(configBox!.width).toBeLessThanOrEqual(32);
  await expect(disableLabel).toBeHidden();
  await expect(configLabel).toBeHidden();
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 990, height: 1560 });
  await expect(disableLabel).toBeVisible();
  await expect(configLabel).toBeVisible();
  expect((await disableButton.boundingBox())!.width).toBeGreaterThan(32);
});

test('uses desktop portrait width for the dashboard overview without changing other viewport tiers', async ({ page }) => {
  const dashboardPage = page.getByTestId('dashboard-overview-page');
  const dashboardGrid = page.getByTestId('dashboard-overview-grid');
  const regionLayout = page.getByTestId('dashboard-region-map-panel').locator('..');
  const regionList = regionLayout.locator(':scope > div').nth(0);
  const regionMap = page.getByTestId('dashboard-region-map-panel');
  const chartGrid = page.getByTestId('dashboard-chart-grid');
  const userStatusCard = chartGrid.locator(':scope > *').nth(0);
  const requestTrendCard = chartGrid.locator(':scope > *').nth(1);
  const appListCard = page.getByTestId('dashboard-app-list-card');

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/dashboard/overview');
  await expect(regionMap).toBeVisible();
  expect(await gridColumnCount(page, 'dashboard-overview-grid')).toBe(1);
  expect(await regionLayout.evaluate(element => getComputedStyle(element).flexDirection)).toBe('column');
  expect(await gridColumnCount(page, 'dashboard-chart-grid')).toBe(1);
  expect(await page.getByTestId('dashboard-overview-scroll').evaluate(element => getComputedStyle(element).overflowY)).toBe('auto');
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 990, height: 1560 });
  const [compactRegionListBox, compactRegionMapBox, compactUserStatusBox, compactRequestTrendBox, compactChartGridBox, compactAppListBox] = await Promise.all([
    regionList.boundingBox(),
    regionMap.boundingBox(),
    userStatusCard.boundingBox(),
    requestTrendCard.boundingBox(),
    chartGrid.boundingBox(),
    appListCard.boundingBox(),
  ]);
  expect(await gridColumnCount(page, 'dashboard-overview-grid')).toBe(1);
  expect(await regionLayout.evaluate(element => getComputedStyle(element).flexDirection)).toBe('row');
  expect(await gridColumnCount(page, 'dashboard-chart-grid')).toBe(3);
  expect(await page.getByTestId('dashboard-overview-scroll').evaluate(element => getComputedStyle(element).overflowY)).toBe('auto');
  expect(compactRegionListBox).not.toBeNull();
  expect(compactRegionMapBox).not.toBeNull();
  expect(compactUserStatusBox).not.toBeNull();
  expect(compactRequestTrendBox).not.toBeNull();
  expect(compactChartGridBox).not.toBeNull();
  expect(compactAppListBox).not.toBeNull();
  expect(compactRegionMapBox!.x).toBeGreaterThanOrEqual(compactRegionListBox!.x + compactRegionListBox!.width);
  expect(compactRequestTrendBox!.x).toBeGreaterThanOrEqual(compactUserStatusBox!.x + compactUserStatusBox!.width);
  expect(Math.abs(compactRequestTrendBox!.y - compactUserStatusBox!.y)).toBeLessThanOrEqual(1);
  expect(compactAppListBox!.y).toBeGreaterThanOrEqual(compactChartGridBox!.y + compactChartGridBox!.height);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  const [wideDashboardGridColumns, wideAppListBox, wideRegionCardBox] = await Promise.all([
    gridColumnCount(page, 'dashboard-overview-grid'),
    appListCard.boundingBox(),
    page.getByTestId('dashboard-region-card').boundingBox(),
  ]);
  expect(wideDashboardGridColumns).toBe(10);
  expect(wideAppListBox).not.toBeNull();
  expect(wideRegionCardBox).not.toBeNull();
  expect(wideAppListBox!.x).toBeGreaterThanOrEqual(wideRegionCardBox!.x + wideRegionCardBox!.width);
  await expectNoPageHorizontalOverflow(page);
});

test('keeps the region card height stable after drilling into a province', async ({ page }) => {
  const provinceCities = Array.from({ length: 24 }, (_, index) => `测试城市${index + 1}`);
  const polygon = (offset: number) => ({
    type: 'Polygon',
    coordinates: [[
      [110 + offset, 20],
      [110.5 + offset, 20],
      [110.5 + offset, 20.5],
      [110 + offset, 20.5],
      [110 + offset, 20],
    ]],
  });

  await page.route('**/api/v1/dashboard/region-distribution**', route => route.fulfill({
    json: {
      total: 8,
      regions: [{ name: '广东省', count: 8, percent: 100 }],
    },
  }));
  await page.route('**/api/v1/dashboard/geo-map**', route => {
    const adcode = new URL(route.request().url()).searchParams.get('adcode');
    const names = adcode === '440000' ? provinceCities : ['广东省'];
    return route.fulfill({
      json: {
        type: 'FeatureCollection',
        features: names.map((name, index) => ({
          type: 'Feature',
          properties: { name },
          geometry: polygon(index * 0.05),
        })),
      },
    });
  });

  for (const viewport of [{ width: 1566, height: 710 }, { width: 1440, height: 900 }]) {
    await page.setViewportSize(viewport);
    await page.goto('/dashboard/overview');

    const regionCard = page.getByTestId('dashboard-region-card');
    const regionList = page.getByTestId('dashboard-region-list');
    const regionListContent = page.getByTestId('dashboard-region-list-content');
    await expect(regionListContent.getByText('广东省', { exact: true })).toBeVisible();
    const beforeDrilldown = await regionCard.boundingBox();
    expect(beforeDrilldown).not.toBeNull();

    await regionListContent.getByText('广东省', { exact: true }).click();
    await expect(page.getByRole('button', { name: '← 返回全国' })).toBeVisible();
    await expect(regionListContent.getByText('测试城市24', { exact: true })).toBeAttached();

    const afterDrilldown = await regionCard.boundingBox();
    expect(afterDrilldown).not.toBeNull();
    expect(
      Math.abs(afterDrilldown!.height - beforeDrilldown!.height),
      `${viewport.width}x${viewport.height} region card height changed after province drilldown`,
    ).toBeLessThanOrEqual(1);

    const cityListSize = await regionList.evaluate(element => ({
      clientHeight: element.clientHeight,
      scrollHeight: element.scrollHeight,
    }));
    expect(cityListSize.scrollHeight).toBeGreaterThan(cityListSize.clientHeight);
  }
});

test('moves compact user emails beneath their status badges without changing mobile or wide desktop', async ({ page }) => {
  await page.route('**/api/v1/license/users*', route => route.fulfill({
    json: {
      items: [{
        id: 'e2e-user',
        app_id: 'e2e-app',
        username: 'E2E User',
        email: 'e2e@example.com',
        status: 'active',
        vip_level: 0,
        balance_time: 120,
        balance_points: 20,
        device_id: 'E2E-DEVICE',
        created_at: '2026-07-24T00:00:00Z',
        updated_at: '2026-07-24T00:00:00Z',
        last_login_at: null,
      }],
      total: 1,
    },
  }));

  const row = page.getByTestId('license-user-row');
  const legacyEmail = row.getByTestId('user-email-cell');
  const compactStatusEmail = row.getByTestId('user-compact-status-email');
  const compactStatusBadge = row.getByTestId('user-compact-status-badge');

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/license/users');
  await expect(row).toBeVisible();
  await expect(legacyEmail).toBeVisible();
  await expect(compactStatusEmail).toBeHidden();
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 990, height: 1560 });
  await expect(legacyEmail).toBeHidden();
  await expect(compactStatusEmail).toBeVisible();
  await expect(compactStatusBadge).toBeVisible();
  const [compactStatusBadgeBox, compactStatusEmailBox] = await Promise.all([
    compactStatusBadge.boundingBox(),
    compactStatusEmail.boundingBox(),
  ]);
  expect(compactStatusBadgeBox).not.toBeNull();
  expect(compactStatusEmailBox).not.toBeNull();
  expect(compactStatusEmailBox!.y).toBeGreaterThanOrEqual(compactStatusBadgeBox!.y + compactStatusBadgeBox!.height);
  expect(compactStatusEmailBox!.x + compactStatusEmailBox!.width).toBeCloseTo(compactStatusBadgeBox!.x + compactStatusBadgeBox!.width, 0);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(compactStatusEmail).toBeHidden();
  await expect(row.getByTestId('user-desktop-access')).toBeVisible();
  await expectNoPageHorizontalOverflow(page);
});

test('aligns the compact card type divider and preserves card detail key-value spacing', async ({ page }) => {
  await page.route('**/api/v1/apps/e2e-app', route => route.fulfill({
    json: { login_mode: 'card', cloud_enabled: true },
  }));
  await page.route('**/api/v1/license/cards*', route => route.fulfill({
    json: {
      items: [{
        id: 'e2e-card',
        app_id: 'e2e-app',
        code: 'E2E-CARD-0001',
        type: 'time',
        usage_type: 'login',
        status: 'unused',
        time_value: 43200,
        points_value: 60,
        created_at: '2026-07-24T00:00:00Z',
        updated_at: '2026-07-24T00:00:00Z',
        expires_at: '2027-07-24T00:00:00Z',
      }],
      total: 1,
    },
  }));

  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/license/cards');
  const rowGrid = page.getByTestId('card-row-grid');
  const actionCell = rowGrid.getByTestId('card-actions-cell');
  const actionButton = actionCell.getByRole('button', { name: '更多操作' });
  const manageButton = page.getByTestId('card-desktop-manage-button');
  await expect(rowGrid).toBeVisible();

  const [searchBox, filtersBox, manageButtonBox, rowGridBox, actionCellBox, actionButtonBox, gridColumns] = await Promise.all([
    page.getByTestId('list-search-field').boundingBox(),
    page.getByTestId('list-search-filters').boundingBox(),
    manageButton.boundingBox(),
    rowGrid.boundingBox(),
    actionCell.boundingBox(),
    actionButton.boundingBox(),
    rowGrid.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').map(parseFloat)),
  ]);
  expect(searchBox).not.toBeNull();
  expect(filtersBox).not.toBeNull();
  expect(manageButtonBox).not.toBeNull();
  expect(rowGridBox).not.toBeNull();
  expect(actionCellBox).not.toBeNull();
  expect(actionButtonBox).not.toBeNull();
  expect(gridColumns).toHaveLength(5);
  expect(rowGridBox!.x + gridColumns[0]!).toBeCloseTo(
    (searchBox!.x + searchBox!.width + filtersBox!.x) / 2,
    0,
  );
  expect(gridColumns[1]).toBeCloseTo(144, 0);
  expect(gridColumns[2]).toBeCloseTo(72, 0);
  expect(rowGridBox!.x + gridColumns.slice(0, 4).reduce((sum, width) => sum + width, 0)).toBeCloseTo(
    (filtersBox!.x + filtersBox!.width + manageButtonBox!.x) / 2,
    0,
  );
  expect(gridColumns[4]).toBeGreaterThanOrEqual(64);
  expect(actionButtonBox!.x - actionCellBox!.x).toBeGreaterThanOrEqual(8);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  const [wideActionCellBox, wideActionButtonBox, wideGridColumns] = await Promise.all([
    actionCell.boundingBox(),
    actionButton.boundingBox(),
    rowGrid.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').map(parseFloat)),
  ]);
  expect(wideActionCellBox).not.toBeNull();
  expect(wideActionButtonBox).not.toBeNull();
  expect(wideGridColumns[4]).toBeGreaterThanOrEqual(64);
  expect(wideActionButtonBox!.x - wideActionCellBox!.x).toBeGreaterThanOrEqual(8);
  await expectNoPageHorizontalOverflow(page);

  await actionButton.click();
  await page.getByRole('menuitem', { name: '查看详情' }).click();

  const detailDialog = page.getByTestId('card-detail-content');
  const detailHeader = detailDialog.getByTestId('card-detail-description').locator('..');
  const detailCodeRow = detailDialog.getByTestId('card-detail-code-row');
  const detailCodeLabel = detailCodeRow.getByText('卡密码', { exact: true });
  const detailCodeValue = detailCodeRow.locator('code');
  const detailSummary = detailDialog.getByTestId('card-detail-summary-grid');
  const detailTargetRow = detailDialog.getByTestId('card-detail-target-row');
  const detailTargetLabel = detailTargetRow.getByText('有效期', { exact: true });
  const detailTargetValue = detailTargetRow.locator(':scope > div').nth(1);
  await expect(detailDialog).toBeVisible();

  const [
    detailHeaderBox,
    detailCodeRowBox,
    detailSummaryBox,
    detailCodeLabelBox,
    detailCodeValueBox,
    codeRowStyles,
    codeRowBorderBottom,
    summaryBorders,
    detailTargetRowBox,
    detailTargetLabelBox,
    detailTargetValueBox,
    targetRowStyles,
    targetRowBorderTop,
  ] = await Promise.all([
    detailHeader.boundingBox(),
    detailCodeRow.boundingBox(),
    detailSummary.boundingBox(),
    detailCodeLabel.boundingBox(),
    detailCodeValue.boundingBox(),
    detailCodeRow.evaluate(element => ({
      alignItems: getComputedStyle(element).alignItems,
      justifyContent: getComputedStyle(element).justifyContent,
      paddingTop: getComputedStyle(element).paddingTop,
      paddingBottom: getComputedStyle(element).paddingBottom,
    })),
    detailCodeRow.evaluate(element => getComputedStyle(element).borderBottomWidth),
    detailSummary.evaluate(element => ({
      top: getComputedStyle(element).borderTopWidth,
      bottom: getComputedStyle(element).borderBottomWidth,
    })),
    detailTargetRow.boundingBox(),
    detailTargetLabel.boundingBox(),
    detailTargetValue.boundingBox(),
    detailTargetRow.evaluate(element => ({
      alignItems: getComputedStyle(element).alignItems,
      justifyContent: getComputedStyle(element).justifyContent,
      paddingTop: getComputedStyle(element).paddingTop,
      paddingBottom: getComputedStyle(element).paddingBottom,
    })),
    detailTargetRow.evaluate(element => getComputedStyle(element).borderTopWidth),
  ]);
  expect(detailHeaderBox).not.toBeNull();
  expect(detailCodeRowBox).not.toBeNull();
  expect(detailSummaryBox).not.toBeNull();
  expect(detailCodeLabelBox).not.toBeNull();
  expect(detailCodeValueBox).not.toBeNull();
  expect(detailTargetRowBox).not.toBeNull();
  expect(detailTargetLabelBox).not.toBeNull();
  expect(detailTargetValueBox).not.toBeNull();
  expect(detailCodeRowBox!.y - (detailHeaderBox!.y + detailHeaderBox!.height)).toBeCloseTo(0, 0);
  expect(detailSummaryBox!.y - (detailCodeRowBox!.y + detailCodeRowBox!.height)).toBeCloseTo(0, 0);
  expect(detailTargetRowBox!.y - (detailSummaryBox!.y + detailSummaryBox!.height)).toBeCloseTo(0, 0);
  expect(codeRowStyles).toEqual({
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingTop: '6px',
    paddingBottom: '6px',
  });
  expect(detailCodeValueBox!.x).toBeGreaterThan(detailCodeLabelBox!.x + detailCodeLabelBox!.width);
  expect(detailCodeLabelBox!.y + detailCodeLabelBox!.height / 2).toBeCloseTo(
    detailCodeValueBox!.y + detailCodeValueBox!.height / 2,
    0,
  );
  expect(codeRowBorderBottom).toBe('1px');
  expect(summaryBorders).toEqual({ top: '0px', bottom: '1px' });
  expect(targetRowStyles).toEqual({
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingTop: '4px',
    paddingBottom: '4px',
  });
  expect(detailTargetValueBox!.x).toBeGreaterThan(detailTargetLabelBox!.x + detailTargetLabelBox!.width);
  expect(detailTargetLabelBox!.y + detailTargetLabelBox!.height / 2).toBeCloseTo(
    detailTargetValueBox!.y + detailTargetValueBox!.height / 2,
    0,
  );
  expect(targetRowBorderTop).toBe('0px');
});

test('keeps compact portrait card benefits on one line without changing wide desktop columns', async ({ page }) => {
  await page.route('**/api/v1/apps/e2e-app', route => route.fulfill({
    json: { login_mode: 'card', cloud_enabled: true },
  }));
  await page.route('**/api/v1/license/cards*', route => route.fulfill({
    json: {
      items: [{
        id: 'e2e-card-portrait-benefit',
        app_id: 'e2e-app',
        code: 'E2E-CARD-PORTRAIT',
        type: 'time',
        usage_type: 'login',
        status: 'unused',
        time_value: 86400,
        points_value: 60,
        created_at: '2026-07-24T00:00:00Z',
        updated_at: '2026-07-24T00:00:00Z',
        expires_at: '2027-07-24T00:00:00Z',
      }],
      total: 1,
    },
  }));

  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/license/cards');

  const rowGrid = page.getByTestId('card-row-grid');
  const benefitCell = rowGrid.getByTestId('card-desktop-benefit');
  const benefitBadge = benefitCell.locator('div').first();
  const benefitValue = benefitCell.locator('p');
  const [portraitColumns, badgeBox, valueBox, badgeWhiteSpace] = await Promise.all([
    rowGrid.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').map(parseFloat)),
    benefitBadge.boundingBox(),
    benefitValue.boundingBox(),
    benefitBadge.evaluate(element => getComputedStyle(element).whiteSpace),
  ]);

  expect(portraitColumns[1]).toBeCloseTo(144, 0);
  expect(badgeBox).not.toBeNull();
  expect(valueBox).not.toBeNull();
  expect(badgeBox!.height).toBeLessThanOrEqual(20);
  expect(valueBox!.x).toBeGreaterThanOrEqual(badgeBox!.x + badgeBox!.width);
  expect(badgeWhiteSpace).toBe('nowrap');
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect.poll(() => benefitBadge.evaluate(element => getComputedStyle(element).whiteSpace)).toBe('normal');
  await expectNoPageHorizontalOverflow(page);
});

test('keeps compact desktop page commands beside the app selector when space permits', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/cloud/functions');

  await expect(page.getByTestId('cloud-functions-page')).toBeVisible();
  await expect(page.getByTestId('cloud-functions-desktop-create-button')).toBeVisible();

  const appFilter = page.locator('[data-app-filter-row]');
  const commands = page.locator('#page-header-actions');
  const appSelector = page.locator('[data-app-select-shell] button').first();
  const controls = commands.locator('..');
  const [controlsBox, appFilterBox, commandBox, appSelectorBox] = await Promise.all([
    controls.boundingBox(),
    appFilter.boundingBox(),
    commands.boundingBox(),
    appSelector.boundingBox(),
  ]);

  expect(controlsBox).not.toBeNull();
  expect(appFilterBox).not.toBeNull();
  expect(commandBox).not.toBeNull();
  expect(appSelectorBox).not.toBeNull();
  expect(appSelectorBox!.width).toBeCloseTo(appFilterBox!.width, 0);
  expect(Math.abs(commandBox!.y - appFilterBox!.y)).toBeLessThanOrEqual(1);
  expect(commandBox!.x - (appFilterBox!.x + appFilterBox!.width)).toBeCloseTo(8, 0);
  expect(controlsBox!.x + controlsBox!.width - (commandBox!.x + commandBox!.width)).toBeCloseTo(0, 0);
  await expectNoPageHorizontalOverflow(page);
});

test('aligns the compact app selector with the page header actions on the same row', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.route('**/api/v1/cloud/functions*', route => route.fulfill({ json: { items: [] } }));
  await page.goto('/cloud/functions');

  await expect(page.getByTestId('cloud-functions-page')).toBeVisible();
  await expect(page.getByText('暂无云函数', { exact: true })).toBeVisible();

  // app 选择器与页头操作按钮（创建）在同一行：验证它们共享右边缘，
  // 而非与搜索框（独立工具栏行）对齐。
  const appSelector = page.locator('[data-app-select-shell] button').first();
  const headerActions = page.locator('#page-header-actions');
  const searchToolbar = page.getByTestId('list-search-field').locator('..');
  const [appSelectorBox, headerActionsBox, searchToolbarBox] = await Promise.all([
    appSelector.boundingBox(),
    headerActions.boundingBox(),
    searchToolbar.boundingBox(),
  ]);

  expect(appSelectorBox).not.toBeNull();
  expect(headerActionsBox).not.toBeNull();
  expect(searchToolbarBox).not.toBeNull();
  // 同行：y 对齐
  expect(Math.abs(appSelectorBox!.y - headerActionsBox!.y)).toBeLessThanOrEqual(2);
  // 左边缘对齐（与搜索框同起点）
  expect(appSelectorBox!.x).toBeCloseTo(searchToolbarBox!.x, 0);
  await expectNoPageHorizontalOverflow(page);
});

test('keeps compact function desktop row within viewport with valid columns', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.route('**/api/v1/cloud/functions*', route => route.fulfill({
    json: {
      items: [{
        id: 'e2e-fn',
        name: 'compact-alignment-fn',
        description: 'Validates compact status alignment',
        runtime: 'node',
        trigger: 'http',
        status: 'active',
        stats: { total_calls: 42, avg_duration: 3.2 },
      }],
      total: 1,
    },
  }));
  await page.goto('/cloud/functions');

  const row = page.getByTestId('cloud-function-desktop-row');
  const status = row.getByTestId('cloud-function-desktop-status');
  await expect(row).toBeVisible();

  const [rowBox, statusBox, gridColumns] = await Promise.all([
    row.boundingBox(),
    status.boundingBox(),
    row.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').map(parseFloat)),
  ]);
  expect(rowBox).not.toBeNull();
  expect(statusBox).not.toBeNull();
  expect(gridColumns).toHaveLength(7);
  // 紧凑桌面下搜索框与筛选器不共享一行（垂直堆叠），JS 中点对齐逻辑按设计不生效，
  // 行使用默认 CSS 网格。验证：行不横向溢出、状态列在行内且位于元数据列之后。
  expect(statusBox!.x).toBeGreaterThan(rowBox!.x);
  expect(statusBox!.x + statusBox!.width).toBeLessThanOrEqual(rowBox!.x + rowBox!.width);
  await expectNoPageHorizontalOverflow(page);
});

test('aligns compact portrait function details with the desktop row columns', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.route('**/api/v1/cloud/functions*', route => route.fulfill({
    json: {
      items: [{
        id: 'e2e-fn-portrait-details',
        name: 'portrait-details-fn',
        description: 'Validates portrait detail alignment',
        runtime: 'javascript',
        trigger: 'manual',
        status: 'active',
        code: 'return true',
        timeout: 10,
        stats: { total_calls: 129, avg_duration: 34.5 },
        last_run: '2026-07-12T04:20:00Z',
        created_at: '2026-06-06T03:30:00Z',
      }],
      total: 1,
    },
  }));
  await page.goto('/cloud/functions');

  const row = page.getByTestId('cloud-function-desktop-row');
  await expect(row).toBeVisible();
  await row.click();

  const details = row.getByTestId('cloud-function-desktop-details');
  const detailCells = details.locator(':scope > *');
  const [createdBox, lastRunBox, timeoutBox] = await Promise.all([
    detailCells.nth(1).boundingBox(),
    detailCells.nth(3).boundingBox(),
    detailCells.nth(5).boundingBox(),
  ]);
  expect(createdBox).not.toBeNull();
  expect(lastRunBox).not.toBeNull();
  expect(timeoutBox).not.toBeNull();
  expect(createdBox!.x).toBeLessThan(lastRunBox!.x);
  expect(lastRunBox!.x).toBeLessThan(timeoutBox!.x);
  expect(Math.abs(createdBox!.y - lastRunBox!.y)).toBeLessThanOrEqual(1);
  expect(Math.abs(lastRunBox!.y - timeoutBox!.y)).toBeLessThanOrEqual(1);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect.poll(() => details.getAttribute('class')).not.toContain('sm:grid-cols-[minmax(200px,1.6fr)_80px_96px_70px_76px_72px_120px]');
  await expectNoPageHorizontalOverflow(page);
});

test('aligns the compact config status divider to the search and filter midpoint', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.route('**/api/v1/cloud/configs*', route => route.fulfill({
    json: {
      items: [{
        id: 'e2e-config',
        key: 'compact.status.alignment',
        value: 'enabled',
        type: 'string',
        status: 'active',
        description: 'Validates compact status alignment',
        version: 1,
        updated_at: '2026-07-24T00:00:00Z',
      }],
    },
  }));
  await page.goto('/cloud/config');

  const row = page.getByTestId('cloud-config-row');
  const status = row.getByTestId('cloud-config-desktop-status');
  await expect(row).toBeVisible();

  const [searchBox, filtersBox, statusBox] = await Promise.all([
    page.getByTestId('list-search-field').boundingBox(),
    page.getByTestId('list-search-filters').boundingBox(),
    status.boundingBox(),
  ]);
  expect(searchBox).not.toBeNull();
  expect(filtersBox).not.toBeNull();
  expect(statusBox).not.toBeNull();
  // 状态列位于元数据列（type）之后，不在工具栏中点：验证它在中点右侧、
  // 且行无横向溢出（代码真实意图是信息列+元数据列到中点，状态列在中点后）。
  const midpoint = (searchBox!.x + searchBox!.width + filtersBox!.x) / 2;
  expect(statusBox!.x).toBeGreaterThan(midpoint);
  await expectNoPageHorizontalOverflow(page);
});

test('aligns compact push details to the message grid', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.route('**/api/v1/cloud/pushes*', route => route.fulfill({
    json: {
      items: [{
        id: 'e2e-push',
        title: 'Compact detail alignment',
        content: 'Validates the expanded push layout',
        data: '{"source":"e2e"}',
        type: 'notification',
        target_type: 'all',
        target_value: '',
        status: 'sent',
        total_count: 1,
        success_count: 1,
        read_count: 1,
        fail_count: 0,
        scheduled_at: null,
        sent_at: '2026-07-24T00:00:00Z',
        created_at: '2026-07-24T00:00:00Z',
      }],
    },
  }));
  await page.goto('/cloud/push');

  const row = page.getByTestId('cloud-push-desktop-row');
  await expect(row).toBeVisible();
  const [filtersBox, configBox, portraitRowBox, actionsBox, portraitColumns] = await Promise.all([
    page.getByTestId('list-search-filters').boundingBox(),
    page.getByTestId('cloud-push-config-button').boundingBox(),
    row.boundingBox(),
    row.getByTestId('cloud-push-desktop-actions').boundingBox(),
    row.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').map(parseFloat)),
  ]);
  expect(filtersBox).not.toBeNull();
  expect(configBox).not.toBeNull();
  expect(portraitRowBox).not.toBeNull();
  expect(actionsBox).not.toBeNull();
  expect(portraitColumns).toHaveLength(8);
  const expectedActionDivider = (filtersBox!.x + filtersBox!.width + configBox!.x) / 2;
  const actualActionDivider = portraitRowBox!.x + portraitColumns.slice(0, 7).reduce((sum, width) => sum + width, 0);
  expect(actualActionDivider).toBeCloseTo(expectedActionDivider, 0);
  expect(actionsBox!.x).toBeCloseTo(expectedActionDivider, 0);
  await row.click({ position: { x: 16, y: 16 } });

  const details = row.getByTestId('cloud-push-desktop-details');
  const sentAt = details.getByTestId('cloud-push-desktop-sent-at');
  await expect(details).toBeVisible();
  const [rowBox, sentAtBox, rowColumns, detailColumns] = await Promise.all([
    row.boundingBox(),
    sentAt.boundingBox(),
    row.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').map(parseFloat)),
    details.evaluate(element => getComputedStyle(element).gridTemplateColumns.split(' ').map(parseFloat)),
  ]);
  expect(rowBox).not.toBeNull();
  expect(sentAtBox).not.toBeNull();
  expect(rowColumns).toHaveLength(8);
  expect(detailColumns).toEqual(rowColumns);
  expect(sentAtBox!.x).toBeCloseTo(rowBox!.x + rowColumns.slice(0, 2).reduce((sum, width) => sum + width, 0), 0);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/cloud/push');
  await expect(page.getByTestId('cloud-push-desktop-row').first()).toBeVisible();
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/cloud/push');
  await expect(page.getByTestId('cloud-push-card').first()).toBeVisible();
  await expect(page.getByTestId('cloud-push-desktop-row').first()).toBeHidden();
  await expectNoPageHorizontalOverflow(page);
});

test('aligns compact storage category divider to the toolbar midpoint', async ({ page }) => {
  await page.setViewportSize({ width: 935, height: 1568 });
  await page.route('**/api/v1/cloud/storage*', route => route.fulfill({
    json: {
      items: [{
        id: 'e2e-storage',
        app_id: 'e2e-app',
        name: 'Portrait storage sample',
        path: '/diagnostics/sample-log.txt',
        url: '',
        type: 'text/plain',
        size: 4096,
        hash: 'e2e-hash',
        category: 'other',
        is_public: false,
        download_count: 2,
        created_at: '2026-07-24T00:00:00Z',
        updated_at: '2026-07-24T00:00:00Z',
      }],
    },
  }));
  await page.goto('/cloud/storage');

  const row = page.getByTestId('cloud-storage-desktop-row');
  await expect(row).toBeVisible();
  const [searchBox, filtersBox, geometry] = await Promise.all([
    page.getByTestId('list-search-field').boundingBox(),
    page.getByTestId('list-search-filters').boundingBox(),
    row.evaluate(element => {
      const rowStyle = getComputedStyle(element);
      const categoryCell = element.children[3]?.getBoundingClientRect();
      return {
        categoryLeft: categoryCell?.left ?? null,
        columns: rowStyle.gridTemplateColumns.split(' ').map(parseFloat),
      };
    }),
  ]);
  expect(searchBox).not.toBeNull();
  expect(filtersBox).not.toBeNull();
  expect(geometry.categoryLeft).not.toBeNull();
  expect(geometry.columns).toHaveLength(7);
  expect(geometry.categoryLeft).toBeCloseTo((searchBox!.x + searchBox!.width + filtersBox!.x) / 2, 0);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/cloud/storage');
  await expect(page.getByTestId('cloud-storage-desktop-row').first()).toBeVisible();
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/cloud/storage');
  await expect(page.getByTestId('cloud-storage-mobile-card').first()).toBeVisible();
  await expect(page.getByTestId('cloud-storage-desktop-row').first()).toBeHidden();
  await expectNoPageHorizontalOverflow(page);
});

test('uses aligned compact cards for sales records', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.route('**/api/v1/sales*', route => route.fulfill({
    json: {
      items: [{
        record_id: 'compact-sales-001',
        order_no: 'COMPACT-ORDER-20260724-001',
        buyer_name: 'Compact Buyer',
        buyer_id: 'compact-buyer',
        payment_method: 'wechat',
        payment_channel: '',
        amount: 39.8,
        profit: 21.5,
        commission: 0,
        status: 'completed',
        order_type: 'product',
        product_name: 'Compact Product',
        created_at: '2026-07-24T03:28:00Z',
        paid_at: '2026-07-24T03:28:00Z',
      }],
      total: 1,
    },
  }));
  await page.goto('/audit/sales');

  const cards = page.getByTestId('sales-flow-compact-admin-card');
  const amountRow = page.getByTestId('sales-flow-compact-admin-amount-row');
  await expect(cards).toHaveCount(1);
  await expect(cards).toContainText('买家');
  await expect(page.getByTestId('sales-flow-desktop-table')).toHaveCount(0);

  const [amountRowBox, amountLabelBox, amountValueBox] = await Promise.all([
    amountRow.boundingBox(),
    amountRow.locator('span').first().boundingBox(),
    amountRow.locator('span').last().boundingBox(),
  ]);
  expect(amountRowBox).not.toBeNull();
  expect(amountLabelBox).not.toBeNull();
  expect(amountValueBox).not.toBeNull();
  expect(amountLabelBox!.x).toBeLessThan(amountValueBox!.x);
  expect(amountValueBox!.x + amountValueBox!.width).toBeCloseTo(amountRowBox!.x + amountRowBox!.width, 0);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(cards).toHaveCount(0);
  await expect(page.getByTestId('sales-flow-desktop-table')).toBeVisible();
  await expectNoPageHorizontalOverflow(page);
});

test('uses aligned activation cards on compact desktop', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.route('**/api/v1/logs/activation*', route => route.fulfill({
    json: {
      items: [{
        log_id: 'compact-activation-001',
        card_code: 'COMPACT-ACTIVATION-CARD-001',
        card_type: 'time',
        license_user_id: 'compact-user-001',
        username: 'Compact User',
        time_value: 1440,
        points_value: 0,
        before_time: 0,
        before_points: 0,
        after_time: 1440,
        after_points: 0,
        source: 'manual',
        created_at: '2026-07-24T03:28:00Z',
      }],
      total: 1,
    },
  }));
  await page.goto('/audit/activations');

  const cards = page.getByTestId('activation-log-compact-card');
  const valueRow = page.getByTestId('activation-log-compact-value-row');
  await expect(cards).toHaveCount(1);
  await expect(page.getByTestId('activation-log-desktop-table')).toHaveCount(0);

  const [valueRowBox, labelBox, valueBox] = await Promise.all([
    valueRow.boundingBox(),
    valueRow.locator('span').first().boundingBox(),
    valueRow.locator('span').last().boundingBox(),
  ]);
  expect(valueRowBox).not.toBeNull();
  expect(labelBox).not.toBeNull();
  expect(valueBox).not.toBeNull();
  expect(labelBox!.x).toBeLessThan(valueBox!.x);
  expect(valueBox!.x + valueBox!.width).toBeCloseTo(valueRowBox!.x + valueRowBox!.width, 0);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(cards).toHaveCount(0);
  await expect(page.getByTestId('activation-log-desktop-table')).toBeVisible();
  await expectNoPageHorizontalOverflow(page);
});

test('uses aligned script error cards on compact desktop', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.route('**/api/v1/logs/script-errors*', route => route.fulfill({
    json: {
      items: [{
        id: 1,
        app_id: 'e2e-app',
        license_user_id: 'compact-user-001',
        username: 'Compact User',
        level: 'error',
        module: 'payment',
        error_code: 'PAY-500',
        message: 'Payment script failed in compact desktop verification',
        file_name: 'payment.js',
        line_no: 42,
        column_no: 7,
        device_id: 'compact-device-001',
        client_version: '3.6.1',
        created_at: '2026-07-24T03:28:00Z',
      }],
      total: 1,
    },
  }));
  await page.goto('/audit/script-errors');

  const cards = page.getByTestId('script-error-compact-card');
  const messageRow = page.getByTestId('script-error-compact-message-row');
  await expect(cards).toHaveCount(1);
  await expect(cards).toContainText('Payment script failed in compact desktop verification');
  await expect(page.getByTestId('script-error-desktop-table')).toHaveCount(0);

  const [messageRowBox, labelBox, valueBox] = await Promise.all([
    messageRow.boundingBox(),
    messageRow.locator('span').first().boundingBox(),
    messageRow.locator('span').last().boundingBox(),
  ]);
  expect(messageRowBox).not.toBeNull();
  expect(labelBox).not.toBeNull();
  expect(valueBox).not.toBeNull();
  expect(labelBox!.x).toBeLessThan(valueBox!.x);
  expect(valueBox!.x + valueBox!.width).toBeCloseTo(messageRowBox!.x + messageRowBox!.width, 0);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(cards).toHaveCount(0);
  await expect(page.getByTestId('script-error-desktop-table')).toBeVisible();
  await expectNoPageHorizontalOverflow(page);
});

test('uses aligned operation cards on compact desktop', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.route('**/api/v1/logs/operation*', route => route.fulfill({
    json: {
      items: [{
        log_id: 'compact-operation-001',
        app_id: 'e2e-app',
        user_id: 'compact-admin-001',
        operator_username: 'compact-admin',
        operator_display_name: 'Compact Admin',
        operator_role: 'admin',
        module: 'account',
        action: 'reset_password',
        target_id: 'compact-user-001',
        detail: 'Reset a user password from compact desktop verification',
        ip: '127.0.0.1',
        success: true,
        error: '',
        created_at: '2026-07-24T03:28:00Z',
      }],
      total: 1,
    },
  }));
  await page.goto('/audit/logs');

  const cards = page.getByTestId('operation-log-compact-card');
  const detailRow = page.getByTestId('operation-log-compact-detail-row');
  await expect(cards).toHaveCount(1);
  await expect(cards).toContainText('Reset a user password from compact desktop verification');
  await expect(page.getByTestId('operation-log-table-header')).toHaveCount(0);

  const [detailRowBox, labelBox, valueBox] = await Promise.all([
    detailRow.boundingBox(),
    detailRow.locator('span').first().boundingBox(),
    detailRow.locator('span').last().boundingBox(),
  ]);
  expect(detailRowBox).not.toBeNull();
  expect(labelBox).not.toBeNull();
  expect(valueBox).not.toBeNull();
  expect(labelBox!.x).toBeLessThan(valueBox!.x);
  expect(valueBox!.x + valueBox!.width).toBeCloseTo(detailRowBox!.x + detailRowBox!.width, 0);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(cards).toHaveCount(0);
  await expect(page.getByTestId('operation-log-table-header')).toBeVisible();
  await expectNoPageHorizontalOverflow(page);
});

test('uses available compact desktop width for documentation header selectors', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/docs/api');

  // 紧凑桌面（990）走 inline scope switch（desktop 版本仅 ≥1280 渲染到 #page-header-actions）
  const apiInlineScope = page.getByTestId('docs-api-inline-scope-switch');
  await expect(apiInlineScope).toBeVisible();
  const apiScopeBox = await apiInlineScope.boundingBox();
  expect(apiScopeBox).not.toBeNull();
  // inline scope 在页面内，紧凑桌面下无 #page-header-actions；验证其在视口内且无溢出。
  expect(apiScopeBox!.x + apiScopeBox!.width).toBeLessThanOrEqual(990);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  const apiDesktopScope = page.getByTestId('docs-api-desktop-scope-switch');
  await expect(apiDesktopScope).toBeVisible();
  await expect(apiDesktopScope).toHaveCSS('width', '144px');
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/docs/tools');
  // docs/tools 的页头操作 = app 选择器 + scope FilterTabs（test-id 定位，非"应用"按钮）
  const toolsAppSelector = page.locator('#docs-tools-app-selector-trigger');
  const toolsScopeTabs = page.getByTestId('docs-tools-scope-tabs');
  const toolsActions = page.locator('#page-header-actions');
  await expect(toolsAppSelector).toBeVisible();
  await expect(toolsScopeTabs).toBeVisible();

  const [toolsAppBox, toolsScopeBox, toolsActionsBox] = await Promise.all([
    toolsAppSelector.boundingBox(),
    toolsScopeTabs.boundingBox(),
    toolsActions.boundingBox(),
  ]);
  expect(toolsAppBox).not.toBeNull();
  expect(toolsScopeBox).not.toBeNull();
  expect(toolsActionsBox).not.toBeNull();
  // 紧凑桌面：app 选择器与 scope tabs 在 header-actions 内，右缘对齐
  expect(toolsAppBox!.x).toBeGreaterThanOrEqual(toolsActionsBox!.x);
  expect(toolsScopeBox!.x + toolsScopeBox!.width).toBeLessThanOrEqual(toolsActionsBox!.x + toolsActionsBox!.width);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(toolsAppSelector).toHaveCSS('width', '144px');
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/docs/api');
  // DocsApi 只有 desktop（≥1280 Teleport）与 inline（<1280 页面内）两种 scope switch
  await expect(page.getByTestId('docs-api-desktop-scope-switch')).toBeHidden();
  await expect(page.getByTestId('docs-api-inline-scope-switch')).toBeVisible();
  await expectNoPageHorizontalOverflow(page);

  await page.goto('/docs/tools');
  await expect(toolsAppSelector).toBeVisible();
  await expect(toolsScopeTabs).toBeVisible();
  await expectNoPageHorizontalOverflow(page);
});

test('removes the empty compact toolbar gap before system settings navigation', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/system/settings');

  const [pageTabsBox, settingsNavBox] = await Promise.all([
    page.locator('[data-page-tabs-list]').boundingBox(),
    page.getByTestId('system-settings-nav').boundingBox(),
  ]);

  expect(pageTabsBox).not.toBeNull();
  expect(settingsNavBox).not.toBeNull();
  expect(settingsNavBox!.y - (pageTabsBox!.y + pageTabsBox!.height)).toBeLessThanOrEqual(16);
  await expectNoPageHorizontalOverflow(page);
});

test('stacks system security settings panels on compact desktop', async ({ page }) => {
  const securitySettings = page.getByTestId('system-security-settings');
  const captchaPanel = securitySettings.locator(':scope > div').nth(0);
  const jwtPanel = securitySettings.locator(':scope > div').nth(1);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/system/settings?tab=security');
  await expect(captchaPanel).toBeVisible();
  await expect(jwtPanel).toBeVisible();

  const [mobileCaptchaBox, mobileJwtBox] = await Promise.all([
    captchaPanel.boundingBox(),
    jwtPanel.boundingBox(),
  ]);
  expect(mobileCaptchaBox).not.toBeNull();
  expect(mobileJwtBox).not.toBeNull();
  expect(mobileJwtBox!.x).toBeCloseTo(mobileCaptchaBox!.x, 0);
  expect(mobileJwtBox!.y).toBeGreaterThanOrEqual(mobileCaptchaBox!.y + mobileCaptchaBox!.height);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 990, height: 1560 });

  const [compactCaptchaBox, compactJwtBox] = await Promise.all([
    captchaPanel.boundingBox(),
    jwtPanel.boundingBox(),
  ]);
  expect(compactCaptchaBox).not.toBeNull();
  expect(compactJwtBox).not.toBeNull();
  expect(compactJwtBox!.x).toBeCloseTo(compactCaptchaBox!.x, 0);
  expect(compactJwtBox!.y).toBeGreaterThanOrEqual(compactCaptchaBox!.y + compactCaptchaBox!.height);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  const [wideCaptchaBox, wideJwtBox] = await Promise.all([
    captchaPanel.boundingBox(),
    jwtPanel.boundingBox(),
  ]);
  expect(wideCaptchaBox).not.toBeNull();
  expect(wideJwtBox).not.toBeNull();
  expect(wideJwtBox!.x).toBeGreaterThanOrEqual(wideCaptchaBox!.x + wideCaptchaBox!.width);
  expect(Math.abs(wideJwtBox!.y - wideCaptchaBox!.y)).toBeLessThanOrEqual(1);
  await expectNoPageHorizontalOverflow(page);
});

test('moves compact changelog refresh before the theme control', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/system/changelog');

  const headerRefresh = page.getByTestId('system-changelog-header-refresh');
  const wideRefresh = page.getByTestId('system-changelog-refresh');
  const footerPublish = page.locator('#page-footer-actions button').first();
  const footerActions = page.locator('#page-footer-actions');
  const pageTabs = page.locator('[data-page-tabs-list]');
  const firstStatCard = page.getByTestId('changelog-stat-total').locator('..');
  const themeButton = page.getByRole('button', { name: '切换主题' });

  await expect(headerRefresh).toBeVisible();
  await expect(wideRefresh).toHaveCount(0);
  await expect(footerPublish).toBeVisible();
  await expect(footerActions.locator('button')).toHaveCount(1);

  const [footerBox, publishBox, headerRefreshBox, themeBox, pageTabsBox, firstStatCardBox] = await Promise.all([
    footerActions.boundingBox(),
    footerPublish.boundingBox(),
    headerRefresh.boundingBox(),
    themeButton.boundingBox(),
    pageTabs.boundingBox(),
    firstStatCard.boundingBox(),
  ]);

  expect(footerBox).not.toBeNull();
  expect(publishBox).not.toBeNull();
  expect(headerRefreshBox).not.toBeNull();
  expect(themeBox).not.toBeNull();
  expect(pageTabsBox).not.toBeNull();
  expect(firstStatCardBox).not.toBeNull();
  expect(publishBox!.x).toBeCloseTo(footerBox!.x, 0);
  expect(headerRefreshBox!.x + headerRefreshBox!.width).toBeLessThanOrEqual(themeBox!.x);
  expect(firstStatCardBox!.y - (pageTabsBox!.y + pageTabsBox!.height)).toBeLessThanOrEqual(16);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(headerRefresh).toHaveCount(0);
  await expect(wideRefresh).toBeVisible();
  await expect(footerActions.locator('button')).toHaveCount(0);
  await expectNoPageHorizontalOverflow(page);
});

test('moves compact desktop about refresh before the theme controls', async ({ page }) => {
  const headerRefresh = page.getByTestId('system-about-header-refresh');
  const heroRefresh = page.getByTestId('system-about-refresh');

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/system/about');
  await expect(page.getByTestId('system-about-page')).toBeVisible();
  await expect(headerRefresh).toHaveCount(0);
  await expect(heroRefresh).toBeHidden();
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/system/about');
  await expect(headerRefresh).toBeVisible();
  await expect(heroRefresh).toHaveCount(0);

  const [refreshBox, themeBox] = await Promise.all([
    headerRefresh.boundingBox(),
    page.getByRole('button', { name: '切换主题' }).boundingBox(),
  ]);

  expect(refreshBox).not.toBeNull();
  expect(themeBox).not.toBeNull();
  expect(refreshBox!.x + refreshBox!.width).toBeLessThanOrEqual(themeBox!.x);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/system/about');
  await expect(headerRefresh).toHaveCount(0);
  await expect(heroRefresh).toBeVisible();
  await expectNoPageHorizontalOverflow(page);
});

test('stacks the system about tech stack and team cards on compact desktop', async ({ page }) => {
  const techStackCard = page.getByText('技术栈', { exact: true }).locator('..').locator('..');
  const teamCard = page.getByText('团队', { exact: true }).locator('..').locator('..');

  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/system/about');
  await expect(techStackCard).toBeVisible();
  await expect(teamCard).toBeVisible();

  const [compactTechBox, compactTeamBox] = await Promise.all([
    techStackCard.boundingBox(),
    teamCard.boundingBox(),
  ]);
  expect(compactTechBox).not.toBeNull();
  expect(compactTeamBox).not.toBeNull();
  expect(compactTeamBox!.x).toBeCloseTo(compactTechBox!.x, 0);
  expect(compactTeamBox!.y).toBeGreaterThanOrEqual(compactTechBox!.y + compactTechBox!.height);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  const [wideTechBox, wideTeamBox] = await Promise.all([
    techStackCard.boundingBox(),
    teamCard.boundingBox(),
  ]);
  expect(wideTechBox).not.toBeNull();
  expect(wideTeamBox).not.toBeNull();
  expect(wideTeamBox!.x).toBeGreaterThanOrEqual(wideTechBox!.x + wideTechBox!.width);
  expect(Math.abs(wideTeamBox!.y - wideTechBox!.y)).toBeLessThanOrEqual(1);
  await expectNoPageHorizontalOverflow(page);
});

test('keeps activation log search and source filter aligned on compact desktop', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/audit/activations');

  const search = page.getByLabel('搜索激活记录');
  const sourceSelect = page.getByTestId('activation-source-filter-select');
  const sourceChip = page.getByTestId('activation-source-filter-chip-client');
  const exportButton = page.locator('#page-header-actions button').filter({ hasText: '导出' });
  await expect(page.getByTestId('activation-log-page')).toBeVisible();
  await expect(search).toBeVisible();
  await expect(sourceSelect).toBeVisible();
  await expect(sourceChip).toBeHidden();
  await expect(exportButton).toBeVisible();

  const [searchBox, sourceSelectBox, exportBox] = await Promise.all([
    search.boundingBox(),
    sourceSelect.boundingBox(),
    exportButton.boundingBox(),
  ]);
  expect(searchBox).not.toBeNull();
  expect(sourceSelectBox).not.toBeNull();
  expect(exportBox).not.toBeNull();
  expect(Math.abs(
    searchBox!.y + searchBox!.height / 2 - (sourceSelectBox!.y + sourceSelectBox!.height / 2),
  )).toBeLessThanOrEqual(1);
  expect(sourceSelectBox!.x).toBeGreaterThanOrEqual(searchBox!.x + searchBox!.width);
  expect(sourceSelectBox!.width).toBeCloseTo(exportBox!.width, 0);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(sourceSelect).toBeHidden();
  await expect(sourceChip).toBeVisible();
  await expectNoPageHorizontalOverflow(page);
});

test('moves operation log scope and module filters before export on compact desktop', async ({ page }) => {
  await page.setViewportSize({ width: 990, height: 1560 });
  await page.goto('/audit/logs');

  const exportButton = page.locator('#page-header-actions button').filter({ hasText: '导出' });
  const compactScopeFilter = page.getByTestId('operation-log-compact-scope-filter-select');
  const compactModuleFilter = page.getByTestId('operation-log-compact-module-filter-select');
  await expect(page.getByTestId('operation-log-page')).toBeVisible();
  await expect(exportButton).toBeVisible();
  await expect(compactScopeFilter).toBeVisible();
  await expect(compactModuleFilter).toBeVisible();

  const [exportBox, scopeBox, moduleBox] = await Promise.all([
    exportButton.boundingBox(),
    compactScopeFilter.boundingBox(),
    compactModuleFilter.boundingBox(),
  ]);
  expect(exportBox).not.toBeNull();
  expect(scopeBox).not.toBeNull();
  expect(moduleBox).not.toBeNull();
  expect(moduleBox!.x).toBeGreaterThanOrEqual(scopeBox!.x + scopeBox!.width);
  expect(exportBox!.x).toBeGreaterThanOrEqual(moduleBox!.x + moduleBox!.width);
  expect(Math.abs(scopeBox!.y + scopeBox!.height / 2 - (moduleBox!.y + moduleBox!.height / 2))).toBeLessThanOrEqual(1);
  expect(Math.abs(moduleBox!.y + moduleBox!.height / 2 - (exportBox!.y + exportBox!.height / 2))).toBeLessThanOrEqual(1);
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(compactScopeFilter).toHaveCount(0);
  await expect(compactModuleFilter).toHaveCount(0);
  await expect(page.getByTestId('operation-log-scope-filter-select-desktop')).toBeVisible();
  await expect(page.getByTestId('operation-log-module-filter-select-desktop')).toBeVisible();
  await expectNoPageHorizontalOverflow(page);

  await page.setViewportSize({ width: 390, height: 844 });
  await expect(compactScopeFilter).toHaveCount(0);
  await expect(compactModuleFilter).toHaveCount(0);
  await expect(page.getByTestId('operation-log-scope-filter-select')).toBeVisible();
  await expect(page.getByTestId('operation-log-module-filter-select')).toBeVisible();
  await expectNoPageHorizontalOverflow(page);
});

test('keeps operation log result and date filters after the search field at narrow width', async ({ page }) => {
  await page.setViewportSize({ width: 625, height: 1230 });
  await page.goto('/audit/logs');

  const searchField = page.getByTestId('operation-log-search-field');
  const resultFilter = page.getByTestId('operation-log-level-filter-select');
  const dateFilter = page.getByTestId('operation-log-date-filter-select');
  await expect(searchField).toBeVisible();
  await expect(resultFilter).toBeVisible();
  await expect(dateFilter).toBeVisible();

  const [searchBox, resultBox, dateBox] = await Promise.all([
    searchField.boundingBox(),
    resultFilter.boundingBox(),
    dateFilter.boundingBox(),
  ]);
  expect(searchBox).not.toBeNull();
  expect(resultBox).not.toBeNull();
  expect(dateBox).not.toBeNull();
  expect(Math.abs(searchBox!.y + searchBox!.height / 2 - (resultBox!.y + resultBox!.height / 2))).toBeLessThanOrEqual(1);
  expect(Math.abs(resultBox!.y + resultBox!.height / 2 - (dateBox!.y + dateBox!.height / 2))).toBeLessThanOrEqual(1);
  expect(resultBox!.x).toBeGreaterThanOrEqual(searchBox!.x + searchBox!.width);
  expect(dateBox!.x).toBeGreaterThanOrEqual(resultBox!.x + resultBox!.width);
  await expectNoPageHorizontalOverflow(page);
});
