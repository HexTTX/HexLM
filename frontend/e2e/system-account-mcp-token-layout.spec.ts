/******************************************************************************
 *  File: frontend/e2e/system-account-mcp-token-layout.spec.ts
 *  Description: Frontend module for system-account-mcp-token-layout spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test, type Page } from '@playwright/test'

const accountFixture = {
  id: 'e2e-root',
  username: 'E2E Root',
  display_name: 'E2E Root',
  email: 'root@example.test',
  role: 'super_admin',
  status: 'enabled',
  email_state: 'verified',
  active_sessions: 1,
  created_at: '2026-08-01T08:00:00Z',
  last_login_at: '2026-08-20T08:00:00Z',
  last_changed_at: '2026-08-20T08:00:00Z',
  two_factor_enabled: true,
  password_state: '正常',
  failed_login_count: 0,
  locked_reason: '无',
  last_success_login: '2026-08-20 08:00',
  last_failed_login: '无',
  note: '',
}

const mcpTokenFixture = Array.from({ length: 18 }, (_, index) => ({
  id: `e2e-token-${String(index + 1).padStart(2, '0')}`,
  owner_user_id: accountFixture.id,
  name: `自动化集成 ${String(index + 1).padStart(2, '0')}`,
  prefix: `hlm_mcp_e2e_${String(index + 1).padStart(2, '0')}`,
  permission_level: index % 2 === 0 ? 'read_only' : 'operations',
  expires_at: '2030-12-31T23:59:59Z',
  revoked_at: null,
  last_used_at: index % 3 === 0 ? '2026-08-20T08:00:00Z' : null,
  created_at: '2026-08-01T08:00:00Z',
}))

async function mockMCPTokenAccountApi(page: Page) {
  await page.route('**/auth/refresh', route => route.fulfill({
    json: { access_token: 'e2e-access-token', expires_in: 3600 },
  }))
  await page.route('**/auth/me', route => route.fulfill({
    json: { id: 'e2e-root', username: 'E2E Root', role: 'super_admin' },
  }))
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname

    if (path === '/api/install/status') {
      await route.fulfill({ json: { installed: true } })
      return
    }
    if (path === '/api/v1/system/accounts') {
      await route.fulfill({ json: { total: 1, items: [accountFixture] } })
      return
    }
    if (path === '/api/v1/system/accounts/e2e-root') {
      await route.fulfill({ json: accountFixture })
      return
    }
    if (path === '/api/v1/system/accounts/e2e-root/mcp-tokens') {
      await route.fulfill({ json: { total: mcpTokenFixture.length, items: mcpTokenFixture } })
      return
    }

    await route.fulfill({ json: {} })
  })
}

async function openSecurityDrawer(page: Page, mobile: boolean) {
  await page.goto('/system/settings')
  await expect(page.getByTestId('account-management-page')).toBeVisible()

  const action = mobile
    ? page.getByTestId('account-mobile-card-action-e2e-root-security')
    : page.getByTestId('account-row-action-e2e-root-security')
  await action.click()

  await expect(page.getByTestId('account-management-drawer-panel')).toBeVisible()
  await expect.poll(async () => {
    const drawer = await page.getByTestId('account-management-drawer-panel').boundingBox()
    const viewport = page.viewportSize()
    return drawer !== null && viewport !== null && Math.abs(drawer.x + drawer.width - viewport.width) <= 1
  }).toBe(true)
  await expect(page.getByTestId('account-detail-tab-security')).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByTestId('account-security-mcp-tokens')).toBeVisible()
  await expect(page.getByTestId('account-mcp-token-list')).toBeVisible()
  await expect(page.getByTestId('account-mcp-token-e2e-token-18')).toBeVisible()
}

async function expectNoPageHorizontalOverflow(page: Page) {
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0)
}

async function expectSectionAlignment(page: Page) {
  const [summary, tokens, timeline] = await Promise.all([
    page.getByTestId('account-security-summary').boundingBox(),
    page.getByTestId('account-security-mcp-tokens').boundingBox(),
    page.getByTestId('account-security-login-timeline').boundingBox(),
  ])

  expect(summary).not.toBeNull()
  expect(tokens).not.toBeNull()
  expect(timeline).not.toBeNull()

  const boxes = [summary!, tokens!, timeline!]
  for (const box of boxes.slice(1)) {
    expect(Math.abs(box.x - boxes[0].x)).toBeLessThanOrEqual(1)
    expect(Math.abs((box.x + box.width) - (boxes[0].x + boxes[0].width))).toBeLessThanOrEqual(1)
  }
}

