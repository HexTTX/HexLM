/******************************************************************************
 *  File: frontend/src/components/ui/slider/Slider.test.ts
 *  Description: Frontend module for Slider test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-01
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import Slider from './Slider.vue'

describe('Slider', () => {
  beforeEach(() => {
    vi.stubGlobal('ResizeObserver', class {
      observe() {}
      unobserve() {}
      disconnect() {}
    })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('renders an accessible slider with the configured value', () => {
    const wrapper = mount(Slider, {
      props: {
        modelValue: 0.8,
        min: 0.6,
        max: 1,
        step: 0.01,
        ariaLabel: '面板透明度',
      },
    })

    const thumb = wrapper.get('[role="slider"]')
    expect(thumb.attributes('aria-label')).toBe('面板透明度')
    expect(thumb.attributes('aria-valuemin')).toBe('0.6')
    expect(thumb.attributes('aria-valuemax')).toBe('1')
    expect(thumb.attributes('data-value')).toBe('0.8')
  })
})
