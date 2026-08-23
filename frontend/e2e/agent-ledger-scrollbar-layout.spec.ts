/******************************************************************************
 *  File: frontend/e2e/agent-ledger-scrollbar-layout.spec.ts
 *  Description: Frontend module for agent-ledger-scrollbar-layout spec, with helpers and types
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

    if (path === '/api/v1/agents/ledger') {
      await route.fulfill({
        json: {
          total: 1,
          items: [{
            log_id: 'ledger-scrollbar-1',
            created_at: '2026-08-01T00:00:00Z',
            license_user_id: 'license-user-scrollbar',
            username: 'Ledger User',
            type: 'recharge',
            money_change: 10,
            before_money: 0,
            after_money: 10,
          }],
        },
      })
      return
    }

    await route.fulfill({ json: {} })
  })
})

test('aligns agent ledger panels with header actions when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter') // NOSONAR: Chromium-only browser layout contract.

  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/agent/ledger')

  const ledgerPage = page.getByTestId('agent-ledger-page')
  const ledgerListScroll = page.getByTestId('agent-ledger-list-scroll')
  const ledgerContent = page.getByTestId('agent-ledger-content')
  const refreshButton = page.locator('#page-header-actions button').last()
  await expect(ledgerPage).toBeVisible()
  await expect(ledgerListScroll).toBeVisible()
  await expect(ledgerContent).toBeVisible()
  await expect(refreshButton).toBeVisible()

  await ledgerListScroll.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => ledgerListScroll.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(async () => {
    const [refreshBox, contentBox] = await Promise.all([
      refreshButton.boundingBox(),
      ledgerContent.boundingBox(),
    ])

    expect(refreshBox).not.toBeNull()
    expect(contentBox).not.toBeNull()
    const refreshRight = (refreshBox?.x ?? 0) + (refreshBox?.width ?? 0)
    const contentRight = (contentBox?.x ?? 0) + (contentBox?.width ?? 0)
    return Math.abs(refreshRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
})

test('aligns the ledger type divider to the search and filter midpoint', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter for these layout assertions') // NOSONAR: Chromium-only browser layout contract.

  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/agent/ledger')

  const row = page.getByTestId('agent-ledger-desktop-row').first()
  await expect(row).toBeVisible()
  await expect.poll(() => row.getAttribute('data-grid-template')).toMatch(/px/)

  const geometry = await page.evaluate(() => {
    const search = document.querySelector<HTMLElement>('[data-testid="list-search-field"]')
    const filters = document.querySelector<HTMLElement>('[data-testid="list-search-filters"]')
    const row = document.querySelector<HTMLElement>('[data-testid="agent-ledger-desktop-row"]')
    const type = row?.children[5] as HTMLElement | undefined
    if (!search || !filters || !row || !type) return null

    const searchRect = search.getBoundingClientRect()
    const filtersRect = filters.getBoundingClientRect()
    const typeRect = type.getBoundingClientRect()
    return {
      toolbarMidpoint: (searchRect.right + filtersRect.left) / 2,
      typeLeft: typeRect.left,
    }
  })

  expect(geometry).not.toBeNull()
  expect(Math.abs((geometry?.typeLeft ?? 0) - (geometry?.toolbarMidpoint ?? 0))).toBeLessThanOrEqual(1)
})
