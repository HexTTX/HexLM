/******************************************************************************
 *  File: frontend/e2e/helpers/auth.ts
 *  Description: Frontend module for authentication, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-15
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import type { Page } from '@playwright/test';

// 浏览器无法读取 HttpOnly Refresh Cookie；由路由 mock 模拟其对应的服务端会话恢复结果。
export async function mockAuthenticatedAdminSession(page: Page) {
  await page.route('**/auth/refresh', route => route.fulfill({
    json: { access_token: 'e2e-access-token', expires_in: 3600 },
  }));
  await page.route('**/auth/me', route => route.fulfill({
    json: { id: 'e2e-admin', username: 'E2E Admin', role: 'admin' },
  }));
  await mockBackendPing(page);
}

// The app polls /ping to show a banner when the backend is gone; the dev proxy answers 500 when no
// backend runs, so tests answer it the way a live backend does.
export async function mockBackendPing(page: Page) {
  await page.route('**/ping', route => route.fulfill({ json: { message: 'pong' } }));
}
