/******************************************************************************
 *  File: frontend/src/composables/useMobileTabSwipeNavigation.test.ts
 *  Description: Frontend module for useMobileTabSwipeNavigation test, with helpers and types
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

import { describe, expect, it } from 'vitest'
import {
  getAdjacentMobileTabPath,
  isMobileTabSwipeOriginProtected,
  useMobileTabSwipeNavigation,
} from './useMobileTabSwipeNavigation'

describe('getAdjacentMobileTabPath', () => {
  const tabPaths = ['/license/users', '/license/cards', '/license/compensations']

  it('selects the next tab after an eligible left swipe on a phone', () => {
    expect(getAdjacentMobileTabPath({
      tabPaths,
      activePath: '/license/cards',
      deltaX: -72,
      deltaY: 12,
      isMobileViewport: true,
      isOriginProtected: false,
    })).toBe('/license/compensations')
  })

  it('selects the previous tab after an eligible right swipe on a phone', () => {
    expect(getAdjacentMobileTabPath({
      tabPaths,
      activePath: '/license/cards',
      deltaX: 72,
      deltaY: 12,
      isMobileViewport: true,
      isOriginProtected: false,
    })).toBe('/license/users')
  })

  it.each([
    { deltaX: -71, deltaY: 0, isMobileViewport: true, isOriginProtected: false },
    { deltaX: -90, deltaY: 90, isMobileViewport: true, isOriginProtected: false },
    { deltaX: -90, deltaY: 12, isMobileViewport: false, isOriginProtected: false },
    { deltaX: -90, deltaY: 12, isMobileViewport: true, isOriginProtected: true },
  ])('does not select a tab for an ineligible gesture %#', ({ deltaX, deltaY, isMobileViewport, isOriginProtected }) => {
    expect(getAdjacentMobileTabPath({
      tabPaths,
      activePath: '/license/cards',
      deltaX,
      deltaY,
      isMobileViewport,
      isOriginProtected,
    })).toBeUndefined()
  })

  it('does not loop from the first or last tab', () => {
    expect(getAdjacentMobileTabPath({
      tabPaths,
      activePath: '/license/users',
      deltaX: 90,
      deltaY: 0,
      isMobileViewport: true,
      isOriginProtected: false,
    })).toBeUndefined()

    expect(getAdjacentMobileTabPath({
      tabPaths,
      activePath: '/license/compensations',
      deltaX: -90,
      deltaY: 0,
      isMobileViewport: true,
      isOriginProtected: false,
    })).toBeUndefined()
  })
})

describe('isMobileTabSwipeOriginProtected', () => {
  it('protects a form control inside the route stage', () => {
    const stage = document.createElement('div')
    const input = document.createElement('input')
    stage.append(input)

    expect(isMobileTabSwipeOriginProtected(input, stage)).toBe(true)
  })

  it('protects native dialog content inside the route stage', () => {
    const stage = document.createElement('div')
    const dialog = document.createElement('dialog')
    const content = document.createElement('p')
    dialog.append(content)
    stage.append(dialog)

    expect(isMobileTabSwipeOriginProtected(content, stage)).toBe(true)
  })

  it('protects an actually horizontally scrollable ancestor inside the route stage', () => {
    const stage = document.createElement('div')
    const scroller = document.createElement('div')
    const content = document.createElement('span')
    scroller.style.overflowX = 'auto'
    Object.defineProperties(scroller, {
      clientWidth: { value: 120 },
      scrollWidth: { value: 240 },
    })
    scroller.append(content)
    stage.append(scroller)

    expect(isMobileTabSwipeOriginProtected(content, stage)).toBe(true)
  })
})

type TouchPoint = Pick<Touch, 'clientX' | 'clientY'>

function createTouchEvent({
  target,
  currentTarget,
  touches,
  changedTouches,
  onPreventDefault,
}: {
  target: EventTarget
  currentTarget: EventTarget
  touches: TouchPoint[]
  changedTouches: TouchPoint[]
  onPreventDefault: () => void
}): TouchEvent {
  return {
    target,
    currentTarget,
    touches,
    changedTouches,
    preventDefault: onPreventDefault,
  } as unknown as TouchEvent
}

describe('useMobileTabSwipeNavigation', () => {
  const tabPaths = ['/license/users', '/license/cards', '/license/compensations']

  it('navigates to the adjacent tab after an eligible touch gesture without preventing defaults', () => {
    const stage = document.createElement('div')
    const content = document.createElement('article')
    const navigatedPaths: string[] = []
    let preventDefaultCalls = 0
    stage.append(content)
    const swipeNavigation = useMobileTabSwipeNavigation({
      getTabPaths: () => tabPaths,
      getActivePath: () => '/license/cards',
      isMobileViewport: () => true,
      navigate: path => navigatedPaths.push(path),
    })

    swipeNavigation.onTouchStart(createTouchEvent({
      target: content,
      currentTarget: stage,
      touches: [{ clientX: 200, clientY: 80 }],
      changedTouches: [],
      onPreventDefault: () => { preventDefaultCalls += 1 },
    }))
    swipeNavigation.onTouchEnd(createTouchEvent({
      target: content,
      currentTarget: stage,
      touches: [],
      changedTouches: [{ clientX: 100, clientY: 92 }],
      onPreventDefault: () => { preventDefaultCalls += 1 },
    }))

    expect(navigatedPaths).toEqual(['/license/compensations'])
    expect(preventDefaultCalls).toBe(0)
  })

  it('does not navigate after a cancelled touch or a protected touch origin', () => {
    const stage = document.createElement('div')
    const content = document.createElement('article')
    const input = document.createElement('input')
    const navigatedPaths: string[] = []
    stage.append(content, input)
    const swipeNavigation = useMobileTabSwipeNavigation({
      getTabPaths: () => tabPaths,
      getActivePath: () => '/license/cards',
      isMobileViewport: () => true,
      navigate: path => navigatedPaths.push(path),
    })

    swipeNavigation.onTouchStart(createTouchEvent({
      target: content,
      currentTarget: stage,
      touches: [{ clientX: 200, clientY: 80 }],
      changedTouches: [],
      onPreventDefault: () => undefined,
    }))
    swipeNavigation.onTouchCancel()
    swipeNavigation.onTouchEnd(createTouchEvent({
      target: content,
      currentTarget: stage,
      touches: [],
      changedTouches: [{ clientX: 100, clientY: 80 }],
      onPreventDefault: () => undefined,
    }))

    swipeNavigation.onTouchStart(createTouchEvent({
      target: input,
      currentTarget: stage,
      touches: [{ clientX: 200, clientY: 80 }],
      changedTouches: [],
      onPreventDefault: () => undefined,
    }))
    swipeNavigation.onTouchEnd(createTouchEvent({
      target: input,
      currentTarget: stage,
      touches: [],
      changedTouches: [{ clientX: 100, clientY: 80 }],
      onPreventDefault: () => undefined,
    }))

    expect(navigatedPaths).toEqual([])
  })
})
