import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { cardBatchFixture } from './helpers/card-batch-fixtures'
import { endUserFixture } from './helpers/end-user-fixtures'

// The batch dialog keeps the batch, its card filter and its card page in the card list URL: back
// closes it, a refresh or a copied link opens it again where it was, and the user dialog it links to
// leads back to it.
const batch = cardBatchFixture({ id: 'e2e-batch', order_no: 'ORD-E2E-URL-0001', counts: { total: 120, unused: 118, redeemed: 1, revoked: 1 } })
const other = cardBatchFixture({ id: 'e2e-other', order_no: 'ORD-E2E-OTHER-0001' })
const redeemer = { id: 'e2e-user', mode: 'account', user_name: 'E2E Url User', email_masked: '', phone_masked: '', dog_serial: null }
const cards = Array.from({ length: 120 }, (_, index) => ({
  id: `card-${index + 1}`,
  index: index + 1,
  state: index === 1 ? 'redeemed' : index === 2 ? 'revoked' : 'unused',
  expires_at: '2026-12-27T00:00:00Z',
  redeemed_at: index === 1 ? '2026-09-28T08:00:00Z' : null,
  revoked_at: index === 2 ? '2026-09-28T09:00:00Z' : null,
  redeemed_by: index === 1 ? redeemer : null,
}))
// The second page of unused cards starts at the fifty-first unused one.
const secondUnusedPageStart = `#${cards.filter(card => card.state === 'unused')[50]!.index}`

const account = endUserFixture({ id: 'e2e-user', user_name: 'E2E Url User' })
const profile = { ...account, organization_id: null, has_password: true, contact_verified_at: null, level_points: 0, promo_opt_out: false, hold: null, active_edition_name: null }

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const url = new URL(route.request().url())
    const path = url.pathname
    if (path === '/api/v1/license/cards/e2e-batch/cards') {
      const state = url.searchParams.get('state')
      await route.fulfill({ json: { items: cards.filter(card => !state || card.state === state) } })
      return
    }
    if (path === '/api/v1/license/cards/lookup') {
      await route.fulfill({ json: { card: cards[1], batch } })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account' },
      '/api/v1/license/cards': { items: [batch, other], total: 2 },
      '/api/v1/license/cards/allowance': { live: 3, cards: 2, gifts: 1, cap: 200, remaining: 197, grant_kind: 'time', redeem_ttl_days: 7 },
      '/api/v1/license/cards/e2e-batch': batch,
      '/api/v1/license/users': { items: [account], total: 1 },
      '/api/v1/license/users/e2e-user': profile,
      '/api/v1/license/users/e2e-user/redemptions': { items: [
        { id: 'r1', purchase_id: 'e2e-batch', kind: 'paid', redeemed_at: '2026-09-28T08:00:00Z', order_no: 'ORD-E2E-URL-0001', item_type: 'TIME', item_code: 'Mont', source: 'shop', grant: { kind: 'time', tier: 'Mont', minutes: 43200, permanent: false, coins: 0 } },
      ] },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

function batchDialog(page: Page) {
  return page.getByTestId('card-batch-detail-dialog')
}

function userDialog(page: Page) {
  return page.getByTestId('end-user-detail-dialog')
}

// Desktop filters with the state tabs, phones with the select above the card list.
async function filterCards(page: Page, state: string, label: string) {
  if ((page.viewportSize()?.width ?? 0) >= 640) {
    await batchDialog(page).getByTestId(`card-batch-state-filter-${state}`).click()
  } else {
    await batchDialog(page).getByTestId('card-batch-state-filter-select').click()
    await page.getByRole('option', { name: label }).click()
  }
}

async function expectBatchOn(page: Page, state: string, firstIndex: string) {
  await expect(batchDialog(page)).toBeVisible()
  await expect(batchDialog(page).getByTestId('card-batch-detail-order-no')).toHaveText('ORD-E2E-URL-0001')
  if ((page.viewportSize()?.width ?? 0) >= 640) {
    await expect(batchDialog(page).getByTestId(`card-batch-state-filter-${state}`)).toHaveAttribute('aria-selected', 'true')
  }
  await expect(batchDialog(page).getByTestId('card-batch-card-index').first()).toHaveText(firstIndex)
}

test.beforeEach(async ({ page }) => {
  await mockApi(page)
})

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test(`opens from the list over its filters, keeps the card filter and page, and closes on back at ${viewport.width}px`, async ({ page }) => {
    await page.setViewportSize(viewport)
    await page.goto('/license/cards')
    await page.getByTestId('card-batch-search-input').fill('ORD')
    await expect(page.getByTestId('card-batch-row')).toHaveCount(2)

    await page.getByTestId('card-batch-row').first().click()
    await expect(page).toHaveURL(/\/license\/cards\?batch=e2e-batch$/)
    await expectBatchOn(page, 'all', '#1')

    // The filter and the page replace the entry, so one back still closes the dialog.
    await filterCards(page, 'unused', '尚未兑换')
    await expect(page).toHaveURL(/\/license\/cards\?batch=e2e-batch&batch_state=unused$/)
    await batchDialog(page).getByTestId('card-batch-card-next').click()
    await expect(page).toHaveURL(/\/license\/cards\?batch=e2e-batch&batch_state=unused&batch_page=2$/)
    await expectBatchOn(page, 'unused', secondUnusedPageStart)

    await page.goBack()
    await expect(page).toHaveURL(/\/license\/cards$/)
    await expect(batchDialog(page)).toHaveCount(0)
    await expect(page.getByTestId('card-batch-search-input')).toHaveValue('ORD')
    await expect(page.getByTestId('card-batch-row')).toHaveCount(2)

    // Forward reopens it on the same filter and page.
    await page.goForward()
    await expectBatchOn(page, 'unused', secondUnusedPageStart)

    // Closing from the dialog steps back too; Escape closes it the same way.
    await batchDialog(page).getByTestId('card-batch-detail-close').click()
    await expect(page).toHaveURL(/\/license\/cards$/)
    await expect(batchDialog(page)).toHaveCount(0)
    await page.getByTestId('card-batch-row').first().click()
    await expectBatchOn(page, 'all', '#1')
    await page.keyboard.press('Escape')
    await expect(page).toHaveURL(/\/license\/cards$/)
    await expect(batchDialog(page)).toHaveCount(0)
    await expect(page.getByTestId('card-batch-search-input')).toHaveValue('ORD')
  })

  test(`opens a copied link on its filter and page, survives a refresh and closes in place at ${viewport.width}px`, async ({ page }) => {
    await page.setViewportSize(viewport)
    await page.goto('/license/cards?batch=e2e-batch&batch_state=unused&batch_page=2')
    await expectBatchOn(page, 'unused', secondUnusedPageStart)
    await expect(page.getByTestId('card-batch-row')).toHaveCount(2)

    await page.reload()
    await expectBatchOn(page, 'unused', secondUnusedPageStart)

    // Nothing before it in the history belongs to the list, so closing drops it from the address.
    await batchDialog(page).getByTestId('card-batch-detail-close').click()
    await expect(page).toHaveURL(/\/license\/cards$/)
    await expect(batchDialog(page)).toHaveCount(0)
    await expect(page.getByTestId('card-batch-row')).toHaveCount(2)
  })
}

