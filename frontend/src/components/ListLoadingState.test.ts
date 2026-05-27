import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ListLoadingState from './ListLoadingState.vue'

describe('ListLoadingState', () => {
  it('renders spinner without message by default', () => {
    const wrapper = mount(ListLoadingState)

    expect(wrapper.find('svg.animate-spin').exists()).toBe(true)
    expect(wrapper.find('p').exists()).toBe(false)
  })

  it('renders message when provided', () => {
    const wrapper = mount(ListLoadingState, {
      props: {
        message: '正在加载数据'
      }
    })

    expect(wrapper.text()).toContain('正在加载数据')
    expect(wrapper.find('p').classes()).toContain('mt-3')
  })
})
