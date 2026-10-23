import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

// The message push page: send records whose columns line up across rows on desktop, one card per
// send on phones, the detail and send dialogs, and the scene text cards side by side.

const person = {
  id: 'u-1', app_id: 'e2e-app', mode: 'account', user_name: 'alpha_player', email_masked: 'a***@example.com', phone_masked: '', dog_serial: null,
  level: 3, created_at: '2026-09-01T00:00:00Z', last_seen_at: null, state: 'active', held: false,
  entitlement: { expires_at: '2026-12-31T00:00:00Z', active_tier: 'Mont', permanent: false, coin_balance: 0, freeze_until: null, trial_grant: false, active_edition_id: null },
}

const sends = [
  {
    send_id: 'send-1', app_id: 'e2e-app', sender_account_id: 'e2e-admin', sender_name: 'E2E Admin', priority: 'mandatory', style_id: 0,
    content: '服务器将于今晚 23:00 到 23:30 维护，期间无法登录，请提前保存工作。', target_count: 1284, queued_count: 1201, skip_opt_out: 0, skip_capped: 0,
    skip_full: 3, skip_held: 80, seen_count: 976, created_at: '2026-09-30T08:00:00Z', end_user_id: null, filter: '{"status":"active","mode":"account"}',
    withdrawn_at: null, status: 'active', mode: 'account',
  },
  {
    send_id: 'send-2', app_id: 'e2e-app', sender_account_id: 'e2e-admin', sender_name: 'E2E Admin', priority: 'promo', style_id: 0,
    content: '国庆年卡八折，今天是最后一天。', target_count: 1, queued_count: 1, skip_opt_out: 0, skip_capped: 0, skip_full: 0, skip_held: 0,
    seen_count: 0, created_at: '2026-09-29T08:00:00Z', end_user_id: 'u-1', filter: '', withdrawn_at: '2026-09-29T09:00:00Z', status: '', mode: '', target: person,
  },
]

const sceneTexts = {
  items: [
    { text_id: 't-1', app_id: 'e2e-app', scene: 'expiry_ahead', variant: '', enabled: true, style_id: 0, content: '你的时长将在 {到期时间} 到期，还剩 {剩余天数} 天，记得及时续费。', updated_at: '2026-09-30T08:00:00Z' },
    { text_id: '', app_id: 'e2e-app', scene: 'freeze_ending', variant: '', enabled: false, style_id: 0, content: '', updated_at: '0001-01-01T00:00:00Z' },
    { text_id: '', app_id: 'e2e-app', scene: 'enforce_notice', variant: '', enabled: true, style_id: 0, content: '', updated_at: '0001-01-01T00:00:00Z' },
    { text_id: 't-2', app_id: 'e2e-app', scene: 'appeal_result', variant: 'approved', enabled: true, style_id: 0, content: '你的申诉 {申诉号} 已通过，相关限制已解除。', updated_at: '2026-09-30T08:00:00Z' },
    { text_id: '', app_id: 'e2e-app', scene: 'appeal_result', variant: 'rejected', enabled: true, style_id: 0, content: '', updated_at: '0001-01-01T00:00:00Z' },
  ],
}

async function setup(page: Page, width: number, height: number) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path === '/api/v1/cloud/pushes/preview') {
      return route.fulfill({ json: { target_count: 1284, queued_count: 1201, skip_opt_out: 0, skip_capped: 0, skip_full: 3, skip_held: 80 } })
    }
    const map: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: 'e2e-app', name: 'E2E App', status: 'active', cloud_enabled: true }],
      '/api/v1/apps/e2e-app': { app_id: 'e2e-app', name: 'E2E App', cloud_enabled: true },
      '/api/v1/cloud/pushes': { items: sends, total: sends.length },
      '/api/v1/cloud/pushes/send-1': sends[0],
      '/api/v1/cloud/scene-texts': sceneTexts,
      '/api/v1/license/users': { items: [person], total: 1 },
    }
    await route.fulfill({ json: map[path] ?? {} })
  })
  await page.setViewportSize({ width, height })
}

async function box(locator: Locator) {
  const value = await locator.boundingBox()
  expect(value).not.toBeNull()
  return value!
}

async function expectNoHorizontalOverflow(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0)
}

