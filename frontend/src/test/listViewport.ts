export function setListViewport(isDesktop: boolean, breakpoint = 640, viewportWidth?: number) {
  const desktopQuery = `(min-width: ${breakpoint}px)`
  const mobileQuery = `(max-width: ${breakpoint - 1}px)`
  const width = viewportWidth ?? (isDesktop ? 1280 : breakpoint - 1)

  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({
      matches:
        query === desktopQuery ? width >= breakpoint :
        query === mobileQuery ? width < breakpoint :
        query === '(min-width: 640px) and (max-width: 1279px)' ? width >= 640 && width < 1280 :
        query === '(min-width: 1280px)' ? width >= 1280 :
        false,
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
