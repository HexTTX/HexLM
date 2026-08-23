/******************************************************************************
 *  File: frontend/src/components/TableStatusRow.test.ts
 *  Description: Frontend module for TableStatusRow test, with helpers and types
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
import TableStatusRow from './TableStatusRow.vue'

const TestIcon = markRaw(defineComponent({
  name: 'TestIcon',
  setup() {
    return () => h('svg', { 'data-testid': 'status-icon' })
  }
}))

describe('TableStatusRow', () => {
  it('renders loading branch with colspan and default padding', () => {
    const wrapper = mount(TableStatusRow, {
      props: {
        colSpan: 5,
        loading: true
      }
    })
    const cell = wrapper.get('td')

    expect(cell.attributes('colspan')).toBe('5')
    expect(cell.classes()).toContain('p-8')
    expect(wrapper.find('svg.animate-spin').exists()).toBe(true)
    expect(wrapper.text()).toContain('加载中...')
  })

  it('renders content branch with icon, title, message and slot', () => {
    const wrapper = mount(TableStatusRow, {
      props: {
        colSpan: 3,
        icon: TestIcon,
        title: '暂无记录',
        message: '当前筛选条件没有结果',
        padded: true
      },
      slots: {
        default: '<button>清空筛选</button>'
      }
    })
    const cell = wrapper.get('td')

    expect(cell.attributes('colspan')).toBe('3')
    expect(cell.classes()).toContain('p-16')
    expect(wrapper.find('[data-testid="status-icon"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('暂无记录')
    expect(wrapper.text()).toContain('当前筛选条件没有结果')
    expect(wrapper.text()).toContain('清空筛选')
    expect(wrapper.get('p').classes()).toContain('mb-6')
  })
})
