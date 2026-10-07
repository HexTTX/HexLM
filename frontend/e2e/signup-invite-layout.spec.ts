import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockScrollbarContentAlignmentApi } from './helpers/scrollbar-content-alignment'

// The invite reward block sits under the sign-up gift and lines up with it: same edges, the reward
// field over the gift field, the monthly cap level with the reward.
async function openMarketing(page: Page, width: number) {
  await mockScrollbarContentAlignmentApi(page)
  await page.route('**/api/v1/lines/app-scrollbar/signup', route => route.fulfill({
    json: {
      oauth_signup: 'full', signup_mode: 'mixed', scan_issuers: 'wechat,qq', account_kinds: 'email,phone', idle_purge_days: 0,
      agreement_url: '', gift_enabled: true, gift_minutes: 60, gift_coin: 0, gift_start: '', gift_end: '',
      invite_enabled: true, invite_minutes: 1440, invite_coin: 0, invite_monthly_cap: 5,
    },
  }))
  await page.setViewportSize({ width, height: 900 })
  await page.goto('/apps/info?id=app-scrollbar')
  await page.getByRole('tab', { name: '营销策略' }).click()
  await expect(page.getByTestId('signup-invite-section')).toBeVisible()
  await page.waitForTimeout(300)
}

async function box(locator: Locator) {
  const found = await locator.boundingBox()
  expect(found).not.toBeNull()
  return found!
}

for (const width of [1440, 390]) {
  test(`lines the invite reward up with the sign-up gift at ${width}px`, async ({ page }) => {
    await openMarketing(page, width)

    const gift = await box(page.getByTestId('signup-benefit-section'))
    const invite = await box(page.getByTestId('signup-invite-section'))
    expect(Math.abs(invite.x - gift.x)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(invite.width - gift.width)).toBeLessThanOrEqual(0.5)
    expect(invite.y).toBeGreaterThan(gift.y + gift.height - 0.5)

    // The reward field sits under the gift field, unit menu under unit menu.
    const giftTime = await box(page.locator('#trial-time'))
    const inviteTime = await box(page.locator('#invite-time'))
    expect(Math.abs(inviteTime.x - giftTime.x)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(inviteTime.width - giftTime.width)).toBeLessThanOrEqual(0.5)
    const giftUnit = await box(page.getByTestId('trial-time-unit'))
    const inviteUnit = await box(page.getByTestId('signup-invite-time-unit'))
    expect(Math.abs(inviteUnit.x + inviteUnit.width - (giftUnit.x + giftUnit.width))).toBeLessThanOrEqual(0.5)
    await expect(page.locator('#invite-time')).toHaveValue('1')

    // The monthly cap is as tall as the reward and, side by side, on its top edge.
    const cap = await box(page.getByTestId('signup-invite-cap'))
    expect(Math.abs(cap.height - inviteTime.height)).toBeLessThanOrEqual(0.5)
    if (width >= 640) expect(Math.abs(cap.y - inviteTime.y)).toBeLessThanOrEqual(0.5)

    // Both switches end on the same right edge.
    const giftToggle = await box(page.getByTestId('signup-benefit-section').getByText('已启用', { exact: true }))
    const inviteToggle = await box(page.getByTestId('signup-invite-toggle'))
    expect(Math.abs(inviteToggle.x + inviteToggle.width - (giftToggle.x + giftToggle.width))).toBeLessThanOrEqual(0.5)
    expect(Math.abs(inviteToggle.height - giftToggle.height)).toBeLessThanOrEqual(0.5)

    // Nothing in the block wraps, and the page does not scroll sideways.
    const wrapped = await page.getByTestId('signup-invite-section').evaluate((section) => {
      const out: string[] = []
      for (const el of Array.from(section.querySelectorAll('*'))) {
        const texts = Array.from(el.childNodes).filter(node => node.nodeType === 3 && (node.textContent || '').trim())
        const tops = new Set<number>()
        for (const node of texts) {
          const range = document.createRange()
          range.selectNodeContents(node)
          for (const rect of Array.from(range.getClientRects())) if (rect.width && rect.height) tops.add(Math.round(rect.top))
        }
        if (tops.size > 1) out.push((el.textContent || '').trim())
      }
      return out
    })
    expect(wrapped).toEqual([])
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(overflow).toBe(0)
  })
}
