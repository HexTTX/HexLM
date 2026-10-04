import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectNoWrappedText } from './helpers/dialog-header-row'

// The 网络钩子 tab lists every line with the endpoint that receives its outbound events, edits one
// in place, and lists the events delivered; every column keeps its edges and phones keep each line
// of text unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const lines = [
  {
    app_id: 'line-1', name: '绘图工坊',
    config: { endpoint_url: 'https://hooks.example.com/hexlm/events/very/long/path/for/this/line', events: ['SessionOpened', 'PurchaseFulfilled'], enabled: true, updated_at: '2026-10-04T08:00:00Z' },
    last_delivery: { event_type: 'PurchaseFulfilled', at: '2026-10-04T08:05:00Z', status: 'Done', result: '200' },
  },
  {
    app_id: 'line-2', name: '译文助手专业版长线名',
    config: { endpoint_url: 'https://events.example.org/in', events: ['EnforcementApplied'], enabled: true, paused_until: '2099-01-01T00:00:00Z', updated_at: '2026-10-04T08:00:00Z' },
    last_delivery: { event_type: 'EnforcementApplied', at: '2026-10-04T08:10:00Z', status: 'Pending', result: '连不上对方' },
  },
  { app_id: 'line-3', name: '笔记', config: null, last_delivery: null },
]

const deliveries = [
  { event_id: 'evt_3f1c0a9b7e2d4c5f8a6b1e0d9c8b7a65', app_id: 'line-1', event_type: 'PurchaseFulfilled', status: 'Done', attempts: 1, last_attempt_at: '2026-10-04T08:05:00Z', last_result: '200', created_at: '2026-10-04T08:05:00Z' },
  { event_id: 'evt_9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d', app_id: 'line-2', event_type: 'EnforcementApplied', status: 'Pending', attempts: 2, next_retry_at: '2026-10-04T08:20:00Z', last_attempt_at: '2026-10-04T08:10:00Z', last_result: '连不上对方', created_at: '2026-10-04T08:09:00Z' },
  { event_id: 'evt_0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e', app_id: 'line-2', event_type: 'SessionOpened', status: 'Dead', attempts: 8, last_attempt_at: '2026-10-04T07:00:00Z', last_result: '对方回了 500', created_at: '2026-10-03T07:00:00Z' },
]

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'line-1', name: '绘图工坊', status: 'active' }],
      '/api/v1/system/webhooks': { lines, event_types: [] },
      '/api/v1/system/webhook-deliveries': { items: deliveries, next_cursor: 'more' },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function edges(locator: Locator) {
  return locator.evaluateAll(elements => elements.map(element => {
    const box = element.getBoundingClientRect()
    return { left: Math.round(box.left), right: Math.round(box.right), top: box.top, height: box.height }
  }))
}

async function noSidewaysScroll(page: Page) {
  const viewport = await page.evaluate(() => ({ clientWidth: document.documentElement.clientWidth, scrollWidth: document.documentElement.scrollWidth }))
  expect(viewport.scrollWidth).toBe(viewport.clientWidth)
}

async function textInside(rows: Locator) {
  return rows.evaluateAll(elements => elements.filter(row => {
    const box = row.getBoundingClientRect()
    return Array.from(row.querySelectorAll('p, span')).some(element => {
      const rect = element.getBoundingClientRect()
      return rect.width > 0 && rect.right > box.right + 0.5
    })
  }).length)
}

