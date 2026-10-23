import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'
import { expectNoWrappedText, waitForDialogSettled } from './helpers/dialog-header-row'

// 渠道分销 › 专属链接: every row keeps its name, link, time and buttons in the same columns, the
// owner's row leaves the take-back place empty so the buttons line up, and phones keep one card per
// row with the actions in a menu, without sideways scrolling or wrapped notices.

const DESKTOP = { width: 1440, height: 900 }
const PHONE = { width: 390, height: 844 }
const LINE = 'Hex-5c25-e685'

const links = {
  items: [
    { store_id: 'stOwner7xKp2mQ9wRt', agent_id: '', agent_name: '', url: '/store/stOwner7xKp2mQ9wRt', created_at: '2026-09-01T08:00:00+08:00' },
    { store_id: 'stZhang4tYb8NcD3fG', agent_id: 'agent-zhang', agent_name: '张三', url: 'https://store.example.com/store/stZhang4tYb8NcD3fG', created_at: '2026-09-20T09:30:00+08:00' },
    { store_id: 'stWangLongName0001', agent_id: 'agent-wang', agent_name: '王五（华东区域总代理商）', url: 'https://store.example.com/store/stWangLongName0001', created_at: '2026-09-28T16:05:00+08:00' },
  ],
  unlinked_agents: [{ agent_id: 'agent-li', name: '李四' }],
  store_enabled: false,
}

async function mockApi(page: Page) {
  await mockAuthenticatedAdminSession(page)
  await page.route('**/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const responses: Record<string, unknown> = {
      '/api/install/status': { installed: true },
      '/api/v1/apps': [{ app_id: LINE, name: '绘图工坊', status: 'active' }],
      [`/api/v1/apps/${LINE}`]: { app_id: LINE, name: '绘图工坊', status: 'active' },
      [`/api/v1/lines/${LINE}/store-links`]: links,
    }
    await route.fulfill({ json: responses[path] ?? {} })
  })
}

type Box = { left: number; right: number; top: number; bottom: number; width: number; height: number }

async function boxesOf(locator: Locator): Promise<Box[]> {
  return locator.evaluateAll(elements => elements.map(element => {
    const r = element.getBoundingClientRect()
    return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }
  }))
}

const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(0.5)

async function openPage(page: Page, size: { width: number; height: number }) {
  await mockApi(page)
  await page.setViewportSize(size)
  await page.goto('/agent/links')
  await expect(page.getByTestId('store-link-row')).toHaveCount(4)
}

test('cells and buttons share their columns on desktop', async ({ page }) => {
  await openPage(page, DESKTOP)

  for (const cell of ['store-link-name-cell', 'store-link-url-cell', 'store-link-opened-cell', 'store-link-actions']) {
    const boxes = await boxesOf(page.getByTestId(cell))
    expect(boxes).toHaveLength(4)
    for (const box of boxes) {
      near(box.left, boxes[0]!.left)
      near(box.right, boxes[0]!.right)
    }
  }

  // The owner's empty take-back place keeps the copy, QR and replace buttons above the agents' ones.
  for (const action of ['store-link-copy', 'store-link-qr', 'store-link-rotate']) {
    const boxes = await boxesOf(page.getByTestId(action))
    expect(boxes).toHaveLength(3)
    for (const box of boxes) near(box.left, boxes[0]!.left)
  }
  const [slot] = await boxesOf(page.getByTestId('store-link-retire-slot'))
  const retire = await boxesOf(page.getByTestId('store-link-retire'))
  near(slot!.left, retire[0]!.left)
  near(slot!.width, retire[0]!.width)

  // Each column title starts where its cells do.
  const titles = await boxesOf(page.getByTestId('store-links-header').locator(':scope > div'))
  expect(titles).toHaveLength(4)
  for (const [index, cell] of ['store-link-name-cell', 'store-link-url-cell', 'store-link-opened-cell', 'store-link-actions'].entries()) {
    const [first] = await boxesOf(page.getByTestId(cell))
    near(titles[index]!.left, first!.left)
  }

  // Every row's buttons sit on the row's middle line, and a long agent name stays on one line.
  const rows = await boxesOf(page.getByTestId('store-link-row-grid'))
  const actions = await boxesOf(page.getByTestId('store-link-actions'))
  rows.forEach((row, index) => {
    expect(Math.abs(actions[index]!.top + actions[index]!.height / 2 - (row.top + row.height / 2))).toBeLessThanOrEqual(1)
    expect(row.height).toBeLessThanOrEqual(rows[0]!.height + 0.5)
  })

  // The closed-store notice spans the list card.
  const [notice] = await boxesOf(page.getByTestId('store-links-store-off'))
  const [card] = await boxesOf(page.getByTestId('store-links-card'))
  near(notice!.left, card!.left)
  near(notice!.right, card!.right)
  await expect(page.getByTestId('store-links-store-off').getByText('这条线的商城没开，买家打开链接看不到商品', { exact: true })).toBeVisible()
  await expect(page.getByTestId('store-links-store-off').getByText('商城没开，买家看不到商品', { exact: true })).toBeHidden()
  await expect(page.getByTestId('store-links-footer-count')).toHaveText(/共\s*3\s*条在用链接/)
})

test('phones show one card per row with the actions in a menu', async ({ page }) => {
  await openPage(page, PHONE)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(PHONE.width)

  await expect(page.getByTestId('store-link-actions').first()).toBeHidden()
  const menus = await boxesOf(page.getByTestId('store-link-mobile-menu'))
  expect(menus).toHaveLength(3)
  for (const menu of menus) near(menu.right, menus[0]!.right)
  const [open] = await boxesOf(page.getByTestId('store-link-mobile-open'))
  near(open!.right, menus[0]!.right)

  // Links keep to one line with the middle cut, and the notice uses its short phone wording.
  for (const url of await boxesOf(page.getByTestId('store-link-url'))) expect(url.height).toBeLessThanOrEqual(20)
  await expect(page.getByTestId('store-links-store-off').getByText('商城没开，买家看不到商品', { exact: true })).toBeVisible()
  await expectNoWrappedText(page.getByTestId('store-links-store-off'))

  await page.getByTestId('store-link-mobile-menu').nth(1).click()
  await expect(page.getByTestId('store-link-mobile-retire')).toBeVisible()
  await page.getByTestId('store-link-mobile-retire').click()
  const dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)
  await expect(dialog).toContainText('收回「张三」的链接')
  await expect(dialog.getByText('新单不再记给他，旧链接跳到你的；已有佣金照算', { exact: true })).toBeVisible()
  await expectNoWrappedText(dialog)
})

test('the QR dialog fits a phone with the code and the whole address', async ({ page }) => {
  await openPage(page, PHONE)
  await page.getByTestId('store-link-mobile-menu').first().click()
  await page.getByTestId('store-link-mobile-qr').click()
  const dialog = page.getByRole('dialog')
  await waitForDialogSettled(dialog)

  await expect(dialog.getByTestId('store-link-qr-image')).toBeVisible()
  await expect(dialog.getByTestId('store-link-qr-url')).toHaveText(new RegExp('/store/stOwner7xKp2mQ9wRt$'))
  const [box] = await boxesOf(page.getByTestId('store-link-qr-dialog'))
  expect(box!.left).toBeGreaterThanOrEqual(0)
  expect(box!.right).toBeLessThanOrEqual(PHONE.width)
  expect(box!.bottom).toBeLessThanOrEqual(PHONE.height)
})
