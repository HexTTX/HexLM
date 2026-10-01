import { expect, test, type Page } from '@playwright/test'

// The agent portal's 运行概况 reads its figures from the agent endpoints, which count only the
// agent's own customers; the page shows those figures as they come.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }

async function mockAgentPortal(page: Page, requested: string[]) {
  await page.route('**/auth/refresh', route => route.fulfill({ json: { access_token: 'e2e-agent-token', expires_in: 3600 } }))
  await page.route('**/auth/me', route => route.fulfill({ json: { id: 'e2e-agent', username: 'E2E Agent', role: 'agent', granted_cfg: [] } }))
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    requested.push(path)
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/agent/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active', user_count: 3, online_count: 1 }],
      '/api/v1/agent/dashboard/user-stats': { total_users: 3, active_users: 2, new_users: 1, online_users: 1 },
      '/api/v1/agent/dashboard/trends': { points: [] },
      '/api/v1/agent/dashboard/region-distribution': { regions: [{ name: '广东省', count: 3, percent: 100 }], total: 3 },
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

async function expectNoHorizontalOverflow(page: Page) {
  const viewport = await page.evaluate(() => ({ clientWidth: document.documentElement.clientWidth, scrollWidth: document.documentElement.scrollWidth }))
  expect(viewport.scrollWidth).toBe(viewport.clientWidth)
}

for (const viewport of [DESKTOP, PHONE]) {
  test.describe(`agent dashboard at ${viewport.width}px`, () => {
    test.beforeEach(async ({ page }) => {
      await page.setViewportSize(viewport)
    })

    test('the dashboard reads only the agent endpoints and shows their user figures', async ({ page }) => {
      const requested: string[] = []
      await mockAgentPortal(page, requested)
      await page.goto('/agent-portal/dashboard')

      await expect(page.getByText('3 用户')).toBeVisible()
      await expect(page.getByText('广东省').first()).toBeVisible()
      expect(requested).toContain('/api/v1/agent/dashboard/user-stats')
      expect(requested).toContain('/api/v1/agent/dashboard/trends')
      expect(requested).toContain('/api/v1/agent/dashboard/region-distribution')
      expect(requested.filter(path => path.startsWith('/api/v1/dashboard'))).toEqual([])
      await expectNoHorizontalOverflow(page)
    })
  })
}
