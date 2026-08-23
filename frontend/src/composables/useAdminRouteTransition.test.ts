/******************************************************************************
 *  File: frontend/src/composables/useAdminRouteTransition.test.ts
 *  Description: Frontend module for useAdminRouteTransition test, with helpers and types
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

import { nextTick, ref } from 'vue'
import { describe, expect, it } from 'vitest'
import {
  getAdminRouteTransition,
  useAdminRouteTransition,
} from './useAdminRouteTransition'

const licensePaths = ['/license/users', '/license/cards', '/license/monitor']

describe('getAdminRouteTransition', () => {
  it.each([
    {
      name: 'fades on first entry without a previous path',
      input: {
        toPath: '/license/users',
        siblingPaths: licensePaths,
        isMobileViewport: true,
      },
      expected: 'page-fade',
    },
    {
      name: 'fades on desktop even for same-parent navigation',
      input: {
        fromPath: '/license/users',
        toPath: '/license/cards',
        siblingPaths: licensePaths,
        isMobileViewport: false,
      },
      expected: 'page-fade',
    },
    {
      name: 'slides left when moving forward through sibling paths',
      input: {
        fromPath: '/license/users',
        toPath: '/license/cards',
        siblingPaths: licensePaths,
        isMobileViewport: true,
      },
      expected: 'page-slide-left',
    },
    {
      name: 'slides right when moving backward through sibling paths',
      input: {
        fromPath: '/license/cards',
        toPath: '/license/users',
        siblingPaths: licensePaths,
        isMobileViewport: true,
      },
      expected: 'page-slide-right',
    },
    {
      name: 'fades when navigating across parent menus',
      input: {
        fromPath: '/license/users',
        toPath: '/settings/profile',
        siblingPaths: licensePaths,
        isMobileViewport: true,
      },
      expected: 'page-fade',
    },
    {
      name: 'fades when either path is not a sibling',
      input: {
        fromPath: '/license/missing',
        toPath: '/license/cards',
        siblingPaths: licensePaths,
        isMobileViewport: true,
      },
      expected: 'page-fade',
    },
    {
      name: 'fades when the path does not change',
      input: {
        fromPath: '/license/users',
        toPath: '/license/users',
        siblingPaths: licensePaths,
        isMobileViewport: true,
      },
      expected: 'page-fade',
    },
    {
      name: 'fades when navigating between a list and its detail route',
      input: {
        fromPath: '/market/payment',
        toPath: '/market/payment/add',
        siblingPaths: ['/market/payment'],
        isMobileViewport: true,
      },
      expected: 'page-fade',
    },
  ])('$name', ({ input, expected }) => {
    expect(getAdminRouteTransition(input)).toBe(expected)
  })
})

describe('useAdminRouteTransition', () => {
  it('starts with a fade and updates from the previous path to the current path', async () => {
    const currentPath = ref('/license/users')
    const isMobileViewport = ref(true)
    const transition = useAdminRouteTransition({
      getCurrentPath: () => currentPath.value,
      getSiblingPaths: () => licensePaths,
      isMobileViewport: () => isMobileViewport.value,
    })

    expect(transition.value).toBe('page-fade')

    currentPath.value = '/license/cards'
    await nextTick()
    expect(transition.value).toBe('page-slide-left')

    currentPath.value = '/license/users'
    await nextTick()
    expect(transition.value).toBe('page-slide-right')

    isMobileViewport.value = false
    currentPath.value = '/license/monitor'
    await nextTick()
    expect(transition.value).toBe('page-fade')
  })
})
