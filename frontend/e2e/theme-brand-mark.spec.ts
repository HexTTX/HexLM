/******************************************************************************
 *  File: frontend/e2e/theme-brand-mark.spec.ts
 *  Description: Frontend module for theme-brand-mark spec, with helpers and types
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

async function mockAdminSession(page: import('@playwright/test').Page) {
  await page.route('**/auth/refresh', route => route.fulfill({
    json: { access_token: 'e2e-access-token', expires_in: 3600 },
  }))
  await page.route('**/auth/me', route => route.fulfill({
    json: { id: 'e2e-admin', username: 'E2E Admin', role: 'admin' },
  }))
  await page.route('**/api/**', route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/install/status') {
      return route.fulfill({ json: { installed: true } })
    }
    return route.fulfill({ json: {} })
  })
}

test('applies the stored theme favicon before the first document-ready observation', async ({ page }) => {
  await mockAdminSession(page)
  await page.addInitScript(() => {
    localStorage.setItem('hexlm-theme-palette:admin', 'ember')
    localStorage.setItem('vueuse-color-scheme', 'dark')
  })

  await page.goto('/dashboard/overview', { waitUntil: 'domcontentloaded' })

  const firstDocumentState = await page.evaluate(() => ({
    favicon: document.querySelector<HTMLLinkElement>('#app-favicon')?.getAttribute('href') ?? '',
    theme: document.documentElement.dataset.theme,
    dark: document.documentElement.classList.contains('dark'),
  }))

  expect(firstDocumentState.favicon).toMatch(/^data:image\/svg\+xml,/)
  expect(firstDocumentState.theme).toBe('ember')
  expect(firstDocumentState.dark).toBe(true)
})

test('uses the admin palette on welcome and login while install remains default', async ({ page }) => {
  await page.route('**/auth/refresh', route => route.fulfill({ json: {} }))
  await page.route('**/api/install/status', route => route.fulfill({ json: { installed: true } }))
  await page.addInitScript(() => {
    localStorage.setItem('hexlm-theme-palette:admin', 'ember')
    localStorage.setItem('vueuse-color-scheme', 'dark')
  })

  for (const pathname of ['/', '/login', '/install?preview=1']) {
    await page.goto(pathname, { waitUntil: 'domcontentloaded' })
    const theme = await page.evaluate(() => ({
      id: document.documentElement.dataset.theme,
      dark: document.documentElement.classList.contains('dark'),
    }))

    expect(theme).toEqual(pathname === '/install?preview=1'
      ? { id: 'default', dark: true }
      : { id: 'ember', dark: true })
  }
})

test('uses the selected palette for public-entry backgrounds and actions', async ({ page }) => {
  await page.route('**/auth/refresh', route => route.fulfill({ json: {} }))
  await page.route('**/api/install/status', route => route.fulfill({ json: { installed: true } }))
  await page.addInitScript(() => {
    localStorage.setItem('hexlm-theme-palette:admin', 'ember')
    localStorage.setItem('vueuse-color-scheme', 'dark')
  })

  for (const pathname of ['/', '/login']) {
    await page.goto(pathname, { waitUntil: 'domcontentloaded' })
    await expect(pathname === '/'
      ? page.getByRole('button', { name: '进入系统' })
      : page.locator('button[type="submit"]')).toBeVisible()
    const visualState = await page.evaluate((pathname) => {
      const root = document.documentElement
      const resolveTokenColor = (name: string) => {
        const probe = document.createElement('span')
        probe.style.color = `hsl(${getComputedStyle(root).getPropertyValue(name)})`
        document.body.append(probe)
        const color = getComputedStyle(probe).color
        probe.remove()
        return color
      }
      const action = pathname === '/'
        ? Array.from(document.querySelectorAll<HTMLButtonElement>('button'))
          .find(button => button.textContent?.includes('进入系统'))
        : document.querySelector<HTMLButtonElement>('button[type="submit"]')
      const pageSurface = pathname === '/'
        ? document.querySelector<HTMLElement>('.min-h-screen')
        : document.querySelector<HTMLElement>('.login-page-scrollbar')

      return {
        actionBackground: action ? getComputedStyle(action).backgroundColor : '',
        expectedPrimary: resolveTokenColor('--primary'),
        pageBackground: pageSurface ? getComputedStyle(pageSurface).backgroundColor : '',
        expectedBackground: resolveTokenColor('--background'),
      }
    }, pathname)

    expect(visualState.actionBackground).toBe(visualState.expectedPrimary)
    expect(visualState.pageBackground).toBe(visualState.expectedBackground)
  }
})

