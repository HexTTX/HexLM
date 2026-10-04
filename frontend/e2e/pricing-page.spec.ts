import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectDividerGaps, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// The price list groups a line's rows by item type with every column on the same edges; rows are
// created and edited in a form dialog, tier bundles in their own dialog, and phones keep every line
// of text unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const editions = [
  { edition_id: 'ed-basic', code: 'basic', name: '基础版', rank: 1 },
  { edition_id: 'ed-flagship', code: 'flagship', name: '旗舰专业版', rank: 2 },
]

const items = [
  { price_id: 'p-1', item_type: 'TIME', item_code: 'Mont', edition_id: '', amount_minor: 3000, currency: 'CNY', channels: ['Store', 'InApp'], updated_at: '2026-10-01T08:00:00Z' },
  { price_id: 'p-2', item_type: 'TIME', item_code: 'Mont', edition_id: 'ed-flagship', amount_minor: 4500, currency: 'CNY', channels: ['Store', 'InApp', 'Direct', 'Wholesale'], updated_at: '2026-10-01T08:00:00Z' },
  { price_id: 'p-3', item_type: 'TIME', item_code: 'Time-Cstm:4320', edition_id: '', amount_minor: 990, currency: 'CNY', channels: ['InApp'], updated_at: '2026-10-01T08:00:00Z' },
  { price_id: 'p-4', item_type: 'TIME', item_code: 'Life', edition_id: '', amount_minor: 99900, currency: 'CNY', channels: ['Store'], updated_at: '2026-10-01T08:00:00Z' },
  { price_id: 'p-5', item_type: 'ReBind', item_code: 'ReBind:10', edition_id: '', amount_minor: 1990, currency: 'CNY', channels: [], updated_at: '2026-10-01T08:00:00Z' },
  { price_id: 'p-6', item_type: 'Freeze', item_code: 'Freeze:15', edition_id: '', amount_minor: 500, currency: 'CNY', channels: ['InApp'], updated_at: '2026-10-01T08:00:00Z' },
  { price_id: 'p-7', item_type: 'FeatCode', item_code: 'Feat:export_pdf_with_watermark_v2', edition_id: '', amount_minor: 100000000, currency: 'CNY', channels: ['Store', 'Direct'], updated_at: '2026-10-01T08:00:00Z' },
]

const featCodes = ['cloud_sync', 'export_pdf', 'export_pdf_with_watermark_v2', 'watermark']

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', status: 'active' },
      '/api/v1/market/prices': {
        items, max_rows: 100, billing_mode: 'time', item_types: ['TIME', 'ReBind', 'Freeze', 'FeatCode', 'BizAd', 'SeatPack'], editions, feat_codes: featCodes,
      },
      '/api/v1/market/tier-features': {
        tiers: { 'Time-Cstm': [], Days: ['trial_bonus'], Week: [], Mont: ['export_pdf', 'cloud_sync'], Seas: [], Year: ['export_pdf', 'cloud_sync', 'watermark'], Life: ['export_pdf_with_watermark_v2'] },
        feat_codes: featCodes,
        max_codes_per_tier: 20,
      },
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

async function edges(locator: Locator) {
  return locator.evaluateAll(elements => elements.map(element => {
    const box = element.getBoundingClientRect()
    return { left: Math.round(box.left), right: Math.round(box.right), top: box.top, bottom: box.bottom }
  }))
}

