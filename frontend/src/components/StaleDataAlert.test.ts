/******************************************************************************
 *  File: frontend/src/components/StaleDataAlert.test.ts
 *  Description: Frontend module for StaleDataAlert test, with helpers and types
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

import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import StaleDataAlert from './StaleDataAlert.vue'

describe('StaleDataAlert', () => {
  it('renders single message with default action label and emits retry', async () => {
    const wrapper = mount(StaleDataAlert, {
      props: {
        title: '数据可能已过期',
        message: '请刷新后继续操作'
      }
    })

    expect(wrapper.text()).toContain('数据可能已过期')
    expect(wrapper.text()).toContain('请刷新后继续操作')
    expect(wrapper.text()).toContain('重试')

    await wrapper.get('button').trigger('click')

    expect(wrapper.emitted('retry')).toHaveLength(1)
  })

  it('renders item list and custom action label', () => {
    const wrapper = mount(StaleDataAlert, {
      props: {
        actionLabel: '重新同步',
        items: [
          { key: 'orders', title: '订单数据过期', message: '订单列表需要刷新' },
          { title: '库存数据过期', message: '库存统计需要刷新' }
        ]
      }
    })

    expect(wrapper.text()).toContain('订单数据过期')
    expect(wrapper.text()).toContain('订单列表需要刷新')
    expect(wrapper.text()).toContain('库存数据过期')
    expect(wrapper.text()).toContain('库存统计需要刷新')
    expect(wrapper.text()).toContain('重新同步')
  })

  it('renders disabled and embedded style branch', async () => {
    const wrapper = mount(StaleDataAlert, {
      props: {
        title: '数据已失效',
        message: '刷新处理中',
        disabled: true,
        embedded: true
      }
    })

    expect(wrapper.classes()).toContain('rounded-lg')
    expect(wrapper.classes()).toContain('bg-amber-500/5')
    expect(wrapper.get('button').attributes('disabled')).toBeDefined()

    await wrapper.get('button').trigger('click')

    expect(wrapper.emitted('retry')).toBeUndefined()
  })
})
