/******************************************************************************
 *  File: frontend/src/components/ModuleDisabledState.test.ts
 *  Description: Frontend module for ModuleDisabledState test, with helpers and types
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
import ModuleDisabledState from './ModuleDisabledState.vue'

describe('ModuleDisabledState', () => {
  it('renders loading state', () => {
    const wrapper = mount(ModuleDisabledState, {
      props: {
        loading: true,
        disabled: false,
        title: '模块未启用',
        description: '请先启用模块'
      }
    })

    expect(wrapper.find('svg.animate-spin').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('模块未启用')
    expect(wrapper.find('button').exists()).toBe(false)
  })

  it('renders disabled state and emits configure', async () => {
    const wrapper = mount(ModuleDisabledState, {
      props: {
        loading: false,
        disabled: true,
        title: '云功能未启用',
        description: '请先在应用配置中启用云功能'
      }
    })

    expect(wrapper.text()).toContain('云功能未启用')
    expect(wrapper.text()).toContain('请先在应用配置中启用云功能')
    expect(wrapper.text()).toContain('前往配置')

    await wrapper.get('button').trigger('click')

    expect(wrapper.emitted('configure')).toHaveLength(1)
  })

  it('renders nothing when not loading and not disabled', () => {
    const wrapper = mount(ModuleDisabledState, {
      props: {
        loading: false,
        disabled: false,
        title: '模块未启用',
        description: '请先启用模块'
      }
    })

    expect(wrapper.html()).toBe('<!--v-if-->')
  })
})
