import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

// The enterprise dashboard puts seat decisions by day on top and three trails below, side by side on
// desktop and stacked on phones, for the owner and for an organization's own admin.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

function usage() {
  const start = new Date()
  start.setDate(start.getDate() - 29)
  const days = Array.from({ length: 30 }, (_, i) => {
    const day = new Date(start)
    day.setDate(start.getDate() + i)
    return { date: day.toISOString().slice(0, 10), granted: (i * 7) % 5, unassigned: i % 3, pool_full: i % 4 === 0 ? 2 : 0 }
  })
  return { days, in_use: 2, seat_cap: 5, refused_today: 3 }
}

const seatTrail = { total: 12, items: Array.from({ length: 10 }, (_, i) => ({
  grant_id: `g-${i}`, granted_at: '2026-09-28T02:00:00Z', revoked_at: i % 3 === 0 ? '2026-09-29T02:00:00Z' : null, granted_by: i % 2 ? 'lab_admin' : 'owner',
  chain_id: `c-${i}`, device_info: i % 2 ? 'Windows 11 专业版 · 前台电脑' : '', end_user_id: 'eu-account-0001', credential_mode: 'account', credential_name: 'lab_shared_front_desk',
})) }
const deviceTrail = { total: 3, items: [
  { chain_id: 'c-1', device_info: 'MacBook Pro 14 英寸', end_user_id: 'eu-dog', credential_mode: 'hardkey', credential_name: 'HK-LAB-0001', registered_at: '2026-09-20T02:00:00Z', revoked_at: null, expires_at: '2027-01-01T00:00:00Z' },
  { chain_id: 'c-2', device_info: '', end_user_id: 'eu-card-00020002', credential_mode: 'onecard', credential_name: '', registered_at: '2026-09-18T02:00:00Z', revoked_at: '2026-09-19T02:00:00Z', expires_at: '2027-01-01T00:00:00Z' },
  { chain_id: 'c-3', device_info: 'Windows 11', end_user_id: '', credential_mode: '', credential_name: '', registered_at: '2026-08-18T02:00:00Z', revoked_at: null, expires_at: '2026-09-01T00:00:00Z' },
] }
const adminTrail = { items: [
  { log_id: 'l-1', created_at: '2026-09-28T02:00:00Z', operator_name: 'lab_admin', operator_role: 'org_admin', action: 'grant', detail: '加入名单 c-1' },
  { log_id: 'l-2', created_at: '2026-09-27T02:00:00Z', operator_name: 'owner', operator_role: 'admin', action: 'reset_password', detail: '重置共用口令 lab_shared_front_desk' },
] }
const operationLogs = { total: 1, items: [
  { log_id: 'op-1', created_at: '2026-09-28T02:00:00Z', app_id: 'e2e-app', user_id: 'org-admin', operator_username: 'lab_admin', operator_display_name: '', operator_role: 'org_admin',
    module: 'enterprise', action: 'grant', target_id: 'org-lab', detail: '加入名单 c-1', ip: '203.0.113.9', location: '', carrier: '', user_agent: 'Mozilla/5.0', success: true, error: '' },
] }

