import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectNoWrappedText } from './helpers/dialog-header-row'

// The commerce pages taken offline while the store is rebuilt keep their menu entries and open a
// paused card inside their tab bar; on a phone neither its title nor its reason wraps.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const ADMIN_PAUSED = [
  { path: '/market/promotions', title: '优惠活动正在重做', phone: '优惠券与促销等新商城做好后再接上。' },
]

async function mockApi(page: Page, requested: string[] = []) {
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    requested.push(path)
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/agent/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function expectPausedCard(page: Page, title: string, description: string) {
  const card = page.getByTestId('paused-page')
  await expect(card).toBeVisible()
  await expect(card.getByTestId('paused-page-title')).toHaveText(title)
  await expect(card.getByTestId('paused-page-description')).toHaveText(description, { useInnerText: true })
  return card
}

test('a paused page opens inside its tab bar on desktop and asks the server for nothing of its own', async ({ page }) => {
  const requested: string[] = []
  await mockAuthenticatedAdminSession(page)
  await mockApi(page, requested)
  await page.setViewportSize(DESKTOP)
  await page.goto('/market/promotions')

  const tabs = page.locator('[data-page-tabs-list]')
  await expect(tabs.getByRole('tab')).toHaveText(['商品定价', '商城公告', '优惠活动', '交易订单', '退款审批'])
  await expect(tabs.getByRole('tab', { name: '优惠活动' })).toHaveAttribute('data-state', 'active')
  const card = await expectPausedCard(page, '优惠活动正在重做', '优惠券与促销等新商城做好后再接上。')
  await expect(page.getByTestId('admin-route-stage').getByTestId('paused-page')).toHaveCount(1)
  // A paused page reads no application, so the toolbar offers no app selector.
  await expect(page.locator('[data-app-filter-row]')).toHaveCount(0)

  // The card sits centered in the stage below the tabs.
  const [tabsBox, cardBox, stageBox] = await Promise.all([tabs.boundingBox(), card.boundingBox(), page.getByTestId('admin-route-stage').boundingBox()])
  expect(cardBox!.y).toBeGreaterThan(tabsBox!.y + tabsBox!.height)
  expect(Math.abs(cardBox!.x + cardBox!.width / 2 - (stageBox!.x + stageBox!.width / 2))).toBeLessThanOrEqual(1)
  expect(requested.filter(path => /\/(market|promotions|sales|agents\/(supply|ledger|audit))/.test(path))).toEqual([])
})

test('phones keep every admin paused title and reason on one line and drop the empty control row', async ({ page }) => {
  await mockAuthenticatedAdminSession(page)
  await mockApi(page)
  await page.setViewportSize(PHONE)

  for (const paused of ADMIN_PAUSED) {
    await page.goto(paused.path)
    const card = await expectPausedCard(page, paused.title, paused.phone)
    await expectNoWrappedText(card)
    await expect(page.locator('#page-header-actions').locator('..')).toBeHidden()
    const viewport = await page.evaluate(() => ({ clientWidth: document.documentElement.clientWidth, scrollWidth: document.documentElement.scrollWidth }))
    expect(viewport.scrollWidth, paused.path).toBe(viewport.clientWidth)
  }
})