test('rows and group headers line up and the dialogs follow the form dialog rules on desktop', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(DESKTOP)
  await page.goto('/market/products')
  await expect(page.getByTestId('price-row')).toHaveCount(7)
  await expect(page.getByTestId('price-group-name')).toHaveText(['时长', '换机码', '冻结', '功能买断'])
  await expect(page.getByTestId('price-group-count')).toHaveText(['4 行', '1 行', '1 行', '1 行'])
  await expect(page.getByTestId('price-grant').first()).toHaveText('自定 · 3 天')
  await expect(page.getByTestId('price-footer-count')).toHaveText('共 7 行，上限 100', { useInnerText: true })

  // The search spans the list.
  const search = (await page.getByTestId('list-search-field').boundingBox())!
  const list = (await page.getByTestId('price-card').boundingBox())!
  expect(Math.round(search.x)).toBe(Math.round(list.x))
  expect(Math.round(search.x + search.width)).toBe(Math.round(list.x + list.width))

  // Every row puts its cells on the same column edges, across groups.
  const cellEdges = await page.getByTestId('price-row-grid').evaluateAll(grids => grids.map(grid =>
    Array.from(grid.children).filter(cell => getComputedStyle(cell).display !== 'none').map(cell => {
      const box = cell.getBoundingClientRect()
      return [Math.round(box.left), Math.round(box.right)]
    })))
  for (const row of cellEdges) expect(row).toEqual(cellEdges[0])

  // Group headers start where the row text starts and span the card.
  const headers = await edges(page.getByTestId('price-group-header'))
  const headerIcons = await edges(page.getByTestId('price-group-header').locator('svg'))
  const grants = await edges(page.getByTestId('price-grant'))
  for (const header of headers) {
    expect(header.left).toBe(Math.round(list.x) + 1)
    expect(header.right).toBe(Math.round(list.x + list.width) - 1)
  }
  for (const icon of headerIcons) expect(icon.left).toBe(grants[0]!.left)
  for (const grant of grants) expect(grant.left).toBe(grants[0]!.left)

  // Prices end on one edge; the edit and delete buttons of every row share their columns, and each
  // pair shares its top and bottom.
  const prices = await edges(page.getByTestId('price-amount'))
  for (const price of prices) expect(price.right).toBe(prices[0]!.right)
  const editButtons = await edges(page.getByTestId('price-edit'))
  const deleteButtons = await edges(page.getByTestId('price-delete'))
  editButtons.forEach((edit, index) => {
    const remove = deleteButtons[index]!
    expect(edit.left).toBe(editButtons[0]!.left)
    expect(remove.left).toBe(deleteButtons[0]!.left)
    expect(Math.abs(edit.top - remove.top)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(edit.bottom - remove.bottom)).toBeLessThanOrEqual(0.5)
  })
  // The long feature code is cut short inside its cell.
  const overflow = await page.getByTestId('price-grant-cell').evaluateAll(cells => cells.filter(cell => {
    const box = cell.getBoundingClientRect()
    return Array.from(cell.querySelectorAll('p')).some(p => p.getBoundingClientRect().right > box.right + 0.5)
  }).length)
  expect(overflow).toBe(0)

  const dialog = await openDialog(page, () => page.getByTestId('price-create-button').click())
  await expectHeaderRow(dialog, 'price-form', { bodyEdge: dialog.getByTestId('price-form-price') })
  await expect(dialog.getByTestId('price-form-description')).toHaveText('网店与端内都按这一行现算价格')
  await expectControlRow([dialog.getByTestId('price-form-type')], 32)
  await expectControlRow([dialog.getByTestId('price-form-time-tier'), dialog.getByTestId('price-form-length')], 32)
  await expectControlRow([dialog.getByTestId('price-form-edition'), dialog.getByTestId('price-form-price')], 32)
  await expectControlRow(['Store', 'InApp', 'Direct', 'Wholesale'].map(channel => dialog.getByTestId(`price-form-channel-tile-${channel}`)), 32)
  const footer = dialog.getByTestId('price-form-submit').locator('..')
  await expectControlRow([footer.getByRole('button', { name: '取消' }), dialog.getByTestId('price-form-submit')], 32)
  await expect(dialog.getByTestId('price-form-submit').locator('svg')).toHaveCount(0)
  await expectDividerGaps(dialog.getByTestId('price-form-header'), dialog.getByTestId('price-form-body'), footer)

  // Opened on the type; Tab walks the fields, the footer and last the close button.
  await expect.poll(() => focused(page)).toBe('price-form-type-TIME')
  const ring: string[] = []
  for (let step = 0; step < 11; step++) {
    await page.keyboard.press('Tab')
    ring.push(await focused(page))
  }
  expect(ring).toEqual([
    'price-form-time-tier', 'price-form-edition', 'price-form-price',
    'price-form-channel-Store', 'price-form-channel-InApp', 'price-form-channel-Direct', 'price-form-channel-Wholesale',
    '取消', 'price-form-submit', 'price-form-close', 'price-form-type-TIME',
  ])

  // A custom length brings its own field into the tier row.
  await dialog.getByTestId('price-form-time-tier').click()
  await page.getByRole('option', { name: '自定' }).click()
  await expectControlRow([dialog.getByTestId('price-form-time-tier'), dialog.getByTestId('price-form-minutes')], 32)
  await dialog.getByTestId('price-form-price').fill('1.234')
  await expect(dialog.getByTestId('price-form-price-invalid')).toBeVisible()
  await expectControlRow([dialog.getByTestId('price-form-edition'), dialog.getByTestId('price-form-price')], 32)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)

  // Editing opens on the price; the key fields are read-only.
  const edit = await openDialog(page, () => page.getByTestId('price-edit').nth(2).click())
  await expect(edit.getByTestId('price-form-description')).toHaveText('只改价格与销售入口，已成交的单不变')
  await expect.poll(() => focused(page)).toBe('price-form-price')
  await expect(edit.getByTestId('price-form-edition-readonly')).toHaveText('旗舰专业版')
  await expectControlRow([edit.getByTestId('price-form-type-readonly'), edit.getByTestId('price-form-grant-readonly')], 32)
  await expectControlRow([edit.getByTestId('price-form-edition-readonly'), edit.getByTestId('price-form-price')], 32)
  await expectDividerGaps(edit.getByTestId('price-form-header'), edit.getByTestId('price-form-body'), edit.getByTestId('price-form-submit').locator('..'))
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)

  // The tier dialog keeps the same header row and 8px around every row divider.
  const tiers = await openDialog(page, () => page.getByTestId('price-tier-button').click())
  await expect(tiers.getByTestId('price-tier-row')).toHaveCount(7)
  await expectHeaderRow(tiers, 'price-tier', { bodyEdge: tiers.getByTestId('price-tier-row').first() })
  await expect.poll(() => focused(page)).toBe('price-tier-input-Time-Cstm')
  await expectDividerGaps(tiers.getByTestId('price-tier-header'), tiers.getByTestId('price-tier-body'), tiers.getByTestId('price-tier-submit').locator('..'))
  await tiers.getByTestId('price-tier-input-Mont').focus()
  await expect(tiers.getByTestId('price-tier-suggestion')).toHaveText(['export_pdf_with_watermark_v2', 'watermark'])
})

