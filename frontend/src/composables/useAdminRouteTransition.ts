/******************************************************************************
 *  File: frontend/src/composables/useAdminRouteTransition.ts
 *  Description: Frontend module for useAdminRouteTransition, exporting AdminRouteTransitionName, AdminRouteTransitionInput, getAdminRouteTransition
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-02
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { readonly, ref, watch, type Ref } from 'vue'

export type AdminRouteTransitionName =
  | 'page-fade'
  | 'page-slide-left'
  | 'page-slide-right'

export interface AdminRouteTransitionInput {
  fromPath?: string
  toPath: string
  siblingPaths: readonly string[]
  isMobileViewport: boolean
}

export function getAdminRouteTransition({
  fromPath,
  toPath,
  siblingPaths,
  isMobileViewport,
}: AdminRouteTransitionInput): AdminRouteTransitionName {
  if (!isMobileViewport || !fromPath) return 'page-fade'

  const fromIndex = siblingPaths.indexOf(fromPath)
  const toIndex = siblingPaths.indexOf(toPath)
  if (fromIndex === -1 || toIndex === -1 || fromIndex === toIndex) return 'page-fade'

  return toIndex > fromIndex ? 'page-slide-left' : 'page-slide-right'
}

export interface UseAdminRouteTransitionOptions {
  getCurrentPath: () => string
  getSiblingPaths: () => readonly string[]
  isMobileViewport: () => boolean
}

export function useAdminRouteTransition({
  getCurrentPath,
  getSiblingPaths,
  isMobileViewport,
}: UseAdminRouteTransitionOptions): Readonly<Ref<AdminRouteTransitionName>> {
  const transition = ref<AdminRouteTransitionName>('page-fade')

  watch(
    getCurrentPath,
    (toPath, fromPath) => {
      transition.value = getAdminRouteTransition({
        fromPath,
        toPath,
        siblingPaths: getSiblingPaths(),
        isMobileViewport: isMobileViewport(),
      })
    },
    { immediate: true },
  )

  return readonly(transition)
}
