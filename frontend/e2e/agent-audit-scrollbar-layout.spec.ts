/******************************************************************************
 *  File: frontend/e2e/agent-audit-scrollbar-layout.spec.ts
 *  Description: Frontend module for agent-audit-scrollbar-layout spec, with helpers and types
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

import { expect, test } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

test.beforeEach(async ({ page }) => {
  await mockAuthenticatedAdminSession(page)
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
      await route.fulfill({ json: { app_id: 'app-scrollbar', agent_enabled: true } })
      return
    }

    if (path === '/api/v1/agents/audit') {
      await route.fulfill({
        json: {
          items: [{
            record_id: 'audit-scrollbar-1',
            card_code: 'CARD-SCROLLBAR',
            agent_name: 'Agent Scrollbar',
            product_name: 'Monthly License',
            fetch_time: '2026-08-01T00:00:00Z',
            status: 'unused',
            use_user: '',
          }],
        },
      })
      return
    }

    await route.fulfill({ json: {} })
  })
})

test('aligns agent audit panels with header actions when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter') // NOSONAR: Chromium-only browser layout contract.

  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/agent/audit')

  const auditPage = page.getByTestId('agent-audit-page')
  const auditListScroll = page.getByTestId('agent-audit-list-scroll')
  const auditContent = page.getByTestId('agent-audit-content')
  const refreshButton = page.locator('#page-header-actions button').last()
  await expect(auditPage).toBeVisible()
  await expect(auditListScroll).toBeVisible()
  await expect(auditContent).toBeVisible()
  await expect(refreshButton).toBeVisible()
  await auditListScroll.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => auditListScroll.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(async () => {
    const [refreshBox, cardBox] = await Promise.all([
      refreshButton.boundingBox(),
      auditContent.boundingBox(),
    ])

    expect(refreshBox).not.toBeNull()
    expect(cardBox).not.toBeNull()
    const refreshRight = (refreshBox?.x ?? 0) + (refreshBox?.width ?? 0)
    const cardRight = (cardBox?.x ?? 0) + (cardBox?.width ?? 0)
    return Math.abs(refreshRight - cardRight)
  }).toBeLessThanOrEqual(0.5)
})

test('aligns audit fetch time to the toolbar midpoint and centers the detail action', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter for these layout assertions') // NOSONAR: Chromium-only browser layout contract.

  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/agent/audit')

  const row = page.getByTestId('agent-audit-desktop-row').first()
  await expect(row).toBeVisible()

  const refreshButton = page.locator('#page-header-actions button').last()
  await refreshButton.click()
  await expect(row).toBeVisible()
  await expect(page.getByText('暂无提卡审计，请先创建应用')).toHaveCount(0)

  const geometry = await page.evaluate(() => {
    const search = document.querySelector<HTMLElement>('[data-testid="list-search-field"]')
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]')
    const row = document.querySelector<HTMLElement>('[data-testid="agent-audit-desktop-row"]')
    const time = row?.children[3] as HTMLElement | undefined
    const actions = document.querySelector<HTMLElement>('[data-testid="agent-audit-desktop-actions"]')
    const detailButton = actions?.querySelector('button')
    if (!search || !filters || !row || !time || !actions || !detailButton) return null

    const searchRect = search.getBoundingClientRect()
    const filtersRect = filters.getBoundingClientRect()
    const timeRect = time.getBoundingClientRect()
    const actionsRect = actions.getBoundingClientRect()
    const buttonRect = detailButton.getBoundingClientRect()
    return {
      toolbarMidpoint: (searchRect.right + filtersRect.left) / 2,
      timeLeft: timeRect.left,
      actionCenter: actionsRect.left + actionsRect.width / 2,
      buttonCenter: buttonRect.left + buttonRect.width / 2,
      timeWidth: timeRect.width,
      actionWidth: actionsRect.width,
      timeFits: time.scrollWidth <= time.clientWidth,
    }
  })

  expect(geometry).not.toBeNull()
  expect(Math.abs((geometry?.timeLeft ?? 0) - (geometry?.toolbarMidpoint ?? 0))).toBeLessThanOrEqual(1)
  expect(Math.abs((geometry?.buttonCenter ?? 0) - (geometry?.actionCenter ?? 0))).toBeLessThanOrEqual(1)
  expect(geometry?.timeWidth).toBeGreaterThanOrEqual(112)
  expect(geometry?.actionWidth).toBeGreaterThanOrEqual(52)
  expect(geometry?.timeFits).toBe(true)
})