test('keeps the page brand mark and favicon in sync with palette and mode', async ({ page }) => {
  const consoleErrors: string[] = []
  page.on('console', message => {
    if (message.type() === 'error') consoleErrors.push(`${message.text()} @ ${message.location().url}`)
  })

  await page.route('**/auth/refresh', route => route.fulfill({ json: {} }))
  await page.route('**/api/install/status', route => route.fulfill({ json: { installed: true } }))
  await page.goto('/')
  await expect(page.getByTestId('welcome-brand-icon')).toBeVisible()

  const defaultAccent = await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--hexlm-brand-accent'))
  await page.evaluate(() => {
    document.documentElement.dataset.theme = 'ember'
    document.documentElement.classList.remove('dark')
  })

  await expect.poll(() => page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--hexlm-brand-accent'))).not.toBe(defaultAccent)
  const emberState = await page.evaluate(() => {
    const path = document.querySelector('[data-testid="welcome-brand-icon"] path')
    const brandText = document.querySelector('.text-hexlm-brand-accent')
    return {
      accent: getComputedStyle(document.documentElement).getPropertyValue('--hexlm-brand-accent').trim(),
      fill: path ? getComputedStyle(path).fill : '',
      textColor: brandText ? getComputedStyle(brandText).color : '',
    }
  })
  expect(emberState.accent).toBe('hsl(16 76% 50%)')
  expect(emberState.fill).not.toBe('none')
  expect(emberState.textColor).toBe(emberState.fill)

  await page.evaluate(() => {
    document.documentElement.dataset.theme = 'dracula'
    document.documentElement.classList.add('dark')
  })

  const readDraculaState = () => page.evaluate(() => {
    const root = document.documentElement
    const paths = document.querySelectorAll('[data-testid="welcome-brand-icon"] path')
    const brandText = document.querySelector('.text-hexlm-brand-accent')
    const href = document.querySelector<HTMLLinkElement>('#app-favicon')?.getAttribute('href') ?? ''
    return {
      accent: getComputedStyle(root).getPropertyValue('--hexlm-brand-accent').trim(),
      outline: getComputedStyle(root).getPropertyValue('--hexlm-brand-outline').trim(),
      fill: paths[0] ? getComputedStyle(paths[0]).fill : '',
      outlineFill: paths[1] ? getComputedStyle(paths[1]).fill : '',
      textColor: brandText ? getComputedStyle(brandText).color : '',
      favicon: href ? decodeURIComponent(href.slice('data:image/svg+xml,'.length)) : '',
      dark: root.classList.contains('dark'),
    }
  })

  await expect.poll(readDraculaState).toMatchObject({ dark: true, accent: 'hsl(265 89% 78%)', outline: 'hsl(60 30% 96%)' })
  const draculaState = await readDraculaState()

  expect(draculaState.fill).not.toBe('none')
  expect(draculaState.outlineFill).not.toBe('none')
  expect(draculaState.textColor).toBe(draculaState.fill)
  expect(draculaState.favicon).toContain(draculaState.accent)
  expect(draculaState.favicon).toContain(draculaState.outline)
  expect(consoleErrors).toEqual([])
})

test('updates the admin sidebar brand mark after selecting a palette', async ({ page }) => {
  await mockAdminSession(page)
  await page.goto('/dashboard/overview')

  await expect(page.getByRole('button', { name: '切换主题' })).toBeVisible()
  await page.getByRole('button', { name: '切换主题' }).click()
  await page.getByTestId('theme-card-ember').click()

  await expect.poll(() => page.evaluate(() => ({
    theme: document.documentElement.dataset.theme,
    accent: getComputedStyle(document.documentElement).getPropertyValue('--hexlm-brand-accent').trim(),
    fill: getComputedStyle(document.querySelector('aside svg path') as SVGPathElement).fill,
    textColor: getComputedStyle(document.querySelector('.text-hexlm-brand-accent') as HTMLElement).color,
  }))).toEqual({
    theme: 'ember',
    accent: 'hsl(16 76% 50%)',
    fill: 'rgb(224, 82, 31)',
    textColor: 'rgb(224, 82, 31)',
  })
})
