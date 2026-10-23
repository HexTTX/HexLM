import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectDividerGaps, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// The dynamic configuration page lists a line's own keys with their value on one line; keys are
// created and edited in a form dialog, and phones keep every line of text unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const entries = [
  { entry_id: 'v-1', key: 'ad.home', value: '{"text":"双十一特惠，全场八折起","img":"https://cdn.example.com/banner/2026-11-11.png","link":"https://shop.example.com/sale"}', required_feat: 'pro', note: '首页广告位', updated_at: '2026-10-01T08:00:00Z' },
  { entry_id: 'v-2', key: 'feature.beta.switch.for.the.long.named.key', value: 'on', required_feat: '', note: '', updated_at: '2026-09-30T08:00:00Z' },
  { entry_id: 'v-3', key: 'tutorial.version', value: '3', required_feat: 'export', note: '教程版本号，客户端比对后提示更新', updated_at: '2026-09-29T08:00:00Z' },
]

async function mockApi(page: Page, cloudEnabled = true) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active', cloud_enabled: cloudEnabled }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', status: 'active', cloud_enabled: cloudEnabled },
      '/api/v1/cloud/vars': { items: entries, max_keys: 200, max_value_bytes: 16384, max_key_chars: 64, max_note_chars: 100 },
      '/api/v1/cloud/vars/user-keys': { count: 3 },
      '/api/v1/lines/e2e-app/feat-codes': { feat_codes: ['export', 'pro'] },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function openDialog(page: Page, trigger: () => Promise<void>) {
  await trigger()
  const dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  return dialog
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
  await page.goto('/cloud/config')
  await expect(page.getByTestId('cloud-var-row')).toHaveCount(3)

  // The module keeps five pages on one row now that hosted links are a tab of this page.
  const pageTabs = page.locator('[data-page-tabs-list]').getByRole('tab')
  await expect(pageTabs).toHaveText(['云端函数', '动态配置', '消息推送', '云端存档', '遥测查询'])
  const pageTabTops = await pageTabs.evaluateAll(tabs => tabs.map(tab => Math.round(tab.getBoundingClientRect().top)))
  expect(new Set(pageTabTops).size).toBe(1)

  // The variables and links tabs open the row; the search fills the rest, and together they span the list.
  const tabs = (await page.getByTestId('cloud-config-tabs').boundingBox())!
  const search = (await page.getByTestId('list-search-field').boundingBox())!
  const list = (await page.getByTestId('cloud-var-card').boundingBox())!
  expect(Math.round(tabs.x)).toBe(Math.round(list.x))
  expect(Math.round(search.x + search.width)).toBe(Math.round(list.x + list.width))
  expect(Math.round(tabs.y)).toBe(Math.round(search.y))
  expect(Math.round(tabs.height)).toBe(Math.round(search.height))
  await expect(page.getByTestId('cloud-config-tab-vars')).toHaveAttribute('aria-selected', 'true')
  // Every row puts its cells on the same column edges.
  const cellEdges = await page.getByTestId('cloud-var-row-grid').evaluateAll(grids => grids.map(grid =>
    Array.from(grid.children).filter(cell => getComputedStyle(cell).display !== 'none').map(cell => Math.round(cell.getBoundingClientRect().left))))
  for (const edges of cellEdges) expect(edges).toEqual(cellEdges[0])
  // Wide screens show the lock in its own column under the header, not beside the key.
  await expect(page.getByTestId('cloud-var-lock-wide').first()).toHaveText('pro')
  await expect(page.getByTestId('cloud-var-lock').first()).toBeHidden()
  const headerCells = await page.getByTestId('cloud-var-list-header').evaluate(head => Array.from(head.children).map(cell => Math.round(cell.getBoundingClientRect().left)))
  expect(headerCells).toEqual(cellEdges[0])

  const dialog = await openDialog(page, () => page.getByTestId('cloud-var-create-button').click())
  await expectHeaderRow(dialog, 'cloud-var-form', { bodyEdge: dialog.getByTestId('cloud-var-form-lock') })
  await expectControlRow([dialog.getByTestId('cloud-var-form-key'), dialog.getByTestId('cloud-var-form-lock')], 32)
  const footer = dialog.getByTestId('cloud-var-form-submit').locator('..')
  await expectControlRow([footer.getByRole('button', { name: '取消' }), dialog.getByTestId('cloud-var-form-submit')], 32)
  await expectDividerGaps(dialog.getByTestId('cloud-var-form-header'), dialog.getByTestId('cloud-var-form-body'), footer)

  // Opened on the key; Tab walks the fields, the footer and last the close button.
  await expect.poll(() => focused(page)).toBe('cloud-var-form-key')
  const ring: string[] = []
  for (let step = 0; step < 7; step++) {
    await page.keyboard.press('Tab')
    ring.push(await focused(page))
  }
  expect(ring).toEqual(['cloud-var-form-lock', 'cloud-var-form-value', 'cloud-var-form-note', '取消', 'cloud-var-form-submit', 'cloud-var-form-close', 'cloud-var-form-key'])

  await dialog.getByTestId('cloud-var-form-key').fill('theme')
  await dialog.getByTestId('cloud-var-form-value').fill('{"mode": ')
  await expect(dialog.getByTestId('cloud-var-form-json-invalid')).toBeVisible()
  await dialog.getByTestId('cloud-var-form-submit').click()
  const shadow = page.getByTestId('cloud-var-shadow-dialog')
  await expect(shadow).toContainText('已有 3 个用户存了键 theme')
})

