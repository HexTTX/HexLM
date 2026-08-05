import { expect, test } from '@playwright/test';
import { createPerformanceReport } from '../src/lib/performance-baseline';
import { createPerformanceProbe } from './helpers/performance-probe';
import { mockAuthenticatedAdminSession } from './helpers/auth';

test.setTimeout(120_000);

const routeCycles = (() => {
  const value = Number.parseInt(process.env.PERF_ROUTE_CYCLES ?? '', 10);
  return Number.isFinite(value) && value >= 1 && value <= 100 ? value : 20;
})();

async function waitForStablePaint(page: Parameters<typeof createPerformanceProbe>[0]) {
  await page.evaluate(() => new Promise<void>(resolve => {
    requestAnimationFrame(() => requestAnimationFrame(() => resolve()));
  }));
}

async function waitForRouteTransitionToFinish(page: Parameters<typeof createPerformanceProbe>[0]) {
  await page.waitForFunction(() => {
    const layers = Array.from(document.querySelectorAll<HTMLElement>('[data-testid="admin-route-layer"]'));
    return layers.length === 1 && layers.every(layer => !Array.from(layer.classList).some(className => className.startsWith('page-')));
  });
}

async function markRouteMountedWhenVisible(
  page: Parameters<typeof createPerformanceProbe>[0],
  testId: string,
) {
  await page.waitForFunction((targetTestId) => {
    const target = document.querySelector(`[data-testid="${targetTestId}"]`);
    const probe = (window as Window & {
      __hexLmPerformanceProbe?: { markRouteMounted: () => void };
    }).__hexLmPerformanceProbe;
    if (!target || !probe) return false;
    probe.markRouteMounted();
    return true;
  }, testId);
}

async function setupAdminApiMocks(page: Parameters<typeof createPerformanceProbe>[0]) {
  await mockAuthenticatedAdminSession(page);
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname;
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': {
        app_id: 'e2e-app',
        name: 'E2E App',
        login_mode: 'card',
        agent_enabled: true,
        cloud_enabled: true,
        market_enabled: true,
        promotion_enabled: true,
      },
      '/api/v1/license/users': {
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
      '/api/v1/license/cards': {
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
    };

    await route.fulfill({ json: responses[path] ?? {} });
  });
}

test('records a comparable local baseline while switching admin list routes', async ({ page }, testInfo) => {
  await setupAdminApiMocks(page);
  const browserErrors: string[] = [];
  page.on('console', message => {
    if (message.type() === 'error') browserErrors.push(message.text());
  });
  page.on('pageerror', error => browserErrors.push(error.message));

  await page.goto('/license/users');
  await expect(page.getByTestId('license-user-page')).toBeVisible();
  await waitForStablePaint(page);
  const probe = await createPerformanceProbe(page);

  const samples = [];
  for (let cycle = 0; cycle < routeCycles; cycle += 1) {
    await probe.beginSample();
    await page.locator('[data-page-tabs-list]').getByRole('tab', { name: '卡密管理' }).click();
    await markRouteMountedWhenVisible(page, 'license-card-page');
    await expect(page.getByTestId('license-card-page')).toBeVisible();
    await waitForRouteTransitionToFinish(page);
    await waitForStablePaint(page);
    samples.push(await probe.endSample());

    await probe.beginSample();
    await page.locator('[data-page-tabs-list]').getByRole('tab', { name: '用户档案' }).click();
    await markRouteMountedWhenVisible(page, 'license-user-page');
    await expect(page.getByTestId('license-user-page')).toBeVisible();
    await waitForRouteTransitionToFinish(page);
    await waitForStablePaint(page);
    samples.push(await probe.endSample());

    await expect(page.getByTestId('admin-route-layer')).toHaveCount(1);
  }

  const pageMetrics = await probe.readPageMetrics();
  await probe.dispose();
  const report = createPerformanceReport(testInfo.project.name, samples, pageMetrics);

  await testInfo.attach('performance-baseline.json', {
    body: JSON.stringify(report, null, 2),
    contentType: 'application/json',
  });
  console.info('performance baseline', JSON.stringify({
    project: report.project,
    routeCycleCount: report.routeCycleCount,
    routeDurationMs: report.sampleSummary.routeDurationMs,
    routeMountDurationMs: report.sampleSummary.routeMountDurationMs,
    routeTransitionDurationMs: report.sampleSummary.routeTransitionDurationMs,
    domNodeCount: report.sampleSummary.domNodeCount,
    heapUsedBytes: report.sampleSummary.heapUsedBytes,
    violations: report.violations,
  }, null, 2));

  expect(report.routeCycleCount).toBe(routeCycles);
  expect(report.samples).toHaveLength(routeCycles * 2);
  expect(report.navigation.durationMs.supported).toBe(true);
  expect(report.resources.supported).toBe(true);
  expect(report.sampleSummary.routeDurationMs.p95).not.toBeNull();
  expect(browserErrors).toEqual([]);

  if (process.env.PERF_ENFORCE === '1') {
    expect(report.violations, JSON.stringify(report.violations, null, 2)).toEqual([]);
  }
});
