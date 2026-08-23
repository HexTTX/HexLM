/******************************************************************************
 *  File: frontend/src/composables/useConfirm.test.ts
 *  Description: Frontend module for useConfirm test, with helpers and types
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

import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { useConfirm } from './useConfirm'

describe('useConfirm', () => {
  beforeEach(() => {
    const confirm = useConfirm()
    confirm.handleCancel()
  })

  afterEach(() => {
    const confirm = useConfirm()
    confirm.handleCancel()
  })

  it('opens with default options and resolves false on cancel', async () => {
    const confirm = useConfirm()

    const result = confirm.confirm({
      title: '删除确认',
      message: '确认删除这条记录？'
    })

    expect(confirm.isOpen.value).toBe(true)
    expect(confirm.options.value).toEqual({
      title: '删除确认',
      message: '确认删除这条记录？',
      confirmText: '确定',
      cancelText: '取消',
      type: 'info'
    })

    confirm.handleCancel()

    await expect(result).resolves.toBe(false)
    expect(confirm.isOpen.value).toBe(false)
  })

  it('overrides default options', () => {
    const confirm = useConfirm()

    void confirm.confirm({
      title: '危险操作',
      message: '确认继续？',
      confirmText: '删除',
      cancelText: '返回',
      type: 'danger'
    })

    expect(confirm.options.value).toEqual({
      title: '危险操作',
      message: '确认继续？',
      confirmText: '删除',
      cancelText: '返回',
      type: 'danger'
    })
  })

  it('resolves true and closes when confirmed', async () => {
    const confirm = useConfirm()

    const result = confirm.confirm({
      title: '保存',
      message: '确认保存？'
    })

    confirm.handleConfirm()

    await expect(result).resolves.toBe(true)
    expect(confirm.isOpen.value).toBe(false)
  })

  it('resolves false and closes when canceled', async () => {
    const confirm = useConfirm()

    const result = confirm.confirm({
      title: '退出',
      message: '确认退出？'
    })

    confirm.handleCancel()

    await expect(result).resolves.toBe(false)
    expect(confirm.isOpen.value).toBe(false)
  })

  it('uses the latest resolver when confirm is called repeatedly', async () => {
    const confirm = useConfirm()
    let firstSettled = false

    void confirm.confirm({
      title: '第一次',
      message: '第一次确认？'
    }).then(() => {
      firstSettled = true
    })
    const second = confirm.confirm({
      title: '第二次',
      message: '第二次确认？'
    })

    expect(confirm.options.value.title).toBe('第二次')

    confirm.handleConfirm()

    await expect(second).resolves.toBe(true)
    await Promise.resolve()

    expect(firstSettled).toBe(false)
    expect(confirm.isOpen.value).toBe(false)
  })
})
