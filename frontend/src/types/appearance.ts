/******************************************************************************
 *  File: frontend/src/types/appearance.ts
 *  Description: Frontend module for appearance, exporting AppearanceSurface, AppearanceVisualStyle, BackgroundSource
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

import type { ThemeSurface } from '@/composables/useThemePalette'

export type AppearanceSurface = ThemeSurface

export type AppearanceVisualStyle = 'simple' | 'dynamic'

export type BackgroundSource =
  | { kind: 'none' }
  | { kind: 'url'; url: string }
  | { kind: 'local'; assetId: string; name?: string }

export interface AppearancePreferences {
  background: BackgroundSource
  fontFamily: string
  panelOpacity: number
  blurIntensity: number
  visualStyle: AppearanceVisualStyle
}

export interface AppearanceFontOption {
  id: string
  label: string
  cssValue: string
  cdnStylesheetUrl?: string
}

export const APPEARANCE_FONT_OPTIONS: AppearanceFontOption[] = [
  {
    id: 'system',
    label: 'System UI',
    cssValue: 'system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", ui-sans-serif, sans-serif',
  },
  {
    id: 'mi-sans',
    label: 'MiSans',
    cssValue: '"MiSans", "MiSans VF", "MiSans-VF", system-ui, -apple-system, BlinkMacSystemFont, sans-serif',
    cdnStylesheetUrl: 'https://unpkg.com/subsetted-fonts@1.0.4/MiSans-VF/MiSans-VF.css',
  },
  {
    id: 'sarasa-ui',
    label: 'Sarasa UI',
    cssValue: '"Sarasa UI SC", "Sarasa UI", "SarasaUiSC-Regular", system-ui, -apple-system, BlinkMacSystemFont, sans-serif',
    cdnStylesheetUrl: 'https://unpkg.com/subsetted-fonts@1.0.4/SarasaUiSC-Regular/SarasaUiSC-Regular.css',
  },
  {
    id: 'pingfang',
    label: 'PingFang',
    cssValue: '"PingFang SC", "PingFang TC", "PingFang HK", "PingFangSC-Regular", system-ui, -apple-system, BlinkMacSystemFont, sans-serif',
    cdnStylesheetUrl: 'https://unpkg.com/subsetted-fonts@1.0.4/PingFangSC-Regular/PingFangSC-Regular.css',
  },
  {
    id: 'fira-sans',
    label: 'Fira Sans',
    cssValue: '"Fira Sans", system-ui, -apple-system, BlinkMacSystemFont, sans-serif',
    cdnStylesheetUrl: 'https://unpkg.com/@fontsource/fira-sans@5.2.7/400.css',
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
  visualStyle: 'dynamic',
}
