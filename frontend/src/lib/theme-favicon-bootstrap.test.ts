/******************************************************************************
 *  File: frontend/src/lib/theme-favicon-bootstrap.test.ts
 *  Description: Frontend module for theme-favicon-bootstrap test, with helpers and types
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

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { THEME_PALETTES } from '@/composables/useThemePalette'
import { buildBrandMarkDataUrl, buildBrandMarkSvg, type ThemeBrandMarkVariant } from './theme-brand-mark'
import {
  buildThemeFaviconBootstrapScript,
  createThemeFaviconBootstrapPlugin,
  type ThemeFaviconBootstrapPayload,
} from './theme-favicon-bootstrap'

const lightVariant: ThemeBrandMarkVariant = { accent: '#123456', outline: '#fefefe' }
const darkVariant: ThemeBrandMarkVariant = { accent: '#abcdef', outline: '#101010' }
const emberLightVariant: ThemeBrandMarkVariant = { accent: '#ef6c32', outline: '#202020' }
const emberDarkVariant: ThemeBrandMarkVariant = { accent: '#ff8c55', outline: '#f0f0f0' }

const payload: ThemeFaviconBootstrapPayload = {
  fallbackId: 'default',
  palettes: {
    default: {
      light: buildBrandMarkDataUrl(lightVariant),
      dark: buildBrandMarkDataUrl(darkVariant),
    },
    ember: {
      light: buildBrandMarkDataUrl(emberLightVariant),
      dark: buildBrandMarkDataUrl(emberDarkVariant),
    },
  },
}

function runBootstrap(pathname: string, sourcePayload = payload): HTMLLinkElement | null {
  window.history.replaceState(null, '', pathname)
  const script = buildThemeFaviconBootstrapScript(sourcePayload, '/HexLM.svg')
  new Function(script)()
  return document.querySelector<HTMLLinkElement>('#app-favicon')
}

function mockPreferredColorScheme(matches: boolean) {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  })
}

describe('theme favicon bootstrap', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.className = ''
    document.documentElement.removeAttribute('data-theme')
    document.head.querySelector('#app-favicon')?.remove()
    mockPreferredColorScheme(false)
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('shares the brand SVG data URL format with the runtime builder', () => {
    expect(payload.palettes.default?.light).toBe(
      `data:image/svg+xml,${encodeURIComponent(buildBrandMarkSvg(lightVariant))}`,
    )
  })

  it('injects every canonical palette into the Vite HTML transform', async () => {
    const plugin = createThemeFaviconBootstrapPlugin()
    const transform = plugin.transformIndexHtml

    expect(transform).toBeTypeOf('function')
    if (typeof transform !== 'function') return

    const html = await transform.call(undefined as never, '<head><!-- theme-favicon-bootstrap --></head>', {} as never)

    expect(html).toContain('<script data-theme-favicon-bootstrap>')
    const defaultPalette = THEME_PALETTES[0]!
    const emberPalette = THEME_PALETTES.find(palette => palette.id === 'ember')!
    const finalPalette = THEME_PALETTES[THEME_PALETTES.length - 1]!
    expect(html).toContain(buildBrandMarkDataUrl(defaultPalette.brandMark.light))
    expect(html).toContain(buildBrandMarkDataUrl(emberPalette.brandMark.dark))
    expect(html).toContain(buildBrandMarkDataUrl(finalPalette.brandMark.dark))
    expect(html).not.toContain('theme-sage')
  })

  it('uses the admin palette and stored dark mode before Vue mounts', () => {
    localStorage.setItem('hexlm-theme-palette:admin', 'ember')
    localStorage.setItem('vueuse-color-scheme', 'dark')

    const favicon = runBootstrap('/dashboard/overview')

    expect(document.documentElement.dataset.theme).toBe('ember')
    expect(document.documentElement.classList.contains('theme-ember')).toBe(true)
    expect(document.documentElement.classList.contains('theme-default')).toBe(false)
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(favicon?.getAttribute('href')).toBe(payload.palettes.ember?.dark)
  })

  it('uses the agent surface and stored light mode', () => {
    localStorage.setItem('hexlm-theme-palette:agent', 'ember')
    localStorage.setItem('vueuse-color-scheme', 'light')

    const favicon = runBootstrap('/agent-portal/dashboard')

    expect(document.documentElement.dataset.theme).toBe('ember')
    expect(favicon?.getAttribute('href')).toBe(payload.palettes.ember?.light)
  })

  it('uses the admin shop surface for public shop pages', () => {
    localStorage.setItem('hexlm-theme-palette:admin-shop', 'ember')
    localStorage.setItem('vueuse-color-scheme', 'dark')
    localStorage.setItem('hexlm-color-scheme:admin-shop', 'light')

    const favicon = runBootstrap('/shop/example')

    expect(document.documentElement.dataset.theme).toBe('ember')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(favicon?.getAttribute('href')).toBe(payload.palettes.ember?.light)
  })

  it.each(['/store/stOwner7xKp2mQ9wRt', '/order/puAbCdEfGh23456789', '/pay/back/ticket'])('gives the buyer page %s the default palette and the system color scheme', (pathname) => {
    localStorage.setItem('hexlm-theme-palette:admin', 'ember')
    localStorage.setItem('vueuse-color-scheme', 'light')
    mockPreferredColorScheme(true)

    const favicon = runBootstrap(pathname)

    expect(document.documentElement.dataset.theme).toBe('default')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(favicon?.getAttribute('href')).toBe(payload.palettes.default?.dark)
  })

  it.each(['/', '/login'])('uses the admin palette for the %s public entry before Vue mounts', (pathname) => {
    localStorage.setItem('hexlm-theme-palette:admin', 'ember')
    localStorage.setItem('vueuse-color-scheme', 'light')

    const favicon = runBootstrap(pathname)

    expect(document.documentElement.dataset.theme).toBe('ember')
    expect(favicon?.getAttribute('href')).toBe(payload.palettes.ember?.light)
  })

  it('uses the default palette for the install page without reading admin storage', () => {
    localStorage.setItem('hexlm-theme-palette:admin', 'ember')
    localStorage.setItem('vueuse-color-scheme', 'light')
    const getItem = vi.spyOn(Storage.prototype, 'getItem')

    const favicon = runBootstrap('/install')

    expect(document.documentElement.dataset.theme).toBe('default')
    expect(favicon?.getAttribute('href')).toBe(payload.palettes.default?.light)
    expect(getItem).not.toHaveBeenCalledWith('hexlm-theme-palette:admin')
  })

  it('falls back to default and light mode for invalid stored values', () => {
    localStorage.setItem('hexlm-theme-palette:admin', 'sage')
    localStorage.setItem('vueuse-color-scheme', 'auto')
    mockPreferredColorScheme(false)

    const favicon = runBootstrap('/dashboard/overview')

    expect(document.documentElement.dataset.theme).toBe('default')
    expect(document.documentElement.classList.contains('theme-default')).toBe(true)
    expect(favicon?.getAttribute('href')).toBe(payload.palettes.default?.light)
  })

  it('uses system dark mode when no stored mode exists', () => {
    localStorage.setItem('hexlm-theme-palette:admin', 'ember')
    mockPreferredColorScheme(true)

    const favicon = runBootstrap('/dashboard/overview')

    expect(favicon?.getAttribute('href')).toBe(payload.palettes.ember?.dark)
  })

  it('does not throw and uses the static fallback when storage access fails', () => {
    vi.spyOn(window.localStorage, 'getItem').mockImplementation(() => {
      throw new Error('storage unavailable')
    })

    expect(() => runBootstrap('/dashboard/overview')).not.toThrow()
    expect(document.querySelector<HTMLLinkElement>('#app-favicon')?.getAttribute('href')).toBe('/HexLM.svg')
  })
})
