import { computed, ref } from 'vue'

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
}

export const THEME_PALETTES: ThemePalette[] = [
  { id: 'default', name: 'HexLM', previewPrimary: 'hsl(211 76% 45%)', previewBg: 'hsl(220 20% 97%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(214 22% 92%)' },
  { id: 'ember', name: 'Ember', previewPrimary: 'hsl(16 76% 50%)', previewBg: 'hsl(30 20% 97%)', previewSurface: 'hsl(30 17% 95%)', previewMuted: 'hsl(30 12% 91%)' },
  { id: 'sage', name: 'Sage', previewPrimary: 'hsl(160 84% 33%)', previewBg: 'hsl(0 0% 100%)', previewSurface: 'hsl(0 0% 97%)', previewMuted: 'hsl(0 0% 93%)' },
  { id: 'cobalt', name: 'Cobalt', previewPrimary: 'hsl(220 100% 50%)', previewBg: 'hsl(214 30% 97%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(214 20% 92%)' },
  { id: 'graphite', name: '石墨', previewPrimary: 'hsl(194 72% 38%)', previewBg: 'hsl(216 18% 96%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(216 12% 90%)' },
  { id: 'aurora', name: '极光', previewPrimary: 'hsl(173 78% 32%)', previewBg: 'hsl(166 33% 96%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(192 35% 90%)' },
  { id: 'rose', name: '玫瑰', previewPrimary: 'hsl(347 70% 48%)', previewBg: 'hsl(350 35% 97%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(342 28% 91%)' },
  { id: 'mono', name: '水墨', previewPrimary: 'hsl(222 10% 18%)', previewBg: 'hsl(0 0% 98%)', previewSurface: 'hsl(0 0% 100%)', previewMuted: 'hsl(0 0% 91%)' },
  { id: 'one-dark-pro', name: 'One Dark', previewPrimary: 'hsl(207 82% 66%)', previewBg: 'hsl(220 13% 18%)', previewSurface: 'hsl(220 13% 22%)', previewMuted: 'hsl(220 9% 30%)' },
  { id: 'github-dimmed', name: 'GitHub', previewPrimary: 'hsl(212 92% 64%)', previewBg: 'hsl(213 13% 16%)', previewSurface: 'hsl(214 13% 20%)', previewMuted: 'hsl(213 10% 28%)' },
  { id: 'tokyo-night', name: '东京之夜', previewPrimary: 'hsl(217 92% 73%)', previewBg: 'hsl(230 24% 16%)', previewSurface: 'hsl(229 24% 19%)', previewMuted: 'hsl(229 17% 28%)' },
  { id: 'dracula', name: 'Dracula', previewPrimary: 'hsl(265 89% 78%)', previewBg: 'hsl(231 15% 18%)', previewSurface: 'hsl(232 14% 23%)', previewMuted: 'hsl(232 14% 31%)' },
  { id: 'monokai-pro', name: 'Monokai', previewPrimary: 'hsl(349 100% 70%)', previewBg: 'hsl(290 6% 17%)', previewSurface: 'hsl(285 4% 22%)', previewMuted: 'hsl(285 3% 30%)' },
  { id: 'nord', name: 'Nord', previewPrimary: 'hsl(193 43% 67%)', previewBg: 'hsl(220 16% 22%)', previewSurface: 'hsl(222 16% 28%)', previewMuted: 'hsl(220 13% 36%)' },
  { id: 'catppuccin', name: 'Catppuccin', previewPrimary: 'hsl(267 84% 81%)', previewBg: 'hsl(240 21% 15%)', previewSurface: 'hsl(240 21% 20%)', previewMuted: 'hsl(234 13% 31%)' },
  { id: 'gruvbox', name: 'Gruvbox', previewPrimary: 'hsl(40 78% 50%)', previewBg: 'hsl(0 0% 16%)', previewSurface: 'hsl(20 6% 22%)', previewMuted: 'hsl(25 7% 30%)' },
  { id: 'solarized-light', name: 'Solarized', previewPrimary: 'hsl(205 69% 49%)', previewBg: 'hsl(44 87% 94%)', previewSurface: 'hsl(46 42% 88%)', previewMuted: 'hsl(180 7% 80%)' },
  { id: 'quiet-light', name: '静谧', previewPrimary: 'hsl(283 35% 47%)', previewBg: 'hsl(0 0% 96%)', previewSurface: 'hsl(0 0% 98%)', previewMuted: 'hsl(0 0% 92%)' },
  { id: 'ayu-light', name: 'Ayu', previewPrimary: 'hsl(28 100% 56%)', previewBg: 'hsl(0 0% 98%)', previewSurface: 'hsl(0 0% 95%)', previewMuted: 'hsl(210 9% 90%)' },
  { id: 'noctis-lux', name: 'Noctis', previewPrimary: 'hsl(34 92% 44%)', previewBg: 'hsl(36 64% 88%)', previewSurface: 'hsl(50 84% 93%)', previewMuted: 'hsl(45 30% 84%)' },
]

const STORAGE_PREFIX = 'hexlm-theme-palette'

function storageKey(surface: ThemeSurface): string {
  return `${STORAGE_PREFIX}:${surface}`
}

function isValidId(value: string | null): value is ThemePaletteId {
  return THEME_PALETTES.some(p => p.id === value)
}

function getStoredId(surface: ThemeSurface): ThemePaletteId {
  if (typeof window === 'undefined') return 'default'
  const stored = localStorage.getItem(storageKey(surface))
  return isValidId(stored) ? stored : 'default'
}

function applyThemeClass(id: ThemePaletteId) {
  if (typeof document === 'undefined') return
  const el = document.documentElement
  THEME_PALETTES.forEach(p => {
    if (p.id !== 'default') el.classList.remove(`theme-${p.id}`)
  })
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
