import { beforeEach, describe, expect, it } from 'vitest'
import {
  THEME_PALETTES,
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
    expect(document.documentElement.dataset.theme).toBe('ember')
  })

  it('applies default theme without adding a class', () => {
    const admin = useThemePalette('admin')
    expect(admin.activePalette.value.id).toBe('default')
    expect(document.documentElement.classList.contains('theme-default')).toBe(false)
    expect(document.documentElement.dataset.theme).toBe('default')
  })

  it('exposes HexLM as the first palette', () => {
    expect(THEME_PALETTES[0]).toMatchObject({
      id: 'default',
      name: 'HexLM',
      previewPrimary: 'hsl(211 76% 45%)',
    })
  })

  it('defines all 20 theme palettes with required fields', () => {
    expect(THEME_PALETTES.length).toBe(20)
    for (const p of THEME_PALETTES) {
      expect(p.id).toBeTruthy()
      expect(p.name).toBeTruthy()
      expect(p.previewPrimary).toMatch(/^hsl\(/)
      expect(p.previewBg).toMatch(/^hsl\(/)
      expect(p.previewSurface).toMatch(/^hsl\(/)
      expect(p.previewMuted).toMatch(/^hsl\(/)
    }
  })
})