test('lines, the config page and the delivery log keep their columns on desktop', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(DESKTOP)
  await page.goto('/system/settings?tab=webhooks')
  await expect(page.getByTestId('system-webhook-row')).toHaveCount(3)
  await expect(page.getByTestId('system-settings-tab-webhooks')).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByTestId('system-webhook-state')).toHaveText(['启用', '暂停投递'])
  await expect(page.getByTestId('system-webhooks-footer-count')).toHaveText('已配 2 / 3 条线', { useInnerText: true })
  await expect(page.getByTestId('system-webhooks-deliveries-button')).toBeVisible()

  // Every row puts its cells on the same edges, the unconfigured line included.
  const cells = await page.getByTestId('system-webhook-row').evaluateAll(rows => rows.map(row =>
    Array.from(row.children).filter(cell => getComputedStyle(cell).display !== 'none').slice(0, 5).map(cell => {
      const box = cell.getBoundingClientRect()
      return [Math.round(box.left), Math.round(box.right)]
    })))
  for (const row of cells) expect(row).toEqual(cells[0])
  const rowHeights = await page.getByTestId('system-webhook-row').evaluateAll(rows => rows.map(row => row.clientHeight))
  for (const height of rowHeights) expect(height).toBe(rowHeights[0])
  expect(await textInside(page.getByTestId('system-webhook-row'))).toBe(0)
  await noSidewaysScroll(page)

  // The config page: the address and the status share a row; the event tiles line up.
  await page.getByTestId('system-webhook-edit').first().click()
  await expect(page.getByTestId('system-webhook-form-page')).toBeVisible()
  await expect(page.getByTestId('system-webhook-form-endpoint')).toHaveValue(lines[0]!.config!.endpoint_url)
  await expectControlRow([page.getByTestId('system-webhook-form-endpoint')], 36)
  const tiles = await edges(page.locator('[data-testid^="system-webhook-form-event-"]'))
  expect(tiles).toHaveLength(7)
  for (const tile of tiles) expect(Math.abs(tile.height - tiles[0]!.height)).toBeLessThanOrEqual(0.5)
  await expectControlRow([page.getByTestId('system-webhook-form-test-event'), page.getByTestId('system-webhook-form-test')], 32)
  await expectControlRow([page.getByTestId('system-webhook-form-rotate')], 32)
  await expect(page.getByTestId('system-webhook-form-save')).toHaveText('保存')
  await expectNoWrappedText(page.getByTestId('system-webhook-form-page'))
  await noSidewaysScroll(page)

  // The delivery log: the toolbar is one row; status, time and the redeliver column line up.
  await page.goto('/system/settings?tab=webhooks&view=deliveries')
  await expect(page.getByTestId('system-webhook-delivery-row')).toHaveCount(3)
  await expectControlRow([
    page.getByTestId('system-webhook-deliveries-search'), page.getByTestId('system-webhook-deliveries-line'),
    page.getByTestId('system-webhook-deliveries-event'), page.getByTestId('system-webhook-deliveries-status'),
  ], 36)
  const statuses = await edges(page.getByTestId('system-webhook-delivery-status'))
  for (const status of statuses) expect(status.right).toBe(statuses[0]!.right)
  await expect(page.getByTestId('system-webhook-delivery-redeliver')).toHaveCount(1)
  expect(await textInside(page.getByTestId('system-webhook-delivery-row'))).toBe(0)
  await expect(page.getByTestId('system-webhook-deliveries-more')).toBeVisible()
  await noSidewaysScroll(page)
})

test('phones keep every line of the tab, the config page and the log unbroken', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(PHONE)
  await page.goto('/system/settings?tab=webhooks')
  await expect(page.getByTestId('system-webhook-row')).toHaveCount(3)
  await expect(page.getByTestId('system-webhooks-inline-deliveries-button')).toBeVisible()
  await expectNoWrappedText(page.getByTestId('system-webhooks-page'))
  expect(await textInside(page.getByTestId('system-webhook-row'))).toBe(0)
  await expect(page.getByTestId('system-webhook-mobile-menu')).toHaveCount(2)
  await expect(page.getByTestId('system-webhook-mobile-configure')).toHaveCount(1)
  await noSidewaysScroll(page)

  await page.goto('/system/settings?tab=webhooks&view=edit&id=line-1')
  await expect(page.getByTestId('system-webhook-form-page')).toBeVisible()
  await expectControlRow([page.getByTestId('system-webhook-form-endpoint')], 36)
  await expectNoWrappedText(page.getByTestId('system-webhook-form-page'))
  await noSidewaysScroll(page)

  await page.goto('/system/settings?tab=webhooks&view=deliveries')
  await expect(page.getByTestId('system-webhook-delivery-row')).toHaveCount(3)
  await expectControlRow([
    page.getByTestId('system-webhook-deliveries-line'), page.getByTestId('system-webhook-deliveries-event'),
    page.getByTestId('system-webhook-deliveries-status-select'),
  ], 36)
  await expectNoWrappedText(page.getByTestId('system-webhook-deliveries-page'))
  expect(await textInside(page.getByTestId('system-webhook-delivery-row'))).toBe(0)
  await noSidewaysScroll(page)
})
