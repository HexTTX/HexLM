import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// The 收款配置 tab of 系统设置: configs grouped by wallet with every column on the same edges, the
// per-line picks below them, and the in-page form whose controls line up row by row. Phones keep every
// line of text unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const base = {
  verify_mode: 'PubKey',
  merchant_key_serial: '3775B6A45ACD588826D15E583A95F5DD',
  channel_key_id: 'PUB_KEY_ID_0114232134912410000000000000',
  channel_key: '-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA\n-----END PUBLIC KEY-----',
  merchant_key_set: true,
  api_v3_key_set: true,
  platform_certs: [],
  is_default: false,
  status: 'Enabled',
  daily_cap_minor: null,
  test_status: 'untested',
  test_message: '',
  tested_at: null,
  used: false,
  picked_by: [],
  updated_at: '2026-10-02T12:00:00+08:00',
}

const configs = [
  {
    ...base,
    merchant_config_id: 'mc-1', name: '公司 A 微信', pay_channel: 'WeChat', wallet: 'WeChat', merchant_id: '1900000001', app_id: 'wx1234567890abcdef',
    is_default: true, daily_cap_minor: 500000, test_status: 'pass', tested_at: '2026-10-02T12:00:00+08:00',
    picked_by: [{ app_id: 'Hex-5c25-e685', name: '绘图工坊' }, { app_id: 'Hex-7a10-b302', name: '记账本专业版' }],
  },
  {
    ...base,
    merchant_config_id: 'mc-2', name: '华东分公司备用微信商户号（只在活动期间使用）', pay_channel: 'WeChat', wallet: 'WeChat', merchant_id: '1900000002', app_id: 'wx2',
    verify_mode: 'PlatformCert', channel_key_id: '', channel_key: '', daily_cap_minor: 99999999,
    test_status: 'fail', test_message: '商户证书序列号与私钥不匹配', tested_at: '2026-10-02T13:00:00+08:00',
  },
  {
    ...base,
    merchant_config_id: 'mc-3', name: '云购微信', pay_channel: 'Aggregator', wallet: 'WeChat', merchant_id: 'YG-100', app_id: '',
    verify_mode: '', channel_key_id: '', channel_key: '', api_v3_key_set: false, status: 'Disabled', used: true,
  },
  {
    ...base,
    merchant_config_id: 'mc-4', name: '公司 A 支付宝', pay_channel: 'Alipay', wallet: 'Alipay', merchant_id: '2088123456789012', app_id: '2021001234567890',
    verify_mode: '', channel_key_id: '', api_v3_key_set: false, is_default: true, test_status: 'pass', tested_at: '2026-10-01T09:30:00+08:00',
  },
]

const wallet = (patch: Record<string, unknown> = {}) => ({
  picked_id: '', picked_name: '', picked_disabled: false, effective_id: '', effective_name: '', fallback: false, ...patch,
})

const lines = [
  {
    app_id: 'Hex-5c25-e685', name: '绘图工坊',
    wallets: {
      WeChat: wallet({ picked_id: 'mc-1', picked_name: '公司 A 微信', effective_id: 'mc-1', effective_name: '公司 A 微信' }),
      Alipay: wallet({ effective_id: 'mc-4', effective_name: '公司 A 支付宝' }),
    },
  },
  {
    app_id: 'Hex-7a10-b302', name: '记账本专业版',
    wallets: {
      WeChat: wallet({ picked_id: 'mc-3', picked_name: '云购微信', picked_disabled: true, effective_id: 'mc-1', effective_name: '公司 A 微信', fallback: true }),
      Alipay: wallet({ effective_id: 'mc-4', effective_name: '公司 A 支付宝' }),
    },
  },
  {
    app_id: 'Hex-0000-c001', name: '只卖微信的线',
    wallets: {
      WeChat: wallet({ effective_id: 'mc-1', effective_name: '公司 A 微信' }),
      Alipay: wallet(),
    },
  },
]

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' }],
      '/api/v1/apps/Hex-5c25-e685': { app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' },
      '/api/v1/system/merchant-configs': { items: configs, max_name_chars: 30 },
      '/api/v1/system/pay-refs': { items: lines },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

type Box = { left: number; right: number; top: number; bottom: number; width: number; height: number }

async function boxOf(locator: Locator): Promise<Box> {
  return locator.evaluate(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }
  })
}

async function boxesOf(locator: Locator): Promise<Box[]> {
  return locator.evaluateAll(elements => elements.map(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }
  }))
}

const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(0.5)

// Controls in one row share their top edge and height.
async function expectRow(controls: Locator[], height: number) {
  const boxes = await Promise.all(controls.map(boxOf))
  for (const box of boxes) {
    near(box.height, height)
    near(box.top, boxes[0]!.top)
  }
  return boxes
}

