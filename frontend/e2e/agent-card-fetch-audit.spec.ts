import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

// The owner's 提卡审计 page: one row per time an agent fetched card numbers from a supply order,
// opening that order's batch on the card page. Checked at desktop and phone widths with a long and
// a short row, and in its empty, no-match, no-line and error states.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const records = [
  {
    id: 'fetch-1', created_at: '2026-09-28T02:03:04Z', app_id: 'e2e-app', agent_id: 'agent-1', agent_name: '华东区域总代理商', supply_order_no: 'SUP20260928100000000001',
    batch_id: 'batch-1', product_name: '年度专业版会员卡', count: 1000,
  },
  {
    id: 'fetch-2', created_at: '2026-09-27T01:02:03Z', app_id: 'e2e-app', agent_id: 'agent-2', agent_name: '李四', supply_order_no: 'SUP2',
    batch_id: 'batch-2', product_name: '', count: 3,
  },
]

interface AuditMock {
  lines?: boolean
  items?: unknown[]
  failing?: boolean
}

async function mockOwnerConsole(page: Page, { lines = true, items = records, failing = false }: AuditMock = {}) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const url = new URL(route.request().url())
    const path = url.pathname
    if (path === '/api/v1/agents/audit') {
      if (failing) {
        await route.fulfill({ status: 500, json: { error: '提卡审计暂时不可用，请稍后再试' } })
        return
      }
      const shown = url.searchParams.has('keyword') ? [] : items
      await route.fulfill({ json: { items: shown, total: shown.length } })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': lines ? [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }] : [],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', status: 'active', agent_enabled: true },
      '/api/v1/license/cards': { items: [], total: 0 },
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

for (const viewport of [DESKTOP, PHONE]) {
  const phone = viewport.width < 640

  test.describe(`card fetch audit at ${viewport.width}px`, () => {
    test.beforeEach(async ({ page }) => {
      await page.setViewportSize(viewport)
    })

    test('lists fetches with aligned rows and opens the batch', async ({ page }) => {
      await mockOwnerConsole(page)
      await page.goto('/agent/audit')

      const rows = page.getByTestId('card-fetch-row')
      await expect(rows).toHaveCount(2)
      await expect(page.getByTestId('agent-audit-search-input')).toHaveAttribute('placeholder', '搜索代理商或供货单号')
      await expect(page.getByTestId('agent-audit-footer-count')).toHaveText(/提卡记录\s*2\s*条/)
      await expect(page.getByText('导出')).toHaveCount(0)
      if (phone) {
        await expect(rows.nth(0).getByTestId('card-fetch-mobile-order')).toHaveText('SUP20260928100000000001 · 年度专业版会员卡')
        await expect(rows.nth(1).getByTestId('card-fetch-mobile-order')).toHaveText('SUP2')
      }

      // The long row and the short row keep their cells on the same columns and one center line.
      const cells = phone
        ? ['card-fetch-agent-cell', 'card-fetch-mobile-summary']
        : ['card-fetch-agent-cell', 'card-fetch-order-cell', 'card-fetch-product-cell', 'card-fetch-count-cell', 'card-fetch-time-cell']
      for (const cell of cells) {
        const [first, second] = [await box(rows.nth(0).getByTestId(cell)), await box(rows.nth(1).getByTestId(cell))]
        if (cell === 'card-fetch-mobile-summary') {
          // The phone summary is right-aligned: its right edge is shared.
          expect(Math.abs(first.x + first.width - (second.x + second.width)), cell).toBeLessThanOrEqual(0.5)
        } else {
          expect(Math.abs(first.x - second.x), cell).toBeLessThanOrEqual(0.5)
          expect(Math.abs(first.width - second.width), cell).toBeLessThanOrEqual(0.5)
        }
      }
      for (const index of [0, 1]) {
        const agent = centerY(await box(rows.nth(index).getByTestId('card-fetch-agent-cell')))
        for (const cell of cells.slice(1)) {
          expect(Math.abs(centerY(await box(rows.nth(index).getByTestId(cell))) - agent), cell).toBeLessThanOrEqual(1)
        }
      }
      // The search field spans the list's width.
      const [search, list] = [await box(page.getByTestId('agent-audit-search-input')), await box(page.getByTestId('agent-audit-list'))]
      expect(Math.abs(search.x - list.x)).toBeLessThanOrEqual(1)
      expect(Math.abs(search.x + search.width - (list.x + list.width))).toBeLessThanOrEqual(1)

      await expectNoHorizontalOverflow(page)
      if (phone) await expectNoWrap(page, 'card fetch audit list')

      await rows.nth(1).click()
      await expect(page).toHaveURL(/\/license\/cards\?batch=batch-2$/)
    })

    test('explains an empty page, an empty search and a missing line', async ({ page }) => {
      await mockOwnerConsole(page, { items: [] })
      await page.goto('/agent/audit')

      const empty = page.getByTestId('agent-audit-empty')
      await expect(empty).toContainText('还没有提卡记录')
      await expect(empty.getByTestId('list-empty-description')).toHaveText('游商在供货订单里取卡号后，会记在这里')
      if (phone) await expectNoWrap(page, 'card fetch audit empty')

      await page.getByTestId('agent-audit-search-input').fill('nobody')
      await expect(page.getByTestId('agent-audit-empty-filtered')).toContainText('没有匹配的提卡记录')
      if (phone) await expectNoWrap(page, 'card fetch audit empty search')
      await page.getByTestId('agent-audit-clear-filters').click()
      await expect(page.getByTestId('agent-audit-empty')).toBeVisible()

      await page.unrouteAll({ behavior: 'ignoreErrors' })
      await mockOwnerConsole(page, { lines: false })
      await page.reload()
      await expect(page.getByTestId('agent-audit-empty-lines')).toHaveText('还没有软件线，请先创建应用')
      if (phone) await expectNoWrap(page, 'card fetch audit without lines')
      await expectNoHorizontalOverflow(page)
    })

    test('shows an error card with a reload', async ({ page }) => {
      await mockOwnerConsole(page, { failing: true })
      await page.goto('/agent/audit')

      await expect(page.getByText('提卡审计暂时不可用', { exact: true })).toBeVisible()
      await expect(page.getByRole('button', { name: '重新加载' })).toBeVisible()
      if (phone) await expectNoWrap(page, 'card fetch audit error')
      await expectNoHorizontalOverflow(page)

      await page.unrouteAll({ behavior: 'ignoreErrors' })
      await mockOwnerConsole(page)
      await page.getByRole('button', { name: '重新加载' }).click()
      await expect(page.getByTestId('card-fetch-row')).toHaveCount(2)
    })
  })
}
