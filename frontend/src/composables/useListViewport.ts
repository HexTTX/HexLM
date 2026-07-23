import { useMediaQuery } from '@vueuse/core'

export const DEFAULT_LIST_VIEWPORT_QUERY = '(min-width: 640px)'

export function useListViewport(query = DEFAULT_LIST_VIEWPORT_QUERY) {
  const isDesktopListViewport = useMediaQuery(query)

  return { isDesktopListViewport }
}
