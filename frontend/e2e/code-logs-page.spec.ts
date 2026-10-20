import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

// The send log page: columns that line up across rows on desktop, one card per request on phones,
// a filter row whose controls share one height, and the audit menu tabs that now hold five pages.

const base = {
  created_at: '2026-10-01T02:55:18Z', app_id: 'e2e-app', app_name: '绘图工坊', purpose: 'signup', channel: 'sms',
  sender_name: '主短信', contact_masked: '138****8000', result: 'sent', reason: '',
}
const logs = [
  { ...base, log_id: 'l1' },
  { ...base, log_id: 'l2', channel: 'email', sender_name: '主邮箱', contact_masked: 'a***@example.com', result: 'failed', reason: '535 5.7.8 Error: authentication failed: the password you gave is not accepted by the server' },
  { ...base, log_id: 'l3', purpose: 'recover', channel: 'email', sender_name: '', contact_masked: 'n***@example.com', result: 'skipped' },
  { ...base, log_id: 'l4', result: 'queued' },
]

async function setup(page: Page, width: number, height: number) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const map: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: '绘图工坊', status: 'active' }],
      '/api/v1/system/code-logs': { items: logs, total: logs.length },
      '/api/v1/system/code-logs/stats': { sms: 12, email: 30, failed: 2 },
    }
    await route.fulfill({ json: map[path] ?? {} })
  })
  await page.setViewportSize({ width, height })
}

async function box(locator: Locator) {
  const value = await locator.boundingBox()
  expect(value).not.toBeNull()
  return value!
}

async function expectNoHorizontalOverflow(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0)
}

// Fails on visible text that breaks onto more than one line, measuring the text nodes only.
async function expectNoWrap(page: Page, label: string) {
  await page.waitForTimeout(350)
  const found = await page.evaluate(() => {
    const out: string[] = []
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_ELEMENT)
    while (walker.nextNode()) {
      const element = walker.currentNode as HTMLElement
      const texts = Array.from(element.childNodes).filter(node => node.nodeType === 3 && (node.textContent || '').trim())
      if (!texts.length || !element.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue
      const tops = new Set<number>()
      for (const node of texts) {
        const range = document.createRange()
        range.selectNodeContents(node)
        for (const rect of Array.from(range.getClientRects())) if (rect.width > 0 && rect.height > 0) tops.add(Math.round(rect.top))
      }
      if (tops.size > 1) out.push((element.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 100))
    }
    return out
  })
  expect(found, `wrapped text on ${label}`).toEqual([])
}

test('lines the code requests up in columns on desktop', async ({ page }) => {
  await setup(page, 1440, 900)
  await page.goto('/audit/code-logs')
  const rows = page.getByTestId('code-log-row')
  await expect(rows).toHaveCount(4)

  for (const cell of ['code-log-created-cell', 'code-log-app-cell', 'code-log-purpose-cell', 'code-log-channel-cell', 'code-log-contact-cell', 'code-log-result-cell']) {
    const boxes = await Promise.all([0, 1, 2, 3].map(index => box(rows.nth(index).getByTestId(cell))))
    for (const other of boxes.slice(1)) {
      expect(Math.abs(other.x - boxes[0]!.x), cell).toBeLessThanOrEqual(0.5)
      expect(Math.abs(other.width - boxes[0]!.width), cell).toBeLessThanOrEqual(0.5)
    }
  }
  await expect(rows.nth(1).getByTestId('code-log-result')).toHaveText('发送失败')
  await expect(rows.nth(3).getByTestId('code-log-result')).toHaveText('发送中')
  expect(await page.getByTestId('code-logs-stats').innerText()).toBe('近 30 天 短信 12 条 · 邮件 30 条 · 失败 2 条')

  // The four filters, the contact field and its button share one height and one top.
  const controls = ['code-logs-app-filter', 'code-logs-purpose-filter', 'code-logs-channel-filter', 'code-logs-result-filter', 'code-logs-contact', 'code-logs-search']
  const boxes = await Promise.all(controls.map(id => box(page.getByTestId(id))))
  for (const control of boxes) {
    expect(Math.abs(control.y - boxes[0]!.y)).toBeLessThanOrEqual(0.5)
    expect(Math.round(control.height)).toBe(Math.round(boxes[0]!.height))
  }

  // The send log sits among the audit records, and the five audit pages share one row.
  const tabs = page.locator('[data-page-tabs-list]').getByRole('tab')
  await expect(tabs).toHaveText(['销售流水', '对账差异', '脚本错误', '发码记录', '操作日志'])
  const tops = await Promise.all([0, 1, 2, 3, 4].map(async index => (await box(tabs.nth(index))).y))
  expect(new Set(tops.map(Math.round)).size).toBe(1)
  await expectNoHorizontalOverflow(page)
})

test('keeps the send log on one line per field at phone width', async ({ page }) => {
  await setup(page, 390, 844)
  await page.goto('/audit/code-logs')
  await expect(page.getByTestId('code-log-row')).toHaveCount(4)
  expect(await page.getByTestId('code-logs-stats').innerText()).toBe('短信 12 · 邮件 30 · 失败 2')
  await expectNoWrap(page, 'send log')
  await expectNoHorizontalOverflow(page)

  const tabs = page.locator('[data-page-tabs-list]').getByRole('tab')
  const tops = await Promise.all([0, 1, 2, 3, 4].map(async index => (await box(tabs.nth(index))).y))
  expect(new Set(tops.map(Math.round)).size, 'five menu tabs fit one row').toBe(1)
})
