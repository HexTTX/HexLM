/******************************************************************************
 *  File: frontend/src/composables/useListViewport.ts
 *  Description: Frontend module for useListViewport, exporting DEFAULT_LIST_VIEWPORT_QUERY, useListViewport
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

export const DEFAULT_LIST_VIEWPORT_QUERY = '(min-width: 640px)'

export function useListViewport(query = DEFAULT_LIST_VIEWPORT_QUERY) {
  const isDesktopListViewport = useMediaQuery(query)

  return { isDesktopListViewport }
}
