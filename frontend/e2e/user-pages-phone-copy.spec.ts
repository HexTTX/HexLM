import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { endUserFixture } from './helpers/end-user-fixtures'

// On phones every user profile page and dialog keeps its text on one line; long desktop wording gets a
// shorter phone version instead of wrapping.
const account = endUserFixture({ id: 'u-account-0001-2222-3333-444455556666', user_name: 'alpha_player', email_masked: 'a***@example.com', level: 3, entitlement: { coin_balance: 120 } })
const dog = endUserFixture({ id: 'u-dog', mode: 'hardkey', user_name: null, email_masked: '', dog_serial: 'DOG-7F3A-0001', held: true, state: 'expired', last_seen_at: null, entitlement: { expires_at: null, active_tier: '' } })
const profile = { ...account, organization_id: null, has_password: true, contact_verified_at: null, level_points: 120, promo_opt_out: false, hold: null, active_edition_name: '专业版' }
const dogProfile = { ...dog, dog_id: `46df47${'0'.repeat(54)}9fdd`, dog_key_ver: 'sm2', organization_id: null, has_password: false, contact_verified_at: null, level_points: 0, promo_opt_out: false, hold: null, active_edition_name: null }
const keys = [{ issuer: 'wechat' as const, bound_at: '2026-10-01T02:00:00Z' }, { issuer: 'qq' as const, bound_at: '2026-10-03T02:00:00Z' }]
const scanned = endUserFixture({ id: 'u-scan', mode: 'oauthid', user_name: null, email_masked: '', oauth_bindings: keys })
const scannedOnce = endUserFixture({ id: 'u-scan-once', mode: 'oauthid', user_name: null, email_masked: '', oauth_bindings: [keys[0]!] })
let listItems: unknown[] = [account, dog, scanned, scannedOnce]

