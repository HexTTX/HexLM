import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectDividerGaps, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// A per-user organization trades the shared credentials and machine list for its members and its
// identity source. Member rows keep their buttons on one right edge, the copy rows of the identity
// source do the same, the member mode sits in the new organization form under the name, and on
// phones nothing wraps.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const now = Date.now()
const office = {
  organization_id: 'org-office', name: '星河设计', seat_cap: 10, member_mode: 'per_user', status: 'active', expired: false,
  expires_at: '2030-12-31T15:59:59Z', seats_in_use: 1, listed: 2, registered: 3, chain_cap: 50, created_at: '2026-09-01T00:00:00Z',
}
const members = [
  { end_user_id: 'eu-zhou-000001', source: 'idp', name: '周晓雯', status: 'active', joined_at: '2026-09-05T02:00:00Z', online: 2, last_seen_at: new Date(now - 180_000).toISOString() },
  { end_user_id: 'eu-zhao-000002', source: 'account', name: 'xinghe_zhao', status: 'active', joined_at: '2026-09-06T02:00:00Z', online: 0, last_seen_at: null },
  { end_user_id: 'eu-chen-000003', source: 'idp', name: '陈立行', status: 'stopped', joined_at: '2026-09-07T02:00:00Z', online: 0, last_seen_at: '2026-09-30T02:00:00Z' },
]
const provider = {
  provider_id: 'opKxvP2qTk94xRC5', kind: 'oidc', issuer_url: 'https://sso.xinghe-design.example/realms/staff', client_id: 'hexlm-console',
  authorization_endpoint: 'https://sso.xinghe-design.example/realms/staff/protocol/openid-connect/auth',
  callback_url: 'https://hexlm.example/api/oauth/callback/opKxvP2qTk94xRC5', updated_at: '2026-10-07T04:20:00Z',
}

async function setup(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() !== 'GET') {
      await route.fulfill({ json: { message: 'ok' } })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account', enterprise_enabled: true },
      '/api/v1/license/enterprises': { enterprise_enabled: true, items: [office] },
      '/api/v1/license/enterprises/org-office': office,
      '/api/v1/license/enterprises/org-office/members': { items: members },
      '/api/v1/license/enterprises/org-office/provider': { provider },
      '/api/v1/license/enterprises/org-office/seat-logs': { total: 1, items: [
        { seat_log_id: 'l-1', outcome: 'unassigned', repeat: 3, occurred_at: '2026-10-06T02:00:00Z', last_at: '2026-10-06T03:00:00Z', chain_id: 'c-1', device_info: 'Windows 11 专业版', end_user_id: 'eu-chen-000003', credential_mode: 'oauthid', credential_name: '陈立行' },
      ] },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function boxesOf(locator: Locator) {
  return locator.evaluateAll(elements => elements.map(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, height: r.height }
  }))
}

const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(0.5)

async function open(page: Page, size: { width: number; height: number }, tab = '') {
  await setup(page)
  await page.setViewportSize(size)
  await page.goto(`/license/enterprises?org=org-office${tab ? `&tab=${tab}` : ''}`)
  await expect(page.getByTestId('enterprise-detail-name')).toHaveText('星河设计')
}

