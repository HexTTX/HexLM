/******************************************************************************
 *  File: frontend/src/components/ListErrorState.test.ts
 *  Description: Frontend module for ListErrorState test, with helpers and types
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
import ListErrorState from './ListErrorState.vue'

const TestIcon = markRaw(defineComponent({
  name: 'TestIcon',
  setup() {
    return () => h('svg', { 'data-testid': 'error-icon' })
  }
}))

describe('ListErrorState', () => {
  it('renders default action label and emits retry', async () => {
    const wrapper = mount(ListErrorState, {
      props: {
        title: '加载失败',
        message: '请稍后重试',
        icon: TestIcon
      }
    })

    expect(wrapper.text()).toContain('加载失败')
    expect(wrapper.text()).toContain('请稍后重试')
    expect(wrapper.text()).toContain('重新加载')

    await wrapper.get('button').trigger('click')

    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('renders custom action label and custom icon', () => {
    const wrapper = mount(ListErrorState, {
      props: {
        title: '同步失败',
        message: '网络异常',
        actionLabel: '重试同步',
        icon: TestIcon
      }
    })

    expect(wrapper.text()).toContain('重试同步')
    expect(wrapper.find('[data-testid="error-icon"]').exists()).toBe(true)
  })

  it('renders embedded style branch', () => {
    const wrapper = mount(ListErrorState, {
      props: {
        title: '加载失败',
        message: '请稍后重试',
        icon: TestIcon,
        embedded: true
      }
    })

    expect(wrapper.classes()).toContain('rounded-lg')
    expect(wrapper.classes()).toContain('bg-amber-500/5')
    expect(wrapper.find('.text-xs').exists()).toBe(true)
    expect(wrapper.get('button').classes()).toContain('h-8')
  })

  it('wraps long error messages without expanding the container', () => {
    const wrapper = mount(ListErrorState, {
      props: {
        title: '加载失败',
        message: '这是一段很长的错误信息，用来确认错误说明会自动换行并保持在当前卡片或内嵌容器宽度内',
        icon: TestIcon
      }
    })

    expect(wrapper.get('[data-state-message]').classes()).toContain('break-words')
    expect(wrapper.get('[data-state-message]').classes()).toContain('max-w-full')
  })
})
