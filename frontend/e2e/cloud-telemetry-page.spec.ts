import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectNoWrappedText } from './helpers/dialog-header-row'

// The telemetry page sums events by type above and lists them below; the toolbar keeps the search,
// the type select and the range on one row on desktop, and phones keep every line unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const types = [
  { event_type: 'export', events: 1204, users: 318 },
  { event_type: 'app.start.with.a.rather.long.event.type.name', events: 980, users: 402 },
  { event_type: 'crash', events: 17, users: 9 },
]
const events = [
  { event_id: 'e-1', event_type: 'export', feat_code: 'pro', extra: { format: 'pdf', pages: '12', template: 'quarterly-report-with-a-long-name' }, occurred_at: '2026-10-01T08:30:15Z', ingested_at: '2026-10-01T08:30:16Z', end_user_id: 'eu-alice-0001', user_label: 'alice_from_the_design_team', shared: false },
  { event_id: 'e-2', event_type: 'crash', feat_code: '', extra: {}, occurred_at: '2026-10-01T08:20:00Z', ingested_at: '2026-10-01T08:20:01Z', end_user_id: 'eu-shared', user_label: 'front_desk', shared: true },
]

async function mockApi(page: Page, cloudEnabled = true) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active', cloud_enabled: cloudEnabled }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', status: 'active', cloud_enabled: cloudEnabled },
      '/api/v1/cloud/telemetry/summary': { total: 2201, items: types },
      '/api/v1/cloud/telemetry/events': { items: events, next_cursor: 'next' },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

test('the toolbar sits on one row and the summary lines up with the events on desktop', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(DESKTOP)
  await page.goto('/cloud/telemetry')
  await expect(page.getByTestId('telemetry-event-row')).toHaveCount(2)
  await expect(page.getByRole('tab', { name: '遥测查询' })).toBeVisible()

  const search = (await page.getByTestId('list-search-field').boundingBox())!
  const typeSelect = (await page.getByTestId('telemetry-type-select').boundingBox())!
  const range = (await page.getByTestId('telemetry-range-tabs').boundingBox())!
  for (const control of [typeSelect, range]) {
    expect(Math.round(control.y)).toBe(Math.round(search.y))
    expect(Math.round(control.height)).toBe(Math.round(search.height))
  }
  const summary = (await page.getByTestId('telemetry-summary').boundingBox())!
  const list = (await page.getByTestId('telemetry-events').boundingBox())!
  expect(Math.round(summary.x)).toBe(Math.round(search.x))
  expect(Math.round(range.x + range.width)).toBe(Math.round(summary.x + summary.width))
  expect(Math.round(list.x)).toBe(Math.round(summary.x))
  expect(Math.round(list.width)).toBe(Math.round(summary.width))
  // The events list titles its columns, each title over its column in every row.
  const lefts = (selector: string) => page.locator(selector).evaluateAll(cells => cells.map(cell => Math.round(cell.getBoundingClientRect().left)))
  const titles = await page.getByTestId('telemetry-events-header').evaluate(head => Array.from(head.children).map(cell => Math.round(cell.getBoundingClientRect().left)))
  expect(titles).toHaveLength(5)
  for (const [index, cell] of ['time', 'type', 'feat', 'user', 'extra'].entries()) {
    for (const left of await lefts(`[data-testid="telemetry-event-${cell}-cell"]${cell === 'user' ? ' > div:first-child' : ''}`)) {
      expect(Math.abs(left - titles[index]!), cell).toBeLessThanOrEqual(1)
    }
  }

  const request = page.waitForRequest(req => req.url().includes('/cloud/telemetry/events') && req.url().includes('event_type=crash'))
  await page.getByTestId('telemetry-type-row').filter({ hasText: 'crash' }).click()
  await request
  await expect(page.getByTestId('telemetry-type-row').filter({ hasText: 'crash' })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByTestId('telemetry-event-user').first()).toHaveAttribute('href', '/license/users?user=eu-alice-0001')
})

test('phones keep every line of the page on one line', async ({ page }) => {
  await mockApi(page, false)
  await page.setViewportSize(PHONE)
  await page.goto('/cloud/telemetry')
  await expect(page.getByTestId('telemetry-event-row')).toHaveCount(2)
  expect(await page.getByTestId('telemetry-cloud-off').innerText()).toBe('云端服务已关闭，收不到新埋点')
  await expectNoWrappedText(page.getByTestId('cloud-telemetry-page'))
  const overflow = await page.getByTestId('telemetry-event-row').evaluateAll(rows => rows.filter(row => {
    const box = row.getBoundingClientRect()
    return Array.from(row.querySelectorAll('span, a')).some(item => item.getBoundingClientRect().right > box.right + 0.5)
  }).length)
  expect(overflow).toBe(0)
})