for (const size of [DESKTOP, PHONE]) {
  const phone = size === PHONE
  test(`member rows keep their buttons on one edge at ${size.width}px`, async ({ page }) => {
    await open(page, size)
    await expect(page.getByTestId('enterprise-detail-tab-members')).toHaveAttribute('data-state', 'active')
    await expect(page.locator('[data-testid^="enterprise-detail-tab-"]')).toHaveText(['成员名单', '身份来源', '席位记录', '管理账号'])
    const rows = page.getByTestId('enterprise-member')
    await expect(rows).toHaveCount(3)

    // The last button of every row ends on one edge, centered on its row.
    const rowBoxes = await boxesOf(rows)
    const last = await rows.evaluateAll(elements => elements.map(element => {
      const r = [...element.querySelectorAll('button')].pop()!.getBoundingClientRect()
      return { right: r.right, top: r.top, height: r.height }
    }))
    rowBoxes.forEach((row, index) => {
      near(last[index]!.right, last[0]!.right)
      expect(Math.abs(last[index]!.top + last[index]!.height / 2 - (row.top + row.height / 2))).toBeLessThanOrEqual(1)
    })
    const names = await boxesOf(page.getByTestId('enterprise-member-name'))
    for (const name of names) near(name.left, names[0]!.left)
    if (phone) {
      await expect(page.getByTestId('enterprise-member-source').first()).toBeHidden()
      await expectNoWrappedText(page.getByTestId('enterprise-detail'))
      const clipped = await page.getByTestId('enterprise-detail').locator('.truncate').evaluateAll(elements =>
        elements.filter(element => (element as HTMLElement).offsetParent && element.scrollWidth > element.clientWidth).map(element => element.textContent))
      expect(clipped).toEqual([])
    } else {
      await expect(page.getByTestId('enterprise-member-source').first()).toHaveText('企业 IdP')
    }
  })

  test(`the identity source lines its copy rows up at ${size.width}px`, async ({ page }) => {
    await open(page, size, 'provider')
    const view = page.getByTestId('enterprise-provider-view')
    await expect(view).toBeVisible()
    const rows = page.locator('[data-testid^="enterprise-provider-copy-"]')
    await expect(rows).toHaveCount(3)
    const buttons = await rows.evaluateAll(elements => elements.map(element => element.querySelector('button')!.getBoundingClientRect().right))
    for (const right of buttons) near(right, buttons[0]!)
    const viewActions = await boxesOf(view.locator('button'))
    near(viewActions[viewActions.length - 1]!.right, buttons[0]!)
    await expect(page.getByTestId('enterprise-provider-issuer-value')).toHaveText(provider.issuer_url)
    if (phone) await expectNoWrappedText(page.getByTestId('enterprise-detail'))
  })
}

test('the seat trail names the member first and calls a refusal stopped', async ({ page }) => {
  await open(page, DESKTOP, 'seats')
  await expect(page.getByTestId('enterprise-seat-log-machine')).toHaveText('陈立行 · Windows 11 专业版')
  await expect(page.getByTestId('enterprise-seat-log-outcome')).toHaveText('已停用')
  await expect(page.getByTestId('enterprise-seat-outcome-unassigned')).toHaveText('已停用')
})

for (const size of [DESKTOP, PHONE]) {
  const phone = size === PHONE
  test(`the new organization form puts the member mode under the name at ${size.width}px`, async ({ page }) => {
    await open(page, size)
    await page.getByRole('button', { name: '新建企业' }).filter({ visible: true }).first().click()
    const dialog = page.getByRole('dialog')
    await waitForDialogSettled(dialog)
    await expectHeaderRow(dialog, 'enterprise-form', phone ? { phone: true, bodyEdge: dialog.getByTestId('enterprise-form-name') } : { bodyEdge: dialog.getByTestId('enterprise-form-name') })
    const name = (await boxesOf(dialog.getByTestId('enterprise-form-name')))[0]!
    const [shared, perUser] = await boxesOf(dialog.locator('[data-testid^="enterprise-form-mode-"]'))
    near(shared!.left, name.left)
    near(perUser!.right, name.right)
    await expectControlRow([dialog.getByTestId('enterprise-form-mode-shared'), dialog.getByTestId('enterprise-form-mode-per_user')], phone ? 36 : 32)
    if (phone) {
      await expectNoWrappedText(dialog)
    } else {
      const footer = dialog.getByTestId('enterprise-form-submit').locator('..')
      await expectDividerGaps(dialog.getByTestId('enterprise-form-header'), dialog.getByTestId('enterprise-form-body'), footer)
    }
  })
}
