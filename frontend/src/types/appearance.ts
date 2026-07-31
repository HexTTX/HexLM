import type { ThemeSurface } from '@/composables/useThemePalette'

export type AppearanceSurface = ThemeSurface

export type BackgroundSource =
  | { kind: 'none' }
  | { kind: 'url'; url: string }
  | { kind: 'local'; assetId: string; name?: string }

export interface AppearancePreferences {
  background: BackgroundSource
  fontFamily: string
  panelOpacity: number
  blurIntensity: number
}

export interface AppearanceFontOption {
  id: string
  label: string
  cssValue: string
}

export const APPEARANCE_FONT_OPTIONS: AppearanceFontOption[] = [
  {
    id: 'system',
    label: '系统默认',
    cssValue: 'ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
  },
  {
    id: 'inter',
    label: 'Inter',
    cssValue: 'Inter, ui-sans-serif, system-ui, sans-serif',
  },
  {
    id: 'source-sans',
    label: 'Source Sans',
    cssValue: '"Source Sans 3", ui-sans-serif, system-ui, sans-serif',
  },
]

export const DEFAULT_APPEARANCE_PREFERENCES: AppearancePreferences = {
  background: { kind: 'none' },
  fontFamily: 'system',
  panelOpacity: 1,
  blurIntensity: 0,
}
