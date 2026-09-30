import { expect, test, type Page } from '@playwright/test'
import { expectControlRow, expectDividerGaps, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'
import { cardBatchFixture, trialAllowanceFixture } from './helpers/card-batch-fixtures'
import { endUserFixture } from './helpers/end-user-fixtures'

// Form dialogs share one header row (icon + title | description + close), 32px desktop controls
// (36px on phones) and 8px around every body divider. They open on their first field and Tab reaches
// the header close button last. These specs lock that in for a representative set of dialogs: the
// cloud function reference, a select row with section dividers, a grid body with dividers inside a
// wrapper, a description kept on phones, a footer divider, and the license form dialogs.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

const account = {
  id: 'e2e-root', username: 'E2E Root', display_name: 'E2E Root', email: 'root@example.test', role: 'super_admin',
  status: 'enabled', email_state: 'verified', active_sessions: 1, created_at: '2026-08-01T08:00:00Z',
  last_login_at: '2026-08-20T08:00:00Z', last_changed_at: '2026-08-20T08:00:00Z', two_factor_enabled: true,
  password_state: '正常', failed_login_count: 0, locked_reason: '无', last_success_login: '2026-08-20 08:00',
  last_failed_login: '无', note: '',
}

const manualReviewOrder = {
  id: 'supply-1', order_no: 'SUP-20260901-0001', app_id: 'app-e2e', agent_id: 'agent-1', agent_name: '华东代理',
  product_name: '月卡', product_type: 'time', snapshot_status: 'manual_review', quantity: 10, unit_price: 9.9,
  total_price: 99, status: 'pending', batch_id: null, counts: null, created_at: '2026-09-01T08:00:00Z', completed_at: null,
}

async function mockApi(page: Page) {
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-access-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({ json: { id: 'e2e-root', username: 'E2E Root', role: 'super_admin' } }))
  await page.route('**/api/**', async route => {
    const fixtures: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'app-e2e', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/app-e2e': {
        app_id: 'app-e2e', name: 'E2E App', status: 'active', agent_enabled: true, cloud_enabled: true,
        market_enabled: true, promotion_enabled: true, login_mode: 'account,card',
      },
      '/api/v1/agents/supply': { total: 1, items: [manualReviewOrder] },
      '/api/v1/system/accounts': { total: 1, items: [account] },
      '/api/v1/system/accounts/e2e-root': account,
      '/api/v1/system/accounts/e2e-root/mcp-tokens': { total: 0, items: [] },
      '/api/v1/system/changelog': { items: [] },
      '/api/v1/license/users': {
        items: [
          endUserFixture({ user_name: 'alpha_player' }),
          endUserFixture({ id: 'e2e-dog', mode: 'hardkey', user_name: null, email_masked: '', dog_serial: 'HK-E2E-0001' }),
          endUserFixture({ id: 'e2e-scan', mode: 'oauthid', user_name: null, email_masked: '', oauth_bindings: [{ issuer: 'wechat', bound_at: '2026-10-01T02:00:00Z' }] }),
        ],
        total: 3,
      },
      '/api/v1/license/cards': { items: [cardBatchFixture()], total: 1 },
      '/api/v1/cloud/pushes': { items: [], total: 0 },
      '/api/v1/cloud/pushes/preview': { target_count: 12, queued_count: 10, skip_opt_out: 0, skip_capped: 0, skip_full: 0, skip_held: 2 },
      '/api/v1/license/cards/allowance': trialAllowanceFixture,
    }
    const path = new URL(route.request().url()).pathname
    await route.fulfill({ json: path in fixtures ? fixtures[path] : {} })
  })
}

async function openDialog(page: Page, trigger: () => Promise<void>) {
  await trigger()
  const dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  return dialog
}

// Names the focused element by test id, id, accessible label or text, whichever it has first.
async function focused(page: Page) {
  return page.evaluate(() => {
    const element = document.activeElement as HTMLElement | null
    if (!element) return ''
    return element.getAttribute('data-testid') || element.id || element.getAttribute('aria-label') || element.textContent?.trim() || element.tagName
  })
}

