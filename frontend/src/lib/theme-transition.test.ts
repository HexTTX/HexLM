import { beforeEach, describe, expect, it, vi } from 'vitest'
import { THEME_TRANSITION_MS, runThemeTransition } from './theme-transition'

describe('runThemeTransition', () => {
  beforeEach(() => {
    document.documentElement.classList.remove('theme-transition')
  })

  it('keeps the class through a newer transition and removes it after 300ms', () => {
    vi.useFakeTimers()

    try {
      const firstUpdate = vi.fn()
      const secondUpdate = vi.fn()

      runThemeTransition(firstUpdate)
      expect(firstUpdate).toHaveBeenCalledOnce()
      expect(document.documentElement.classList.contains('theme-transition')).toBe(true)

      vi.advanceTimersByTime(THEME_TRANSITION_MS - 1)
      runThemeTransition(secondUpdate)
      expect(secondUpdate).toHaveBeenCalledOnce()

      vi.advanceTimersByTime(THEME_TRANSITION_MS - 1)
      expect(document.documentElement.classList.contains('theme-transition')).toBe(true)

      vi.advanceTimersByTime(1)
      expect(document.documentElement.classList.contains('theme-transition')).toBe(false)
    } finally {
      vi.useRealTimers()
    }
  })
})