// Text cut short with an ellipsis loses meaning; hints and labels must fit whole.
async function expectNothingTruncated(root: Locator, selector: string) {
  const cut = await root.locator(selector).evaluateAll(elements => elements
    .filter(element => element.getClientRects().length > 0 && element.scrollWidth > element.clientWidth + 0.5)
    .map(element => element.textContent?.trim()))
  expect(cut).toEqual([])
}

test('rows, group headers and line picks line up on desktop', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(DESKTOP)
  await page.goto('/system/settings?tab=payments')
  await expect(page.getByTestId('merchant-row')).toHaveCount(4)
  await expect(page.getByTestId('merchant-group-name')).toHaveText(['微信', '支付宝'])
  await expect(page.getByTestId('merchant-group-count')).toHaveText(['3 套', '1 套'])
  await expect(page.locator('#page-header-actions').getByRole('button', { name: '刷新' })).toBeVisible()
  await expect(page.getByTestId('system-merchant-configs-add-button')).toBeVisible()
  await expect(page.getByTestId('merchant-help')).toBeVisible()

  const card = await boxOf(page.getByTestId('merchant-card'))
  // Every row puts its cells on the same column edges, across groups.
  const cellEdges = await page.getByTestId('merchant-row-grid').evaluateAll(grids => grids.map(grid =>
    Array.from(grid.children).filter(cell => getComputedStyle(cell).display !== 'none').map(cell => {
      const box = cell.getBoundingClientRect()
      return [Math.round(box.left), Math.round(box.right)]
    })))
  expect(cellEdges[0]).toHaveLength(5)
  for (const row of cellEdges) expect(row).toEqual(cellEdges[0])

  // Group headers span the card and their icon starts where the names start.
  const headers = await boxesOf(page.getByTestId('merchant-group-header'))
  const headerIcons = await boxesOf(page.getByTestId('merchant-group-header').locator('svg'))
  const names = await boxesOf(page.getByTestId('merchant-name'))
  for (const header of headers) {
    near(header.left, card.left + 1)
    near(header.right, card.right - 1)
  }
  for (const icon of headerIcons) near(icon.left, names[0]!.left)
  for (const name of names) near(name.left, names[0]!.left)

  // Test, edit and more sit in the same columns on every row, sharing their top and bottom.
  const tests = await boxesOf(page.getByTestId('merchant-test-button'))
  const edits = await boxesOf(page.getByTestId('merchant-edit'))
  const mores = await boxesOf(page.getByTestId('merchant-more'))
  tests.forEach((test, index) => {
    for (const other of [edits[index]!, mores[index]!]) {
      near(other.top, test.top)
      near(other.bottom, test.bottom)
    }
    near(test.left, tests[0]!.left)
    near(edits[index]!.left, edits[0]!.left)
    near(mores[index]!.left, mores[0]!.left)
  })
  // Daily caps end on one edge; the long name is cut inside its cell, not pushed past it.
  const caps = await boxesOf(page.getByTestId('merchant-cap'))
  for (const cap of caps) near(cap.right, caps[0]!.right)
  await expect(page.getByTestId('merchant-cap')).toHaveText(['每天 ¥5000.00', '每天 ¥999999.99', '不限', '不限'])
  const overflow = await page.getByTestId('merchant-name-cell').evaluateAll(cells => cells.filter(cell => {
    const box = cell.getBoundingClientRect()
    return Array.from(cell.querySelectorAll('p')).some(p => p.getBoundingClientRect().right > box.right + 0.5)
  }).length)
  expect(overflow).toBe(0)

  // The line picks span the same width as the list, with each wallet's selects on one column.
  const picks = await boxOf(page.getByTestId('pay-refs'))
  near(picks.left, card.left)
  near(picks.right, card.right)
  await expect(page.getByTestId('pay-ref-row')).toHaveCount(3)
  const wechat = await boxesOf(page.getByTestId('pay-ref-select-WeChat'))
  const alipay = await boxesOf(page.getByTestId('pay-ref-select-Alipay'))
  wechat.forEach((select, index) => {
    near(select.height, 32)
    near(select.left, wechat[0]!.left)
    near(select.right, wechat[0]!.right)
    near(alipay[index]!.left, alipay[0]!.left)
    near(alipay[index]!.top, select.top)
    near(alipay[index]!.bottom, select.bottom)
  })
  const lineNames = await boxesOf(page.getByTestId('pay-ref-line'))
  for (const line of lineNames) near(line.left, names[0]!.left)
  await expect(page.getByTestId('pay-ref-mark')).toHaveText(['已停用，正在按默认回落', '收不了'])
  await expectNothingTruncated(page.getByTestId('pay-refs'), '[data-testid="pay-ref-mark"], [data-testid="pay-ref-value"]')

  // A test result tells when it ran and why it failed.
  await page.getByTestId('merchant-test').nth(1).hover()
  await expect(page.locator('[data-reka-popper-content-wrapper]').filter({ hasText: '商户证书序列号与私钥不匹配' })).toBeVisible()

  // Disabling names the lines that pick the config.
  await page.getByTestId('merchant-more').first().click()
  await page.getByTestId('merchant-disable').click()
  const confirm = page.getByTestId('merchant-disable-dialog')
  await waitForDialogSettled(confirm)
  await expect(confirm.getByTestId('merchant-disable-line')).toHaveText(['绘图工坊', '记账本专业版'])
  await expect(confirm).toContainText('停用后这些线按默认回落，它也不再是默认')
  await expectNoWrappedText(confirm)
  await page.keyboard.press('Escape')

  // A config that took money cannot be deleted; the entry says why.
  await page.getByTestId('merchant-more').nth(2).click()
  await page.getByTestId('merchant-delete').hover()
  await expect(page.locator('[data-reka-popper-content-wrapper]').filter({ hasText: '收过款或被线挑着，只能停用' })).toBeVisible()
  await page.getByTestId('merchant-delete').click()
  await expect(page.getByTestId('merchant-delete')).toBeVisible()
  await expect(page.getByTestId('merchant-delete-dialog')).toHaveCount(0)
})