test('phones keep every line of the page and its dialogs on one line', async ({ page }) => {
  await mockApi(page, false)
  await page.setViewportSize(PHONE)
  await page.goto('/cloud/config')
  await expect(page.getByTestId('cloud-var-row')).toHaveCount(3)
  expect(await page.getByTestId('cloud-var-cloud-off').innerText()).toBe('云端服务已关闭，终端读不到配置')
  await expectNoWrappedText(page.getByTestId('cloud-config-page'))
  // On phones the tabs take a row of their own above the search, both as wide as the list.
  const tabs = (await page.getByTestId('cloud-config-tabs').boundingBox())!
  const search = (await page.getByTestId('list-search-field').boundingBox())!
  const list = (await page.getByTestId('cloud-var-card').boundingBox())!
  expect(tabs.y + tabs.height).toBeLessThanOrEqual(search.y)
  for (const box of [tabs, search]) {
    expect(Math.round(box.x)).toBe(Math.round(list.x))
    expect(Math.round(box.width)).toBe(Math.round(list.width))
  }
  // Long keys and values are cut short inside the row instead of running past it.
  const overflow = await page.getByTestId('cloud-var-row').evaluateAll(rows => rows.filter(row => {
    const box = row.getBoundingClientRect()
    return Array.from(row.querySelectorAll('p')).some(p => p.getBoundingClientRect().right > box.right + 0.5)
  }).length)
  expect(overflow).toBe(0)

  const dialog = await openDialog(page, () => page.getByTestId('cloud-var-mobile-create-button').click())
  await expect(dialog.getByTestId('cloud-var-form-description')).toBeHidden()
  await expectControlRow([dialog.getByTestId('cloud-var-form-key')], 36)
  await dialog.getByTestId('cloud-var-form-value').fill('{"mode": ')
  await expectNoWrappedText(dialog)
  await page.keyboard.press('Escape')

  await page.getByTestId('cloud-var-mobile-menu').first().click()
  await page.getByTestId('cloud-var-mobile-delete').click()
  const confirm = page.getByTestId('cloud-var-delete-dialog')
  await waitForDialogSettled(confirm)
  await expect(confirm).toContainText('删后终端读不到，重建可恢复')
  await expectNoWrappedText(confirm)
})
