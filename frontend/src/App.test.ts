/******************************************************************************
 *  File: frontend/src/App.test.ts
 *  Description: Frontend module for App test, with helpers and types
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

import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import App from './App.vue'
import { useConfirm } from '@/composables/useConfirm'
import { useToast } from '@/composables/useToast'

vi.mock('@/components/ui/toast/Toast.vue', () => ({
  __esModule: true,
  __isTeleport: false,
  __isKeepAlive: false,
  default: {
    template: '<div data-testid="toast-layer">toast layer</div>'
  }
}))

const routeState = vi.hoisted(() => ({ meta: {} as Record<string, unknown> }))

vi.mock('vue-router', () => ({
  useRoute: () => routeState,
}))

vi.mock('@/components/BackendDownBanner.vue', () => ({
  __esModule: true,
  __isTeleport: false,
  __isKeepAlive: false,
  default: {
    template: '<div data-testid="backend-banner">backend banner</div>'
  }
}))
vi.mock('@/components/ui/confirm/ConfirmDialog.vue', () => ({
  __esModule: true,
  __isTeleport: false,
  __isKeepAlive: false,
  default: {
    template: '<div data-testid="confirm-layer">confirm layer</div>'
  }
}))

function mountApp() {
  return mount(App, {
    global: {
      stubs: {
        RouterView: { template: '<main />' }
      }
    }
  })
}

describe('App', () => {
  afterEach(() => {
    const toast = useToast()
    toast.toasts.value.splice(0)
    useConfirm().handleCancel()
  })

  it('keeps the console backend banner off buyer pages', async () => {
    routeState.meta = {}
    const adminPage = mountApp()
    await flushPromises()
    expect(adminPage.find('[data-testid="backend-banner"]').exists()).toBe(true)

    routeState.meta = { public: true, buyer: true }
    const buyer = mountApp()
    await flushPromises()
    expect(buyer.find('[data-testid="backend-banner"]').exists()).toBe(false)
    routeState.meta = {}
  })

  it('does not mount global overlays during initial render', async () => {
    const wrapper = mountApp()
    await flushPromises()

    expect(wrapper.find('[data-testid="toast-layer"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="confirm-layer"]').exists()).toBe(false)
  })

  it('mounts the toast overlay only when a toast exists', async () => {
    const toast = useToast()

    toast.success('保存成功', 10000)
    const wrapper = mountApp()
    await flushPromises()

    expect(wrapper.html()).toContain('toast-layer')
    expect(wrapper.find('[data-testid="confirm-layer"]').exists()).toBe(false)
  })

  it('mounts the confirm overlay only while confirm is open', async () => {
    const confirm = useConfirm()

    const result = confirm.confirm({
      title: '确认操作',
      message: '是否继续'
    })
    const wrapper = mountApp()
    await flushPromises()

    expect(wrapper.html()).toContain('confirm-layer')

    confirm.handleCancel()
    await expect(result).resolves.toBe(false)
    await nextTick()

    expect(wrapper.find('[data-testid="confirm-layer"]').exists()).toBe(false)
  })
})
