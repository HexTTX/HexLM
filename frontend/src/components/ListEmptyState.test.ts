/******************************************************************************
 *  File: frontend/src/components/ListEmptyState.test.ts
 *  Description: Frontend module for ListEmptyState test, with helpers and types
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

import { defineComponent, h, markRaw } from 'vue'
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ListEmptyState from './ListEmptyState.vue'

const TestIcon = markRaw(defineComponent({
  name: 'TestIcon',
  setup() {
    return () => h('svg', { 'data-testid': 'empty-icon' })
  }
}))

describe('ListEmptyState', () => {
  it('renders icon and message with default spacing', () => {
    const wrapper = mount(ListEmptyState, {
      props: {
        icon: TestIcon,
        message: '暂无数据'
      }
    })

    expect(wrapper.find('[data-testid="empty-icon"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('暂无数据')
    expect(wrapper.classes()).toContain('py-16')
    expect(wrapper.classes()).not.toContain('py-12')
  })

  it('renders compact spacing and default slot', () => {
    const wrapper = mount(ListEmptyState, {
      props: {
        icon: TestIcon,
        message: '暂无搜索结果',
        compact: true
      },
      slots: {
        default: '<button>清空筛选</button>'
      }
    })

    expect(wrapper.classes()).toContain('py-12')
    expect(wrapper.classes()).not.toContain('py-16')
    expect(wrapper.text()).toContain('清空筛选')
    expect(wrapper.find('.mt-4').exists()).toBe(true)
  })

  it('keeps long messages within the state container', () => {
    const wrapper = mount(ListEmptyState, {
      props: {
        icon: TestIcon,
        message: '这是一个很长的空状态说明，用于确认文本会在容器内换行而不是撑开页面布局'
      }
    })

    expect(wrapper.classes()).toContain('min-w-0')
    expect(wrapper.get('p').classes()).toContain('break-words')
    expect(wrapper.get('p').classes()).toContain('mx-auto')
  })
})
