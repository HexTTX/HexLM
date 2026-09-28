import { expect, test, type Locator, type Page } from '@playwright/test'

// Supply orders without card numbers: the detail shows the minted cards by state with the way to
// their batch, and on the agent portal the agent fetches the numbers that can still be redeemed.
// Checked on the agent portal and the owner's 供货管理 page at desktop and phone widths, with one
// processed order whose optional fields are filled and one pending order where they are empty.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const completed = {
  id: 1, order_no: 'SUP20260928DONE0001', app_id: 'e2e-app', agent_id: 'e2e-agent', agent_name: 'E2E Agent',
  product_id: 'p-1', product_name: '月卡', product_type: 'time', quantity: 20, unit_price: 20.93, total_price: 418.6,
  status: 'completed', snapshot_status: 'ready', remark: '华东渠道补货', created_at: '2026-09-28T01:00:00Z',
  completed_at: '2026-09-28T01:05:00Z', batch_id: 'b-done', counts: { total: 20, unused: 14, redeemed: 4, expired: 1, revoked: 1 },
}
const pending = {
  id: 2, order_no: 'SUP20260928PEND0002', app_id: 'e2e-app', agent_id: 'e2e-agent', agent_name: 'E2E Agent',
  product_id: 'p-1', product_name: '月卡', product_type: 'time', quantity: 5, unit_price: 20.93, total_price: 104.65,
  status: 'pending', snapshot_status: 'ready', remark: '', created_at: '2026-09-28T02:00:00Z', completed_at: null,
  batch_id: null, counts: null,
}
const codes = ['7K2QD-9XWMA-3PH8N-TZ4RB', 'M4VXC-8Q2JH-KD7PW-1RN9S', 'Q8WEK-2MZ7R-HX4DN-5TC3P']

interface Calls {
  codes: number
  process: number
}

async function mockAgentPortal(page: Page, fetched: string[] = codes): Promise<Calls> {
  const calls: Calls = { codes: 0, process: 0 }
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-agent-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({ json: { id: 'e2e-agent', username: 'E2E Agent', role: 'agent', granted_cfg: [] } }))
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    if (path === `/api/v1/agent/supply/orders/${completed.order_no}/codes`) {
      calls.codes += 1
      await route.fulfill({ json: { batch_id: 'b-done', codes: fetched, count: fetched.length } })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/agent/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active', user_count: 0, online_count: 0 }],
      '/api/v1/agent/supply/orders': { total: 2, items: [completed, pending] },
      [`/api/v1/agent/supply/orders/${completed.order_no}`]: completed,
      [`/api/v1/agent/supply/orders/${pending.order_no}`]: pending,
      '/api/v1/agent/license/cards': { items: [], total: 0 },
      '/api/v1/agent/products': { total: 1, items: [{ id: 'p-1', app_id: 'e2e-app', name: '月卡', type: 'time', price: 29.9, status: 'active' }] },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
  return calls
}