// Fails on visible text that breaks onto more than one line, measuring the text nodes only. The
// owner's own message text wraps like any written text: the body, the detail and the preview.
async function expectNoWrap(page: Page, label: string) {
  await page.waitForTimeout(350)
  const found = await page.evaluate(() => {
    const out: string[] = []
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_ELEMENT)
    while (walker.nextNode()) {
      const element = walker.currentNode as HTMLElement
      if (element.closest('textarea, [data-testid$="-detail-content"], [data-testid$="-preview"] span')) continue
      const texts = Array.from(element.childNodes).filter(node => node.nodeType === 3 && (node.textContent || '').trim())
      if (!texts.length || !element.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue
      const tops = new Set<number>()
      for (const node of texts) {
        const range = document.createRange()
        range.selectNodeContents(node)
        for (const rect of Array.from(range.getClientRects())) if (rect.width > 0 && rect.height > 0) tops.add(Math.round(rect.top))
      }
      if (tops.size > 1) out.push((element.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 100))
    }
    return out
  })
  expect(found, `wrapped text on ${label}`).toEqual([])
}

test('lines the send records up in columns on desktop', async ({ page }) => {
  await setup(page, 1440, 900)
  await page.goto('/cloud/push')
  const rows = page.getByTestId('push-send-row')
  await expect(rows).toHaveCount(2)

  // The priority has a column of its own; each column title sits over its cells.
  const titles = await page.getByTestId('push-list-header').evaluate(head => Array.from(head.children).map(cell => cell.getBoundingClientRect().left))
  for (const [index, cell] of ['push-send-priority-cell', 'push-send-target-cell', 'push-send-content-cell', 'push-send-counts-cell', 'push-send-created-cell'].entries()) {
    const [first, second] = await Promise.all([box(rows.nth(0).getByTestId(cell)), box(rows.nth(1).getByTestId(cell))])
    expect(Math.abs(first.x - second.x), cell).toBeLessThanOrEqual(0.5)
    expect(Math.abs(first.width - second.width), cell).toBeLessThanOrEqual(0.5)
    expect(Math.abs(first.x - titles[index]!), cell).toBeLessThanOrEqual(0.5)
  }
  await expect(rows.nth(0).getByTestId('push-send-priority')).toBeHidden()
  // The tabs sit on the list's left edge at the 36px of the toolbar rows on the other two-tab pages.
  const [tabs, list] = await Promise.all([box(page.getByTestId('push-tabs')), box(page.getByTestId('push-list'))])
  expect(Math.abs(tabs.x - list.x)).toBeLessThanOrEqual(1)
  expect(Math.round(tabs.height)).toBe(36)
  await expect(rows.nth(0).getByTestId('push-send-counts')).toHaveText('目标 1284 人 · 已挂 1201 · 已看 976 · 跳过 83')
  await expectNoHorizontalOverflow(page)
})

