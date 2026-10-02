import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectNoWrappedText } from './helpers/dialog-header-row'

// 营销商城 › 商城公告: the form on the left and the preview on the right share their top edge on a
// wide screen; phones get one column with the preview behind a footer button, no sideways
// scrolling and no wrapped notices. The save buttons sit at the right end of the footer.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }
const LINE = 'Hex-5c25-e685'

const notice = {
  enabled: true,
  title: '售后与兑换说明',
  content: '<p>付款后卡号显示在订单页，请复制到软件里兑换。</p><ul><li>七天内未兑换的卡可以退款</li><li>已兑换的卡不退</li></ul>',
  contact_enabled: true,
  contact_mode: 'link',
  contact_label: '加入群聊',
  contact_value: 'https://example.com/group',
  updated_at: '2026-10-03T08:00:00+08:00',
  market_enabled: false,
}

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: LINE, name: '绘图工坊', status: 'active' }],
      [`/api/v1/apps/${LINE}`]: { app_id: LINE, name: '绘图工坊', status: 'active' },
      [`/api/v1/lines/${LINE}/store-notice`]: notice,
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

type Box = { left: number; right: number; top: number; bottom: number; width: number; height: number }

async function boxOf(locator: Locator): Promise<Box> {
  return locator.evaluate(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }
  })
}

const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(0.5)

async function openPage(page: Page, size: { width: number; height: number }) {
  await mockApi(page)
  await page.setViewportSize(size)
  await page.goto('/market/notice')
  await expect(page.getByTestId('store-notice-form')).toBeVisible()
}

test('the form and the preview stand side by side on a wide screen', async ({ page }) => {
  await openPage(page, DESKTOP)

  const form = await boxOf(page.getByTestId('store-notice-form'))
  const preview = await boxOf(page.getByTestId('store-notice-preview'))
  near(form.top, preview.top)
  expect(preview.left).toBeGreaterThan(form.right)
  near(preview.width, 400)
  const off = await boxOf(page.getByTestId('store-notice-store-off'))
  near(off.left, form.left)
  near(off.right, preview.right)
  await expect(page.getByTestId('store-notice-preview').getByTestId('store-notice-contact-wide').getByTestId('store-contact-link')).toHaveText('加入群聊')

  // The title count and the body count end on the form's right edge, like the inputs.
  const title = await boxOf(page.getByTestId('store-notice-title-input'))
  near((await boxOf(page.getByTestId('store-notice-title-count'))).right, title.right)
  near((await boxOf(page.getByTestId('store-notice-text-count'))).right, title.right)

  // The three ways sit in one row of equal buttons, the label and the address side by side.
  const modes = await Promise.all(['upload', 'direct', 'link'].map(mode => boxOf(page.getByTestId(`store-notice-mode-${mode}`))))
  for (const mode of modes) {
    near(mode.top, modes[0]!.top)
    near(mode.width, modes[0]!.width)
  }
  const label = await boxOf(page.getByTestId('store-notice-label'))
  const value = await boxOf(page.getByTestId('store-notice-value'))
  near(label.top, value.top)
  near(label.height, value.height)

  await expect(page.getByTestId('store-notice-preview-open')).toBeHidden()
  const save = await boxOf(page.getByTestId('store-notice-save'))
  const footer = await boxOf(page.getByTestId('store-notice-footer'))
  near(save.right, footer.right)
  await expect(page.getByTestId('store-notice-save')).toBeDisabled()
  await page.getByTestId('store-notice-title-input').fill('新的标题')
  await expect(page.getByTestId('store-notice-save')).toBeEnabled()
  await expect(page.getByTestId('store-notice-preview').getByTestId('store-notice-title')).toHaveText('新的标题')
})

test('phones keep one column with the preview behind a footer button', async ({ page }) => {
  await openPage(page, PHONE)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(PHONE.width)

  await expect(page.getByTestId('store-notice-preview')).toBeHidden()
  const form = await boxOf(page.getByTestId('store-notice-form'))
  expect(form.right).toBeLessThanOrEqual(PHONE.width)
  await expect(page.getByTestId('store-notice-store-off').getByText('商城没开，买家看不到公告', { exact: true })).toBeVisible()
  await expectNoWrappedText(page.getByTestId('store-notice-store-off'))
  for (const mode of ['upload', 'direct', 'link']) await expectNoWrappedText(page.getByTestId(`store-notice-mode-${mode}`))

  // The footer keeps clear of the layout's brand in its middle: preview left, save right.
  const brand = await boxOf(page.getByTestId('admin-layout-mobile-footer-brand'))
  expect((await boxOf(page.getByTestId('store-notice-preview-open'))).right).toBeLessThan(brand.left)
  expect((await boxOf(page.getByTestId('store-notice-save'))).left).toBeGreaterThan(brand.right)
  await expect(page.getByTestId('store-notice-discard')).toBeHidden()

  await page.getByTestId('store-notice-preview-open').click()
  const dialog = page.getByTestId('store-notice-preview-dialog')
  await expect(dialog.getByTestId('store-notice')).toBeVisible()
  const box = await boxOf(dialog)
  expect(box.left).toBeGreaterThanOrEqual(0)
  expect(box.right).toBeLessThanOrEqual(PHONE.width)
})
