import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { cardBatchFixture } from './helpers/card-batch-fixtures'

const batch = cardBatchFixture({ id: 'b-1', order_no: 'ORD20260928AB12CD', source: 'trial_issue', kind: 'trial', item_type: 'TIME', item_code: 'Days', grant: { kind: 'time', tier: 'Days', minutes: 1440, permanent: false, coins: 0 }, handler_kind: 'operator', handler_name: 'admin', remark: '补偿华东节点停服两天', counts: { total: 60, unused: 57, redeemed: 1, expired: 1, revoked: 1 } })
const redeemed = { id: 'c2', index: 2, state: 'redeemed', expires_at: '2026-10-05T00:00:00Z', redeemed_at: '2026-09-28T08:00:00Z', revoked_at: null, redeemed_by: { id: 'u1', mode: 'account', user_name: 'alpha_player', email_masked: '', phone_masked: '', dog_serial: null } }
const cards = Array.from({ length: 60 }, (_, i) => i === 1 ? redeemed : { id: 'c' + i, index: i + 1, state: i === 2 ? 'expired' : i === 3 ? 'revoked' : 'unused', expires_at: '2026-10-05T00:00:00Z', redeemed_at: null, revoked_at: i === 3 ? '2026-09-28T09:00:00Z' : null, redeemed_by: null })
let allowance: unknown = { live: 3, cards: 2, gifts: 1, cap: 200, remaining: 197, grant_kind: 'time', redeem_ttl_days: 7 }
let allowanceStatus = 200
let lookupMode: 'found' | 'missing' | 'error' = 'found'
let listItems: unknown[] = [batch]

async function setup(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/v1/license/cards/lookup') {
      if (lookupMode === 'missing') return route.fulfill({ status: 404, json: { error: 'x' } })
      if (lookupMode === 'error') return route.fulfill({ status: 500, json: { error: 'x' } })
      return route.fulfill({ json: { card: redeemed, batch } })
    }
    if (path === '/api/v1/license/cards/allowance') return route.fulfill({ status: allowanceStatus, json: allowance })
    if (path === '/api/v1/license/cards/b-missing') return route.fulfill({ status: 404, json: { error: 'not found' } })
    // Any card filter finds nothing here, so the dialog's empty filter state can be measured.
    if (path === '/api/v1/license/cards/b-1/cards') return route.fulfill({ json: { items: new URL(route.request().url()).searchParams.get('state') ? [] : cards } })
    if (path === '/api/v1/license/cards/trial') return route.fulfill({ status: 201, json: { batch, codes: ['7K2QD-9XWMA-3PH8N-TZ4RB', 'M4VXC-8Q2JH-KD7PW-1RN9S'] } })
    const map: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account' },
      '/api/v1/license/cards': { items: listItems, total: listItems.length },
      '/api/v1/license/cards/b-1': batch,
      '/api/v1/license/cards/b-1/cards': { items: cards },
    }
    await route.fulfill({ json: map[path] ?? {} })
  })
  await page.setViewportSize({ width: 390, height: 844 })
}

// Fails on visible text that breaks onto more than one line, measuring the text nodes only, so icons
// beside the text and elements that are present but not shown do not count.
async function wrapped(page: Page, label: string) {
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
      if (tops.size > 1) out.push(`${tops.size} lines: ${(el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 90)}`)
    }
    return out
  })
  expect(found, `wrapped text on ${label}`).toEqual([])
}