// The dialog opens on the first field; Tab walks the fields, the footer buttons and last the header
// close button, then wraps to the first field; Shift+Tab walks the same ring backwards.
async function expectFocusRing(page: Page, ring: string[]) {
  await expect.poll(() => focused(page)).toBe(ring[0])
  const forward: string[] = []
  for (let step = 0; step < ring.length; step++) {
    await page.keyboard.press('Tab')
    forward.push(await focused(page))
  }
  expect(forward).toEqual([...ring.slice(1), ring[0]])
  const backward: string[] = []
  for (let step = 0; step < ring.length; step++) {
    await page.keyboard.press('Shift+Tab')
    backward.push(await focused(page))
  }
  expect(backward).toEqual([...ring].reverse())
}

test.beforeEach(async ({ page }) => {
  await mockApi(page)
})

test.describe('cloud function create dialog (reference)', () => {
  test('lines up the header row, controls and dividers on desktop, empty and filled', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/cloud/functions')
    const dialog = await openDialog(page, () => page.getByTestId('cloud-functions-desktop-create-button').click())

    await expectHeaderRow(dialog, 'cloud-function-edit', { bodyEdge: dialog.locator('#cloud-function-status-trigger') })
    // Opened with the mouse, the header close button takes focus without showing a ring.
    expect(await dialog.getByTestId('cloud-function-edit-close').evaluate(element => element.matches(':focus-visible'))).toBe(false)
    const nameRow = [dialog.locator('#cloud-function-name'), dialog.locator('#cloud-function-description')]
    const runtimeRow = [
      dialog.locator('#cloud-function-runtime-trigger'),
      dialog.getByTestId('cloud-function-trigger-manual'),
      dialog.locator('#cloud-function-timeout'),
      dialog.locator('#cloud-function-status-trigger'),
    ]
    await expectControlRow(nameRow, 32)
    await expectControlRow(runtimeRow, 32)
    const footer = dialog.getByRole('button', { name: '保存', exact: true }).locator('..')
    await expectControlRow([footer.getByRole('button', { name: '取消' }), footer.getByRole('button', { name: '保存', exact: true })], 32)
    await expectDividerGaps(dialog.getByTestId('cloud-function-edit-header'), dialog.getByTestId('cloud-function-edit-basic-panel').locator('..'), footer)

    await dialog.locator('#cloud-function-name').fill('verifyLicense')
    await dialog.locator('#cloud-function-description').fill('校验卡密并返回剩余时长')
    await expectControlRow(nameRow, 32)
    await expectControlRow(runtimeRow, 32)
  })

  test('keeps title and close on one row on phones', async ({ page }) => {
    await page.setViewportSize(PHONE)
    await page.goto('/cloud/functions')
    const dialog = await openDialog(page, () => page.getByTestId('cloud-functions-mobile-create-button').click())

    await expect(dialog.getByTestId('cloud-function-edit-description')).toBeHidden()
    // On phones the sections are cards; the close button lines up with their right border.
    await expectHeaderRow(dialog, 'cloud-function-edit', { phone: true, bodyEdge: dialog.getByTestId('cloud-function-edit-basic-panel') })
    await expectControlRow([dialog.locator('#cloud-function-runtime-trigger'), dialog.getByTestId('cloud-function-trigger-manual')], 36)
    await expectNoWrappedText(dialog)
  })
})

test.describe('cloud config edit dialog (select row, section dividers)', () => {
  test('desktop', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/cloud/config')
    const dialog = await openDialog(page, () => page.getByTestId('cloud-config-desktop-add-button').click())

    await expectHeaderRow(dialog, 'cloud-config-edit', { bodyEdge: dialog.locator('#cloud-config-status-trigger') })
    await expectControlRow([dialog.locator('#cloud-config-key'), dialog.locator('#cloud-config-type-trigger'), dialog.locator('#cloud-config-status-trigger')], 32)
    await expectControlRow([dialog.locator('#cloud-config-value'), dialog.locator('#cloud-config-description')], 32)
    const footer = dialog.getByRole('button', { name: '保存', exact: true }).locator('..')
    await expect(footer.getByRole('button', { name: '保存', exact: true }).locator('svg')).toHaveCount(0)
    await expectDividerGaps(dialog.getByTestId('cloud-config-edit-header'), dialog.getByTestId('cloud-config-edit-form'), footer)
  })

  test('phone', async ({ page }) => {
    await page.setViewportSize(PHONE)
    await page.goto('/cloud/config')
    const dialog = await openDialog(page, () => page.getByTestId('cloud-config-mobile-add-button').click())

    await expect(dialog.getByTestId('cloud-config-edit-description')).toBeHidden()
    await expectHeaderRow(dialog, 'cloud-config-edit', { phone: true, bodyEdge: dialog.getByTestId('cloud-config-edit-basic-panel') })
    await expectControlRow([dialog.locator('#cloud-config-type-trigger'), dialog.locator('#cloud-config-status-trigger')], 36)
    await expectNoWrappedText(dialog)
  })
})