test('puts the scene text cards side by side with their controls aligned', async ({ page }) => {
  await setup(page, 1440, 900)
  await page.goto('/cloud/push')
  await page.getByTestId('push-tab-scenes').click()
  const expiry = page.getByTestId('scene-text-expiry_ahead')
  const freeze = page.getByTestId('scene-text-freeze_ending')
  await expect(expiry).toBeVisible()

  const [left, right] = await Promise.all([box(expiry), box(freeze)])
  expect(Math.abs(left.y - right.y)).toBeLessThanOrEqual(0.5)
  expect(Math.abs(left.height - right.height)).toBeLessThanOrEqual(0.5)
  for (const part of ['content', 'save']) {
    const [a, b] = await Promise.all([box(page.getByTestId(`scene-text-expiry_ahead-${part}`)), box(page.getByTestId(`scene-text-freeze_ending-${part}`))])
    expect(Math.abs(a.y - b.y), part).toBeLessThanOrEqual(0.5)
  }
  // The switch sits on the title's line.
  const [switchBox, content] = await Promise.all([box(page.getByTestId('scene-text-expiry_ahead-enabled')), box(page.getByTestId('scene-text-expiry_ahead-content'))])
  expect(switchBox.x + switchBox.width).toBeCloseTo(content.x + content.width, 0)
  await expect(page.getByTestId('scene-text-expiry_ahead-preview')).toContainText('还剩 3 天')

  // The enforcement notice opens the second row on the left, with its badge where a switch would be.
  const notice = page.getByTestId('scene-text-enforce_notice')
  const noticeBox = await box(notice)
  expect(Math.abs(noticeBox.x - left.x)).toBeLessThanOrEqual(0.5)
  expect(Math.abs(noticeBox.width - left.width)).toBeLessThanOrEqual(0.5)
  expect(noticeBox.y).toBeGreaterThan(left.y + left.height)
  const [badge, noticeContent] = await Promise.all([box(page.getByTestId('scene-text-enforce_notice-mandatory')), box(page.getByTestId('scene-text-enforce_notice-content'))])
  expect(badge.x + badge.width).toBeCloseTo(noticeContent.x + noticeContent.width, 0)
  await expect(page.getByTestId('scene-text-enforce_notice-content')).toHaveAttribute('placeholder', '检测到异常使用，账号暂时{处置}，到期后自动恢复。')
  await expect(page.getByTestId('scene-text-enforce_notice-preview')).toHaveText('发出去是这样：检测到异常使用，账号暂时不能免费更换新设备，到期后自动恢复。')

  // The appeal result sits beside the notice, one box per verdict; the two cards end their save buttons on one line.
  const appeal = await box(page.getByTestId('scene-text-appeal_result'))
  expect(Math.abs(appeal.y - noticeBox.y)).toBeLessThanOrEqual(0.5)
  expect(Math.abs(appeal.height - noticeBox.height)).toBeLessThanOrEqual(0.5)
  expect(Math.abs(appeal.x - right.x)).toBeLessThanOrEqual(0.5)
  const [noticeSave, appealSave] = await Promise.all([box(page.getByTestId('scene-text-enforce_notice-save')), box(page.getByTestId('scene-text-appeal_result-save'))])
  expect(Math.abs(noticeSave.y - appealSave.y)).toBeLessThanOrEqual(0.5)
  const [approvedBox, rejectedBox] = await Promise.all([box(page.getByTestId('scene-text-appeal_result-approved-content')), box(page.getByTestId('scene-text-appeal_result-rejected-content'))])
  expect(Math.abs(approvedBox.x - rejectedBox.x)).toBeLessThanOrEqual(0.5)
  expect(Math.abs(approvedBox.width - rejectedBox.width)).toBeLessThanOrEqual(0.5)
  await expect(page.getByTestId('scene-text-appeal_result-approved-preview')).toHaveText('发出去是这样：你的申诉 A7K2M9QX 已通过，相关限制已解除。')
  await expect(page.getByTestId('scene-text-appeal_result-rejected-preview')).toHaveText('发出去是这样：你的申诉未通过，原处置保持不变。')
  await expectNoHorizontalOverflow(page)
})

test('keeps the message pages on one line at phone width', async ({ page }) => {
  await setup(page, 390, 844)
  await page.goto('/cloud/push')
  await expect(page.getByTestId('push-send-row')).toHaveCount(2)
  await expect(page.getByTestId('push-send-counts-short').first()).toHaveText('挂 1201 · 看 976 · 跳 83')
  await expectNoWrap(page, 'records')
  await expectNoHorizontalOverflow(page)

  await page.getByTestId('push-send-row').first().click()
  await expect(page.getByTestId('push-send-detail-content')).toBeVisible()
  await expect(page.getByTestId('push-send-detail-meta')).toContainText('E2E Admin 发送')
  await expectNoWrap(page, 'detail')
  await page.keyboard.press('Escape')

  await page.getByTestId('push-mobile-send-button').click()
  await expect(page.getByTestId('push-send-dialog')).toBeVisible()
  await expectNoWrap(page, 'send one')
  await page.getByTestId('push-send-tab-filter').click()
  await expect(page.getByTestId('push-send-preview')).toContainText('发给 1284 人，约跳过 83 人')
  await expectNoWrap(page, 'send filtered')
  await page.keyboard.press('Escape')

  await page.getByTestId('push-tab-scenes').click()
  await expect(page.getByTestId('scene-text-expiry_ahead')).toBeVisible()
  await expect(page.getByTestId('scene-text-enforce_notice-mandatory')).toBeVisible()
  await expect(page.getByTestId('scene-text-appeal_result-mandatory')).toBeVisible()
  await expectNoWrap(page, 'scene texts')
  await expectNoHorizontalOverflow(page)
})
