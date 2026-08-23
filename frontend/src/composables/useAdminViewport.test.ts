/******************************************************************************
 *  File: frontend/src/composables/useAdminViewport.test.ts
 *  Description: Frontend module for useAdminViewport test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-24
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import {
  COMPACT_DESKTOP_VIEWPORT_QUERY,
  DESKTOP_PORTRAIT_VIEWPORT_QUERY,
  WIDE_DESKTOP_VIEWPORT_QUERY,
  useAdminViewport,
} from './useAdminViewport'

type MatchMediaController = {
  setMatches: (query: string, matches: boolean) => void
}

const originalMatchMedia = window.matchMedia

function installMatchMedia(initialMatches: Record<string, boolean> = {}): MatchMediaController {
  const matchesByQuery = new Map(Object.entries(initialMatches))
  const listenersByQuery = new Map<string, Set<(event: MediaQueryListEvent) => void>>()

  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: vi.fn((query: string) => {
      const listeners = listenersByQuery.get(query) ?? new Set<(event: MediaQueryListEvent) => void>()
      listenersByQuery.set(query, listeners)

      return {
        get matches() {
          return matchesByQuery.get(query) ?? false
        },
        media: query,
        onchange: null,
        addEventListener: (_event: 'change', listener: (event: MediaQueryListEvent) => void) => listeners.add(listener),
        removeEventListener: (_event: 'change', listener: (event: MediaQueryListEvent) => void) => listeners.delete(listener),
        addListener: (listener: (event: MediaQueryListEvent) => void) => listeners.add(listener),
        removeListener: (listener: (event: MediaQueryListEvent) => void) => listeners.delete(listener),
        dispatchEvent: () => false,
      } as MediaQueryList
    }),
  })

  return {
    setMatches(query, matches) {
      matchesByQuery.set(query, matches)
      for (const listener of listenersByQuery.get(query) ?? []) {
        listener({ matches, media: query } as MediaQueryListEvent)
      }
    },
  }
}

afterEach(() => {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: originalMatchMedia,
  })
})

describe('useAdminViewport', () => {
  it('distinguishes compact and wide desktop widths', () => {
    installMatchMedia({
      [COMPACT_DESKTOP_VIEWPORT_QUERY]: true,
      [WIDE_DESKTOP_VIEWPORT_QUERY]: false,
    })

    const { isCompactDesktopViewport, isWideDesktopViewport } = useAdminViewport()

    expect(window.matchMedia).toHaveBeenCalledWith(COMPACT_DESKTOP_VIEWPORT_QUERY)
    expect(window.matchMedia).toHaveBeenCalledWith(WIDE_DESKTOP_VIEWPORT_QUERY)
    expect(window.matchMedia).toHaveBeenCalledWith(DESKTOP_PORTRAIT_VIEWPORT_QUERY)
    expect(isCompactDesktopViewport.value).toBe(true)
    expect(isWideDesktopViewport.value).toBe(false)
  })

  it('distinguishes compact desktop portrait from compact landscape', () => {
    installMatchMedia({
      [COMPACT_DESKTOP_VIEWPORT_QUERY]: true,
      [WIDE_DESKTOP_VIEWPORT_QUERY]: false,
      [DESKTOP_PORTRAIT_VIEWPORT_QUERY]: true,
    })

    const { isDesktopPortraitViewport } = useAdminViewport()

    expect(isDesktopPortraitViewport.value).toBe(true)
  })

  it('updates the viewport density when the width crosses the wide desktop boundary', async () => {
    const media = installMatchMedia({
      [COMPACT_DESKTOP_VIEWPORT_QUERY]: true,
      [WIDE_DESKTOP_VIEWPORT_QUERY]: false,
    })
    const { isCompactDesktopViewport, isWideDesktopViewport } = useAdminViewport()

    media.setMatches(COMPACT_DESKTOP_VIEWPORT_QUERY, false)
    media.setMatches(WIDE_DESKTOP_VIEWPORT_QUERY, true)
    await nextTick()

    expect(isCompactDesktopViewport.value).toBe(false)
    expect(isWideDesktopViewport.value).toBe(true)
  })
})