// On phones every card management page and dialog keeps its text on one line; long desktop wording
// gets a shorter phone version instead of wrapping.
test('keeps card management text on one line at phone width', async ({ page }) => {
  await setup(page)
  await page.goto('/license/cards')
  await page.getByTestId('card-batch-row').first().waitFor()
  await wrapped(page, 'list')
  listItems = []
  await page.getByTestId('card-batch-search-input').fill('ZZZ')
  await page.getByTestId('card-batch-empty-filtered').waitFor()
  await wrapped(page, 'list empty filtered')
  await page.getByTestId('card-batch-clear-filters').click()
  await page.getByTestId('card-batch-empty').waitFor()
  await wrapped(page, 'list empty')
  listItems = [batch]
  await page.reload()
  await page.getByTestId('card-batch-row').first().waitFor()
  await page.getByTestId('card-batch-row').first().getByTestId('card-batch-action-trigger').click()
  await page.getByTestId('card-batch-action-revoke').click()
  await page.getByTestId('card-batch-revoke-dialog').waitFor()
  await wrapped(page, 'batch revoke dialog')
  await page.keyboard.press('Escape')

  await page.getByTestId('card-batch-mobile-issue-button').click()
  await page.getByTestId('trial-card-allowance').waitFor()
  await wrapped(page, 'issue dialog')
  await page.getByTestId('trial-card-remark').fill('补偿')
  await page.getByTestId('trial-card-submit').click()
  await page.getByTestId('trial-card-result').waitFor()
  await wrapped(page, 'issue result')
  await page.getByRole('button', { name: '我已保存，关闭' }).click()

  allowance = { live: 200, cards: 150, gifts: 50, cap: 200, remaining: 0, grant_kind: 'time', redeem_ttl_days: 7 }
  await page.getByTestId('card-batch-mobile-issue-button').click()
  await page.getByTestId('trial-card-capped').waitFor()
  await wrapped(page, 'issue capped')
  await page.keyboard.press('Escape')
  allowanceStatus = 500
  await page.getByTestId('card-batch-mobile-issue-button').click()
  await page.getByTestId('trial-card-allowance-failed').waitFor()
  await wrapped(page, 'issue failed')
  await page.keyboard.press('Escape')

  await page.getByTestId('card-batch-mobile-lookup-button').click()
  await page.getByTestId('card-lookup-dialog').waitFor()
  await wrapped(page, 'lookup empty')
  await page.getByTestId('card-lookup-code').fill('m4vxc-8q2jh-kd7pw-1rn9s')
  await page.getByTestId('card-lookup-submit').click()
  await page.getByTestId('card-lookup-result').waitFor()
  await page.getByTestId('card-lookup-revoke').click()
  await wrapped(page, 'lookup found + confirm')
  lookupMode = 'missing'
  await page.getByTestId('card-lookup-code').fill('zzzzz-zzzzz-zzzzz-zzzzz')
  await page.getByTestId('card-lookup-submit').click()
  await page.getByTestId('card-lookup-not-found').waitFor()
  await wrapped(page, 'lookup not found')
  lookupMode = 'error'
  await page.getByTestId('card-lookup-code').fill('yyyyy-zzzzz-zzzzz-zzzzz')
  await page.getByTestId('card-lookup-submit').click()
  await page.getByTestId('card-lookup-failed').waitFor()
  await wrapped(page, 'lookup failed')
  await page.keyboard.press('Escape')

  await page.goto('/license/cards?batch=b-1')
  await page.getByTestId('card-batch-card').first().waitFor()
  await wrapped(page, 'detail')
  await page.getByTestId('card-batch-card').nth(1).getByTestId('card-batch-card-revoke').click()
  await page.getByTestId('card-revoke-dialog').waitFor()
  await wrapped(page, 'card revoke dialog')
  await page.keyboard.press('Escape')
  await page.getByTestId('card-batch-detail-revoke-mobile').click()
  await page.getByTestId('card-batch-revoke-dialog').waitFor()
  await wrapped(page, 'detail batch revoke dialog')
  await page.keyboard.press('Escape')

  await page.goto('/license/cards?batch=b-1&batch_state=expired')
  await page.getByTestId('card-batch-show-all').waitFor()
  await wrapped(page, 'detail empty filter')
  await page.goto('/license/cards?batch=b-missing')
  await page.getByTestId('card-batch-detail-not-found-close').waitFor()
  await wrapped(page, 'detail not found')
})
