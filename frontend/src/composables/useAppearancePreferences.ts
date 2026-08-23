/******************************************************************************
 *  File: frontend/src/composables/useAppearancePreferences.ts
 *  Description: Frontend module for useAppearancePreferences, exporting normalizeAppearancePreferences, readAppearancePreferences, hasStoredAppearancePreferences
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

import { computed, getCurrentInstance, onUnmounted, readonly, ref, type MaybeRefOrGetter, toValue, type Ref } from 'vue'
import type {
  AppearanceFontOption,
  AppearancePreferences,
  AppearanceVisualStyle,
  BackgroundSource,
} from '@/types/appearance'
import {
  APPEARANCE_FONT_OPTIONS,
  DEFAULT_APPEARANCE_PREFERENCES,
} from '@/types/appearance'
import type { ThemeSurface } from './useThemePalette'
import {
  deleteBackgroundAsset,
  readBackgroundAsset,
  saveBackgroundAsset,
} from '@/lib/appearance-background-storage'

const STORAGE_PREFIX = 'hexlm-appearance'
const MIN_PANEL_OPACITY = 0.6
const MAX_PANEL_OPACITY = 1
const MIN_BLUR_INTENSITY = 0
const MAX_BLUR_INTENSITY = 24
const FONT_STYLESHEET_ATTRIBUTE = 'data-appearance-font-stylesheet'

export { APPEARANCE_FONT_OPTIONS, DEFAULT_APPEARANCE_PREFERENCES }
export type { AppearancePreferences, AppearanceVisualStyle, BackgroundSource }

type LocalBackgroundSource = Extract<BackgroundSource, { kind: 'local' }>
type RemoteBackgroundSource = Extract<BackgroundSource, { kind: 'url' }>

function storageKey(surface: ThemeSurface): string {
  return `${STORAGE_PREFIX}:${surface}`
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

function clamp(value: unknown, min: number, max: number, fallback: number): number {
  const numeric = typeof value === 'number' && Number.isFinite(value) ? value : fallback
  return Math.min(max, Math.max(min, numeric))
}

function normalizeBackground(value: unknown): BackgroundSource {
  if (!isRecord(value) || typeof value.kind !== 'string') {
    return { kind: 'none' }
  }

  if (value.kind === 'url' && typeof value.url === 'string') {
    try {
      const parsed = new URL(value.url)
      if (parsed.protocol === 'http:' || parsed.protocol === 'https:') {
        return { kind: 'url', url: parsed.toString() }
      }
    } catch {
      return { kind: 'none' }
    }
  }

  if (value.kind === 'local' && typeof value.assetId === 'string' && value.assetId.trim()) {
    return {
      kind: 'local',
      assetId: value.assetId.trim(),
      ...(typeof value.name === 'string' && value.name.trim() ? { name: value.name.trim() } : {}),
    }
  }

  return { kind: 'none' }
}

function normalizeFontFamily(value: unknown): string {
  return typeof value === 'string' && APPEARANCE_FONT_OPTIONS.some(option => option.id === value)
    ? value
    : DEFAULT_APPEARANCE_PREFERENCES.fontFamily
}

function normalizeVisualStyle(value: unknown): AppearanceVisualStyle {
  return value === 'simple' || value === 'dynamic'
    ? value
    : DEFAULT_APPEARANCE_PREFERENCES.visualStyle
}

function surfaceBackdropFilter(blurIntensity: number): string {
  return blurIntensity > 0 ? `blur(${blurIntensity}px)` : 'none'
}

export function normalizeAppearancePreferences(input: unknown): AppearancePreferences {
  const source = isRecord(input) ? input : {}
  return {
    background: normalizeBackground(source.background),
    fontFamily: normalizeFontFamily(source.fontFamily),
    panelOpacity: clamp(source.panelOpacity, MIN_PANEL_OPACITY, MAX_PANEL_OPACITY, DEFAULT_APPEARANCE_PREFERENCES.panelOpacity),
    blurIntensity: clamp(source.blurIntensity, MIN_BLUR_INTENSITY, MAX_BLUR_INTENSITY, DEFAULT_APPEARANCE_PREFERENCES.blurIntensity),
    visualStyle: normalizeVisualStyle(source.visualStyle),
  }
}

export function readAppearancePreferences(surface: ThemeSurface): AppearancePreferences {
  if (typeof window === 'undefined') return normalizeAppearancePreferences(null)

  try {
    const raw = window.localStorage.getItem(storageKey(surface))
    return raw ? normalizeAppearancePreferences(JSON.parse(raw)) : normalizeAppearancePreferences(null)
  } catch {
    return normalizeAppearancePreferences(null)
  }
}

export function hasStoredAppearancePreferences(surface: ThemeSurface): boolean {
  if (typeof window === 'undefined') return false

  try {
    return window.localStorage.getItem(storageKey(surface)) !== null
  } catch {
    return false
  }
}

export function setStoredVisualStyle(
  surface: ThemeSurface,
  visualStyle: AppearanceVisualStyle,
): AppearancePreferences {
  const preferences = normalizeAppearancePreferences({
    ...readAppearancePreferences(surface),
    visualStyle,
  })
  persistPreferences(surface, preferences)
  return preferences
}

function fontOption(fontFamily: string): AppearanceFontOption {
  return APPEARANCE_FONT_OPTIONS.find(option => option.id === fontFamily)
    ?? APPEARANCE_FONT_OPTIONS[0]!
}

function ensureRemoteFontStylesheet(option: AppearanceFontOption): void {
  if (typeof document === 'undefined' || !option.cdnStylesheetUrl) return

  const existing = document.head.querySelector<HTMLLinkElement>(
    `link[${FONT_STYLESHEET_ATTRIBUTE}="${option.id}"]`,
  )
  if (existing) return

  const link = document.createElement('link')
  link.rel = 'stylesheet'
  link.href = option.cdnStylesheetUrl
  link.setAttribute(FONT_STYLESHEET_ATTRIBUTE, option.id)
  document.head.append(link)
}

function applyPreferencesToDocument(preferences: AppearancePreferences): void {
  if (typeof document === 'undefined') return

  const style = document.documentElement.style
  document.documentElement.dataset.appearanceStyle = preferences.visualStyle
  style.setProperty('--surface-opacity', String(preferences.panelOpacity))
  style.setProperty('--surface-blur', `${preferences.blurIntensity}px`)
  style.setProperty('--surface-backdrop-filter', surfaceBackdropFilter(preferences.blurIntensity))
  const selectedFont = fontOption(preferences.fontFamily)
  style.setProperty('--appearance-font-family', selectedFont.cssValue)
  ensureRemoteFontStylesheet(selectedFont)
}

function setDocumentBackgroundImage(value: string | null): void {
  if (typeof document === 'undefined') return
  document.documentElement.style.setProperty('--appearance-background-image', value ?? 'none')
}

function setDocumentBackgroundState(value: 'pending' | 'ready' | null): void {
  if (typeof document === 'undefined') return
  if (value) {
    document.documentElement.dataset.appearanceBackground = value
  } else {
    delete document.documentElement.dataset.appearanceBackground
  }
}

function setDocumentBackgroundPending(): void {
  setDocumentBackgroundState('pending')
}

function clearDocumentBackground(): void {
  setDocumentBackgroundImage(null)
  setDocumentBackgroundState(null)
}

function waitForBackgroundImage(value: string): Promise<boolean> {
  if (typeof Image === 'undefined') return Promise.resolve(true)

  return new Promise(resolve => {
    const image = new Image()
    let settled = false
    const finish = (loaded: boolean) => {
      if (settled) return
      settled = true
      resolve(loaded)
    }
    const reveal = () => {
      if (typeof image.decode === 'function') {
        void image.decode().then(() => finish(true), () => finish(true))
      } else {
        finish(true)
      }
    }

    image.onload = reveal
    image.onerror = () => finish(false)
    image.src = value
    if (image.complete) {
      if (image.naturalWidth > 0) {
        reveal()
      } else {
        finish(false)
      }
    }
  })
}

function revokeObjectUrl(value: string | null): void {
  if (!value || typeof URL === 'undefined' || typeof URL.revokeObjectURL !== 'function') return
  URL.revokeObjectURL(value)
}

function createObjectUrl(blob: Blob): string | null {
  if (typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') return null
  return URL.createObjectURL(blob)
}

function persistPreferences(surface: ThemeSurface, preferences: AppearancePreferences): void {
  if (typeof window === 'undefined') return

  try {
    window.localStorage.setItem(storageKey(surface), JSON.stringify(preferences))
  } catch {
    // Private browsing and quota failures should not make the control unusable.
  }
}

export function useAppearancePreferences(surface: MaybeRefOrGetter<ThemeSurface>): {
  preferences: Readonly<Ref<AppearancePreferences>>
  backgroundPreviewUrl: Readonly<Ref<string | null>>
  setVisualStyle(value: AppearanceVisualStyle): void
  setFontFamily(value: string): void
  setPanelOpacity(value: number): void
  setBlurIntensity(value: number): void
  setBackgroundUrl(value: string): void
  setBackgroundFile(file: File): Promise<void>
  clearBackground(): Promise<void>
  reset(): Promise<void>
} {
  const resolvedSurface = computed(() => toValue(surface))
  const preferences = ref<AppearancePreferences>(readAppearancePreferences(resolvedSurface.value))
  const backgroundPreviewUrl = ref<string | null>(null)
  let activeObjectUrl: string | null = null
  let backgroundRequest = 0

  const completeBackgroundLoad = (request: number, loaded: boolean): void => {
    if (request !== backgroundRequest) return
    if (loaded) {
      setDocumentBackgroundState('ready')
      return
    }
    clearDocumentBackground()
  }

  const clearMissingLocalBackground = (source: LocalBackgroundSource): void => {
    const current = preferences.value.background
    if (current.kind !== 'local' || current.assetId !== source.assetId) return

    preferences.value = normalizeAppearancePreferences({
      ...preferences.value,
      background: { kind: 'none' },
    })
    persistPreferences(resolvedSurface.value, preferences.value)
    applyPreferencesToDocument(preferences.value)
  }

  const applyRemoteBackground = async (source: RemoteBackgroundSource, request: number): Promise<void> => {
    backgroundPreviewUrl.value = source.url
    setDocumentBackgroundImage(`url(${JSON.stringify(source.url)})`)
    setDocumentBackgroundPending()
    completeBackgroundLoad(request, await waitForBackgroundImage(source.url))
  }

  const applyLocalBackground = async (source: LocalBackgroundSource, request: number): Promise<void> => {
    setDocumentBackgroundPending()
    const asset = await readBackgroundAsset(source.assetId)
    if (request !== backgroundRequest) return
    if (!asset) {
      clearMissingLocalBackground(source)
      clearDocumentBackground()
      return
    }

    const objectUrl = createObjectUrl(asset.blob)
    if (!objectUrl) {
      clearDocumentBackground()
      return
    }

    activeObjectUrl = objectUrl
    backgroundPreviewUrl.value = objectUrl
    setDocumentBackgroundImage(`url(${JSON.stringify(objectUrl)})`)
    completeBackgroundLoad(request, await waitForBackgroundImage(objectUrl))
  }

  const applyBackgroundSource = async (source: BackgroundSource): Promise<void> => {
    const request = ++backgroundRequest
    revokeObjectUrl(activeObjectUrl)
    activeObjectUrl = null
    backgroundPreviewUrl.value = null

    if (source.kind === 'none') {
      clearDocumentBackground()
      return
    }

    if (source.kind === 'url') {
      await applyRemoteBackground(source, request)
      return
    }

    await applyLocalBackground(source, request)
  }

  const update = (next: AppearancePreferences) => {
    preferences.value = normalizeAppearancePreferences(next)
    persistPreferences(resolvedSurface.value, preferences.value)
    applyPreferencesToDocument(preferences.value)
    void applyBackgroundSource(preferences.value.background)
  }

  applyPreferencesToDocument(preferences.value)
  void applyBackgroundSource(preferences.value.background)

  if (getCurrentInstance()) {
    onUnmounted(() => {
      revokeObjectUrl(activeObjectUrl)
      activeObjectUrl = null
      backgroundPreviewUrl.value = null
    })
  }

  return {
    preferences: readonly(preferences),
    backgroundPreviewUrl: readonly(backgroundPreviewUrl),
    setVisualStyle(value) {
      update({ ...preferences.value, visualStyle: value })
    },
    setFontFamily(value) {
      update({ ...preferences.value, fontFamily: value })
    },
    setPanelOpacity(value) {
      update({ ...preferences.value, panelOpacity: value })
    },
    setBlurIntensity(value) {
      update({ ...preferences.value, blurIntensity: value })
    },
    setBackgroundUrl(value) {
      const trimmed = value.trim()
      update({
        ...preferences.value,
        background: trimmed ? { kind: 'url', url: trimmed } : { kind: 'none' },
      })
    },
    async setBackgroundFile(file) {
      const asset = await saveBackgroundAsset(file)
      update({
        ...preferences.value,
        background: { kind: 'local', assetId: asset.assetId, name: asset.name },
      })
    },
    async clearBackground() {
      const current = preferences.value.background
      update({ ...preferences.value, background: { kind: 'none' } })
      if (current.kind === 'local') {
        await deleteBackgroundAsset(current.assetId)
      }
    },
    async reset() {
      const current = preferences.value.background
      update({ ...DEFAULT_APPEARANCE_PREFERENCES, background: { kind: 'none' } })
      if (current.kind === 'local') {
        await deleteBackgroundAsset(current.assetId)
      }
    },
  }
}