async function mockPanels(page: Page, base: string) {
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account' },
      '/api/v1/license/enterprises': { enterprise_enabled: true, items: [{ organization_id: 'org-lab', name: '星辰工作室' }, { organization_id: 'org-bar', name: '蓝海网吧' }] },
      '/api/v1/org/enterprise': { organization: { organization_id: 'org-lab', name: '星辰工作室', status: 'active' }, line_name: '绘图工坊' },
      [`/api/v1${base}/dashboard/usage`]: usage(),
      [`/api/v1${base}/dashboard/seat-trail`]: seatTrail,
      [`/api/v1${base}/dashboard/device-trail`]: deviceTrail,
      [`/api/v1${base}/dashboard/admin-trail`]: adminTrail,
      '/api/v1/license/enterprises/org-lab': { organization_id: 'org-lab', name: '星辰工作室' },
      '/api/v1/logs/operation': operationLogs,
      '/api/v1/org/enterprise/logs': adminTrail,
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

// Fails on visible text that breaks onto more than one line, measuring the text nodes only.
async function expectNoWrap(page: Page, label: string) {
  await page.waitForTimeout(350)
  const found = await page.evaluate(() => {
    const out: string[] = []
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_ELEMENT)
    while (walker.nextNode()) {
      const el = walker.currentNode as HTMLElement
      const texts = Array.from(el.childNodes).filter(n => n.nodeType === 3 && (n.textContent || '').trim())
      if (!texts.length) continue
      if (!el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue
      const tops = new Set<number>()
      for (const node of texts) {
        const range = document.createRange()
        range.selectNodeContents(node)
        for (const rect of Array.from(range.getClientRects())) if (rect.width > 0 && rect.height > 0) tops.add(Math.round(rect.top))
      }
      if (tops.size > 1) out.push((el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 100))
    }
    return out
  })
  expect(found, `wrapped text on ${label}`).toEqual([])
}

test('the owner sees three trails side by side under the seat chart', async ({ page }) => {
  await mockAuthenticatedAdminSession(page)
  await mockPanels(page, '/license/enterprises/org-lab')
  await page.setViewportSize(DESKTOP)
  await page.goto('/dashboard/enterprise')
  await expect(page.getByTestId('enterprise-usage-day')).toHaveCount(30)
  await expect(page.getByTestId('enterprise-seat-trail-row')).toHaveCount(10)

  const usageBox = (await page.getByTestId('enterprise-panel-usage').boundingBox())!
  const boxes = await Promise.all(['seats', 'devices', 'admins'].map(async name => (await page.getByTestId(`enterprise-panel-${name}`).boundingBox())!))
  for (const box of boxes) {
    expect(Math.round(box.y)).toBe(Math.round(boxes[0]!.y))
    expect(Math.round(box.height)).toBe(Math.round(boxes[0]!.height))
    expect(Math.abs(box.width - boxes[0]!.width)).toBeLessThanOrEqual(1)
  }
  expect(Math.round(boxes[0]!.x)).toBe(Math.round(usageBox.x))
  expect(Math.round(boxes[2]!.x + boxes[2]!.width)).toBe(Math.round(usageBox.x + usageBox.width))

  await page.getByTestId('enterprise-panel-seats-more').click()
  await expect(page).toHaveURL(/panel=seats/)
  await expect(page.getByTestId('enterprise-trail-dialog')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page).not.toHaveURL(/panel=/)
})

test('phones stack the panels and keep text on one line, for the owner and the enterprise admin', async ({ page }) => {
  await mockAuthenticatedAdminSession(page)
  await mockPanels(page, '/license/enterprises/org-lab')
  await page.setViewportSize(PHONE)
  await page.goto('/dashboard/enterprise')
  await page.getByTestId('enterprise-seat-trail-row').first().waitFor()
  await expectNoWrap(page, 'owner dashboard')
  // Long machine names are cut short inside their card instead of running past it.
  const overflow = await page.evaluate(() => Array.from(document.querySelectorAll('[data-testid="enterprise-seat-trail-row"] p')).filter(p => {
    const card = p.closest('[data-testid="enterprise-panel-seats"]')!.getBoundingClientRect()
    return p.getBoundingClientRect().right > card.right + 0.5
  }).length)
  expect(overflow).toBe(0)
  await expect(page.getByRole('tab', { name: '企业看板' })).toBeVisible()
  await page.getByTestId('enterprise-panel-devices-more').click()
  await page.getByTestId('enterprise-trail-row').first().waitFor()
  await expectNoWrap(page, 'device trail dialog')
})

test('the enterprise admin reads its own dashboard', async ({ page }) => {
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-org-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({
    json: { id: 'org-admin', username: 'lab_admin', role: 'org_admin', organization: { id: 'org-lab', name: '星辰工作室', status: 'active', line_name: '绘图工坊' } },
  }))
  await mockPanels(page, '/org/enterprise')
  await page.setViewportSize(PHONE)
  await page.goto('/org-portal/dashboard')
  await page.getByTestId('enterprise-admin-trail-row').first().waitFor()
  await expect(page.getByTestId('enterprise-dashboard-picker')).toHaveCount(0)
  await expectNoWrap(page, 'enterprise admin dashboard')

  // The admin panel's "more" opens the organization's own operation log.
  await page.getByTestId('enterprise-panel-admins-more').click()
  await expect(page).toHaveURL(/\/org-portal\/logs$/)
  await expect(page.getByTestId('org-operation-row')).toHaveCount(2)
  await expect(page.getByTestId('org-operation-row').nth(1)).toContainText('会长')
  await expectNoWrap(page, 'enterprise admin operation log')

  // On desktop the search and the date tabs share one row whose edges match the list below.
  await page.setViewportSize(DESKTOP)
  await page.waitForTimeout(350)
  const search = (await page.getByTestId('org-operation-search').boundingBox())!
  const dates = (await page.getByTestId('org-operation-date-filters').boundingBox())!
  const list = (await page.getByTestId('org-operation-list').boundingBox())!
  expect(Math.round(search.x)).toBe(Math.round(list.x))
  expect(Math.round(dates.x + dates.width)).toBe(Math.round(list.x + list.width))
  expect(Math.round(dates.y)).toBe(Math.round(search.y))
  expect(Math.round(dates.height)).toBe(Math.round(search.height))
  const active = (await page.getByTestId('org-operation-date-all').boundingBox())!
  const indicator = (await page.getByTestId('org-operation-date-filters').locator('.hexlm-tabs-indicator').boundingBox())!
  expect(Math.round(indicator.y)).toBe(Math.round(active.y))
  expect(Math.round(indicator.height)).toBe(Math.round(active.height))
})

test('the owner follows the admin panel into the operation log for that organization only', async ({ page }) => {
  await mockAuthenticatedAdminSession(page)
  await mockPanels(page, '/license/enterprises/org-lab')
  await page.setViewportSize(DESKTOP)
  await page.goto('/dashboard/enterprise')
  await page.getByTestId('enterprise-admin-trail-row').first().waitFor()

  const listRequest = page.waitForRequest(request => request.url().includes('/logs/operation') && request.url().includes('organization_id=org-lab'))
  await page.getByTestId('enterprise-panel-admins-more').click()
  await expect(page).toHaveURL(/\/audit\/logs\?org=org-lab/)
  expect(new URL((await listRequest).url()).searchParams.get('start_date')).toBeNull()
  await expect(page.getByTestId('operation-log-organization-filter')).toContainText('只看 星辰工作室 的记录')
  await expect(page.getByText('企业管理 lab_admin').first()).toBeVisible()

  await page.getByTestId('operation-log-organization-clear').click()
  await expect(page).not.toHaveURL(/org=/)
  await expect(page.getByTestId('operation-log-organization-filter')).toHaveCount(0)

  await page.setViewportSize(PHONE)
  await page.goto('/audit/logs?org=org-lab')
  await page.getByTestId('operation-log-organization-filter').waitFor()
  await expectNoWrap(page, 'owner operation log for one organization')
})
