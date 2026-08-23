/******************************************************************************
 *  File: frontend/src/composables/useListViewport.test.ts
 *  Description: Frontend module for useListViewport test, with helpers and types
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
import { useListViewport } from './useListViewport'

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

describe('useListViewport', () => {
  it('uses the sm desktop threshold by default', () => {
    installMatchMedia({ '(min-width: 640px)': true })

    const { isDesktopListViewport } = useListViewport()

    expect(window.matchMedia).toHaveBeenCalledWith('(min-width: 640px)')
    expect(isDesktopListViewport.value).toBe(true)
  })

  it('accepts a page-specific existing breakpoint', () => {
    installMatchMedia({ '(min-width: 768px)': true })

    const { isDesktopListViewport } = useListViewport('(min-width: 768px)')

    expect(window.matchMedia).toHaveBeenCalledWith('(min-width: 768px)')
    expect(isDesktopListViewport.value).toBe(true)
  })

  it('updates the mounted-list target after its breakpoint changes', async () => {
    const media = installMatchMedia({ '(min-width: 640px)': false })
    const { isDesktopListViewport } = useListViewport()

    expect(isDesktopListViewport.value).toBe(false)

    media.setMatches('(min-width: 640px)', true)
    await nextTick()

    expect(isDesktopListViewport.value).toBe(true)
  })
})
