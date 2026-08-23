/******************************************************************************
 *  File: frontend/src/composables/usePublicEntryTheme.test.ts
 *  Description: Frontend module for usePublicEntryTheme test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { usePublicEntryTheme } from './usePublicEntryTheme'

function mockPreferredColorScheme(matches: boolean) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn()
    }))
  })
}

describe('usePublicEntryTheme', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    localStorage.clear()
    document.documentElement.className = ''
    document.documentElement.removeAttribute('data-appearance-style')
    mockPreferredColorScheme(false)
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
    localStorage.clear()
    document.documentElement.className = ''
    vi.restoreAllMocks()
  })

  it('uses stored light or dark mode before system preference', () => {
    localStorage.setItem('vueuse-color-scheme', 'dark')
    mockPreferredColorScheme(false)

    const theme = usePublicEntryTheme()

    expect(theme.mode.value).toBe('dark')
    expect(theme.isDark.value).toBe(true)
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(window.matchMedia).not.toHaveBeenCalled()
  })

  it('falls back to system preference when stored value is absent or invalid', () => {
    localStorage.setItem('vueuse-color-scheme', 'auto')
    mockPreferredColorScheme(true)

    const theme = usePublicEntryTheme()

    expect(theme.mode.value).toBe('dark')
    expect(theme.isDark.value).toBe(true)
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(window.matchMedia).toHaveBeenCalledWith('(prefers-color-scheme: dark)')
  })

  it('defaults to light when system preference is light', () => {
    mockPreferredColorScheme(false)

    const theme = usePublicEntryTheme()

    expect(theme.mode.value).toBe('light')
    expect(theme.isDark.value).toBe(false)
    expect(document.documentElement.classList.contains('dark')).toBe(false)
  })

  it('applies the stored admin palette on public admin entries', () => {
    localStorage.setItem('hexlm-theme-palette:admin', 'ember')
    document.documentElement.dataset.theme = 'ember'
    document.documentElement.classList.add('theme-ember')

    usePublicEntryTheme('admin')

    expect(document.documentElement.dataset.theme).toBe('ember')
    expect(document.documentElement.classList.contains('theme-ember')).toBe(true)
  })

  it('applies the stored admin visual style on public entries', () => {
    localStorage.setItem('hexlm-appearance:admin', JSON.stringify({ visualStyle: 'simple' }))

    usePublicEntryTheme('admin')

    expect(document.documentElement.dataset.appearanceStyle).toBe('simple')
  })

  it('resets an authenticated palette when entering the install page', () => {
    localStorage.setItem('hexlm-theme-palette:admin', 'ember')
    document.documentElement.dataset.theme = 'ember'
    document.documentElement.classList.add('theme-ember')

    usePublicEntryTheme()

    expect(document.documentElement.dataset.theme).toBe('default')
    expect(document.documentElement.classList.contains('theme-ember')).toBe(false)
  })

  it('persists explicit dark and light selections with transition cleanup', () => {
    const theme = usePublicEntryTheme()

    theme.setDark()

    expect(theme.mode.value).toBe('dark')
    expect(theme.isDark.value).toBe(true)
    expect(localStorage.getItem('vueuse-color-scheme')).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(document.documentElement.classList.contains('theme-transition')).toBe(true)

    vi.advanceTimersByTime(300)

    expect(document.documentElement.classList.contains('theme-transition')).toBe(false)

    theme.setLight()

    expect(theme.mode.value).toBe('light')
    expect(theme.isDark.value).toBe(false)
    expect(localStorage.getItem('vueuse-color-scheme')).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(document.documentElement.classList.contains('theme-transition')).toBe(true)

    vi.advanceTimersByTime(300)

    expect(document.documentElement.classList.contains('theme-transition')).toBe(false)
  })

  it('keeps the transition active for 300ms after a newer mode selection', () => {
    const theme = usePublicEntryTheme()

    theme.setDark()
    vi.advanceTimersByTime(299)
    theme.setLight()

    vi.advanceTimersByTime(1)
    expect(document.documentElement.classList.contains('theme-transition')).toBe(true)

    vi.advanceTimersByTime(299)
    expect(document.documentElement.classList.contains('theme-transition')).toBe(false)
  })
})
