import { expect, test, type Page } from '@playwright/test'
import { mockScrollbarContentAlignmentApi } from './helpers/scrollbar-content-alignment'

async function openAppConfig(page: Page, description: string, width: number) {
  await mockScrollbarContentAlignmentApi(page)
  await page.route('**/api/v1/apps/app-scrollbar', route => route.fulfill({
    json: {
      app_id: 'app-scrollbar',
      name: 'Demo',
      description,
      status: 'active',
      billing_mode: 'time',
      login_mode: 'account,card',
      agent_enabled: true,
      cloud_enabled: true,
      market_enabled: true,
      promotion_enabled: true,
    },
  }))
  await page.setViewportSize({ width, height: 900 })
  await page.goto('/apps/info?id=app-scrollbar')
  await expect(page.getByTestId('app-config-tabs-list')).toBeVisible()
}

async function box(page: Page, testId: string) {
  const found = await page.getByTestId(testId).boundingBox()
  expect(found, testId).not.toBeNull()
  return found!
}

// An application may be created without a description; the heading must keep the tabs on their
// own row under the title either way.
for (const description of ['', 'Demo line for the east region resellers']) {
  for (const width of [1440, 1280, 1024]) {
    test(`keeps the config tabs under the title ${description ? 'with' : 'without'} a description at ${width}px`, async ({ page }) => {
      await openAppConfig(page, description, width)

      const identity = await box(page, 'app-config-identity')
      const badge = await box(page, 'app-config-app-id')
      const tabs = await box(page, 'app-config-tabs-list')
      expect(tabs.y, 'tabs sit below the title row').toBeGreaterThanOrEqual(identity.y + identity.height - 0.5)

      if (width >= 1280) {
        // The id badge ends where the tabs row ends.
        expect(Math.abs(badge.x + badge.width - (tabs.x + tabs.width))).toBeLessThanOrEqual(0.5)
        const descriptionText = page.getByTestId('app-config-description')
        if (description) {
          await expect(descriptionText).toBeVisible()
          const text = await box(page, 'app-config-description')
          const group = await box(page, 'app-config-heading-group')
          expect(Math.abs(text.y + text.height / 2 - (identity.y + identity.height / 2)), 'description shares the title row').toBeLessThanOrEqual(1)
          expect(Math.abs(text.x + text.width - (group.x + group.width)), 'description runs to the right edge').toBeLessThanOrEqual(0.5)
        } else {
          await expect(descriptionText).toHaveCount(0)
        }
      }
    })
  }
}
