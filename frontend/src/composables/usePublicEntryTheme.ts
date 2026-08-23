/******************************************************************************
 *  File: frontend/src/composables/usePublicEntryTheme.ts
 *  Description: Frontend module for usePublicEntryTheme, exporting usePublicEntryTheme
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

import { computed, ref } from 'vue'
import { runThemeTransition } from '@/lib/theme-transition'
import { useAppearancePreferences } from './useAppearancePreferences'
import { resetThemePalette, useThemePalette } from './useThemePalette'
import { GLOBAL_COLOR_SCHEME_STORAGE_KEY } from '@/lib/color-scheme'

type ThemeMode = 'light' | 'dark'

const mode = ref<ThemeMode>('light')

function resolveInitialMode(): ThemeMode {
  if (typeof window === 'undefined') {
    return 'light'
  }

  const stored = window.localStorage.getItem(GLOBAL_COLOR_SCHEME_STORAGE_KEY)
  if (stored === 'dark' || stored === 'light') {
    applyThemeClass(stored)
    return stored
  }

  const preferred = window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  applyThemeClass(preferred)
  return preferred
}

function applyThemeClass(nextMode: ThemeMode) {
  if (typeof document === 'undefined') {
    return
  }

  document.documentElement.classList.toggle('dark', nextMode === 'dark')
}

function setMode(nextMode: ThemeMode) {
  mode.value = nextMode
  applyThemeClass(nextMode)
  window.localStorage.setItem(GLOBAL_COLOR_SCHEME_STORAGE_KEY, nextMode)
}

function setModeWithTransition(nextMode: ThemeMode) {
  runThemeTransition(() => {
    setMode(nextMode)
  })
}

export function usePublicEntryTheme(surface?: 'admin') {
  if (surface) {
    useThemePalette(surface)
    useAppearancePreferences(surface)
  } else {
    resetThemePalette()
  }
  mode.value = resolveInitialMode()

  return {
    mode,
    isDark: computed(() => mode.value === 'dark'),
    setLight: () => setModeWithTransition('light'),
    setDark: () => setModeWithTransition('dark')
  }
}
