/******************************************************************************
 *  File: frontend/e2e/docs-sdk-scrollbar-layout.spec.ts
 *  Description: Frontend module for docs-sdk-scrollbar-layout spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-01
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test } from '@playwright/test'
import { mockScrollbarContentAlignmentApi } from './helpers/scrollbar-content-alignment'

const sdkFixture = {
  sdk_list: [
    {
      id: 'csharp',
      name: 'C# SDK',
      language: 'CSharp',
      icon: 'Hash',
      version: '1.2.0',
      size: '128KB',
      updated: '2026-05-18',
      features: ['授权验证', '卡密激活'],
      download_url: 'https://example.test/csharp.zip',
      github_url: '',
      doc_url: '/docs/guide?lang=csharp',
      color: 'text-blue-500',
      bg: 'bg-blue-500/10',
    },
  ],
  install_commands: [{ language: 'CSharp', command: 'dotnet add package HexLM' }],
  changelog: [{ tag: 'NEW', sdk: 'C# SDK', version: 'v1.2.0', desc: '新增云存储 helper', date: '2026-05-18' }],
}

test.beforeEach(async ({ page }) => {
  await mockScrollbarContentAlignmentApi(page)
  await page.route('**/api/v1/docs/sdk', route => route.fulfill({ json: sdkFixture }))
})

test('aligns SDK panels with the shared page boundary when the scrollbar consumes layout width', async ({ page, browserName }) => {
  // Reason: Firefox headless does not reserve a stable scrollbar gutter for these layout assertions.
  test.skip(browserName !== 'chromium', 'Firefox headless does not reserve a stable scrollbar gutter')
  await page.setViewportSize({ width: 1440, height: 844 })
  await page.goto('/docs/sdk')

  const scrollPage = page.getByTestId('docs-sdk-page')
  const contentPanel = page.getByTestId('docs-sdk-list-grid')
  await expect(scrollPage).toBeVisible()
  await expect(contentPanel).toBeVisible()

  await scrollPage.evaluate(element => {
    element.style.scrollbarGutter = 'stable'
    window.dispatchEvent(new Event('resize'))
  })

  await expect.poll(() => scrollPage.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
  await expect.poll(async () => {
    const [pageBox, contentBox, paddingRight] = await Promise.all([
      scrollPage.boundingBox(),
      contentPanel.boundingBox(),
      scrollPage.evaluate(element => Number.parseFloat(getComputedStyle(element).paddingRight)),
    ])

    expect(pageBox).not.toBeNull()
    expect(contentBox).not.toBeNull()
    const expectedContentRight = (pageBox?.x ?? 0) + (pageBox?.width ?? 0) - paddingRight
    const contentRight = (contentBox?.x ?? 0) + (contentBox?.width ?? 0)
    return Math.abs(expectedContentRight - contentRight)
  }).toBeLessThanOrEqual(0.5)
})
