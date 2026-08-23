/******************************************************************************
 *  File: frontend/src/composables/useToast.test.ts
 *  Description: Frontend module for useToast test, with helpers and types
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

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useToast, type ToastType } from './useToast'

describe('useToast', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    const toast = useToast()
    toast.toasts.value.splice(0)
  })

  afterEach(() => {
    vi.runOnlyPendingTimers()
    vi.useRealTimers()
    const toast = useToast()
    toast.toasts.value.splice(0)
  })

  it('shows info toast by default and removes it manually', () => {
    const toast = useToast()

    toast.show('默认提示')

    expect(toast.toasts.value).toHaveLength(1)
    const firstToast = toast.toasts.value[0]
    expect(firstToast).toBeDefined()
    expect(firstToast).toMatchObject({
      message: '默认提示',
      type: 'info',
      duration: 2500
    })

    toast.remove(firstToast!.id)
    expect(toast.toasts.value).toEqual([])
  })

  it('supports semantic shortcut methods', () => {
    const toast = useToast()
    const shortcuts: Array<[ToastType, (message: string, duration?: number) => void]> = [
      ['info', toast.info],
      ['success', toast.success],
      ['enabled', toast.enabled],
      ['warning', toast.warning],
      ['error', toast.error],
      ['disabled', toast.disabled],
      ['paused', toast.paused],
      ['expired', toast.expired],
      ['deleted', toast.deleted],
      ['processing', toast.processing],
      ['rejected', toast.rejected],
      ['blue', toast.blue],
      ['gray', toast.gray]
    ]

    shortcuts.forEach(([type, fn]) => fn(`${type} message`, 1000))

    expect(toast.toasts.value.map(item => item.type)).toEqual(shortcuts.map(([type]) => type))
    expect(toast.toasts.value.every(item => item.duration === 1000)).toBe(true)
  })

  it('auto removes toast after duration', () => {
    const toast = useToast()

    toast.success('保存成功', 500)
    expect(toast.toasts.value).toHaveLength(1)

    vi.advanceTimersByTime(499)
    expect(toast.toasts.value).toHaveLength(1)

    vi.advanceTimersByTime(1)
    expect(toast.toasts.value).toHaveLength(0)
  })

  it('ignores removing missing toast id', () => {
    const toast = useToast()

    toast.error('失败', 1000)
    toast.remove(-1)

    expect(toast.toasts.value).toHaveLength(1)
  })
})