test.describe('MCP token create dialog (grid body with dividers)', () => {
  async function open(page: Page, phone: boolean) {
    await page.goto('/system/settings')
    await page.getByTestId(phone ? 'account-mobile-card-action-e2e-root-security' : 'account-row-action-e2e-root-security').click()
    await expect(page.getByTestId('account-mcp-token-create')).toBeVisible()
    return openDialog(page, () => page.getByTestId('account-mcp-token-create').click())
  }

  test('desktop', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    const dialog = await open(page, false)

    await expectHeaderRow(dialog, 'account-mcp-token-form', { bodyEdge: dialog.getByTestId('account-mcp-token-name') })
    await expectControlRow([dialog.getByTestId('account-mcp-token-permission'), dialog.getByTestId('account-mcp-token-expires-at')], 32)
    const footer = dialog.getByTestId('account-mcp-token-issue').locator('..')
    await expectControlRow([footer.getByRole('button', { name: '取消' }), dialog.getByTestId('account-mcp-token-issue')], 32)
    await expectDividerGaps(dialog.getByTestId('account-mcp-token-form-header'), dialog.getByTestId('account-mcp-token-form-body'), footer)
  })

  test('phone', async ({ page }) => {
    await page.setViewportSize(PHONE)
    const dialog = await open(page, true)

    await expectHeaderRow(dialog, 'account-mcp-token-form', { phone: true, bodyEdge: dialog.getByTestId('account-mcp-token-name') })
    await expectControlRow([dialog.getByTestId('account-mcp-token-name')], 36)
    await expectNoWrappedText(dialog)
  })
})

test.describe('supply snapshot repair dialog (description kept on phones)', () => {
  test('desktop shows the full description on the title row', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/agent/supply')
    const dialog = await openDialog(page, () => page.getByRole('button', { name: '修复快照' }).click())

    await expectHeaderRow(dialog, 'agent-supply-snapshot-repair', { bodyEdge: dialog.locator('#agent-supply-snapshot-product-trigger') })
    await expect(dialog.getByTestId('agent-supply-snapshot-repair-description')).toHaveText(/为该供货单重新冻结制卡快照/)
    await expectControlRow([dialog.locator('#agent-supply-snapshot-product-trigger')], 32)
  })

  test('phones keep title and close on one row and the short description under the title', async ({ page }) => {
    await page.setViewportSize(PHONE)
    await page.goto('/agent/supply')
    const dialog = await openDialog(page, () => page.getByRole('button', { name: '修复', exact: true }).click())

    await expectHeaderRow(dialog, 'agent-supply-snapshot-repair', { phone: true, bodyEdge: dialog.locator('#agent-supply-snapshot-product-trigger') })
    const title = await dialog.getByTestId('agent-supply-snapshot-repair-title').boundingBox()
    const description = dialog.getByTestId('agent-supply-snapshot-repair-description')
    await expect(description).toBeVisible()
    await expect(description).toContainText('选择在售商品，重新冻结制卡快照')
    const descriptionBox = await description.boundingBox()
    expect(descriptionBox!.y).toBeGreaterThanOrEqual(title!.y + title!.height)
    expect(Math.abs(descriptionBox!.x - title!.x)).toBeLessThanOrEqual(0.5)
    await expectControlRow([dialog.locator('#agent-supply-snapshot-product-trigger')], 36)
    await expectNoWrappedText(dialog)
  })
})