test('walks from the user dialog to the batch dialog and back without stacking them', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/license/users')
  await page.getByTestId('end-user-row').first().click()
  await userDialog(page).getByTestId('end-user-detail-tab-redemptions').click()
  await expect(page).toHaveURL(/\/license\/users\?user=e2e-user&tab=redemptions$/)

  // The redemption leaves the user list for the card list, with only the batch dialog open.
  await userDialog(page).getByTestId('end-user-redemption').click()
  await expect(page).toHaveURL(/\/license\/cards\?batch=e2e-batch$/)
  await expectBatchOn(page, 'all', '#1')
  await expect(userDialog(page)).toHaveCount(0)
  await filterCards(page, 'redeemed', '已经兑换')
  await expect(page).toHaveURL(/\/license\/cards\?batch=e2e-batch&batch_state=redeemed$/)

  // Its redeemer leaves the card list for the user list, with only the user dialog open.
  await batchDialog(page).getByTestId('card-batch-card-redeemer-link').click()
  await expect(page).toHaveURL(/\/license\/users\?user=e2e-user$/)
  await expect(userDialog(page).getByTestId('end-user-detail-name')).toHaveText('E2E Url User')
  await expect(batchDialog(page)).toHaveCount(0)

  // Back returns to each dialog as it was left.
  await page.goBack()
  await expectBatchOn(page, 'redeemed', '#2')
  await expect(userDialog(page)).toHaveCount(0)
  await page.goBack()
  await expect(page).toHaveURL(/\/license\/users\?user=e2e-user&tab=redemptions$/)
  await expect(userDialog(page).getByTestId('end-user-detail-tab-redemptions')).toHaveAttribute('aria-selected', 'true')
  await expect(batchDialog(page)).toHaveCount(0)
  await page.goBack()
  await expect(page).toHaveURL(/\/license\/users$/)
  await expect(userDialog(page)).toHaveCount(0)
})

test('opens the batch of a looked-up card in the dialog', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/license/cards')
  await page.getByTestId('card-batch-lookup-button').click()
  await page.getByTestId('card-lookup-code').fill('aaaaa-bbbbb-ccccc-ddddd')
  await page.getByTestId('card-lookup-submit').click()
  await page.getByTestId('card-lookup-open-batch').click()

  await expect(page).toHaveURL(/\/license\/cards\?batch=e2e-batch$/)
  await expectBatchOn(page, 'all', '#1')
  await expect(page.getByTestId('card-lookup-dialog')).toHaveCount(0)
  // Keyboard focus sits in the batch dialog, so Escape closes it.
  await page.waitForTimeout(400)
  await page.keyboard.press('Escape')
  await expect(page).toHaveURL(/\/license\/cards$/)
  await expect(batchDialog(page)).toHaveCount(0)
})