async function mockOwnerConsole(page: Page): Promise<Calls> {
  const calls: Calls = { codes: 0, process: 0 }
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-access-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({ json: { id: 'e2e-admin', username: 'E2E Admin', role: 'admin' } }))
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    if (path === `/api/v1/agents/supply/${pending.order_no}/process`) {
      calls.process += 1
      await route.fulfill({ json: { message: '已铸 5 张，游商在供货订单里取卡号', count: 5 } })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', status: 'active', agent_enabled: true },
      '/api/v1/agents/supply': { total: 2, items: [completed, pending] },
      [`/api/v1/agents/supply/${completed.order_no}`]: completed,
      [`/api/v1/agents/supply/${pending.order_no}`]: pending,
      '/api/v1/license/cards': { items: [], total: 0 },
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

async function openDetail(page: Page, index: number, phone: boolean) {
  if (phone) {
    await page.getByTestId('agent-supply-mobile-card').nth(index).getByRole('button', { name: '详情' }).click()
  } else {
    await page.getByTestId('agent-supply-desktop-row').nth(index).getByRole('button', { name: '查看详情' }).click()
  }
  await expect(page.getByText('订单详情')).toBeVisible()
  // Measure after the dialog's open animation settles.
  await page.waitForTimeout(350)
}

// The four state counts share one top, one height and one width, and span the panel's inner width;
// the panel's buttons share one top and height.
async function expectCountsAligned(page: Page) {
  const panel = page.getByTestId('supply-order-cards')
  const cells = await Promise.all(['unused', 'redeemed', 'expired', 'revoked'].map(state => box(panel.getByTestId(`supply-order-count-${state}`))))
  for (const cell of cells) {
    expect(Math.abs(cell.y - cells[0]!.y)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(cell.height - cells[0]!.height)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(cell.width - cells[0]!.width)).toBeLessThanOrEqual(0.5)
  }
  const buttons = await Promise.all(['supply-order-view-batch', 'supply-order-fetch-codes'].map(async id => {
    const locator = panel.getByTestId(id)
    return await locator.count() ? box(locator) : null
  }))
  const shown = buttons.filter(value => value !== null)
  for (const button of shown) {
    expect(Math.abs(button.y - shown[0]!.y)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(button.height - shown[0]!.height)).toBeLessThanOrEqual(0.5)
  }
  const last = cells[cells.length - 1]!
  const lastButton = shown[shown.length - 1]!
  expect(Math.abs(last.x + last.width - (lastButton.x + lastButton.width))).toBeLessThanOrEqual(0.5)
}

for (const viewport of [DESKTOP, PHONE]) {
  const phone = viewport.width < 640

  test.describe(`agent supply orders at ${viewport.width}px`, () => {
    test.beforeEach(async ({ page }) => {
      await page.setViewportSize(viewport)
    })

    test('lists his orders with only the detail action', async ({ page }) => {
      await mockAgentPortal(page)
      await page.goto('/agent-portal/supply')

      if (phone) {
        const cards = page.getByTestId('agent-supply-mobile-card')
        await expect(cards).toHaveCount(2)
        for (const index of [0, 1]) await expect(cards.nth(index).getByRole('button')).toHaveText(['详情'])
      } else {
        const rows = page.getByTestId('agent-supply-desktop-row')
        await expect(rows).toHaveCount(2)
        for (const index of [0, 1]) {
          await expect(rows.nth(index).getByTestId('agent-supply-desktop-actions').getByRole('button')).toHaveCount(1)
        }
      }
      await expect(page.getByRole('button', { name: '处理' })).toHaveCount(0)
      await expectNoHorizontalOverflow(page)
      if (phone) await expectNoWrap(page, 'agent supply list')
    })

    test('shows a processed order by state and fetches its numbers each time he asks', async ({ page }) => {
      const calls = await mockAgentPortal(page)
      await page.goto('/agent-portal/supply')
      await openDetail(page, 0, phone)

      const panel = page.getByTestId('supply-order-cards')
      await expect(panel.getByTestId('supply-order-cards-total')).toHaveText(/共\s*20\s*张/)
      await expect(panel.getByTestId('supply-order-count-unused')).toContainText('14')
      await expect(page.getByText('7K2QD-9XWMA-3PH8N-TZ4RB')).toHaveCount(0)
      await expectCountsAligned(page)
      await expectNoHorizontalOverflow(page)
      if (phone) await expectNoWrap(page, 'agent supply detail')

      await panel.getByTestId('supply-order-fetch-codes').click()
      const dialog = page.getByTestId('supply-order-codes-dialog')
      await expect(dialog.getByTestId('supply-order-codes-list').locator('li')).toHaveText(codes)
      await page.waitForTimeout(350)
      await expect(dialog.getByTestId('supply-order-codes-summary')).toContainText('还能兑换 3 张')
      // It opens over the order detail: of two dialogs on the same layer, the later one paints on top.
      expect(await page.evaluate(() => {
        const [codesDialog, ...others] = [document.querySelector('[data-testid="supply-order-codes-dialog"]'), ...document.querySelectorAll('[role="dialog"]')]
        return others.filter(other => other !== codesDialog).every(other => Boolean(other.compareDocumentPosition(codesDialog!) & Node.DOCUMENT_POSITION_FOLLOWING))
      })).toBe(true)
      const footer = await Promise.all(['supply-order-codes-download', 'supply-order-codes-copy', 'supply-order-codes-done'].map(id => box(dialog.getByTestId(id))))
      for (const button of footer) {
        expect(Math.abs(button.y - footer[0]!.y)).toBeLessThanOrEqual(0.5)
        expect(Math.abs(button.height - footer[0]!.height)).toBeLessThanOrEqual(0.5)
      }
      // The list and the footer share the body's edges.
      const [list, body] = [await box(dialog.getByTestId('supply-order-codes-list')), await box(dialog.getByTestId('supply-order-codes-body'))]
      expect(Math.abs(list.x - body.x)).toBeLessThanOrEqual(0.5)
      expect(Math.abs(list.x + list.width - (body.x + body.width))).toBeLessThanOrEqual(0.5)
      await expectNoHorizontalOverflow(page)
      if (phone) await expectNoWrap(page, 'agent supply codes')
      expect(calls.codes).toBe(1)

      await dialog.getByTestId('supply-order-codes-done').click()
      await expect(dialog).toBeHidden()
      await panel.getByTestId('supply-order-fetch-codes').click()
      await expect(page.getByTestId('supply-order-codes-list').locator('li')).toHaveCount(3)
      expect(calls.codes).toBe(2)
      await page.getByTestId('supply-order-codes-done').click()

      await panel.getByTestId('supply-order-view-batch').click()
      await expect(page).toHaveURL(/\/agent-portal\/cards\?batch=b-done$/)
    })

    test('says when no card is left to fetch', async ({ page }) => {
      await mockAgentPortal(page, [])
      await page.goto('/agent-portal/supply')
      await openDetail(page, 0, phone)
      await page.getByTestId('supply-order-fetch-codes').click()

      const empty = page.getByTestId('supply-order-codes-empty')
      await expect(empty).toContainText('没有还能兑换的卡')
      await expect(empty).toContainText('这张单的卡都已兑换、吊销或过期')
      await expect(page.getByTestId('supply-order-codes-copy')).toHaveCount(0)
      if (phone) await expectNoWrap(page, 'agent supply codes empty')
    })

    test('creates his own order with a product picker as wide as the fields below it', async ({ page }) => {
      await mockAgentPortal(page)
      await page.goto('/agent-portal/supply')
      await page.getByTestId(phone ? 'agent-supply-mobile-create-button' : 'agent-supply-desktop-create-button').click()

      const dialog = page.getByTestId('agent-supply-create-dialog')
      await expect(dialog.locator('#agent-supply-order-product-trigger')).toBeVisible()
      await expect(dialog.locator('#agent-supply-order-agent-trigger')).toHaveCount(0)
      await page.waitForTimeout(350)
      const [product, quantity, remark] = await Promise.all(['#agent-supply-order-product-trigger', '#agent-supply-order-quantity', '#agent-supply-order-remark'].map(selector => box(dialog.locator(selector))))
      expect(Math.abs(product.x - quantity.x)).toBeLessThanOrEqual(0.5)
      expect(Math.abs(product.x + product.width - (remark.x + remark.width))).toBeLessThanOrEqual(0.5)
      if (!phone) {
        // Quantity and remark share one row: same top and height.
        expect(Math.abs(quantity.y - remark.y)).toBeLessThanOrEqual(0.5)
        expect(Math.abs(quantity.height - remark.height)).toBeLessThanOrEqual(0.5)
      }
      expect(Math.abs(product.height - quantity.height)).toBeLessThanOrEqual(0.5)
      await expectNoHorizontalOverflow(page)
      if (phone) await expectNoWrap(page, 'agent supply create')
    })

    test('offers neither batch nor numbers before the order is processed', async ({ page }) => {
      await mockAgentPortal(page)
      await page.goto('/agent-portal/supply')
      await openDetail(page, 1, phone)

      await expect(page.getByTestId('supply-order-cards')).toHaveCount(0)
      await expect(page.getByTestId('supply-order-fetch-codes')).toHaveCount(0)
      if (phone) await expectNoWrap(page, 'agent supply pending detail')
    })
  })

  test.describe(`owner supply management at ${viewport.width}px`, () => {
    test.beforeEach(async ({ page }) => {
      await page.setViewportSize(viewport)
    })

    test('shows the counts and the batch without fetching numbers', async ({ page }) => {
      await mockOwnerConsole(page)
      await page.goto('/agent/supply')
      await openDetail(page, 0, phone)

      const panel = page.getByTestId('supply-order-cards')
      await expect(panel.getByTestId('supply-order-count-revoked')).toContainText('1')
      await expect(panel.getByTestId('supply-order-fetch-codes')).toHaveCount(0)
      await expectCountsAligned(page)
      await expectNoHorizontalOverflow(page)
      if (phone) await expectNoWrap(page, 'owner supply detail')

      await panel.getByTestId('supply-order-view-batch').click()
      await expect(page).toHaveURL(/\/license\/cards\?batch=b-done$/)
    })

    if (!phone) {
      test('processing answers with the minted count only', async ({ page }) => {
        const calls = await mockOwnerConsole(page)
        await page.goto('/agent/supply')
        await page.getByTestId('agent-supply-desktop-row').nth(1).getByRole('button', { name: '处理' }).click()
        await expect(page.getByText('已铸 5 张，游商在供货订单里取卡号')).toBeVisible()
        expect(calls.process).toBe(1)
      })
    }
  })
}
