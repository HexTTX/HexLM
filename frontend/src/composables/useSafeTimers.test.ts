/******************************************************************************
 *  File: frontend/src/composables/useSafeTimers.test.ts
 *  Description: Frontend module for useSafeTimers test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { useSafeTimers } from './useSafeTimers'

function mountSafeTimers() {
  const exposed: ReturnType<typeof useSafeTimers> = {} as ReturnType<typeof useSafeTimers>
  const wrapper = mount(defineComponent({
    setup(_, { expose }) {
      const result = useSafeTimers()
      Object.assign(exposed, result)
      expose(result)
      return () => null
    }
  }))

  return { wrapper, timers: exposed }
}

describe('useSafeTimers', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
  })

  it('runs safe timeout once and removes it from the active timer set', () => {
    const { wrapper, timers } = mountSafeTimers()
    const callback = vi.fn()

    timers.setSafeTimeout(callback, 200)
    expect(vi.getTimerCount()).toBe(1)

    vi.advanceTimersByTime(200)

    expect(callback).toHaveBeenCalledTimes(1)
    expect(vi.getTimerCount()).toBe(0)
    wrapper.unmount()
  })

  it('clears a single timeout manually', () => {
    const { wrapper, timers } = mountSafeTimers()
    const callback = vi.fn()

    const handle = timers.setSafeTimeout(callback, 200)
    timers.clearSafeTimeout(handle)
    vi.advanceTimersByTime(200)

    expect(callback).not.toHaveBeenCalled()
    expect(vi.getTimerCount()).toBe(0)
    wrapper.unmount()
  })

  it('clears interval when component unmounts', () => {
    const { wrapper, timers } = mountSafeTimers()
    const callback = vi.fn()

    timers.setSafeInterval(callback, 100)
    vi.advanceTimersByTime(250)
    expect(callback).toHaveBeenCalledTimes(2)

    wrapper.unmount()
    vi.advanceTimersByTime(250)

    expect(callback).toHaveBeenCalledTimes(2)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('clears all registered timers together', () => {
    const { wrapper, timers } = mountSafeTimers()
    const timeoutCallback = vi.fn()
    const intervalCallback = vi.fn()

    timers.setSafeTimeout(timeoutCallback, 200)
    timers.setSafeInterval(intervalCallback, 100)
    timers.clearAllTimers()
    vi.advanceTimersByTime(250)

    expect(timeoutCallback).not.toHaveBeenCalled()
    expect(intervalCallback).not.toHaveBeenCalled()
    expect(vi.getTimerCount()).toBe(0)
    wrapper.unmount()
  })
})
