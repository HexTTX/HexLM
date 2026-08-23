/******************************************************************************
 *  File: frontend/src/composables/useThemePalette.ts
 *  Description: Frontend module for useThemePalette, exporting ThemeSurface, resolveThemeBrandMark, getCurrentThemeBrandMark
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
import {
  THEME_PALETTES,
  type ThemeBrandMarkVariant,
  type ThemePalette,
  type ThemePaletteId,
} from '@/lib/theme-palettes'

export { THEME_PALETTES }
export type { ThemeBrandMark, ThemeBrandMarkVariant, ThemePalette, ThemePaletteId } from '@/lib/theme-palettes'

export type ThemeSurface = 'admin' | 'agent' | 'admin-shop' | 'agent-shop'
const STORAGE_PREFIX = 'hexlm-theme-palette'
const FONT_STYLESHEET_ATTRIBUTE = 'data-theme-font-stylesheet'

function storageKey(surface: ThemeSurface): string {
  return `${STORAGE_PREFIX}:${surface}`
}

function isValidId(value: string | null): value is ThemePaletteId {
  return THEME_PALETTES.some(p => p.id === value)
}

export function resolveThemeBrandMark(
  paletteId: ThemePaletteId,
  mode: 'light' | 'dark',
): ThemeBrandMarkVariant {
  const palette = THEME_PALETTES.find(p => p.id === paletteId) ?? THEME_PALETTES[0]!
  return mode === 'dark' ? palette.brandMark.dark : palette.brandMark.light
}

export function getCurrentThemeBrandMark(root?: HTMLElement): ThemeBrandMarkVariant {
  const currentRoot = root ?? (typeof document !== 'undefined' ? document.documentElement : undefined)
  const paletteId = currentRoot?.dataset.theme
  const safePaletteId: ThemePaletteId = paletteId && isValidId(paletteId) ? paletteId : 'default'
  const mode = currentRoot?.classList.contains('dark') ? 'dark' : 'light'

  return resolveThemeBrandMark(safePaletteId, mode)
}

function getStoredId(surface: ThemeSurface): ThemePaletteId {
  if (typeof window === 'undefined') return 'default'
  const stored = localStorage.getItem(storageKey(surface))
  return isValidId(stored) ? stored : 'default'
}

function clearThemePaletteClasses(el: HTMLElement) {
  THEME_PALETTES.forEach(p => {
    el.classList.remove(`theme-${p.id}`)
  })
}

export function resetThemePalette(root?: HTMLElement) {
  const el = root ?? (typeof document !== 'undefined' ? document.documentElement : undefined)
  if (!el) return

  clearThemePaletteClasses(el)
  el.dataset.theme = 'default'
  clearThemeFontStylesheets()
}

function clearThemeFontStylesheets() {
  if (typeof document === 'undefined') return
  document.head.querySelectorAll(`link[${FONT_STYLESHEET_ATTRIBUTE}]`).forEach(link => link.remove())
}

function applyThemeFontStylesheets(stylesheets: string[]) {
  if (typeof document === 'undefined') return
  clearThemeFontStylesheets()
  for (const href of stylesheets) {
    const link = document.createElement('link')
    link.rel = 'stylesheet'
    link.href = href
    link.setAttribute(FONT_STYLESHEET_ATTRIBUTE, 'true')
    document.head.append(link)
  }
}

function applyThemeClass(id: ThemePaletteId) {
  if (typeof document === 'undefined') return
  const el = document.documentElement
  clearThemePaletteClasses(el)
  el.dataset.theme = id
  el.classList.add(`theme-${id}`)

  const palette = THEME_PALETTES.find(p => p.id === id)
  if (palette?.font) {
    applyThemeFontStylesheets(palette.font.stylesheets)
  } else {
    clearThemeFontStylesheets()
  }
}

export interface SyncTarget {
  id: ThemeSurface
  label: string
}

const ADMIN_SYNC_TARGETS: SyncTarget[] = [
  { id: 'admin', label: '管理后台' },
  { id: 'admin-shop', label: '在线商城' },
]

const AGENT_SYNC_TARGETS: SyncTarget[] = [
  { id: 'agent', label: '代理后台' },
  { id: 'agent-shop', label: '在线商城' },
]

const activeIds = new Map<ThemeSurface, ReturnType<typeof ref<ThemePaletteId>>>()

export function useThemePalette(surface: ThemeSurface = 'admin') {
  if (!activeIds.has(surface)) {
    activeIds.set(surface, ref(getStoredId(surface)))
  }
  const activeId = activeIds.get(surface)!
  activeId.value = getStoredId(surface)
  applyThemeClass(activeId.value)

  const activePalette = computed((): ThemePalette => {
    const found = THEME_PALETTES.find(p => p.id === activeId.value)
    return found ?? THEME_PALETTES[0]!
  })

  const allowedSyncTargets = surface === 'admin' ? ADMIN_SYNC_TARGETS : AGENT_SYNC_TARGETS

  function selectPalette(id: ThemePaletteId, targets: ThemeSurface[]) {
    if (typeof window === 'undefined') return
    for (const t of targets) {
      localStorage.setItem(storageKey(t), id)
      if (activeIds.has(t)) {
        activeIds.get(t)!.value = id
      }
    }
    activeId.value = id
    applyThemeClass(id)
  }

  return {
    activeId,
    activePalette,
    allowedSyncTargets,
    palettes: THEME_PALETTES,
    selectPalette,
  }
}
