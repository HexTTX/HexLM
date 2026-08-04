import { test } from '@playwright/test'
import { expectScrollbarContentAlignment, mockScrollbarContentAlignmentApi } from './helpers/scrollbar-content-alignment'

test.beforeEach(async ({ page }) => { await mockScrollbarContentAlignmentApi(page) })

test('aligns payment channel panels with header actions when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await expectScrollbarContentAlignment(page, { contentTestId: 'payment-channel-content', pageTestId: 'payment-channel-page', path: '/market/payment' })
})
