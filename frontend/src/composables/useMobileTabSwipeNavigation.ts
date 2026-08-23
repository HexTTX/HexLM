/******************************************************************************
 *  File: frontend/src/composables/useMobileTabSwipeNavigation.ts
 *  Description: Frontend module for useMobileTabSwipeNavigation, exporting AdjacentMobileTabPathOptions, MobileTabSwipeNavigationOptions, getAdjacentMobileTabPath
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

const minimumSwipeDistance = 72

const protectedOriginSelector = [
  'input',
  'textarea',
  'select',
  'button',
  'a',
  'dialog',
  '[role="button"]',
  '[role="dialog"]',
  '[contenteditable]:not([contenteditable="false"])',
].join(', ')

export interface AdjacentMobileTabPathOptions {
  tabPaths: readonly string[]
  activePath: string
  deltaX: number
  deltaY: number
  isMobileViewport: boolean
  isOriginProtected: boolean
}

export interface MobileTabSwipeNavigationOptions {
  getTabPaths: () => readonly string[]
  getActivePath: () => string
  isMobileViewport: () => boolean
  navigate: (path: string) => void
}

interface TouchStartPoint {
  x: number
  y: number
}

export function getAdjacentMobileTabPath({
  tabPaths,
  activePath,
  deltaX,
  deltaY,
  isMobileViewport,
  isOriginProtected,
}: AdjacentMobileTabPathOptions): string | undefined {
  if (
    !isMobileViewport ||
    isOriginProtected ||
    Math.abs(deltaX) < minimumSwipeDistance ||
    Math.abs(deltaX) <= Math.abs(deltaY)
  ) {
    return undefined
  }

  const activeIndex = tabPaths.indexOf(activePath)
  if (activeIndex === -1) return undefined

  return deltaX < 0 ? tabPaths[activeIndex + 1] : tabPaths[activeIndex - 1]
}

export function isMobileTabSwipeOriginProtected(target: EventTarget | null, routeStage: HTMLElement): boolean {
  let current = target instanceof Element ? target : null

  while (current && current !== routeStage) {
    if (current.matches(protectedOriginSelector) || (current instanceof HTMLElement && current.isContentEditable)) {
      return true
    }

    const overflowX = getComputedStyle(current).overflowX
    if ((overflowX === 'auto' || overflowX === 'scroll' || overflowX === 'overlay') && current.scrollWidth > current.clientWidth) {
      return true
    }

    current = current.parentElement
  }

  return false
}

export function useMobileTabSwipeNavigation({
  getTabPaths,
  getActivePath,
  isMobileViewport,
  navigate,
}: MobileTabSwipeNavigationOptions) {
  let startPoint: TouchStartPoint | undefined

  const clearStartPoint = () => {
    startPoint = undefined
  }

  const onTouchStart = (event: TouchEvent) => {
    const touch = event.touches.length === 1 ? event.touches[0] : undefined
    const routeStage = event.currentTarget instanceof HTMLElement ? event.currentTarget : undefined
    if (!touch || !routeStage || !isMobileViewport() || isMobileTabSwipeOriginProtected(event.target, routeStage)) {
      clearStartPoint()
      return
    }

    startPoint = { x: touch.clientX, y: touch.clientY }
  }

  const onTouchEnd = (event: TouchEvent) => {
    const touch = event.changedTouches.length === 1 ? event.changedTouches[0] : undefined
    const currentStartPoint = startPoint
    clearStartPoint()

    if (!touch || !currentStartPoint || event.touches.length !== 0) return

    const targetPath = getAdjacentMobileTabPath({
      tabPaths: getTabPaths(),
      activePath: getActivePath(),
      deltaX: touch.clientX - currentStartPoint.x,
      deltaY: touch.clientY - currentStartPoint.y,
      isMobileViewport: isMobileViewport(),
      isOriginProtected: false,
    })
    if (targetPath) navigate(targetPath)
  }

  return { onTouchStart, onTouchEnd, onTouchCancel: clearStartPoint }
}
