import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectDividerGaps, expectHeaderRow, expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// The owner's 编辑代理商 dialog carries the 委托权限 group: two switch rows (重置口令, 挂失补发), off by
// default, in the form dialog style (32px rows on desktop, 36px on phones) and lined up with the
// fields above them.

const agent = {
  id: 'agent-1', user_id: 'e2e-admin', name: '华东代理', contact: '张三', phone: '13800000000', email: 'agent@example.com',
  level: 'gold', status: 'active', discount_rate: 85, balance: 5200, total_sales: 18800, total_orders: 36, commission_rate: 12,
  authorized_apps: ['app-e2e'], granted_cfg: ['DogSwap'], username: 'east-agent', remark: '', last_active_at: '2026-09-20T00:00:00Z',
  created_at: '2026-09-01T00:00:00Z', updated_at: '2026-09-01T00:00:00Z',
}

async function mockAgentAdmin(page: Page, saved: unknown[]) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'PUT' || request.method() === 'POST') {
      saved.push(request.postDataJSON())
      await route.fulfill({ json: agent })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'app-e2e', name: 'E2E App', status: 'active' }, { app_id: 'app-two', name: 'Second App', status: 'active' }],
      '/api/v1/apps/app-e2e': { app_id: 'app-e2e', name: 'E2E App', status: 'active', agent_enabled: true },
      '/api/v1/agents': { total: 1, items: [agent] },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function box(locator: Locator) {
  const value = await locator.boundingBox()
  expect(value).not.toBeNull()
  return value!
}

async function openEditor(page: Page, phone: boolean) {
  await page.goto('/agent/list')
  if (phone) {
    const card = page.getByTestId('agent-mobile-card').first()
    await card.getByRole('button', { name: '更多操作' }).click()
    await page.getByRole('menuitem', { name: '编辑' }).click()
  } else {
    await page.getByTestId('agent-desktop-edit-button').first().click()
  }
  const dialog = page.getByTestId('agent-edit-dialog')
  await waitForDialogSettled(dialog)
  return dialog
}

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  const phone = viewport.width < 640

  test(`edits the delegated grants in the agent dialog at ${viewport.width}px`, async ({ page }) => {
    const saved: unknown[] = []
    await page.setViewportSize(viewport)
    await mockAgentAdmin(page, saved)
    const dialog = await openEditor(page, phone)

    await expectHeaderRow(dialog, 'agent-edit', { phone })
    const panel = dialog.getByTestId('agent-edit-grants-panel')
    await panel.scrollIntoViewIfNeeded()
    await expect(panel).toContainText('委托权限')

    // Two rows of one height on one line, filling the same columns as the fields above.
    const rows = [dialog.getByTestId('agent-grant-row-UserPwdReset'), dialog.getByTestId('agent-grant-row-DogSwap')]
    await expect(rows[0]!).toHaveText('重置口令')
    await expect(rows[1]!).toHaveText('挂失补发')
    const [first, second] = await Promise.all(rows.map(box))
    const rowHeight = phone ? 36 : 32
    for (const row of [first, second]) expect(Math.abs(row.height - rowHeight)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(first.y - second.y)).toBeLessThanOrEqual(0.5)
    const [name, contact] = await Promise.all([dialog.locator('#agent-name'), dialog.locator('#agent-contact')].map(box))
    expect(Math.abs(first.x - name.x)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(second.x + second.width - (contact.x + contact.width))).toBeLessThanOrEqual(0.5)
    expect(Math.abs(first.width - second.width)).toBeLessThanOrEqual(0.5)
    // The third grant starts a second line under the first, one gap below, in the same column.
    const unbindRow = dialog.getByTestId('agent-grant-row-OAuthUnbind')
    await expect(unbindRow).toHaveText('解绑第三方')
    const third = await box(unbindRow)
    expect(Math.abs(third.height - rowHeight)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(third.x - first.x)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(third.width - first.width)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(third.y - (first.y + first.height + 8))).toBeLessThanOrEqual(0.5)
    // Each switch sits centered in its row, against the row's right edge padding.
    for (const [row, grant] of [[first, 'UserPwdReset'], [second, 'DogSwap']] as const) {
      const toggle = await box(dialog.getByTestId(`agent-grant-${grant}`))
      expect(Math.abs(toggle.y + toggle.height / 2 - (row.y + row.height / 2))).toBeLessThanOrEqual(0.5)
      expect(Math.abs(row.x + row.width - (toggle.x + toggle.width) - 12)).toBeLessThanOrEqual(1)
    }

    const reset = dialog.getByTestId('agent-grant-UserPwdReset')
    const dogSwap = dialog.getByTestId('agent-grant-DogSwap')
    await expect(reset).toHaveAttribute('aria-checked', 'false')
    await expect(dogSwap).toHaveAttribute('aria-checked', 'true')
    // Clicking the row's label toggles its switch.
    await rows[0]!.getByText('重置口令').click()
    await expect(reset).toHaveAttribute('aria-checked', 'true')
    await dogSwap.click()
    await expect(dogSwap).toHaveAttribute('aria-checked', 'false')

    if (phone) await expectNoWrappedText(dialog)
    // On desktop the new group keeps 8px around every divider, the last one included.
    else await expectDividerGaps(dialog.getByTestId('agent-edit-header'), dialog.getByTestId('agent-edit-scroll-area'), dialog.getByTestId('agent-edit-footer'))
    await dialog.getByRole('button', { name: '保存', exact: true }).click()
    await expect.poll(() => saved.length).toBe(1)
    expect(saved[0]).toMatchObject({ granted_cfg: ['UserPwdReset'] })
  })
}

test('starts a new agent with every grant off', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await mockAgentAdmin(page, [])
  await page.goto('/agent/list')
  await page.getByTestId('agent-list-desktop-add-button').click()
  const dialog = page.getByTestId('agent-edit-dialog')
  await waitForDialogSettled(dialog)
  await expect(dialog.getByTestId('agent-grant-UserPwdReset')).toHaveAttribute('aria-checked', 'false')
  await expect(dialog.getByTestId('agent-grant-DogSwap')).toHaveAttribute('aria-checked', 'false')
  await expect(dialog.getByTestId('agent-grant-OAuthUnbind')).toHaveAttribute('aria-checked', 'false')
})
