import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

const version = (overrides: Record<string, unknown>) => ({
  version_id: 'vr-8kQm-2xTz', app_id: 'e2e-app', version_number: '1.2.0', version_code: 120, public_key: 'hlmv1:key',
  status: 'active', platform: 'windows', title: '新增图层分组', notes: '图层可以分组折叠；修复导出 PNG 偶发空白。',
  download_url: '', digest: '', size_bytes: 0, min_version_code: 0, code_sign_fp: '', created_at: '2026-09-26T08:00:00Z',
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
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account,card', billing_mode: 'time' },
      '/api/v1/apps/e2e-app/versions': { items },
    }
    await route.fulfill({ json: map[path] ?? {} })
  })
  await page.setViewportSize({ width: 390, height: 844 })
}

// Fails on visible text that breaks onto more than one line, measuring the text nodes only. Free
// text the owner typed (version notes) may wrap and is left out.
async function wrapped(page: Page, label: string) {
  await page.waitForTimeout(350)
  const found = await page.evaluate(() => {
    const out: string[] = []
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_ELEMENT)
    while (walker.nextNode()) {
      const el = walker.currentNode as HTMLElement
      if (el.closest('[data-testid="app-version-notes"]')) continue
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

// On phones the version tab and its dialogs keep their text on one line; long desktop wording gets a
// shorter phone version instead of wrapping.
test('keeps version management text on one line at phone width', async ({ page }) => {
  items = []
  await setup(page)
  await page.goto('/apps/info?id=e2e-app&tab=versions')
  await page.getByTestId('app-version-empty').waitFor()
  await wrapped(page, 'empty list and form')

  items = [version({}), version({ version_id: 'vr-3Nd8-FgTq', version_number: '1.0.0', version_code: 100, status: 'revoked', platform: 'all', title: '', notes: '' })]
  await page.reload()
  await page.getByTestId('app-version-row').first().waitFor()
  expect(await page.getByTestId('app-version-list').getAttribute('data-layout')).toBe('card')
  await wrapped(page, 'list and form')

  await page.getByTestId('app-version-row').first().getByTestId('app-version-revoke').click()
  await page.getByTestId('app-version-revoke-confirm-dialog').waitFor()
  await wrapped(page, 'revoke dialog')
  await page.keyboard.press('Escape')

  await page.getByTestId('app-version-row').nth(1).getByTestId('app-version-delete').click()
  await page.getByTestId('app-version-delete-confirm-dialog').waitFor()
  await wrapped(page, 'delete dialog')
  await page.keyboard.press('Escape')

  await page.getByTestId('app-version-number-input').fill('1.3.0')
  await page.getByTestId('app-version-publish').click()
  await page.getByTestId('app-version-publish-confirm-dialog').waitFor()
  await wrapped(page, 'publish dialog')
})
