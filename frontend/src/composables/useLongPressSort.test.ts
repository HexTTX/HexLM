/******************************************************************************
 *  File: frontend/src/composables/useLongPressSort.test.ts
 *  Description: Frontend module for useLongPressSort test, with helpers and types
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
import { useLongPressSort, type UseLongPressSortOptions } from './useLongPressSort'

function mountLongPressSort(options: UseLongPressSortOptions) {
  const exposed: ReturnType<typeof useLongPressSort> = {} as ReturnType<typeof useLongPressSort>
  const wrapper = mount(defineComponent({
    setup(_, { expose }) {
      const result = useLongPressSort(options)
      Object.assign(exposed, result)
      expose(result)
      return () => null
    }
  }))

  return { wrapper, result: exposed }
}

function mouseEvent(x: number, y: number): MouseEvent {
  return new MouseEvent('mousemove', { clientX: x, clientY: y })
}

function touchEvent(touches: Array<{ clientX: number; clientY: number }>, changedTouches = touches): TouchEvent {
  return {
    touches,
    changedTouches
  } as unknown as TouchEvent
}

function callHandler(result: ReturnType<typeof useLongPressSort>, name: string, event: MouseEvent | TouchEvent) {
  const handler = result.handlers[name]
  expect(handler).toBeDefined()
  handler!(event)
}

describe('useLongPressSort', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.runOnlyPendingTimers()
    vi.useRealTimers()
  })

  it('triggers after default mouse long press delay', () => {
    const onTrigger = vi.fn()
    const { result, wrapper } = mountLongPressSort({ onTrigger })

    callHandler(result, 'mousedown', mouseEvent(10, 10))
    vi.advanceTimersByTime(599)
    expect(onTrigger).not.toHaveBeenCalled()

    vi.advanceTimersByTime(1)
    expect(onTrigger).toHaveBeenCalledTimes(1)

    wrapper.unmount()
  })

  it('cancels when mouse is released before delay', () => {
    const onTrigger = vi.fn()
    const { result, wrapper } = mountLongPressSort({ delay: 300, onTrigger })

    callHandler(result, 'mousedown', mouseEvent(10, 10))
    callHandler(result, 'mouseup', mouseEvent(10, 10))
    vi.advanceTimersByTime(300)

    expect(onTrigger).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('keeps timer when mouse moves within threshold and cancels beyond threshold', () => {
    const onTrigger = vi.fn()
    const { result, wrapper } = mountLongPressSort({
      delay: 300,
      distanceThreshold: 5,
      onTrigger
    })

    callHandler(result, 'mousedown', mouseEvent(10, 10))
    callHandler(result, 'mousemove', mouseEvent(13, 14))
    vi.advanceTimersByTime(300)
    expect(onTrigger).toHaveBeenCalledTimes(1)

    callHandler(result, 'mousedown', mouseEvent(10, 10))
    callHandler(result, 'mousemove', mouseEvent(20, 20))
    vi.advanceTimersByTime(300)
    expect(onTrigger).toHaveBeenCalledTimes(1)

    wrapper.unmount()
  })

  it('uses touch changedTouches fallback when touches is empty', () => {
    const onTrigger = vi.fn()
    const { result, wrapper } = mountLongPressSort({
      delay: 200,
      distanceThreshold: 3,
      onTrigger
    })

    callHandler(result, 'touchstart', touchEvent([], [{ clientX: 20, clientY: 20 }]))
    callHandler(result, 'touchmove', touchEvent([], [{ clientX: 22, clientY: 22 }]))
    vi.advanceTimersByTime(200)

    expect(onTrigger).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('cancels on pointer cancel and touch cancel', () => {
    const onTrigger = vi.fn()
    const { result, wrapper } = mountLongPressSort({ delay: 200, onTrigger })

    callHandler(result, 'mousedown', mouseEvent(10, 10))
    callHandler(result, 'pointercancel', mouseEvent(10, 10))
    vi.advanceTimersByTime(200)
    expect(onTrigger).not.toHaveBeenCalled()

    callHandler(result, 'touchstart', touchEvent([{ clientX: 10, clientY: 10 }]))
    callHandler(result, 'touchcancel', touchEvent([{ clientX: 10, clientY: 10 }]))
    vi.advanceTimersByTime(200)
    expect(onTrigger).not.toHaveBeenCalled()

    wrapper.unmount()
  })

  it('clears pending timer when component unmounts', () => {
    const onTrigger = vi.fn()
    const { result, wrapper } = mountLongPressSort({ delay: 200, onTrigger })

    callHandler(result, 'mousedown', mouseEvent(10, 10))
    wrapper.unmount()
    vi.advanceTimersByTime(200)

    expect(onTrigger).not.toHaveBeenCalled()
  })

  it('manual cancel clears pending timer', () => {
    const onTrigger = vi.fn()
    const { result, wrapper } = mountLongPressSort({ delay: 200, onTrigger })

    callHandler(result, 'mousedown', mouseEvent(10, 10))
    result.cancel()
    vi.advanceTimersByTime(200)

    expect(onTrigger).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})