test('the form rows line up on desktop for each channel and on edit', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(DESKTOP)
  await page.goto('/system/settings?tab=payments&view=add')
  const form = page.getByTestId('system-merchant-add-page')
  await expect(form).toBeVisible()
  await expect(form.getByText('基本信息')).toBeVisible()
  // Section titles are an icon and a title.
  for (const title of ['基本信息', '密钥', '收款设置']) {
    await expect(form.locator('span.font-bold', { hasText: new RegExp(`^${title}$`) }).locator('..').locator('svg')).toHaveCount(1)
  }

  await expectRow([form.getByTestId('merchant-form-name'), form.getByTestId('merchant-form-channel')], 36)
  await expectRow([form.getByTestId('merchant-form-app-id'), form.getByTestId('merchant-form-serial')], 36)
  await expectRow([form.getByTestId('merchant-form-api-v3-key'), form.getByTestId('merchant-form-verify')], 36)
  await expectRow([form.getByTestId('merchant-form-cap'), form.getByTestId('merchant-form-default-box'), form.getByTestId('merchant-form-enabled-box')], 36)
  // Wide fields span both columns: from the left column's left edge to the right column's right edge.
  const appId = await boxOf(form.getByTestId('merchant-form-app-id'))
  const serial = await boxOf(form.getByTestId('merchant-form-serial'))
  for (const wide of ['merchant-form-merchant-key', 'merchant-form-key-id', 'merchant-form-channel-key']) {
    const box = await boxOf(form.getByTestId(wide))
    near(box.left, appId.left)
    near(box.right, serial.right)
  }
  const name = await boxOf(form.getByTestId('merchant-form-name'))
  near(name.left, appId.left)
  near(name.right, appId.right)
  await expectNothingTruncated(form, '.truncate')
  await expectNoWrappedText(form)
  const footer = page.getByTestId('merchant-form-footer')
  await expectRow([footer.getByRole('button', { name: '返回列表' }), page.getByTestId('merchant-form-save')], 36)
  await expect(page.getByTestId('merchant-form-save').locator('svg')).toHaveCount(0)

  await form.getByTestId('merchant-form-verify-PlatformCert').click()
  await expect(form.getByTestId('merchant-form-cert-note')).toHaveText('保存时用上面的密钥下载平台证书，下载不成存不下', { useInnerText: true })
  await expectNoWrappedText(form)

  await form.getByTestId('merchant-form-channel-Aggregator').click()
  await expectRow([form.getByTestId('merchant-form-merchant-id'), form.getByTestId('merchant-form-wallet')], 36)
  const payKey = await boxOf(form.getByTestId('merchant-form-merchant-key'))
  near(payKey.height, 36)
  near(payKey.left, name.left)
  near(payKey.right, name.right)

  // Editing shows the fixed fields read-only and the stored keys as 已录入, in the same rows and heights.
  await page.goto('/system/settings?tab=payments&view=edit&id=mc-1')
  const edit = page.getByTestId('system-merchant-edit-page')
  await expect(edit.getByTestId('merchant-form-channel-readonly')).toHaveText('微信直连')
  await expectRow([edit.getByTestId('merchant-form-name'), edit.getByTestId('merchant-form-channel-readonly')], 36)
  await expectRow([edit.getByTestId('merchant-form-app-id-readonly'), edit.getByTestId('merchant-form-serial')], 36)
  await expectRow([edit.getByTestId('merchant-form-api-v3-key-stored'), edit.getByTestId('merchant-form-verify')], 36)
  await expect(edit.getByTestId('merchant-form-merchant-key-stored')).toContainText('已录入')
  await expectRow([edit.getByTestId('merchant-form-merchant-key-stored')], 36)
  await expect(edit.getByTestId('merchant-form-cap')).toHaveValue('5000')
  await edit.getByTestId('merchant-form-api-v3-key-replace').click()
  await expect(edit.getByTestId('merchant-form-api-v3-key')).toBeFocused()
  await expectRow([edit.getByTestId('merchant-form-api-v3-key'), edit.getByTestId('merchant-form-verify')], 36)
  await expectNoWrappedText(edit)
})

