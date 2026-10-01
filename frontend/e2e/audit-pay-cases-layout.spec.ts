import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectControlRow, expectDividerGaps, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// 财务审计 › 对账差异: the toolbar, the reconciliation progress and the case list share their edges;
// every row keeps its amount and button in the same column; the case dialog uses the form dialog
// header row, and phones keep every line of its text unbroken.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const base = {
  found_by: 'Recon', status: 'Open', merchant_config_id: 'mc-Wech-at01', merchant_name: '主商户', pay_channel: 'WeChat',
  merchant_id: '1900000101', app_id: 'Hex-5c25-e685', app_name: '绘图工坊', purchase_id: 'pu1', display_code: 'K7M2Q9XA',
  purchase_status: 'Paid', local_amount_minor: 9900, remote_amount_minor: null, platform_txn_id: '4200000003',
  pay_started_at: '2026-10-01T05:28:00+08:00', paid_at: '2026-10-01T05:29:00+08:00', detail: '本地已收款，账单里没有，渠道也查无此单',
  found_at: '2026-10-02T10:05:00+08:00', resolution: '', resolved_by_name: '', resolved_at: null,
}

const cases = [
  { ...base, pay_case_id: 'case-1', kind: 'AmountMismatch', found_by: 'Callback', purchase_status: 'Created', local_amount_minor: 2990,
    remote_amount_minor: 1, out_trade_no: 'ptSeedMismatch01', paid_at: null, detail: '本地 2990 分，渠道 1 分' },
  { ...base, pay_case_id: 'case-2', kind: 'RemoteMissing', out_trade_no: 'ptSeedVanished01' },
  { ...base, pay_case_id: 'case-3', kind: 'LocalMissing', app_id: '', app_name: '', purchase_id: '', display_code: '', purchase_status: '',
    local_amount_minor: null, remote_amount_minor: 1200, out_trade_no: 'ptSeedNotOurs001', platform_txn_id: '4200000002',
    detail: '渠道说收到了钱，本地没有这个单号' },
]

const progress = [
  { merchant_config_id: 'mc-Wech-at01', name: '主商户', pay_channel: 'WeChat', wallet: 'WeChat', reconciled: true,
    done_through: '2026-10-01', failed_date: '2026-09-30', failed_reason: '渠道没有答应（账单没拉到：[REQUEST_FAILED] HTTP 500）', failed_attempts: 2 },
  { merchant_config_id: 'mc-Aggr-eg01', name: '扫码收款', pay_channel: 'Aggregator', wallet: 'WeChat', reconciled: false,
    done_through: '', failed_date: '', failed_reason: '', failed_attempts: 0 },
]

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' }],
      '/api/v1/apps/Hex-5c25-e685': { app_id: 'Hex-5c25-e685', name: '绘图工坊', status: 'active' },
      '/api/v1/ledger/pay-cases': { items: cases, total: cases.length, max_resolution_chars: 200 },
      '/api/v1/ledger/recon-runs': { items: progress },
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

async function openPage(page: Page, size: { width: number; height: number }) {
  await mockApi(page)
  await page.setViewportSize(size)
  await page.goto('/audit/pay-cases')
  await expect(page.getByTestId('pay-case-row')).toHaveCount(3)
  await expect(page.getByTestId('recon-progress-row')).toHaveCount(2)
}

