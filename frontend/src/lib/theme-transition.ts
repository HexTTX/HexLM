/******************************************************************************
 *  File: frontend/src/lib/theme-transition.ts
 *  Description: Frontend module for theme-transition, exporting THEME_TRANSITION_MS, runThemeTransition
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
