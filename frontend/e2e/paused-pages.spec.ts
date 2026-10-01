import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectNoWrappedText } from './helpers/dialog-header-row'

// The commerce pages taken offline while the store is rebuilt keep their menu entries and open a
// paused card inside their tab bar; on a phone neither its title nor its reason wraps.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const ADMIN_PAUSED = [
  { path: '/market/products', title: '商品定价正在重做', phone: '新的价目表随后上线，旧商品已下线。' },
  { path: '/market/orders', title: '交易订单正在重做', phone: '旧订单已下线，新订单页随后台开单上线。' },
  { path: '/market/promotions', title: '优惠活动正在重做', phone: '优惠券与促销等新商城做好后再接上。' },
  { path: '/audit/sales', title: '销售流水正在重做', phone: '新流水随交易订单一起上线。' },
  { path: '/agent/supply', title: '供货管理正在重做', phone: '改为批发进卡：会长开批发单、登记收款后铸卡。' },
  { path: '/agent/audit', title: '提卡审计正在重做', phone: '并入批发进卡，随它一起上线。' },
  { path: '/agent/ledger', title: '代理流水正在重做', phone: '改为佣金结算，随游商分销一起上线。' },
]

const AGENT_PAUSED = [
  { path: '/agent-portal/products', title: '商品目录正在重做', phone: '批发价目随批发进卡一起上线。' },
  { path: '/agent-portal/supply', title: '供货订单正在重做', phone: '改为批发进卡，随游商分销一起上线。' },
  { path: '/agent-portal/sales', title: '销售流水正在重做', phone: '随游商分销一起上线。' },
  { path: '/agent-portal/balance', title: '资金明细已停用', phone: '余额供货已停用，批发改为线下付款。' },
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

async function mockAgentSession(page: Page) {
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-agent-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({ json: { id: 'e2e-agent', username: 'E2E Agent', role: 'agent', granted_cfg: [] } }))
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
  await page.goto('/market/orders')

  const tabs = page.locator('[data-page-tabs-list]')
  await expect(tabs.getByRole('tab')).toHaveText(['商品定价', '优惠活动', '交易订单'])
  await expect(tabs.getByRole('tab', { name: '交易订单' })).toHaveAttribute('data-state', 'active')
  const card = await expectPausedCard(page, '交易订单正在重做', '旧订单已随商城改版下线，新订单页随后台开单一起上线。')
  await expect(page.getByTestId('admin-route-stage').getByTestId('paused-page')).toHaveCount(1)
  // A paused page reads no application, so the toolbar offers no app selector.
  await expect(page.locator('[data-app-filter-row]')).toHaveCount(0)

  // The card sits centered in the stage below the tabs.
  const [tabsBox, cardBox, stageBox] = await Promise.all([tabs.boundingBox(), card.boundingBox(), page.getByTestId('admin-route-stage').boundingBox()])
  expect(cardBox!.y).toBeGreaterThan(tabsBox!.y + tabsBox!.height)
  expect(Math.abs(cardBox!.x + cardBox!.width / 2 - (stageBox!.x + stageBox!.width / 2))).toBeLessThanOrEqual(1)

  await tabs.getByRole('tab', { name: '优惠活动' }).click()
  await expect(page).toHaveURL(/\/market\/promotions$/)
  await expectPausedCard(page, '优惠活动正在重做', '优惠券与促销等新商城做好后再接上。')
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

test('phones keep every agent portal paused title and reason on one line', async ({ page }) => {
  await mockAgentSession(page)
  await mockApi(page)
  await page.setViewportSize(PHONE)

  for (const paused of AGENT_PAUSED) {
    await page.goto(paused.path)
    const card = await expectPausedCard(page, paused.title, paused.phone)
    await expectNoWrappedText(card)
    await expect(page.locator('[data-app-filter-row]')).toHaveCount(0)
  }
})