test('changelog publish dialog keeps 8px around its footer divider', async ({ page }) => {
  await page.setViewportSize(DESKTOP)
  await page.goto('/system/changelog')
  const dialog = await openDialog(page, () => page.getByRole('button', { name: '发布日志' }).click())

  await expectHeaderRow(dialog, 'changelog-publish')
  const footer = dialog.getByTestId('changelog-publish-footer')
  const gaps = await footer.evaluate(element => {
    const body = element.previousElementSibling!.getBoundingClientRect()
    const line = element.getBoundingClientRect()
    const buttons = element.querySelector('button')!.getBoundingClientRect()
    return { bodyToLine: line.top - body.bottom, lineToButtons: buttons.top - line.top - 1 }
  })
  expect(gaps).toEqual({ bodyToLine: 8, lineToButtons: 8 })
})

test.describe('focus order', () => {
  test('cloud function dialog opens on its first field and reaches the close button last', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/cloud/functions')
    await openDialog(page, () => page.getByTestId('cloud-functions-desktop-create-button').click())

    await expectFocusRing(page, [
      'cloud-function-name',
      'cloud-function-description',
      'cloud-function-runtime-trigger',
      'cloud-function-timeout',
      'cloud-function-status-trigger',
      '取消',
      '保存',
      'cloud-function-edit-close',
    ])
  })

  test('cloud config dialog opens on its first field and reaches the close button last', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/cloud/config')
    await openDialog(page, () => page.getByTestId('cloud-config-desktop-add-button').click())

    await expectFocusRing(page, [
      'cloud-config-key',
      'cloud-config-type-trigger',
      'cloud-config-status-trigger',
      'cloud-config-value',
      'cloud-config-description',
      '取消',
      '保存',
      'cloud-config-edit-close',
    ])
  })

  test('new account dialog opens on its first field and reaches the close button last', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/license/users')
    await openDialog(page, () => page.getByTestId('end-user-create-button').click())

    await expectFocusRing(page, [
      'end-user-create-name',
      'end-user-create-email',
      'end-user-create-phone',
      'end-user-create-password',
      '重新生成口令',
      '取消',
      'end-user-create-submit',
      'end-user-create-close',
    ])
  })

  test('dog enrollment dialog opens on its first field and reaches the close button after the footer', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/license/users')
    await openDialog(page, () => page.getByTestId('end-user-dog-enroll-button').click())

    // The mode tabs sit above the fields, so the ring comes back through them after the close button.
    await expectFocusRing(page, [
      'end-user-dog-serial',
      'end-user-dog-key-ver',
      'end-user-dog-public-key',
      '取消',
      'end-user-dog-enroll-submit',
      'end-user-dog-enroll-close',
      'end-user-dog-enroll-tab-single',
    ])
  })

  test('message dialog opens on its first field and reaches the close button after the footer', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/cloud/push')
    await openDialog(page, () => page.getByTestId('push-send-button').click())

    // The target tabs sit above the fields, so the ring comes back through them after the close button;
    // the search button waits for a keyword.
    await expectFocusRing(page, [
      'push-send-field',
      'push-send-keyword',
      'push-send-priority',
      'push-send-content',
      '取消',
      'push-send-submit',
      'push-send-close',
      'push-send-tab-one',
    ])
  })

  test('dog swap dialog opens on its first field and reaches the close button last', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/license/users')
    await page.getByTestId('end-user-row').nth(1).getByTestId('end-user-action-trigger').click()
    await openDialog(page, () => page.getByTestId('end-user-action-swap-dog').click())

    await expectFocusRing(page, [
      'end-user-dog-swap-serial',
      'end-user-dog-swap-key-ver',
      'end-user-dog-swap-public-key',
      '取消',
      'end-user-dog-swap-submit',
      'end-user-dog-swap-close',
    ])
  })
})

