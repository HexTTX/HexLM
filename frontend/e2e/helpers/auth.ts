import type { Page } from '@playwright/test';

// 浏览器无法读取 HttpOnly Refresh Cookie；由路由 mock 模拟其对应的服务端会话恢复结果。
export async function mockAuthenticatedAdminSession(page: Page) {
  await page.route('**/auth/refresh', route => route.fulfill({
    json: { access_token: 'e2e-access-token', expires_in: 3600 },
  }));
  await page.route('**/auth/me', route => route.fulfill({
    json: { id: 'e2e-admin', username: 'E2E Admin', role: 'admin' },
  }));
}
