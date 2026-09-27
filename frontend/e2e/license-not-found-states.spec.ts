import { expect, test, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { cardBatchFixture, trialAllowanceFixture } from './helpers/card-batch-fixtures'

// These run through the real api client, whose interceptor rewrites errors to { status, message };
// unit tests that reject with a hand-made error object cannot see how pages read that shape.
async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/v1/license/cards/missing' || path === '/api/v1/license/users/missing' || path === '/api/v1/license/cards/lookup') {
      await route.fulfill({ status: 404, json: { error: 'not found' } })
      return
    }
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active' }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', login_mode: 'account' },
      '/api/v1/license/cards': { items: [cardBatchFixture()], total: 1 },
      '/api/v1/license/cards/allowance': trialAllowanceFixture,
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

test.beforeEach(async ({ page }) => {
  await mockApi(page)
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('shows a missing batch as not found', async ({ page }) => {
  await page.goto('/license/cards/missing')
  await expect(page.getByText('批次不存在')).toBeVisible()
  await expect(page.getByRole('button', { name: '返回卡密管理' })).toBeVisible()
})

test('shows a missing identity as not found', async ({ page }) => {
  await page.goto('/license/users/missing')
  await expect(page.getByText('用户不存在或已注销')).toBeVisible()
})

test('shows an unknown card number as not found rather than as a failure', async ({ page }) => {
  await page.goto('/license/cards')
  await page.getByTestId('card-batch-lookup-button').click()
  await page.getByTestId('card-lookup-code').fill('zzzzz-zzzzz-zzzzz-zzzzz')
  await page.getByTestId('card-lookup-submit').click()
  await expect(page.getByTestId('card-lookup-not-found')).toBeVisible()
  await expect(page.getByTestId('card-lookup-failed')).toHaveCount(0)
})
