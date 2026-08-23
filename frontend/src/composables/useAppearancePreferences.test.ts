/******************************************************************************
 *  File: frontend/src/composables/useAppearancePreferences.test.ts
 *  Description: Frontend module for useAppearancePreferences test, with helpers and types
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

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  APPEARANCE_FONT_OPTIONS,
  DEFAULT_APPEARANCE_PREFERENCES,
  hasStoredAppearancePreferences,
  normalizeAppearancePreferences,
  readAppearancePreferences,
  setStoredVisualStyle,
  useAppearancePreferences,
} from './useAppearancePreferences'

class DeferredImage {
  onload: (() => void) | null = null
  onerror: (() => void) | null = null
  private value = ''

  set src(value: string) {
    this.value = value
  }

  get src(): string {
    return this.value
  }
}

let images: DeferredImage[] = []

describe('useAppearancePreferences', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.removeAttribute('style')
    document.documentElement.removeAttribute('data-appearance-background')
    document.documentElement.removeAttribute('data-appearance-style')
    document.head.querySelectorAll('link[data-appearance-font-stylesheet]').forEach(link => link.remove())
    Reflect.deleteProperty(document, 'fonts')
    images = []
    vi.stubGlobal('Image', class extends DeferredImage {
      constructor() {
        super()
        images.push(this)
      }
    })
  })

  it('detects a saved appearance configuration without mutating it', () => {
    expect(hasStoredAppearancePreferences('admin-shop')).toBe(false)

    localStorage.setItem('hexlm-appearance:admin-shop', JSON.stringify({ panelOpacity: 0.65 }))

    expect(hasStoredAppearancePreferences('admin-shop')).toBe(true)
  })

  it('provides a stable no-background default', () => {
    expect(DEFAULT_APPEARANCE_PREFERENCES).toEqual({
      background: { kind: 'none' },
      fontFamily: 'system',
      panelOpacity: 1,
      blurIntensity: 0,
      visualStyle: 'dynamic',
    })
  })

  it('defaults visual style to dynamic and normalizes invalid stored values', () => {
    expect(DEFAULT_APPEARANCE_PREFERENCES.visualStyle).toBe('dynamic')
    expect(normalizeAppearancePreferences({ visualStyle: 'unknown' }).visualStyle).toBe('dynamic')
    expect(normalizeAppearancePreferences({ visualStyle: 'simple' }).visualStyle).toBe('simple')
  })

  it('writes visual style without applying another surface to the document', () => {
    setStoredVisualStyle('admin-shop', 'simple')

    expect(readAppearancePreferences('admin-shop').visualStyle).toBe('simple')
    expect(document.documentElement.dataset.appearanceStyle).not.toBe('simple')
  })

  it('applies and persists visual style changes for the active surface', () => {
    const preferences = useAppearancePreferences('admin')

    preferences.setVisualStyle('simple')

    expect(preferences.preferences.value.visualStyle).toBe('simple')
    expect(readAppearancePreferences('admin').visualStyle).toBe('simple')
    expect(document.documentElement.dataset.appearanceStyle).toBe('simple')
  })

  it('provides the requested system font families with safe fallbacks', () => {
    expect(APPEARANCE_FONT_OPTIONS).toEqual(expect.arrayContaining([
      expect.objectContaining({ id: 'system', label: 'System UI' }),
      expect.objectContaining({ id: 'mi-sans', label: 'MiSans', cssValue: expect.stringContaining('MiSans') }),
      expect.objectContaining({ id: 'sarasa-ui', label: 'Sarasa UI', cssValue: expect.stringContaining('Sarasa UI') }),
      expect.objectContaining({ id: 'pingfang', label: 'PingFang', cssValue: expect.stringContaining('PingFang') }),
      expect.objectContaining({ id: 'fira-sans', label: 'Fira Sans', cssValue: expect.stringContaining('Fira Sans') }),
    ]))
  })

  it('normalizes unsafe opacity and blur values', () => {
    expect(normalizeAppearancePreferences({
      panelOpacity: 0.1,
      blurIntensity: 100,
    })).toMatchObject({
      panelOpacity: 0.6,
      blurIntensity: 24,
    })
  })

  it('rejects malformed background sources without throwing', () => {
    expect(normalizeAppearancePreferences({
      background: { kind: 'url', url: 'javascript:alert(1)' },
    }).background).toEqual({ kind: 'none' })
  })

  it('persists preferences independently for each surface', () => {
    const admin = useAppearancePreferences('admin')
    const agent = useAppearancePreferences('agent')

    admin.setPanelOpacity(0.72)
    agent.setPanelOpacity(0.84)

    expect(useAppearancePreferences('admin').preferences.value.panelOpacity).toBe(0.72)
    expect(useAppearancePreferences('agent').preferences.value.panelOpacity).toBe(0.84)
  })

  it('applies effect values to document variables immediately', () => {
    const preferences = useAppearancePreferences('admin')

    preferences.setPanelOpacity(0.7)
    preferences.setBlurIntensity(12)
    preferences.setFontFamily('inter')

    expect(document.documentElement.style.getPropertyValue('--surface-opacity')).toBe('0.7')
    expect(document.documentElement.style.getPropertyValue('--surface-blur')).toBe('12px')
    expect(document.documentElement.style.getPropertyValue('--surface-backdrop-filter')).toBe('blur(12px)')
    expect(document.documentElement.style.getPropertyValue('--appearance-font-family')).toContain('Inter')
  })

  it('uses no backdrop filter for zero blur and restores it after reset', async () => {
    const preferences = useAppearancePreferences('admin')

    expect(document.documentElement.style.getPropertyValue('--surface-backdrop-filter')).toBe('none')

    preferences.setBlurIntensity(24)
    expect(document.documentElement.style.getPropertyValue('--surface-backdrop-filter')).toBe('blur(24px)')
    expect(readAppearancePreferences('admin').blurIntensity).toBe(24)

    preferences.setBlurIntensity(0)
    expect(document.documentElement.style.getPropertyValue('--surface-backdrop-filter')).toBe('none')
    expect(readAppearancePreferences('admin').blurIntensity).toBe(0)

    await preferences.reset()

    expect(preferences.preferences.value.blurIntensity).toBe(0)
    expect(document.documentElement.style.getPropertyValue('--surface-backdrop-filter')).toBe('none')
    expect(readAppearancePreferences('admin').blurIntensity).toBe(0)
  })

  it('loads a selected missing font stylesheet once and includes its CDN family fallback', () => {
    const preferences = useAppearancePreferences('admin')

    preferences.setFontFamily('mi-sans')
    preferences.setFontFamily('mi-sans')

    const stylesheets = document.head.querySelectorAll<HTMLLinkElement>(
      'link[data-appearance-font-stylesheet="mi-sans"]',
    )
    expect(stylesheets).toHaveLength(1)
    expect(stylesheets[0]!.href).toBe('https://unpkg.com/subsetted-fonts@1.0.4/MiSans-VF/MiSans-VF.css')
    expect(document.documentElement.style.getPropertyValue('--appearance-font-family')).toContain('MiSans-VF')
  })

  it('loads the CDN stylesheet without relying on the browser font availability check', () => {
    const check = vi.fn(() => true)
    Object.defineProperty(document, 'fonts', {
      configurable: true,
      value: { check },
    })
    const preferences = useAppearancePreferences('admin')

    preferences.setFontFamily('mi-sans')

    expect(check).not.toHaveBeenCalled()
    expect(document.head.querySelector('link[data-appearance-font-stylesheet="mi-sans"]')).not.toBeNull()
  })

  it('reveals a restored remote background only after its image loads', async () => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({
      background: { kind: 'url', url: 'https://example.com/wallpaper.jpg' },
      fontFamily: 'system',
      panelOpacity: 1,
      blurIntensity: 0,
    }))

    const preferences = useAppearancePreferences('admin')

    expect(preferences.backgroundPreviewUrl.value).toBe('https://example.com/wallpaper.jpg')
    expect(document.documentElement.dataset.appearanceBackground).toBe('pending')
    expect(images).toHaveLength(1)

    images[0]!.onload?.()
    await Promise.resolve()

    expect(document.documentElement.dataset.appearanceBackground).toBe('ready')
  })

  it('stores a selected local background as a local asset source', async () => {
    const preferences = useAppearancePreferences('admin')

    await preferences.setBackgroundFile(new File(['image'], 'wallpaper.png', { type: 'image/png' }))

    expect(preferences.preferences.value.background).toMatchObject({
      kind: 'local',
      name: 'wallpaper.png',
    })
  })

  it('clears a missing local background asset during restoration', async () => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({
      background: { kind: 'local', assetId: 'missing-asset' },
      fontFamily: 'system',
      panelOpacity: 1,
      blurIntensity: 0,
    }))

    const preferences = useAppearancePreferences('admin')
    await new Promise(resolve => setTimeout(resolve, 0))

    expect(preferences.preferences.value.background).toEqual({ kind: 'none' })
    expect(JSON.parse(localStorage.getItem('hexlm-appearance:admin') || '{}').background).toEqual({ kind: 'none' })
    expect(document.documentElement.dataset.appearanceBackground).toBeUndefined()
  })

  it('keeps in-memory changes when localStorage writes fail', () => {
    const preferences = useAppearancePreferences('admin')
    const setItem = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('quota exceeded')
    })

    preferences.setPanelOpacity(0.8)

    expect(preferences.preferences.value.panelOpacity).toBe(0.8)
    setItem.mockRestore()
  })

  afterEach(() => {
    Reflect.deleteProperty(document, 'fonts')
    vi.unstubAllGlobals()
  })
})
