import { computed, ref } from 'vue'
import type { ThemeBrandMarkVariant } from '@/lib/theme-brand-mark'

export type { ThemeBrandMarkVariant } from '@/lib/theme-brand-mark'

export type ThemeSurface = 'admin' | 'agent' | 'admin-shop' | 'agent-shop'
export type ThemePaletteId =
  | 'default'
  | 'ember'
  | 'sage'
  | 'cobalt'
  | 'graphite'
  | 'aurora'
  | 'rose'
  | 'mono'
  | 'one-dark-pro'
  | 'github-dimmed'
  | 'tokyo-night'
  | 'dracula'
  | 'monokai-pro'
  | 'nord'
  | 'catppuccin'
  | 'gruvbox'
  | 'solarized-light'
  | 'quiet-light'
  | 'ayu-light'
  | 'noctis-lux'

export interface ThemePalette {
  id: ThemePaletteId
  name: string
  previewPrimary: string
  previewBg: string
  previewSurface: string
  previewMuted: string
  brandMark: ThemeBrandMark
}

export type ThemeBrandMark = {
  light: ThemeBrandMarkVariant
  dark: ThemeBrandMarkVariant
}

export const THEME_PALETTES: ThemePalette[] = [
  { id: 'default', name: 'HexLM', previewPrimary: 'hsl(211 76% 45%)', previewBg: 'hsl(220 20% 97%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(214 22% 92%)', brandMark: { light: { accent: '#33A95B', outline: 'hsl(222 38% 12%)' }, dark: { accent: 'hsl(205 62% 42%)', outline: 'hsl(215 16% 82%)' } } },
  { id: 'ember', name: 'Ember', previewPrimary: 'hsl(16 76% 50%)', previewBg: 'hsl(30 20% 97%)', previewSurface: 'hsl(30 17% 95%)', previewMuted: 'hsl(30 12% 91%)', brandMark: { light: { accent: 'hsl(16 76% 50%)', outline: 'hsl(222 38% 12%)' }, dark: { accent: 'hsl(16 80% 55%)', outline: 'hsl(215 16% 82%)' } } },
  { id: 'sage', name: 'Sage', previewPrimary: 'hsl(160 84% 33%)', previewBg: 'hsl(0 0% 100%)', previewSurface: 'hsl(0 0% 97%)', previewMuted: 'hsl(0 0% 93%)', brandMark: { light: { accent: 'hsl(160 84% 33%)', outline: 'hsl(222 38% 12%)' }, dark: { accent: 'hsl(160 84% 35%)', outline: 'hsl(215 16% 82%)' } } },
  { id: 'cobalt', name: 'Cobalt', previewPrimary: 'hsl(220 100% 50%)', previewBg: 'hsl(214 30% 97%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(214 20% 92%)', brandMark: { light: { accent: 'hsl(220 100% 50%)', outline: 'hsl(222 38% 12%)' }, dark: { accent: 'hsl(217 91% 60%)', outline: 'hsl(215 16% 82%)' } } },
  { id: 'graphite', name: '石墨', previewPrimary: 'hsl(194 72% 38%)', previewBg: 'hsl(216 18% 96%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(216 12% 90%)', brandMark: { light: { accent: 'hsl(194 72% 38%)', outline: 'hsl(220 19% 13%)' }, dark: { accent: 'hsl(190 72% 48%)', outline: 'hsl(220 13% 84%)' } } },
  { id: 'aurora', name: '极光', previewPrimary: 'hsl(173 78% 32%)', previewBg: 'hsl(166 33% 96%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(192 35% 90%)', brandMark: { light: { accent: 'hsl(173 78% 32%)', outline: 'hsl(190 35% 13%)' }, dark: { accent: 'hsl(168 78% 46%)', outline: 'hsl(176 22% 84%)' } } },
  { id: 'rose', name: '玫瑰', previewPrimary: 'hsl(347 70% 48%)', previewBg: 'hsl(350 35% 97%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(342 28% 91%)', brandMark: { light: { accent: 'hsl(347 70% 48%)', outline: 'hsl(340 28% 14%)' }, dark: { accent: 'hsl(346 74% 61%)', outline: 'hsl(340 18% 84%)' } } },
  { id: 'mono', name: '水墨', previewPrimary: 'hsl(222 10% 18%)', previewBg: 'hsl(0 0% 98%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(0 0% 91%)', brandMark: { light: { accent: 'hsl(222 10% 18%)', outline: 'hsl(222 10% 14%)' }, dark: { accent: 'hsl(0 0% 92%)', outline: 'hsl(0 0% 86%)' } } },
  { id: 'one-dark-pro', name: 'One Dark', previewPrimary: 'hsl(207 82% 66%)', previewBg: 'hsl(220 13% 18%)', previewSurface: 'hsl(220 13% 22%)', previewMuted: 'hsl(220 9% 30%)', brandMark: { light: { accent: 'hsl(221 87% 60%)', outline: 'hsl(230 6% 24%)' }, dark: { accent: 'hsl(207 82% 66%)', outline: 'hsl(220 14% 71%)' } } },
  { id: 'github-dimmed', name: 'GitHub', previewPrimary: 'hsl(212 92% 64%)', previewBg: 'hsl(213 13% 16%)', previewSurface: 'hsl(214 13% 20%)', previewMuted: 'hsl(213 10% 28%)', brandMark: { light: { accent: 'hsl(212 92% 45%)', outline: 'hsl(213 13% 16%)' }, dark: { accent: 'hsl(212 89% 64%)', outline: 'hsl(214 16% 73%)' } } },
  { id: 'tokyo-night', name: '东京之夜', previewPrimary: 'hsl(217 92% 73%)', previewBg: 'hsl(230 24% 16%)', previewSurface: 'hsl(229 24% 19%)', previewMuted: 'hsl(229 17% 28%)', brandMark: { light: { accent: 'hsl(214 82% 55%)', outline: 'hsl(232 28% 20%)' }, dark: { accent: 'hsl(217 92% 73%)', outline: 'hsl(228 78% 86%)' } } },
  { id: 'dracula', name: 'Dracula', previewPrimary: 'hsl(265 89% 78%)', previewBg: 'hsl(231 15% 18%)', previewSurface: 'hsl(232 14% 23%)', previewMuted: 'hsl(232 14% 31%)', brandMark: { light: { accent: 'hsl(265 60% 55%)', outline: 'hsl(231 15% 22%)' }, dark: { accent: 'hsl(265 89% 78%)', outline: 'hsl(60 30% 96%)' } } },
  { id: 'monokai-pro', name: 'Monokai', previewPrimary: 'hsl(349 100% 70%)', previewBg: 'hsl(290 6% 17%)', previewSurface: 'hsl(285 4% 22%)', previewMuted: 'hsl(285 3% 30%)', brandMark: { light: { accent: 'hsl(341 75% 58%)', outline: 'hsl(285 6% 18%)' }, dark: { accent: 'hsl(349 100% 70%)', outline: 'hsl(60 33% 99%)' } } },
  { id: 'nord', name: 'Nord', previewPrimary: 'hsl(193 43% 67%)', previewBg: 'hsl(220 16% 22%)', previewSurface: 'hsl(222 16% 28%)', previewMuted: 'hsl(220 13% 36%)', brandMark: { light: { accent: 'hsl(213 32% 52%)', outline: 'hsl(220 16% 22%)' }, dark: { accent: 'hsl(193 43% 67%)', outline: 'hsl(218 27% 88%)' } } },
  { id: 'catppuccin', name: 'Catppuccin', previewPrimary: 'hsl(267 84% 81%)', previewBg: 'hsl(240 21% 15%)', previewSurface: 'hsl(240 21% 20%)', previewMuted: 'hsl(234 13% 31%)', brandMark: { light: { accent: 'hsl(266 85% 58%)', outline: 'hsl(234 16% 35%)' }, dark: { accent: 'hsl(267 84% 81%)', outline: 'hsl(226 64% 88%)' } } },
  { id: 'gruvbox', name: 'Gruvbox', previewPrimary: 'hsl(40 78% 50%)', previewBg: 'hsl(0 0% 16%)', previewSurface: 'hsl(20 6% 22%)', previewMuted: 'hsl(25 7% 30%)', brandMark: { light: { accent: 'hsl(35 80% 39%)', outline: 'hsl(20 6% 22%)' }, dark: { accent: 'hsl(40 78% 50%)', outline: 'hsl(43 59% 81%)' } } },
  { id: 'solarized-light', name: 'Solarized', previewPrimary: 'hsl(205 69% 49%)', previewBg: 'hsl(44 87% 94%)', previewSurface: 'hsl(46 42% 88%)', previewMuted: 'hsl(180 7% 80%)', brandMark: { light: { accent: 'hsl(205 69% 49%)', outline: 'hsl(194 14% 40%)' }, dark: { accent: 'hsl(205 69% 55%)', outline: 'hsl(180 7% 60%)' } } },
  { id: 'quiet-light', name: '静谧', previewPrimary: 'hsl(283 35% 47%)', previewBg: 'hsl(0 0% 96%)', previewSurface: 'hsl(0 0% 98%)', previewMuted: 'hsl(0 0% 92%)', brandMark: { light: { accent: 'hsl(283 35% 47%)', outline: 'hsl(0 0% 20%)' }, dark: { accent: 'hsl(283 45% 65%)', outline: 'hsl(220 9% 78%)' } } },
  { id: 'ayu-light', name: 'Ayu', previewPrimary: 'hsl(28 100% 56%)', previewBg: 'hsl(0 0% 98%)', previewSurface: 'hsl(0 0% 95%)', previewMuted: 'hsl(210 9% 90%)', brandMark: { light: { accent: 'hsl(28 100% 56%)', outline: 'hsl(210 5% 38%)' }, dark: { accent: 'hsl(28 100% 63%)', outline: 'hsl(220 13% 78%)' } } },
  { id: 'noctis-lux', name: 'Noctis', previewPrimary: 'hsl(34 92% 44%)', previewBg: 'hsl(36 64% 88%)', previewSurface: 'hsl(50 84% 93%)', previewMuted: 'hsl(45 30% 84%)', brandMark: { light: { accent: 'hsl(34 92% 44%)', outline: 'hsl(190 100% 19%)' }, dark: { accent: 'hsl(34 92% 54%)', outline: 'hsl(50 30% 85%)' } } },
]

const STORAGE_PREFIX = 'hexlm-theme-palette'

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
    if (p.id !== 'default') el.classList.remove(`theme-${p.id}`)
  })
}

export function resetThemePalette(root?: HTMLElement) {
  const el = root ?? (typeof document !== 'undefined' ? document.documentElement : undefined)
  if (!el) return

  clearThemePaletteClasses(el)
  el.dataset.theme = 'default'
}

function applyThemeClass(id: ThemePaletteId) {
  if (typeof document === 'undefined') return
  const el = document.documentElement
  clearThemePaletteClasses(el)
  el.dataset.theme = id
  if (id !== 'default') {
    el.classList.add(`theme-${id}`)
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
