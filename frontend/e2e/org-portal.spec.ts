import { expect, test, type Page } from '@playwright/test'

// Enterprise admins sign in to a console of their own: only their organization's pages, its name in
// the header, no line selector, and on phones no text wraps.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const now = Date.now()
const organization = {
  organization_id: 'org-lab', name: '星辰工作室', seat_cap: 5, member_mode: 'shared', status: 'active', expired: false,
  expires_at: '2030-12-31T15:59:59Z', seats_in_use: 2, listed: 3, registered: 4, chain_cap: 25, created_at: '2026-09-01T00:00:00Z',
}

async function setup(page: Page, status: 'active' | 'disabled' = 'active') {
  const current = { ...organization, status }
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-org-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({
    json: { id: 'org-admin', username: 'lab_admin', role: 'org_admin', organization: { id: 'org-lab', name: '星辰工作室', status, line_name: '绘图工坊' } },
  }))
  await page.route('**/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() !== 'GET') {
      await route.fulfill({ json: path.endsWith('/reset-password') ? { password: 'Kp7mWq3xT9va' } : { message: 'ok' } })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/org/enterprise': { organization: current, line_name: '绘图工坊' },
      '/api/v1/org/enterprise/credentials': { items: [
        { end_user_id: 'eu-account-0001', mode: 'account', name: 'lab_shared_front_desk', created_at: '2026-09-02T00:00:00Z', registered: 3, online: 2 },
        { end_user_id: 'eu-card-00020002', mode: 'onecard', name: '', created_at: '2026-09-03T00:00:00Z', registered: 1, online: 0 },
      ] },
      '/api/v1/org/enterprise/devices': { summary: current, items: [
        { chain_id: 'c-wait', device_info: '', end_user_id: 'eu-card-00020002', credential_mode: 'onecard', credential_name: '', registered_at: '2026-09-28T02:00:00Z', listed: false, status: 'offline', last_heartbeat_at: null, session_expires_at: null },
        { chain_id: 'c-1', device_info: 'Windows 11 专业版 · 前台电脑', end_user_id: 'eu-account-0001', credential_mode: 'account', credential_name: 'lab_shared_front_desk', registered_at: '2026-09-05T02:00:00Z', listed: true, status: 'online', last_heartbeat_at: new Date(now - 30_000).toISOString(), session_expires_at: new Date(now + 300_000).toISOString() },
      ] },
      '/api/v1/org/enterprise/seat-logs': { total: 1, items: [
        { seat_log_id: 'l-1', outcome: 'pool_full', repeat: 4, occurred_at: '2026-09-28T02:00:00Z', last_at: '2026-09-28T03:10:00Z', chain_id: 'c-1', device_info: 'Windows 11 专业版 · 前台电脑', end_user_id: 'eu-account-0001', credential_mode: 'account', credential_name: 'lab_shared_front_desk' },
      ] },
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

test('enterprise admins land on their own organization and stay in their portal', async ({ page }) => {
  await setup(page)
  await page.setViewportSize(DESKTOP)
  await page.goto('/dashboard/overview')
  await expect(page).toHaveURL(/\/org-portal\/enterprise/)
  await expect(page.getByTestId('org-layout-name')).toHaveText('星辰工作室')
  await expect(page.getByTestId('enterprise-detail-name')).toHaveText('星辰工作室')
  await expect(page.getByTestId('org-enterprise-line')).toContainText('绘图工坊')
  await expect(page.getByTestId('enterprise-detail-tabs').getByRole('tab')).toHaveCount(3)
  await expect(page.getByTestId('enterprise-detail-actions')).toHaveCount(0)
  await expect(page.getByTestId('enterprise-credentials-actions')).toHaveCount(0)
  await expect(page.getByTestId('enterprise-refresh')).toBeVisible()

  // The pane fills the page under the header, as the owner's right pane does.
  const stage = await page.getByTestId('org-route-stage').boundingBox()
  const pane = await page.getByTestId('enterprise-detail').boundingBox()
  expect(stage && pane).toBeTruthy()
  expect(Math.round(pane!.x - stage!.x)).toBe(16)
  expect(Math.round(stage!.x + stage!.width - (pane!.x + pane!.width))).toBe(16)

  await page.getByTestId('enterprise-detail-tab-devices').click()
  await expect(page).toHaveURL(/tab=devices/)
  await expect(page.getByTestId('enterprise-device')).toHaveCount(2)
  await expect(page.getByTestId('enterprise-device-meta').nth(1)).not.toContainText('203.0.113')
  await page.goto('/agent-portal/users')
  await expect(page).toHaveURL(/\/org-portal\/enterprise/)
})

test('enterprise admin pages keep their text on one line at phone width', async ({ page }) => {
  await setup(page, 'disabled')
  await page.setViewportSize(PHONE)
  await page.goto('/org-portal/enterprise')
  await page.getByTestId('enterprise-credential').first().waitFor()
  await expect(page.getByTestId('enterprise-disabled-notice')).toContainText('企业已停用，机器登录不了')
  await expectNoWrap(page, 'credentials')

  await page.getByTestId('enterprise-credential-reset').first().click()
  await page.getByTestId('enterprise-credential-reset-dialog').waitFor()
  await expectNoWrap(page, 'reset dialog')
  await page.getByRole('button', { name: '重置', exact: true }).click()
  await page.getByTestId('enterprise-secret-result').waitFor()
  await expectNoWrap(page, 'reset result')
  await page.getByTestId('enterprise-secret-close').click()

  await page.getByTestId('enterprise-detail-tab-devices').click()
  await page.getByTestId('enterprise-device').first().waitFor()
  await expectNoWrap(page, 'devices')
  await page.getByTestId('enterprise-detail-tab-seats').click()
  await page.getByTestId('enterprise-seat-log').first().waitFor()
  await expectNoWrap(page, 'seat trail')
})
