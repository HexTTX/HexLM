/******************************************************************************
 *  File: frontend/e2e/helpers/scrollbar-content-alignment.ts
 *  Description: Frontend module for scrollbar-content-alignment, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-01
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './auth'

interface ScrollbarContentAlignmentTarget {
  contentTestId: string
  pageTestId: string
  path: string
  /** 实际滚动容器（设 scrollbar-gutter 的目标）。缺省回退到 pageTestId。 */
  scrollContainerTestId?: string
}

export async function mockScrollbarContentAlignmentApi(page: Page, role: 'admin' | 'agent' = 'admin') {
  if (role === 'admin') {
    await mockAuthenticatedAdminSession(page)
  } else {
    await page.route('**/auth/refresh', route => route.fulfill({
      json: { access_token: 'e2e-agent-token', expires_in: 3600 },
    }))
    await page.route('**/auth/me', route => route.fulfill({
      json: { id: 'e2e-agent', username: 'E2E Agent', role: 'agent' },
    }))
  }
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname

    if (path === '/api/install/status') {
      await route.fulfill({ json: { installed: true } })
      return
    }

    if (path === '/api/v1/apps') {
      await route.fulfill({ json: [{ app_id: 'app-scrollbar', name: 'Scrollbar App', status: 'active' }] })
      return
    }

    if (path === '/api/v1/apps/app-scrollbar') {
      await route.fulfill({
        json: {
          agent_enabled: true,
          auth_methods: 'device,card,manual',
          app_id: 'app-scrollbar',
          cloud_enabled: true,
          market_enabled: true,
          login_mode: 'account,card',
          promotion_enabled: true,
          status: 'active',
        },
      })
      return
    }

    await route.fulfill({ json: {} })
  })
}

export async function expectScrollbarContentAlignment(page: Page, target: ScrollbarContentAlignmentTarget) {
  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto(target.path)

  const scrollPage = page.getByTestId(target.pageTestId)
  const scrollContainer = page.getByTestId(target.scrollContainerTestId ?? target.pageTestId)
  const content = page.getByTestId(target.contentTestId)
  // 页头操作可能同时渲染桌面/移动版本按钮（如 agent-list），取可见的那个
  const refreshButton = page.locator('#page-header-actions button').filter({ visible: true }).last()
  await expect(scrollPage).toBeVisible()
  await expect(content).toBeVisible()
  await expect(refreshButton).toBeVisible()

  // scrollbar-gutter 必须设在实际滚动容器（*-list-scroll）上：
  // 页面根（如 product-list-page）是 overflow-hidden，gutter 不产生宽度差。
  await scrollContainer.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => scrollContainer.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(async () => {
    const [refreshBox, contentBox] = await Promise.all([
      refreshButton.boundingBox(),
      content.boundingBox(),
    ])

    expect(refreshBox).not.toBeNull()
    expect(contentBox).not.toBeNull()
    const refreshRight = (refreshBox?.x ?? 0) + (refreshBox?.width ?? 0)
    const contentRight = (contentBox?.x ?? 0) + (contentBox?.width ?? 0)
    return Math.abs(refreshRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
}
