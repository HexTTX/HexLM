export function setListViewport(isDesktop: boolean, breakpoint = 640) {
  const desktopQuery = `(min-width: ${breakpoint}px)`
  const mobileQuery = `(max-width: ${breakpoint - 1}px)`

  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({
      matches: query === desktopQuery ? isDesktop : query === mobileQuery ? !isDesktop : false,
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