async function setup(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path === '/api/v1/license/users/u-missing') {
      await route.fulfill({ status: 404, json: { error: 'not found' } })
      return
    }
    if (request.method() === 'DELETE') {
      await route.fulfill({ status: 409, json: { error: '这个用户还有未到期的处置，先解除或等到期后再注销' } })
      return
    }
    if (request.method() === 'POST') {
      const created = { ...profile, id: 'u-new', user_name: 'bravo' }
      await route.fulfill({ status: path === '/api/v1/license/users' ? 201 : 200, json: path === '/api/v1/license/users' ? created : { message: 'ok' } })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account' },
      '/api/v1/license/users': { items: listItems, total: listItems.length },
      [`/api/v1/license/users/${account.id}`]: profile,
      [`/api/v1/license/users/${dog.id}`]: dogProfile,
      [`/api/v1/license/users/${account.id}/redemptions`]: { items: [
        { id: 'r1', purchase_id: 'o1', kind: 'trial', redeemed_at: '2026-09-10T00:00:00Z', order_no: 'ORD20260910TRIAL01', item_type: 'TIME', item_code: 'Days', source: 'trial_issue', grant: { kind: 'time', tier: 'Days', minutes: 1440, permanent: false, coins: 0 } },
      ] },
      [`/api/v1/license/users/${account.id}/enforcements`]: { items: [
        { record_id: 'e3', action: 'restrict_device', triggered_by_tag: 'protocol_anomaly', occurred_at: '2026-09-30T01:00:00Z', expires_at: '2026-10-01T01:00:00Z', status: 'active', released_at: null },
        { record_id: 'e2', action: 'restrict_device', triggered_by_tag: 'card_revoke', occurred_at: '2026-09-20T01:00:00Z', expires_at: null, status: 'active', released_at: null },
        { record_id: 'e1', action: 'hold', triggered_by_tag: 'manual_hold', occurred_at: '2026-09-11T00:00:00Z', expires_at: null, status: 'released', released_at: '2026-09-12T00:00:00Z' },
      ] },
      [`/api/v1/license/users/${account.id}/level`]: {
        enabled: true, level: 3, points: 1280, next_gap: 670, held_until: '2099-11-04T12:00:00Z',
        trials: [{ edition_name: '专业版', ends_at: '2099-10-12T12:00:00Z' }, { edition_name: '旗舰版', ends_at: '2026-09-01T12:00:00Z' }],
        ledger: [
          { day: '2026-10-05T12:00:00Z', earned: 112, deducted: 0, balance: 1280, level: 3 },
          { day: '2026-10-03T12:00:00Z', earned: 0, deducted: 128, balance: 1166, level: 3 },
        ],
      },
      [`/api/v1/license/users/${account.id}/devices`]: {
        items: [
          {
            chain_id: 'c1', device_id: 'dev-1', device_info: 'Windows 11 专业版 · HexClient 3.2', bound_at: '2026-09-01T08:30:00Z', expires_at: '2027-03-01T08:30:00Z', status: 'online',
            ip: '1.2.3.4', location: '上海 电信', carrier: '', last_heartbeat_at: new Date().toISOString(), session_expires_at: new Date(Date.now() + 360000).toISOString(),
          },
          {
            chain_id: 'c2', device_id: 'dev-2', device_info: '', bound_at: '2026-09-12T08:30:00Z', expires_at: '2026-12-12T08:30:00Z', status: 'lost',
            ip: '5.6.7.8', location: '', carrier: '', last_heartbeat_at: '2026-09-20T00:00:00Z', session_expires_at: '2026-09-20T00:06:00Z',
          },
          {
            chain_id: 'c3', device_id: 'dev-3', device_info: 'MacBook Pro 14 英寸 · HexClient 3.2', bound_at: '2026-09-25T08:30:00Z', expires_at: '2026-12-25T08:30:00Z', status: 'offline',
            ip: '', location: '', carrier: '', last_heartbeat_at: null, session_expires_at: null,
          },
        ],
        summary: { bound: 3, quota: 3, free_used: 12, free_quota: 12, next_free_at: '2026-12-08T00:00:00Z' },
      },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
  await page.setViewportSize({ width: 390, height: 844 })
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

async function rowAction(page: Page, index: number, action: string) {
  await page.getByTestId('end-user-row').nth(index).getByTestId('end-user-action-trigger').click()
  await page.getByTestId(`end-user-action-${action}`).click()
}

test('keeps user profile text on one line at phone width', async ({ page }) => {
  await setup(page)
  await page.goto('/license/users')
  await page.getByTestId('end-user-row').first().waitFor()
  await expectNoWrap(page, 'list')

  await page.getByTestId('end-user-mobile-create-button').click()
  await page.getByTestId('end-user-create-dialog').waitFor()
  await expectNoWrap(page, 'create dialog')
  await page.getByTestId('end-user-create-name').fill('bravo')
  await page.getByTestId('end-user-create-submit').click()
  await page.getByTestId('end-user-create-result').waitFor()
  await expectNoWrap(page, 'create result')
  await page.getByRole('button', { name: '我已保存，关闭' }).click()

  await page.getByTestId('end-user-mobile-dog-enroll-button').click()
  await page.getByTestId('end-user-dog-enroll-dialog').waitFor()
  await expectNoWrap(page, 'dog enrollment dialog')
  await page.getByTestId('end-user-dog-enroll-tab-batch').click()
  await page.getByTestId('end-user-dog-batch').waitFor()
  await expectNoWrap(page, 'dog enrollment batch')
  await page.keyboard.press('Escape')

  await rowAction(page, 0, 'reset-password')
  await page.getByTestId('end-user-reset-dialog').waitFor()
  await expectNoWrap(page, 'reset dialog')
  await page.getByTestId('end-user-reset-submit').click()
  await page.getByTestId('end-user-reset-result').waitFor()
  await expectNoWrap(page, 'reset result')
  await page.getByRole('button', { name: '我已保存，关闭' }).click()

  for (const [index, action] of [[0, 'hold'], [1, 'release'], [1, 'report-lost-dog'], [0, 'export']] as const) {
    await rowAction(page, index, action)
    await page.getByTestId('end-user-action-dialog').waitFor()
    await expectNoWrap(page, `${action} dialog`)
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('end-user-action-dialog')).toHaveCount(0)
  }

  await rowAction(page, 1, 'swap-dog')
  await page.getByTestId('end-user-dog-swap-dialog').waitFor()
  await expectNoWrap(page, 'dog swap dialog')
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('end-user-dog-swap-dialog')).toHaveCount(0)

  await rowAction(page, 0, 'erase')
  await page.getByTestId('end-user-erase-confirm').fill(account.id)
  await page.getByTestId('end-user-action-dialog').getByRole('button', { name: '注销' }).click()
  await page.getByTestId('end-user-erase-refused').waitFor()
  await expectNoWrap(page, 'erase refused')
  await page.keyboard.press('Escape')

  // Third-party keys: pick one of two to unbind, the last one is kept, and an account is set instead.
  await rowAction(page, 2, 'unbind-oauth')
  await page.getByTestId('end-user-unbind-oauth-dialog').waitFor()
  await expectNoWrap(page, 'unbind dialog')
  await page.getByTestId('end-user-unbind-oauth-qq').click()
  await page.getByTestId('end-user-unbind-oauth-dialog').getByRole('button', { name: '解绑' }).click()
  await expect(page.getByTestId('end-user-unbind-oauth-dialog')).toHaveCount(0)
  await rowAction(page, 3, 'unbind-oauth')
  await page.getByTestId('end-user-unbind-oauth-dialog').waitFor()
  await expect(page.getByTestId('end-user-unbind-oauth-dialog')).toContainText('唯一的登录方式，先设置账密')
  await expectNoWrap(page, 'last key dialog')
  await page.getByTestId('end-user-unbind-oauth-set-account').click()
  await page.getByTestId('end-user-account-dialog').waitFor()
  await expectNoWrap(page, 'set account dialog')
  await page.getByTestId('end-user-account-name').fill('scan_user')
  await page.getByTestId('end-user-account-submit').click()
  await page.getByTestId('end-user-account-result').waitFor()
  await expectNoWrap(page, 'set account result')
  await page.getByRole('button', { name: '我已保存，关闭' }).click()

  listItems = []
  await page.getByTestId('end-user-search-input').fill('nobody')
  await page.getByTestId('end-user-empty-filtered').waitFor()
  await expectNoWrap(page, 'empty filtered')
  listItems = [account, dog]

  for (const tab of ['profile', 'rights', 'redemptions', 'enforcements', 'devices']) {
    await page.goto(`/license/users?user=${account.id}&tab=${tab}`)
    await page.getByTestId('end-user-detail-name').waitFor()
    if (tab === 'rights') await page.getByTestId('end-user-level-grid').waitFor()
    await expectNoWrap(page, `detail ${tab}`)
  }
  await page.getByTestId('end-user-device-unbind').first().click()
  await page.getByTestId('end-user-device-unbind-dialog').waitFor()
  await expectNoWrap(page, 'unbind dialog')
  await page.keyboard.press('Escape')

  await page.goto(`/license/users?user=${account.id}&tab=enforcements`)
  await page.getByTestId('end-user-enforcement-release').first().click()
  await page.getByTestId('end-user-enforcement-release-dialog').waitFor()
  await expectNoWrap(page, 'release enforcement dialog')
  await page.keyboard.press('Escape')

  await page.goto(`/license/users?user=${dog.id}&tab=profile`)
  await page.getByTestId('end-user-detail-dog-key').waitFor()
  await expectNoWrap(page, 'dog profile')

  await page.goto('/license/users?user=u-missing')
  await page.getByTestId('end-user-detail-not-found-close').waitFor()
  await expectNoWrap(page, 'detail not found')
})
