import { expect, test, type Locator, type Page } from '@playwright/test'
import { cardBatchFixture, trialAllowanceFixture } from './helpers/card-batch-fixtures'

// The agent portal's card page: the owner's batch page scoped to the agent's own batches, with
// trial issuing and lookup but no revoking. Checked at desktop and phone widths with a batch whose
// optional fields are filled and one where they are empty.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const trial = cardBatchFixture({
  id: 'b-1', order_no: 'ORD20260928AB12CD', source: 'trial_issue', kind: 'trial', item_type: 'TIME', item_code: 'Days',
  grant: { kind: 'time', tier: 'Days', minutes: 1440, permanent: false, coins: 0 }, handler_kind: 'agent', handler_name: 'E2E Agent',
  remark: '拉新活动', counts: { total: 60, unused: 57, redeemed: 1, expired: 1, revoked: 1 },
})
const wholesale = cardBatchFixture({
  id: 'b-2', order_no: 'SUP20260928WHOLE01', source: 'wholesale', handler_kind: '', handler_name: '', remark: '', expires_at: null,
  counts: { total: 20, unused: 20 },
})
const redeemed = { id: 'c2', index: 2, state: 'redeemed', expires_at: '2026-10-05T00:00:00Z', redeemed_at: '2026-09-28T08:00:00Z', revoked_at: null, redeemed_by: { id: 'u1', mode: 'account', user_name: 'alpha_player', email_masked: '', phone_masked: '', dog_serial: null } }
const cards = Array.from({ length: 6 }, (_, i) => i === 1 ? redeemed : { id: 'c' + i, index: i + 1, state: i === 2 ? 'expired' : i === 3 ? 'revoked' : 'unused', expires_at: '2026-10-05T00:00:00Z', redeemed_at: null, revoked_at: i === 3 ? '2026-09-28T09:00:00Z' : null, redeemed_by: null })

interface AgentMock {
  lines?: boolean
  batches?: unknown[]
}

interface Calls {
  trial: string[]
  lookup: string[]
}

