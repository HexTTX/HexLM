/******************************************************************************
 *  File: frontend/src/components/FilterTabs.test.ts
 *  Description: Frontend module for FilterTabs test, with helpers and types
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
import { mount } from '@vue/test-utils'
import { defineComponent, nextTick, ref } from 'vue'
import FilterTabs from './FilterTabs.vue'

const originalHTMLElementMetricDescriptors = {
  offsetWidth: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetWidth'),
  offsetHeight: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetHeight'),
  offsetLeft: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetLeft'),
}

const FilterTabsFixture = defineComponent({
  components: { FilterTabs },
  setup() {
    const activeFilter = ref('all')
    return { activeFilter }
  },
  template: `
    <FilterTabs
      v-model="activeFilter"
      :options="[
        { value: 'all', label: '全部' },
        { value: 'active', label: '正常' },
      ]"
      aria-label="筛选用户状态"
      test-id="user-status-filter-tabs"
      option-test-id-prefix="user-status-filter-chip"
    />
  `,
})

describe('FilterTabs', () => {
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

  it('renders shared tabs semantics, test IDs and one measured indicator', async () => {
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
      offsetLeft: { configurable: true, get() { return this.getAttribute('data-value') === 'active' ? 96 : 0 } },
    })

    const wrapper = mount(FilterTabsFixture)
    await nextTick()
    observerCallbacks.forEach(callback => callback([], {} as ResizeObserver))
    await nextTick()

    expect(wrapper.get('[data-testid="user-status-filter-tabs"]').attributes('aria-label')).toBe('筛选用户状态')
    expect(wrapper.get('[data-testid="user-status-filter-tabs"]').classes()).toContain('app-control-panel')
    expect(wrapper.findAll('[data-testid^="user-status-filter-chip-"]')).toHaveLength(2)
    expect(wrapper.findAll('.hexlm-tabs-indicator')).toHaveLength(1)
    expect(wrapper.get('[role="tab"][data-state="active"]').text()).toBe('全部')
    expect(wrapper.get('[role="tab"][data-state="active"]').classes()).toContain('hexlm-tabs-trigger')
    expect(wrapper.get('[role="tab"][data-state="active"]').classes()).toContain('text-xs')
    expect(wrapper.get('[role="tab"][data-state="active"]').classes()).not.toContain('text-sm')

    await wrapper.get('[data-testid="user-status-filter-chip-active"]').trigger('mousedown', { button: 0, ctrlKey: false })
    await nextTick()
    expect(wrapper.get('[role="tab"][data-state="active"]').text()).toBe('正常')
  })

  it('does not activate on a Ctrl-click that the Tabs primitive rejects', async () => {
    const wrapper = mount(FilterTabsFixture)
    const activeTrigger = wrapper.get('[data-testid="user-status-filter-chip-active"]')

    await activeTrigger.trigger('mousedown', { button: 0, ctrlKey: true })
    await activeTrigger.trigger('click', { button: 0, ctrlKey: true })
    await nextTick()

    expect(wrapper.get('[role="tab"][data-state="active"]').text()).toBe('全部')
  })

  it('disables every trigger when disabled is true', () => {
    const wrapper = mount(FilterTabs, {
      props: {
        modelValue: 'all',
        options: [{ value: 'all', label: '全部' }],
        ariaLabel: '筛选状态',
        disabled: true,
      },
    })

    expect(wrapper.get('[role="tab"]').attributes('disabled')).toBeDefined()
  })

  it('forwards compact trigger classes to every option', () => {
    const wrapper = mount(FilterTabs, {
      props: {
        modelValue: 'all',
        options: [
          { value: 'all', label: '全部' },
          { value: 'active', label: '正常' },
        ],
        ariaLabel: '筛选状态',
        triggerClass: 'px-2 py-0.5 text-[11px]',
      },
    })

    expect(wrapper.findAll('[role="tab"]')).toHaveLength(2)
    for (const trigger of wrapper.findAll('[role="tab"]')) {
      expect(trigger.classes()).toEqual(expect.arrayContaining([
        'px-2',
        'py-0.5',
        'text-[11px]',
      ]))
    }
  })
})
