import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectDividerGaps, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// The enterprise page puts the organizations on the left and the chosen one on the right; phones show
// the list first and the organization on its own page. Its form dialogs follow the shared header row,
// and on phones no text wraps.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const now = Date.now()
const lab = {
  organization_id: 'org-lab', name: '星辰工作室', seat_cap: 5, member_mode: 'shared', status: 'active', expired: false,
  expires_at: '2030-12-31T15:59:59Z', seats_in_use: 2, listed: 4, registered: 6, chain_cap: 25, created_at: '2026-09-01T00:00:00Z',
}
const bar = { ...lab, organization_id: 'org-bar', name: '蓝海网吧连锁（城东店）', status: 'disabled', seat_cap: 20, seats_in_use: 0, listed: 0, registered: 0, chain_cap: 100, expires_at: null }
const old = { ...lab, organization_id: 'org-old', name: '旧客户', expired: true, expires_at: '2026-09-30T15:59:59Z' }
const bare = { ...lab, organization_id: 'org-bare', name: '新开的网吧', seat_cap: 0, seats_in_use: 0, listed: 0, registered: 0, chain_cap: 0, expires_at: null }

async function setup(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'POST' && path.endsWith('/accounts')) {
      await route.fulfill({ status: 201, json: { end_user_id: 'eu-new', user_name: 'lab_two', password: 'Kp7mWq3xT9va' } })
      return
    }
    if (request.method() !== 'GET') {
      await route.fulfill({ json: { message: 'ok' } })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account', enterprise_enabled: true },
      '/api/v1/license/enterprises': { enterprise_enabled: true, items: [lab, bar, old, bare] },
      '/api/v1/market/orders/items': { items: [
        { item_type: 'SeatPack', item_code: 'Seat:365', amount_minor: 10000, features: [] },
        { item_type: 'SeatPack', item_code: 'Seat:30', amount_minor: 1000, features: [] },
      ] },
      '/api/v1/license/enterprises/org-lab': lab,
      '/api/v1/license/enterprises/org-bar': bar,
      '/api/v1/license/enterprises/org-lab/credentials': { items: [
        { end_user_id: 'eu-account-0001', mode: 'account', name: 'lab_shared_front_desk', created_at: '2026-09-02T00:00:00Z', registered: 3, online: 2 },
        { end_user_id: 'eu-card-00020002', mode: 'onecard', name: '', created_at: '2026-09-03T00:00:00Z', registered: 1, online: 0 },
        { end_user_id: 'eu-dog-0003', mode: 'hardkey', name: 'HK-LAB-0001', created_at: '2026-09-04T00:00:00Z', registered: 2, online: 1 },
      ] },
      '/api/v1/license/enterprises/org-lab/devices': { summary: lab, items: [
        { chain_id: 'c-wait', device_info: '', end_user_id: 'eu-card-00020002', credential_mode: 'onecard', credential_name: '', registered_at: '2026-09-28T02:00:00Z', listed: false, status: 'offline', last_heartbeat_at: null, session_expires_at: null },
        { chain_id: 'c-1', device_info: 'Windows 11 专业版 · 前台电脑', end_user_id: 'eu-account-0001', credential_mode: 'account', credential_name: 'lab_shared_front_desk', registered_at: '2026-09-05T02:00:00Z', listed: true, status: 'online', ip: '203.0.113.7', location: '上海 电信', last_heartbeat_at: new Date(now - 30_000).toISOString(), session_expires_at: new Date(now + 300_000).toISOString() },
        { chain_id: 'c-2', device_info: 'MacBook Pro 14 英寸', end_user_id: 'eu-dog-0003', credential_mode: 'hardkey', credential_name: 'HK-LAB-0001', registered_at: '2026-09-06T02:00:00Z', listed: true, status: 'lost', ip: '198.51.100.2', location: '杭州', last_heartbeat_at: new Date(now - 300_000).toISOString(), session_expires_at: new Date(now + 60_000).toISOString() },
      ] },
      '/api/v1/license/enterprises/org-lab/seat-logs': { total: 2, items: [
        { seat_log_id: 'l-1', outcome: 'pool_full', repeat: 12, occurred_at: '2026-09-28T02:00:00Z', last_at: '2026-09-28T03:10:00Z', chain_id: 'c-1', device_info: 'Windows 11 专业版 · 前台电脑', end_user_id: 'eu-account-0001', credential_mode: 'account', credential_name: 'lab_shared_front_desk' },
        { seat_log_id: 'l-2', outcome: 'granted', repeat: 1, occurred_at: '2026-09-27T02:00:00Z', last_at: '2026-09-27T02:00:00Z', chain_id: null, device_info: '', end_user_id: '', credential_mode: '', credential_name: '' },
      ] },
      '/api/v1/license/enterprises/org-lab/admins': { items: [
        { id: 'a-1', username: 'lab_admin', status: 'enabled', created_at: '2026-09-02T00:00:00Z', last_login_at: null },
        { id: 'a-2', username: 'lab_auditor', status: 'disabled', created_at: '2026-09-03T00:00:00Z', last_login_at: '2026-09-29T00:00:00Z' },
      ] },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function box(locator: Locator) {
  const value = await locator.boundingBox()
  if (!value) throw new Error('element has no box')
  return value
}

async function openDialog(page: Page, trigger: () => Promise<void>) {
  await trigger()
  const dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  return dialog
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

test.beforeEach(async ({ page }) => {
  await setup(page)
})

test('splits the page and lines the two panes up on desktop', async ({ page }) => {
  await page.setViewportSize(DESKTOP)
  await page.goto('/license/enterprises')
  // The first organization opens once the list arrives, which a busy dev server can take a while for.
  await page.getByTestId('enterprise-sidebar-item').first().waitFor()
  await expect(page).toHaveURL(/org=org-lab/)
  await expect(page.getByTestId('enterprise-detail-name')).toHaveText('星辰工作室')

  const sidebar = await box(page.getByTestId('enterprise-sidebar-pane'))
  const detail = await box(page.getByTestId('enterprise-detail'))
  expect(Math.round(sidebar.width)).toBe(280)
  expect(Math.round(detail.x - (sidebar.x + sidebar.width))).toBe(16)
  expect(Math.round(detail.y)).toBe(Math.round(sidebar.y))

  // The search and the status filter share one row; the items run edge to edge under it.
  const search = await box(page.getByTestId('enterprise-search-input'))
  const filter = await box(page.getByTestId('enterprise-status-filter-select'))
  expect(Math.round(search.y)).toBe(Math.round(filter.y))
  expect(Math.round(search.height)).toBe(Math.round(filter.height))
  const item = await box(page.getByTestId('enterprise-sidebar-item').first())
  expect(Math.round(item.x)).toBe(Math.round(search.x))
  expect(Math.round(item.x + item.width)).toBe(Math.round(filter.x + filter.width))
  await expect(page.getByTestId('enterprise-sidebar-item').first()).toHaveAttribute('aria-current', 'true')

  // The header actions sit level with each other: the two seat orders, edit and disable.
  const actions = page.getByTestId('enterprise-detail-actions').locator('button:visible')
  await expect(actions).toHaveCount(4)
  await expectControlRow([actions.nth(0), actions.nth(1), actions.nth(2), actions.nth(3)], 32)
  await expect(page.getByTestId('enterprise-sidebar-meta').nth(3)).toHaveText('未开通')

  for (const tab of ['devices', 'seats', 'admins'] as const) {
    await page.getByTestId(`enterprise-detail-tab-${tab}`).click()
    await expect(page).toHaveURL(new RegExp(`tab=${tab}`))
  }
  await expect(page.getByTestId('enterprise-admin')).toHaveCount(2)
  await page.getByTestId('enterprise-sidebar-item').nth(1).click()
  await expect(page).toHaveURL(/org=org-bar.*tab=admins|tab=admins.*org=org-bar/)
  await expect(page.getByTestId('enterprise-delete')).toBeVisible()
})

test('enterprise form dialogs share the header row on desktop and phone', async ({ page }) => {
  await page.setViewportSize(DESKTOP)
  await page.goto('/license/enterprises')
  await expect(page.getByTestId('enterprise-detail-name')).toHaveText('星辰工作室')

  let dialog = await openDialog(page, () => page.getByTestId('enterprise-create-button').click())
  await expect.poll(() => page.evaluate(() => document.activeElement?.getAttribute('data-testid'))).toBe('enterprise-form-name')
  // A new organization is named only; its seats come with its first renewal.
  await expectHeaderRow(dialog, 'enterprise-form', { bodyEdge: dialog.getByTestId('enterprise-form-name') })
  await expectControlRow([dialog.getByTestId('enterprise-form-name')], 32)
  await expect(dialog.getByTestId('enterprise-form-seats')).toHaveCount(0)
  let footer = dialog.getByTestId('enterprise-form-submit').locator('..')
  await expectControlRow([footer.getByRole('button', { name: '取消' }), dialog.getByTestId('enterprise-form-submit')], 32)
  await expect(dialog.getByTestId('enterprise-form-submit').locator('svg')).toHaveCount(0)
  await expectDividerGaps(dialog.getByTestId('enterprise-form-header'), dialog.getByTestId('enterprise-form-body'), footer)
  await page.keyboard.press('Escape')

  dialog = await openDialog(page, () => page.getByTestId('enterprise-edit').click())
  await expectHeaderRow(dialog, 'enterprise-form', { bodyEdge: dialog.getByTestId('enterprise-form-seats') })
  await expectControlRow([dialog.getByTestId('enterprise-form-name'), dialog.getByTestId('enterprise-form-seats')], 32)
  await expect(dialog.getByTestId('enterprise-form-expires')).toHaveCount(0)
  await page.keyboard.press('Escape')

  dialog = await openDialog(page, () => page.getByTestId('enterprise-credential-new-account').click())
  await expectHeaderRow(dialog, 'enterprise-account', { bodyEdge: dialog.getByTestId('enterprise-account-name') })
  await expectControlRow([dialog.getByTestId('enterprise-account-name')], 32)
  footer = dialog.getByTestId('enterprise-account-submit').locator('..')
  await expectDividerGaps(dialog.getByTestId('enterprise-account-header'), dialog.getByTestId('enterprise-account-body'), footer)
  await page.keyboard.press('Escape')

  await page.getByTestId('enterprise-detail-tab-admins').click()
  dialog = await openDialog(page, () => page.getByTestId('enterprise-admin-new').click())
  await expectHeaderRow(dialog, 'enterprise-admin-create', { bodyEdge: dialog.getByTestId('enterprise-admin-username') })
  await expectControlRow([dialog.getByTestId('enterprise-admin-username')], 32)
  footer = dialog.getByTestId('enterprise-admin-submit').locator('..')
  await expectDividerGaps(dialog.getByTestId('enterprise-admin-create-header'), dialog.getByTestId('enterprise-admin-body'), footer)
  await page.keyboard.press('Escape')

  await page.setViewportSize(PHONE)
  await page.goto('/license/enterprises?org=org-lab')
  await expect(page.getByTestId('enterprise-detail-name')).toHaveText('星辰工作室')
  dialog = await openDialog(page, () => page.getByTestId('enterprise-mobile-edit').click())
  await expect(dialog.getByTestId('enterprise-form-description')).toBeHidden()
  await expectHeaderRow(dialog, 'enterprise-form', { phone: true, bodyEdge: dialog.getByTestId('enterprise-form-seats') })
  await expectControlRow([dialog.getByTestId('enterprise-form-name')], 36)
  await expectControlRow([dialog.getByTestId('enterprise-form-seats')], 36)
  await expectNoWrappedText(dialog)
})

test('opens a seat order for the organization from its header on desktop and phone', async ({ page }) => {
  await page.setViewportSize(DESKTOP)
  await page.goto('/license/enterprises?org=org-lab')
  await expect(page.getByTestId('enterprise-detail-name')).toHaveText('星辰工作室')

  let dialog = await openDialog(page, () => page.getByTestId('enterprise-renew').click())
  await expect(dialog.getByTestId('order-create-buyer-org')).toHaveAttribute('aria-checked', 'true')
  await expect(dialog.getByTestId('order-create-org')).toContainText('星辰工作室 · 5 席')
  await expect(dialog.getByTestId('order-create-seats')).toHaveValue('5')
  await expectHeaderRow(dialog, 'order-create', { bodyEdge: dialog.getByTestId('order-create-body') })
  await expectControlRow([dialog.getByTestId('order-create-app'), dialog.getByTestId('order-create-buyer')], 32)
  await expectControlRow([dialog.getByTestId('order-create-seat-action'), dialog.getByTestId('order-create-seats')], 32)
  await dialog.getByTestId('order-create-item').click()
  await page.getByRole('option', { name: /365 天/ }).click()
  await expect(dialog.getByTestId('order-create-seat-quote')).toContainText('¥100.00 × 5 席')
  // The amount sits flush with the right edge of the fields above it.
  const quote = await box(dialog.getByTestId('order-create-seat-quote'))
  const seats = await box(dialog.getByTestId('order-create-seats'))
  expect(Math.round(quote.x + quote.width)).toBe(Math.round(seats.x + seats.width))
  await page.keyboard.press('Escape')

  await page.setViewportSize(PHONE)
  await page.goto('/license/enterprises?org=org-lab')
  await expect(page.getByTestId('enterprise-detail-name')).toHaveText('星辰工作室')
  await expect(page.getByTestId('enterprise-renew')).toBeHidden()
  await page.getByTestId('enterprise-mobile-menu').click()
  dialog = await openDialog(page, () => page.getByTestId('enterprise-mobile-add-seats').click())
  await expect(dialog.getByTestId('order-create-seat-action-add')).toHaveAttribute('aria-checked', 'true')
  await dialog.getByTestId('order-create-item').click()
  await page.getByRole('option', { name: /30 天/ }).click()
  await dialog.getByTestId('order-create-seats').fill('120')
  await expect(dialog.getByTestId('order-create-seat-quote')).toContainText('× 剩余')
  await expectControlRow([dialog.getByTestId('order-create-seats')], 36)
  await expectNoWrappedText(dialog)
})

test('phones show the list first and keep every line of text on one line', async ({ page }) => {
  await page.setViewportSize(PHONE)
  await page.goto('/license/enterprises')
  await page.getByTestId('enterprise-sidebar-item').first().waitFor()
  await expect(page.getByTestId('enterprise-detail')).toHaveCount(0)
  await expectNoWrap(page, 'list')

  await page.getByTestId('enterprise-sidebar-item').first().click()
  await expect(page).toHaveURL(/org=org-lab/)
  await expect(page.getByTestId('enterprise-sidebar-pane')).toHaveCount(0)
  await page.getByTestId('enterprise-credential').first().waitFor()
  await expectNoWrap(page, 'credentials')

  await page.getByTestId('enterprise-credential-new-account').click()
  await page.getByTestId('enterprise-account-dialog').waitFor()
  await expectNoWrap(page, 'new account dialog')
  await page.getByTestId('enterprise-account-name').fill('lab_two')
  await page.getByTestId('enterprise-account-submit').click()
  await page.getByTestId('enterprise-secret-result').waitFor()
  await expectNoWrap(page, 'new account result')
  await page.getByTestId('enterprise-secret-close').click()

  await page.getByTestId('enterprise-credential-new-dog').click()
  await page.getByTestId('end-user-dog-enroll-dialog').waitFor()
  await expectNoWrap(page, 'dog enrollment dialog')
  await page.keyboard.press('Escape')

  for (const action of ['reset', 'erase'] as const) {
    await page.getByTestId(`enterprise-credential-${action}`).first().click()
    await page.getByTestId(`enterprise-credential-${action}-dialog`).waitFor()
    await expectNoWrap(page, `credential ${action} dialog`)
    await page.keyboard.press('Escape')
  }

  await page.getByTestId('enterprise-detail-tab-devices').click()
  await page.getByTestId('enterprise-device').first().waitFor()
  await expectNoWrap(page, 'devices')
  await page.getByTestId('enterprise-device-ungrant').first().click()
  await page.getByTestId('enterprise-device-ungrant-dialog').waitFor()
  await expectNoWrap(page, 'ungrant dialog')
  await page.keyboard.press('Escape')
  await page.getByTestId('enterprise-device-drop').first().click()
  await page.getByTestId('enterprise-device-drop-dialog').waitFor()
  await expectNoWrap(page, 'drop dialog')
  await page.keyboard.press('Escape')

  await page.getByTestId('enterprise-detail-tab-seats').click()
  await page.getByTestId('enterprise-seat-log').first().waitFor()
  await expectNoWrap(page, 'seat trail')

  await page.getByTestId('enterprise-detail-tab-admins').click()
  await page.getByTestId('enterprise-admin').first().waitFor()
  await expectNoWrap(page, 'admins')
  for (const action of ['reset', 'disable', 'delete'] as const) {
    await page.getByTestId(`enterprise-admin-${action}`).first().click()
    await page.getByTestId('enterprise-admin-action-dialog').waitFor()
    await expectNoWrap(page, `admin ${action} dialog`)
    await page.keyboard.press('Escape')
  }

  await page.getByTestId('enterprise-mobile-disable').click()
  await page.getByTestId('enterprise-disable-dialog').waitFor()
  await expectNoWrap(page, 'disable dialog')
  await page.keyboard.press('Escape')

  await page.getByTestId('enterprise-detail-back').click()
  await expect(page).not.toHaveURL(/org=/)
  await page.getByTestId('enterprise-sidebar-item').nth(1).click()
  await page.getByTestId('enterprise-mobile-delete').click()
  await page.getByTestId('enterprise-delete-dialog').waitFor()
  await expectNoWrap(page, 'delete dialog')
})
