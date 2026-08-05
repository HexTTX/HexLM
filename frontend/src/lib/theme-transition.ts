export const THEME_TRANSITION_MS = 300

let cleanupTimer: ReturnType<typeof setTimeout> | undefined

export function runThemeTransition(update: () => void): void {
  if (typeof document === 'undefined') {
    update()
    return
  }

  const root = document.documentElement
  root.classList.add('theme-transition')
  update()

  if (cleanupTimer !== undefined) {
    clearTimeout(cleanupTimer)
  }
  cleanupTimer = setTimeout(() => {
    root.classList.remove('theme-transition')
    cleanupTimer = undefined
  }, THEME_TRANSITION_MS)
}