async function expectTokenHeadingAndRowAlignment(page: Page, tokenID: string, mobile: boolean) {
  const section = page.getByTestId('account-security-mcp-tokens')
  const row = page.getByTestId(`account-mcp-token-${tokenID}`)
  const [heading, headingIcon, headingText, createButton, actions, revokeButton, rowBox] = await Promise.all([
    page.getByTestId('account-mcp-token-heading').boundingBox(),
    section.locator('svg').first().boundingBox(),
    page.getByText('MCP Token', { exact: true }).boundingBox(),
    page.getByTestId('account-mcp-token-create').boundingBox(),
    page.getByTestId(`account-mcp-token-${tokenID}-actions`).boundingBox(),
    page.getByTestId(`account-mcp-token-${tokenID}-revoke`).boundingBox(),
    row.boundingBox(),
  ])

  expect(heading).not.toBeNull()
  expect(headingIcon).not.toBeNull()
  expect(headingText).not.toBeNull()
  expect(createButton).not.toBeNull()
  expect(actions).not.toBeNull()
  expect(revokeButton).not.toBeNull()
  expect(rowBox).not.toBeNull()

  const headingCenter = heading!.y + heading!.height / 2
  for (const box of [headingIcon!, headingText!, createButton!]) {
    expect(Math.abs((box.y + box.height / 2) - headingCenter)).toBeLessThanOrEqual(1)
  }

  if (mobile) return

  const [permission, expiry] = await Promise.all([
    page.getByTestId(`account-mcp-token-${tokenID}-permission`).boundingBox(),
    page.getByTestId(`account-mcp-token-${tokenID}-expiry`).boundingBox(),
  ])
  expect(permission).not.toBeNull()
  expect(expiry).not.toBeNull()

  const rowCenter = rowBox!.y + rowBox!.height / 2
  for (const box of [permission!, expiry!, actions!, revokeButton!]) {
    expect(Math.abs((box.y + box.height / 2) - rowCenter)).toBeLessThanOrEqual(1)
  }
}

const viewports = [
  { name: 'wide desktop', width: 1440, height: 900, mobile: false },
  { name: 'desktop baseline', width: 1280, height: 800, mobile: false },
  { name: 'desktop compact', width: 1366, height: 768, mobile: false },
  { name: 'mobile', width: 390, height: 844, mobile: true },
]

for (const viewport of viewports) {
  test(`keeps MCP Token security controls aligned with a reserved drawer scrollbar at ${viewport.name}`, async ({ page, browserName }) => {
    // Chromium is the supported baseline for stable scrollbar-gutter geometry checks.
    test.skip(browserName !== 'chromium', 'Scrollbar gutter geometry is Chromium-specific in headless browsers')
    await mockMCPTokenAccountApi(page)
    await page.setViewportSize({ width: viewport.width, height: viewport.height })
    await openSecurityDrawer(page, viewport.mobile)

    const scrollContainer = page.getByTestId('account-management-drawer-detail-scroll')
    await scrollContainer.evaluate(element => {
      element.style.scrollbarGutter = 'stable'
      window.dispatchEvent(new Event('resize'))
    })
    await expect.poll(() => scrollContainer.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)

    await expectSectionAlignment(page)
    await expectTokenHeadingAndRowAlignment(page, 'e2e-token-01', viewport.mobile)
    await expectNoPageHorizontalOverflow(page)

    await page.getByTestId('account-mcp-token-e2e-token-18').scrollIntoViewIfNeeded()
    await expectTokenHeadingAndRowAlignment(page, 'e2e-token-18', viewport.mobile)
    await expectNoPageHorizontalOverflow(page)

    await page.setViewportSize({ width: viewport.width - 1, height: viewport.height })
    await expectSectionAlignment(page)
    await expectTokenHeadingAndRowAlignment(page, 'e2e-token-18', viewport.mobile)
    await expectNoPageHorizontalOverflow(page)
  })
}
