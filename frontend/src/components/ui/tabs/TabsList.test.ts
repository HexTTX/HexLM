/******************************************************************************
 *  File: frontend/src/components/ui/tabs/TabsList.test.ts
 *  Description: Frontend module for TabsList test, with helpers and types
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

import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, nextTick, ref } from 'vue'
import { Tabs, TabsList, TabsTrigger } from './index'

const originalHTMLElementMetricDescriptors = {
  offsetWidth: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetWidth'),
  offsetHeight: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetHeight'),
  offsetLeft: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetLeft'),
}

const TabsFixture = defineComponent({
  components: { Tabs, TabsList, TabsTrigger },
  setup() {
    const activeTab = ref('users')
    return { activeTab }
  },
  template: `
    <Tabs v-model="activeTab">
      <TabsList>
        <TabsTrigger value="users">用户档案</TabsTrigger>
        <TabsTrigger value="cards">卡密管理</TabsTrigger>
      </TabsList>
    </Tabs>
  `,
})

describe('TabsList', () => {
  afterEach(() => {
    for (const [property, descriptor] of Object.entries(originalHTMLElementMetricDescriptors)) {
      if (descriptor) {
        Object.defineProperty(HTMLElement.prototype, property, descriptor)
      } else {
        Reflect.deleteProperty(HTMLElement.prototype, property)
      }
    }
    vi.unstubAllGlobals()
  })

  it('renders one measured active indicator and marks the active trigger', async () => {
    const observerCallbacks: ResizeObserverCallback[] = []
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) {
        observerCallbacks.push(callback)
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    })

    Object.defineProperties(HTMLElement.prototype, {
      offsetWidth: { configurable: true, get() { return 96 } },
      offsetHeight: { configurable: true, get() { return 32 } },
      offsetLeft: { configurable: true, get() { return this.getAttribute('data-value') === 'cards' ? 96 : 0 } },
    })

    const wrapper = mount(TabsFixture)
    await nextTick()
    observerCallbacks.forEach(callback => callback([], {} as ResizeObserver))
    await nextTick()
    await flushPromises()

    expect(wrapper.findAll('.hexlm-tabs-indicator')).toHaveLength(1)
    expect(wrapper.get('.hexlm-tabs-indicator').attributes('aria-hidden')).toBe('true')
    expect(wrapper.get('[role="tab"][data-state="active"]').classes()).toContain('hexlm-tabs-trigger')
  })
})
