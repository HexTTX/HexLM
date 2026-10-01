import { expect, test, type Locator, type Page } from '@playwright/test'
import { endUserFixture } from './helpers/end-user-fixtures'

// The agent portal's user profile: the owner's page scoped to the agent's customers, read-only apart
// from the writes the owner granted, with three detail tabs. Checked at desktop and phone widths with
// optional fields filled and empty.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const account = endUserFixture({
  id: 'agent-customer-0001-2222-3333-444455556666', user_name: 'alpha_player', email_masked: 'a***@example.com',
  phone_masked: '138****0000', level: 3, held: true, entitlement: { coin_balance: 120, trial_grant: true },
})
const dog = endUserFixture({
  id: 'agent-dog', mode: 'hardkey', user_name: null, email_masked: '', dog_serial: 'DOG-7F3A-0001', state: 'expired',
  last_seen_at: null, entitlement: { expires_at: null, active_tier: '' },
})
const profileOf = (user: ReturnType<typeof endUserFixture>, filled: boolean) => ({
  ...user,
  organization_id: filled ? 'org-e2e-0001' : null,
  has_password: filled,
  contact_verified_at: null,
  level_points: filled ? 120 : 0,
  promo_opt_out: false,
  hold: filled ? { record_id: 'er-1', occurred_at: '2026-09-25T00:00:00Z' } : null,
  active_edition_name: filled ? '专业版' : null,
})
const redemptions = [
  { id: 'r1', purchase_id: 'o1', kind: 'trial', redeemed_at: '2026-09-10T00:00:00Z', order_no: 'ORD20260910TRIAL01', item_type: 'TIME', item_code: 'Days', source: 'trial_issue', grant: { kind: 'time', tier: 'Days', minutes: 1440, permanent: false, coins: 0 } },
  { id: 'r2', purchase_id: 'o2', kind: 'paid', redeemed_at: '2026-09-12T00:00:00Z', order_no: 'SUP20260912WHOLE01', item_type: 'TIME', item_code: 'Mont', source: 'wholesale', grant: { kind: 'time', tier: 'Mont', minutes: 43200, permanent: false, coins: 0 } },
]

interface AgentMock {
  grants?: string[]
  lines?: boolean
  customers?: unknown[]
}

