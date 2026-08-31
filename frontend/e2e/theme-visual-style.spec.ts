/******************************************************************************
 *  File: frontend/e2e/theme-visual-style.spec.ts
 *  Description: Frontend module for theme-visual-style spec, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-05
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { expect, test } from '@playwright/test'
import { mockAuthenticatedAdminSession } from './helpers/auth'

async function mockInstalledApi(page: import('@playwright/test').Page) {
  await page.route('**/api/**', route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/install/status') {
      return route.fulfill({ json: { installed: true } })
    }
    return route.fulfill({ json: {} })
  })
}

test('keeps a custom background visible behind the dynamic dark app shell', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({
      background: { kind: 'url', url: 'https://theme.test/wallpaper.svg' },
      visualStyle: 'dynamic',
    }))
  })
  await page.route('https://theme.test/wallpaper.svg', route => route.fulfill({
    contentType: 'image/svg+xml',
    body: '<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><rect width="32" height="32" fill="#f97316" /></svg>',
  }))
  await mockAuthenticatedAdminSession(page)
  await mockInstalledApi(page)

  await page.goto('/dashboard/overview', { waitUntil: 'domcontentloaded' })

  await expect(page.locator('html')).toHaveAttribute('data-appearance-background', 'ready')
  await expect(page.locator('.app-shell')).toHaveCSS('background-image', /wallpaper\.svg/)
  await expect.poll(() => page.locator('.app-shell-visual-backdrop').evaluate(element => (
    Number(getComputedStyle(element).opacity)
  ))).toBeLessThan(0.5)
})

test('uses neutral dashboard card borders in simple admin visual style', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-theme-palette:admin', 'default')
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: 'simple' }))
  })
  await mockAuthenticatedAdminSession(page)
  await mockInstalledApi(page)

  await page.goto('/dashboard/overview', { waitUntil: 'domcontentloaded' })
  await expect(page.getByTestId('dashboard-region-card')).toBeVisible()

  const colors = await page.evaluate(() => {
    const resolveColor = (value: string) => {
      const probe = document.createElement('div')
      probe.style.borderTopColor = value
      document.body.append(probe)
      const color = getComputedStyle(probe).borderTopColor
      probe.remove()
      return color
    }
    const panel = document.querySelector<HTMLElement>('[data-testid="dashboard-region-card"]')
    if (!panel) throw new Error('dashboard region card is unavailable')

    return {
      panel: getComputedStyle(panel).borderTopColor,
      neutral: resolveColor('color-mix(in oklab, hsl(var(--border)) 100%, transparent)'),
      palette: resolveColor('var(--shell-border-color)'),
    }
  })

  expect(colors.palette).not.toBe(colors.neutral)
  expect(colors.panel).toBe(colors.neutral)
})

test('matches the sidebar divider color to the admin header border', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-theme-palette:admin', 'default')
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: 'dynamic' }))
  })
  await mockAuthenticatedAdminSession(page)
  await mockInstalledApi(page)

  await page.goto('/dashboard/overview', { waitUntil: 'domcontentloaded' })
  await expect(page.getByTestId('admin-layout-header')).toBeVisible()

  const colors = await page.evaluate(() => {
    const colorToRgba = (color: string) => {
      const canvas = document.createElement('canvas')
      canvas.width = 1
      canvas.height = 1
      const context = canvas.getContext('2d')
      if (!context) throw new Error('2d canvas context is unavailable')
      context.fillStyle = color
      context.fillRect(0, 0, 1, 1)
      return Array.from(context.getImageData(0, 0, 1, 1).data)
    }
    const divider = document.querySelector<HTMLElement>('.app-shell-divider')
    const header = document.querySelector<HTMLElement>('[data-testid="admin-layout-header"]')
    if (!divider || !header) throw new Error('admin shell boundaries are unavailable')

    return {
      divider: colorToRgba(getComputedStyle(divider).borderBottomColor),
      header: colorToRgba(getComputedStyle(header).borderBottomColor),
      dividerHeight: divider.getBoundingClientRect().height,
      headerHeight: header.getBoundingClientRect().height,
      dividerBottom: divider.getBoundingClientRect().bottom,
      headerBottom: header.getBoundingClientRect().bottom,
    }
  })

  expect(colors.divider).toEqual(colors.header)
  expect(colors.dividerHeight).toBe(48)
  expect(colors.headerHeight).toBe(48)
  expect(colors.dividerBottom).toBe(colors.headerBottom)
})

test('keeps simple light shop copy readable at 320px', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 720 })
  await page.addInitScript(() => {
    localStorage.setItem('vueuse-color-scheme', 'light')
    localStorage.setItem('hexlm-appearance:admin-shop', JSON.stringify({ visualStyle: 'simple' }))
  })
  await mockInstalledApi(page)

  await page.goto('/shop/example', { waitUntil: 'domcontentloaded' })
  await expect(page.getByTestId('shop-page')).toBeVisible()
  await expect(page.getByText('暂无可购买的商品')).toBeVisible()

  const contrast = await page.evaluate(() => {
    const root = document.querySelector<HTMLElement>('[data-testid="shop-page"]')
    const copy = Array.from(root?.querySelectorAll('p') ?? [])
      .find(element => element.textContent?.includes('暂无可购买的商品'))
    if (!root || !copy) {
      throw new Error('shop empty-state copy is unavailable')
    }

    const parseColor = (value: string): [number, number, number, number] => {
      const channels = value.match(/[\d.]+/g)?.map(Number) ?? []
      return [channels[0] ?? 0, channels[1] ?? 0, channels[2] ?? 0, channels[3] ?? 1]
    }
    const [backgroundRed, backgroundGreen, backgroundBlue] = parseColor(getComputedStyle(root).backgroundColor)
    const [red, green, blue, alpha] = parseColor(getComputedStyle(copy).color)
    const composed = [
      red * alpha + backgroundRed * (1 - alpha),
      green * alpha + backgroundGreen * (1 - alpha),
      blue * alpha + backgroundBlue * (1 - alpha),
    ]
    const luminance = (channels: number[]) => channels
      .map(channel => channel / 255)
      .map(channel => (channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4))
      .reduce((total, channel, index) => total + channel * [0.2126, 0.7152, 0.0722][index]!, 0)
    const first = luminance(composed)
    const second = luminance([backgroundRed, backgroundGreen, backgroundBlue])

    return (Math.max(first, second) + 0.05) / (Math.min(first, second) + 0.05)
  })

  expect(contrast).toBeGreaterThanOrEqual(4.5)
})

test('keeps simple light shop result copy readable at 320px', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 720 })
  await page.addInitScript(() => {
    localStorage.setItem('vueuse-color-scheme', 'light')
    localStorage.setItem('hexlm-appearance:admin-shop', JSON.stringify({ visualStyle: 'simple' }))
  })
  await mockInstalledApi(page)

  await page.goto('/shop/result?status=success', { waitUntil: 'domcontentloaded' })
  await expect(page.getByTestId('shop-result-page')).toBeVisible()
  await expect(page.getByText('您的订单已支付成功，商品已自动发放')).toBeVisible()

  const contrast = await page.evaluate(() => {
    const root = document.querySelector<HTMLElement>('[data-testid="shop-result-page"]')
    const copy = Array.from(root?.querySelectorAll('p') ?? [])
      .find(element => element.textContent?.includes('您的订单已支付成功'))
    if (!root || !copy) {
      throw new Error('shop result success copy is unavailable')
    }

    const parseColor = (value: string): [number, number, number, number] => {
      const channels = value.match(/[\d.]+/g)?.map(Number) ?? []
      return [channels[0] ?? 0, channels[1] ?? 0, channels[2] ?? 0, channels[3] ?? 1]
    }
    const [backgroundRed, backgroundGreen, backgroundBlue] = parseColor(getComputedStyle(root).backgroundColor)
    const [red, green, blue, alpha] = parseColor(getComputedStyle(copy).color)
    const composed = [
      red * alpha + backgroundRed * (1 - alpha),
      green * alpha + backgroundGreen * (1 - alpha),
      blue * alpha + backgroundBlue * (1 - alpha),
    ]
    const luminance = (channels: number[]) => channels
      .map(channel => channel / 255)
      .map(channel => (channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4))
      .reduce((total, channel, index) => total + channel * [0.2126, 0.7152, 0.0722][index]!, 0)
    const first = luminance(composed)
    const second = luminance([backgroundRed, backgroundGreen, backgroundBlue])

    return (Math.max(first, second) + 0.05) / (Math.min(first, second) + 0.05)
  })

  expect(contrast).toBeGreaterThanOrEqual(4.5)
})

test('stores visual style for the selected target without changing the other surface', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: 'dynamic' }))
    localStorage.setItem('hexlm-appearance:admin-shop', JSON.stringify({ visualStyle: 'dynamic' }))
  })
  await mockAuthenticatedAdminSession(page)
  await mockInstalledApi(page)
  await page.goto('/dashboard/overview')

  await page.getByRole('button', { name: '切换主题' }).click()
  await page.getByTestId('theme-target-admin-shop').click()
  await page.getByTestId('theme-target-admin').click()
  await page.getByTestId('appearance-style-simple').click()

  await expect(page.locator('html')).toHaveAttribute('data-appearance-style', 'dynamic')
  await expect.poll(() => page.evaluate(() => ({
    admin: JSON.parse(localStorage.getItem('hexlm-appearance:admin') || '{}').visualStyle,
    shop: JSON.parse(localStorage.getItem('hexlm-appearance:admin-shop') || '{}').visualStyle,
  }))).toEqual({ admin: 'dynamic', shop: 'simple' })
})

test('aligns visual-style trigger centers with their target buttons at 575px', async ({ page }) => {
  await page.setViewportSize({ width: 575, height: 720 })
  await mockAuthenticatedAdminSession(page)
  await mockInstalledApi(page)
  await page.goto('/dashboard/overview', { waitUntil: 'domcontentloaded' })

  await page.getByRole('button', { name: '切换主题' }).click()

  const [admin, shop, simple, dynamic] = await Promise.all([
    page.getByTestId('theme-target-admin').boundingBox(),
    page.getByTestId('theme-target-admin-shop').boundingBox(),
    page.getByTestId('appearance-style-simple').boundingBox(),
    page.getByTestId('appearance-style-dynamic').boundingBox(),
  ])
  if (!admin || !shop || !simple || !dynamic) {
    throw new Error('theme toolbar controls are unavailable for geometry measurement')
  }

  const simpleOffset = Math.abs((simple.y + simple.height / 2) - (admin.y + admin.height / 2))
  const dynamicOffset = Math.abs((dynamic.y + dynamic.height / 2) - (shop.y + shop.height / 2))
  console.info('theme toolbar geometry', { admin, shop, simple, dynamic, simpleOffset, dynamicOffset })

  expect(simpleOffset).toBeLessThanOrEqual(0.5)
  expect(dynamicOffset).toBeLessThanOrEqual(0.5)
})

test('matches the visual-style switch box with target button height', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 720 })
  await mockAuthenticatedAdminSession(page)
  await mockInstalledApi(page)
  await page.goto('/dashboard/overview', { waitUntil: 'domcontentloaded' })

  await page.getByRole('button', { name: '切换主题' }).click()
  const tabs = page.getByTestId('appearance-style-tabs')
  await expect(tabs).toBeVisible()

  const [admin, styleTabs] = await Promise.all([
    page.getByTestId('theme-target-admin').boundingBox(),
    tabs.boundingBox(),
  ])
  if (!admin || !styleTabs) {
    throw new Error('theme toolbar controls are unavailable for box alignment measurement')
  }

  expect(Math.abs(styleTabs.y - admin.y)).toBeLessThanOrEqual(0.5)
  expect(Math.abs(styleTabs.height - admin.height)).toBeLessThanOrEqual(0.5)
})

for (const viewport of [
  { name: 'wide desktop', width: 1440, height: 900 },
  { name: 'desktop baseline', width: 1280, height: 800 },
  { name: 'desktop compact', width: 1366, height: 768 },
  { name: 'mobile', width: 390, height: 844 },
]) {
  test(`balances theme drawer content around its scrollbar at ${viewport.name}`, async ({ page, browserName }) => {
    test.skip(browserName !== 'chromium', 'Scrollbar gutter geometry is Chromium-specific in headless browsers') // NOSONAR
    await page.setViewportSize({ width: viewport.width, height: viewport.height })
    await mockAuthenticatedAdminSession(page)
    await mockInstalledApi(page)
    await page.goto('/dashboard/overview', { waitUntil: 'domcontentloaded' })

    await page.getByRole('button', { name: '切换主题' }).click()
    const drawer = page.locator('[data-theme-list]').locator('xpath=..')
    const list = page.locator('[data-theme-list]')
    const grid = list.locator(':scope > div')
    await expect(list).toHaveCSS('scrollbar-gutter', 'stable')
    await expect.poll(() => list.evaluate(element => element.offsetWidth - element.clientWidth)).toBeGreaterThan(0)
    await expect.poll(async () => {
      const box = await drawer.boundingBox()
      return box ? Math.abs(box.x + box.width - viewport.width) : Number.POSITIVE_INFINITY
    }).toBeLessThanOrEqual(1)

    const [drawerBox, gridBox] = await Promise.all([drawer.boundingBox(), grid.boundingBox()])
    if (!drawerBox || !gridBox) {
      throw new Error('theme drawer geometry is unavailable')
    }

    const leftInset = gridBox.x - drawerBox.x
    const rightInset = drawerBox.x + drawerBox.width - (gridBox.x + gridBox.width)
    expect(Math.abs(leftInset - rightInset)).toBeLessThanOrEqual(1)
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)
  })
}

test('aligns the active visual-style indicator center with target buttons at 575px', async ({ page }) => {
  await page.setViewportSize({ width: 575, height: 720 })
  await page.addInitScript(() => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: 'simple' }))
  })
  await mockAuthenticatedAdminSession(page)
  await mockInstalledApi(page)
  await page.goto('/dashboard/overview', { waitUntil: 'domcontentloaded' })

  await page.getByRole('button', { name: '切换主题' }).click()
  const indicator = page.getByTestId('appearance-style-tabs').locator('.hexlm-tabs-indicator')
  await expect(indicator).toBeVisible()
  await expect(page.getByTestId('appearance-style-simple')).toHaveAttribute('data-state', 'active')

  const [admin, simpleIndicator] = await Promise.all([
    page.getByTestId('theme-target-admin').boundingBox(),
    indicator.boundingBox(),
  ])
  const indicatorStyles = await indicator.evaluate(element => ({
    className: element.className,
    insetBlockStart: getComputedStyle(element).insetBlockStart,
  }))
  if (!admin || !simpleIndicator) {
    throw new Error('simple visual-style geometry is unavailable')
  }

  await page.getByTestId('appearance-style-dynamic').click()
  await expect(page.getByTestId('appearance-style-dynamic')).toHaveAttribute('data-state', 'active')
  await expect(page.getByTestId('appearance-style-simple')).toHaveAttribute('data-state', 'inactive')
  await expect.poll(async () => {
    const [shop, dynamicIndicator] = await Promise.all([
      page.getByTestId('theme-target-admin-shop').boundingBox(),
      indicator.boundingBox(),
    ])
    if (!shop || !dynamicIndicator) return null
    return Math.abs((dynamicIndicator.y + dynamicIndicator.height / 2) - (shop.y + shop.height / 2))
  }).toBeLessThanOrEqual(0.5)

  const [shop, dynamicIndicator] = await Promise.all([
    page.getByTestId('theme-target-admin-shop').boundingBox(),
    indicator.boundingBox(),
  ])
  if (!shop || !dynamicIndicator) {
    throw new Error('dynamic visual-style geometry is unavailable')
  }

  const simpleOffset = Math.abs((simpleIndicator.y + simpleIndicator.height / 2) - (admin.y + admin.height / 2))
  const dynamicOffset = Math.abs((dynamicIndicator.y + dynamicIndicator.height / 2) - (shop.y + shop.height / 2))
  console.info('theme indicator geometry', { admin, simpleIndicator, shop, dynamicIndicator, simpleOffset, dynamicOffset, indicatorStyles })

  expect(simpleOffset).toBeLessThanOrEqual(0.5)
  expect(dynamicOffset).toBeLessThanOrEqual(0.5)
})

test('restores simple visual style on shop navigation and refresh', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('hexlm-appearance:admin-shop', JSON.stringify({ visualStyle: 'simple' }))
  })
  await mockInstalledApi(page)

  await page.goto('/shop/example', { waitUntil: 'domcontentloaded' })
  await expect(page.getByTestId('shop-page')).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('data-appearance-style', 'simple')
  await expect.poll(() => page.locator('.shop-visual-backdrop').evaluate(element => getComputedStyle(element).opacity)).toBe('0')
  await expect.poll(() => page.locator('.shop-visual-decorations').evaluate(element => getComputedStyle(element).opacity)).toBe('0')

  await page.reload({ waitUntil: 'domcontentloaded' })
  await expect(page.locator('html')).toHaveAttribute('data-appearance-style', 'simple')
})

test('applies simple visual style to welcome and login entries', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: 'simple' }))
  })
  await mockInstalledApi(page)

  for (const path of ['/', '/login']) {
    await page.goto(path, { waitUntil: 'domcontentloaded' })

    await expect(page.locator('html')).toHaveAttribute('data-appearance-style', 'simple')
    await expect(page.locator('.public-entry-visual-backdrop')).toHaveCSS('opacity', '0')
    await expect(page.locator('.public-entry-visual-decorations')).toHaveCSS('opacity', '0')
  }
})
