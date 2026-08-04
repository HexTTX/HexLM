import { test } from '@playwright/test'
import {
  expectScrollbarContentAlignment,
  mockScrollbarContentAlignmentApi,
} from './helpers/scrollbar-content-alignment'

test.beforeEach(async ({ page }) => {
  await mockScrollbarContentAlignmentApi(page)
})

test('aligns script error log panels with header actions when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')

  await expectScrollbarContentAlignment(page, {
    contentTestId: 'script-error-content',
    pageTestId: 'script-error-page',
    path: '/audit/script-errors',
  })
})
