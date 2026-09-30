import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

const now = Date.now()
const iso = (offsetMs: number) => new Date(now + offsetMs).toISOString()
const session = (overrides: Record<string, unknown>) => ({
  id: 's-1', app_id: 'e2e-app',
  user: { id: 'eu-1', mode: 'account', user_name: 'lin_xiao', email_masked: '', phone_masked: '', dog_serial: null },
  version_id: 'vr-8kQm-2xTz', version_number: '1.2.0', device_id: 'dev-1', device_info: 'Windows 11 专业版',
  ip: '203.0.113.7', location: '上海', carrier: '电信', status: 'online',
  last_heartbeat_at: iso(-30_000), expires_at: iso(330_000), created_at: iso(-3_600_000),
  ...overrides,
})
let items: unknown[] = []

async function setup(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const map: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account,card' },
      '/api/v1/apps/e2e-app/versions': { items: [{ version_id: 'vr-8kQm-2xTz', version_number: '1.2.0', status: 'active' }] },
      '/api/v1/sessions': { items, total: items.length, online_users: 1 },
    }
    await route.fulfill({ json: map[path] ?? {} })
  })
  await page.setViewportSize({ width: 390, height: 844 })
}

// Fails on visible text that breaks onto more than one line, measuring the text nodes only.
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

// On phones the session monitor and its dialog keep their text on one line.
test('keeps session monitor text on one line at phone width', async ({ page }) => {
  items = []
  await setup(page)
  await page.goto('/license/monitor')
  await page.getByTestId('session-empty').waitFor()
  await wrapped(page, 'empty')

  items = [session({}), session({
    id: 's-2', user: { id: 'eu-2', mode: 'onecard', user_name: null, email_masked: '', phone_masked: '', dog_serial: null },
    device_info: '', version_number: '', status: 'lost', last_heartbeat_at: iso(-300_000), expires_at: iso(60_000),
  })]
  await page.reload()
  await page.getByTestId('session-row').first().waitFor()
  expect(await page.getByTestId('session-list').getAttribute('data-layout')).toBe('card')
  await wrapped(page, 'list')

  await page.getByTestId('session-row').first().getByTestId('session-disconnect').click()
  await page.getByTestId('session-disconnect-dialog').waitFor()
  await wrapped(page, 'disconnect dialog')
})

// On wide screens the list is a table: every row's cells start where their column heads start,
// with or without a device, a version name or a place.
test('lines the table rows up under the column heads', async ({ page }) => {
  items = [session({}), session({
    id: 's-2', user: { id: 'eu-2', mode: 'onecard', user_name: null, email_masked: '', phone_masked: '', dog_serial: null },
    device_info: '', version_number: '', location: '', carrier: '', status: 'lost', last_heartbeat_at: iso(-300_000), expires_at: iso(60_000),
  })]
  await setup(page)
  for (const width of [1440, 1100]) {
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/license/monitor')
    await page.getByTestId('session-row').first().waitFor()
    expect(await page.getByTestId('session-list').getAttribute('data-layout')).toBe('table')
    const lefts = await page.evaluate(() => {
      const edges = (element: Element) => Array.from(element.children).map(child => Math.round(child.getBoundingClientRect().left))
      // Cell heights, not row heights: the divider adds a pixel to every row after the first.
      const heights = Array.from(document.querySelectorAll('[data-testid="session-row"]')).map(row => Array.from(row.children).map(cell => Math.round(cell.getBoundingClientRect().height)).join(','))
      return {
        head: edges(document.querySelector('[data-testid="session-list-head"]')!),
        rows: Array.from(document.querySelectorAll('[data-testid="session-row"]')).map(edges),
        heights,
        overflow: document.documentElement.scrollWidth > window.innerWidth,
      }
    })
    for (const row of lefts.rows) expect(row, `row cells at ${width}`).toEqual(lefts.head)
    expect(lefts.heights[1], `cell heights at ${width}`).toBe(lefts.heights[0])
    expect(lefts.overflow).toBe(false)
  }
})
