/******************************************************************************
 *  File: frontend/src/test/listViewport.ts
 *  Description: Frontend module for listViewport, exporting setListViewport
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

export function setListViewport(isDesktop: boolean, breakpoint = 640, viewportWidth?: number, viewportHeight?: number) {
  const desktopQuery = `(min-width: ${breakpoint}px)`
  const mobileQuery = `(max-width: ${breakpoint - 1}px)`
  const width = viewportWidth ?? (isDesktop ? 1280 : breakpoint - 1)
  const height = viewportHeight ?? (isDesktop ? 900 : 844)

  function matchesViewportQuery(query: string) {
    if (query === desktopQuery) return width >= breakpoint
    if (query === mobileQuery) return width < breakpoint
    if (query === '(min-width: 640px) and (max-width: 1279px)') return width >= 640 && width < 1280
    if (query === '(min-width: 1280px)') return width >= 1280
    if (query === '(min-width: 640px) and (max-width: 1279px) and (orientation: portrait)') {
      return width >= 640 && width < 1280 && height > width
    }
    return false
  }

  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({
      matches: matchesViewportQuery(query),
      media: query,
      onchange: null,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      addListener: () => undefined,
      removeListener: () => undefined,
      dispatchEvent: () => false,
    }),
  })
}