test('phones keep every line of the page and its dialogs on one line', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(PHONE)
  await page.goto('/market/products')
  await expect(page.getByTestId('price-row')).toHaveCount(7)
  await expectNoWrappedText(page.getByTestId('pricing-page'))
  await expectNoWrappedText(page.getByTestId('price-footer-count'))
  const viewport = await page.evaluate(() => ({ clientWidth: document.documentElement.clientWidth, scrollWidth: document.documentElement.scrollWidth }))
  expect(viewport.scrollWidth).toBe(viewport.clientWidth)
  // Long codes and badges stay inside their card.
  const overflow = await page.getByTestId('price-row').evaluateAll(rows => rows.filter(row => {
    const box = row.getBoundingClientRect()
    return Array.from(row.querySelectorAll('p, span')).some(element => element.getBoundingClientRect().right > box.right + 0.5)
  }).length)
  expect(overflow).toBe(0)

  let dialog = await openDialog(page, () => page.getByTestId('price-mobile-create-button').click())
  await expect(dialog.getByTestId('price-form-description')).toBeHidden()
  await expectHeaderRow(dialog, 'price-form', { phone: true, bodyEdge: dialog.getByTestId('price-form-price') })
  await expectControlRow([dialog.getByTestId('price-form-type')], 36)
  await expectControlRow([dialog.getByTestId('price-form-time-tier')], 36)
  await expectControlRow([dialog.getByTestId('price-form-price')], 36)
  await expectControlRow([dialog.getByTestId('price-form-channel-tile-Store'), dialog.getByTestId('price-form-channel-tile-InApp')], 36)
  await dialog.getByTestId('price-form-price').fill('1.234')
  await expectNoWrappedText(dialog)
  await dialog.getByTestId('price-form-type-FeatCode').click()
  await dialog.getByTestId('price-form-feat').fill('Bad')
  await dialog.getByTestId('price-form-channel-Store').uncheck()
  await dialog.getByTestId('price-form-channel-InApp').uncheck()
  await expect(dialog.getByTestId('price-form-off-sale')).toBeVisible()
  await expect(dialog.getByTestId('price-form-feat-code')).toHaveCount(4)
  await expectNoWrappedText(dialog)
  await dialog.getByTestId('price-form-type-ReBind').click()
  await dialog.getByTestId('price-form-count').fill('101')
  await expectNoWrappedText(dialog)
  // Ads go on console orders only: the other entries grey out and say why.
  await dialog.getByTestId('price-form-type-BizAd').click()
  await dialog.getByTestId('price-form-days').fill('3651')
  await expect(dialog.getByTestId('price-form-ad-direct')).toBeVisible()
  await expect(dialog.getByTestId('price-form-channel-Store')).toBeDisabled()
  await expect(dialog.getByTestId('price-form-channel-Direct')).toBeChecked()
  await expectNoWrappedText(dialog)
  // A line that takes enterprises adds seat packs: six types share the row, the longer ones shortened.
  await dialog.getByTestId('price-form-type-SeatPack').click()
  await expect(dialog.getByTestId('price-form-type-SeatPack')).toHaveText('席位')
  await dialog.getByTestId('price-form-days').fill('365')
  await expect(dialog.getByTestId('price-form-ad-direct')).toHaveText('席位包只能后台开单')
  await expectNoWrappedText(dialog)
  await page.keyboard.press('Escape')

  await page.getByTestId('price-mobile-menu').nth(1).click()
  dialog = await openDialog(page, () => page.getByTestId('price-mobile-edit').click())
  await expectControlRow([dialog.getByTestId('price-form-grant-readonly')], 36)
  await expectNoWrappedText(dialog)
  await page.keyboard.press('Escape')

  const tiers = await openDialog(page, () => page.getByTestId('price-mobile-tier-button').click())
  await expect(tiers.getByTestId('price-tier-row')).toHaveCount(7)
  await expectHeaderRow(tiers, 'price-tier', { phone: true, bodyEdge: tiers.getByTestId('price-tier-row').first() })
  await tiers.getByTestId('price-tier-input-Days').fill('Bad Code')
  await tiers.getByTestId('price-tier-input-Days').press('Enter')
  await expect(tiers.getByTestId('price-tier-error')).toBeVisible()
  await expect(tiers.getByTestId('price-tier-suggestion')).toHaveCount(4)
  await expectNoWrappedText(tiers)
  await expectControlRow([tiers.getByTestId('price-tier-input-Days')], 36)
  await page.keyboard.press('Escape')

  await page.getByTestId('price-mobile-menu').nth(1).click()
  await page.getByTestId('price-mobile-delete').click()
  const confirm = page.getByTestId('price-delete-dialog')
  await waitForDialogSettled(confirm)
  await expect(confirm).toContainText('删除价目 月卡 · 30 天')
  await expect(confirm).toContainText('已成交的单与已发的卡不受影响')
  await expectNoWrappedText(confirm)
})