async function mockAgentPortal(page: Page, { grants = [], lines = true, customers = [account, dog] }: AgentMock = {}) {
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-agent-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({ json: { id: 'e2e-agent', username: 'E2E Agent', role: 'agent', granted_cfg: grants } }))
  await page.route('**/api/**', async route => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname
    if (request.method() === 'POST') {
      await route.fulfill({ json: { message: 'ok' } })
      return
    }
    if (path === '/api/v1/agent/license/users') {
      // Any filter finds nobody, so the filtered empty state can be reached.
      const filtered = url.searchParams.has('status') || url.searchParams.has('keyword') || url.searchParams.has('mode')
      const items = filtered ? [] : customers
      await route.fulfill({ json: { items, total: items.length } })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/agent/apps': lines ? [{ app_id: 'e2e-app', name: 'E2E App', status: 'active', user_count: 2, online_count: 0 }] : [],
      [`/api/v1/agent/license/users/${account.id}`]: profileOf(account, true),
      [`/api/v1/agent/license/users/${dog.id}`]: profileOf(dog, false),
      [`/api/v1/agent/license/users/${account.id}/redemptions`]: { items: redemptions },
      [`/api/v1/agent/license/users/${dog.id}/redemptions`]: { items: [] },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function box(locator: Locator) {
  const value = await locator.boundingBox()
  expect(value).not.toBeNull()
  return value!
}

const centerY = (value: { y: number; height: number }) => value.y + value.height / 2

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

async function menuItems(page: Page, rowIndex: number) {
  await page.getByTestId('end-user-row').nth(rowIndex).getByTestId('end-user-action-trigger').click()
  const menu = page.getByTestId('end-user-action-menu')
  await expect(menu).toBeVisible()
  const items = await menu.locator('[data-testid^="end-user-action-"]').evaluateAll(elements => elements.map(element => element.getAttribute('data-testid')))
  await page.keyboard.press('Escape')
  await expect(menu).toBeHidden()
  return items
}

for (const viewport of [DESKTOP, PHONE]) {
  const phone = viewport.width < 640

  test.describe(`agent user profile at ${viewport.width}px`, () => {
    test.beforeEach(async ({ page }) => {
      await page.setViewportSize(viewport)
    })

    test('lists his customers with aligned rows and no owner actions', async ({ page }) => {
      await mockAgentPortal(page)
      await page.goto('/agent-portal/users')

      const rows = page.getByTestId('end-user-row')
      await expect(rows).toHaveCount(2)
      await expect(page.getByTestId('end-user-name').first()).toHaveText('alpha_player')
      await expect(page.getByTestId('end-user-create-button')).toHaveCount(0)
      await expect(page.getByTestId('end-user-mobile-create-button')).toHaveCount(0)
      await expect(page.getByTestId('end-user-footer-count')).toHaveText(/全部用户\s*2\s*人/)

      // The search field and its input share one top and height; the filter controls (selects and,
      // on desktop, the lower status tabs) share one center line, on desktop with the search row too.
      const [field, input] = [await box(page.getByTestId('end-user-search-field')), await box(page.getByTestId('end-user-search-input'))]
      expect(Math.abs(field.y - input.y)).toBeLessThanOrEqual(0.5)
      expect(Math.abs(field.height - input.height)).toBeLessThanOrEqual(0.5)
      const filterControls = phone
        ? [page.getByTestId('end-user-mode-filter'), page.getByTestId('end-user-status-filter-select')]
        : [page.getByTestId('end-user-mode-filter'), page.getByTestId('end-user-status-filters')]
      const filterBoxes = await Promise.all(filterControls.map(box))
      const filterCenter = phone ? centerY(filterBoxes[0]!) : centerY(field)
      for (const filterBox of filterBoxes) {
        expect(Math.abs(centerY(filterBox) - filterCenter)).toBeLessThanOrEqual(0.5)
      }
      if (phone) {
        // Both phone selects are full controls of one height.
        expect(Math.abs(filterBoxes[0]!.height - filterBoxes[1]!.height)).toBeLessThanOrEqual(0.5)
        const toolbar = await box(page.getByTestId('end-user-toolbar'))
        const lastFilter = filterBoxes[1]!
        expect(Math.abs(field.x - toolbar.x)).toBeLessThanOrEqual(0.5)
        expect(Math.abs(lastFilter.x + lastFilter.width - (toolbar.x + toolbar.width))).toBeLessThanOrEqual(0.5)
      }

      // Rows with every optional field filled and with them empty keep their cells on the same columns.
      const cells = phone
        ? ['end-user-status-cell', 'end-user-actions-cell']
        : ['end-user-identity-cell', 'end-user-mode-cell', 'end-user-rights-cell', 'end-user-status-cell', 'end-user-last-seen-cell', 'end-user-actions-cell']
      for (const cell of cells) {
        const [first, second] = [await box(rows.nth(0).getByTestId(cell)), await box(rows.nth(1).getByTestId(cell))]
        expect(Math.abs(first.x - second.x), cell).toBeLessThanOrEqual(0.5)
        expect(Math.abs(first.width - second.width), cell).toBeLessThanOrEqual(0.5)
      }
      if (!phone) {
        // The row's cells share one center line with its avatar.
        const identity = await box(rows.nth(0).getByTestId('end-user-identity-cell'))
        for (const cell of cells.slice(1)) {
          expect(Math.abs(centerY(await box(rows.nth(0).getByTestId(cell))) - centerY(identity)), cell).toBeLessThanOrEqual(1)
        }
      }

      expect(await menuItems(page, 0)).toEqual(['end-user-action-detail'])
      expect(await menuItems(page, 1)).toEqual(['end-user-action-detail'])

      await expectNoHorizontalOverflow(page)
      if (phone) await expectNoWrap(page, 'agent user list')
    })

    test('adds only the granted actions to the row menu', async ({ page }) => {
      await mockAgentPortal(page, { grants: ['UserPwdReset', 'DogSwap'] })
      await page.goto('/agent-portal/users')
      await expect(page.getByTestId('end-user-row')).toHaveCount(2)

      expect(await menuItems(page, 0)).toEqual(['end-user-action-detail', 'end-user-action-reset-password'])
      expect(await menuItems(page, 1)).toEqual(['end-user-action-detail', 'end-user-action-report-lost-dog', 'end-user-action-swap-dog'])

      await page.getByTestId('end-user-row').nth(0).getByTestId('end-user-action-trigger').click()
      await page.getByTestId('end-user-action-reset-password').click()
      const reset = page.getByTestId('end-user-reset-dialog')
      await expect(reset).toBeVisible()
      if (phone) await expectNoWrap(page, 'agent reset password dialog')
      await page.getByTestId('end-user-reset-submit').click()
      const result = page.getByTestId('end-user-reset-result')
      await expect(result).toBeVisible()
      await expect(result).toContainText('新口令（仅显示一次）')
      if (phone) await expectNoWrap(page, 'agent reset password result')
      await result.getByRole('button', { name: '我已保存，关闭' }).click()
      await expect(result).toBeHidden()

      await page.getByTestId('end-user-row').nth(1).getByTestId('end-user-action-trigger').click()
      await page.getByTestId('end-user-action-report-lost-dog').click()
      await expect(page.getByTestId('end-user-action-dialog')).toBeVisible()
      if (phone) await expectNoWrap(page, 'agent lost dog confirm')
      await page.keyboard.press('Escape')
      await expect(page.getByTestId('end-user-action-dialog')).toHaveCount(0)

      await page.getByTestId('end-user-row').nth(1).getByTestId('end-user-action-trigger').click()
      await page.getByTestId('end-user-action-swap-dog').click()
      await expect(page.getByTestId('end-user-dog-swap-dialog')).toBeVisible()
      if (phone) await expectNoWrap(page, 'agent dog swap dialog')
    })

    for (const [name, user, filled] of [['filled', account, true], ['sparse', dog, false]] as const) {
      test(`opens the detail with three tabs for the ${name} customer`, async ({ page }) => {
        await mockAgentPortal(page, { grants: filled ? ['UserPwdReset'] : [] })
        await page.goto('/agent-portal/users')
        await page.getByTestId('end-user-row').nth(filled ? 0 : 1).click()
        await expect(page).toHaveURL(new RegExp(`user=${user.id}`))

        const dialog = page.getByTestId('end-user-detail-dialog')
        await expect(dialog.getByTestId('end-user-detail-name')).toHaveText(filled ? 'alpha_player' : 'DOG-7F3A-0001')
        await page.waitForTimeout(300)
        const dialogBox = await box(dialog)
        if (phone) expect(dialogBox).toEqual({ x: 0, y: 0, width: viewport.width, height: viewport.height })

        // Header: avatar, name block, the action trigger when there is one, and close share a center line.
        const header = dialog.getByTestId('end-user-detail-header')
        const close = header.getByTestId('end-user-detail-close')
        const headerCenter = centerY(await box(header.locator(':scope > *').nth(0)))
        expect(Math.abs(centerY(await box(header.locator(':scope > *').nth(1))) - headerCenter)).toBeLessThanOrEqual(1)
        expect(Math.abs(centerY(await box(close)) - headerCenter)).toBeLessThanOrEqual(1)
        const trigger = header.getByTestId('end-user-action-trigger')
        if (filled) {
          const [triggerBox, closeBox] = [await box(trigger), await box(close)]
          expect(Math.abs(centerY(triggerBox) - headerCenter)).toBeLessThanOrEqual(1)
          expect(triggerBox.height).toBe(closeBox.height)
        } else {
          await expect(trigger).toHaveCount(0)
        }

        // Exactly three four-character tabs on one line, spanning the content's edges.
        const tabs = dialog.getByTestId('end-user-detail-tabs').getByRole('tab')
        await expect(tabs).toHaveText(['基本信息', '权益明细', '兑换记录'])
        const tabBoxes = await Promise.all([0, 1, 2].map(index => box(tabs.nth(index))))
        for (const tabBox of tabBoxes) {
          expect(Math.abs(tabBox.y - tabBoxes[0]!.y)).toBeLessThanOrEqual(0.5)
          expect(Math.abs(tabBox.height - tabBoxes[0]!.height)).toBeLessThanOrEqual(0.5)
        }
        const tabList = await box(dialog.getByTestId('end-user-detail-tabs'))
        const profileCard = await box(dialog.getByTestId('end-user-detail-profile'))
        expect(Math.abs(tabList.x - profileCard.x)).toBeLessThanOrEqual(0.5)
        if (phone) expect(Math.abs(tabList.x + tabList.width - (profileCard.x + profileCard.width))).toBeLessThanOrEqual(0.5)
        const closeBox = await box(close)
        expect(Math.abs(closeBox.x + closeBox.width - (profileCard.x + profileCard.width))).toBeLessThanOrEqual(0.5)
        await expect(dialog.getByText('人工冻结')).toHaveCount(filled ? 2 : 1)
        if (phone) await expectNoWrap(page, `agent detail profile (${name})`)

        await tabs.nth(1).click()
        await expect(page).toHaveURL(/tab=rights/)
        await expect(dialog.getByTestId('end-user-detail-rights')).toBeVisible()
        if (phone) await expectNoWrap(page, `agent detail rights (${name})`)

        await tabs.nth(2).click()
        await expect(page).toHaveURL(/tab=redemptions/)
        if (filled) {
          const rows = dialog.getByTestId('end-user-redemption')
          await expect(rows).toHaveCount(2)
          await expect(rows.first()).toHaveAttribute('role', 'button')
          // Both rows keep their kind badge and time on the same right edge.
          const rights = await Promise.all([0, 1].map(async index => {
            const rowBox = await box(rows.nth(index))
            return rowBox.x + rowBox.width
          }))
          expect(Math.abs(rights[0]! - rights[1]!)).toBeLessThanOrEqual(0.5)
        } else {
          await expect(dialog.getByText('还没有兑换过卡')).toBeVisible()
        }
        if (phone) await expectNoWrap(page, `agent detail redemptions (${name})`)
        await expectNoHorizontalOverflow(page)
        if (filled) {
          // A redemption opens its batch on his own card page.
          await dialog.getByTestId('end-user-redemption').first().click()
          await expect(page).toHaveURL(/\/agent-portal\/cards\?batch=o1$/)
        }
      })
    }

    test('says when he has no authorized line', async ({ page }) => {
      await mockAgentPortal(page, { lines: false })
      await page.goto('/agent-portal/users')
      await expect(page.getByTestId('end-user-empty-lines')).toHaveText('还没有授权的软件线，请联系会长')
      await expectNoHorizontalOverflow(page)
      if (phone) await expectNoWrap(page, 'agent without lines')
    })

    test('explains an empty customer list and an empty filter', async ({ page }) => {
      await mockAgentPortal(page, { customers: [] })
      await page.goto('/agent-portal/users')

      const empty = page.getByTestId('end-user-empty')
      await expect(empty).toContainText('还没有你带来的用户')
      await expect(empty.getByTestId('list-empty-description')).toHaveText('你发出的卡被兑换后，兑换的人会出现在这里')
      await expect(empty.getByRole('button')).toHaveCount(0)
      // The message and its subline sit centered on one axis.
      const [message, description] = [await box(empty.locator('p').first()), await box(empty.getByTestId('list-empty-description'))]
      expect(Math.abs(message.x + message.width / 2 - (description.x + description.width / 2))).toBeLessThanOrEqual(1)
      if (phone) await expectNoWrap(page, 'agent without customers')

      await page.getByTestId('end-user-search-input').fill('nobody')
      await expect(page.getByTestId('end-user-empty-filtered')).toContainText('没有匹配的用户')
      await expect(page.getByTestId('end-user-clear-filters')).toBeVisible()
      if (phone) await expectNoWrap(page, 'agent empty filter')
      await page.getByTestId('end-user-clear-filters').click()
      await expect(page.getByTestId('end-user-empty')).toBeVisible()
      await expectNoHorizontalOverflow(page)
    })
  })
}