async function mockAgentPortal(page: Page, { lines = true, batches = [trial, wholesale] }: AgentMock = {}): Promise<Calls> {
  const calls: Calls = { trial: [], lookup: [] }
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-agent-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({ json: { id: 'e2e-agent', username: 'E2E Agent', role: 'agent', granted_cfg: [] } }))
  await page.route('**/api/**', async route => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname
    if (path === '/api/v1/agent/license/cards/trial') {
      calls.trial.push(request.postData() || '')
      await route.fulfill({ status: 201, json: { batch: trial, codes: ['7K2QD-9XWMA-3PH8N-TZ4RB', 'M4VXC-8Q2JH-KD7PW-1RN9S'] } })
      return
    }
    if (path === '/api/v1/agent/license/cards/lookup') {
      const code = JSON.parse(request.postData() || '{}').code as string
      calls.lookup.push(code)
      if (code.toUpperCase().startsWith('ZZZZZ')) await route.fulfill({ status: 404, json: { error: 'not found' } })
      else await route.fulfill({ json: { card: redeemed, batch: trial } })
      return
    }
    if (path === '/api/v1/agent/license/cards') {
      const filtered = url.searchParams.has('source') || url.searchParams.has('keyword')
      const items = filtered ? [] : batches
      await route.fulfill({ json: { items, total: items.length } })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/agent/apps': lines ? [{ app_id: 'e2e-app', name: 'E2E App', status: 'active', user_count: 2, online_count: 0 }] : [],
      '/api/v1/agent/license/cards/allowance': trialAllowanceFixture,
      '/api/v1/agent/license/cards/b-1': trial,
      '/api/v1/agent/license/cards/b-1/cards': { items: cards },
      '/api/v1/agent/license/users': { items: [], total: 0 },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
  return calls
}

async function box(locator: Locator) {
  const value = await locator.boundingBox()
  expect(value).not.toBeNull()
  return value!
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

async function expectNoHorizontalOverflow(page: Page) {
  const viewport = await page.evaluate(() => ({ clientWidth: document.documentElement.clientWidth, scrollWidth: document.documentElement.scrollWidth }))
  expect(viewport.scrollWidth).toBe(viewport.clientWidth)
}

for (const viewport of [DESKTOP, PHONE]) {
  const phone = viewport.width < 640

  test.describe(`agent card batches at ${viewport.width}px`, () => {
    test.beforeEach(async ({ page }) => {
      await page.setViewportSize(viewport)
    })

    test('lists his batches with three sources, aligned rows and no revoking', async ({ page }) => {
      await mockAgentPortal(page)
      await page.goto('/agent-portal/cards')

      const rows = page.getByTestId('card-batch-row')
      await expect(rows).toHaveCount(2)
      if (!phone) {
        await expect(page.getByTestId('card-batch-source-filters').getByRole('tab')).toHaveText(['全部批次', '发放试用', '游商批发'])
      }

      // A row with every optional field filled and one with them empty keep their cells on the same columns.
      const cells = phone
        ? ['card-batch-identity-cell', 'card-batch-counts-cell', 'card-batch-actions-cell']
        : ['card-batch-identity-cell', 'card-batch-source-cell', 'card-batch-counts-cell', 'card-batch-deadline-cell', 'card-batch-handler-cell', 'card-batch-created-cell', 'card-batch-actions-cell']
      for (const cell of cells) {
        const [first, second] = [await box(rows.nth(0).getByTestId(cell)), await box(rows.nth(1).getByTestId(cell))]
        expect(Math.abs(first.x - second.x), cell).toBeLessThanOrEqual(0.5)
        expect(Math.abs(first.width - second.width), cell).toBeLessThanOrEqual(0.5)
      }

      // The row menu only opens the batch.
      await rows.nth(0).getByTestId('card-batch-action-trigger').click()
      await expect(page.getByTestId('card-batch-action-open')).toBeVisible()
      await expect(page.getByTestId('card-batch-action-revoke')).toHaveCount(0)
      await page.keyboard.press('Escape')

      await expectNoHorizontalOverflow(page)
      if (phone) await expectNoWrap(page, 'agent card list')
    })

    test('opens a batch without revoking and sends the redeemer to his user page', async ({ page }) => {
      await mockAgentPortal(page)
      await page.goto('/agent-portal/cards?batch=b-1')

      const dialog = page.getByTestId('card-batch-detail-dialog')
      await expect(dialog.getByTestId('card-batch-card')).toHaveCount(6)
      await expect(dialog.getByTestId('card-batch-detail-revoke')).toHaveCount(0)
      await expect(dialog.getByTestId('card-batch-detail-revoke-mobile')).toHaveCount(0)
      await expect(dialog.getByTestId('card-batch-card-revoke')).toHaveCount(0)
      await expect(dialog.getByTestId('card-batch-card-actions')).toHaveCount(0)

      // Card rows keep their cells on the same columns without the action column.
      const cardRows = dialog.getByTestId('card-batch-card')
      for (const cell of ['card-batch-card-index', 'card-batch-card-state', 'card-batch-card-redeemed-at']) {
        const [first, second] = [await box(cardRows.nth(0).getByTestId(cell)), await box(cardRows.nth(1).getByTestId(cell))]
        expect(Math.abs(first.x - second.x), cell).toBeLessThanOrEqual(0.5)
        expect(Math.abs(first.width - second.width), cell).toBeLessThanOrEqual(0.5)
      }
      if (!phone) {
        // The last column ends on the row's right edge instead of leaving an empty action column.
        const [rowBox, lastCell] = [await box(cardRows.nth(0)), await box(cardRows.nth(0).getByTestId('card-batch-card-revoked-at'))]
        expect(Math.abs(rowBox.x + rowBox.width - (lastCell.x + lastCell.width))).toBeLessThanOrEqual(1)
      }

      await expectNoHorizontalOverflow(page)
      if (phone) {
        await expectNoWrap(page, 'agent batch detail')
      } else {
        await dialog.getByTestId('card-batch-card-redeemer-link').click()
        await expect(page).toHaveURL(/\/agent-portal\/users\?user=u1$/)
      }
    })

    test('looks a card up without revoking and says when it is not his', async ({ page }) => {
      const calls = await mockAgentPortal(page)
      await page.goto('/agent-portal/cards')
      await expect(page.getByTestId('card-batch-row')).toHaveCount(2)

      await page.getByTestId(phone ? 'card-batch-mobile-lookup-button' : 'card-batch-lookup-button').click()
      const lookup = page.getByTestId('card-lookup-dialog')
      await lookup.getByTestId('card-lookup-code').fill('m4vxc-8q2jh-kd7pw-1rn9s')
      await lookup.getByTestId('card-lookup-submit').click()
      await expect(lookup.getByTestId('card-lookup-result')).toBeVisible()
      await expect(lookup.getByTestId('card-lookup-open-batch')).toBeVisible()
      await expect(lookup.getByTestId('card-lookup-revoke')).toHaveCount(0)
      if (phone) await expectNoWrap(page, 'agent lookup found')

      await lookup.getByTestId('card-lookup-code').fill('zzzzz-zzzzz-zzzzz-zzzzz')
      await lookup.getByTestId('card-lookup-submit').click()
      await expect(lookup.getByTestId('card-lookup-not-found')).toHaveText('没有这张卡，或者它不是你发出的。')
      if (phone) await expectNoWrap(page, 'agent lookup not found')
      expect(calls.lookup).toEqual(['m4vxc-8q2jh-kd7pw-1rn9s', 'zzzzz-zzzzz-zzzzz-zzzzz'])
    })

    test('issues trial cards through his own API', async ({ page }) => {
      const calls = await mockAgentPortal(page)
      await page.goto('/agent-portal/cards')
      await expect(page.getByTestId('card-batch-row')).toHaveCount(2)

      await page.getByTestId(phone ? 'card-batch-mobile-issue-button' : 'card-batch-issue-button').click()
      await expect(page.getByTestId('trial-card-allowance')).toBeVisible()
      await page.getByTestId('trial-card-remark').fill('拉新')
      await page.getByTestId('trial-card-submit').click()
      await expect(page.getByTestId('trial-card-codes').locator('li')).toHaveCount(2)
      expect(calls.trial).toHaveLength(1)
      expect(JSON.parse(calls.trial[0]!)).toMatchObject({ app_id: 'e2e-app', remark: '拉新', count: 1 })
      if (phone) await expectNoWrap(page, 'agent trial result')
    })

    test('says when he has no line, no batch or no match', async ({ page }) => {
      await mockAgentPortal(page, { lines: false })
      await page.goto('/agent-portal/cards')
      await expect(page.getByTestId('card-batch-empty-lines')).toHaveText('还没有授权的软件线，请联系会长')
      if (phone) await expectNoWrap(page, 'agent cards without lines')

      await page.unrouteAll({ behavior: 'ignoreErrors' })
      await mockAgentPortal(page, { batches: [] })
      await page.reload()
      const empty = page.getByTestId('card-batch-empty')
      await expect(empty).toContainText('还没有卡密批次')
      await expect(empty.getByTestId('card-batch-empty-issue')).toBeVisible()
      if (phone) await expectNoWrap(page, 'agent cards empty')

      await page.getByTestId('card-batch-search-input').fill('nothing')
      await expect(page.getByTestId('card-batch-empty-filtered')).toContainText('没有匹配的批次')
      await expect(page.getByTestId('card-batch-clear-filters')).toBeVisible()
      if (phone) await expectNoWrap(page, 'agent cards empty filter')
      await expectNoHorizontalOverflow(page)
    })
  })
}
