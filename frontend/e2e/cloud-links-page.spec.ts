import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectDividerGaps, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// The hosted links tab of 动态配置 lists a line's links with their address on one line; links are
// created and edited in a form dialog, opened in a new tab, and phones keep every line of text unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const links = [
  { entry_id: 'l-1', key: 'tutorial.intro', target_url: 'https://cdn.example.com/videos/2026/getting-started-with-the-editor-in-ten-minutes.mp4', required_feat: 'pro', note: '入门视频，放在 CDN 上', updated_at: '2026-10-01T08:00:00Z' },
  { entry_id: 'l-2', key: 'download.latest.windows.installer.with.a.long.name', target_url: 'https://dl.example.com/app-2.1.zip', required_feat: '', note: '', updated_at: '2026-09-30T08:00:00Z' },
]

async function mockApi(page: Page, cloudEnabled = true) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active', cloud_enabled: cloudEnabled }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', status: 'active', cloud_enabled: cloudEnabled },
      '/api/v1/cloud/links': { items: links, max_entries: 200, max_url_chars: 2048, max_key_chars: 64, max_note_chars: 100 },
      '/api/v1/cloud/vars': { items: [], max_keys: 100, max_value_bytes: 4096, max_key_chars: 64, max_note_chars: 100 },
      '/api/v1/lines/e2e-app/feat-codes': { feat_codes: ['pro'] },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function focused(page: Page) {
  return page.evaluate(() => {
    const element = document.activeElement as HTMLElement | null
    if (!element) return ''
    return element.getAttribute('data-testid') || element.id || element.getAttribute('aria-label') || element.textContent?.trim() || element.tagName
  })
}

test('the list lines up with the search and the dialog follows the form dialog rules on desktop', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(DESKTOP)
  // Reached from the variables tab: the tab lands in the address and the list swaps in place.
  await page.goto('/cloud/config')
  await page.getByTestId('cloud-config-tab-links').click()
  await expect(page).toHaveURL(/\/cloud\/config\?tab=links$/)
  await expect(page.getByTestId('link-host-row')).toHaveCount(2)
  await expect(page.getByTestId('cloud-config-tab-links')).toHaveAttribute('aria-selected', 'true')
  await expect(page.locator('[data-page-tabs-list]').getByRole('tab', { name: '动态配置' })).toHaveAttribute('aria-selected', 'true')

  const tabs = (await page.getByTestId('cloud-config-tabs').boundingBox())!
  const search = (await page.getByTestId('list-search-field').boundingBox())!
  const card = (await page.getByTestId('link-host-card').boundingBox())!
  expect(Math.round(tabs.x)).toBe(Math.round(card.x))
  expect(Math.round(search.x + search.width)).toBe(Math.round(card.x + card.width))
  expect(Math.round(tabs.y)).toBe(Math.round(search.y))
  const cellEdges = await page.getByTestId('link-host-row-grid').evaluateAll(grids => grids.map(grid =>
    Array.from(grid.children).filter(cell => getComputedStyle(cell).display !== 'none').map(cell => Math.round(cell.getBoundingClientRect().left))))
  for (const edges of cellEdges) expect(edges).toEqual(cellEdges[0])
  const open = page.getByTestId('link-host-open').first()
  await expect(open).toHaveAttribute('target', '_blank')
  await expect(open).toHaveAttribute('rel', 'noopener noreferrer')

  await page.getByTestId('link-host-create-button').click()
  const dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  await expectHeaderRow(dialog, 'link-host-form', { bodyEdge: dialog.getByTestId('link-host-form-lock') })
  await expectControlRow([dialog.getByTestId('link-host-form-key'), dialog.getByTestId('link-host-form-lock')], 32)
  const footer = dialog.getByTestId('link-host-form-submit').locator('..')
  await expectControlRow([footer.getByRole('button', { name: '取消' }), dialog.getByTestId('link-host-form-submit')], 32)
  await expectDividerGaps(dialog.getByTestId('link-host-form-header'), dialog.getByTestId('link-host-form-body'), footer)

  await expect.poll(() => focused(page)).toBe('link-host-form-key')
  const ring: string[] = []
  for (let step = 0; step < 7; step++) {
    await page.keyboard.press('Tab')
    ring.push(await focused(page))
  }
  expect(ring).toEqual(['link-host-form-lock', 'link-host-form-url', 'link-host-form-note', '取消', 'link-host-form-submit', 'link-host-form-close', 'link-host-form-key'])
})

test('phones keep every line of the page and its dialogs on one line', async ({ page }) => {
  await mockApi(page, false)
  await page.setViewportSize(PHONE)
  await page.goto('/cloud/config?tab=links')
  await expect(page.getByTestId('link-host-row')).toHaveCount(2)
  expect(await page.getByTestId('link-host-cloud-off').innerText()).toBe('云端服务已关闭，终端取不到链接')
  await expectNoWrappedText(page.getByTestId('cloud-config-page'))
  const overflow = await page.getByTestId('link-host-row').evaluateAll(rows => rows.filter(row => {
    const box = row.getBoundingClientRect()
    return Array.from(row.querySelectorAll('p')).some(p => p.getBoundingClientRect().right > box.right + 0.5)
  }).length)
  expect(overflow).toBe(0)

  await page.getByTestId('link-host-mobile-create-button').click()
  const dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  await expect(dialog.getByTestId('link-host-form-description')).toBeHidden()
  await expectControlRow([dialog.getByTestId('link-host-form-key')], 36)
  await dialog.getByTestId('link-host-form-url').fill('ftp://files.example.com/a.zip')
  await expect(dialog.getByTestId('link-host-form-url-invalid')).toBeVisible()
  await expectNoWrappedText(dialog)
  await page.keyboard.press('Escape')

  await page.getByTestId('link-host-mobile-menu').first().click()
  await page.getByTestId('link-host-mobile-delete').click()
  const confirm = page.getByTestId('link-host-delete-dialog')
  await waitForDialogSettled(confirm)
  await expect(confirm).toContainText('删后终端取不到，重建可恢复')
  await expectNoWrappedText(confirm)
})
