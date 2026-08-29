/******************************************************************************
 *  File: frontend/src/composables/useThemePalette.test.ts
 *  Description: Frontend module for useThemePalette test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { beforeEach, describe, expect, it } from 'vitest'
import {
  getCurrentThemeBrandMark,
  resolveThemeBrandMark,
  resetThemePalette,
  THEME_PALETTES,
  type ThemePaletteId,
  type ThemeSurface,
  useThemePalette,
} from './useThemePalette'

describe('useThemePalette', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.className = ''
    delete document.documentElement.dataset.theme
  })

  it('limits sync targets by current surface', () => {
    const admin = useThemePalette('admin')
    expect(admin.allowedSyncTargets.map((t: { id: ThemeSurface }) => t.id)).toEqual(['admin', 'admin-shop'])

    const agent = useThemePalette('agent')
    expect(agent.allowedSyncTargets.map((t: { id: ThemeSurface }) => t.id)).toEqual(['agent', 'agent-shop'])
  })

  it('stores selected palettes by surface and applies theme class', () => {
    const admin = useThemePalette('admin')
    admin.selectPalette('ember', ['admin-shop', 'admin'])

    expect(localStorage.getItem('hexlm-theme-palette:admin-shop')).toBe('ember')
    expect(localStorage.getItem('hexlm-theme-palette:admin')).toBe('ember')

    const adminShop = useThemePalette('admin-shop')
    expect(adminShop.activePalette.value.id).toBe('ember')
    expect(document.documentElement.classList.contains('theme-ember')).toBe(true)
    expect(document.documentElement.classList.contains('theme-default')).toBe(false)
    expect(document.documentElement.dataset.theme).toBe('ember')
  })

  it('applies default theme and adds its class', () => {
    const admin = useThemePalette('admin')
    expect(admin.activePalette.value.id).toBe('default')
    expect(document.documentElement.classList.contains('theme-default')).toBe(true)
    expect(document.documentElement.dataset.theme).toBe('default')
  })

  it('loads theme-owned font stylesheets and clears them on other themes', () => {
    const admin = useThemePalette('admin')

    admin.selectPalette('claude', ['admin'])
    const links = document.head.querySelectorAll('link[data-theme-font-stylesheet]')
    expect(links).toHaveLength(2)
    expect((links[0] as HTMLLinkElement).href).toContain('@fontsource/source-serif-4')
    expect((links[1] as HTMLLinkElement).href).toContain('@fontsource/noto-serif-sc')

    admin.selectPalette('openai', ['admin'])
    const openaiLinks = document.head.querySelectorAll('link[data-theme-font-stylesheet]')
    expect(openaiLinks).toHaveLength(2)
    expect((openaiLinks[0] as HTMLLinkElement).href).toContain('@fontsource/inter')

    admin.selectPalette('default', ['admin'])
    expect(document.head.querySelectorAll('link[data-theme-font-stylesheet]')).toHaveLength(0)
  })

  it('exposes HexLM as the first palette', () => {
    expect(THEME_PALETTES[0]).toMatchObject({
      id: 'default',
      name: 'HexLM',
      previewPrimary: 'hsl(160 84% 33%)',
      previewBg: 'hsl(0 0% 100%)',
      previewSurface: 'hsl(0 0% 97%)',
      previewMuted: 'hsl(0 0% 93%)',
      brandMark: {
        light: { accent: 'hsl(160 84% 33%)', outline: 'hsl(222 38% 12%)' },
        dark: { accent: 'hsl(160 84% 35%)', outline: 'hsl(215 16% 82%)' },
      },
    })
  })

  it('defines all 20 theme palettes with required fields and no standalone sage entry', () => {
    expect(THEME_PALETTES).toHaveLength(20)
    expect(THEME_PALETTES.some(p => (p.id as string) === 'sage')).toBe(false)
    for (const p of THEME_PALETTES) {
      expect(p.id).toBeTruthy()
      expect(p.name).toBeTruthy()
      expect(p.previewPrimary).toMatch(/^hsl\(/)
      expect(p.previewBg).toMatch(/^hsl\(/)
      expect(p.previewSurface).toMatch(/^hsl\(/)
      expect(p.previewMuted).toMatch(/^hsl\(/)
      expect(p.brandMark.light.accent).toMatch(/^(#|hsl\()/)
      expect(p.brandMark.light.outline).toMatch(/^(#|hsl\()/)
      expect(p.brandMark.dark.accent).toMatch(/^(#|hsl\()/)
      expect(p.brandMark.dark.outline).toMatch(/^(#|hsl\()/)
    }
  })

  it('resolves theme-specific light and dark brand marks with safe fallbacks', () => {
    expect(resolveThemeBrandMark('default', 'light').accent).toBe('hsl(160 84% 33%)')
    expect(resolveThemeBrandMark('dracula', 'light')).not.toEqual(resolveThemeBrandMark('dracula', 'dark'))
    expect(resolveThemeBrandMark('unknown' as ThemePaletteId, 'light')).toEqual(resolveThemeBrandMark('default', 'light'))
    expect(resolveThemeBrandMark('default', 'invalid' as 'light' | 'dark')).toEqual(resolveThemeBrandMark('default', 'light'))
  })

  it('falls back to default for invalid storage and clears every palette class on reset', () => {
    localStorage.setItem('hexlm-theme-palette:admin', 'sage')
    document.documentElement.classList.add('theme-default', 'theme-ember')

    const admin = useThemePalette('admin')
    expect(admin.activePalette.value.id).toBe('default')
    expect(document.documentElement.dataset.theme).toBe('default')
    expect(document.documentElement.classList.contains('theme-default')).toBe(true)
    expect(document.documentElement.classList.contains('theme-ember')).toBe(false)

    resetThemePalette()
    expect(document.documentElement.dataset.theme).toBe('default')
    expect(document.documentElement.classList.contains('theme-default')).toBe(false)
    expect(document.documentElement.classList.contains('theme-ember')).toBe(false)
  })

  it('reads the active palette and mode from the root element', () => {
    document.documentElement.dataset.theme = 'ember'
    document.documentElement.classList.add('dark')

    expect(getCurrentThemeBrandMark()).toEqual(resolveThemeBrandMark('ember', 'dark'))
  })
})
