import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { cardBatchFixture } from './helpers/card-batch-fixtures'
import { endUserFixture } from './helpers/end-user-fixtures'

// The user detail dialog keeps its identity and tab in the list URL: back closes it, a refresh or a
// copied link opens it again, and pages it links to lead back to it.
const account = endUserFixture({ id: 'e2e-user', user_name: 'E2E Url User' })
const other = endUserFixture({ id: 'e2e-other', user_name: 'E2E Other User' })
const profile = { ...account, organization_id: null, has_password: true, contact_verified_at: null, level_points: 0, promo_opt_out: false, hold: null, active_edition_name: null }
const batch = cardBatchFixture({ id: 'e2e-batch', order_no: 'ORD-E2E-URL-0001' })

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account' },
      '/api/v1/license/users': { items: [account, other], total: 2 },
      '/api/v1/license/users/e2e-user': profile,
      '/api/v1/license/users/e2e-user/redemptions': { items: [
        { id: 'r1', purchase_id: 'e2e-batch', kind: 'trial', redeemed_at: '2026-09-10T00:00:00Z', order_no: 'ORD-E2E-URL-0001', item_type: 'TIME', item_code: 'Days', source: 'trial_issue', grant: { kind: 'time', tier: 'Days', minutes: 1440, permanent: false, coins: 0 } },
      ] },
      '/api/v1/license/users/e2e-user/devices': {
        items: [
          {
            chain_id: 'c1', device_id: 'dev-1', device_info: 'Windows PC', bound_at: '2026-09-01T00:00:00Z', expires_at: '2026-12-30T00:00:00Z', status: 'online',
            ip: '1.2.3.4', location: '上海', carrier: '', last_heartbeat_at: '2026-09-27T00:00:00Z', session_expires_at: '2026-09-27T00:06:00Z',
          },
        ],
        summary: { bound: 1, quota: 1, free_used: 0, free_quota: 2, next_free_at: null },
      },
      '/api/v1/license/cards/e2e-batch': batch,
      '/api/v1/license/cards/e2e-batch/cards': { items: [
        {
          id: 'card-1', index: 1, state: 'redeemed', expires_at: '2026-12-27T00:00:00Z', redeemed_at: '2026-09-10T00:00:00Z', revoked_at: null,
          redeemed_by: { id: 'e2e-user', mode: 'account', user_name: 'E2E Url User', email_masked: '', phone_masked: '', dog_serial: null },
        },
      ] },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

function detailDialog(page: Page) {
  return page.getByTestId('end-user-detail-dialog')
}

async function expectOpenOn(page: Page, tab: string) {
  await expect(detailDialog(page)).toBeVisible()
  await expect(detailDialog(page).getByTestId('end-user-detail-name')).toHaveText('E2E Url User')
  await expect(detailDialog(page).getByTestId(`end-user-detail-tab-${tab}`)).toHaveAttribute('aria-selected', 'true')
}

test.beforeEach(async ({ page }) => {
  await mockApi(page)
})

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test(`opens from the list over its filters and closes on browser back at ${viewport.width}px`, async ({ page }) => {
    await page.setViewportSize(viewport)
    await page.goto('/license/users')
    await page.getByTestId('end-user-search-input').fill('E2E')
    await expect(page.getByTestId('end-user-row')).toHaveCount(2)

    await page.getByTestId('end-user-row').first().click()
    await expect(page).toHaveURL(/\/license\/users\?user=e2e-user&tab=profile$/)
    await expectOpenOn(page, 'profile')

    await detailDialog(page).getByTestId('end-user-detail-tab-devices').click()
    await expect(page).toHaveURL(/\/license\/users\?user=e2e-user&tab=devices$/)
    await expect(detailDialog(page).getByTestId('end-user-device')).toHaveCount(1)

    // Tabs replace the entry, so one back closes the dialog and leaves the list as it was.
    await page.goBack()
    await expect(page).toHaveURL(/\/license\/users$/)
    await expect(detailDialog(page)).toHaveCount(0)
    await expect(page.getByTestId('end-user-search-input')).toHaveValue('E2E')
    await expect(page.getByTestId('end-user-row')).toHaveCount(2)

    // Forward reopens it where it was.
    await page.goForward()
    await expectOpenOn(page, 'devices')

    // Closing from the dialog steps back too, so back afterwards does not reopen it.
    await detailDialog(page).getByTestId('end-user-detail-close').click()
    await expect(page).toHaveURL(/\/license\/users$/)
    await expect(detailDialog(page)).toHaveCount(0)
    await expect(page.getByTestId('end-user-search-input')).toHaveValue('E2E')

    // Escape closes it the same way.
    await page.getByTestId('end-user-row').first().click()
    await expectOpenOn(page, 'profile')
    await page.keyboard.press('Escape')
    await expect(page).toHaveURL(/\/license\/users$/)
    await expect(detailDialog(page)).toHaveCount(0)
  })

  test(`opens a copied link on its tab, survives a refresh and closes in place at ${viewport.width}px`, async ({ page }) => {
    await page.setViewportSize(viewport)
    await page.goto('/license/users?user=e2e-user&tab=devices')
    await expectOpenOn(page, 'devices')
    await expect(detailDialog(page).getByTestId('end-user-device')).toHaveCount(1)
    await expect(page.getByTestId('end-user-row')).toHaveCount(2)

    await page.reload()
    await expectOpenOn(page, 'devices')

    // Nothing before it in the history belongs to the list, so closing drops it from the address.
    await detailDialog(page).getByTestId('end-user-detail-close').click()
    await expect(page).toHaveURL(/\/license\/users$/)
    await expect(detailDialog(page)).toHaveCount(0)
    await expect(page.getByTestId('end-user-row')).toHaveCount(2)
  })
}

test('leaves for the batch dialog from a redemption and comes back to the user dialog', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/license/users')
  await page.getByTestId('end-user-row').first().click()
  await detailDialog(page).getByTestId('end-user-detail-tab-redemptions').click()
  await detailDialog(page).getByTestId('end-user-redemption').click()

  await expect(page).toHaveURL(/\/license\/cards\?batch=e2e-batch$/)
  await expect(detailDialog(page)).toHaveCount(0)
  await expect(page.getByTestId('card-batch-detail-dialog').getByTestId('card-batch-detail-order-no')).toHaveText('ORD-E2E-URL-0001')

  await page.goBack()
  await expectOpenOn(page, 'redemptions')
  await expect(detailDialog(page).getByTestId('end-user-redemption')).toHaveCount(1)

  // Its redeemer opens the user dialog over the user list, and closing it keeps back on the batch dialog.
  await page.goForward()
  await page.getByTestId('card-batch-card-redeemer-link').click()
  await expect(page).toHaveURL(/\/license\/users\?user=e2e-user$/)
  await expectOpenOn(page, 'profile')
  await detailDialog(page).getByTestId('end-user-detail-close').click()
  await expect(page).toHaveURL(/\/license\/users$/)
  await page.goBack()
  await expect(page).toHaveURL(/\/license\/cards\?batch=e2e-batch$/)
  await expect(page.getByTestId('card-batch-detail-dialog')).toBeVisible()
})