test.describe('license form dialogs', () => {
  test('set account dialog opens on its first field and lines up on desktop and phone', async ({ page }) => {
    const open = async () => {
      await page.getByTestId('end-user-row').nth(2).getByTestId('end-user-action-trigger').click()
      return openDialog(page, () => page.getByTestId('end-user-action-set-account').click())
    }
    await page.setViewportSize(DESKTOP)
    await page.goto('/license/users')
    let dialog = await open()
    await expectFocusRing(page, [
      'end-user-account-name',
      'end-user-account-password',
      '重新生成口令',
      '取消',
      'end-user-account-submit',
      'end-user-account-close',
    ])
    await expectHeaderRow(dialog, 'end-user-account', { bodyEdge: dialog.getByTestId('end-user-account-name') })
    await expectControlRow([dialog.getByTestId('end-user-account-name')], 32)
    await expectControlRow([dialog.getByTestId('end-user-account-password'), dialog.getByRole('button', { name: '重新生成口令' })], 32)
    const footer = dialog.getByTestId('end-user-account-submit').locator('..')
    await expectControlRow([footer.getByRole('button', { name: '取消' }), dialog.getByTestId('end-user-account-submit')], 32)
    await expect(dialog.getByTestId('end-user-account-submit').locator('svg')).toHaveCount(0)
    await expectDividerGaps(dialog.getByTestId('end-user-account-header'), dialog.getByTestId('end-user-account-body'), footer)

    await page.keyboard.press('Escape')
    await page.setViewportSize(PHONE)
    dialog = await open()
    await expect(dialog.getByTestId('end-user-account-description')).toBeHidden()
    await expectHeaderRow(dialog, 'end-user-account', { phone: true, bodyEdge: dialog.getByTestId('end-user-account-name') })
    await expectControlRow([dialog.getByTestId('end-user-account-name')], 36)
    await expectControlRow([dialog.getByTestId('end-user-account-password'), dialog.getByRole('button', { name: '重新生成口令' })], 36)
    await expectNoWrappedText(dialog)
  })

  test('new account dialog on desktop and phone', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/license/users')
    let dialog = await openDialog(page, () => page.getByTestId('end-user-create-button').click())

    await expectHeaderRow(dialog, 'end-user-create', { bodyEdge: dialog.getByTestId('end-user-create-phone') })
    await expectControlRow([dialog.getByTestId('end-user-create-name'), dialog.getByTestId('end-user-create-email'), dialog.getByTestId('end-user-create-phone')], 32)
    await expectControlRow([dialog.getByTestId('end-user-create-password'), dialog.getByRole('button', { name: '重新生成口令' })], 32)
    const footer = dialog.getByTestId('end-user-create-submit').locator('..')
    await expectControlRow([footer.getByRole('button', { name: '取消' }), dialog.getByTestId('end-user-create-submit')], 32)
    await expectDividerGaps(dialog.getByTestId('end-user-create-header'), dialog.getByTestId('end-user-create-body'), footer)

    await page.keyboard.press('Escape')
    await page.setViewportSize(PHONE)
    dialog = await openDialog(page, () => page.getByTestId('end-user-mobile-create-button').click())
    await expect(dialog.getByTestId('end-user-create-description')).toBeHidden()
    await expectHeaderRow(dialog, 'end-user-create', { phone: true, bodyEdge: dialog.getByTestId('end-user-create-phone') })
    await expectControlRow([dialog.getByTestId('end-user-create-password'), dialog.getByRole('button', { name: '重新生成口令' })], 36)
    await expectNoWrappedText(dialog)
  })

  test('dog enrollment dialog on desktop and phone', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/license/users')
    let dialog = await openDialog(page, () => page.getByTestId('end-user-dog-enroll-button').click())

    await expectHeaderRow(dialog, 'end-user-dog-enroll', { bodyEdge: dialog.getByTestId('end-user-dog-public-key') })
    await expectControlRow([dialog.getByTestId('end-user-dog-serial'), dialog.getByTestId('end-user-dog-key-ver')], 32)
    await expectControlRow([dialog.getByTestId('end-user-dog-enroll-tabs')], 32)
    const footer = dialog.getByTestId('end-user-dog-enroll-submit').locator('..')
    await expectControlRow([footer.getByRole('button', { name: '取消' }), dialog.getByTestId('end-user-dog-enroll-submit')], 32)
    await expect(dialog.getByTestId('end-user-dog-enroll-submit').locator('svg')).toHaveCount(0)
    await expectDividerGaps(dialog.getByTestId('end-user-dog-enroll-header'), dialog.getByTestId('end-user-dog-enroll-body'), footer)

    await page.keyboard.press('Escape')
    await page.setViewportSize(PHONE)
    dialog = await openDialog(page, () => page.getByTestId('end-user-mobile-dog-enroll-button').click())
    await expect(dialog.getByTestId('end-user-dog-enroll-description')).toBeHidden()
    await expectHeaderRow(dialog, 'end-user-dog-enroll', { phone: true, bodyEdge: dialog.getByTestId('end-user-dog-public-key') })
    await expectControlRow([dialog.getByTestId('end-user-dog-serial')], 36)
    await expectControlRow([dialog.getByTestId('end-user-dog-key-ver')], 36)
    await expectNoWrappedText(dialog)
  })

  test('message dialog on desktop and phone', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/cloud/push')
    let dialog = await openDialog(page, () => page.getByTestId('push-send-button').click())

    await expectHeaderRow(dialog, 'push-send', { bodyEdge: dialog.getByTestId('push-send-content') })
    await expectControlRow([dialog.getByTestId('push-send-tabs')], 32)
    await expectControlRow([dialog.getByTestId('push-send-field'), dialog.getByTestId('push-send-keyword'), dialog.getByTestId('push-send-search')], 32)
    await expectControlRow([dialog.getByTestId('push-send-priority')], 32)
    const footer = dialog.getByTestId('push-send-submit').locator('..')
    await expectControlRow([footer.getByRole('button', { name: '取消' }), dialog.getByTestId('push-send-submit')], 32)
    await expect(dialog.getByTestId('push-send-submit').locator('svg')).toHaveCount(0)
    await expectDividerGaps(dialog.getByTestId('push-send-header'), dialog.getByTestId('push-send-body'), footer)
    await dialog.getByTestId('push-send-tab-filter').click()
    await expectControlRow([dialog.getByTestId('push-send-status'), dialog.getByTestId('push-send-mode')], 32)
    await expect(dialog.getByTestId('push-send-preview')).toContainText('将发给 12 人')

    await page.keyboard.press('Escape')
    await page.setViewportSize(PHONE)
    dialog = await openDialog(page, () => page.getByTestId('push-mobile-send-button').click())
    await expect(dialog.getByTestId('push-send-description')).toBeHidden()
    await expectHeaderRow(dialog, 'push-send', { phone: true, bodyEdge: dialog.getByTestId('push-send-content') })
    await expectControlRow([dialog.getByTestId('push-send-field'), dialog.getByTestId('push-send-keyword'), dialog.getByTestId('push-send-search')], 36)
    await expectControlRow([dialog.getByTestId('push-send-priority')], 36)
    await expectNoWrappedText(dialog)
  })

  test('dog swap dialog on desktop and phone', async ({ page }) => {
    const open = async () => {
      await page.getByTestId('end-user-row').nth(1).getByTestId('end-user-action-trigger').click()
      return openDialog(page, () => page.getByTestId('end-user-action-swap-dog').click())
    }
    await page.setViewportSize(DESKTOP)
    await page.goto('/license/users')
    let dialog = await open()

    await expectHeaderRow(dialog, 'end-user-dog-swap', { bodyEdge: dialog.getByTestId('end-user-dog-swap-public-key') })
    await expect(dialog.getByTestId('end-user-dog-swap-current')).toHaveText('当前 HK-E2E-0001')
    await expect(dialog.getByTestId('end-user-dog-swap-warning')).toBeVisible()
    await expectControlRow([dialog.getByTestId('end-user-dog-swap-serial'), dialog.getByTestId('end-user-dog-swap-key-ver')], 32)
    await expectControlRow([dialog.getByTestId('end-user-dog-swap-public-key')], 32)
    const footer = dialog.getByTestId('end-user-dog-swap-submit').locator('..')
    await expectControlRow([footer.getByRole('button', { name: '取消' }), dialog.getByTestId('end-user-dog-swap-submit')], 32)
    await expect(dialog.getByTestId('end-user-dog-swap-submit').locator('svg')).toHaveCount(0)
    await expectDividerGaps(dialog.getByTestId('end-user-dog-swap-header'), dialog.getByTestId('end-user-dog-swap-body'), footer)

    await page.keyboard.press('Escape')
    await page.setViewportSize(PHONE)
    dialog = await open()
    // The warning moves under the title, shortened, so it is read before swapping.
    await expect(dialog.getByTestId('end-user-dog-swap-warning')).toBeHidden()
    await expect(dialog.getByTestId('end-user-dog-swap-description')).toHaveText('旧狗作废，要用新狗重新登录', { useInnerText: true })
    await expectHeaderRow(dialog, 'end-user-dog-swap', { phone: true, bodyEdge: dialog.getByTestId('end-user-dog-swap-public-key') })
    for (const field of ['end-user-dog-swap-serial', 'end-user-dog-swap-key-ver', 'end-user-dog-swap-public-key']) {
      await expectControlRow([dialog.getByTestId(field)], 36)
    }
    await expectNoWrappedText(dialog)
  })

  test('reset password dialog on desktop and phone', async ({ page }) => {
    const open = async () => {
      await page.getByTestId('end-user-row').first().getByTestId('end-user-action-trigger').click()
      return openDialog(page, () => page.getByTestId('end-user-action-reset-password').click())
    }
    await page.setViewportSize(DESKTOP)
    await page.goto('/license/users')
    let dialog = await open()

    await expectHeaderRow(dialog, 'end-user-reset', { bodyEdge: dialog.getByRole('button', { name: '重新生成口令' }) })
    await expect(dialog.getByTestId('end-user-reset-name')).toHaveText('alpha_player')
    await expect.poll(() => focused(page)).toBe('end-user-reset-password')
    await expectControlRow([dialog.getByTestId('end-user-reset-password'), dialog.getByRole('button', { name: '重新生成口令' })], 32)
    const footer = dialog.getByTestId('end-user-reset-submit').locator('..')
    await expectDividerGaps(dialog.getByTestId('end-user-reset-header'), dialog.getByTestId('end-user-reset-body'), footer)

    await page.keyboard.press('Escape')
    await page.setViewportSize(PHONE)
    dialog = await open()
    await expectHeaderRow(dialog, 'end-user-reset', { phone: true, bodyEdge: dialog.getByRole('button', { name: '重新生成口令' }) })
    await expectControlRow([dialog.getByTestId('end-user-reset-password'), dialog.getByRole('button', { name: '重新生成口令' })], 36)
    await expectNoWrappedText(dialog)
  })

  test('trial card dialog on desktop and phone', async ({ page }) => {
    await page.setViewportSize(DESKTOP)
    await page.goto('/license/cards')
    let dialog = await openDialog(page, () => page.getByTestId('card-batch-issue-button').click())
    await dialog.getByTestId('trial-card-allowance').waitFor()

    await expectHeaderRow(dialog, 'trial-card-issue', { bodyEdge: dialog.getByTestId('trial-card-remark') })
    // The fields appear only after the allowance loads; the focus then moves to the first field, never
    // to the header close button.
    await expect.poll(() => focused(page)).toBe('trial-card-tier')
    await expectControlRow([dialog.getByTestId('trial-card-tier'), dialog.getByTestId('trial-card-count')], 32)
    await expectControlRow([dialog.getByTestId('trial-card-remark')], 32)
    const footer = dialog.getByTestId('trial-card-submit').locator('..')
    await expectDividerGaps(dialog.getByTestId('trial-card-issue-header'), dialog.getByTestId('trial-card-issue-body'), footer)

    await page.keyboard.press('Escape')
    await page.setViewportSize(PHONE)
    dialog = await openDialog(page, () => page.getByTestId('card-batch-mobile-issue-button').click())
    await dialog.getByTestId('trial-card-allowance').waitFor()
    await expectHeaderRow(dialog, 'trial-card-issue', { phone: true, bodyEdge: dialog.getByTestId('trial-card-remark') })
    // On phones the fields stack, one per row.
    for (const field of ['trial-card-tier', 'trial-card-count', 'trial-card-remark']) await expectControlRow([dialog.getByTestId(field)], 36)
    await expectNoWrappedText(dialog)
  })
})
