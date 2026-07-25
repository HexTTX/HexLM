export function setListViewport(isDesktop: boolean, breakpoint = 640, viewportWidth?: number) {
  const desktopQuery = `(min-width: ${breakpoint}px)`
  const mobileQuery = `(max-width: ${breakpoint - 1}px)`
  const width = viewportWidth ?? (isDesktop ? 1280 : breakpoint - 1)

  function matchesViewportQuery(query: string) {
    if (query === desktopQuery) return width >= breakpoint
    if (query === mobileQuery) return width < breakpoint
    if (query === '(min-width: 640px) and (max-width: 1279px)') return width >= 640 && width < 1280
    if (query === '(min-width: 1280px)') return width >= 1280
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
