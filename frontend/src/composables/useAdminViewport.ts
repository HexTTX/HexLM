/******************************************************************************
 *  File: frontend/src/composables/useAdminViewport.ts
 *  Description: Frontend module for useAdminViewport, exporting COMPACT_DESKTOP_VIEWPORT_QUERY, WIDE_DESKTOP_VIEWPORT_QUERY, DESKTOP_PORTRAIT_VIEWPORT_QUERY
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
