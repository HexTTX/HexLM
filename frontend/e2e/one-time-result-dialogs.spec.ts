import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { cardBatchFixture, trialAllowanceFixture } from './helpers/card-batch-fixtures'
import { endUserFixture } from './helpers/end-user-fixtures'

// Card numbers and new passwords are shown once; only the explicit button may close their dialogs.
async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account' },
      '/api/v1/license/cards': { items: [cardBatchFixture()], total: 1 },
      '/api/v1/license/cards/allowance': trialAllowanceFixture,
      '/api/v1/license/users': request.method() === 'POST'
        ? endUserFixture({ id: 'e2e-new', user_name: 'bravo' })
        : { items: [endUserFixture()], total: 1 },
    }
    if (path === '/api/v1/license/cards/trial') {
      await route.fulfill({ status: 201, json: { batch: cardBatchFixture({ order_no: 'ORD-E2E-NEW' }), codes: ['7K2QD-9XWMA-3PH8N-TZ4RB'] } })
      return
    }
    if (path.endsWith('/reset-password')) {
      await route.fulfill({ json: { message: 'ok' } })
      return
    }
    await route.fulfill({ status: request.method() === 'POST' ? 201 : 200, json: responses[path] ?? {} })
  })
}

async function expectStaysOpen(page: Page, dialog: Locator) {
  await expect(dialog).toBeVisible()
  await expect(dialog.getByText('Close', { exact: true })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(dialog).toBeVisible()
  await page.mouse.click(5, 5)
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: '我已保存，关闭' }).click()
  await expect(dialog).toHaveCount(0)
}

test.beforeEach(async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('keeps the issued trial card numbers open until they are saved', async ({ page }) => {
  await page.goto('/license/cards')
  await page.getByTestId('card-batch-issue-button').click()
  await page.getByTestId('trial-card-remark').fill('e2e')
  await page.getByTestId('trial-card-submit').click()
  await expectStaysOpen(page, page.getByTestId('trial-card-result'))
})

test('keeps a new account password open until it is saved', async ({ page }) => {
  await page.goto('/license/users')
  await page.getByTestId('end-user-create-button').click()
  await page.getByTestId('end-user-create-name').fill('bravo')
  await page.getByTestId('end-user-create-submit').click()
  await expectStaysOpen(page, page.getByTestId('end-user-create-result'))
})

test('keeps a reset password open until it is saved', async ({ page }) => {
  await page.goto('/license/users')
  await page.getByTestId('end-user-row').first().getByTestId('end-user-action-trigger').click()
  await page.getByTestId('end-user-action-reset-password').click()
  await page.getByTestId('end-user-reset-submit').click()
  await expectStaysOpen(page, page.getByTestId('end-user-reset-result'))
})
