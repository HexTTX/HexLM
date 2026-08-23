/******************************************************************************
 *  File: frontend/src/lib/theme-transition.test.ts
 *  Description: Frontend module for theme-transition test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-05
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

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
