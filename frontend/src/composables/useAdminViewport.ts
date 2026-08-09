import { useMediaQuery } from '@vueuse/core'

export const COMPACT_DESKTOP_VIEWPORT_QUERY = '(min-width: 640px) and (max-width: 1279px)'
export const WIDE_DESKTOP_VIEWPORT_QUERY = '(min-width: 1280px)'
export const DESKTOP_PORTRAIT_VIEWPORT_QUERY = '(min-width: 640px) and (max-width: 1279px) and (orientation: portrait)'

export function useAdminViewport() {
  const isCompactDesktopViewport = useMediaQuery(COMPACT_DESKTOP_VIEWPORT_QUERY)
  const isWideDesktopViewport = useMediaQuery(WIDE_DESKTOP_VIEWPORT_QUERY)
  const isDesktopPortraitViewport = useMediaQuery(DESKTOP_PORTRAIT_VIEWPORT_QUERY)

  return { isCompactDesktopViewport, isWideDesktopViewport, isDesktopPortraitViewport }
}
