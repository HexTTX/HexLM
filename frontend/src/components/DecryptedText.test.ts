/******************************************************************************
 *  File: frontend/src/components/DecryptedText.test.ts
 *  Description: Frontend module for DecryptedText test, with helpers and types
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

import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import { nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import DecryptedText from './DecryptedText.vue'

type RafCallback = FrameRequestCallback

let now = 1
let rafId = 0
let rafCallbacks = new Map<number, RafCallback>()
let dateNowSpy: MockInstance<() => number>
let requestAnimationFrameSpy: MockInstance<(callback: FrameRequestCallback) => number>
let cancelAnimationFrameSpy: MockInstance<(handle: number) => void>

function runNextFrame(time: number) {
  now = time
  const [id, callback] = Array.from(rafCallbacks.entries())[0] ?? []
  if (!id || !callback) return
  rafCallbacks.delete(id)
  callback(time)
}

async function flushFrame(time: number) {
  runNextFrame(time)
  await nextTick()
}

describe('DecryptedText', () => {
  beforeEach(() => {
    now = 1
    rafId = 0
    rafCallbacks = new Map()
    dateNowSpy = vi.spyOn(Date, 'now').mockImplementation(() => now)
    requestAnimationFrameSpy = vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback) => {
      rafId += 1
      rafCallbacks.set(rafId, callback)
      return rafId
    })
    cancelAnimationFrameSpy = vi.spyOn(window, 'cancelAnimationFrame').mockImplementation((id) => {
      rafCallbacks.delete(id)
    })
  })

  afterEach(() => {
    dateNowSpy.mockRestore()
    requestAnimationFrameSpy.mockRestore()
    cancelAnimationFrameSpy.mockRestore()
  })

  it('renders deterministic random text when encrypted', async () => {
    const wrapper = mount(DecryptedText, {
      props: {
        text: 'Secret',
        encrypted: true,
        charset: 'X'
      }
    })
    await nextTick()

    expect(wrapper.text()).toBe('XXXXXX')
    expect(requestAnimationFrameSpy).toHaveBeenCalled()
  })

  it('renders empty text without scheduling animation frame', () => {
    const wrapper = mount(DecryptedText, {
      props: {
        text: '',
        encrypted: true
      }
    })

    expect(wrapper.text()).toBe('')
    expect(requestAnimationFrameSpy).not.toHaveBeenCalled()
  })

  it('decrypts to original text after duration', async () => {
    const wrapper = mount(DecryptedText, {
      props: {
        text: 'Hex',
        encrypted: false,
        duration: 100,
        charset: 'X'
      }
    })

    expect(wrapper.text()).toBe('XXX')

    await flushFrame(51)
    expect(wrapper.text()).toMatch(/^H/)

    await flushFrame(101)
    expect(wrapper.text()).toBe('Hex')
  })

  it('encrypts when encrypted switches to true', async () => {
    const wrapper = mount(DecryptedText, {
      props: {
        text: 'Hex',
        encrypted: false,
        duration: 100,
        charset: 'X'
      }
    })
    await flushFrame(101)
    expect(wrapper.text()).toBe('Hex')

    await wrapper.setProps({ encrypted: true })

    expect(cancelAnimationFrameSpy).toHaveBeenCalled()
    await flushFrame(201)

    expect(wrapper.text()).toBe('XXX')
  })

  it('refreshes display text when text changes', async () => {
    const encryptedWrapper = mount(DecryptedText, {
      props: {
        text: 'One',
        encrypted: true,
        charset: 'X'
      }
    })

    await encryptedWrapper.setProps({ text: 'Four' })

    expect(encryptedWrapper.text()).toBe('XXXX')
    encryptedWrapper.unmount()
    rafCallbacks.clear()
    now = 1

    const decryptedWrapper = mount(DecryptedText, {
      props: {
        text: 'One',
        encrypted: false,
        duration: 100,
        charset: 'X'
      }
    })
    await flushFrame(101)

    await decryptedWrapper.setProps({ text: 'Two' })
    await flushFrame(201)

    expect(decryptedWrapper.text()).toBe('Two')
  })

  it('cancels pending animation frame when unmounted', () => {
    const wrapper = mount(DecryptedText, {
      props: {
        text: 'Hex',
        encrypted: false,
        duration: 100,
        charset: 'X'
      }
    })

    wrapper.unmount()

    expect(cancelAnimationFrameSpy).toHaveBeenCalled()
    expect(cancelAnimationFrameSpy).toHaveBeenCalledWith(2)
  })
})