test('toolbar, progress and rows line up on desktop', async ({ page }) => {
  await openPage(page, DESKTOP)
  await expect(page.getByTestId('pay-case-status-select')).toBeHidden()

  const search = await boxOf(page.locator('#pay-case-search'))
  const [, kind] = await expectControlRow([page.locator('#pay-case-search'), page.getByTestId('pay-case-kind-filter')], 36)
  const tabs = await boxOf(page.getByTestId('pay-case-status-filter'))
  near(tabs.top + tabs.height / 2, search.top + search.height / 2)

  // The toolbar spans the same width as the cards below it.
  const progressCard = await boxOf(page.getByTestId('recon-progress'))
  const listCard = await boxOf(page.getByTestId('pay-cases-list').locator('xpath=ancestor::*[contains(@class,"app-content-panel")][1]'))
  const kindBox = await boxOf(page.getByTestId('pay-case-kind-filter'))
  for (const card of [progressCard, listCard]) {
    near(card.left, search.left)
    near(card.right, kindBox.right)
  }
  expect(kind.height).toBe(36)

  // Every row keeps its amount and button on the same right edges, centered on the row.
  const rows = await boxesOf(page.getByTestId('pay-case-row'))
  const amounts = await boxesOf(page.getByTestId('pay-case-amount'))
  const buttons = await boxesOf(page.getByTestId('pay-case-open'))
  rows.forEach((row, index) => {
    near(buttons[index]!.right, buttons[0]!.right)
    near(amounts[index]!.right, amounts[0]!.right)
    expect(Math.abs(buttons[index]!.top + buttons[index]!.height / 2 - (row.top + row.height / 2))).toBeLessThanOrEqual(1)
  })
  await expect(page.getByTestId('recon-progress-failed')).toContainText('09-30 没对完')
  await expect(page.getByTestId('recon-progress-skipped')).toHaveText('不对账')
})

test('phones stack the search above two equal filters without sideways scrolling', async ({ page }) => {
  await openPage(page, PHONE)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(PHONE.width)
  await expect(page.locator('#pay-case-search')).toHaveAttribute('placeholder', '搜索单号或流水号')

  const search = await boxOf(page.locator('#pay-case-search'))
  const [status, kind] = await expectControlRow([page.getByTestId('pay-case-status-select'), page.getByTestId('pay-case-kind-filter')], 36)
  near(search.left, (await boxOf(page.getByTestId('pay-case-status-select'))).left)
  near(search.right, (await boxOf(page.getByTestId('pay-case-kind-filter'))).right)
  expect(status!.top).toBeGreaterThan(search.bottom)
  expect(kind!.top).toBe(status!.top)

  // The progress line keeps to one line on phones; the reason waits in the tooltip.
  const lines = await boxesOf(page.getByTestId('recon-progress-row'))
  for (const line of lines) expect(line.height).toBeLessThanOrEqual(40)
  await expect(page.getByTestId('pay-case-amount-phone').first()).toHaveText('本地 ¥29.90 / 渠道 ¥0.01')
})

test('the case dialog keeps the form dialog header row and resolves from its first field', async ({ page }) => {
  await openPage(page, DESKTOP)
  await page.getByTestId('pay-case-open').first().click()
  const dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)

  const body = dialog.getByTestId('pay-case-dialog-body')
  await expectHeaderRow(dialog, 'pay-case-dialog', { bodyEdge: body })
  await expectDividerGaps(dialog.getByTestId('pay-case-dialog-header'), body, dialog.getByRole('button', { name: '结案' }))
  await expectControlRow([dialog.getByRole('button', { name: '取消' }), dialog.getByRole('button', { name: '结案' })], 32)
  await expect.poll(() => page.evaluate(() => document.activeElement?.id)).toBe('pay-case-resolution')

  const sides = await boxesOf(dialog.locator('[data-testid="pay-case-dialog-channel"], [data-testid="pay-case-dialog-local"]'))
  near(sides[0]!.top, sides[1]!.top)
  near(sides[0]!.height, sides[1]!.height)
  await expect(dialog.getByRole('button', { name: '结案' })).toBeDisabled()
})

test('phones keep every line of the case dialog unbroken', async ({ page }) => {
  await openPage(page, PHONE)
  for (const index of [0, 1, 2]) {
    await page.getByTestId('pay-case-open').nth(index).click()
    const dialog = page.getByRole('dialog')
    await waitForDialogSettled(dialog)
    await expectHeaderRow(dialog, 'pay-case-dialog', { phone: true })
    await expect(dialog.getByTestId('pay-case-dialog-description').getByText('结案只记结论，不改单', { exact: true })).toBeVisible()
    await expectNoWrappedText(dialog)
    await dialog.getByRole('button', { name: '取消' }).click()
    await expect(dialog).toBeHidden()
  }
})