test('phones keep every line of the list, the picks and the form on one line', async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize(PHONE)
  await page.goto('/system/settings?tab=payments')
  await expect(page.getByTestId('merchant-row')).toHaveCount(4)
  await expect(page.getByTestId('system-merchant-configs-inline-add-button')).toBeVisible()
  const viewport = await page.evaluate(() => ({ clientWidth: document.documentElement.clientWidth, scrollWidth: document.documentElement.scrollWidth }))
  expect(viewport.scrollWidth).toBe(viewport.clientWidth)
  await expectNoWrappedText(page.getByTestId('system-merchant-configs-page'))
  await expectNothingTruncated(page.getByTestId('system-merchant-configs-page'), '[data-testid="merchant-cap-short"], [data-testid="pay-ref-mark"]')
  const overflow = await page.getByTestId('merchant-row').evaluateAll(rows => rows.filter(row => {
    const box = row.getBoundingClientRect()
    return Array.from(row.querySelectorAll('p, span')).some(element => element.getClientRects().length > 0 && element.getBoundingClientRect().right > box.right + 0.5)
  }).length)
  expect(overflow).toBe(0)

  // Every action sits in the row menu, whose trigger keeps one column.
  await expect(page.getByTestId('merchant-test-button').first()).toBeHidden()
  const menus = await boxesOf(page.getByTestId('merchant-mobile-menu'))
  for (const menu of menus) near(menu.right, menus[0]!.right)
  const summaries = await boxesOf(page.getByTestId('merchant-summary'))
  const metas = await boxesOf(page.getByTestId('merchant-meta'))
  summaries.forEach((summary, index) => near(summary.left, metas[index]!.left))

  // The picks stack the two wallets, each select spanning the row.
  const wechat = await boxesOf(page.getByTestId('pay-ref-select-WeChat'))
  const alipay = await boxesOf(page.getByTestId('pay-ref-select-Alipay'))
  wechat.forEach((select, index) => {
    near(select.height, 36)
    near(select.left, wechat[0]!.left)
    near(select.right, wechat[0]!.right)
    near(alipay[index]!.left, select.left)
    near(alipay[index]!.right, select.right)
    expect(alipay[index]!.top).toBeGreaterThan(select.bottom)
  })

  await page.getByTestId('merchant-mobile-menu').first().click()
  await expect(page.getByTestId('merchant-mobile-test')).toBeVisible()
  await expect(page.getByTestId('merchant-mobile-edit')).toBeVisible()
  await page.getByTestId('merchant-mobile-disable').click()
  const confirm = page.getByTestId('merchant-disable-dialog')
  await waitForDialogSettled(confirm)
  await expectNoWrappedText(confirm)
  await page.keyboard.press('Escape')

  await page.goto('/system/settings?tab=payments&view=add')
  const form = page.getByTestId('system-merchant-add-page')
  await expect(form).toBeVisible()
  await expectNoWrappedText(form)
  await expectNothingTruncated(form, '.truncate')
  await expectRow([form.getByTestId('merchant-form-name')], 36)
  await expectRow([form.getByTestId('merchant-form-channel')], 36)
  const name = await boxOf(form.getByTestId('merchant-form-name'))
  for (const testId of ['merchant-form-channel', 'merchant-form-app-id', 'merchant-form-verify', 'merchant-form-cap', 'merchant-form-enabled-box']) {
    const box = await boxOf(form.getByTestId(testId))
    near(box.left, name.left)
    near(box.right, name.right)
  }
  await form.getByTestId('merchant-form-verify-PlatformCert').click()
  await expectNoWrappedText(form)
  await form.getByTestId('merchant-form-api-v3-key').fill('short')
  await form.getByTestId('merchant-form-cap').fill('1.234')
  await expectNoWrappedText(form)
  await form.getByTestId('merchant-form-channel-Aggregator').click()
  await expectNoWrappedText(form)
  await expectNothingTruncated(form, '.truncate')
})
